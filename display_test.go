package wl_test

import (
	"fmt"
	"testing"

	"github.com/tesselslate/wl"
)

type registryListener struct {
	wl.RegistryListenerBase
	t     *testing.T
	count int
}

// Global implements wl.RegistryListener.
func (l *registryListener) Global(name uint32, iface string, version uint32) {
	l.count += 1
}

// GlobalRemove implements wl.RegistryListener.
func (l *registryListener) GlobalRemove(name uint32) {
	// No-op.
}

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
	dpy, err := wl.NewDisplay("")
	if err != nil {
		t.Fatal(fmt.Errorf("open: %w", err))
	}
	defer dpy.Close()

	listener := registryListener{wl.RegistryListenerBase{}, t, 0}
	registry := dpy.GetRegistry()
	registry.SetListener(&listener)
	if err := dpy.Roundtrip(); err != nil {
		t.Fatal(fmt.Errorf("roundtrip: %w", err))
	}

	if listener.count == 0 {
		t.Fatal("expected globals")
	}
}
