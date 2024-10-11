package main

import (
	"fmt"
	"os"

	"codeberg.org/tesselslate/wl"
)

var listener = wl.RegistryListener{
	Global: onRegistryGlobal,
}

func onRegistryGlobal(data any, name uint32, iface string, version uint32) {
	fmt.Printf("global: v%02d %q\n", version, iface)
}

func main() {
	dpy, err := wl.NewDisplay("")
	must(err)
	defer dpy.Close()

	registry := dpy.GetRegistry()
	registry.SetListener(listener, nil)

	err = dpy.Roundtrip()
	must(err)
}

func must(err error) {
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
