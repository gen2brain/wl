package wl_test

import (
	"testing"

	"codeberg.org/tesselslate/wl"
)

func TestDisplayRoundtrip(t *testing.T) {
	dpy, err := wl.NewDisplay("")
	if err != nil {
		t.Fatalf("open display: %s", err)
	}
	if err := dpy.Roundtrip(); err != nil {
		t.Fatalf("roundtrip: %s", err)
	}
}

func TestDisplayGlobal(t *testing.T) {
	dpy, err := wl.NewDisplay("")
	if err != nil {
		t.Fatalf("open display: %s", err)
	}

	registry := dpy.GetRegistry()
	count := 0
	registry.SetListener(&wl.RegistryListener{
		Global: func(self wl.Registry, name uint32, iface *string, version uint32) error {
			count += 1
			return nil
		},
	})

	if err := dpy.Roundtrip(); err != nil {
		t.Fatalf("roundtrip: %s", err)
	}
	if count == 0 {
		t.Fatal("no globals received")
	}
}
