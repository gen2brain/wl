package wl_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"codeberg.org/tesselslate/wl"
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
