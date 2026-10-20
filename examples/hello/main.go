package main

// Here, the xdg-shell bindings are vendored purely to keep the examples
// self-contained. In a real application, consider using wl-protocols.
//
//go:generate go run codeberg.org/tesselslate/wl/cmd/scanner -namespace xdg xdg-shell.xml xdg/shell.go

import (
	"encoding/binary"
	"examples/hello/xdg"
	"fmt"
	"os"

	"codeberg.org/tesselslate/wl"
	"golang.org/x/sys/unix"
)

type State struct {
	dpy wl.Display
	reg wl.Registry

	// Globals
	comp   wl.Compositor
	shm    wl.Shm
	seat   wl.Seat
	wmBase xdg.WmBase

	// Created objects
	pointer  wl.Pointer
	pool     wl.ShmPool
	buf      wl.Buffer
	surf     wl.Surface
	xdgSurf  xdg.Surface
	toplevel xdg.Toplevel

	// State
	shmFd      int
	bufData    []byte
	shouldExit bool
}

func (s *State) onGlobal(_ wl.Registry, name uint32, iface *string, version uint32) error {
	switch *iface {
	case wl.Interface[wl.Compositor]():
		s.comp = s.reg.Bind[wl.Compositor](name, 4)
	case wl.Interface[wl.Shm]():
		s.shm = s.reg.Bind[wl.Shm](name, 1)
	case wl.Interface[wl.Seat]():
		if wl.Null(s.seat) {
			s.seat = s.reg.Bind[wl.Seat](name, 1)
			s.seat.SetListener(&wl.SeatListener{Capabilities: s.onCapabilities})
		}
	case wl.Interface[xdg.WmBase]():
		s.wmBase = s.reg.Bind[xdg.WmBase](name, 1)
		s.wmBase.SetListener(&xdg.WmBaseListener{Ping: s.onPing})
	}
	return nil
}

func (s *State) onCapabilities(_ wl.Seat, caps wl.SeatCapability) error {
	if caps&wl.SeatCapabilityPointer != 0 {
		s.pointer = s.seat.GetPointer()
		s.pointer.SetListener(&wl.PointerListener{Button: s.onButton})
	}

	return nil
}

func (s *State) onButton(_ wl.Pointer, serial uint32, time uint32, button uint32, state wl.PointerButtonState) error {
	const (
		BTN_LEFT  = 0x110
		BTN_RIGHT = 0x111
	)

	if button == BTN_LEFT && state == wl.PointerButtonStatePressed {
		s.toplevel.Move(s.seat, serial)
	}

	if button == BTN_RIGHT {
		if state == wl.PointerButtonStatePressed {
			s.SetColor(0xffff0000)
		} else {
			s.SetColor(0xffffffff)
		}
	}
	return nil
}

func (s *State) onPing(_ xdg.WmBase, serial uint32) error {
	s.wmBase.Pong(serial)
	return nil
}

func (s *State) onConfigure(_ xdg.Surface, serial uint32) error {
	s.xdgSurf.AckConfigure(serial)
	s.surf.Commit()
	return nil
}

func (s *State) onClose(_ xdg.Toplevel) error {
	s.shouldExit = true
	return nil
}

func (s *State) setColor(color uint32) {
	for i := 0; i < len(s.bufData); i += 4 {
		binary.NativeEndian.PutUint32(s.bufData[i:], color)
	}
}

func (s *State) Init() {
	// Note: You can attach data to your listeners via the use of method values,
	// just like this!
	s.reg.SetListener(&wl.RegistryListener{Global: s.onGlobal})
	must(s.dpy.Roundtrip())

	if wl.Null(s.comp) || wl.Null(s.shm) || wl.Null(s.wmBase) {
		fmt.Println("missing globals")
		os.Exit(1)
	}

	// Create a shared memory buffer.
	const (
		width   = 400
		height  = 400
		bufSize = width * height * 4
		stride  = width * 4
	)

	fd, err := unix.MemfdCreate("shm", unix.MFD_CLOEXEC)
	s.shmFd = fd
	must(err)

	err = unix.Ftruncate(fd, bufSize)
	must(err)

	s.bufData, err = unix.Mmap(fd, 0, bufSize, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	must(err)

	s.pool = s.shm.CreatePool(s.shmFd, bufSize)
	s.buf = s.pool.CreateBuffer(0, width, height, stride, wl.ShmFormatArgb8888)
	s.setColor(0xffffffff)

	// Create the window (toplevel).
	s.surf = s.comp.CreateSurface()
	s.xdgSurf = s.wmBase.GetXdgSurface(s.surf)
	s.toplevel = s.xdgSurf.GetToplevel()
	s.toplevel.SetAppId(new("hello"))
	s.toplevel.SetTitle(new("Hello Wayland"))
	s.toplevel.SetMinSize(width, height)
	s.toplevel.SetMaxSize(width, height)

	s.xdgSurf.SetListener(&xdg.SurfaceListener{Configure: s.onConfigure})
	s.toplevel.SetListener(&xdg.ToplevelListener{Close: s.onClose})

	s.surf.Commit()
	err = s.dpy.Roundtrip()
	must(err)

	s.surf.Attach(s.buf, 0, 0)
	s.surf.Commit()
}

func (s *State) SetColor(color uint32) {
	s.setColor(color)
	s.surf.Attach(s.buf, 0, 0)
	s.surf.DamageBuffer(0, 0, 400, 400)
	s.surf.Commit()
}

func (s *State) Run() {
	for !s.shouldExit {
		_, err := s.dpy.Dispatch()
		must(err)
	}
}

func (s *State) Destroy() {
	if !wl.Null(s.pointer) {
		s.pointer.Release()
	}

	s.toplevel.Destroy()
	s.xdgSurf.Destroy()
	s.surf.Destroy()
	s.buf.Destroy()

	err := unix.Munmap(s.bufData)
	must(err)
	err = unix.Close(s.shmFd)
	must(err)

	s.comp.Release()
	s.shm.Release()
	s.wmBase.Destroy()

	s.reg.Destroy()
	s.dpy.Close()
}

func main() {
	dpy, err := wl.NewDisplay("")
	must(err)

	state := State{
		dpy: dpy,
		reg: dpy.GetRegistry(),
	}

	state.Init()
	state.Run()
	state.Destroy()
}

func must(err error) {
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
