package wl_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gen2brain/wl"
	"golang.org/x/sys/unix"
)

// BenchmarkRoundtrip tests the speed of display roundtrips. To be clear: this
// is not a good benchmark, since it depends on e.g. the scheduler and the
// user's compositor.
func BenchmarkRoundtrip(b *testing.B) {
	dpy, err := wl.NewDisplay("")
	if err != nil {
		b.Fatal(fmt.Errorf("open: %w", err))
	}
	defer dpy.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		if err := dpy.Roundtrip(); err != nil {
			b.Fatal(err)
		}
	}
}

// TestNewDisplay opens a Wayland connection and closes it.
//
// TODO: Run a Wayland server and use it in the test
// TODO: Test display name logic
func TestNewDisplay(t *testing.T) {
	dpy, err := wl.NewDisplay("")
	if err != nil {
		t.Fatal(fmt.Errorf("open: %w", err))
	}
	if err := dpy.Close(); err != nil {
		t.Fatal(fmt.Errorf("close: %w", err))
	}
}

// TestDisplayGlobals opens a new Wayland connection, creates a registry,
// and checks that at least one global exists.
func TestDisplayGlobals(t *testing.T) {
	type regData struct {
		t     *testing.T
		count int
	}

	var listener = wl.RegistryListener{
		Global: func(data any, self wl.Registry, name uint32, iface string, version uint32) error {
			data.(*regData).count += 1
			return nil
		},
	}

	dpy, err := wl.NewDisplay("")
	if err != nil {
		t.Fatal(fmt.Errorf("open: %w", err))
	}
	defer dpy.Close()

	data := regData{}
	registry := dpy.GetRegistry()
	registry.SetListener(listener, &data)
	if err := dpy.Roundtrip(); err != nil {
		t.Fatal(fmt.Errorf("roundtrip: %w", err))
	}

	if data.count == 0 {
		t.Fatal("expected globals")
	}
}

// TestDispatchContext checks that canceling the context wakes a blocked DispatchContext.
func TestDispatchContext(t *testing.T) {
	dpy, err := wl.NewDisplay("")
	if err != nil {
		t.Fatal(fmt.Errorf("open: %w", err))
	}
	defer dpy.Close()

	if err := dpy.Roundtrip(); err != nil {
		t.Fatal(fmt.Errorf("roundtrip: %w", err))
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	start := time.Now()
	if err := dpy.DispatchContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("dispatch: got %v, want %v", err, context.Canceled)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("dispatch returned after %v", d)
	}

	if err := dpy.Roundtrip(); err != nil {
		t.Fatal(fmt.Errorf("roundtrip after cancel: %w", err))
	}
}

// TestDescriptors checks that each event gets its own file descriptor when
// other data arrives in between.
func TestDescriptors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wayland")

	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	dpy, err := wl.NewDisplay(path)
	if err != nil {
		t.Fatal(fmt.Errorf("open: %w", err))
	}
	defer dpy.Close()

	conn, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	registry := dpy.GetRegistry()
	seat := wl.Seat(registry.Bind(1, &wl.SeatInterface, 7))
	keyboard := seat.GetKeyboard()

	var got []int
	keyboard.SetListener(wl.KeyboardListener{
		Keymap: func(_ any, _ wl.Keyboard, _ wl.KeyboardKeymapFormat, fd int, _ uint32) error {
			got = append(got, fd)
			return nil
		},
	}, nil)

	send := func(op uint32, fd int, args ...uint32) {
		b := binary.NativeEndian.AppendUint32(nil, 4)
		b = binary.NativeEndian.AppendUint32(b, uint32(8+4*len(args))<<16|op)
		for _, a := range args {
			b = binary.NativeEndian.AppendUint32(b, a)
		}

		var oob []byte
		if fd >= 0 {
			oob = unix.UnixRights(fd)
		}

		if _, _, err := conn.WriteMsgUnix(b, oob, nil); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := dpy.DispatchContext(ctx); err != nil {
			t.Fatal(fmt.Errorf("dispatch: %w", err))
		}
	}

	for i := range 3 {
		f, err := os.Create(filepath.Join(t.TempDir(), "keymap"))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := fmt.Fprintf(f, "keymap %d", i); err != nil {
			t.Fatal(err)
		}

		send(0, int(f.Fd()), 1, 8)
		f.Close()

		// wl_keyboard.repeat_info, which has no file descriptor.
		send(5, -1, 25, 600)
		send(5, -1, 25, 600)
	}

	if len(got) != 3 {
		t.Fatalf("%d keymaps, want 3", len(got))
	}

	for i, fd := range got {
		b := make([]byte, 8)

		n, err := unix.Pread(fd, b, 0)
		if want := fmt.Sprintf("keymap %d", i); err != nil || string(b[:n]) != want {
			t.Errorf("descriptor %d holds %q, %v, want %q", fd, b[:n], err, want)
			continue
		}

		unix.Close(fd)
	}
}
