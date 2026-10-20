// Package wl provides an implementation of the [Wayland] display server
// protocol, along with a set of generated bindings for the core
// [Wayland protocol].
//
// [Wayland]: https://wayland.freedesktop.org
// [Wayland protocol]: https://wayland.freedesktop.org/docs/html/apa.html
package wl

//go:generate go run ./cmd/scanner -namespace wl meta/wayland.xml protocol.go

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"

	"codeberg.org/tesselslate/wl/wire"
)

// NewDisplay attempts to create a new [Display]. The rules for creating the
// connection are as follows:
//
//  1. If the WAYLAND_SOCKET environment variable is set, its value will be
//     interpreted as the number of a file descriptor for an already opened
//     Unix socket.
//  2. If name is non-empty, it will be used as the location for the socket. If
//     name is an absolute path (i.e. it begins with '/'), then it will be used
//     as-is. Otherwise, it will be prefixed with the value of the
//     XDG_RUNTIME_DIR environment variable.
//  3. If name is empty, the value of the WAYLAND_DISPLAY environment variable
//     will be used. If that is empty, then "wayland-0" will be used. The same
//     rules about resolving relative paths apply in this case.
func NewDisplay(name string) (Display, error) {
	if socket, ok := os.LookupEnv("WAYLAND_SOCKET"); ok {
		val, err := strconv.ParseInt(socket, 10, 64)
		if err != nil {
			return Display{}, fmt.Errorf("parse WAYLAND_SOCKET: %w", err)
		}

		file := os.NewFile(uintptr(val), "WAYLAND_SOCKET")
		defer file.Close()
		return fileDisplay(file)
	}

	if name != "" {
		return newDisplay(name)
	}
	if display, ok := os.LookupEnv("WAYLAND_DISPLAY"); ok {
		return newDisplay(display)
	}
	return newDisplay("wayland-0")
}

// fileDisplay attempts to create a new [Display] from file.
//
// fileDisplay will not close file. It is the caller's responsibility to do so.
func fileDisplay(file *os.File) (Display, error) {
	raw, err := net.FileConn(file)
	if err != nil {
		return Display{}, fmt.Errorf("convert to net.Display: %w", err)
	}

	unix, ok := raw.(*net.UnixConn)
	if !ok {
		raw.Close()
		return Display{}, fmt.Errorf("wrong connection type (%t)", raw)
	}

	return newDisplayWith(unix), nil
}

// newDisplay attempts to create a new [Display] using the given name. If name is an
// absolute path (i.e. it begins with '/'), then it will be used as-is.
// Otherwise, it will be prefixed with the value of the XDG_RUNTIME_DIR
// environment variable.
func newDisplay(name string) (Display, error) {
	if len(name) == 0 {
		return Display{}, errors.New("cannot connect to empty socket name")
	}

	if name[0] != '/' {
		runtimeDir, ok := os.LookupEnv("XDG_RUNTIME_DIR")
		if !ok || len(runtimeDir) == 0 || runtimeDir[0] != '/' {
			return Display{}, errors.New("XDG_RUNTIME_DIR invalid or not set")
		}

		name = runtimeDir + "/" + name
	}

	unix, err := net.DialUnix("unix", nil, &net.UnixAddr{Net: "unix", Name: name})
	if err != nil {
		return Display{}, fmt.Errorf("dial unix: %w", err)
	}

	return newDisplayWith(unix), nil
}

// newDisplayWith creates a new [Display] with the given Unix socket connection.
func newDisplayWith(unix *net.UnixConn) Display {
	dpy, listener := wire.MakeDisplay[Display](unix)
	dpy.SetListener(&DisplayListener{
		Error:    listener.Error,
		DeleteId: listener.DeleteId,
	})
	return dpy
}
