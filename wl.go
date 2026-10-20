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
	"time"

	"codeberg.org/tesselslate/wl/wire"
)

// Close closes the [Display], rendering it unusable. Any pending call to
// [Display.Dispatch] will be canceled and return immediately.
//
// Close will return an error if it has already been called.
func (d *Display) Close() error {
	return wire.Unwrap(*d).Conn().Close()
}

// Dispatch reads and dispatches any available events from the underlying
// connection. If no events are available to be read, Dispatch will block until
// at least one full event is available, or the read deadline (if any) is
// reached.
//
// The return value indicates the number of dispatched events. It is possible
// for a call to Dispatch to dispatch zero events and succeed because the read
// deadline was exceeded.
//
// A non-nil error return is fatal and indicates that d can no longer be used.
func (d *Display) Dispatch() (int, error) {
	c := wire.Unwrap(*d).Conn()
	if err := c.Flush(); err != nil {
		return 0, err
	}
	return c.Dispatch()
}

// Flush writes any buffered outgoing messages to the underlying connection.
//
// A non-nil error return is fatal and indicates that d can no longer be used.
func (d *Display) Flush() error {
	return wire.Unwrap(*d).Conn().Flush()
}

// SetReadDeadline sets the read deadline on the underlying connection. Any
// pending and future calls to [Display.Dispatch] will time out on reading
// from the connection after t has passed.
//
// A zero value for t means that [Display.Dispatch] will not time out.
func (d *Display) SetReadDeadline(t time.Time) error {
	return wire.Unwrap(*d).Conn().SetReadDeadline(t)
}

// Roundtrip blocks until all pending requests have been processed by the
// server.
//
// A non-nil error return is fatal and indicates that d can no longer be used.
func (d *Display) Roundtrip() error {
	done := false
	cb := d.Sync()
	cb.SetListener(&CallbackListener{
		Done: func(self Callback, callbackData uint32) error {
			done = true
			return nil
		},
	})

	for !done {
		if err := d.Flush(); err != nil {
			return fmt.Errorf("flush: %w", err)
		}
		if _, err := d.Dispatch(); err != nil {
			return fmt.Errorf("dispatch: %w", err)
		}
	}

	return nil
}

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

// Interface returns the name for a given Wayland object type as it is sent on
// the wire. This is useful for binding to registry globals, for example.
func Interface[T wire.IsWrapper[U], U wire.Type]() string {
	var v U
	return v.Interface().Name
}

// Null returns whether the provided Wayland object is null.
func Null[T wire.IsWrapper[U], U wire.Type](obj T) bool {
	return obj == T{}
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
