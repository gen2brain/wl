//
// Copyright © 2008-2011 Kristian Høgsberg
// Copyright © 2010-2011 Intel Corporation
// Copyright © 2012-2013 Collabora, Ltd.
//
// Permission is hereby granted, free of charge, to any person
// obtaining a copy of this software and associated documentation files
// (the "Software"), to deal in the Software without restriction,
// including without limitation the rights to use, copy, modify, merge,
// publish, distribute, sublicense, and/or sell copies of the Software,
// and to permit persons to whom the Software is furnished to do so,
// subject to the following conditions:
//
// The above copyright notice and this permission notice (including the
// next paragraph) shall be included in all copies or substantial
// portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
// EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
// MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
// NONINFRINGEMENT.  IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS
// BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN
// ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
// CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.
//

package wl

import (
	"encoding/binary"
	"fmt"
	"math"

	"golang.org/x/sys/unix"
)

var _ = binary.NativeEndian
var _ = fmt.Errorf
var _ = math.Float32frombits
var _ = unix.Close

// # Global registry object
//
// The singleton global registry object.  The server has a number of
// global objects that are available to all clients.  These objects
// typically represent an actual object in the server (for example,
// an input device) or they are singleton objects that provide
// extension functionality.
//
// When a client creates a registry object, the registry object
// will emit a global event for each global currently in the
// registry.  Globals come and go as a result of device or
// monitor hotplugs, reconfiguration or other events, and the
// registry will send out global and global_remove events to
// keep the client up to date with the changes.  To mark the end
// of the initial burst of events, the client can use the
// wl_display.sync request immediately after calling
// wl_display.get_registry.
//
// A client can bind to a global object by using the bind
// request.  This creates a client-side handle that lets the object
// emit events to the client and lets the client invoke requests on
// the object.
type Registry Object

// Note: Do not modify this variable.
var RegistryInterface = Interface{
	Dispatch: dispatchRegistry,
	NumFd:    numFdsRegistry,
	ErrorStr: errorStrRegistry,
	Name:     "wl_registry",
}

// Destroy renders the Registry inert and prepares to recycle its ID.
func (o *Registry) Destroy() {
	obj := (*Object)(o)
	obj.Destroy()
}

// SetListener sets the event listener for the Registry. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Registry) SetListener(listener RegistryListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchRegistry(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(RegistryListener)

	switch op {
	case 0:
		return dispatchRegistryGlobal(obj, listener, msg, fd)
	case 1:
		return dispatchRegistryGlobalRemove(obj, listener, msg, fd)
	}
	return nil
}

func numFdsRegistry(op uint16) (int, error) {
	if op >= 2 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchRegistryGlobal(obj Object, listener RegistryListener, msg []byte, fd []int) error {
	n := uint32(8)
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argName := binary.NativeEndian.Uint32(msg[n : n+4])
	n += 4
	argInterface_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argInterface_l == 0 {
		return ErrZeroLength
	}
	argInterface_lr := (argInterface_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argInterface_lr {
		return ErrShortMessage
	}
	argInterface := string(msg[n+4 : n+3+argInterface_lr])
	n += 4 + argInterface_lr
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argVersion := binary.NativeEndian.Uint32(msg[n : n+4])
	n += 4
	listener.Global(argName, argInterface, argVersion)
	return nil
}

func dispatchRegistryGlobalRemove(obj Object, listener RegistryListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argName := binary.NativeEndian.Uint32(msg[8:12])
	listener.GlobalRemove(argName)
	return nil
}

func errorStrRegistry(code uint32) string {
	return fmt.Sprintf("invalid RegistryError(%d)", code)
}

type RegistryListener interface {
	// # Announce global object
	//
	// Notify the client of global objects.
	//
	// The event notifies the client that a global object with
	// the given name is now available, and it implements the
	// given version of the given interface.
	Global(name uint32, iface string, version uint32)

	// # Announce removal of global object
	//
	// Notify the client of removed global objects.
	//
	// This event notifies the client that the global identified
	// by name is no longer available.  If the client bound to
	// the global using the bind request, the client should now
	// destroy that object.
	//
	// The object remains valid and requests to the object will be
	// ignored until the client destroys it, to avoid races between
	// the global going away and a client sending a request to it.
	GlobalRemove(name uint32)
}

// # Bind an object to the display
//
// Binds a new, client-created object to the server using the
// specified name as the identifier.
func (o *Registry) Bind(name uint32, idInterface *Interface, idVersion uint32) Object {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], name)
	n += 4

	id := (*Object)(o).GetDisplay().NewObject(0, idInterface, idVersion)
	id_Id := id.GetId()
	id_IfaceLen := uint32(len(idInterface.Name)) + 1
	id_IfaceLenRound := int((id_IfaceLen + 3) & ^uint32(0x3))
	binary.NativeEndian.PutUint32(_buf[n:], id_IfaceLen)
	copy(_buf[n+4:], idInterface.Name)
	binary.NativeEndian.PutUint32(_buf[n+4+id_IfaceLenRound:], idVersion)
	binary.NativeEndian.PutUint32(_buf[n+8+id_IfaceLenRound:], id_Id)
	n += 12 + id_IfaceLenRound
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Callback object
//
// Clients can handle the 'done' event to get notified when
// the related request is done.
//
// Note, because wl_callback objects are created from multiple independent
// factory interfaces, the wl_callback interface is frozen at version 1.
type Callback Object

// Note: Do not modify this variable.
var CallbackInterface = Interface{
	Dispatch: dispatchCallback,
	NumFd:    numFdsCallback,
	ErrorStr: errorStrCallback,
	Name:     "wl_callback",
}

// Destroy renders the Callback inert and prepares to recycle its ID.
func (o *Callback) Destroy() {
	obj := (*Object)(o)
	obj.Destroy()
}

// SetListener sets the event listener for the Callback. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Callback) SetListener(listener CallbackListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchCallback(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(CallbackListener)

	switch op {
	case 0:
		return dispatchCallbackDone(obj, listener, msg, fd)
	}
	return nil
}

func numFdsCallback(op uint16) (int, error) {
	if op >= 1 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchCallbackDone(obj Object, listener CallbackListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argCallbackData := binary.NativeEndian.Uint32(msg[8:12])
	listener.Done(argCallbackData)
	obj.Destroy()
	return nil
}

func errorStrCallback(code uint32) string {
	return fmt.Sprintf("invalid CallbackError(%d)", code)
}

type CallbackListener interface {
	// # Done event
	//
	// Notify the client when the related request is done.
	Done(callbackData uint32)
}

// # The compositor singleton
//
// A compositor.  This object is a singleton global.  The
// compositor is in charge of combining the contents of multiple
// surfaces into one displayable output.
type Compositor Object

// Note: Do not modify this variable.
var CompositorInterface = Interface{Name: "compositor"}

// Destroy renders the Compositor inert and prepares to recycle its ID.
func (o *Compositor) Destroy() {
	obj := (*Object)(o)
	obj.Destroy()
}

// # Create new surface
//
// Ask the compositor to create a new surface.
func (o *Compositor) CreateSurface() Surface {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &SurfaceInterface)
	id_Id := id_Obj.GetId()
	id := (Surface)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Create new region
//
// Ask the compositor to create a new region.
func (o *Compositor) CreateRegion() Region {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &RegionInterface)
	id_Id := id_Obj.GetId()
	id := (Region)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # A shared memory pool
//
// The wl_shm_pool object encapsulates a piece of memory shared
// between the compositor and client.  Through the wl_shm_pool
// object, the client can allocate shared memory wl_buffer objects.
// All objects created through the same pool share the same
// underlying mapped memory. Reusing the mapped memory avoids the
// setup/teardown overhead and is useful when interactively resizing
// a surface or for many small buffers.
type ShmPool Object

// Note: Do not modify this variable.
var ShmPoolInterface = Interface{Name: "shm_pool"}

// # Create a buffer from the pool
//
// Create a wl_buffer object from the pool.
//
// The buffer is created offset bytes into the pool and has
// width and height as specified.  The stride argument specifies
// the number of bytes from the beginning of one row to the beginning
// of the next.  The format is the pixel format of the buffer and
// must be one of those advertised through the wl_shm.format event.
//
// A buffer will keep a reference to the pool it was created from
// so it is valid to destroy the pool immediately after creating
// a buffer from it.
func (o *ShmPool) CreateBuffer(offset int32, width int32, height int32, stride int32, format ShmFormat) Buffer {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &BufferInterface)
	id_Id := id_Obj.GetId()
	id := (Buffer)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(offset))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(width))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(height))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(stride))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(format))
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Destroy the pool
//
// Destroy the shared memory pool.
//
// The mmapped memory will be released when all
// buffers that have been created from this pool
// are gone.
func (o *ShmPool) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Change the size of the pool mapping
//
// This request will cause the server to remap the backing memory
// for the pool from the file descriptor passed when the pool was
// created, but using the new size.  This request can only be
// used to make the pool bigger.
//
// This request only changes the amount of bytes that are mmapped
// by the server and does not touch the file corresponding to the
// file descriptor passed at creation time. It is the client's
// responsibility to ensure that the file is at least as big as
// the new pool size.
func (o *ShmPool) Resize(size int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(size))
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Shared memory support
//
// A singleton global object that provides support for shared
// memory.
//
// Clients can create wl_shm_pool objects using the create_pool
// request.
//
// On binding the wl_shm object one or more format events
// are emitted to inform clients about the valid pixel formats
// that can be used for buffers.
type Shm Object

// Note: Do not modify this variable.
var ShmInterface = Interface{
	Dispatch: dispatchShm,
	NumFd:    numFdsShm,
	ErrorStr: errorStrShm,
	Name:     "wl_shm",
}

// SetListener sets the event listener for the Shm. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Shm) SetListener(listener ShmListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchShm(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(ShmListener)

	switch op {
	case 0:
		return dispatchShmFormat(obj, listener, msg, fd)
	}
	return nil
}

func numFdsShm(op uint16) (int, error) {
	if op >= 1 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchShmFormat(obj Object, listener ShmListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argFormat := binary.NativeEndian.Uint32(msg[8:12])
	listener.Format(ShmFormat(argFormat))
	return nil
}

func errorStrShm(code uint32) string {
	return ShmError(code).String()
}

type ShmListener interface {
	// # Pixel format description
	//
	// Informs the client about a valid pixel format that
	// can be used for buffers. Known formats include
	// argb8888 and xrgb8888.
	Format(format ShmFormat)
}

// # wl_shm error values
//
// These errors can be emitted in response to wl_shm requests.
type ShmError int32

const ShmErrorSince int = 0

const (
	ShmErrorInvalidFormat ShmError = 0 // Buffer format is not known
	ShmErrorInvalidStride ShmError = 1 // Invalid size or stride during pool or buffer creation
	ShmErrorInvalidFd     ShmError = 2 // Mmapping the file descriptor failed
)

const _ShmError_str = "invalid_formatinvalid_strideinvalid_fd"

var _ShmError_idx = [...]uint8{0, 14, 28, 38}

func (x ShmError) String() string {
	if x < 0 || x >= ShmError(len(_ShmError_idx)-1) {
		return fmt.Sprintf("ShmError(%d)", x)
	}
	return _ShmError_str[_ShmError_idx[x]:_ShmError_idx[x+1]]
}

// # Pixel formats
//
// This describes the memory layout of an individual pixel.
//
// All renderers should support argb8888 and xrgb8888 but any other
// formats are optional and may not be supported by the particular
// renderer in use.
//
// The drm format codes match the macros defined in drm_fourcc.h, except
// argb8888 and xrgb8888. The formats actually supported by the compositor
// will be reported by the format event.
//
// For all wl_shm formats and unless specified in another protocol
// extension, pre-multiplied alpha is used for pixel values.
type ShmFormat int32

const ShmFormatSince int = 0

const (
	ShmFormatArgb8888             ShmFormat = 0          // 32-bit ARGB format, [31:0] A:R:G:B 8:8:8:8 little endian
	ShmFormatXrgb8888             ShmFormat = 1          // 32-bit RGB format, [31:0] x:R:G:B 8:8:8:8 little endian
	ShmFormatC8                   ShmFormat = 0x20203843 // 8-bit color index format, [7:0] C
	ShmFormatRgb332               ShmFormat = 0x38424752 // 8-bit RGB format, [7:0] R:G:B 3:3:2
	ShmFormatBgr233               ShmFormat = 0x38524742 // 8-bit BGR format, [7:0] B:G:R 2:3:3
	ShmFormatXrgb4444             ShmFormat = 0x32315258 // 16-bit xRGB format, [15:0] x:R:G:B 4:4:4:4 little endian
	ShmFormatXbgr4444             ShmFormat = 0x32314258 // 16-bit xBGR format, [15:0] x:B:G:R 4:4:4:4 little endian
	ShmFormatRgbx4444             ShmFormat = 0x32315852 // 16-bit RGBx format, [15:0] R:G:B:x 4:4:4:4 little endian
	ShmFormatBgrx4444             ShmFormat = 0x32315842 // 16-bit BGRx format, [15:0] B:G:R:x 4:4:4:4 little endian
	ShmFormatArgb4444             ShmFormat = 0x32315241 // 16-bit ARGB format, [15:0] A:R:G:B 4:4:4:4 little endian
	ShmFormatAbgr4444             ShmFormat = 0x32314241 // 16-bit ABGR format, [15:0] A:B:G:R 4:4:4:4 little endian
	ShmFormatRgba4444             ShmFormat = 0x32314152 // 16-bit RBGA format, [15:0] R:G:B:A 4:4:4:4 little endian
	ShmFormatBgra4444             ShmFormat = 0x32314142 // 16-bit BGRA format, [15:0] B:G:R:A 4:4:4:4 little endian
	ShmFormatXrgb1555             ShmFormat = 0x35315258 // 16-bit xRGB format, [15:0] x:R:G:B 1:5:5:5 little endian
	ShmFormatXbgr1555             ShmFormat = 0x35314258 // 16-bit xBGR 1555 format, [15:0] x:B:G:R 1:5:5:5 little endian
	ShmFormatRgbx5551             ShmFormat = 0x35315852 // 16-bit RGBx 5551 format, [15:0] R:G:B:x 5:5:5:1 little endian
	ShmFormatBgrx5551             ShmFormat = 0x35315842 // 16-bit BGRx 5551 format, [15:0] B:G:R:x 5:5:5:1 little endian
	ShmFormatArgb1555             ShmFormat = 0x35315241 // 16-bit ARGB 1555 format, [15:0] A:R:G:B 1:5:5:5 little endian
	ShmFormatAbgr1555             ShmFormat = 0x35314241 // 16-bit ABGR 1555 format, [15:0] A:B:G:R 1:5:5:5 little endian
	ShmFormatRgba5551             ShmFormat = 0x35314152 // 16-bit RGBA 5551 format, [15:0] R:G:B:A 5:5:5:1 little endian
	ShmFormatBgra5551             ShmFormat = 0x35314142 // 16-bit BGRA 5551 format, [15:0] B:G:R:A 5:5:5:1 little endian
	ShmFormatRgb565               ShmFormat = 0x36314752 // 16-bit RGB 565 format, [15:0] R:G:B 5:6:5 little endian
	ShmFormatBgr565               ShmFormat = 0x36314742 // 16-bit BGR 565 format, [15:0] B:G:R 5:6:5 little endian
	ShmFormatRgb888               ShmFormat = 0x34324752 // 24-bit RGB format, [23:0] R:G:B little endian
	ShmFormatBgr888               ShmFormat = 0x34324742 // 24-bit BGR format, [23:0] B:G:R little endian
	ShmFormatXbgr8888             ShmFormat = 0x34324258 // 32-bit xBGR format, [31:0] x:B:G:R 8:8:8:8 little endian
	ShmFormatRgbx8888             ShmFormat = 0x34325852 // 32-bit RGBx format, [31:0] R:G:B:x 8:8:8:8 little endian
	ShmFormatBgrx8888             ShmFormat = 0x34325842 // 32-bit BGRx format, [31:0] B:G:R:x 8:8:8:8 little endian
	ShmFormatAbgr8888             ShmFormat = 0x34324241 // 32-bit ABGR format, [31:0] A:B:G:R 8:8:8:8 little endian
	ShmFormatRgba8888             ShmFormat = 0x34324152 // 32-bit RGBA format, [31:0] R:G:B:A 8:8:8:8 little endian
	ShmFormatBgra8888             ShmFormat = 0x34324142 // 32-bit BGRA format, [31:0] B:G:R:A 8:8:8:8 little endian
	ShmFormatXrgb2101010          ShmFormat = 0x30335258 // 32-bit xRGB format, [31:0] x:R:G:B 2:10:10:10 little endian
	ShmFormatXbgr2101010          ShmFormat = 0x30334258 // 32-bit xBGR format, [31:0] x:B:G:R 2:10:10:10 little endian
	ShmFormatRgbx1010102          ShmFormat = 0x30335852 // 32-bit RGBx format, [31:0] R:G:B:x 10:10:10:2 little endian
	ShmFormatBgrx1010102          ShmFormat = 0x30335842 // 32-bit BGRx format, [31:0] B:G:R:x 10:10:10:2 little endian
	ShmFormatArgb2101010          ShmFormat = 0x30335241 // 32-bit ARGB format, [31:0] A:R:G:B 2:10:10:10 little endian
	ShmFormatAbgr2101010          ShmFormat = 0x30334241 // 32-bit ABGR format, [31:0] A:B:G:R 2:10:10:10 little endian
	ShmFormatRgba1010102          ShmFormat = 0x30334152 // 32-bit RGBA format, [31:0] R:G:B:A 10:10:10:2 little endian
	ShmFormatBgra1010102          ShmFormat = 0x30334142 // 32-bit BGRA format, [31:0] B:G:R:A 10:10:10:2 little endian
	ShmFormatYuyv                 ShmFormat = 0x56595559 // Packed YCbCr format, [31:0] Cr0:Y1:Cb0:Y0 8:8:8:8 little endian
	ShmFormatYvyu                 ShmFormat = 0x55595659 // Packed YCbCr format, [31:0] Cb0:Y1:Cr0:Y0 8:8:8:8 little endian
	ShmFormatUyvy                 ShmFormat = 0x59565955 // Packed YCbCr format, [31:0] Y1:Cr0:Y0:Cb0 8:8:8:8 little endian
	ShmFormatVyuy                 ShmFormat = 0x59555956 // Packed YCbCr format, [31:0] Y1:Cb0:Y0:Cr0 8:8:8:8 little endian
	ShmFormatAyuv                 ShmFormat = 0x56555941 // Packed AYCbCr format, [31:0] A:Y:Cb:Cr 8:8:8:8 little endian
	ShmFormatNv12                 ShmFormat = 0x3231564e // 2 plane YCbCr Cr:Cb format, 2x2 subsampled Cr:Cb plane
	ShmFormatNv21                 ShmFormat = 0x3132564e // 2 plane YCbCr Cb:Cr format, 2x2 subsampled Cb:Cr plane
	ShmFormatNv16                 ShmFormat = 0x3631564e // 2 plane YCbCr Cr:Cb format, 2x1 subsampled Cr:Cb plane
	ShmFormatNv61                 ShmFormat = 0x3136564e // 2 plane YCbCr Cb:Cr format, 2x1 subsampled Cb:Cr plane
	ShmFormatYuv410               ShmFormat = 0x39565559 // 3 plane YCbCr format, 4x4 subsampled Cb (1) and Cr (2) planes
	ShmFormatYvu410               ShmFormat = 0x39555659 // 3 plane YCbCr format, 4x4 subsampled Cr (1) and Cb (2) planes
	ShmFormatYuv411               ShmFormat = 0x31315559 // 3 plane YCbCr format, 4x1 subsampled Cb (1) and Cr (2) planes
	ShmFormatYvu411               ShmFormat = 0x31315659 // 3 plane YCbCr format, 4x1 subsampled Cr (1) and Cb (2) planes
	ShmFormatYuv420               ShmFormat = 0x32315559 // 3 plane YCbCr format, 2x2 subsampled Cb (1) and Cr (2) planes
	ShmFormatYvu420               ShmFormat = 0x32315659 // 3 plane YCbCr format, 2x2 subsampled Cr (1) and Cb (2) planes
	ShmFormatYuv422               ShmFormat = 0x36315559 // 3 plane YCbCr format, 2x1 subsampled Cb (1) and Cr (2) planes
	ShmFormatYvu422               ShmFormat = 0x36315659 // 3 plane YCbCr format, 2x1 subsampled Cr (1) and Cb (2) planes
	ShmFormatYuv444               ShmFormat = 0x34325559 // 3 plane YCbCr format, non-subsampled Cb (1) and Cr (2) planes
	ShmFormatYvu444               ShmFormat = 0x34325659 // 3 plane YCbCr format, non-subsampled Cr (1) and Cb (2) planes
	ShmFormatR8                   ShmFormat = 0x20203852 // [7:0] R
	ShmFormatR16                  ShmFormat = 0x20363152 // [15:0] R little endian
	ShmFormatRg88                 ShmFormat = 0x38384752 // [15:0] R:G 8:8 little endian
	ShmFormatGr88                 ShmFormat = 0x38385247 // [15:0] G:R 8:8 little endian
	ShmFormatRg1616               ShmFormat = 0x32334752 // [31:0] R:G 16:16 little endian
	ShmFormatGr1616               ShmFormat = 0x32335247 // [31:0] G:R 16:16 little endian
	ShmFormatXrgb16161616f        ShmFormat = 0x48345258 // [63:0] x:R:G:B 16:16:16:16 little endian
	ShmFormatXbgr16161616f        ShmFormat = 0x48344258 // [63:0] x:B:G:R 16:16:16:16 little endian
	ShmFormatArgb16161616f        ShmFormat = 0x48345241 // [63:0] A:R:G:B 16:16:16:16 little endian
	ShmFormatAbgr16161616f        ShmFormat = 0x48344241 // [63:0] A:B:G:R 16:16:16:16 little endian
	ShmFormatXyuv8888             ShmFormat = 0x56555958 // [31:0] X:Y:Cb:Cr 8:8:8:8 little endian
	ShmFormatVuy888               ShmFormat = 0x34325556 // [23:0] Cr:Cb:Y 8:8:8 little endian
	ShmFormatVuy101010            ShmFormat = 0x30335556 // Y followed by U then V, 10:10:10. Non-linear modifier only
	ShmFormatY210                 ShmFormat = 0x30313259 // [63:0] Cr0:0:Y1:0:Cb0:0:Y0:0 10:6:10:6:10:6:10:6 little endian per 2 Y pixels
	ShmFormatY212                 ShmFormat = 0x32313259 // [63:0] Cr0:0:Y1:0:Cb0:0:Y0:0 12:4:12:4:12:4:12:4 little endian per 2 Y pixels
	ShmFormatY216                 ShmFormat = 0x36313259 // [63:0] Cr0:Y1:Cb0:Y0 16:16:16:16 little endian per 2 Y pixels
	ShmFormatY410                 ShmFormat = 0x30313459 // [31:0] A:Cr:Y:Cb 2:10:10:10 little endian
	ShmFormatY412                 ShmFormat = 0x32313459 // [63:0] A:0:Cr:0:Y:0:Cb:0 12:4:12:4:12:4:12:4 little endian
	ShmFormatY416                 ShmFormat = 0x36313459 // [63:0] A:Cr:Y:Cb 16:16:16:16 little endian
	ShmFormatXvyu2101010          ShmFormat = 0x30335658 // [31:0] X:Cr:Y:Cb 2:10:10:10 little endian
	ShmFormatXvyu1216161616       ShmFormat = 0x36335658 // [63:0] X:0:Cr:0:Y:0:Cb:0 12:4:12:4:12:4:12:4 little endian
	ShmFormatXvyu16161616         ShmFormat = 0x38345658 // [63:0] X:Cr:Y:Cb 16:16:16:16 little endian
	ShmFormatY0l0                 ShmFormat = 0x304c3059 // [63:0]   A3:A2:Y3:0:Cr0:0:Y2:0:A1:A0:Y1:0:Cb0:0:Y0:0  1:1:8:2:8:2:8:2:1:1:8:2:8:2:8:2 little endian
	ShmFormatX0l0                 ShmFormat = 0x304c3058 // [63:0]   X3:X2:Y3:0:Cr0:0:Y2:0:X1:X0:Y1:0:Cb0:0:Y0:0  1:1:8:2:8:2:8:2:1:1:8:2:8:2:8:2 little endian
	ShmFormatY0l2                 ShmFormat = 0x324c3059 // [63:0]   A3:A2:Y3:Cr0:Y2:A1:A0:Y1:Cb0:Y0  1:1:10:10:10:1:1:10:10:10 little endian
	ShmFormatX0l2                 ShmFormat = 0x324c3058 // [63:0]   X3:X2:Y3:Cr0:Y2:X1:X0:Y1:Cb0:Y0  1:1:10:10:10:1:1:10:10:10 little endian
	ShmFormatYuv4208bit           ShmFormat = 0x38305559
	ShmFormatYuv42010bit          ShmFormat = 0x30315559
	ShmFormatXrgb8888A8           ShmFormat = 0x38415258
	ShmFormatXbgr8888A8           ShmFormat = 0x38414258
	ShmFormatRgbx8888A8           ShmFormat = 0x38415852
	ShmFormatBgrx8888A8           ShmFormat = 0x38415842
	ShmFormatRgb888A8             ShmFormat = 0x38413852
	ShmFormatBgr888A8             ShmFormat = 0x38413842
	ShmFormatRgb565A8             ShmFormat = 0x38413552
	ShmFormatBgr565A8             ShmFormat = 0x38413542
	ShmFormatNv24                 ShmFormat = 0x3432564e // Non-subsampled Cr:Cb plane
	ShmFormatNv42                 ShmFormat = 0x3234564e // Non-subsampled Cb:Cr plane
	ShmFormatP210                 ShmFormat = 0x30313250 // 2x1 subsampled Cr:Cb plane, 10 bit per channel
	ShmFormatP010                 ShmFormat = 0x30313050 // 2x2 subsampled Cr:Cb plane 10 bits per channel
	ShmFormatP012                 ShmFormat = 0x32313050 // 2x2 subsampled Cr:Cb plane 12 bits per channel
	ShmFormatP016                 ShmFormat = 0x36313050 // 2x2 subsampled Cr:Cb plane 16 bits per channel
	ShmFormatAxbxgxrx106106106106 ShmFormat = 0x30314241 // [63:0] A:x:B:x:G:x:R:x 10:6:10:6:10:6:10:6 little endian
	ShmFormatNv15                 ShmFormat = 0x3531564e // 2x2 subsampled Cr:Cb plane
	ShmFormatQ410                 ShmFormat = 0x30313451
	ShmFormatQ401                 ShmFormat = 0x31303451
	ShmFormatXrgb16161616         ShmFormat = 0x38345258 // [63:0] x:R:G:B 16:16:16:16 little endian
	ShmFormatXbgr16161616         ShmFormat = 0x38344258 // [63:0] x:B:G:R 16:16:16:16 little endian
	ShmFormatArgb16161616         ShmFormat = 0x38345241 // [63:0] A:R:G:B 16:16:16:16 little endian
	ShmFormatAbgr16161616         ShmFormat = 0x38344241 // [63:0] A:B:G:R 16:16:16:16 little endian
	ShmFormatC1                   ShmFormat = 0x20203143 // [7:0] C0:C1:C2:C3:C4:C5:C6:C7 1:1:1:1:1:1:1:1 eight pixels/byte
	ShmFormatC2                   ShmFormat = 0x20203243 // [7:0] C0:C1:C2:C3 2:2:2:2 four pixels/byte
	ShmFormatC4                   ShmFormat = 0x20203443 // [7:0] C0:C1 4:4 two pixels/byte
	ShmFormatD1                   ShmFormat = 0x20203144 // [7:0] D0:D1:D2:D3:D4:D5:D6:D7 1:1:1:1:1:1:1:1 eight pixels/byte
	ShmFormatD2                   ShmFormat = 0x20203244 // [7:0] D0:D1:D2:D3 2:2:2:2 four pixels/byte
	ShmFormatD4                   ShmFormat = 0x20203444 // [7:0] D0:D1 4:4 two pixels/byte
	ShmFormatD8                   ShmFormat = 0x20203844 // [7:0] D
	ShmFormatR1                   ShmFormat = 0x20203152 // [7:0] R0:R1:R2:R3:R4:R5:R6:R7 1:1:1:1:1:1:1:1 eight pixels/byte
	ShmFormatR2                   ShmFormat = 0x20203252 // [7:0] R0:R1:R2:R3 2:2:2:2 four pixels/byte
	ShmFormatR4                   ShmFormat = 0x20203452 // [7:0] R0:R1 4:4 two pixels/byte
	ShmFormatR10                  ShmFormat = 0x20303152 // [15:0] x:R 6:10 little endian
	ShmFormatR12                  ShmFormat = 0x20323152 // [15:0] x:R 4:12 little endian
	ShmFormatAvuy8888             ShmFormat = 0x59555641 // [31:0] A:Cr:Cb:Y 8:8:8:8 little endian
	ShmFormatXvuy8888             ShmFormat = 0x59555658 // [31:0] X:Cr:Cb:Y 8:8:8:8 little endian
	ShmFormatP030                 ShmFormat = 0x30333050 // 2x2 subsampled Cr:Cb plane 10 bits per channel packed
)

const _ShmFormat_str = "argb8888xrgb8888c8rgb332bgr233xrgb4444xbgr4444rgbx4444bgrx4444argb4444abgr4444rgba4444bgra4444xrgb1555xbgr1555rgbx5551bgrx5551argb1555abgr1555rgba5551bgra5551rgb565bgr565rgb888bgr888xbgr8888rgbx8888bgrx8888abgr8888rgba8888bgra8888xrgb2101010xbgr2101010rgbx1010102bgrx1010102argb2101010abgr2101010rgba1010102bgra1010102yuyvyvyuuyvyvyuyayuvnv12nv21nv16nv61yuv410yvu410yuv411yvu411yuv420yvu420yuv422yvu422yuv444yvu444r8r16rg88gr88rg1616gr1616xrgb16161616fxbgr16161616fargb16161616fabgr16161616fxyuv8888vuy888vuy101010y210y212y216y410y412y416xvyu2101010xvyu12_16161616xvyu16161616y0l0x0l0y0l2x0l2yuv420_8bityuv420_10bitxrgb8888_a8xbgr8888_a8rgbx8888_a8bgrx8888_a8rgb888_a8bgr888_a8rgb565_a8bgr565_a8nv24nv42p210p010p012p016axbxgxrx106106106106nv15q410q401xrgb16161616xbgr16161616argb16161616abgr16161616c1c2c4d1d2d4d8r1r2r4r10r12avuy8888xvuy8888p030"

var _ShmFormat_map = map[ShmFormat]string{0: _ShmFormat_str[0:8], 0x20203143: _ShmFormat_str[799:801], 0x20203144: _ShmFormat_str[805:807], 0x20203152: _ShmFormat_str[813:815], 0x20203243: _ShmFormat_str[801:803], 0x20203244: _ShmFormat_str[807:809], 0x20203252: _ShmFormat_str[815:817], 0x20203443: _ShmFormat_str[803:805], 0x20203444: _ShmFormat_str[809:811], 0x20203452: _ShmFormat_str[817:819], 0x20203843: _ShmFormat_str[16:18], 0x20203844: _ShmFormat_str[811:813], 0x20203852: _ShmFormat_str[414:416], 0x20303152: _ShmFormat_str[819:822], 0x20323152: _ShmFormat_str[822:825], 0x20363152: _ShmFormat_str[416:419], 0x30313050: _ShmFormat_str[707:711], 0x30313250: _ShmFormat_str[703:707], 0x30313259: _ShmFormat_str[514:518], 0x30313451: _ShmFormat_str[743:747], 0x30313459: _ShmFormat_str[526:530], 0x30314241: _ShmFormat_str[719:739], 0x30315559: _ShmFormat_str[603:615], 0x30333050: _ShmFormat_str[841:845], 0x30334142: _ShmFormat_str[307:318], 0x30334152: _ShmFormat_str[296:307], 0x30334241: _ShmFormat_str[285:296], 0x30334258: _ShmFormat_str[241:252], 0x30335241: _ShmFormat_str[274:285], 0x30335258: _ShmFormat_str[230:241], 0x30335556: _ShmFormat_str[505:514], 0x30335658: _ShmFormat_str[538:549], 0x30335842: _ShmFormat_str[263:274], 0x30335852: _ShmFormat_str[252:263], 0x304c3058: _ShmFormat_str[580:584], 0x304c3059: _ShmFormat_str[576:580], 0x31303451: _ShmFormat_str[747:751], 0x31315559: _ShmFormat_str[366:372], 0x31315659: _ShmFormat_str[372:378], 0x3132564e: _ShmFormat_str[342:346], 0x3136564e: _ShmFormat_str[350:354], 0x32313050: _ShmFormat_str[711:715], 0x32313259: _ShmFormat_str[518:522], 0x32313459: _ShmFormat_str[530:534], 0x32314142: _ShmFormat_str[86:94], 0x32314152: _ShmFormat_str[78:86], 0x32314241: _ShmFormat_str[70:78], 0x32314258: _ShmFormat_str[38:46], 0x32315241: _ShmFormat_str[62:70], 0x32315258: _ShmFormat_str[30:38], 0x32315559: _ShmFormat_str[378:384], 0x3231564e: _ShmFormat_str[338:342], 0x32315659: _ShmFormat_str[384:390], 0x32315842: _ShmFormat_str[54:62], 0x32315852: _ShmFormat_str[46:54], 0x32334752: _ShmFormat_str[427:433], 0x32335247: _ShmFormat_str[433:439], 0x3234564e: _ShmFormat_str[699:703], 0x324c3058: _ShmFormat_str[588:592], 0x324c3059: _ShmFormat_str[584:588], 0x34324142: _ShmFormat_str[222:230], 0x34324152: _ShmFormat_str[214:222], 0x34324241: _ShmFormat_str[206:214], 0x34324258: _ShmFormat_str[182:190], 0x34324742: _ShmFormat_str[176:182], 0x34324752: _ShmFormat_str[170:176], 0x34325556: _ShmFormat_str[499:505], 0x34325559: _ShmFormat_str[402:408], 0x3432564e: _ShmFormat_str[695:699], 0x34325659: _ShmFormat_str[408:414], 0x34325842: _ShmFormat_str[198:206], 0x34325852: _ShmFormat_str[190:198], 0x35314142: _ShmFormat_str[150:158], 0x35314152: _ShmFormat_str[142:150], 0x35314241: _ShmFormat_str[134:142], 0x35314258: _ShmFormat_str[102:110], 0x35315241: _ShmFormat_str[126:134], 0x35315258: _ShmFormat_str[94:102], 0x3531564e: _ShmFormat_str[739:743], 0x35315842: _ShmFormat_str[118:126], 0x35315852: _ShmFormat_str[110:118], 0x36313050: _ShmFormat_str[715:719], 0x36313259: _ShmFormat_str[522:526], 0x36313459: _ShmFormat_str[534:538], 0x36314742: _ShmFormat_str[164:170], 0x36314752: _ShmFormat_str[158:164], 0x36315559: _ShmFormat_str[390:396], 0x3631564e: _ShmFormat_str[346:350], 0x36315659: _ShmFormat_str[396:402], 0x36335658: _ShmFormat_str[549:564], 0x38305559: _ShmFormat_str[592:603], 0x38344241: _ShmFormat_str[787:799], 0x38344258: _ShmFormat_str[763:775], 0x38345241: _ShmFormat_str[775:787], 0x38345258: _ShmFormat_str[751:763], 0x38345658: _ShmFormat_str[564:576], 0x38384752: _ShmFormat_str[419:423], 0x38385247: _ShmFormat_str[423:427], 0x38413542: _ShmFormat_str[686:695], 0x38413552: _ShmFormat_str[677:686], 0x38413842: _ShmFormat_str[668:677], 0x38413852: _ShmFormat_str[659:668], 0x38414258: _ShmFormat_str[626:637], 0x38415258: _ShmFormat_str[615:626], 0x38415842: _ShmFormat_str[648:659], 0x38415852: _ShmFormat_str[637:648], 0x38424752: _ShmFormat_str[18:24], 0x38524742: _ShmFormat_str[24:30], 0x39555659: _ShmFormat_str[360:366], 0x39565559: _ShmFormat_str[354:360], 0x48344241: _ShmFormat_str[478:491], 0x48344258: _ShmFormat_str[452:465], 0x48345241: _ShmFormat_str[465:478], 0x48345258: _ShmFormat_str[439:452], 0x55595659: _ShmFormat_str[322:326], 0x56555941: _ShmFormat_str[334:338], 0x56555958: _ShmFormat_str[491:499], 0x56595559: _ShmFormat_str[318:322], 0x59555641: _ShmFormat_str[825:833], 0x59555658: _ShmFormat_str[833:841], 0x59555956: _ShmFormat_str[330:334], 0x59565955: _ShmFormat_str[326:330], 1: _ShmFormat_str[8:16]}

func (x ShmFormat) String() string {
	if str, ok := _ShmFormat_map[x]; ok {
		return str
	}
	return fmt.Sprintf("ShmFormat(%d)", x)
}

// # Create a shm pool
//
// Create a new wl_shm_pool object.
//
// The pool can be used to create shared memory based buffer
// objects.  The server will mmap size bytes of the passed file
// descriptor, to use as backing memory for the pool.
func (o *Shm) CreatePool(fd int, size int32) ShmPool {
	var _buf [4096]byte
	var _fd [1]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &ShmPoolInterface)
	id_Id := id_Obj.GetId()
	id := (ShmPool)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	_fd[0] = fd
	binary.NativeEndian.PutUint32(_buf[n:], uint32(size))
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Release the shm object
//
// Using this request a client can tell the server that it is not going to
// use the shm object anymore.
//
// Objects created via this interface remain unaffected.
func (o *Shm) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Content for a wl_surface
//
// A buffer provides the content for a wl_surface. Buffers are
// created through factory interfaces such as wl_shm, wp_linux_buffer_params
// (from the linux-dmabuf protocol extension) or similar. It has a width and
// a height and can be attached to a wl_surface, but the mechanism by which a
// client provides and updates the contents is defined by the buffer factory
// interface.
//
// Color channels are assumed to be electrical rather than optical (in other
// words, encoded with a transfer function) unless otherwise specified. If
// the buffer uses a format that has an alpha channel, the alpha channel is
// assumed to be premultiplied into the electrical color channel values
// (after transfer function encoding) unless otherwise specified.
//
// Note, because wl_buffer objects are created from multiple independent
// factory interfaces, the wl_buffer interface is frozen at version 1.
type Buffer Object

// Note: Do not modify this variable.
var BufferInterface = Interface{
	Dispatch: dispatchBuffer,
	NumFd:    numFdsBuffer,
	ErrorStr: errorStrBuffer,
	Name:     "wl_buffer",
}

// SetListener sets the event listener for the Buffer. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Buffer) SetListener(listener BufferListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchBuffer(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(BufferListener)

	switch op {
	case 0:
		return dispatchBufferRelease(obj, listener, msg, fd)
	}
	return nil
}

func numFdsBuffer(op uint16) (int, error) {
	if op >= 1 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchBufferRelease(obj Object, listener BufferListener, msg []byte, fd []int) error {
	listener.Release()
	return nil
}

func errorStrBuffer(code uint32) string {
	return fmt.Sprintf("invalid BufferError(%d)", code)
}

type BufferListener interface {
	// # Compositor releases buffer
	//
	// Sent when this wl_buffer is no longer used by the compositor.
	// The client is now free to reuse or destroy this buffer and its
	// backing storage.
	//
	// If a client receives a release event before the frame callback
	// requested in the same wl_surface.commit that attaches this
	// wl_buffer to a surface, then the client is immediately free to
	// reuse the buffer and its backing storage, and does not need a
	// second buffer for the next surface content update. Typically
	// this is possible, when the compositor maintains a copy of the
	// wl_surface contents, e.g. as a GL texture. This is an important
	// optimization for GL(ES) compositors with wl_shm clients.
	Release()
}

// # Destroy a buffer
//
// Destroy a buffer. If and how you need to release the backing
// storage is defined by the buffer factory interface.
//
// For possible side-effects to a surface, see wl_surface.attach.
func (o *Buffer) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Offer to transfer data
//
// A wl_data_offer represents a piece of data offered for transfer
// by another client (the source client).  It is used by the
// copy-and-paste and drag-and-drop mechanisms.  The offer
// describes the different mime types that the data can be
// converted to and provides the mechanism for transferring the
// data directly from the source client.
type DataOffer Object

// Note: Do not modify this variable.
var DataOfferInterface = Interface{
	Dispatch: dispatchDataOffer,
	NumFd:    numFdsDataOffer,
	ErrorStr: errorStrDataOffer,
	Name:     "wl_data_offer",
}

// SetListener sets the event listener for the DataOffer. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *DataOffer) SetListener(listener DataOfferListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchDataOffer(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(DataOfferListener)

	switch op {
	case 0:
		return dispatchDataOfferOffer(obj, listener, msg, fd)
	case 1:
		return dispatchDataOfferSourceActions(obj, listener, msg, fd)
	case 2:
		return dispatchDataOfferAction(obj, listener, msg, fd)
	}
	return nil
}

func numFdsDataOffer(op uint16) (int, error) {
	if op >= 3 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchDataOfferOffer(obj Object, listener DataOfferListener, msg []byte, fd []int) error {
	n := uint32(8)
	argMimeType_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argMimeType_l == 0 {
		return ErrZeroLength
	}
	argMimeType_lr := (argMimeType_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argMimeType_lr {
		return ErrShortMessage
	}
	argMimeType := string(msg[n+4 : n+3+argMimeType_lr])
	n += 4 + argMimeType_lr
	listener.Offer(argMimeType)
	return nil
}

func dispatchDataOfferSourceActions(obj Object, listener DataOfferListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argSourceActions := binary.NativeEndian.Uint32(msg[8:12])
	listener.SourceActions(DataDeviceManagerDndAction(argSourceActions))
	return nil
}

func dispatchDataOfferAction(obj Object, listener DataOfferListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argDndAction := binary.NativeEndian.Uint32(msg[8:12])
	listener.Action(DataDeviceManagerDndAction(argDndAction))
	return nil
}

func errorStrDataOffer(code uint32) string {
	return DataOfferError(code).String()
}

type DataOfferListener interface {
	// # Advertise offered mime type
	//
	// Sent immediately after creating the wl_data_offer object.  One
	// event per offered mime type.
	Offer(mimeType string)

	// # Notify the source-side available actions
	//
	// This event indicates the actions offered by the data source. It
	// will be sent immediately after creating the wl_data_offer object,
	// or anytime the source side changes its offered actions through
	// wl_data_source.set_actions.
	SourceActions(sourceActions DataDeviceManagerDndAction)

	// # Notify the selected action
	//
	// This event indicates the action selected by the compositor after
	// matching the source/destination side actions. Only one action (or
	// none) will be offered here.
	//
	// This event can be emitted multiple times during the drag-and-drop
	// operation in response to destination side action changes through
	// wl_data_offer.set_actions.
	//
	// This event will no longer be emitted after wl_data_device.drop
	// happened on the drag-and-drop destination, the client must
	// honor the last action received, or the last preferred one set
	// through wl_data_offer.set_actions when handling an "ask" action.
	//
	// Compositors may also change the selected action on the fly, mainly
	// in response to keyboard modifier changes during the drag-and-drop
	// operation.
	//
	// The most recent action received is always the valid one. Prior to
	// receiving wl_data_device.drop, the chosen action may change (e.g.
	// due to keyboard modifiers being pressed). At the time of receiving
	// wl_data_device.drop the drag-and-drop destination must honor the
	// last action received.
	//
	// Action changes may still happen after wl_data_device.drop,
	// especially on "ask" actions, where the drag-and-drop destination
	// may choose another action afterwards. Action changes happening
	// at this stage are always the result of inter-client negotiation, the
	// compositor shall no longer be able to induce a different action.
	//
	// Upon "ask" actions, it is expected that the drag-and-drop destination
	// may potentially choose a different action and/or mime type,
	// based on wl_data_offer.source_actions and finally chosen by the
	// user (e.g. popping up a menu with the available options). The
	// final wl_data_offer.set_actions and wl_data_offer.accept requests
	// must happen before the call to wl_data_offer.finish.
	Action(dndAction DataDeviceManagerDndAction)
}

type DataOfferError int32

const DataOfferErrorSince int = 0

const (
	DataOfferErrorInvalidFinish     DataOfferError = 0 // Finish request was called untimely
	DataOfferErrorInvalidActionMask DataOfferError = 1 // Action mask contains invalid values
	DataOfferErrorInvalidAction     DataOfferError = 2 // Action argument has an invalid value
	DataOfferErrorInvalidOffer      DataOfferError = 3 // Offer doesn't accept this request
)

const _DataOfferError_str = "invalid_finishinvalid_action_maskinvalid_actioninvalid_offer"

var _DataOfferError_idx = [...]uint8{0, 14, 33, 47, 60}

func (x DataOfferError) String() string {
	if x < 0 || x >= DataOfferError(len(_DataOfferError_idx)-1) {
		return fmt.Sprintf("DataOfferError(%d)", x)
	}
	return _DataOfferError_str[_DataOfferError_idx[x]:_DataOfferError_idx[x+1]]
}

// # Accept one of the offered mime types
//
// Indicate that the client can accept the given mime type, or
// NULL for not accepted.
//
// For objects of version 2 or older, this request is used by the
// client to give feedback whether the client can receive the given
// mime type, or NULL if none is accepted; the feedback does not
// determine whether the drag-and-drop operation succeeds or not.
//
// For objects of version 3 or newer, this request determines the
// final result of the drag-and-drop operation. If the end result
// is that no mime types were accepted, the drag-and-drop operation
// will be cancelled and the corresponding drag source will receive
// wl_data_source.cancelled. Clients may still use this event in
// conjunction with wl_data_source.action for feedback.
func (o *DataOffer) Accept(serial uint32, mimeType string) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(len(mimeType)))
	copy(_buf[n+4:], mimeType)
	n += 4 + ((len(mimeType) + 4) & ^0x3)
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Request that the data is transferred
//
// To transfer the offered data, the client issues this request
// and indicates the mime type it wants to receive.  The transfer
// happens through the passed file descriptor (typically created
// with the pipe system call).  The source client writes the data
// in the mime type representation requested and then closes the
// file descriptor.
//
// The receiving client reads from the read end of the pipe until
// EOF and then closes its end, at which point the transfer is
// complete.
//
// This request may happen multiple times for different mime types,
// both before and after wl_data_device.drop. Drag-and-drop destination
// clients may preemptively fetch data or examine it more closely to
// determine acceptance.
func (o *DataOffer) Receive(mimeType string, fd int) {
	var _buf [4096]byte
	var _fd [1]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(len(mimeType)))
	copy(_buf[n+4:], mimeType)
	n += 4 + ((len(mimeType) + 4) & ^0x3)
	_fd[0] = fd
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Destroy data offer
//
// Destroy the data offer.
func (o *DataOffer) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # The offer will no longer be used
//
// Notifies the compositor that the drag destination successfully
// finished the drag-and-drop operation.
//
// Upon receiving this request, the compositor will emit
// wl_data_source.dnd_finished on the drag source client.
//
// It is a client error to perform other requests than
// wl_data_offer.destroy after this one. It is also an error to perform
// this request after a NULL mime type has been set in
// wl_data_offer.accept or no action was received through
// wl_data_offer.action.
//
// If wl_data_offer.finish request is received for a non drag and drop
// operation, the invalid_finish protocol error is raised.
func (o *DataOffer) Finish() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 3)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set the available/preferred drag-and-drop actions
//
// Sets the actions that the destination side client supports for
// this operation. This request may trigger the emission of
// wl_data_source.action and wl_data_offer.action events if the compositor
// needs to change the selected action.
//
// This request can be called multiple times throughout the
// drag-and-drop operation, typically in response to wl_data_device.enter
// or wl_data_device.motion events.
//
// This request determines the final result of the drag-and-drop
// operation. If the end result is that no action is accepted,
// the drag source will receive wl_data_source.cancelled.
//
// The dnd_actions argument must contain only values expressed in the
// wl_data_device_manager.dnd_actions enum, and the preferred_action
// argument must only contain one of those values set, otherwise it
// will result in a protocol error.
//
// While managing an "ask" action, the destination drag-and-drop client
// may perform further wl_data_offer.receive requests, and is expected
// to perform one last wl_data_offer.set_actions request with a preferred
// action other than "ask" (and optionally wl_data_offer.accept) before
// requesting wl_data_offer.finish, in order to convey the action selected
// by the user. If the preferred action is not in the
// wl_data_offer.source_actions mask, an error will be raised.
//
// If the "ask" action is dismissed (e.g. user cancellation), the client
// is expected to perform wl_data_offer.destroy right away.
//
// This request can only be made on drag-and-drop offers, a protocol error
// will be raised otherwise.
func (o *DataOffer) SetActions(dndActions DataDeviceManagerDndAction, preferredAction DataDeviceManagerDndAction) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(dndActions))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(preferredAction))
	n += 4
	var _hdr = uint32((n << 16) | 4)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Offer to transfer data
//
// The wl_data_source object is the source side of a wl_data_offer.
// It is created by the source client in a data transfer and
// provides a way to describe the offered data and a way to respond
// to requests to transfer the data.
type DataSource Object

// Note: Do not modify this variable.
var DataSourceInterface = Interface{
	Dispatch: dispatchDataSource,
	NumFd:    numFdsDataSource,
	ErrorStr: errorStrDataSource,
	Name:     "wl_data_source",
}

// SetListener sets the event listener for the DataSource. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *DataSource) SetListener(listener DataSourceListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

var _DataSource_fd = [...]int{0, 1, 0, 0, 0, 0}

func dispatchDataSource(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		for _, f := range fd {
			if err := unix.Close(f); err != nil {
				return err
			}
		}
		return nil
	}
	listener := listenerAny.(DataSourceListener)

	switch op {
	case 0:
		return dispatchDataSourceTarget(obj, listener, msg, fd)
	case 1:
		return dispatchDataSourceSend(obj, listener, msg, fd)
	case 2:
		return dispatchDataSourceCancelled(obj, listener, msg, fd)
	case 3:
		return dispatchDataSourceDndDropPerformed(obj, listener, msg, fd)
	case 4:
		return dispatchDataSourceDndFinished(obj, listener, msg, fd)
	case 5:
		return dispatchDataSourceAction(obj, listener, msg, fd)
	}
	return nil
}

func numFdsDataSource(op uint16) (int, error) {
	if op >= 6 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return _DataSource_fd[op], nil
}

func dispatchDataSourceTarget(obj Object, listener DataSourceListener, msg []byte, fd []int) error {
	n := uint32(8)
	argMimeType_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argMimeType_l == 0 {
		return ErrZeroLength
	}
	argMimeType_lr := (argMimeType_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argMimeType_lr {
		return ErrShortMessage
	}
	argMimeType := string(msg[n+4 : n+3+argMimeType_lr])
	n += 4 + argMimeType_lr
	listener.Target(argMimeType)
	return nil
}

func dispatchDataSourceSend(obj Object, listener DataSourceListener, msg []byte, fd []int) error {
	_ = fd[1]
	n := uint32(8)
	argMimeType_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argMimeType_l == 0 {
		return ErrZeroLength
	}
	argMimeType_lr := (argMimeType_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argMimeType_lr {
		return ErrShortMessage
	}
	argMimeType := string(msg[n+4 : n+3+argMimeType_lr])
	n += 4 + argMimeType_lr
	argFd := fd[0]
	listener.Send(argMimeType, argFd)
	return nil
}

func dispatchDataSourceCancelled(obj Object, listener DataSourceListener, msg []byte, fd []int) error {
	listener.Cancelled()
	return nil
}

func dispatchDataSourceDndDropPerformed(obj Object, listener DataSourceListener, msg []byte, fd []int) error {
	listener.DndDropPerformed()
	return nil
}

func dispatchDataSourceDndFinished(obj Object, listener DataSourceListener, msg []byte, fd []int) error {
	listener.DndFinished()
	return nil
}

func dispatchDataSourceAction(obj Object, listener DataSourceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argDndAction := binary.NativeEndian.Uint32(msg[8:12])
	listener.Action(DataDeviceManagerDndAction(argDndAction))
	return nil
}

func errorStrDataSource(code uint32) string {
	return DataSourceError(code).String()
}

type DataSourceListener interface {
	// # A target accepts an offered mime type
	//
	// Sent when a target accepts pointer_focus or motion events.  If
	// a target does not accept any of the offered types, type is NULL.
	//
	// Used for feedback during drag-and-drop.
	Target(mimeType string)

	// # Send the data
	//
	// Request for data from the client.  Send the data as the
	// specified mime type over the passed file descriptor, then
	// close it.
	Send(mimeType string, fd int)

	// # Selection was cancelled
	//
	// This data source is no longer valid. There are several reasons why
	// this could happen:
	//
	//   - The data source has been replaced by another data source.
	//   - The drag-and-drop operation was performed, but the drop destination
	//     did not accept any of the mime types offered through
	//     wl_data_source.target.
	//   - The drag-and-drop operation was performed, but the drop destination
	//     did not select any of the actions present in the mask offered through
	//     wl_data_source.action.
	//   - The drag-and-drop operation was performed but didn't happen over a
	//     surface.
	//   - The compositor cancelled the drag-and-drop operation (e.g. compositor
	//     dependent timeouts to avoid stale drag-and-drop transfers).
	//
	// The client should clean up and destroy this data source.
	//
	// For objects of version 2 or older, wl_data_source.cancelled will
	// only be emitted if the data source was replaced by another data
	// source.
	Cancelled()

	// # The drag-and-drop operation physically finished
	//
	// The user performed the drop action. This event does not indicate
	// acceptance, wl_data_source.cancelled may still be emitted afterwards
	// if the drop destination does not accept any mime type.
	//
	// However, this event might however not be received if the compositor
	// cancelled the drag-and-drop operation before this event could happen.
	//
	// Note that the data_source may still be used in the future and should
	// not be destroyed here.
	DndDropPerformed()

	// # The drag-and-drop operation concluded
	//
	// The drop destination finished interoperating with this data
	// source, so the client is now free to destroy this data source and
	// free all associated data.
	//
	// If the action used to perform the operation was "move", the
	// source can now delete the transferred data.
	DndFinished()

	// # Notify the selected action
	//
	// This event indicates the action selected by the compositor after
	// matching the source/destination side actions. Only one action (or
	// none) will be offered here.
	//
	// This event can be emitted multiple times during the drag-and-drop
	// operation, mainly in response to destination side changes through
	// wl_data_offer.set_actions, and as the data device enters/leaves
	// surfaces.
	//
	// It is only possible to receive this event after
	// wl_data_source.dnd_drop_performed if the drag-and-drop operation
	// ended in an "ask" action, in which case the final wl_data_source.action
	// event will happen immediately before wl_data_source.dnd_finished.
	//
	// Compositors may also change the selected action on the fly, mainly
	// in response to keyboard modifier changes during the drag-and-drop
	// operation.
	//
	// The most recent action received is always the valid one. The chosen
	// action may change alongside negotiation (e.g. an "ask" action can turn
	// into a "move" operation), so the effects of the final action must
	// always be applied in wl_data_offer.dnd_finished.
	//
	// Clients can trigger cursor surface changes from this point, so
	// they reflect the current action.
	Action(dndAction DataDeviceManagerDndAction)
}

type DataSourceError int32

const DataSourceErrorSince int = 0

const (
	DataSourceErrorInvalidActionMask DataSourceError = 0 // Action mask contains invalid values
	DataSourceErrorInvalidSource     DataSourceError = 1 // Source doesn't accept this request
)

const _DataSourceError_str = "invalid_action_maskinvalid_source"

var _DataSourceError_idx = [...]uint8{0, 19, 33}

func (x DataSourceError) String() string {
	if x < 0 || x >= DataSourceError(len(_DataSourceError_idx)-1) {
		return fmt.Sprintf("DataSourceError(%d)", x)
	}
	return _DataSourceError_str[_DataSourceError_idx[x]:_DataSourceError_idx[x+1]]
}

// # Add an offered mime type
//
// This request adds a mime type to the set of mime types
// advertised to targets.  Can be called several times to offer
// multiple types.
func (o *DataSource) Offer(mimeType string) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(len(mimeType)))
	copy(_buf[n+4:], mimeType)
	n += 4 + ((len(mimeType) + 4) & ^0x3)
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Destroy the data source
//
// Destroy the data source.
func (o *DataSource) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Set the available drag-and-drop actions
//
// Sets the actions that the source side client supports for this
// operation. This request may trigger wl_data_source.action and
// wl_data_offer.action events if the compositor needs to change the
// selected action.
//
// The dnd_actions argument must contain only values expressed in the
// wl_data_device_manager.dnd_actions enum, otherwise it will result
// in a protocol error.
//
// This request must be made once only, and can only be made on sources
// used in drag-and-drop, so it must be performed before
// wl_data_device.start_drag. Attempting to use the source other than
// for drag-and-drop will raise a protocol error.
func (o *DataSource) SetActions(dndActions DataDeviceManagerDndAction) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(dndActions))
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Data transfer device
//
// There is one wl_data_device per seat which can be obtained
// from the global wl_data_device_manager singleton.
//
// A wl_data_device provides access to inter-client data transfer
// mechanisms such as copy-and-paste and drag-and-drop.
type DataDevice Object

// Note: Do not modify this variable.
var DataDeviceInterface = Interface{
	Dispatch: dispatchDataDevice,
	NumFd:    numFdsDataDevice,
	ErrorStr: errorStrDataDevice,
	Name:     "wl_data_device",
}

// SetListener sets the event listener for the DataDevice. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *DataDevice) SetListener(listener DataDeviceListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchDataDevice(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(DataDeviceListener)

	switch op {
	case 0:
		return dispatchDataDeviceDataOffer(obj, listener, msg, fd)
	case 1:
		return dispatchDataDeviceEnter(obj, listener, msg, fd)
	case 2:
		return dispatchDataDeviceLeave(obj, listener, msg, fd)
	case 3:
		return dispatchDataDeviceMotion(obj, listener, msg, fd)
	case 4:
		return dispatchDataDeviceDrop(obj, listener, msg, fd)
	case 5:
		return dispatchDataDeviceSelection(obj, listener, msg, fd)
	}
	return nil
}

func numFdsDataDevice(op uint16) (int, error) {
	if op >= 6 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchDataDeviceDataOffer(obj Object, listener DataDeviceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argId := obj.MakeChild(binary.NativeEndian.Uint32(msg[8:12]), &DataOfferInterface)
	listener.DataOffer(DataOffer(argId))
	return nil
}

func dispatchDataDeviceEnter(obj Object, listener DataDeviceListener, msg []byte, fd []int) error {
	if len(msg) < 28 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argSurface, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[12:16]))
	if !ok {
		return ErrInvalidObject
	}
	argX := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	argY := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[20:24]))) / 256.0
	argId, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[24:28]))
	if !ok {
		return ErrInvalidObject
	}
	listener.Enter(argSerial, Surface(argSurface), argX, argY, DataOffer(argId))
	return nil
}

func dispatchDataDeviceLeave(obj Object, listener DataDeviceListener, msg []byte, fd []int) error {
	listener.Leave()
	return nil
}

func dispatchDataDeviceMotion(obj Object, listener DataDeviceListener, msg []byte, fd []int) error {
	if len(msg) < 20 {
		return ErrShortMessage
	}
	argTime := binary.NativeEndian.Uint32(msg[8:12])
	argX := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[12:16]))) / 256.0
	argY := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	listener.Motion(argTime, argX, argY)
	return nil
}

func dispatchDataDeviceDrop(obj Object, listener DataDeviceListener, msg []byte, fd []int) error {
	listener.Drop()
	return nil
}

func dispatchDataDeviceSelection(obj Object, listener DataDeviceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argId, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[8:12]))
	if !ok {
		return ErrInvalidObject
	}
	listener.Selection(DataOffer(argId))
	return nil
}

func errorStrDataDevice(code uint32) string {
	return DataDeviceError(code).String()
}

type DataDeviceListener interface {
	// # Introduce a new wl_data_offer
	//
	// The data_offer event introduces a new wl_data_offer object,
	// which will subsequently be used in either the
	// data_device.enter event (for drag-and-drop) or the
	// data_device.selection event (for selections).  Immediately
	// following the data_device.data_offer event, the new data_offer
	// object will send out data_offer.offer events to describe the
	// mime types it offers.
	DataOffer(id DataOffer)

	// # Initiate drag-and-drop session
	//
	// This event is sent when an active drag-and-drop pointer enters
	// a surface owned by the client.  The position of the pointer at
	// enter time is provided by the x and y arguments, in surface-local
	// coordinates.
	Enter(serial uint32, surface Surface, x float64, y float64, id DataOffer)

	// # End drag-and-drop session
	//
	// This event is sent when the drag-and-drop pointer leaves the
	// surface and the session ends.  The client must destroy the
	// wl_data_offer introduced at enter time at this point.
	Leave()

	// # Drag-and-drop session motion
	//
	// This event is sent when the drag-and-drop pointer moves within
	// the currently focused surface. The new position of the pointer
	// is provided by the x and y arguments, in surface-local
	// coordinates.
	Motion(time uint32, x float64, y float64)

	// # End drag-and-drop session successfully
	//
	// The event is sent when a drag-and-drop operation is ended
	// because the implicit grab is removed.
	//
	// The drag-and-drop destination is expected to honor the last action
	// received through wl_data_offer.action, if the resulting action is
	// "copy" or "move", the destination can still perform
	// wl_data_offer.receive requests, and is expected to end all
	// transfers with a wl_data_offer.finish request.
	//
	// If the resulting action is "ask", the action will not be considered
	// final. The drag-and-drop destination is expected to perform one last
	// wl_data_offer.set_actions request, or wl_data_offer.destroy in order
	// to cancel the operation.
	Drop()

	// # Advertise new selection
	//
	// The selection event is sent out to notify the client of a new
	// wl_data_offer for the selection for this device.  The
	// data_device.data_offer and the data_offer.offer events are
	// sent out immediately before this event to introduce the data
	// offer object.  The selection event is sent to a client
	// immediately before receiving keyboard focus and when a new
	// selection is set while the client has keyboard focus.  The
	// data_offer is valid until a new data_offer or NULL is received
	// or until the client loses keyboard focus.  Switching surface with
	// keyboard focus within the same client doesn't mean a new selection
	// will be sent.  The client must destroy the previous selection
	// data_offer, if any, upon receiving this event.
	Selection(id DataOffer)
}

type DataDeviceError int32

const DataDeviceErrorSince int = 0

const (
	DataDeviceErrorRole       DataDeviceError = 0 // Given wl_surface has another role
	DataDeviceErrorUsedSource DataDeviceError = 1 // Source has already been used
)

const _DataDeviceError_str = "roleused_source"

var _DataDeviceError_idx = [...]uint8{0, 4, 15}

func (x DataDeviceError) String() string {
	if x < 0 || x >= DataDeviceError(len(_DataDeviceError_idx)-1) {
		return fmt.Sprintf("DataDeviceError(%d)", x)
	}
	return _DataDeviceError_str[_DataDeviceError_idx[x]:_DataDeviceError_idx[x+1]]
}

// # Start drag-and-drop operation
//
// This request asks the compositor to start a drag-and-drop
// operation on behalf of the client.
//
// The source argument is the data source that provides the data
// for the eventual data transfer. If source is NULL, enter, leave
// and motion events are sent only to the client that initiated the
// drag and the client is expected to handle the data passing
// internally. If source is destroyed, the drag-and-drop session will be
// cancelled.
//
// The origin surface is the surface where the drag originates and
// the client must have an active implicit grab that matches the
// serial.
//
// The icon surface is an optional (can be NULL) surface that
// provides an icon to be moved around with the cursor.  Initially,
// the top-left corner of the icon surface is placed at the cursor
// hotspot, but subsequent wl_surface.offset requests can move the
// relative position. Attach requests must be confirmed with
// wl_surface.commit as usual. The icon surface is given the role of
// a drag-and-drop icon. If the icon surface already has another role,
// it raises a protocol error.
//
// The input region is ignored for wl_surfaces with the role of a
// drag-and-drop icon.
//
// The given source may not be used in any further set_selection or
// start_drag requests. Attempting to reuse a previously-used source
// may send a used_source error.
func (o *DataDevice) StartDrag(source DataSource, origin Surface, icon Surface, serial uint32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	source_Id := (*Object)(&source).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], source_Id)
	n += 4
	origin_Id := (*Object)(&origin).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], origin_Id)
	n += 4
	icon_Id := (*Object)(&icon).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], icon_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Copy data to the selection
//
// This request asks the compositor to set the selection
// to the data from the source on behalf of the client.
//
// To unset the selection, set the source to NULL.
//
// The given source may not be used in any further set_selection or
// start_drag requests. Attempting to reuse a previously-used source
// may send a used_source error.
func (o *DataDevice) SetSelection(source DataSource, serial uint32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	source_Id := (*Object)(&source).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], source_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Destroy data device
//
// This request destroys the data device.
func (o *DataDevice) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Data transfer interface
//
// The wl_data_device_manager is a singleton global object that
// provides access to inter-client data transfer mechanisms such as
// copy-and-paste and drag-and-drop.  These mechanisms are tied to
// a wl_seat and this interface lets a client get a wl_data_device
// corresponding to a wl_seat.
//
// Depending on the version bound, the objects created from the bound
// wl_data_device_manager object will have different requirements for
// functioning properly. See wl_data_source.set_actions,
// wl_data_offer.accept and wl_data_offer.finish for details.
type DataDeviceManager Object

// Note: Do not modify this variable.
var DataDeviceManagerInterface = Interface{Name: "data_device_manager"}

// Destroy renders the DataDeviceManager inert and prepares to recycle its ID.
func (o *DataDeviceManager) Destroy() {
	obj := (*Object)(o)
	obj.Destroy()
}

// # Drag and drop actions
//
// This is a bitmask of the available/preferred actions in a
// drag-and-drop operation.
//
// In the compositor, the selected action is a result of matching the
// actions offered by the source and destination sides.  "action" events
// with a "none" action will be sent to both source and destination if
// there is no match. All further checks will effectively happen on
// (source actions ∩ destination actions).
//
// In addition, compositors may also pick different actions in
// reaction to key modifiers being pressed. One common design that
// is used in major toolkits (and the behavior recommended for
// compositors) is:
//
// - If no modifiers are pressed, the first match (in bit order)
//   will be used.
// - Pressing Shift selects "move", if enabled in the mask.
// - Pressing Control selects "copy", if enabled in the mask.
//
// Behavior beyond that is considered implementation-dependent.
// Compositors may for example bind other modifiers (like Alt/Meta)
// or drags initiated with other buttons than BTN_LEFT to specific
// actions (e.g. "ask").
type DataDeviceManagerDndAction uint32

const DataDeviceManagerDndActionSince int = 3

const (
	DataDeviceManagerDndActionNone DataDeviceManagerDndAction = 0 // No action
	DataDeviceManagerDndActionCopy DataDeviceManagerDndAction = 1 // Copy action
	DataDeviceManagerDndActionMove DataDeviceManagerDndAction = 2 // Move action
	DataDeviceManagerDndActionAsk  DataDeviceManagerDndAction = 4 // Ask action
)

func (x DataDeviceManagerDndAction) String() string {
	return fmt.Sprintf("DataDeviceManagerDndAction(%x)", uint32(x))
}

// # Create a new data source
//
// Create a new data source.
func (o *DataDeviceManager) CreateDataSource() DataSource {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &DataSourceInterface)
	id_Id := id_Obj.GetId()
	id := (DataSource)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Create a new data device
//
// Create a new data device for a given seat.
func (o *DataDeviceManager) GetDataDevice(seat Seat) DataDevice {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &DataDeviceInterface)
	id_Id := id_Obj.GetId()
	id := (DataDevice)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	seat_Id := (*Object)(&seat).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], seat_Id)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Create desktop-style surfaces
//
// This interface is implemented by servers that provide
// desktop-style user interfaces.
//
// It allows clients to associate a wl_shell_surface with
// a basic surface.
//
// Note! This protocol is deprecated and not intended for production use.
// For desktop-style user interfaces, use xdg_shell. Compositors and clients
// should not implement this interface.
type Shell Object

// Note: Do not modify this variable.
var ShellInterface = Interface{Name: "shell"}

// Destroy renders the Shell inert and prepares to recycle its ID.
func (o *Shell) Destroy() {
	obj := (*Object)(o)
	obj.Destroy()
}

type ShellError int32

const ShellErrorSince int = 0

const (
	ShellErrorRole ShellError = 0 // Given wl_surface has another role
)

const _ShellError_str = "role"

var _ShellError_idx = [...]uint8{0, 4}

func (x ShellError) String() string {
	if x < 0 || x >= ShellError(len(_ShellError_idx)-1) {
		return fmt.Sprintf("ShellError(%d)", x)
	}
	return _ShellError_str[_ShellError_idx[x]:_ShellError_idx[x+1]]
}

// # Create a shell surface from a surface
//
// Create a shell surface for an existing surface. This gives
// the wl_surface the role of a shell surface. If the wl_surface
// already has another role, it raises a protocol error.
//
// Only one shell surface can be associated with a given surface.
func (o *Shell) GetShellSurface(surface Surface) ShellSurface {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &ShellSurfaceInterface)
	id_Id := id_Obj.GetId()
	id := (ShellSurface)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	surface_Id := (*Object)(&surface).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], surface_Id)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Desktop-style metadata interface
//
// An interface that may be implemented by a wl_surface, for
// implementations that provide a desktop-style user interface.
//
// It provides requests to treat surfaces like toplevel, fullscreen
// or popup windows, move, resize or maximize them, associate
// metadata like title and class, etc.
//
// On the server side the object is automatically destroyed when
// the related wl_surface is destroyed. On the client side,
// wl_shell_surface_destroy() must be called before destroying
// the wl_surface object.
type ShellSurface Object

// Note: Do not modify this variable.
var ShellSurfaceInterface = Interface{
	Dispatch: dispatchShellSurface,
	NumFd:    numFdsShellSurface,
	ErrorStr: errorStrShellSurface,
	Name:     "wl_shell_surface",
}

// Destroy renders the ShellSurface inert and prepares to recycle its ID.
func (o *ShellSurface) Destroy() {
	obj := (*Object)(o)
	obj.Destroy()
}

// SetListener sets the event listener for the ShellSurface. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *ShellSurface) SetListener(listener ShellSurfaceListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchShellSurface(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(ShellSurfaceListener)

	switch op {
	case 0:
		return dispatchShellSurfacePing(obj, listener, msg, fd)
	case 1:
		return dispatchShellSurfaceConfigure(obj, listener, msg, fd)
	case 2:
		return dispatchShellSurfacePopupDone(obj, listener, msg, fd)
	}
	return nil
}

func numFdsShellSurface(op uint16) (int, error) {
	if op >= 3 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchShellSurfacePing(obj Object, listener ShellSurfaceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	listener.Ping(argSerial)
	return nil
}

func dispatchShellSurfaceConfigure(obj Object, listener ShellSurfaceListener, msg []byte, fd []int) error {
	if len(msg) < 20 {
		return ErrShortMessage
	}
	argEdges := binary.NativeEndian.Uint32(msg[8:12])
	argWidth := int32(binary.NativeEndian.Uint32(msg[12:16]))
	argHeight := int32(binary.NativeEndian.Uint32(msg[16:20]))
	listener.Configure(ShellSurfaceResize(argEdges), argWidth, argHeight)
	return nil
}

func dispatchShellSurfacePopupDone(obj Object, listener ShellSurfaceListener, msg []byte, fd []int) error {
	listener.PopupDone()
	return nil
}

func errorStrShellSurface(code uint32) string {
	return fmt.Sprintf("invalid ShellSurfaceError(%d)", code)
}

type ShellSurfaceListener interface {
	// # Ping client
	//
	// Ping a client to check if it is receiving events and sending
	// requests. A client is expected to reply with a pong request.
	Ping(serial uint32)

	// # Suggest resize
	//
	// The configure event asks the client to resize its surface.
	//
	// The size is a hint, in the sense that the client is free to
	// ignore it if it doesn't resize, pick a smaller size (to
	// satisfy aspect ratio or resize in steps of NxM pixels).
	//
	// The edges parameter provides a hint about how the surface
	// was resized. The client may use this information to decide
	// how to adjust its content to the new size (e.g. a scrolling
	// area might adjust its content position to leave the viewable
	// content unmoved).
	//
	// The client is free to dismiss all but the last configure
	// event it received.
	//
	// The width and height arguments specify the size of the window
	// in surface-local coordinates.
	Configure(edges ShellSurfaceResize, width int32, height int32)

	// # Popup interaction is done
	//
	// The popup_done event is sent out when a popup grab is broken,
	// that is, when the user clicks a surface that doesn't belong
	// to the client owning the popup surface.
	PopupDone()
}

// # Edge values for resizing
//
// These values are used to indicate which edge of a surface
// is being dragged in a resize operation. The server may
// use this information to adapt its behavior, e.g. choose
// an appropriate cursor image.
type ShellSurfaceResize uint32

const ShellSurfaceResizeSince int = 0

const (
	ShellSurfaceResizeNone        ShellSurfaceResize = 0  // No edge
	ShellSurfaceResizeTop         ShellSurfaceResize = 1  // Top edge
	ShellSurfaceResizeBottom      ShellSurfaceResize = 2  // Bottom edge
	ShellSurfaceResizeLeft        ShellSurfaceResize = 4  // Left edge
	ShellSurfaceResizeTopLeft     ShellSurfaceResize = 5  // Top and left edges
	ShellSurfaceResizeBottomLeft  ShellSurfaceResize = 6  // Bottom and left edges
	ShellSurfaceResizeRight       ShellSurfaceResize = 8  // Right edge
	ShellSurfaceResizeTopRight    ShellSurfaceResize = 9  // Top and right edges
	ShellSurfaceResizeBottomRight ShellSurfaceResize = 10 // Bottom and right edges
)

func (x ShellSurfaceResize) String() string {
	return fmt.Sprintf("ShellSurfaceResize(%x)", uint32(x))
}

// # Details of transient behaviour
//
// These flags specify details of the expected behaviour
// of transient surfaces. Used in the set_transient request.
type ShellSurfaceTransient uint32

const ShellSurfaceTransientSince int = 0

const (
	ShellSurfaceTransientInactive ShellSurfaceTransient = 0x1 // Do not set keyboard focus
)

func (x ShellSurfaceTransient) String() string {
	return fmt.Sprintf("ShellSurfaceTransient(%x)", uint32(x))
}

// # Different method to set the surface fullscreen
//
// Hints to indicate to the compositor how to deal with a conflict
// between the dimensions of the surface and the dimensions of the
// output. The compositor is free to ignore this parameter.
type ShellSurfaceFullscreenMethod int32

const ShellSurfaceFullscreenMethodSince int = 0

const (
	ShellSurfaceFullscreenMethodDefault ShellSurfaceFullscreenMethod = 0 // No preference, apply default policy
	ShellSurfaceFullscreenMethodScale   ShellSurfaceFullscreenMethod = 1 // Scale, preserve the surface's aspect ratio and center on output
	ShellSurfaceFullscreenMethodDriver  ShellSurfaceFullscreenMethod = 2 // Switch output mode to the smallest mode that can fit the surface, add black borders to compensate size mismatch
	ShellSurfaceFullscreenMethodFill    ShellSurfaceFullscreenMethod = 3 // No upscaling, center on output and add black borders to compensate size mismatch
)

const _ShellSurfaceFullscreenMethod_str = "defaultscaledriverfill"

var _ShellSurfaceFullscreenMethod_idx = [...]uint8{0, 7, 12, 18, 22}

func (x ShellSurfaceFullscreenMethod) String() string {
	if x < 0 || x >= ShellSurfaceFullscreenMethod(len(_ShellSurfaceFullscreenMethod_idx)-1) {
		return fmt.Sprintf("ShellSurfaceFullscreenMethod(%d)", x)
	}
	return _ShellSurfaceFullscreenMethod_str[_ShellSurfaceFullscreenMethod_idx[x]:_ShellSurfaceFullscreenMethod_idx[x+1]]
}

// # Respond to a ping event
//
// A client must respond to a ping event with a pong request or
// the client may be deemed unresponsive.
func (o *ShellSurface) Pong(serial uint32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Start an interactive move
//
// Start a pointer-driven move of the surface.
//
// This request must be used in response to a button press event.
// The server may ignore move requests depending on the state of
// the surface (e.g. fullscreen or maximized).
func (o *ShellSurface) Move(seat Seat, serial uint32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	seat_Id := (*Object)(&seat).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], seat_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Start an interactive resize
//
// Start a pointer-driven resizing of the surface.
//
// This request must be used in response to a button press event.
// The server may ignore resize requests depending on the state of
// the surface (e.g. fullscreen or maximized).
func (o *ShellSurface) Resize(seat Seat, serial uint32, edges ShellSurfaceResize) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	seat_Id := (*Object)(&seat).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], seat_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(edges))
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Make the surface a toplevel surface
//
// Map the surface as a toplevel surface.
//
// A toplevel surface is not fullscreen, maximized or transient.
func (o *ShellSurface) SetToplevel() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 3)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Make the surface a transient surface
//
// Map the surface relative to an existing surface.
//
// The x and y arguments specify the location of the upper left
// corner of the surface relative to the upper left corner of the
// parent surface, in surface-local coordinates.
//
// The flags argument controls details of the transient behaviour.
func (o *ShellSurface) SetTransient(parent Surface, x int32, y int32, flags ShellSurfaceTransient) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	parent_Id := (*Object)(&parent).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], parent_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(flags))
	n += 4
	var _hdr = uint32((n << 16) | 4)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Make the surface a fullscreen surface
//
// Map the surface as a fullscreen surface.
//
// If an output parameter is given then the surface will be made
// fullscreen on that output. If the client does not specify the
// output then the compositor will apply its policy - usually
// choosing the output on which the surface has the biggest surface
// area.
//
// The client may specify a method to resolve a size conflict
// between the output size and the surface size - this is provided
// through the method parameter.
//
// The framerate parameter is used only when the method is set
// to "driver", to indicate the preferred framerate. A value of 0
// indicates that the client does not care about framerate.  The
// framerate is specified in mHz, that is framerate of 60000 is 60Hz.
//
// A method of "scale" or "driver" implies a scaling operation of
// the surface, either via a direct scaling operation or a change of
// the output mode. This will override any kind of output scaling, so
// that mapping a surface with a buffer size equal to the mode can
// fill the screen independent of buffer_scale.
//
// A method of "fill" means we don't scale up the buffer, however
// any output scale is applied. This means that you may run into
// an edge case where the application maps a buffer with the same
// size of the output mode but buffer_scale 1 (thus making a
// surface larger than the output). In this case it is allowed to
// downscale the results to fit the screen.
//
// The compositor must reply to this request with a configure event
// with the dimensions for the output on which the surface will
// be made fullscreen.
func (o *ShellSurface) SetFullscreen(method ShellSurfaceFullscreenMethod, framerate uint32, output Output) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(method))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], framerate)
	n += 4
	output_Id := (*Object)(&output).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], output_Id)
	n += 4
	var _hdr = uint32((n << 16) | 5)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Make the surface a popup surface
//
// Map the surface as a popup.
//
// A popup surface is a transient surface with an added pointer
// grab.
//
// An existing implicit grab will be changed to owner-events mode,
// and the popup grab will continue after the implicit grab ends
// (i.e. releasing the mouse button does not cause the popup to
// be unmapped).
//
// The popup grab continues until the window is destroyed or a
// mouse button is pressed in any other client's window. A click
// in any of the client's surfaces is reported as normal, however,
// clicks in other clients' surfaces will be discarded and trigger
// the callback.
//
// The x and y arguments specify the location of the upper left
// corner of the surface relative to the upper left corner of the
// parent surface, in surface-local coordinates.
func (o *ShellSurface) SetPopup(seat Seat, serial uint32, parent Surface, x int32, y int32, flags ShellSurfaceTransient) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	seat_Id := (*Object)(&seat).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], seat_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	parent_Id := (*Object)(&parent).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], parent_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(flags))
	n += 4
	var _hdr = uint32((n << 16) | 6)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Make the surface a maximized surface
//
// Map the surface as a maximized surface.
//
// If an output parameter is given then the surface will be
// maximized on that output. If the client does not specify the
// output then the compositor will apply its policy - usually
// choosing the output on which the surface has the biggest surface
// area.
//
// The compositor will reply with a configure event telling
// the expected new surface size. The operation is completed
// on the next buffer attach to this surface.
//
// A maximized surface typically fills the entire output it is
// bound to, except for desktop elements such as panels. This is
// the main difference between a maximized shell surface and a
// fullscreen shell surface.
//
// The details depend on the compositor implementation.
func (o *ShellSurface) SetMaximized(output Output) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	output_Id := (*Object)(&output).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], output_Id)
	n += 4
	var _hdr = uint32((n << 16) | 7)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set surface title
//
// Set a short title for the surface.
//
// This string may be used to identify the surface in a task bar,
// window list, or other user interface elements provided by the
// compositor.
//
// The string must be encoded in UTF-8.
func (o *ShellSurface) SetTitle(title string) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(len(title)))
	copy(_buf[n+4:], title)
	n += 4 + ((len(title) + 4) & ^0x3)
	var _hdr = uint32((n << 16) | 8)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set surface class
//
// Set a class for the surface.
//
// The surface class identifies the general class of applications
// to which the surface belongs. A common convention is to use the
// file name (or the full path if it is a non-standard location) of
// the application's .desktop file as the class.
func (o *ShellSurface) SetClass(class string) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(len(class)))
	copy(_buf[n+4:], class)
	n += 4 + ((len(class) + 4) & ^0x3)
	var _hdr = uint32((n << 16) | 9)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # An onscreen surface
//
// A surface is a rectangular area that may be displayed on zero
// or more outputs, and shown any number of times at the compositor's
// discretion. They can present wl_buffers, receive user input, and
// define a local coordinate system.
//
// The size of a surface (and relative positions on it) is described
// in surface-local coordinates, which may differ from the buffer
// coordinates of the pixel content, in case a buffer_transform
// or a buffer_scale is used.
//
// A surface without a "role" is fairly useless: a compositor does
// not know where, when or how to present it. The role is the
// purpose of a wl_surface. Examples of roles are a cursor for a
// pointer (as set by wl_pointer.set_cursor), a drag icon
// (wl_data_device.start_drag), a sub-surface
// (wl_subcompositor.get_subsurface), and a window as defined by a
// shell protocol (e.g. wl_shell.get_shell_surface).
//
// A surface can have only one role at a time. Initially a
// wl_surface does not have a role. Once a wl_surface is given a
// role, it is set permanently for the whole lifetime of the
// wl_surface object. Giving the current role again is allowed,
// unless explicitly forbidden by the relevant interface
// specification.
//
// Surface roles are given by requests in other interfaces such as
// wl_pointer.set_cursor. The request should explicitly mention
// that this request gives a role to a wl_surface. Often, this
// request also creates a new protocol object that represents the
// role and adds additional functionality to wl_surface. When a
// client wants to destroy a wl_surface, they must destroy this role
// object before the wl_surface, otherwise a defunct_role_object error is
// sent.
//
// Destroying the role object does not remove the role from the
// wl_surface, but it may stop the wl_surface from "playing the role".
// For instance, if a wl_subsurface object is destroyed, the wl_surface
// it was created for will be unmapped and forget its position and
// z-order. It is allowed to create a wl_subsurface for the same
// wl_surface again, but it is not allowed to use the wl_surface as
// a cursor (cursor is a different role than sub-surface, and role
// switching is not allowed).
type Surface Object

// Note: Do not modify this variable.
var SurfaceInterface = Interface{
	Dispatch: dispatchSurface,
	NumFd:    numFdsSurface,
	ErrorStr: errorStrSurface,
	Name:     "wl_surface",
}

// SetListener sets the event listener for the Surface. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Surface) SetListener(listener SurfaceListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchSurface(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(SurfaceListener)

	switch op {
	case 0:
		return dispatchSurfaceEnter(obj, listener, msg, fd)
	case 1:
		return dispatchSurfaceLeave(obj, listener, msg, fd)
	case 2:
		return dispatchSurfacePreferredBufferScale(obj, listener, msg, fd)
	case 3:
		return dispatchSurfacePreferredBufferTransform(obj, listener, msg, fd)
	}
	return nil
}

func numFdsSurface(op uint16) (int, error) {
	if op >= 4 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchSurfaceEnter(obj Object, listener SurfaceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argOutput, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[8:12]))
	if !ok {
		return ErrInvalidObject
	}
	listener.Enter(Output(argOutput))
	return nil
}

func dispatchSurfaceLeave(obj Object, listener SurfaceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argOutput, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[8:12]))
	if !ok {
		return ErrInvalidObject
	}
	listener.Leave(Output(argOutput))
	return nil
}

func dispatchSurfacePreferredBufferScale(obj Object, listener SurfaceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argFactor := int32(binary.NativeEndian.Uint32(msg[8:12]))
	listener.PreferredBufferScale(argFactor)
	return nil
}

func dispatchSurfacePreferredBufferTransform(obj Object, listener SurfaceListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argTransform := binary.NativeEndian.Uint32(msg[8:12])
	listener.PreferredBufferTransform(OutputTransform(argTransform))
	return nil
}

func errorStrSurface(code uint32) string {
	return SurfaceError(code).String()
}

type SurfaceListener interface {
	// # Surface enters an output
	//
	// This is emitted whenever a surface's creation, movement, or resizing
	// results in some part of it being within the scanout region of an
	// output.
	//
	// Note that a surface may be overlapping with zero or more outputs.
	Enter(output Output)

	// # Surface leaves an output
	//
	// This is emitted whenever a surface's creation, movement, or resizing
	// results in it no longer having any part of it within the scanout region
	// of an output.
	//
	// Clients should not use the number of outputs the surface is on for frame
	// throttling purposes. The surface might be hidden even if no leave event
	// has been sent, and the compositor might expect new surface content
	// updates even if no enter event has been sent. The frame event should be
	// used instead.
	Leave(output Output)

	// # Preferred buffer scale for the surface
	//
	// This event indicates the preferred buffer scale for this surface. It is
	// sent whenever the compositor's preference changes.
	//
	// Before receiving this event the preferred buffer scale for this surface
	// is 1.
	//
	// It is intended that scaling aware clients use this event to scale their
	// content and use wl_surface.set_buffer_scale to indicate the scale they
	// have rendered with. This allows clients to supply a higher detail
	// buffer.
	//
	// The compositor shall emit a scale value greater than 0.
	PreferredBufferScale(factor int32)

	// # Preferred buffer transform for the surface
	//
	// This event indicates the preferred buffer transform for this surface.
	// It is sent whenever the compositor's preference changes.
	//
	// Before receiving this event the preferred buffer transform for this
	// surface is normal.
	//
	// Applying this transformation to the surface buffer contents and using
	// wl_surface.set_buffer_transform might allow the compositor to use the
	// surface buffer more efficiently.
	PreferredBufferTransform(transform OutputTransform)
}

// # wl_surface error values
//
// These errors can be emitted in response to wl_surface requests.
type SurfaceError int32

const SurfaceErrorSince int = 0

const (
	SurfaceErrorInvalidScale      SurfaceError = 0 // Buffer scale value is invalid
	SurfaceErrorInvalidTransform  SurfaceError = 1 // Buffer transform value is invalid
	SurfaceErrorInvalidSize       SurfaceError = 2 // Buffer size is invalid
	SurfaceErrorInvalidOffset     SurfaceError = 3 // Buffer offset is invalid
	SurfaceErrorDefunctRoleObject SurfaceError = 4 // Surface was destroyed before its role object
)

const _SurfaceError_str = "invalid_scaleinvalid_transforminvalid_sizeinvalid_offsetdefunct_role_object"

var _SurfaceError_idx = [...]uint8{0, 13, 30, 42, 56, 75}

func (x SurfaceError) String() string {
	if x < 0 || x >= SurfaceError(len(_SurfaceError_idx)-1) {
		return fmt.Sprintf("SurfaceError(%d)", x)
	}
	return _SurfaceError_str[_SurfaceError_idx[x]:_SurfaceError_idx[x+1]]
}

// # Delete surface
//
// Deletes the surface and invalidates its object ID.
func (o *Surface) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Set the surface contents
//
// Set a buffer as the content of this surface.
//
// The new size of the surface is calculated based on the buffer
// size transformed by the inverse buffer_transform and the
// inverse buffer_scale. This means that at commit time the supplied
// buffer size must be an integer multiple of the buffer_scale. If
// that's not the case, an invalid_size error is sent.
//
// The x and y arguments specify the location of the new pending
// buffer's upper left corner, relative to the current buffer's upper
// left corner, in surface-local coordinates. In other words, the
// x and y, combined with the new surface size define in which
// directions the surface's size changes. Setting anything other than 0
// as x and y arguments is discouraged, and should instead be replaced
// with using the separate wl_surface.offset request.
//
// When the bound wl_surface version is 5 or higher, passing any
// non-zero x or y is a protocol violation, and will result in an
// 'invalid_offset' error being raised. The x and y arguments are ignored
// and do not change the pending state. To achieve equivalent semantics,
// use wl_surface.offset.
//
// Surface contents are double-buffered state, see wl_surface.commit.
//
// The initial surface contents are void; there is no content.
// wl_surface.attach assigns the given wl_buffer as the pending
// wl_buffer. wl_surface.commit makes the pending wl_buffer the new
// surface contents, and the size of the surface becomes the size
// calculated from the wl_buffer, as described above. After commit,
// there is no pending buffer until the next attach.
//
// Committing a pending wl_buffer allows the compositor to read the
// pixels in the wl_buffer. The compositor may access the pixels at
// any time after the wl_surface.commit request. When the compositor
// will not access the pixels anymore, it will send the
// wl_buffer.release event. Only after receiving wl_buffer.release,
// the client may reuse the wl_buffer. A wl_buffer that has been
// attached and then replaced by another attach instead of committed
// will not receive a release event, and is not used by the
// compositor.
//
// If a pending wl_buffer has been committed to more than one wl_surface,
// the delivery of wl_buffer.release events becomes undefined. A well
// behaved client should not rely on wl_buffer.release events in this
// case. Alternatively, a client could create multiple wl_buffer objects
// from the same backing storage or use wp_linux_buffer_release.
//
// Destroying the wl_buffer after wl_buffer.release does not change
// the surface contents. Destroying the wl_buffer before wl_buffer.release
// is allowed as long as the underlying buffer storage isn't re-used (this
// can happen e.g. on client process termination). However, if the client
// destroys the wl_buffer before receiving the wl_buffer.release event and
// mutates the underlying buffer storage, the surface contents become
// undefined immediately.
//
// If wl_surface.attach is sent with a NULL wl_buffer, the
// following wl_surface.commit will remove the surface content.
//
// If a pending wl_buffer has been destroyed, the result is not specified.
// Many compositors are known to remove the surface content on the following
// wl_surface.commit, but this behaviour is not universal. Clients seeking to
// maximise compatibility should not destroy pending buffers and should
// ensure that they explicitly remove content from surfaces, even after
// destroying buffers.
func (o *Surface) Attach(buffer Buffer, x int32, y int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	buffer_Id := (*Object)(&buffer).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], buffer_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Mark part of the surface damaged
//
// This request is used to describe the regions where the pending
// buffer is different from the current surface contents, and where
// the surface therefore needs to be repainted. The compositor
// ignores the parts of the damage that fall outside of the surface.
//
// Damage is double-buffered state, see wl_surface.commit.
//
// The damage rectangle is specified in surface-local coordinates,
// where x and y specify the upper left corner of the damage rectangle.
//
// The initial value for pending damage is empty: no damage.
// wl_surface.damage adds pending damage: the new pending damage
// is the union of old pending damage and the given rectangle.
//
// wl_surface.commit assigns pending damage as the current damage,
// and clears pending damage. The server will clear the current
// damage as it repaints the surface.
//
// Note! New clients should not use this request. Instead damage can be
// posted with wl_surface.damage_buffer which uses buffer coordinates
// instead of surface coordinates.
func (o *Surface) Damage(x int32, y int32, width int32, height int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(width))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(height))
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Request a frame throttling hint
//
// Request a notification when it is a good time to start drawing a new
// frame, by creating a frame callback. This is useful for throttling
// redrawing operations, and driving animations.
//
// When a client is animating on a wl_surface, it can use the 'frame'
// request to get notified when it is a good time to draw and commit the
// next frame of animation. If the client commits an update earlier than
// that, it is likely that some updates will not make it to the display,
// and the client is wasting resources by drawing too often.
//
// The frame request will take effect on the next wl_surface.commit.
// The notification will only be posted for one frame unless
// requested again. For a wl_surface, the notifications are posted in
// the order the frame requests were committed.
//
// The server must send the notifications so that a client
// will not send excessive updates, while still allowing
// the highest possible update rate for clients that wait for the reply
// before drawing again. The server should give some time for the client
// to draw and commit after sending the frame callback events to let it
// hit the next output refresh.
//
// A server should avoid signaling the frame callbacks if the
// surface is not visible in any way, e.g. the surface is off-screen,
// or completely obscured by other opaque surfaces.
//
// The object returned by this request will be destroyed by the
// compositor after the callback is fired and as such the client must not
// attempt to use it after that point.
//
// The callback_data passed in the callback is the current time, in
// milliseconds, with an undefined base.
func (o *Surface) Frame() Callback {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	callback_Obj := (*Object)(o).MakeChild(0, &CallbackInterface)
	callback_Id := callback_Obj.GetId()
	callback := (Callback)(callback_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], callback_Id)
	n += 4
	var _hdr = uint32((n << 16) | 3)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return callback
}

// # Set opaque region
//
// This request sets the region of the surface that contains
// opaque content.
//
// The opaque region is an optimization hint for the compositor
// that lets it optimize the redrawing of content behind opaque
// regions.  Setting an opaque region is not required for correct
// behaviour, but marking transparent content as opaque will result
// in repaint artifacts.
//
// The opaque region is specified in surface-local coordinates.
//
// The compositor ignores the parts of the opaque region that fall
// outside of the surface.
//
// Opaque region is double-buffered state, see wl_surface.commit.
//
// wl_surface.set_opaque_region changes the pending opaque region.
// wl_surface.commit copies the pending region to the current region.
// Otherwise, the pending and current regions are never changed.
//
// The initial value for an opaque region is empty. Setting the pending
// opaque region has copy semantics, and the wl_region object can be
// destroyed immediately. A NULL wl_region causes the pending opaque
// region to be set to empty.
func (o *Surface) SetOpaqueRegion(region Region) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	region_Id := (*Object)(&region).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], region_Id)
	n += 4
	var _hdr = uint32((n << 16) | 4)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set input region
//
// This request sets the region of the surface that can receive
// pointer and touch events.
//
// Input events happening outside of this region will try the next
// surface in the server surface stack. The compositor ignores the
// parts of the input region that fall outside of the surface.
//
// The input region is specified in surface-local coordinates.
//
// Input region is double-buffered state, see wl_surface.commit.
//
// wl_surface.set_input_region changes the pending input region.
// wl_surface.commit copies the pending region to the current region.
// Otherwise the pending and current regions are never changed,
// except cursor and icon surfaces are special cases, see
// wl_pointer.set_cursor and wl_data_device.start_drag.
//
// The initial value for an input region is infinite. That means the
// whole surface will accept input. Setting the pending input region
// has copy semantics, and the wl_region object can be destroyed
// immediately. A NULL wl_region causes the input region to be set
// to infinite.
func (o *Surface) SetInputRegion(region Region) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	region_Id := (*Object)(&region).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], region_Id)
	n += 4
	var _hdr = uint32((n << 16) | 5)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Commit pending surface state
//
// Surface state (input, opaque, and damage regions, attached buffers,
// etc.) is double-buffered. Protocol requests modify the pending state,
// as opposed to the active state in use by the compositor.
//
// A commit request atomically creates a content update from the pending
// state, even if the pending state has not been touched. The content
// update is placed in a queue until it becomes active. After commit, the
// new pending state is as documented for each related request.
//
// When the content update is applied, the wl_buffer is applied before all
// other state. This means that all coordinates in double-buffered state
// are relative to the newly attached wl_buffers, except for
// wl_surface.attach itself. If there is no newly attached wl_buffer, the
// coordinates are relative to the previous content update.
//
// All requests that need a commit to become effective are documented
// to affect double-buffered state.
//
// Other interfaces may add further double-buffered surface state.
func (o *Surface) Commit() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 6)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Sets the buffer transformation
//
// This request sets the transformation that the client has already applied
// to the content of the buffer. The accepted values for the transform
// parameter are the values for wl_output.transform.
//
// The compositor applies the inverse of this transformation whenever it
// uses the buffer contents.
//
// Buffer transform is double-buffered state, see wl_surface.commit.
//
// A newly created surface has its buffer transformation set to normal.
//
// wl_surface.set_buffer_transform changes the pending buffer
// transformation. wl_surface.commit copies the pending buffer
// transformation to the current one. Otherwise, the pending and current
// values are never changed.
//
// The purpose of this request is to allow clients to render content
// according to the output transform, thus permitting the compositor to
// use certain optimizations even if the display is rotated. Using
// hardware overlays and scanning out a client buffer for fullscreen
// surfaces are examples of such optimizations. Those optimizations are
// highly dependent on the compositor implementation, so the use of this
// request should be considered on a case-by-case basis.
//
// Note that if the transform value includes 90 or 270 degree rotation,
// the width of the buffer will become the surface height and the height
// of the buffer will become the surface width.
//
// If transform is not one of the values from the
// wl_output.transform enum the invalid_transform protocol error
// is raised.
func (o *Surface) SetBufferTransform(transform OutputTransform) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(transform))
	n += 4
	var _hdr = uint32((n << 16) | 7)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Sets the buffer scaling factor
//
// This request sets an optional scaling factor on how the compositor
// interprets the contents of the buffer attached to the window.
//
// Buffer scale is double-buffered state, see wl_surface.commit.
//
// A newly created surface has its buffer scale set to 1.
//
// wl_surface.set_buffer_scale changes the pending buffer scale.
// wl_surface.commit copies the pending buffer scale to the current one.
// Otherwise, the pending and current values are never changed.
//
// The purpose of this request is to allow clients to supply higher
// resolution buffer data for use on high resolution outputs. It is
// intended that you pick the same buffer scale as the scale of the
// output that the surface is displayed on. This means the compositor
// can avoid scaling when rendering the surface on that output.
//
// Note that if the scale is larger than 1, then you have to attach
// a buffer that is larger (by a factor of scale in each dimension)
// than the desired surface size.
//
// If scale is not greater than 0 the invalid_scale protocol error is
// raised.
func (o *Surface) SetBufferScale(scale int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(scale))
	n += 4
	var _hdr = uint32((n << 16) | 8)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Mark part of the surface damaged using buffer coordinates
//
// This request is used to describe the regions where the pending
// buffer is different from the current surface contents, and where
// the surface therefore needs to be repainted. The compositor
// ignores the parts of the damage that fall outside of the surface.
//
// Damage is double-buffered state, see wl_surface.commit.
//
// The damage rectangle is specified in buffer coordinates,
// where x and y specify the upper left corner of the damage rectangle.
//
// The initial value for pending damage is empty: no damage.
// wl_surface.damage_buffer adds pending damage: the new pending
// damage is the union of old pending damage and the given rectangle.
//
// wl_surface.commit assigns pending damage as the current damage,
// and clears pending damage. The server will clear the current
// damage as it repaints the surface.
//
// This request differs from wl_surface.damage in only one way - it
// takes damage in buffer coordinates instead of surface-local
// coordinates. While this generally is more intuitive than surface
// coordinates, it is especially desirable when using wp_viewport
// or when a drawing library (like EGL) is unaware of buffer scale
// and buffer transform.
//
// Note: Because buffer transformation changes and damage requests may
// be interleaved in the protocol stream, it is impossible to determine
// the actual mapping between surface and buffer damage until
// wl_surface.commit time. Therefore, compositors wishing to take both
// kinds of damage into account will have to accumulate damage from the
// two requests separately and only transform from one to the other
// after receiving the wl_surface.commit.
func (o *Surface) DamageBuffer(x int32, y int32, width int32, height int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(width))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(height))
	n += 4
	var _hdr = uint32((n << 16) | 9)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set the surface contents offset
//
// The x and y arguments specify the location of the new pending
// buffer's upper left corner, relative to the current buffer's upper
// left corner, in surface-local coordinates. In other words, the
// x and y, combined with the new surface size define in which
// directions the surface's size changes.
//
// Surface location offset is double-buffered state, see
// wl_surface.commit.
//
// This request is semantically equivalent to and the replaces the x and y
// arguments in the wl_surface.attach request in wl_surface versions prior
// to 5. See wl_surface.attach for details.
func (o *Surface) Offset(x int32, y int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	var _hdr = uint32((n << 16) | 10)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Group of input devices
//
// A seat is a group of keyboards, pointer and touch devices. This
// object is published as a global during start up, or when such a
// device is hot plugged.  A seat typically has a pointer and
// maintains a keyboard focus and a pointer focus.
type Seat Object

// Note: Do not modify this variable.
var SeatInterface = Interface{
	Dispatch: dispatchSeat,
	NumFd:    numFdsSeat,
	ErrorStr: errorStrSeat,
	Name:     "wl_seat",
}

// SetListener sets the event listener for the Seat. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Seat) SetListener(listener SeatListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchSeat(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(SeatListener)

	switch op {
	case 0:
		return dispatchSeatCapabilities(obj, listener, msg, fd)
	case 1:
		return dispatchSeatName(obj, listener, msg, fd)
	}
	return nil
}

func numFdsSeat(op uint16) (int, error) {
	if op >= 2 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchSeatCapabilities(obj Object, listener SeatListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argCapabilities := binary.NativeEndian.Uint32(msg[8:12])
	listener.Capabilities(SeatCapability(argCapabilities))
	return nil
}

func dispatchSeatName(obj Object, listener SeatListener, msg []byte, fd []int) error {
	n := uint32(8)
	argName_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argName_l == 0 {
		return ErrZeroLength
	}
	argName_lr := (argName_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argName_lr {
		return ErrShortMessage
	}
	argName := string(msg[n+4 : n+3+argName_lr])
	n += 4 + argName_lr
	listener.Name(argName)
	return nil
}

func errorStrSeat(code uint32) string {
	return SeatError(code).String()
}

type SeatListener interface {
	// # Seat capabilities changed
	//
	// This is emitted whenever a seat gains or loses the pointer,
	// keyboard or touch capabilities.  The argument is a capability
	// enum containing the complete set of capabilities this seat has.
	//
	// When the pointer capability is added, a client may create a
	// wl_pointer object using the wl_seat.get_pointer request. This object
	// will receive pointer events until the capability is removed in the
	// future.
	//
	// When the pointer capability is removed, a client should destroy the
	// wl_pointer objects associated with the seat where the capability was
	// removed, using the wl_pointer.release request. No further pointer
	// events will be received on these objects.
	//
	// In some compositors, if a seat regains the pointer capability and a
	// client has a previously obtained wl_pointer object of version 4 or
	// less, that object may start sending pointer events again. This
	// behavior is considered a misinterpretation of the intended behavior
	// and must not be relied upon by the client. wl_pointer objects of
	// version 5 or later must not send events if created before the most
	// recent event notifying the client of an added pointer capability.
	//
	// The above behavior also applies to wl_keyboard and wl_touch with the
	// keyboard and touch capabilities, respectively.
	Capabilities(capabilities SeatCapability)

	// # Unique identifier for this seat
	//
	// In a multi-seat configuration the seat name can be used by clients to
	// help identify which physical devices the seat represents.
	//
	// The seat name is a UTF-8 string with no convention defined for its
	// contents. Each name is unique among all wl_seat globals. The name is
	// only guaranteed to be unique for the current compositor instance.
	//
	// The same seat names are used for all clients. Thus, the name can be
	// shared across processes to refer to a specific wl_seat global.
	//
	// The name event is sent after binding to the seat global. This event is
	// only sent once per seat object, and the name does not change over the
	// lifetime of the wl_seat global.
	//
	// Compositors may re-use the same seat name if the wl_seat global is
	// destroyed and re-created later.
	Name(name string)
}

// # Seat capability bitmask
//
// This is a bitmask of capabilities this seat has; if a member is
// set, then it is present on the seat.
type SeatCapability uint32

const SeatCapabilitySince int = 0

const (
	SeatCapabilityPointer  SeatCapability = 1 // The seat has pointer devices
	SeatCapabilityKeyboard SeatCapability = 2 // The seat has one or more keyboards
	SeatCapabilityTouch    SeatCapability = 4 // The seat has touch devices
)

func (x SeatCapability) String() string {
	return fmt.Sprintf("SeatCapability(%x)", uint32(x))
}

// # wl_seat error values
//
// These errors can be emitted in response to wl_seat requests.
type SeatError int32

const SeatErrorSince int = 0

const (
	SeatErrorMissingCapability SeatError = 0 // get_pointer, get_keyboard or get_touch called on seat without the matching capability
)

const _SeatError_str = "missing_capability"

var _SeatError_idx = [...]uint8{0, 18}

func (x SeatError) String() string {
	if x < 0 || x >= SeatError(len(_SeatError_idx)-1) {
		return fmt.Sprintf("SeatError(%d)", x)
	}
	return _SeatError_str[_SeatError_idx[x]:_SeatError_idx[x+1]]
}

// # Return pointer object
//
// The ID provided will be initialized to the wl_pointer interface
// for this seat.
//
// This request only takes effect if the seat has the pointer
// capability, or has had the pointer capability in the past.
// It is a protocol violation to issue this request on a seat that has
// never had the pointer capability. The missing_capability error will
// be sent in this case.
func (o *Seat) GetPointer() Pointer {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &PointerInterface)
	id_Id := id_Obj.GetId()
	id := (Pointer)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Return keyboard object
//
// The ID provided will be initialized to the wl_keyboard interface
// for this seat.
//
// This request only takes effect if the seat has the keyboard
// capability, or has had the keyboard capability in the past.
// It is a protocol violation to issue this request on a seat that has
// never had the keyboard capability. The missing_capability error will
// be sent in this case.
func (o *Seat) GetKeyboard() Keyboard {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &KeyboardInterface)
	id_Id := id_Obj.GetId()
	id := (Keyboard)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Return touch object
//
// The ID provided will be initialized to the wl_touch interface
// for this seat.
//
// This request only takes effect if the seat has the touch
// capability, or has had the touch capability in the past.
// It is a protocol violation to issue this request on a seat that has
// never had the touch capability. The missing_capability error will
// be sent in this case.
func (o *Seat) GetTouch() Touch {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &TouchInterface)
	id_Id := id_Obj.GetId()
	id := (Touch)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Release the seat object
//
// Using this request a client can tell the server that it is not going to
// use the seat object anymore.
func (o *Seat) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 3)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Pointer input device
//
// The wl_pointer interface represents one or more input devices,
// such as mice, which control the pointer location and pointer_focus
// of a seat.
//
// The wl_pointer interface generates motion, enter and leave
// events for the surfaces that the pointer is located over,
// and button and axis events for button presses, button releases
// and scrolling.
type Pointer Object

// Note: Do not modify this variable.
var PointerInterface = Interface{
	Dispatch: dispatchPointer,
	NumFd:    numFdsPointer,
	ErrorStr: errorStrPointer,
	Name:     "wl_pointer",
}

// SetListener sets the event listener for the Pointer. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Pointer) SetListener(listener PointerListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchPointer(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(PointerListener)

	switch op {
	case 0:
		return dispatchPointerEnter(obj, listener, msg, fd)
	case 1:
		return dispatchPointerLeave(obj, listener, msg, fd)
	case 2:
		return dispatchPointerMotion(obj, listener, msg, fd)
	case 3:
		return dispatchPointerButton(obj, listener, msg, fd)
	case 4:
		return dispatchPointerAxis(obj, listener, msg, fd)
	case 5:
		return dispatchPointerFrame(obj, listener, msg, fd)
	case 6:
		return dispatchPointerAxisSource(obj, listener, msg, fd)
	case 7:
		return dispatchPointerAxisStop(obj, listener, msg, fd)
	case 8:
		return dispatchPointerAxisDiscrete(obj, listener, msg, fd)
	case 9:
		return dispatchPointerAxisValue120(obj, listener, msg, fd)
	case 10:
		return dispatchPointerAxisRelativeDirection(obj, listener, msg, fd)
	}
	return nil
}

func numFdsPointer(op uint16) (int, error) {
	if op >= 11 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchPointerEnter(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 24 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argSurface, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[12:16]))
	if !ok {
		return ErrInvalidObject
	}
	argSurfaceX := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	argSurfaceY := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[20:24]))) / 256.0
	listener.Enter(argSerial, Surface(argSurface), argSurfaceX, argSurfaceY)
	return nil
}

func dispatchPointerLeave(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argSurface, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[12:16]))
	if !ok {
		return ErrInvalidObject
	}
	listener.Leave(argSerial, Surface(argSurface))
	return nil
}

func dispatchPointerMotion(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 20 {
		return ErrShortMessage
	}
	argTime := binary.NativeEndian.Uint32(msg[8:12])
	argSurfaceX := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[12:16]))) / 256.0
	argSurfaceY := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	listener.Motion(argTime, argSurfaceX, argSurfaceY)
	return nil
}

func dispatchPointerButton(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 24 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argTime := binary.NativeEndian.Uint32(msg[12:16])
	argButton := binary.NativeEndian.Uint32(msg[16:20])
	argState := binary.NativeEndian.Uint32(msg[20:24])
	listener.Button(argSerial, argTime, argButton, PointerButtonState(argState))
	return nil
}

func dispatchPointerAxis(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 20 {
		return ErrShortMessage
	}
	argTime := binary.NativeEndian.Uint32(msg[8:12])
	argAxis := binary.NativeEndian.Uint32(msg[12:16])
	argValue := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	listener.Axis(argTime, PointerAxis(argAxis), argValue)
	return nil
}

func dispatchPointerFrame(obj Object, listener PointerListener, msg []byte, fd []int) error {
	listener.Frame()
	return nil
}

func dispatchPointerAxisSource(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argAxisSource := binary.NativeEndian.Uint32(msg[8:12])
	listener.AxisSource(PointerAxisSource(argAxisSource))
	return nil
}

func dispatchPointerAxisStop(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argTime := binary.NativeEndian.Uint32(msg[8:12])
	argAxis := binary.NativeEndian.Uint32(msg[12:16])
	listener.AxisStop(argTime, PointerAxis(argAxis))
	return nil
}

func dispatchPointerAxisDiscrete(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argAxis := binary.NativeEndian.Uint32(msg[8:12])
	argDiscrete := int32(binary.NativeEndian.Uint32(msg[12:16]))
	listener.AxisDiscrete(PointerAxis(argAxis), argDiscrete)
	return nil
}

func dispatchPointerAxisValue120(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argAxis := binary.NativeEndian.Uint32(msg[8:12])
	argValue120 := int32(binary.NativeEndian.Uint32(msg[12:16]))
	listener.AxisValue120(PointerAxis(argAxis), argValue120)
	return nil
}

func dispatchPointerAxisRelativeDirection(obj Object, listener PointerListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argAxis := binary.NativeEndian.Uint32(msg[8:12])
	argDirection := binary.NativeEndian.Uint32(msg[12:16])
	listener.AxisRelativeDirection(PointerAxis(argAxis), PointerAxisRelativeDirection(argDirection))
	return nil
}

func errorStrPointer(code uint32) string {
	return PointerError(code).String()
}

type PointerListener interface {
	// # Enter event
	//
	// Notification that this seat's pointer is focused on a certain
	// surface.
	//
	// When a seat's focus enters a surface, the pointer image
	// is undefined and a client should respond to this event by setting
	// an appropriate pointer image with the set_cursor request.
	Enter(serial uint32, surface Surface, surfaceX float64, surfaceY float64)

	// # Leave event
	//
	// Notification that this seat's pointer is no longer focused on
	// a certain surface.
	//
	// The leave notification is sent before the enter notification
	// for the new focus.
	Leave(serial uint32, surface Surface)

	// # Pointer motion event
	//
	// Notification of pointer location change. The arguments
	// surface_x and surface_y are the location relative to the
	// focused surface.
	Motion(time uint32, surfaceX float64, surfaceY float64)

	// # Pointer button event
	//
	// Mouse button click and release notifications.
	//
	// The location of the click is given by the last motion or
	// enter event.
	// The time argument is a timestamp with millisecond
	// granularity, with an undefined base.
	//
	// The button is a button code as defined in the Linux kernel's
	// linux/input-event-codes.h header file, e.g. BTN_LEFT.
	//
	// Any 16-bit button code value is reserved for future additions to the
	// kernel's event code list. All other button codes above 0xFFFF are
	// currently undefined but may be used in future versions of this
	// protocol.
	Button(serial uint32, time uint32, button uint32, state PointerButtonState)

	// # Axis event
	//
	// Scroll and other axis notifications.
	//
	// For scroll events (vertical and horizontal scroll axes), the
	// value parameter is the length of a vector along the specified
	// axis in a coordinate space identical to those of motion events,
	// representing a relative movement along the specified axis.
	//
	// For devices that support movements non-parallel to axes multiple
	// axis events will be emitted.
	//
	// When applicable, for example for touch pads, the server can
	// choose to emit scroll events where the motion vector is
	// equivalent to a motion event vector.
	//
	// When applicable, a client can transform its content relative to the
	// scroll distance.
	Axis(time uint32, axis PointerAxis, value float64)

	// # End of a pointer event sequence
	//
	// Indicates the end of a set of events that logically belong together.
	// A client is expected to accumulate the data in all events within the
	// frame before proceeding.
	//
	// All wl_pointer events before a wl_pointer.frame event belong
	// logically together. For example, in a diagonal scroll motion the
	// compositor will send an optional wl_pointer.axis_source event, two
	// wl_pointer.axis events (horizontal and vertical) and finally a
	// wl_pointer.frame event. The client may use this information to
	// calculate a diagonal vector for scrolling.
	//
	// When multiple wl_pointer.axis events occur within the same frame,
	// the motion vector is the combined motion of all events.
	// When a wl_pointer.axis and a wl_pointer.axis_stop event occur within
	// the same frame, this indicates that axis movement in one axis has
	// stopped but continues in the other axis.
	// When multiple wl_pointer.axis_stop events occur within the same
	// frame, this indicates that these axes stopped in the same instance.
	//
	// A wl_pointer.frame event is sent for every logical event group,
	// even if the group only contains a single wl_pointer event.
	// Specifically, a client may get a sequence: motion, frame, button,
	// frame, axis, frame, axis_stop, frame.
	//
	// The wl_pointer.enter and wl_pointer.leave events are logical events
	// generated by the compositor and not the hardware. These events are
	// also grouped by a wl_pointer.frame. When a pointer moves from one
	// surface to another, a compositor should group the
	// wl_pointer.leave event within the same wl_pointer.frame.
	// However, a client must not rely on wl_pointer.leave and
	// wl_pointer.enter being in the same wl_pointer.frame.
	// Compositor-specific policies may require the wl_pointer.leave and
	// wl_pointer.enter event being split across multiple wl_pointer.frame
	// groups.
	Frame()

	// # Axis source event
	//
	// Source information for scroll and other axes.
	//
	// This event does not occur on its own. It is sent before a
	// wl_pointer.frame event and carries the source information for
	// all events within that frame.
	//
	// The source specifies how this event was generated. If the source is
	// wl_pointer.axis_source.finger, a wl_pointer.axis_stop event will be
	// sent when the user lifts the finger off the device.
	//
	// If the source is wl_pointer.axis_source.wheel,
	// wl_pointer.axis_source.wheel_tilt or
	// wl_pointer.axis_source.continuous, a wl_pointer.axis_stop event may
	// or may not be sent. Whether a compositor sends an axis_stop event
	// for these sources is hardware-specific and implementation-dependent;
	// clients must not rely on receiving an axis_stop event for these
	// scroll sources and should treat scroll sequences from these scroll
	// sources as unterminated by default.
	//
	// This event is optional. If the source is unknown for a particular
	// axis event sequence, no event is sent.
	// Only one wl_pointer.axis_source event is permitted per frame.
	//
	// The order of wl_pointer.axis_discrete and wl_pointer.axis_source is
	// not guaranteed.
	AxisSource(axisSource PointerAxisSource)

	// # Axis stop event
	//
	// Stop notification for scroll and other axes.
	//
	// For some wl_pointer.axis_source types, a wl_pointer.axis_stop event
	// is sent to notify a client that the axis sequence has terminated.
	// This enables the client to implement kinetic scrolling.
	// See the wl_pointer.axis_source documentation for information on when
	// this event may be generated.
	//
	// Any wl_pointer.axis events with the same axis_source after this
	// event should be considered as the start of a new axis motion.
	//
	// The timestamp is to be interpreted identical to the timestamp in the
	// wl_pointer.axis event. The timestamp value may be the same as a
	// preceding wl_pointer.axis event.
	AxisStop(time uint32, axis PointerAxis)

	// # Axis click event
	//
	// Discrete step information for scroll and other axes.
	//
	// This event carries the axis value of the wl_pointer.axis event in
	// discrete steps (e.g. mouse wheel clicks).
	//
	// This event is deprecated with wl_pointer version 8 - this event is not
	// sent to clients supporting version 8 or later.
	//
	// This event does not occur on its own, it is coupled with a
	// wl_pointer.axis event that represents this axis value on a
	// continuous scale. The protocol guarantees that each axis_discrete
	// event is always followed by exactly one axis event with the same
	// axis number within the same wl_pointer.frame. Note that the protocol
	// allows for other events to occur between the axis_discrete and
	// its coupled axis event, including other axis_discrete or axis
	// events. A wl_pointer.frame must not contain more than one axis_discrete
	// event per axis type.
	//
	// This event is optional; continuous scrolling devices
	// like two-finger scrolling on touchpads do not have discrete
	// steps and do not generate this event.
	//
	// The discrete value carries the directional information. e.g. a value
	// of -2 is two steps towards the negative direction of this axis.
	//
	// The axis number is identical to the axis number in the associated
	// axis event.
	//
	// The order of wl_pointer.axis_discrete and wl_pointer.axis_source is
	// not guaranteed.
	//
	// Deprecated: This item was deprecated in version 8.
	AxisDiscrete(axis PointerAxis, discrete int32)

	// # Axis high-resolution scroll event
	//
	// Discrete high-resolution scroll information.
	//
	// This event carries high-resolution wheel scroll information,
	// with each multiple of 120 representing one logical scroll step
	// (a wheel detent). For example, an axis_value120 of 30 is one quarter of
	// a logical scroll step in the positive direction, a value120 of
	// -240 are two logical scroll steps in the negative direction within the
	// same hardware event.
	// Clients that rely on discrete scrolling should accumulate the
	// value120 to multiples of 120 before processing the event.
	//
	// The value120 must not be zero.
	//
	// This event replaces the wl_pointer.axis_discrete event in clients
	// supporting wl_pointer version 8 or later.
	//
	// Where a wl_pointer.axis_source event occurs in the same
	// wl_pointer.frame, the axis source applies to this event.
	//
	// The order of wl_pointer.axis_value120 and wl_pointer.axis_source is
	// not guaranteed.
	AxisValue120(axis PointerAxis, value120 int32)

	// # Axis relative physical direction event
	//
	// Relative directional information of the entity causing the axis
	// motion.
	//
	// For a wl_pointer.axis event, the wl_pointer.axis_relative_direction
	// event specifies the movement direction of the entity causing the
	// wl_pointer.axis event. For example:
	//   - if a user's fingers on a touchpad move down and this
	//     causes a wl_pointer.axis vertical_scroll down event, the physical
	//     direction is 'identical'
	//   - if a user's fingers on a touchpad move down and this causes a
	//     wl_pointer.axis vertical_scroll up scroll up event ('natural
	//     scrolling'), the physical direction is 'inverted'.
	//
	// A client may use this information to adjust scroll motion of
	// components. Specifically, enabling natural scrolling causes the
	// content to change direction compared to traditional scrolling.
	// Some widgets like volume control sliders should usually match the
	// physical direction regardless of whether natural scrolling is
	// active. This event enables clients to match the scroll direction of
	// a widget to the physical direction.
	//
	// This event does not occur on its own, it is coupled with a
	// wl_pointer.axis event that represents this axis value.
	// The protocol guarantees that each axis_relative_direction event is
	// always followed by exactly one axis event with the same
	// axis number within the same wl_pointer.frame. Note that the protocol
	// allows for other events to occur between the axis_relative_direction
	// and its coupled axis event.
	//
	// The axis number is identical to the axis number in the associated
	// axis event.
	//
	// The order of wl_pointer.axis_relative_direction,
	// wl_pointer.axis_discrete and wl_pointer.axis_source is not
	// guaranteed.
	AxisRelativeDirection(axis PointerAxis, direction PointerAxisRelativeDirection)
}

type PointerError int32

const PointerErrorSince int = 0

const (
	PointerErrorRole PointerError = 0 // Given wl_surface has another role
)

const _PointerError_str = "role"

var _PointerError_idx = [...]uint8{0, 4}

func (x PointerError) String() string {
	if x < 0 || x >= PointerError(len(_PointerError_idx)-1) {
		return fmt.Sprintf("PointerError(%d)", x)
	}
	return _PointerError_str[_PointerError_idx[x]:_PointerError_idx[x+1]]
}

// # Physical button state
//
// Describes the physical state of a button that produced the button
// event.
type PointerButtonState int32

const PointerButtonStateSince int = 0

const (
	PointerButtonStateReleased PointerButtonState = 0 // The button is not pressed
	PointerButtonStatePressed  PointerButtonState = 1 // The button is pressed
)

const _PointerButtonState_str = "releasedpressed"

var _PointerButtonState_idx = [...]uint8{0, 8, 15}

func (x PointerButtonState) String() string {
	if x < 0 || x >= PointerButtonState(len(_PointerButtonState_idx)-1) {
		return fmt.Sprintf("PointerButtonState(%d)", x)
	}
	return _PointerButtonState_str[_PointerButtonState_idx[x]:_PointerButtonState_idx[x+1]]
}

// # Axis types
//
// Describes the axis types of scroll events.
type PointerAxis int32

const PointerAxisSince int = 0

const (
	PointerAxisVerticalScroll   PointerAxis = 0 // Vertical axis
	PointerAxisHorizontalScroll PointerAxis = 1 // Horizontal axis
)

const _PointerAxis_str = "vertical_scrollhorizontal_scroll"

var _PointerAxis_idx = [...]uint8{0, 15, 32}

func (x PointerAxis) String() string {
	if x < 0 || x >= PointerAxis(len(_PointerAxis_idx)-1) {
		return fmt.Sprintf("PointerAxis(%d)", x)
	}
	return _PointerAxis_str[_PointerAxis_idx[x]:_PointerAxis_idx[x+1]]
}

// # Axis source types
//
// Describes the source types for axis events. This indicates to the
// client how an axis event was physically generated; a client may
// adjust the user interface accordingly. For example, scroll events
// from a "finger" source may be in a smooth coordinate space with
// kinetic scrolling whereas a "wheel" source may be in discrete steps
// of a number of lines.
//
// The "continuous" axis source is a device generating events in a
// continuous coordinate space, but using something other than a
// finger. One example for this source is button-based scrolling where
// the vertical motion of a device is converted to scroll events while
// a button is held down.
//
// The "wheel tilt" axis source indicates that the actual device is a
// wheel but the scroll event is not caused by a rotation but a
// (usually sideways) tilt of the wheel.
type PointerAxisSource int32

const PointerAxisSourceSince int = 0

const (
	PointerAxisSourceWheel          PointerAxisSource = 0 // A physical wheel rotation
	PointerAxisSourceFinger         PointerAxisSource = 1 // Finger on a touch surface
	PointerAxisSourceContinuous     PointerAxisSource = 2 // Continuous coordinate space
	PointerAxisSourceWheelTilt      PointerAxisSource = 3 // A physical wheel tilt
	PointerAxisSourceWheelTiltSince int               = 6
)

const _PointerAxisSource_str = "wheelfingercontinuouswheel_tilt"

var _PointerAxisSource_idx = [...]uint8{0, 5, 11, 21, 31}

func (x PointerAxisSource) String() string {
	if x < 0 || x >= PointerAxisSource(len(_PointerAxisSource_idx)-1) {
		return fmt.Sprintf("PointerAxisSource(%d)", x)
	}
	return _PointerAxisSource_str[_PointerAxisSource_idx[x]:_PointerAxisSource_idx[x+1]]
}

// # Axis relative direction
//
// This specifies the direction of the physical motion that caused a
// wl_pointer.axis event, relative to the wl_pointer.axis direction.
type PointerAxisRelativeDirection int32

const PointerAxisRelativeDirectionSince int = 0

const (
	PointerAxisRelativeDirectionIdentical PointerAxisRelativeDirection = 0 // Physical motion matches axis direction
	PointerAxisRelativeDirectionInverted  PointerAxisRelativeDirection = 1 // Physical motion is the inverse of the axis direction
)

const _PointerAxisRelativeDirection_str = "identicalinverted"

var _PointerAxisRelativeDirection_idx = [...]uint8{0, 9, 17}

func (x PointerAxisRelativeDirection) String() string {
	if x < 0 || x >= PointerAxisRelativeDirection(len(_PointerAxisRelativeDirection_idx)-1) {
		return fmt.Sprintf("PointerAxisRelativeDirection(%d)", x)
	}
	return _PointerAxisRelativeDirection_str[_PointerAxisRelativeDirection_idx[x]:_PointerAxisRelativeDirection_idx[x+1]]
}

// # Set the pointer surface
//
// Set the pointer surface, i.e., the surface that contains the
// pointer image (cursor). This request gives the surface the role
// of a cursor. If the surface already has another role, it raises
// a protocol error.
//
// The cursor actually changes only if the pointer
// focus for this device is one of the requesting client's surfaces
// or the surface parameter is the current pointer surface. If
// there was a previous surface set with this request it is
// replaced. If surface is NULL, the pointer image is hidden.
//
// The parameters hotspot_x and hotspot_y define the position of
// the pointer surface relative to the pointer location. Its
// top-left corner is always at (x, y) - (hotspot_x, hotspot_y),
// where (x, y) are the coordinates of the pointer location, in
// surface-local coordinates.
//
// On wl_surface.offset requests to the pointer surface, hotspot_x
// and hotspot_y are decremented by the x and y parameters
// passed to the request. The offset must be applied by
// wl_surface.commit as usual.
//
// The hotspot can also be updated by passing the currently set
// pointer surface to this request with new values for hotspot_x
// and hotspot_y.
//
// The input region is ignored for wl_surfaces with the role of
// a cursor. When the use as a cursor ends, the wl_surface is
// unmapped.
//
// The serial parameter must match the latest wl_pointer.enter
// serial number sent to the client. Otherwise the request will be
// ignored.
func (o *Pointer) SetCursor(serial uint32, surface Surface, hotspotX int32, hotspotY int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], serial)
	n += 4
	surface_Id := (*Object)(&surface).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], surface_Id)
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(hotspotX))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(hotspotY))
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Release the pointer object
//
// Using this request a client can tell the server that it is not going to
// use the pointer object anymore.
//
// This request destroys the pointer proxy object, so clients must not call
// wl_pointer_destroy() after using this request.
func (o *Pointer) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Keyboard input device
//
// The wl_keyboard interface represents one or more keyboards
// associated with a seat.
//
// Each wl_keyboard has the following logical state:
//
// - an active surface (possibly null),
// - the keys currently logically down,
// - the active modifiers,
// - the active group.
//
// By default, the active surface is null, the keys currently logically down
// are empty, the active modifiers and the active group are 0.
type Keyboard Object

// Note: Do not modify this variable.
var KeyboardInterface = Interface{
	Dispatch: dispatchKeyboard,
	NumFd:    numFdsKeyboard,
	ErrorStr: errorStrKeyboard,
	Name:     "wl_keyboard",
}

// SetListener sets the event listener for the Keyboard. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Keyboard) SetListener(listener KeyboardListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

var _Keyboard_fd = [...]int{1, 0, 0, 0, 0, 0}

func dispatchKeyboard(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		for _, f := range fd {
			if err := unix.Close(f); err != nil {
				return err
			}
		}
		return nil
	}
	listener := listenerAny.(KeyboardListener)

	switch op {
	case 0:
		return dispatchKeyboardKeymap(obj, listener, msg, fd)
	case 1:
		return dispatchKeyboardEnter(obj, listener, msg, fd)
	case 2:
		return dispatchKeyboardLeave(obj, listener, msg, fd)
	case 3:
		return dispatchKeyboardKey(obj, listener, msg, fd)
	case 4:
		return dispatchKeyboardModifiers(obj, listener, msg, fd)
	case 5:
		return dispatchKeyboardRepeatInfo(obj, listener, msg, fd)
	}
	return nil
}

func numFdsKeyboard(op uint16) (int, error) {
	if op >= 6 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return _Keyboard_fd[op], nil
}

func dispatchKeyboardKeymap(obj Object, listener KeyboardListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	_ = fd[1]
	argFormat := binary.NativeEndian.Uint32(msg[8:12])
	argFd := fd[0]
	argSize := binary.NativeEndian.Uint32(msg[12:16])
	listener.Keymap(KeyboardKeymapFormat(argFormat), argFd, argSize)
	return nil
}

func dispatchKeyboardEnter(obj Object, listener KeyboardListener, msg []byte, fd []int) error {
	n := uint32(8)
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[n : n+4])
	n += 4
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argSurface, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[n : n+4]))
	if !ok {
		return ErrInvalidObject
	}
	n += 4
	argKeys_l := binary.NativeEndian.Uint32(msg[n : n+4])
	argKeys_lr := (argKeys_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argKeys_lr {
		return ErrShortMessage
	}
	argKeys := msg[n+4 : n+4+argKeys_lr]
	n += 4 + argKeys_lr
	listener.Enter(argSerial, Surface(argSurface), argKeys)
	return nil
}

func dispatchKeyboardLeave(obj Object, listener KeyboardListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argSurface, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[12:16]))
	if !ok {
		return ErrInvalidObject
	}
	listener.Leave(argSerial, Surface(argSurface))
	return nil
}

func dispatchKeyboardKey(obj Object, listener KeyboardListener, msg []byte, fd []int) error {
	if len(msg) < 24 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argTime := binary.NativeEndian.Uint32(msg[12:16])
	argKey := binary.NativeEndian.Uint32(msg[16:20])
	argState := binary.NativeEndian.Uint32(msg[20:24])
	listener.Key(argSerial, argTime, argKey, KeyboardKeyState(argState))
	return nil
}

func dispatchKeyboardModifiers(obj Object, listener KeyboardListener, msg []byte, fd []int) error {
	if len(msg) < 28 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argModsDepressed := binary.NativeEndian.Uint32(msg[12:16])
	argModsLatched := binary.NativeEndian.Uint32(msg[16:20])
	argModsLocked := binary.NativeEndian.Uint32(msg[20:24])
	argGroup := binary.NativeEndian.Uint32(msg[24:28])
	listener.Modifiers(argSerial, argModsDepressed, argModsLatched, argModsLocked, argGroup)
	return nil
}

func dispatchKeyboardRepeatInfo(obj Object, listener KeyboardListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argRate := int32(binary.NativeEndian.Uint32(msg[8:12]))
	argDelay := int32(binary.NativeEndian.Uint32(msg[12:16]))
	listener.RepeatInfo(argRate, argDelay)
	return nil
}

func errorStrKeyboard(code uint32) string {
	return fmt.Sprintf("invalid KeyboardError(%d)", code)
}

type KeyboardListener interface {
	// # Keyboard mapping
	//
	// This event provides a file descriptor to the client which can be
	// memory-mapped in read-only mode to provide a keyboard mapping
	// description.
	//
	// From version 7 onwards, the fd must be mapped with MAP_PRIVATE by
	// the recipient, as MAP_SHARED may fail.
	Keymap(format KeyboardKeymapFormat, fd int, size uint32)

	// # Enter event
	//
	// Notification that this seat's keyboard focus is on a certain
	// surface.
	//
	// The compositor must send the wl_keyboard.modifiers event after this
	// event.
	//
	// In the wl_keyboard logical state, this event sets the active surface to
	// the surface argument and the keys currently logically down to the keys
	// in the keys argument. The compositor must not send this event if the
	// wl_keyboard already had an active surface immediately before this event.
	Enter(serial uint32, surface Surface, keys []byte)

	// # Leave event
	//
	// Notification that this seat's keyboard focus is no longer on
	// a certain surface.
	//
	// The leave notification is sent before the enter notification
	// for the new focus.
	//
	// In the wl_keyboard logical state, this event resets all values to their
	// defaults. The compositor must not send this event if the active surface
	// of the wl_keyboard was not equal to the surface argument immediately
	// before this event.
	Leave(serial uint32, surface Surface)

	// # Key event
	//
	// A key was pressed or released.
	// The time argument is a timestamp with millisecond
	// granularity, with an undefined base.
	//
	// The key is a platform-specific key code that can be interpreted
	// by feeding it to the keyboard mapping (see the keymap event).
	//
	// If this event produces a change in modifiers, then the resulting
	// wl_keyboard.modifiers event must be sent after this event.
	//
	// In the wl_keyboard logical state, this event adds the key to the keys
	// currently logically down (if the state argument is pressed) or removes
	// the key from the keys currently logically down (if the state argument is
	// released). The compositor must not send this event if the wl_keyboard
	// did not have an active surface immediately before this event. The
	// compositor must not send this event if state is pressed (resp. released)
	// and the key was already logically down (resp. was not logically down)
	// immediately before this event.
	Key(serial uint32, time uint32, key uint32, state KeyboardKeyState)

	// # Modifier and group state
	//
	// Notifies clients that the modifier and/or group state has
	// changed, and it should update its local state.
	//
	// The compositor may send this event without a surface of the client
	// having keyboard focus, for example to tie modifier information to
	// pointer focus instead. If a modifier event with pressed modifiers is sent
	// without a prior enter event, the client can assume the modifier state is
	// valid until it receives the next wl_keyboard.modifiers event. In order to
	// reset the modifier state again, the compositor can send a
	// wl_keyboard.modifiers event with no pressed modifiers.
	//
	// In the wl_keyboard logical state, this event updates the modifiers and
	// group.
	Modifiers(serial uint32, modsDepressed uint32, modsLatched uint32, modsLocked uint32, group uint32)

	// # Repeat rate and delay
	//
	// Informs the client about the keyboard's repeat rate and delay.
	//
	// This event is sent as soon as the wl_keyboard object has been created,
	// and is guaranteed to be received by the client before any key press
	// event.
	//
	// Negative values for either rate or delay are illegal. A rate of zero
	// will disable any repeating (regardless of the value of delay).
	//
	// This event can be sent later on as well with a new value if necessary,
	// so clients should continue listening for the event past the creation
	// of wl_keyboard.
	RepeatInfo(rate int32, delay int32)
}

// # Keyboard mapping format
//
// This specifies the format of the keymap provided to the
// client with the wl_keyboard.keymap event.
type KeyboardKeymapFormat int32

const KeyboardKeymapFormatSince int = 0

const (
	KeyboardKeymapFormatNoKeymap KeyboardKeymapFormat = 0 // No keymap; client must understand how to interpret the raw keycode
	KeyboardKeymapFormatXkbV1    KeyboardKeymapFormat = 1 // Libxkbcommon compatible, null-terminated string; to determine the xkb keycode, clients must add 8 to the key event keycode
)

const _KeyboardKeymapFormat_str = "no_keymapxkb_v1"

var _KeyboardKeymapFormat_idx = [...]uint8{0, 9, 15}

func (x KeyboardKeymapFormat) String() string {
	if x < 0 || x >= KeyboardKeymapFormat(len(_KeyboardKeymapFormat_idx)-1) {
		return fmt.Sprintf("KeyboardKeymapFormat(%d)", x)
	}
	return _KeyboardKeymapFormat_str[_KeyboardKeymapFormat_idx[x]:_KeyboardKeymapFormat_idx[x+1]]
}

// # Physical key state
//
// Describes the physical state of a key that produced the key event.
type KeyboardKeyState int32

const KeyboardKeyStateSince int = 0

const (
	KeyboardKeyStateReleased KeyboardKeyState = 0 // Key is not pressed
	KeyboardKeyStatePressed  KeyboardKeyState = 1 // Key is pressed
)

const _KeyboardKeyState_str = "releasedpressed"

var _KeyboardKeyState_idx = [...]uint8{0, 8, 15}

func (x KeyboardKeyState) String() string {
	if x < 0 || x >= KeyboardKeyState(len(_KeyboardKeyState_idx)-1) {
		return fmt.Sprintf("KeyboardKeyState(%d)", x)
	}
	return _KeyboardKeyState_str[_KeyboardKeyState_idx[x]:_KeyboardKeyState_idx[x+1]]
}

// Release the keyboard object
func (o *Keyboard) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Touchscreen input device
//
// The wl_touch interface represents a touchscreen
// associated with a seat.
//
// Touch interactions can consist of one or more contacts.
// For each contact, a series of events is generated, starting
// with a down event, followed by zero or more motion events,
// and ending with an up event. Events relating to the same
// contact point can be identified by the ID of the sequence.
type Touch Object

// Note: Do not modify this variable.
var TouchInterface = Interface{
	Dispatch: dispatchTouch,
	NumFd:    numFdsTouch,
	ErrorStr: errorStrTouch,
	Name:     "wl_touch",
}

// SetListener sets the event listener for the Touch. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Touch) SetListener(listener TouchListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchTouch(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(TouchListener)

	switch op {
	case 0:
		return dispatchTouchDown(obj, listener, msg, fd)
	case 1:
		return dispatchTouchUp(obj, listener, msg, fd)
	case 2:
		return dispatchTouchMotion(obj, listener, msg, fd)
	case 3:
		return dispatchTouchFrame(obj, listener, msg, fd)
	case 4:
		return dispatchTouchCancel(obj, listener, msg, fd)
	case 5:
		return dispatchTouchShape(obj, listener, msg, fd)
	case 6:
		return dispatchTouchOrientation(obj, listener, msg, fd)
	}
	return nil
}

func numFdsTouch(op uint16) (int, error) {
	if op >= 7 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchTouchDown(obj Object, listener TouchListener, msg []byte, fd []int) error {
	if len(msg) < 32 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argTime := binary.NativeEndian.Uint32(msg[12:16])
	argSurface, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[16:20]))
	if !ok {
		return ErrInvalidObject
	}
	argId := int32(binary.NativeEndian.Uint32(msg[20:24]))
	argX := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[24:28]))) / 256.0
	argY := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[28:32]))) / 256.0
	listener.Down(argSerial, argTime, Surface(argSurface), argId, argX, argY)
	return nil
}

func dispatchTouchUp(obj Object, listener TouchListener, msg []byte, fd []int) error {
	if len(msg) < 20 {
		return ErrShortMessage
	}
	argSerial := binary.NativeEndian.Uint32(msg[8:12])
	argTime := binary.NativeEndian.Uint32(msg[12:16])
	argId := int32(binary.NativeEndian.Uint32(msg[16:20]))
	listener.Up(argSerial, argTime, argId)
	return nil
}

func dispatchTouchMotion(obj Object, listener TouchListener, msg []byte, fd []int) error {
	if len(msg) < 24 {
		return ErrShortMessage
	}
	argTime := binary.NativeEndian.Uint32(msg[8:12])
	argId := int32(binary.NativeEndian.Uint32(msg[12:16]))
	argX := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	argY := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[20:24]))) / 256.0
	listener.Motion(argTime, argId, argX, argY)
	return nil
}

func dispatchTouchFrame(obj Object, listener TouchListener, msg []byte, fd []int) error {
	listener.Frame()
	return nil
}

func dispatchTouchCancel(obj Object, listener TouchListener, msg []byte, fd []int) error {
	listener.Cancel()
	return nil
}

func dispatchTouchShape(obj Object, listener TouchListener, msg []byte, fd []int) error {
	if len(msg) < 20 {
		return ErrShortMessage
	}
	argId := int32(binary.NativeEndian.Uint32(msg[8:12]))
	argMajor := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[12:16]))) / 256.0
	argMinor := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[16:20]))) / 256.0
	listener.Shape(argId, argMajor, argMinor)
	return nil
}

func dispatchTouchOrientation(obj Object, listener TouchListener, msg []byte, fd []int) error {
	if len(msg) < 16 {
		return ErrShortMessage
	}
	argId := int32(binary.NativeEndian.Uint32(msg[8:12]))
	argOrientation := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[12:16]))) / 256.0
	listener.Orientation(argId, argOrientation)
	return nil
}

func errorStrTouch(code uint32) string {
	return fmt.Sprintf("invalid TouchError(%d)", code)
}

type TouchListener interface {
	// # Touch down event and beginning of a touch sequence
	//
	// A new touch point has appeared on the surface. This touch point is
	// assigned a unique ID. Future events from this touch point reference
	// this ID. The ID ceases to be valid after a touch up event and may be
	// reused in the future.
	Down(serial uint32, time uint32, surface Surface, id int32, x float64, y float64)

	// # End of a touch event sequence
	//
	// The touch point has disappeared. No further events will be sent for
	// this touch point and the touch point's ID is released and may be
	// reused in a future touch down event.
	Up(serial uint32, time uint32, id int32)

	// # Update of touch point coordinates
	//
	// A touch point has changed coordinates.
	Motion(time uint32, id int32, x float64, y float64)

	// # End of touch frame event
	//
	// Indicates the end of a set of events that logically belong together.
	// A client is expected to accumulate the data in all events within the
	// frame before proceeding.
	//
	// A wl_touch.frame terminates at least one event but otherwise no
	// guarantee is provided about the set of events within a frame. A client
	// must assume that any state not updated in a frame is unchanged from the
	// previously known state.
	Frame()

	// # Touch session cancelled
	//
	// Sent if the compositor decides the touch stream is a global
	// gesture. No further events are sent to the clients from that
	// particular gesture. Touch cancellation applies to all touch points
	// currently active on this client's surface. The client is
	// responsible for finalizing the touch points, future touch points on
	// this surface may reuse the touch point ID.
	//
	// No frame event is required after the cancel event.
	Cancel()

	// # Update shape of touch point
	//
	// Sent when a touchpoint has changed its shape.
	//
	// This event does not occur on its own. It is sent before a
	// wl_touch.frame event and carries the new shape information for
	// any previously reported, or new touch points of that frame.
	//
	// Other events describing the touch point such as wl_touch.down,
	// wl_touch.motion or wl_touch.orientation may be sent within the
	// same wl_touch.frame. A client should treat these events as a single
	// logical touch point update. The order of wl_touch.shape,
	// wl_touch.orientation and wl_touch.motion is not guaranteed.
	// A wl_touch.down event is guaranteed to occur before the first
	// wl_touch.shape event for this touch ID but both events may occur within
	// the same wl_touch.frame.
	//
	// A touchpoint shape is approximated by an ellipse through the major and
	// minor axis length. The major axis length describes the longer diameter
	// of the ellipse, while the minor axis length describes the shorter
	// diameter. Major and minor are orthogonal and both are specified in
	// surface-local coordinates. The center of the ellipse is always at the
	// touchpoint location as reported by wl_touch.down or wl_touch.move.
	//
	// This event is only sent by the compositor if the touch device supports
	// shape reports. The client has to make reasonable assumptions about the
	// shape if it did not receive this event.
	Shape(id int32, major float64, minor float64)

	// # Update orientation of touch point
	//
	// Sent when a touchpoint has changed its orientation.
	//
	// This event does not occur on its own. It is sent before a
	// wl_touch.frame event and carries the new shape information for
	// any previously reported, or new touch points of that frame.
	//
	// Other events describing the touch point such as wl_touch.down,
	// wl_touch.motion or wl_touch.shape may be sent within the
	// same wl_touch.frame. A client should treat these events as a single
	// logical touch point update. The order of wl_touch.shape,
	// wl_touch.orientation and wl_touch.motion is not guaranteed.
	// A wl_touch.down event is guaranteed to occur before the first
	// wl_touch.orientation event for this touch ID but both events may occur
	// within the same wl_touch.frame.
	//
	// The orientation describes the clockwise angle of a touchpoint's major
	// axis to the positive surface y-axis and is normalized to the -180 to
	// +180 degree range. The granularity of orientation depends on the touch
	// device, some devices only support binary rotation values between 0 and
	// 90 degrees.
	//
	// This event is only sent by the compositor if the touch device supports
	// orientation reports.
	Orientation(id int32, orientation float64)
}

// Release the touch object
func (o *Touch) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Compositor output region
//
// An output describes part of the compositor geometry.  The
// compositor works in the 'compositor coordinate system' and an
// output corresponds to a rectangular area in that space that is
// actually visible.  This typically corresponds to a monitor that
// displays part of the compositor space.  This object is published
// as global during start up, or when a monitor is hotplugged.
type Output Object

// Note: Do not modify this variable.
var OutputInterface = Interface{
	Dispatch: dispatchOutput,
	NumFd:    numFdsOutput,
	ErrorStr: errorStrOutput,
	Name:     "wl_output",
}

// SetListener sets the event listener for the Output. Overwriting an
// existing listener is illegal and will result in a panic.
func (o *Output) SetListener(listener OutputListener) {
	obj := (*Object)(o)
	obj.SetListener(listener)
}

func dispatchOutput(obj Object, op uint16, msg []byte, fd []int) error {
	listenerAny := obj.GetListener()
	if listenerAny == nil {
		return nil
	}
	listener := listenerAny.(OutputListener)

	switch op {
	case 0:
		return dispatchOutputGeometry(obj, listener, msg, fd)
	case 1:
		return dispatchOutputMode(obj, listener, msg, fd)
	case 2:
		return dispatchOutputDone(obj, listener, msg, fd)
	case 3:
		return dispatchOutputScale(obj, listener, msg, fd)
	case 4:
		return dispatchOutputName(obj, listener, msg, fd)
	case 5:
		return dispatchOutputDescription(obj, listener, msg, fd)
	}
	return nil
}

func numFdsOutput(op uint16) (int, error) {
	if op >= 6 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
	}
	return 0, nil
}

func dispatchOutputGeometry(obj Object, listener OutputListener, msg []byte, fd []int) error {
	n := uint32(8)
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argX := int32(binary.NativeEndian.Uint32(msg[n : n+4]))
	n += 4
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argY := int32(binary.NativeEndian.Uint32(msg[n : n+4]))
	n += 4
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argPhysicalWidth := int32(binary.NativeEndian.Uint32(msg[n : n+4]))
	n += 4
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argPhysicalHeight := int32(binary.NativeEndian.Uint32(msg[n : n+4]))
	n += 4
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argSubpixel := int32(binary.NativeEndian.Uint32(msg[n : n+4]))
	n += 4
	argMake_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argMake_l == 0 {
		return ErrZeroLength
	}
	argMake_lr := (argMake_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argMake_lr {
		return ErrShortMessage
	}
	argMake := string(msg[n+4 : n+3+argMake_lr])
	n += 4 + argMake_lr
	argModel_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argModel_l == 0 {
		return ErrZeroLength
	}
	argModel_lr := (argModel_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argModel_lr {
		return ErrShortMessage
	}
	argModel := string(msg[n+4 : n+3+argModel_lr])
	n += 4 + argModel_lr
	if uint32(len(msg)) < n+4 {
		return ErrShortMessage
	}
	argTransform := int32(binary.NativeEndian.Uint32(msg[n : n+4]))
	n += 4
	listener.Geometry(argX, argY, argPhysicalWidth, argPhysicalHeight, OutputSubpixel(argSubpixel), argMake, argModel, OutputTransform(argTransform))
	return nil
}

func dispatchOutputMode(obj Object, listener OutputListener, msg []byte, fd []int) error {
	if len(msg) < 24 {
		return ErrShortMessage
	}
	argFlags := binary.NativeEndian.Uint32(msg[8:12])
	argWidth := int32(binary.NativeEndian.Uint32(msg[12:16]))
	argHeight := int32(binary.NativeEndian.Uint32(msg[16:20]))
	argRefresh := int32(binary.NativeEndian.Uint32(msg[20:24]))
	listener.Mode(OutputMode(argFlags), argWidth, argHeight, argRefresh)
	return nil
}

func dispatchOutputDone(obj Object, listener OutputListener, msg []byte, fd []int) error {
	listener.Done()
	return nil
}

func dispatchOutputScale(obj Object, listener OutputListener, msg []byte, fd []int) error {
	if len(msg) < 12 {
		return ErrShortMessage
	}
	argFactor := int32(binary.NativeEndian.Uint32(msg[8:12]))
	listener.Scale(argFactor)
	return nil
}

func dispatchOutputName(obj Object, listener OutputListener, msg []byte, fd []int) error {
	n := uint32(8)
	argName_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argName_l == 0 {
		return ErrZeroLength
	}
	argName_lr := (argName_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argName_lr {
		return ErrShortMessage
	}
	argName := string(msg[n+4 : n+3+argName_lr])
	n += 4 + argName_lr
	listener.Name(argName)
	return nil
}

func dispatchOutputDescription(obj Object, listener OutputListener, msg []byte, fd []int) error {
	n := uint32(8)
	argDescription_l := binary.NativeEndian.Uint32(msg[n : n+4])
	if argDescription_l == 0 {
		return ErrZeroLength
	}
	argDescription_lr := (argDescription_l + 3) & ^uint32(0x3)
	if uint32(len(msg)) < n+4+argDescription_lr {
		return ErrShortMessage
	}
	argDescription := string(msg[n+4 : n+3+argDescription_lr])
	n += 4 + argDescription_lr
	listener.Description(argDescription)
	return nil
}

func errorStrOutput(code uint32) string {
	return fmt.Sprintf("invalid OutputError(%d)", code)
}

type OutputListener interface {
	// # Properties of the output
	//
	// The geometry event describes geometric properties of the output.
	// The event is sent when binding to the output object and whenever
	// any of the properties change.
	//
	// The physical size can be set to zero if it doesn't make sense for this
	// output (e.g. for projectors or virtual outputs).
	//
	// The geometry event will be followed by a done event (starting from
	// version 2).
	//
	// Clients should use wl_surface.preferred_buffer_transform instead of the
	// transform advertised by this event to find the preferred buffer
	// transform to use for a surface.
	//
	// Note: wl_output only advertises partial information about the output
	// position and identification. Some compositors, for instance those not
	// implementing a desktop-style output layout or those exposing virtual
	// outputs, might fake this information. Instead of using x and y, clients
	// should use xdg_output.logical_position. Instead of using make and model,
	// clients should use name and description.
	Geometry(x int32, y int32, physicalWidth int32, physicalHeight int32, subpixel OutputSubpixel, make string, model string, transform OutputTransform)

	// # Advertise available modes for the output
	//
	// The mode event describes an available mode for the output.
	//
	// The event is sent when binding to the output object and there
	// will always be one mode, the current mode.  The event is sent
	// again if an output changes mode, for the mode that is now
	// current.  In other words, the current mode is always the last
	// mode that was received with the current flag set.
	//
	// Non-current modes are deprecated. A compositor can decide to only
	// advertise the current mode and never send other modes. Clients
	// should not rely on non-current modes.
	//
	// The size of a mode is given in physical hardware units of
	// the output device. This is not necessarily the same as
	// the output size in the global compositor space. For instance,
	// the output may be scaled, as described in wl_output.scale,
	// or transformed, as described in wl_output.transform. Clients
	// willing to retrieve the output size in the global compositor
	// space should use xdg_output.logical_size instead.
	//
	// The vertical refresh rate can be set to zero if it doesn't make
	// sense for this output (e.g. for virtual outputs).
	//
	// The mode event will be followed by a done event (starting from
	// version 2).
	//
	// Clients should not use the refresh rate to schedule frames. Instead,
	// they should use the wl_surface.frame event or the presentation-time
	// protocol.
	//
	// Note: this information is not always meaningful for all outputs. Some
	// compositors, such as those exposing virtual outputs, might fake the
	// refresh rate or the size.
	Mode(flags OutputMode, width int32, height int32, refresh int32)

	// # Sent all information about output
	//
	// This event is sent after all other properties have been
	// sent after binding to the output object and after any
	// other property changes done after that. This allows
	// changes to the output properties to be seen as
	// atomic, even if they happen via multiple events.
	Done()

	// # Output scaling properties
	//
	// This event contains scaling geometry information
	// that is not in the geometry event. It may be sent after
	// binding the output object or if the output scale changes
	// later. The compositor will emit a non-zero, positive
	// value for scale. If it is not sent, the client should
	// assume a scale of 1.
	//
	// A scale larger than 1 means that the compositor will
	// automatically scale surface buffers by this amount
	// when rendering. This is used for very high resolution
	// displays where applications rendering at the native
	// resolution would be too small to be legible.
	//
	// Clients should use wl_surface.preferred_buffer_scale
	// instead of this event to find the preferred buffer
	// scale to use for a surface.
	//
	// The scale event will be followed by a done event.
	Scale(factor int32)

	// # Name of this output
	//
	// Many compositors will assign user-friendly names to their outputs, show
	// them to the user, allow the user to refer to an output, etc. The client
	// may wish to know this name as well to offer the user similar behaviors.
	//
	// The name is a UTF-8 string with no convention defined for its contents.
	// Each name is unique among all wl_output globals. The name is only
	// guaranteed to be unique for the compositor instance.
	//
	// The same output name is used for all clients for a given wl_output
	// global. Thus, the name can be shared across processes to refer to a
	// specific wl_output global.
	//
	// The name is not guaranteed to be persistent across sessions, thus cannot
	// be used to reliably identify an output in e.g. configuration files.
	//
	// Examples of names include 'HDMI-A-1', 'WL-1', 'X11-1', etc. However, do
	// not assume that the name is a reflection of an underlying DRM connector,
	// X11 connection, etc.
	//
	// The name event is sent after binding the output object. This event is
	// only sent once per output object, and the name does not change over the
	// lifetime of the wl_output global.
	//
	// Compositors may re-use the same output name if the wl_output global is
	// destroyed and re-created later. Compositors should avoid re-using the
	// same name if possible.
	//
	// The name event will be followed by a done event.
	Name(name string)

	// # Human-readable description of this output
	//
	// Many compositors can produce human-readable descriptions of their
	// outputs. The client may wish to know this description as well, e.g. for
	// output selection purposes.
	//
	// The description is a UTF-8 string with no convention defined for its
	// contents. The description is not guaranteed to be unique among all
	// wl_output globals. Examples might include 'Foocorp 11" Display' or
	// 'Virtual X11 output via :1'.
	//
	// The description event is sent after binding the output object and
	// whenever the description changes. The description is optional, and may
	// not be sent at all.
	//
	// The description event will be followed by a done event.
	Description(description string)
}

// # Subpixel geometry information
//
// This enumeration describes how the physical
// pixels on an output are laid out.
type OutputSubpixel int32

const OutputSubpixelSince int = 0

const (
	OutputSubpixelUnknown       OutputSubpixel = 0 // Unknown geometry
	OutputSubpixelNone          OutputSubpixel = 1 // No geometry
	OutputSubpixelHorizontalRgb OutputSubpixel = 2 // Horizontal RGB
	OutputSubpixelHorizontalBgr OutputSubpixel = 3 // Horizontal BGR
	OutputSubpixelVerticalRgb   OutputSubpixel = 4 // Vertical RGB
	OutputSubpixelVerticalBgr   OutputSubpixel = 5 // Vertical BGR
)

const _OutputSubpixel_str = "unknownnonehorizontal_rgbhorizontal_bgrvertical_rgbvertical_bgr"

var _OutputSubpixel_idx = [...]uint8{0, 7, 11, 25, 39, 51, 63}

func (x OutputSubpixel) String() string {
	if x < 0 || x >= OutputSubpixel(len(_OutputSubpixel_idx)-1) {
		return fmt.Sprintf("OutputSubpixel(%d)", x)
	}
	return _OutputSubpixel_str[_OutputSubpixel_idx[x]:_OutputSubpixel_idx[x+1]]
}

// # Transformation applied to buffer contents
//
// This describes transformations that clients and compositors apply to
// buffer contents.
//
// The flipped values correspond to an initial flip around a
// vertical axis followed by rotation.
//
// The purpose is mainly to allow clients to render accordingly and
// tell the compositor, so that for fullscreen surfaces, the
// compositor will still be able to scan out directly from client
// surfaces.
type OutputTransform int32

const OutputTransformSince int = 0

const (
	OutputTransformNormal     OutputTransform = 0 // No transform
	OutputTransform90         OutputTransform = 1 // 90 degrees counter-clockwise
	OutputTransform180        OutputTransform = 2 // 180 degrees counter-clockwise
	OutputTransform270        OutputTransform = 3 // 270 degrees counter-clockwise
	OutputTransformFlipped    OutputTransform = 4 // 180 degree flip around a vertical axis
	OutputTransformFlipped90  OutputTransform = 5 // Flip and rotate 90 degrees counter-clockwise
	OutputTransformFlipped180 OutputTransform = 6 // Flip and rotate 180 degrees counter-clockwise
	OutputTransformFlipped270 OutputTransform = 7 // Flip and rotate 270 degrees counter-clockwise
)

const _OutputTransform_str = "normal90180270flippedflipped_90flipped_180flipped_270"

var _OutputTransform_idx = [...]uint8{0, 6, 8, 11, 14, 21, 31, 42, 53}

func (x OutputTransform) String() string {
	if x < 0 || x >= OutputTransform(len(_OutputTransform_idx)-1) {
		return fmt.Sprintf("OutputTransform(%d)", x)
	}
	return _OutputTransform_str[_OutputTransform_idx[x]:_OutputTransform_idx[x+1]]
}

// # Mode information
//
// These flags describe properties of an output mode.
// They are used in the flags bitfield of the mode event.
type OutputMode uint32

const OutputModeSince int = 0

const (
	OutputModeCurrent   OutputMode = 0x1 // Indicates this is the current mode
	OutputModePreferred OutputMode = 0x2 // Indicates this is the preferred mode
)

func (x OutputMode) String() string {
	return fmt.Sprintf("OutputMode(%x)", uint32(x))
}

// # Release the output object
//
// Using this request a client can tell the server that it is not going to
// use the output object anymore.
func (o *Output) Release() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Region interface
//
// A region object describes an area.
//
// Region objects are used to describe the opaque and input
// regions of a surface.
type Region Object

// Note: Do not modify this variable.
var RegionInterface = Interface{Name: "region"}

// # Destroy region
//
// Destroy the region.  This will invalidate the object ID.
func (o *Region) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Add rectangle to region
//
// Add the specified rectangle to the region.
func (o *Region) Add(x int32, y int32, width int32, height int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(width))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(height))
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Subtract rectangle from region
//
// Subtract the specified rectangle from the region.
func (o *Region) Subtract(x int32, y int32, width int32, height int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(width))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(height))
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Sub-surface compositing
//
// The global interface exposing sub-surface compositing capabilities.
// A wl_surface, that has sub-surfaces associated, is called the
// parent surface. Sub-surfaces can be arbitrarily nested and create
// a tree of sub-surfaces.
//
// The root surface in a tree of sub-surfaces is the main
// surface. The main surface cannot be a sub-surface, because
// sub-surfaces must always have a parent.
//
// A main surface with its sub-surfaces forms a (compound) window.
// For window management purposes, this set of wl_surface objects is
// to be considered as a single window, and it should also behave as
// such.
//
// The aim of sub-surfaces is to offload some of the compositing work
// within a window from clients to the compositor. A prime example is
// a video player with decorations and video in separate wl_surface
// objects. This should allow the compositor to pass YUV video buffer
// processing to dedicated overlay hardware when possible.
type Subcompositor Object

// Note: Do not modify this variable.
var SubcompositorInterface = Interface{Name: "subcompositor"}

type SubcompositorError int32

const SubcompositorErrorSince int = 0

const (
	SubcompositorErrorBadSurface SubcompositorError = 0 // The to-be sub-surface is invalid
	SubcompositorErrorBadParent  SubcompositorError = 1 // The to-be sub-surface parent is invalid
)

const _SubcompositorError_str = "bad_surfacebad_parent"

var _SubcompositorError_idx = [...]uint8{0, 11, 21}

func (x SubcompositorError) String() string {
	if x < 0 || x >= SubcompositorError(len(_SubcompositorError_idx)-1) {
		return fmt.Sprintf("SubcompositorError(%d)", x)
	}
	return _SubcompositorError_str[_SubcompositorError_idx[x]:_SubcompositorError_idx[x+1]]
}

// # Unbind from the subcompositor interface
//
// Informs the server that the client will not be using this
// protocol object anymore. This does not affect any other
// objects, wl_subsurface objects included.
func (o *Subcompositor) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Give a surface the role sub-surface
//
// Create a sub-surface interface for the given surface, and
// associate it with the given parent surface. This turns a
// plain wl_surface into a sub-surface.
//
// The to-be sub-surface must not already have another role, and it
// must not have an existing wl_subsurface object. Otherwise the
// bad_surface protocol error is raised.
//
// Adding sub-surfaces to a parent is a double-buffered operation on the
// parent (see wl_surface.commit). The effect of adding a sub-surface
// becomes visible on the next time the state of the parent surface is
// applied.
//
// The parent surface must not be one of the child surface's descendants,
// and the parent must be different from the child surface, otherwise the
// bad_parent protocol error is raised.
//
// This request modifies the behaviour of wl_surface.commit request on
// the sub-surface, see the documentation on wl_subsurface interface.
func (o *Subcompositor) GetSubsurface(surface Surface, parent Surface) Subsurface {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	id_Obj := (*Object)(o).MakeChild(0, &SubsurfaceInterface)
	id_Id := id_Obj.GetId()
	id := (Subsurface)(id_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], id_Id)
	n += 4
	surface_Id := (*Object)(&surface).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], surface_Id)
	n += 4
	parent_Id := (*Object)(&parent).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], parent_Id)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	return id
}

// # Sub-surface interface to a wl_surface
//
// An additional interface to a wl_surface object, which has been
// made a sub-surface. A sub-surface has one parent surface. A
// sub-surface's size and position are not limited to that of the parent.
// Particularly, a sub-surface is not automatically clipped to its
// parent's area.
//
// A sub-surface becomes mapped, when a non-NULL wl_buffer is applied
// and the parent surface is mapped. The order of which one happens
// first is irrelevant. A sub-surface is hidden if the parent becomes
// hidden, or if a NULL wl_buffer is applied. These rules apply
// recursively through the tree of surfaces.
//
// The behaviour of a wl_surface.commit request on a sub-surface
// depends on the sub-surface's mode. The possible modes are
// synchronized and desynchronized, see methods
// wl_subsurface.set_sync and wl_subsurface.set_desync. Synchronized
// mode caches the wl_surface state to be applied when the parent's
// state gets applied, and desynchronized mode applies the pending
// wl_surface state directly. A sub-surface is initially in the
// synchronized mode.
//
// Sub-surfaces also have another kind of state, which is managed by
// wl_subsurface requests, as opposed to wl_surface requests. This
// state includes the sub-surface position relative to the parent
// surface (wl_subsurface.set_position), and the stacking order of
// the parent and its sub-surfaces (wl_subsurface.place_above and
// .place_below). This state is applied when the parent surface's
// wl_surface state is applied, regardless of the sub-surface's mode.
// As the exception, set_sync and set_desync are effective immediately.
//
// The main surface can be thought to be always in desynchronized mode,
// since it does not have a parent in the sub-surfaces sense.
//
// Even if a sub-surface is in desynchronized mode, it will behave as
// in synchronized mode, if its parent surface behaves as in
// synchronized mode. This rule is applied recursively throughout the
// tree of surfaces. This means, that one can set a sub-surface into
// synchronized mode, and then assume that all its child and grand-child
// sub-surfaces are synchronized, too, without explicitly setting them.
//
// Destroying a sub-surface takes effect immediately. If you need to
// synchronize the removal of a sub-surface to the parent surface update,
// unmap the sub-surface first by attaching a NULL wl_buffer, update parent,
// and then destroy the sub-surface.
//
// If the parent wl_surface object is destroyed, the sub-surface is
// unmapped.
//
// A sub-surface never has the keyboard focus of any seat.
//
// The wl_surface.offset request is ignored: clients must use set_position
// instead to move the sub-surface.
type Subsurface Object

// Note: Do not modify this variable.
var SubsurfaceInterface = Interface{Name: "subsurface"}

type SubsurfaceError int32

const SubsurfaceErrorSince int = 0

const (
	SubsurfaceErrorBadSurface SubsurfaceError = 0 // wl_surface is not a sibling or the parent
)

const _SubsurfaceError_str = "bad_surface"

var _SubsurfaceError_idx = [...]uint8{0, 11}

func (x SubsurfaceError) String() string {
	if x < 0 || x >= SubsurfaceError(len(_SubsurfaceError_idx)-1) {
		return fmt.Sprintf("SubsurfaceError(%d)", x)
	}
	return _SubsurfaceError_str[_SubsurfaceError_idx[x]:_SubsurfaceError_idx[x+1]]
}

// # Remove sub-surface interface
//
// The sub-surface interface is removed from the wl_surface object
// that was turned into a sub-surface with a
// wl_subcompositor.get_subsurface request. The wl_surface's association
// to the parent is deleted. The wl_surface is unmapped immediately.
func (o *Subsurface) Destroy() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
	(*Object)(o).Destroy()
}

// # Reposition the sub-surface
//
// This schedules a sub-surface position change.
// The sub-surface will be moved so that its origin (top left
// corner pixel) will be at the location x, y of the parent surface
// coordinate system. The coordinates are not restricted to the parent
// surface area. Negative values are allowed.
//
// The scheduled coordinates will take effect whenever the state of the
// parent surface is applied.
//
// If more than one set_position request is invoked by the client before
// the commit of the parent surface, the position of a new request always
// replaces the scheduled position from any previous request.
//
// The initial position is 0, 0.
func (o *Subsurface) SetPosition(x int32, y int32) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	binary.NativeEndian.PutUint32(_buf[n:], uint32(x))
	n += 4
	binary.NativeEndian.PutUint32(_buf[n:], uint32(y))
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Restack the sub-surface
//
// This sub-surface is taken from the stack, and put back just
// above the reference surface, changing the z-order of the sub-surfaces.
// The reference surface must be one of the sibling surfaces, or the
// parent surface. Using any other surface, including this sub-surface,
// will cause a protocol error.
//
// The z-order is double-buffered. Requests are handled in order and
// applied immediately to a pending state. The final pending state is
// copied to the active state the next time the state of the parent
// surface is applied.
//
// A new sub-surface is initially added as the top-most in the stack
// of its siblings and parent.
func (o *Subsurface) PlaceAbove(sibling Surface) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	sibling_Id := (*Object)(&sibling).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], sibling_Id)
	n += 4
	var _hdr = uint32((n << 16) | 2)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Restack the sub-surface
//
// The sub-surface is placed just below the reference surface.
// See wl_subsurface.place_above.
func (o *Subsurface) PlaceBelow(sibling Surface) {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	sibling_Id := (*Object)(&sibling).GetId()
	binary.NativeEndian.PutUint32(_buf[n:], sibling_Id)
	n += 4
	var _hdr = uint32((n << 16) | 3)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set sub-surface to synchronized mode
//
// Change the commit behaviour of the sub-surface to synchronized
// mode, also described as the parent dependent mode.
//
// In synchronized mode, wl_surface.commit on a sub-surface will
// accumulate the committed state in a cache, but the state will
// not be applied and hence will not change the compositor output.
// The cached state is applied to the sub-surface immediately after
// the parent surface's state is applied. This ensures atomic
// updates of the parent and all its synchronized sub-surfaces.
// Applying the cached state will invalidate the cache, so further
// parent surface commits do not (re-)apply old state.
//
// See wl_subsurface for the recursive effect of this mode.
func (o *Subsurface) SetSync() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 4)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}

// # Set sub-surface to desynchronized mode
//
// Change the commit behaviour of the sub-surface to desynchronized
// mode, also described as independent or freely running mode.
//
// In desynchronized mode, wl_surface.commit on a sub-surface will
// apply the pending state directly, without caching, as happens
// normally with a wl_surface. Calling wl_surface.commit on the
// parent surface has no effect on the sub-surface's wl_surface
// state. This mode allows a sub-surface to be updated on its own.
//
// If cached state exists when wl_surface.commit is called in
// desynchronized mode, the pending state is added to the cached
// state, and applied as a whole. This invalidates the cache.
//
// Note: even if a sub-surface is set to desynchronized, a parent
// sub-surface may override it to behave as synchronized. For details,
// see wl_subsurface.
//
// If a surface's parent surface behaves as desynchronized, then
// the cached state is applied on set_desync.
func (o *Subsurface) SetDesync() {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	var _hdr = uint32((n << 16) | 5)
	binary.NativeEndian.PutUint32(_buf[:], (*Object)(o).GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	(*Object)(o).Enqueue(_buf[:n], _fd[:])
}
