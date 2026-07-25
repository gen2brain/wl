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

package wl

import "fmt"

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

type RegistryListener struct {
	// # Announce global object
	//
	// Notify the client of global objects.
	//
	// The event notifies the client that a global object with
	// the given name is now available, and it implements the
	// given version of the given interface.
	Global func(data any, self Registry, name uint32, iface string, version uint32) error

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
	GlobalRemove func(data any, self Registry, name uint32) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var RegistryInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchRegistryGlobal, dispatchRegistryGlobalRemove},
	NumFd:    []int{0, 0},
	Name:     "wl_registry",
}

// Destroy renders the Registry inert and prepares to recycle its ID.
func (o *Registry) Destroy() {
	(*Object)(o).Destroy()
}

// SetListener sets the event listener for the Registry. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Registry) SetListener(listener RegistryListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

func dispatchRegistryGlobal(O Object, M Message) error {
	name, err := M.ReadUint()
	if err != nil {
		return err
	}
	iface, err := M.ReadString(false)
	if err != nil {
		return err
	}
	version, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(RegistryListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "global", name, iface, version)
		return nil
	}

	F := L.Global
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "global", name, iface, version)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Registry(O), name, iface, version)
	}
	return R
}

func dispatchRegistryGlobalRemove(O Object, M Message) error {
	name, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(RegistryListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "global_remove", name)
		return nil
	}

	F := L.GlobalRemove
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "global_remove", name)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Registry(O), name)
	}
	return R
}

// # Bind an object to the display
//
// Binds a new, client-created object to the server using the
// specified name as the identifier.
func (S *Registry) Bind(name uint32, id *Interface, idVersion uint32) Object {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(name)
	R := M.WriteNewIdDynamic(O.GetDisplay(), id, idVersion)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "bind", name, id.Name, idVersion, NewId(R))
	}
	return R
}

// # Callback object
//
// Clients can handle the 'done' event to get notified when
// the related request is done.
//
// Note, because wl_callback objects are created from multiple independent
// factory interfaces, the wl_callback interface is frozen at version 1.
type Callback Object

type CallbackListener struct {
	// # Done event
	//
	// Notify the client when the related request is done.
	Done func(data any, self Callback, callbackData uint32) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var CallbackInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchCallbackDone},
	NumFd:    []int{0},
	Name:     "wl_callback",
}

// Destroy renders the Callback inert and prepares to recycle its ID.
func (o *Callback) Destroy() {
	(*Object)(o).Destroy()
}

// SetListener sets the event listener for the Callback. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Callback) SetListener(listener CallbackListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

func dispatchCallbackDone(O Object, M Message) error {
	callbackData, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(CallbackListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "done", callbackData)
		return nil
	}

	F := L.Done
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "done", callbackData)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Callback(O), callbackData)
	}
	O.Destroy()

	return R
}

// # The compositor singleton
//
// A compositor.  This object is a singleton global.  The
// compositor is in charge of combining the contents of multiple
// surfaces into one displayable output.
type Compositor Object

// Note: Do not modify this variable.
var CompositorInterface = Interface{
	ErrorStr: nil,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_compositor",
}

// Destroy renders the Compositor inert and prepares to recycle its ID.
func (o *Compositor) Destroy() {
	(*Object)(o).Destroy()
}

// # Create new surface
//
// Ask the compositor to create a new surface.
func (S *Compositor) CreateSurface() Surface {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &SurfaceInterface)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "create_surface", NewId(R))
	}
	return Surface(R)
}

// # Create new region
//
// Ask the compositor to create a new region.
func (S *Compositor) CreateRegion() Region {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &RegionInterface)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "create_region", NewId(R))
	}
	return Region(R)
}

// # Destroy wl_compositor
//
// This request destroys the wl_compositor. This has no effect on any other objects.
func (S *Compositor) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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
var ShmPoolInterface = Interface{
	ErrorStr: errorStrShmPool,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_shm_pool",
}

func errorStrShmPool(code uint32) string {
	return ShmPoolError(code).String()
}

// # wl_shm_pool error values
//
// These errors can be emitted in response to wl_shm_pool requests.
type ShmPoolError int32

const (
	ShmPoolErrorInvalidFormat ShmPoolError = 0 // Buffer format is not known
	ShmPoolErrorInvalidStride ShmPoolError = 1 // Invalid size or stride during buffer creation
)

const strShmPoolError = "invalid_formatinvalid_stride"

var idxShmPoolError = [...]uint8{0, 14, 28}

func (v ShmPoolError) String() string {
	if v < 0 || v >= ShmPoolError(len(idxShmPoolError)-1) {
		return fmt.Sprintf("ShmPoolError(%d)", v)
	}
	return strShmPoolError[idxShmPoolError[v]:idxShmPoolError[v+1]]
}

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
func (S *ShmPool) CreateBuffer(offset int32, width int32, height int32, stride int32, format ShmFormat) Buffer {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &BufferInterface)
	M.WriteInt(offset)
	M.WriteInt(width)
	M.WriteInt(height)
	M.WriteInt(stride)
	M.WriteUint(uint32(format))
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "create_buffer", NewId(R), offset, width, height, stride, uint32(format))
	}
	return Buffer(R)
}

// # Destroy the pool
//
// Destroy the shared memory pool.
//
// The mmapped memory will be released when all
// buffers that have been created from this pool
// are gone.
func (S *ShmPool) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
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
func (S *ShmPool) Resize(size int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(size)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "resize", size)
	}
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

type ShmListener struct {
	// # Pixel format description
	//
	// Informs the client about a valid pixel format that
	// can be used for buffers. Known formats include
	// argb8888 and xrgb8888.
	//
	// Extensions to drm_fourcc.h (or the format enum) do not require
	// increasing the wl_shm version; as a result, clients may receive format
	// codes which were not in the list at the time the client was made.
	Format func(data any, self Shm, format ShmFormat) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var ShmInterface = Interface{
	ErrorStr: errorStrShm,
	Dispatch: []func(Object, Message) error{dispatchShmFormat},
	NumFd:    []int{0},
	Name:     "wl_shm",
}

// Destroy renders the Shm inert and prepares to recycle its ID.
func (o *Shm) Destroy() {
	(*Object)(o).Destroy()
}

func errorStrShm(code uint32) string {
	return ShmError(code).String()
}

// SetListener sets the event listener for the Shm. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Shm) SetListener(listener ShmListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

// # wl_shm error values
//
// These errors can be emitted in response to wl_shm requests.
type ShmError int32

const (
	// Deprecated: This item was deprecated in version 3.
	ShmErrorInvalidFormat ShmError = 0 // Buffer format is not known
	ShmErrorInvalidStride ShmError = 1 // Invalid size or stride during pool creation
	ShmErrorInvalidFd     ShmError = 2 // Mmapping the file descriptor failed
)

const strShmError = "invalid_formatinvalid_strideinvalid_fd"

var idxShmError = [...]uint8{0, 14, 28, 38}

func (v ShmError) String() string {
	if v < 0 || v >= ShmError(len(idxShmError)-1) {
		return fmt.Sprintf("ShmError(%d)", v)
	}
	return strShmError[idxShmError[v]:idxShmError[v+1]]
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
// will be reported by the format event. See drm_fourcc.h for more detailed
// format descriptions.
//
// For all wl_shm formats and unless specified in another protocol
// extension, pre-multiplied alpha is used for pixel values.
type ShmFormat int32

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
	ShmFormatRgba4444             ShmFormat = 0x32314152 // 16-bit RGBA format, [15:0] R:G:B:A 4:4:4:4 little endian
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
	ShmFormatRgb161616            ShmFormat = 0x38344752 // [47:0] R:G:B 16:16:16 little endian
	ShmFormatBgr161616            ShmFormat = 0x38344742 // [47:0] B:G:R 16:16:16 little endian
	ShmFormatR16f                 ShmFormat = 0x48202052 // [15:0] R 16 little endian
	ShmFormatGr1616f              ShmFormat = 0x48205247 // [31:0] G:R 16:16 little endian
	ShmFormatBgr161616f           ShmFormat = 0x48524742 // [47:0] B:G:R 16:16:16 little endian
	ShmFormatR32f                 ShmFormat = 0x46202052 // [31:0] R 32 little endian
	ShmFormatGr3232f              ShmFormat = 0x46205247 // [63:0] G:R 32:32 little endian
	ShmFormatBgr323232f           ShmFormat = 0x46524742 // [95:0] B:G:R 32:32:32 little endian
	ShmFormatAbgr32323232f        ShmFormat = 0x46384241 // [127:0] A:B:G:R 32:32:32:32 little endian
	ShmFormatNv20                 ShmFormat = 0x3032564e // 2x1 subsampled Cr:Cb plane
	ShmFormatNv30                 ShmFormat = 0x3033564e // Non-subsampled Cr:Cb plane
	ShmFormatS010                 ShmFormat = 0x30313053 // 2x2 subsampled Cb (1) and Cr (2) planes 10 bits per channel
	ShmFormatS210                 ShmFormat = 0x30313253 // 2x1 subsampled Cb (1) and Cr (2) planes 10 bits per channel
	ShmFormatS410                 ShmFormat = 0x30313453 // Non-subsampled Cb (1) and Cr (2) planes 10 bits per channel
	ShmFormatS012                 ShmFormat = 0x32313053 // 2x2 subsampled Cb (1) and Cr (2) planes 12 bits per channel
	ShmFormatS212                 ShmFormat = 0x32313253 // 2x1 subsampled Cb (1) and Cr (2) planes 12 bits per channel
	ShmFormatS412                 ShmFormat = 0x32313453 // Non-subsampled Cb (1) and Cr (2) planes 12 bits per channel
	ShmFormatS016                 ShmFormat = 0x36313053 // 2x2 subsampled Cb (1) and Cr (2) planes 16 bits per channel
	ShmFormatS216                 ShmFormat = 0x36313253 // 2x1 subsampled Cb (1) and Cr (2) planes 16 bits per channel
	ShmFormatS416                 ShmFormat = 0x36313453 // Non-subsampled Cb (1) and Cr (2) planes 16 bits per channel
	ShmFormatXvuy2101010          ShmFormat = 0x30335958 // [31:0] x:Cr:Cb:Y 2:10:10:10 little endian
	ShmFormatP230                 ShmFormat = 0x30333250 // 2x1 subsampled Cr:Cb plane 10 bits per channel packed
	ShmFormatT430                 ShmFormat = 0x30333454
	ShmFormatY8                   ShmFormat = 0x59455247 // 8-bit Y-only
	ShmFormatXyyy2101010          ShmFormat = 0x34415059 // [31:0] x:Y2:Y1:Y0 2:10:10:10 little endian
)

const strShmFormat = "argb8888xrgb8888c8rgb332bgr233xrgb4444xbgr4444rgbx4444bgrx4444argb4444abgr4444rgba4444bgra4444xrgb1555xbgr1555rgbx5551bgrx5551argb1555abgr1555rgba5551bgra5551rgb565bgr565rgb888bgr888xbgr8888rgbx8888bgrx8888abgr8888rgba8888bgra8888xrgb2101010xbgr2101010rgbx1010102bgrx1010102argb2101010abgr2101010rgba1010102bgra1010102yuyvyvyuuyvyvyuyayuvnv12nv21nv16nv61yuv410yvu410yuv411yvu411yuv420yvu420yuv422yvu422yuv444yvu444r8r16rg88gr88rg1616gr1616xrgb16161616fxbgr16161616fargb16161616fabgr16161616fxyuv8888vuy888vuy101010y210y212y216y410y412y416xvyu2101010xvyu12_16161616xvyu16161616y0l0x0l0y0l2x0l2yuv420_8bityuv420_10bitxrgb8888_a8xbgr8888_a8rgbx8888_a8bgrx8888_a8rgb888_a8bgr888_a8rgb565_a8bgr565_a8nv24nv42p210p010p012p016axbxgxrx106106106106nv15q410q401xrgb16161616xbgr16161616argb16161616abgr16161616c1c2c4d1d2d4d8r1r2r4r10r12avuy8888xvuy8888p030rgb161616bgr161616r16fgr1616fbgr161616fr32fgr3232fbgr323232fabgr32323232fnv20nv30s010s210s410s012s212s412s016s216s416xvuy2101010p230t430y8xyyy2101010"

var mapShmFormat = map[ShmFormat]string{0: strShmFormat[0:8], 0x20203143: strShmFormat[799:801], 0x20203144: strShmFormat[805:807], 0x20203152: strShmFormat[813:815], 0x20203243: strShmFormat[801:803], 0x20203244: strShmFormat[807:809], 0x20203252: strShmFormat[815:817], 0x20203443: strShmFormat[803:805], 0x20203444: strShmFormat[809:811], 0x20203452: strShmFormat[817:819], 0x20203843: strShmFormat[16:18], 0x20203844: strShmFormat[811:813], 0x20203852: strShmFormat[414:416], 0x20303152: strShmFormat[819:822], 0x20323152: strShmFormat[822:825], 0x20363152: strShmFormat[416:419], 0x30313050: strShmFormat[707:711], 0x30313053: strShmFormat[926:930], 0x30313250: strShmFormat[703:707], 0x30313253: strShmFormat[930:934], 0x30313259: strShmFormat[514:518], 0x30313451: strShmFormat[743:747], 0x30313453: strShmFormat[934:938], 0x30313459: strShmFormat[526:530], 0x30314241: strShmFormat[719:739], 0x30315559: strShmFormat[603:615], 0x3032564e: strShmFormat[918:922], 0x30333050: strShmFormat[841:845], 0x30333250: strShmFormat[973:977], 0x30333454: strShmFormat[977:981], 0x30334142: strShmFormat[307:318], 0x30334152: strShmFormat[296:307], 0x30334241: strShmFormat[285:296], 0x30334258: strShmFormat[241:252], 0x30335241: strShmFormat[274:285], 0x30335258: strShmFormat[230:241], 0x30335556: strShmFormat[505:514], 0x3033564e: strShmFormat[922:926], 0x30335658: strShmFormat[538:549], 0x30335842: strShmFormat[263:274], 0x30335852: strShmFormat[252:263], 0x30335958: strShmFormat[962:973], 0x304c3058: strShmFormat[580:584], 0x304c3059: strShmFormat[576:580], 0x31303451: strShmFormat[747:751], 0x31315559: strShmFormat[366:372], 0x31315659: strShmFormat[372:378], 0x3132564e: strShmFormat[342:346], 0x3136564e: strShmFormat[350:354], 0x32313050: strShmFormat[711:715], 0x32313053: strShmFormat[938:942], 0x32313253: strShmFormat[942:946], 0x32313259: strShmFormat[518:522], 0x32313453: strShmFormat[946:950], 0x32313459: strShmFormat[530:534], 0x32314142: strShmFormat[86:94], 0x32314152: strShmFormat[78:86], 0x32314241: strShmFormat[70:78], 0x32314258: strShmFormat[38:46], 0x32315241: strShmFormat[62:70], 0x32315258: strShmFormat[30:38], 0x32315559: strShmFormat[378:384], 0x3231564e: strShmFormat[338:342], 0x32315659: strShmFormat[384:390], 0x32315842: strShmFormat[54:62], 0x32315852: strShmFormat[46:54], 0x32334752: strShmFormat[427:433], 0x32335247: strShmFormat[433:439], 0x3234564e: strShmFormat[699:703], 0x324c3058: strShmFormat[588:592], 0x324c3059: strShmFormat[584:588], 0x34324142: strShmFormat[222:230], 0x34324152: strShmFormat[214:222], 0x34324241: strShmFormat[206:214], 0x34324258: strShmFormat[182:190], 0x34324742: strShmFormat[176:182], 0x34324752: strShmFormat[170:176], 0x34325556: strShmFormat[499:505], 0x34325559: strShmFormat[402:408], 0x3432564e: strShmFormat[695:699], 0x34325659: strShmFormat[408:414], 0x34325842: strShmFormat[198:206], 0x34325852: strShmFormat[190:198], 0x34415059: strShmFormat[983:994], 0x35314142: strShmFormat[150:158], 0x35314152: strShmFormat[142:150], 0x35314241: strShmFormat[134:142], 0x35314258: strShmFormat[102:110], 0x35315241: strShmFormat[126:134], 0x35315258: strShmFormat[94:102], 0x3531564e: strShmFormat[739:743], 0x35315842: strShmFormat[118:126], 0x35315852: strShmFormat[110:118], 0x36313050: strShmFormat[715:719], 0x36313053: strShmFormat[950:954], 0x36313253: strShmFormat[954:958], 0x36313259: strShmFormat[522:526], 0x36313453: strShmFormat[958:962], 0x36313459: strShmFormat[534:538], 0x36314742: strShmFormat[164:170], 0x36314752: strShmFormat[158:164], 0x36315559: strShmFormat[390:396], 0x3631564e: strShmFormat[346:350], 0x36315659: strShmFormat[396:402], 0x36335658: strShmFormat[549:564], 0x38305559: strShmFormat[592:603], 0x38344241: strShmFormat[787:799], 0x38344258: strShmFormat[763:775], 0x38344742: strShmFormat[854:863], 0x38344752: strShmFormat[845:854], 0x38345241: strShmFormat[775:787], 0x38345258: strShmFormat[751:763], 0x38345658: strShmFormat[564:576], 0x38384752: strShmFormat[419:423], 0x38385247: strShmFormat[423:427], 0x38413542: strShmFormat[686:695], 0x38413552: strShmFormat[677:686], 0x38413842: strShmFormat[668:677], 0x38413852: strShmFormat[659:668], 0x38414258: strShmFormat[626:637], 0x38415258: strShmFormat[615:626], 0x38415842: strShmFormat[648:659], 0x38415852: strShmFormat[637:648], 0x38424752: strShmFormat[18:24], 0x38524742: strShmFormat[24:30], 0x39555659: strShmFormat[360:366], 0x39565559: strShmFormat[354:360], 0x46202052: strShmFormat[884:888], 0x46205247: strShmFormat[888:895], 0x46384241: strShmFormat[905:918], 0x46524742: strShmFormat[895:905], 0x48202052: strShmFormat[863:867], 0x48205247: strShmFormat[867:874], 0x48344241: strShmFormat[478:491], 0x48344258: strShmFormat[452:465], 0x48345241: strShmFormat[465:478], 0x48345258: strShmFormat[439:452], 0x48524742: strShmFormat[874:884], 0x55595659: strShmFormat[322:326], 0x56555941: strShmFormat[334:338], 0x56555958: strShmFormat[491:499], 0x56595559: strShmFormat[318:322], 0x59455247: strShmFormat[981:983], 0x59555641: strShmFormat[825:833], 0x59555658: strShmFormat[833:841], 0x59555956: strShmFormat[330:334], 0x59565955: strShmFormat[326:330], 1: strShmFormat[8:16]}

func (v ShmFormat) String() string {
	if str, ok := mapShmFormat[v]; ok {
		return str
	}
	return fmt.Sprintf("ShmFormat(%d)", v)
}

func dispatchShmFormat(O Object, M Message) error {
	format, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(ShmListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "format", uint32(format))
		return nil
	}

	F := L.Format
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "format", uint32(format))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Shm(O), ShmFormat(format))
	}
	return R
}

// # Create a shm pool
//
// Create a new wl_shm_pool object.
//
// The pool can be used to create shared memory based buffer
// objects.  The server will mmap size bytes of the passed file
// descriptor, to use as backing memory for the pool.
func (S *Shm) CreatePool(fd int, size int32) ShmPool {
	O := (*Object)(S)
	M := NewMessage(1)
	R := M.WriteNewIdStatic(*O, &ShmPoolInterface)
	M.WriteFd(fd)
	M.WriteInt(size)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "create_pool", NewId(R), fd, size)
	}
	return ShmPool(R)
}

// # Release the shm object
//
// Using this request a client can tell the server that it is not going to
// use the shm object anymore.
//
// Objects created via this interface remain unaffected.
func (S *Shm) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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

type BufferListener struct {
	// # Compositor releases buffer
	//
	// Sent when this wl_buffer is no longer used by the compositor.
	//
	// For more information on when release events may or may not be sent,
	// and what consequences it has, please see the description of
	// wl_surface.attach.
	//
	// If a client receives a release event before the frame callback
	// requested in the same wl_surface.commit that attaches this
	// wl_buffer to a surface, then the client is immediately free to
	// reuse the buffer and its backing storage, and does not need a
	// second buffer for the next surface content update. Typically
	// this is possible, when the compositor maintains a copy of the
	// wl_surface contents, e.g. as a GL texture. This is an important
	// optimization for GL(ES) compositors with wl_shm clients.
	Release func(data any, self Buffer) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var BufferInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchBufferRelease},
	NumFd:    []int{0},
	Name:     "wl_buffer",
}

// SetListener sets the event listener for the Buffer. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Buffer) SetListener(listener BufferListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

func dispatchBufferRelease(O Object, M Message) error {

	L, K := O.GetListener().(BufferListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "release")
		return nil
	}

	F := L.Release
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "release")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Buffer(O))
	}
	return R
}

// # Destroy a buffer
//
// Destroy a buffer. If and how you need to release the backing
// storage is defined by the buffer factory interface.
//
// For possible side-effects to a surface, see wl_surface.attach.
func (S *Buffer) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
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

type DataOfferListener struct {
	// # Advertise offered mime type
	//
	// Sent immediately after creating the wl_data_offer object.  One
	// event per offered mime type.
	Offer func(data any, self DataOffer, mimeType string) error

	// # Notify the source-side available actions
	//
	// This event indicates the actions offered by the data source. It
	// will be sent immediately after creating the wl_data_offer object,
	// or anytime the source side changes its offered actions through
	// wl_data_source.set_actions.
	SourceActions func(data any, self DataOffer, sourceActions DataDeviceManagerDndAction) error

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
	Action func(data any, self DataOffer, dndAction DataDeviceManagerDndAction) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var DataOfferInterface = Interface{
	ErrorStr: errorStrDataOffer,
	Dispatch: []func(Object, Message) error{dispatchDataOfferOffer, dispatchDataOfferSourceActions, dispatchDataOfferAction},
	NumFd:    []int{0, 0, 0},
	Name:     "wl_data_offer",
}

func errorStrDataOffer(code uint32) string {
	return DataOfferError(code).String()
}

// SetListener sets the event listener for the DataOffer. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *DataOffer) SetListener(listener DataOfferListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

type DataOfferError int32

const (
	DataOfferErrorInvalidFinish     DataOfferError = 0 // Finish request was called untimely
	DataOfferErrorInvalidActionMask DataOfferError = 1 // Action mask contains invalid values
	DataOfferErrorInvalidAction     DataOfferError = 2 // Action argument has an invalid value
	DataOfferErrorInvalidOffer      DataOfferError = 3 // Offer doesn't accept this request
)

const strDataOfferError = "invalid_finishinvalid_action_maskinvalid_actioninvalid_offer"

var idxDataOfferError = [...]uint8{0, 14, 33, 47, 60}

func (v DataOfferError) String() string {
	if v < 0 || v >= DataOfferError(len(idxDataOfferError)-1) {
		return fmt.Sprintf("DataOfferError(%d)", v)
	}
	return strDataOfferError[idxDataOfferError[v]:idxDataOfferError[v+1]]
}

func dispatchDataOfferOffer(O Object, M Message) error {
	mimeType, err := M.ReadString(false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataOfferListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "offer", mimeType)
		return nil
	}

	F := L.Offer
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "offer", mimeType)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataOffer(O), mimeType)
	}
	return R
}

func dispatchDataOfferSourceActions(O Object, M Message) error {
	sourceActions, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataOfferListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "source_actions", uint32(sourceActions))
		return nil
	}

	F := L.SourceActions
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "source_actions", uint32(sourceActions))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataOffer(O), DataDeviceManagerDndAction(sourceActions))
	}
	return R
}

func dispatchDataOfferAction(O Object, M Message) error {
	dndAction, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataOfferListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "action", uint32(dndAction))
		return nil
	}

	F := L.Action
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "action", uint32(dndAction))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataOffer(O), DataDeviceManagerDndAction(dndAction))
	}
	return R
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
func (S *DataOffer) Accept(serial uint32, mimeType string) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(serial)
	M.WriteString(mimeType, true)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "accept", serial, mimeType)
	}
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
func (S *DataOffer) Receive(mimeType string, fd int) {
	O := (*Object)(S)
	M := NewMessage(1)
	M.WriteString(mimeType, false)
	M.WriteFd(fd)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "receive", mimeType, fd)
	}
}

// # Destroy data offer
//
// Destroy the data offer.
func (S *DataOffer) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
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
func (S *DataOffer) Finish() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 3)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "finish")
	}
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
func (S *DataOffer) SetActions(dndActions DataDeviceManagerDndAction, preferredAction DataDeviceManagerDndAction) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(uint32(dndActions))
	M.WriteUint(uint32(preferredAction))
	M.WriteHeader(O.GetId(), 4)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_actions", uint32(dndActions), uint32(preferredAction))
	}
}

// # Offer to transfer data
//
// The wl_data_source object is the source side of a wl_data_offer.
// It is created by the source client in a data transfer and
// provides a way to describe the offered data and a way to respond
// to requests to transfer the data.
type DataSource Object

type DataSourceListener struct {
	// # A target accepts an offered mime type
	//
	// Sent when a target accepts pointer_focus or motion events.  If
	// a target does not accept any of the offered types, type is NULL.
	//
	// Used for feedback during drag-and-drop.
	Target func(data any, self DataSource, mimeType string) error

	// # Send the data
	//
	// Request for data from the client.  Send the data as the
	// specified mime type over the passed file descriptor, then
	// close it.
	Send func(data any, self DataSource, mimeType string, fd int) error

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
	Cancelled func(data any, self DataSource) error

	// # The drag-and-drop operation physically finished
	//
	// The user performed the drop action. This event does not indicate
	// acceptance, wl_data_source.cancelled may still be emitted afterwards
	// if the drop destination does not accept any mime type.
	//
	// However, this event might not be received if the compositor cancelled
	// the drag-and-drop operation before this event could happen.
	//
	// Note that the data_source may still be used in the future and should
	// not be destroyed here.
	DndDropPerformed func(data any, self DataSource) error

	// # The drag-and-drop operation concluded
	//
	// The drop destination finished interoperating with this data
	// source, so the client is now free to destroy this data source and
	// free all associated data.
	//
	// If the action used to perform the operation was "move", the
	// source can now delete the transferred data.
	DndFinished func(data any, self DataSource) error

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
	// always be applied in wl_data_source.dnd_finished.
	//
	// Clients can trigger cursor surface changes from this point, so
	// they reflect the current action.
	Action func(data any, self DataSource, dndAction DataDeviceManagerDndAction) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var DataSourceInterface = Interface{
	ErrorStr: errorStrDataSource,
	Dispatch: []func(Object, Message) error{dispatchDataSourceTarget, dispatchDataSourceSend, dispatchDataSourceCancelled, dispatchDataSourceDndDropPerformed, dispatchDataSourceDndFinished, dispatchDataSourceAction},
	NumFd:    []int{0, 1, 0, 0, 0, 0},
	Name:     "wl_data_source",
}

func errorStrDataSource(code uint32) string {
	return DataSourceError(code).String()
}

// SetListener sets the event listener for the DataSource. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *DataSource) SetListener(listener DataSourceListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

type DataSourceError int32

const (
	DataSourceErrorInvalidActionMask DataSourceError = 0 // Action mask contains invalid values
	DataSourceErrorInvalidSource     DataSourceError = 1 // Source doesn't accept this request
)

const strDataSourceError = "invalid_action_maskinvalid_source"

var idxDataSourceError = [...]uint8{0, 19, 33}

func (v DataSourceError) String() string {
	if v < 0 || v >= DataSourceError(len(idxDataSourceError)-1) {
		return fmt.Sprintf("DataSourceError(%d)", v)
	}
	return strDataSourceError[idxDataSourceError[v]:idxDataSourceError[v+1]]
}

func dispatchDataSourceTarget(O Object, M Message) error {
	mimeType, err := M.ReadString(true)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataSourceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "target", mimeType)
		return nil
	}

	F := L.Target
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "target", mimeType)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataSource(O), mimeType)
	}
	return R
}

func dispatchDataSourceSend(O Object, M Message) error {
	mimeType, err := M.ReadString(false)
	if err != nil {
		return err
	}
	fd := M.ReadFd()

	L, K := O.GetListener().(DataSourceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "send", mimeType, fd)
		return nil
	}

	F := L.Send
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "send", mimeType, fd)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataSource(O), mimeType, fd)
	}
	return R
}

func dispatchDataSourceCancelled(O Object, M Message) error {

	L, K := O.GetListener().(DataSourceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "cancelled")
		return nil
	}

	F := L.Cancelled
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "cancelled")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataSource(O))
	}
	return R
}

func dispatchDataSourceDndDropPerformed(O Object, M Message) error {

	L, K := O.GetListener().(DataSourceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "dnd_drop_performed")
		return nil
	}

	F := L.DndDropPerformed
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "dnd_drop_performed")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataSource(O))
	}
	return R
}

func dispatchDataSourceDndFinished(O Object, M Message) error {

	L, K := O.GetListener().(DataSourceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "dnd_finished")
		return nil
	}

	F := L.DndFinished
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "dnd_finished")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataSource(O))
	}
	return R
}

func dispatchDataSourceAction(O Object, M Message) error {
	dndAction, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataSourceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "action", uint32(dndAction))
		return nil
	}

	F := L.Action
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "action", uint32(dndAction))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataSource(O), DataDeviceManagerDndAction(dndAction))
	}
	return R
}

// # Add an offered mime type
//
// This request adds a mime type to the set of mime types
// advertised to targets.  Can be called several times to offer
// multiple types.
func (S *DataSource) Offer(mimeType string) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteString(mimeType, false)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "offer", mimeType)
	}
}

// # Destroy the data source
//
// Destroy the data source.
func (S *DataSource) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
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
func (S *DataSource) SetActions(dndActions DataDeviceManagerDndAction) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(uint32(dndActions))
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_actions", uint32(dndActions))
	}
}

// # Data transfer device
//
// There is one wl_data_device per seat which can be obtained
// from the global wl_data_device_manager singleton.
//
// A wl_data_device provides access to inter-client data transfer
// mechanisms such as copy-and-paste and drag-and-drop.
type DataDevice Object

type DataDeviceListener struct {
	// # Introduce a new wl_data_offer
	//
	// The data_offer event introduces a new wl_data_offer object,
	// which will subsequently be used in either the
	// data_device.enter event (for drag-and-drop) or the
	// data_device.selection event (for selections).  Immediately
	// following the data_device.data_offer event, the new data_offer
	// object will send out data_offer.offer events to describe the
	// mime types it offers.
	DataOffer func(data any, self DataDevice, id DataOffer) error

	// # Initiate drag-and-drop session
	//
	// This event is sent when an active drag-and-drop pointer enters
	// a surface owned by the client.  The position of the pointer at
	// enter time is provided by the x and y arguments, in surface-local
	// coordinates.
	Enter func(data any, self DataDevice, serial uint32, surface Surface, x float64, y float64, id DataOffer) error

	// # End drag-and-drop session
	//
	// This event is sent when the drag-and-drop pointer leaves the
	// surface and the session ends.  The client must destroy the
	// wl_data_offer introduced at enter time at this point.
	Leave func(data any, self DataDevice) error

	// # Drag-and-drop session motion
	//
	// This event is sent when the drag-and-drop pointer moves within
	// the currently focused surface. The new position of the pointer
	// is provided by the x and y arguments, in surface-local
	// coordinates.
	Motion func(data any, self DataDevice, time uint32, x float64, y float64) error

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
	Drop func(data any, self DataDevice) error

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
	Selection func(data any, self DataDevice, id DataOffer) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var DataDeviceInterface = Interface{
	ErrorStr: errorStrDataDevice,
	Dispatch: []func(Object, Message) error{dispatchDataDeviceDataOffer, dispatchDataDeviceEnter, dispatchDataDeviceLeave, dispatchDataDeviceMotion, dispatchDataDeviceDrop, dispatchDataDeviceSelection},
	NumFd:    []int{0, 0, 0, 0, 0, 0},
	Name:     "wl_data_device",
}

// Destroy renders the DataDevice inert and prepares to recycle its ID.
func (o *DataDevice) Destroy() {
	(*Object)(o).Destroy()
}

func errorStrDataDevice(code uint32) string {
	return DataDeviceError(code).String()
}

// SetListener sets the event listener for the DataDevice. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *DataDevice) SetListener(listener DataDeviceListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

type DataDeviceError int32

const (
	DataDeviceErrorRole       DataDeviceError = 0 // Given wl_surface has another role
	DataDeviceErrorUsedSource DataDeviceError = 1 // Source has already been used
)

const strDataDeviceError = "roleused_source"

var idxDataDeviceError = [...]uint8{0, 4, 15}

func (v DataDeviceError) String() string {
	if v < 0 || v >= DataDeviceError(len(idxDataDeviceError)-1) {
		return fmt.Sprintf("DataDeviceError(%d)", v)
	}
	return strDataDeviceError[idxDataDeviceError[v]:idxDataDeviceError[v+1]]
}

func dispatchDataDeviceDataOffer(O Object, M Message) error {
	id, err := M.ReadNewId(O, &DataOfferInterface)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataDeviceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "data_offer", NewId(id))
		return nil
	}

	F := L.DataOffer
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "data_offer", NewId(id))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataDevice(O), DataOffer(id))
	}
	return R
}

func dispatchDataDeviceEnter(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	surface, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}
	x, err := M.ReadFixed()
	if err != nil {
		return err
	}
	y, err := M.ReadFixed()
	if err != nil {
		return err
	}
	id, err := M.ReadObject(O.GetDisplay(), true)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataDeviceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "enter", serial, Object(surface), x, y, Object(id))
		return nil
	}

	F := L.Enter
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "enter", serial, Object(surface), x, y, Object(id))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataDevice(O), serial, Surface(surface), x, y, DataOffer(id))
	}
	return R
}

func dispatchDataDeviceLeave(O Object, M Message) error {

	L, K := O.GetListener().(DataDeviceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "leave")
		return nil
	}

	F := L.Leave
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "leave")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataDevice(O))
	}
	return R
}

func dispatchDataDeviceMotion(O Object, M Message) error {
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	x, err := M.ReadFixed()
	if err != nil {
		return err
	}
	y, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataDeviceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "motion", time, x, y)
		return nil
	}

	F := L.Motion
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "motion", time, x, y)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataDevice(O), time, x, y)
	}
	return R
}

func dispatchDataDeviceDrop(O Object, M Message) error {

	L, K := O.GetListener().(DataDeviceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "drop")
		return nil
	}

	F := L.Drop
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "drop")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataDevice(O))
	}
	return R
}

func dispatchDataDeviceSelection(O Object, M Message) error {
	id, err := M.ReadObject(O.GetDisplay(), true)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(DataDeviceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "selection", Object(id))
		return nil
	}

	F := L.Selection
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "selection", Object(id))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), DataDevice(O), DataOffer(id))
	}
	return R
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
func (S *DataDevice) StartDrag(source DataSource, origin Surface, icon Surface, serial uint32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(source), true)
	M.WriteObject(Object(origin), false)
	M.WriteObject(Object(icon), true)
	M.WriteUint(serial)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "start_drag", Object(source), Object(origin), Object(icon), serial)
	}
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
func (S *DataDevice) SetSelection(source DataSource, serial uint32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(source), true)
	M.WriteUint(serial)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_selection", Object(source), serial)
	}
}

// # Destroy data device
//
// This request destroys the data device.
func (S *DataDevice) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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
var DataDeviceManagerInterface = Interface{
	ErrorStr: nil,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_data_device_manager",
}

// Destroy renders the DataDeviceManager inert and prepares to recycle its ID.
func (o *DataDeviceManager) Destroy() {
	(*Object)(o).Destroy()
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

const (
	DataDeviceManagerDndActionNone DataDeviceManagerDndAction = 0 // No action
	DataDeviceManagerDndActionCopy DataDeviceManagerDndAction = 1 // Copy action
	DataDeviceManagerDndActionMove DataDeviceManagerDndAction = 2 // Move action
	DataDeviceManagerDndActionAsk  DataDeviceManagerDndAction = 4 // Ask action
)

func (v DataDeviceManagerDndAction) String() string {
	return fmt.Sprintf("DataDeviceManagerDndAction(%x)", uint32(v))
}

// # Create a new data source
//
// Create a new data source.
func (S *DataDeviceManager) CreateDataSource() DataSource {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &DataSourceInterface)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "create_data_source", NewId(R))
	}
	return DataSource(R)
}

// # Create a new data device
//
// Create a new data device for a given seat.
func (S *DataDeviceManager) GetDataDevice(seat Seat) DataDevice {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &DataDeviceInterface)
	M.WriteObject(Object(seat), false)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_data_device", NewId(R), Object(seat))
	}
	return DataDevice(R)
}

// # Destroy wl_data_device_manager
//
// This request destroys the wl_data_device_manager. This has no effect on any other
// objects.
func (S *DataDeviceManager) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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
var ShellInterface = Interface{
	ErrorStr: errorStrShell,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_shell",
}

// Destroy renders the Shell inert and prepares to recycle its ID.
func (o *Shell) Destroy() {
	(*Object)(o).Destroy()
}

func errorStrShell(code uint32) string {
	return ShellError(code).String()
}

type ShellError int32

const (
	ShellErrorRole ShellError = 0 // Given wl_surface has another role
)

const strShellError = "role"

var idxShellError = [...]uint8{0, 4}

func (v ShellError) String() string {
	if v < 0 || v >= ShellError(len(idxShellError)-1) {
		return fmt.Sprintf("ShellError(%d)", v)
	}
	return strShellError[idxShellError[v]:idxShellError[v+1]]
}

// # Create a shell surface from a surface
//
// Create a shell surface for an existing surface. This gives
// the wl_surface the role of a shell surface. If the wl_surface
// already has another role, it raises a protocol error.
//
// Only one shell surface can be associated with a given surface.
func (S *Shell) GetShellSurface(surface Surface) ShellSurface {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &ShellSurfaceInterface)
	M.WriteObject(Object(surface), false)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_shell_surface", NewId(R), Object(surface))
	}
	return ShellSurface(R)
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

type ShellSurfaceListener struct {
	// # Ping client
	//
	// Ping a client to check if it is receiving events and sending
	// requests. A client is expected to reply with a pong request.
	Ping func(data any, self ShellSurface, serial uint32) error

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
	Configure func(data any, self ShellSurface, edges ShellSurfaceResize, width int32, height int32) error

	// # Popup interaction is done
	//
	// The popup_done event is sent out when a popup grab is broken,
	// that is, when the user clicks a surface that doesn't belong
	// to the client owning the popup surface.
	PopupDone func(data any, self ShellSurface) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var ShellSurfaceInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchShellSurfacePing, dispatchShellSurfaceConfigure, dispatchShellSurfacePopupDone},
	NumFd:    []int{0, 0, 0},
	Name:     "wl_shell_surface",
}

// Destroy renders the ShellSurface inert and prepares to recycle its ID.
func (o *ShellSurface) Destroy() {
	(*Object)(o).Destroy()
}

// SetListener sets the event listener for the ShellSurface. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *ShellSurface) SetListener(listener ShellSurfaceListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

// # Edge values for resizing
//
// These values are used to indicate which edge of a surface
// is being dragged in a resize operation. The server may
// use this information to adapt its behavior, e.g. choose
// an appropriate cursor image.
type ShellSurfaceResize uint32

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

func (v ShellSurfaceResize) String() string {
	return fmt.Sprintf("ShellSurfaceResize(%x)", uint32(v))
}

// # Details of transient behaviour
//
// These flags specify details of the expected behaviour
// of transient surfaces. Used in the set_transient request.
type ShellSurfaceTransient uint32

const (
	ShellSurfaceTransientInactive ShellSurfaceTransient = 0x1 // Do not set keyboard focus
)

func (v ShellSurfaceTransient) String() string {
	return fmt.Sprintf("ShellSurfaceTransient(%x)", uint32(v))
}

// # Different method to set the surface fullscreen
//
// Hints to indicate to the compositor how to deal with a conflict
// between the dimensions of the surface and the dimensions of the
// output. The compositor is free to ignore this parameter.
type ShellSurfaceFullscreenMethod int32

const (
	ShellSurfaceFullscreenMethodDefault ShellSurfaceFullscreenMethod = 0 // No preference, apply default policy
	ShellSurfaceFullscreenMethodScale   ShellSurfaceFullscreenMethod = 1 // Scale, preserve the surface's aspect ratio and center on output
	ShellSurfaceFullscreenMethodDriver  ShellSurfaceFullscreenMethod = 2 // Switch output mode to the smallest mode that can fit the surface, add black borders to compensate size mismatch
	ShellSurfaceFullscreenMethodFill    ShellSurfaceFullscreenMethod = 3 // No upscaling, center on output and add black borders to compensate size mismatch
)

const strShellSurfaceFullscreenMethod = "defaultscaledriverfill"

var idxShellSurfaceFullscreenMethod = [...]uint8{0, 7, 12, 18, 22}

func (v ShellSurfaceFullscreenMethod) String() string {
	if v < 0 || v >= ShellSurfaceFullscreenMethod(len(idxShellSurfaceFullscreenMethod)-1) {
		return fmt.Sprintf("ShellSurfaceFullscreenMethod(%d)", v)
	}
	return strShellSurfaceFullscreenMethod[idxShellSurfaceFullscreenMethod[v]:idxShellSurfaceFullscreenMethod[v+1]]
}

func dispatchShellSurfacePing(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(ShellSurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "ping", serial)
		return nil
	}

	F := L.Ping
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "ping", serial)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), ShellSurface(O), serial)
	}
	return R
}

func dispatchShellSurfaceConfigure(O Object, M Message) error {
	edges, err := M.ReadUint()
	if err != nil {
		return err
	}
	width, err := M.ReadInt()
	if err != nil {
		return err
	}
	height, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(ShellSurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "configure", uint32(edges), width, height)
		return nil
	}

	F := L.Configure
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "configure", uint32(edges), width, height)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), ShellSurface(O), ShellSurfaceResize(edges), width, height)
	}
	return R
}

func dispatchShellSurfacePopupDone(O Object, M Message) error {

	L, K := O.GetListener().(ShellSurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "popup_done")
		return nil
	}

	F := L.PopupDone
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "popup_done")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), ShellSurface(O))
	}
	return R
}

// # Respond to a ping event
//
// A client must respond to a ping event with a pong request or
// the client may be deemed unresponsive.
func (S *ShellSurface) Pong(serial uint32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(serial)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "pong", serial)
	}
}

// # Start an interactive move
//
// Start a pointer-driven move of the surface.
//
// This request must be used in response to a button press event.
// The server may ignore move requests depending on the state of
// the surface (e.g. fullscreen or maximized).
func (S *ShellSurface) Move(seat Seat, serial uint32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(seat), false)
	M.WriteUint(serial)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "move", Object(seat), serial)
	}
}

// # Start an interactive resize
//
// Start a pointer-driven resizing of the surface.
//
// This request must be used in response to a button press event.
// The server may ignore resize requests depending on the state of
// the surface (e.g. fullscreen or maximized).
func (S *ShellSurface) Resize(seat Seat, serial uint32, edges ShellSurfaceResize) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(seat), false)
	M.WriteUint(serial)
	M.WriteUint(uint32(edges))
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "resize", Object(seat), serial, uint32(edges))
	}
}

// # Make the surface a toplevel surface
//
// Map the surface as a toplevel surface.
//
// A toplevel surface is not fullscreen, maximized or transient.
func (S *ShellSurface) SetToplevel() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 3)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_toplevel")
	}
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
func (S *ShellSurface) SetTransient(parent Surface, x int32, y int32, flags ShellSurfaceTransient) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(parent), false)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteUint(uint32(flags))
	M.WriteHeader(O.GetId(), 4)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_transient", Object(parent), x, y, uint32(flags))
	}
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
func (S *ShellSurface) SetFullscreen(method ShellSurfaceFullscreenMethod, framerate uint32, output Output) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(uint32(method))
	M.WriteUint(framerate)
	M.WriteObject(Object(output), true)
	M.WriteHeader(O.GetId(), 5)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_fullscreen", uint32(method), framerate, Object(output))
	}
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
func (S *ShellSurface) SetPopup(seat Seat, serial uint32, parent Surface, x int32, y int32, flags ShellSurfaceTransient) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(seat), false)
	M.WriteUint(serial)
	M.WriteObject(Object(parent), false)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteUint(uint32(flags))
	M.WriteHeader(O.GetId(), 6)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_popup", Object(seat), serial, Object(parent), x, y, uint32(flags))
	}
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
func (S *ShellSurface) SetMaximized(output Output) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(output), true)
	M.WriteHeader(O.GetId(), 7)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_maximized", Object(output))
	}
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
func (S *ShellSurface) SetTitle(title string) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteString(title, false)
	M.WriteHeader(O.GetId(), 8)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_title", title)
	}
}

// # Set surface class
//
// Set a class for the surface.
//
// The surface class identifies the general class of applications
// to which the surface belongs. A common convention is to use the
// file name (or the full path if it is a non-standard location) of
// the application's .desktop file as the class.
func (S *ShellSurface) SetClass(class string) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteString(class, false)
	M.WriteHeader(O.GetId(), 9)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_class", class)
	}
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

type SurfaceListener struct {
	// # Surface enters an output
	//
	// This is emitted whenever a surface's creation, movement, or resizing
	// results in some part of it being within the scanout region of an
	// output.
	//
	// Note that a surface may be overlapping with zero or more outputs.
	Enter func(data any, self Surface, output Output) error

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
	Leave func(data any, self Surface, output Output) error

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
	PreferredBufferScale func(data any, self Surface, factor int32) error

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
	PreferredBufferTransform func(data any, self Surface, transform OutputTransform) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var SurfaceInterface = Interface{
	ErrorStr: errorStrSurface,
	Dispatch: []func(Object, Message) error{dispatchSurfaceEnter, dispatchSurfaceLeave, dispatchSurfacePreferredBufferScale, dispatchSurfacePreferredBufferTransform},
	NumFd:    []int{0, 0, 0, 0},
	Name:     "wl_surface",
}

func errorStrSurface(code uint32) string {
	return SurfaceError(code).String()
}

// SetListener sets the event listener for the Surface. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Surface) SetListener(listener SurfaceListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

// # wl_surface error values
//
// These errors can be emitted in response to wl_surface requests.
type SurfaceError int32

const (
	SurfaceErrorInvalidScale      SurfaceError = 0 // Buffer scale value is invalid
	SurfaceErrorInvalidTransform  SurfaceError = 1 // Buffer transform value is invalid
	SurfaceErrorInvalidSize       SurfaceError = 2 // Buffer size is invalid
	SurfaceErrorInvalidOffset     SurfaceError = 3 // Buffer offset is invalid
	SurfaceErrorDefunctRoleObject SurfaceError = 4 // Surface was destroyed before its role object
	SurfaceErrorNoBuffer          SurfaceError = 5 // No buffer was attached
)

const strSurfaceError = "invalid_scaleinvalid_transforminvalid_sizeinvalid_offsetdefunct_role_objectno_buffer"

var idxSurfaceError = [...]uint8{0, 13, 30, 42, 56, 75, 84}

func (v SurfaceError) String() string {
	if v < 0 || v >= SurfaceError(len(idxSurfaceError)-1) {
		return fmt.Sprintf("SurfaceError(%d)", v)
	}
	return strSurfaceError[idxSurfaceError[v]:idxSurfaceError[v+1]]
}

func dispatchSurfaceEnter(O Object, M Message) error {
	output, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(SurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "enter", Object(output))
		return nil
	}

	F := L.Enter
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "enter", Object(output))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Surface(O), Output(output))
	}
	return R
}

func dispatchSurfaceLeave(O Object, M Message) error {
	output, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(SurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "leave", Object(output))
		return nil
	}

	F := L.Leave
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "leave", Object(output))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Surface(O), Output(output))
	}
	return R
}

func dispatchSurfacePreferredBufferScale(O Object, M Message) error {
	factor, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(SurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "preferred_buffer_scale", factor)
		return nil
	}

	F := L.PreferredBufferScale
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "preferred_buffer_scale", factor)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Surface(O), factor)
	}
	return R
}

func dispatchSurfacePreferredBufferTransform(O Object, M Message) error {
	transform, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(SurfaceListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "preferred_buffer_transform", uint32(transform))
		return nil
	}

	F := L.PreferredBufferTransform
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "preferred_buffer_transform", uint32(transform))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Surface(O), OutputTransform(transform))
	}
	return R
}

// # Delete surface
//
// Deletes the surface and invalidates its object ID.
func (S *Surface) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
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
// case. Instead, clients hitting this case should use
// wl_surface.get_release or use a protocol extension providing per-commit
// release notifications (if none of these options are available, a
// fallback can be implemented by creating multiple wl_buffer objects from
// the same backing storage).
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
func (S *Surface) Attach(buffer Buffer, x int32, y int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(buffer), true)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "attach", Object(buffer), x, y)
	}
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
func (S *Surface) Damage(x int32, y int32, width int32, height int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteInt(width)
	M.WriteInt(height)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "damage", x, y, width, height)
	}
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
func (S *Surface) Frame() Callback {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &CallbackInterface)
	M.WriteHeader(O.GetId(), 3)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "frame", NewId(R))
	}
	return Callback(R)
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
func (S *Surface) SetOpaqueRegion(region Region) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(region), true)
	M.WriteHeader(O.GetId(), 4)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_opaque_region", Object(region))
	}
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
func (S *Surface) SetInputRegion(region Region) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(region), true)
	M.WriteHeader(O.GetId(), 5)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_input_region", Object(region))
	}
}

// # Commit pending surface state
//
// Surface state (input, opaque, and damage regions, attached buffers,
// etc.) is double-buffered. Protocol requests modify the pending state,
// as opposed to the active state in use by the compositor.
//
// All requests that need a commit to become effective are documented
// to affect double-buffered state.
//
// Other interfaces may add further double-buffered surface state.
//
// A commit request atomically creates a Content Update (CU) from the
// pending state, even if the pending state has not been touched. The
// content update is placed at the end of a per-surface queue until it
// becomes active. After commit, the new pending state is as documented for
// each related request.
//
// A CU is either a Desync Content Update (DCU) or a Sync Content Update
// (SCU). If the surface is effectively synchronized at the commit request,
// it is a SCU, otherwise a DCU.
//
// When a surface transitions from effectively synchronized to effectively
// desynchronized, all SCUs in its queue which are not reachable by any
// DCU become DCUs and dependency edges from outside the queue to these CUs
// are removed.
//
// See wl_subsurface for the definition of 'effectively synchronized' and
// 'effectively desynchronized'.
//
// When a CU is placed in the queue, the CU has a dependency on the CU in
// front of it and to the SCU at end of the queue of every direct child
// surface if that SCU exists and does not have another dependent. This can
// form a directed acyclic graph of CUs with dependencies as edges.
//
// In addition to surface state, the CU can have constraints that must be
// satisfied before it can be applied. Other interfaces may add CU
// constraints.
//
// All DCUs which do not have a SCU in front of themselves in their queue,
// are candidates. If the graph that's reachable by a candidate does not
// have any unsatisfied constraints, the entire graph must be applied
// atomically.
//
// When a CU is applied, the wl_buffer is applied before all other state.
// This means that all coordinates in double-buffered state are relative to
// the newly attached wl_buffers, except for wl_surface.attach itself. If
// there is no newly attached wl_buffer, the coordinates are relative to
// the previous content update.
func (S *Surface) Commit() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 6)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "commit")
	}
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
func (S *Surface) SetBufferTransform(transform OutputTransform) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(int32(transform))
	M.WriteHeader(O.GetId(), 7)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_buffer_transform", int32(transform))
	}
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
func (S *Surface) SetBufferScale(scale int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(scale)
	M.WriteHeader(O.GetId(), 8)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_buffer_scale", scale)
	}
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
func (S *Surface) DamageBuffer(x int32, y int32, width int32, height int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteInt(width)
	M.WriteInt(height)
	M.WriteHeader(O.GetId(), 9)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "damage_buffer", x, y, width, height)
	}
}

// # Set the surface contents offset
//
// The x and y arguments specify the location of the new pending
// buffer's upper left corner, relative to the current buffer's upper
// left corner, in surface-local coordinates. In other words, the
// x and y, combined with the new surface size define in which
// directions the surface's size changes.
//
// The exact semantics of wl_surface.offset are role-specific. Refer to
// the documentation of specific roles for more information.
//
// Surface location offset is double-buffered state, see
// wl_surface.commit.
//
// This request is semantically equivalent to and the replaces the x and y
// arguments in the wl_surface.attach request in wl_surface versions prior
// to 5. See wl_surface.attach for details.
func (S *Surface) Offset(x int32, y int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteHeader(O.GetId(), 10)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "offset", x, y)
	}
}

// # Get a release callback
//
// Create a callback for the release of the buffer attached by the client
// with wl_surface.attach.
//
// The compositor will release the buffer when it has finished its usage of
// the underlying storage for the relevant commit. Once the client receives
// this event, and assuming the associated buffer is not pending release
// from other wl_surface.commit requests, the client can safely re-use the
// buffer.
//
// Release callbacks are double-buffered state, and will be associated
// with the pending buffer at wl_surface.commit time.
//
// The callback_data passed in the wl_callback.done event is unused and
// is always zero.
//
// Sending this request without attaching a non-null buffer in the same
// content update is a protocol error. The compositor will send the
// no_buffer error in this case.
func (S *Surface) GetRelease() Callback {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &CallbackInterface)
	M.WriteHeader(O.GetId(), 11)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_release", NewId(R))
	}
	return Callback(R)
}

// # Group of input devices
//
// A seat is a group of keyboards, pointer and touch devices. This
// object is published as a global during start up, or when such a
// device is hot plugged.  A seat typically has a pointer and
// maintains a keyboard focus and a pointer focus.
type Seat Object

type SeatListener struct {
	// # Seat capabilities changed
	//
	// This is sent on binding to the seat global or whenever a seat gains
	// or loses the pointer, keyboard or touch capabilities.
	// The argument is a capability enum containing the complete set of
	// capabilities this seat has.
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
	Capabilities func(data any, self Seat, capabilities SeatCapability) error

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
	// The name event is sent after binding to the seat global, and should be sent
	// before announcing capabilities. This event is only sent once per seat object,
	// and the name does not change over the lifetime of the wl_seat global.
	//
	// Compositors may re-use the same seat name if the wl_seat global is
	// destroyed and re-created later.
	Name func(data any, self Seat, name string) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var SeatInterface = Interface{
	ErrorStr: errorStrSeat,
	Dispatch: []func(Object, Message) error{dispatchSeatCapabilities, dispatchSeatName},
	NumFd:    []int{0, 0},
	Name:     "wl_seat",
}

// Destroy renders the Seat inert and prepares to recycle its ID.
func (o *Seat) Destroy() {
	(*Object)(o).Destroy()
}

func errorStrSeat(code uint32) string {
	return SeatError(code).String()
}

// SetListener sets the event listener for the Seat. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Seat) SetListener(listener SeatListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

// # Seat capability bitmask
//
// This is a bitmask of capabilities this seat has; if a member is
// set, then it is present on the seat.
type SeatCapability uint32

const (
	SeatCapabilityPointer  SeatCapability = 1 // The seat has pointer devices
	SeatCapabilityKeyboard SeatCapability = 2 // The seat has one or more keyboards
	SeatCapabilityTouch    SeatCapability = 4 // The seat has touch devices
)

func (v SeatCapability) String() string {
	return fmt.Sprintf("SeatCapability(%x)", uint32(v))
}

// # wl_seat error values
//
// These errors can be emitted in response to wl_seat requests.
type SeatError int32

const (
	SeatErrorMissingCapability SeatError = 0 // get_pointer, get_keyboard or get_touch called on seat without the matching capability
)

const strSeatError = "missing_capability"

var idxSeatError = [...]uint8{0, 18}

func (v SeatError) String() string {
	if v < 0 || v >= SeatError(len(idxSeatError)-1) {
		return fmt.Sprintf("SeatError(%d)", v)
	}
	return strSeatError[idxSeatError[v]:idxSeatError[v+1]]
}

func dispatchSeatCapabilities(O Object, M Message) error {
	capabilities, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(SeatListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "capabilities", uint32(capabilities))
		return nil
	}

	F := L.Capabilities
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "capabilities", uint32(capabilities))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Seat(O), SeatCapability(capabilities))
	}
	return R
}

func dispatchSeatName(O Object, M Message) error {
	name, err := M.ReadString(false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(SeatListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "name", name)
		return nil
	}

	F := L.Name
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "name", name)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Seat(O), name)
	}
	return R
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
func (S *Seat) GetPointer() Pointer {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &PointerInterface)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_pointer", NewId(R))
	}
	return Pointer(R)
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
func (S *Seat) GetKeyboard() Keyboard {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &KeyboardInterface)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_keyboard", NewId(R))
	}
	return Keyboard(R)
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
func (S *Seat) GetTouch() Touch {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &TouchInterface)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_touch", NewId(R))
	}
	return Touch(R)
}

// # Release the seat object
//
// Using this request a client can tell the server that it is not going to
// use the seat object anymore.
func (S *Seat) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 3)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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

type PointerListener struct {
	// # Enter event
	//
	// Notification that this seat's pointer is focused on a certain
	// surface.
	//
	// When a seat's focus enters a surface, the pointer image
	// is undefined and a client should respond to this event by setting
	// an appropriate pointer image with the set_cursor request.
	Enter func(data any, self Pointer, serial uint32, surface Surface, surfaceX float64, surfaceY float64) error

	// # Leave event
	//
	// Notification that this seat's pointer is no longer focused on
	// a certain surface.
	//
	// The leave notification is sent before the enter notification
	// for the new focus.
	Leave func(data any, self Pointer, serial uint32, surface Surface) error

	// # Pointer motion event
	//
	// Notification of pointer location change. The arguments
	// surface_x and surface_y are the location relative to the
	// focused surface.
	Motion func(data any, self Pointer, time uint32, surfaceX float64, surfaceY float64) error

	// # Pointer button event
	//
	// Mouse button click and release notifications.
	//
	// The location of the click is given by the last motion, warp or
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
	Button func(data any, self Pointer, serial uint32, time uint32, button uint32, state PointerButtonState) error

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
	Axis func(data any, self Pointer, time uint32, axis PointerAxis, value float64) error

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
	Frame func(data any, self Pointer) error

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
	AxisSource func(data any, self Pointer, axisSource PointerAxisSource) error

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
	AxisStop func(data any, self Pointer, time uint32, axis PointerAxis) error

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
	AxisDiscrete func(data any, self Pointer, axis PointerAxis, discrete int32) error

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
	AxisValue120 func(data any, self Pointer, axis PointerAxis, value120 int32) error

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
	AxisRelativeDirection func(data any, self Pointer, axis PointerAxis, direction PointerAxisRelativeDirection) error

	// # Pointer warp event
	//
	// Notification of pointer location change within a surface.
	//
	// This location change is not due to events on the input device,
	// but because either the surface under the pointer was moved and
	// thus the relative position of the pointer changed, or because
	// the compositor changed the pointer position in response to an
	// event like pointer confinement being exited.
	//
	// The arguments surface_x and surface_y are the location relative to
	// the focused surface.
	//
	// This event must not occur in the same wl_pointer.frame as a
	// wl_pointer.enter or wl_pointer.motion event.
	Warp func(data any, self Pointer, surfaceX float64, surfaceY float64) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var PointerInterface = Interface{
	ErrorStr: errorStrPointer,
	Dispatch: []func(Object, Message) error{dispatchPointerEnter, dispatchPointerLeave, dispatchPointerMotion, dispatchPointerButton, dispatchPointerAxis, dispatchPointerFrame, dispatchPointerAxisSource, dispatchPointerAxisStop, dispatchPointerAxisDiscrete, dispatchPointerAxisValue120, dispatchPointerAxisRelativeDirection, dispatchPointerWarp},
	NumFd:    []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	Name:     "wl_pointer",
}

// Destroy renders the Pointer inert and prepares to recycle its ID.
func (o *Pointer) Destroy() {
	(*Object)(o).Destroy()
}

func errorStrPointer(code uint32) string {
	return PointerError(code).String()
}

// SetListener sets the event listener for the Pointer. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Pointer) SetListener(listener PointerListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

type PointerError int32

const (
	PointerErrorRole PointerError = 0 // Given wl_surface has another role
)

const strPointerError = "role"

var idxPointerError = [...]uint8{0, 4}

func (v PointerError) String() string {
	if v < 0 || v >= PointerError(len(idxPointerError)-1) {
		return fmt.Sprintf("PointerError(%d)", v)
	}
	return strPointerError[idxPointerError[v]:idxPointerError[v+1]]
}

// # Physical button state
//
// Describes the physical state of a button that produced the button
// event.
type PointerButtonState int32

const (
	PointerButtonStateReleased PointerButtonState = 0 // The button is not pressed
	PointerButtonStatePressed  PointerButtonState = 1 // The button is pressed
)

const strPointerButtonState = "releasedpressed"

var idxPointerButtonState = [...]uint8{0, 8, 15}

func (v PointerButtonState) String() string {
	if v < 0 || v >= PointerButtonState(len(idxPointerButtonState)-1) {
		return fmt.Sprintf("PointerButtonState(%d)", v)
	}
	return strPointerButtonState[idxPointerButtonState[v]:idxPointerButtonState[v+1]]
}

// # Axis types
//
// Describes the axis types of scroll events.
type PointerAxis int32

const (
	PointerAxisVerticalScroll   PointerAxis = 0 // Vertical axis
	PointerAxisHorizontalScroll PointerAxis = 1 // Horizontal axis
)

const strPointerAxis = "vertical_scrollhorizontal_scroll"

var idxPointerAxis = [...]uint8{0, 15, 32}

func (v PointerAxis) String() string {
	if v < 0 || v >= PointerAxis(len(idxPointerAxis)-1) {
		return fmt.Sprintf("PointerAxis(%d)", v)
	}
	return strPointerAxis[idxPointerAxis[v]:idxPointerAxis[v+1]]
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

const (
	PointerAxisSourceWheel      PointerAxisSource = 0 // A physical wheel rotation
	PointerAxisSourceFinger     PointerAxisSource = 1 // Finger on a touch surface
	PointerAxisSourceContinuous PointerAxisSource = 2 // Continuous coordinate space
	PointerAxisSourceWheelTilt  PointerAxisSource = 3 // A physical wheel tilt
)

const strPointerAxisSource = "wheelfingercontinuouswheel_tilt"

var idxPointerAxisSource = [...]uint8{0, 5, 11, 21, 31}

func (v PointerAxisSource) String() string {
	if v < 0 || v >= PointerAxisSource(len(idxPointerAxisSource)-1) {
		return fmt.Sprintf("PointerAxisSource(%d)", v)
	}
	return strPointerAxisSource[idxPointerAxisSource[v]:idxPointerAxisSource[v+1]]
}

// # Axis relative direction
//
// This specifies the direction of the physical motion that caused a
// wl_pointer.axis event, relative to the wl_pointer.axis direction.
type PointerAxisRelativeDirection int32

const (
	PointerAxisRelativeDirectionIdentical PointerAxisRelativeDirection = 0 // Physical motion matches axis direction
	PointerAxisRelativeDirectionInverted  PointerAxisRelativeDirection = 1 // Physical motion is the inverse of the axis direction
)

const strPointerAxisRelativeDirection = "identicalinverted"

var idxPointerAxisRelativeDirection = [...]uint8{0, 9, 17}

func (v PointerAxisRelativeDirection) String() string {
	if v < 0 || v >= PointerAxisRelativeDirection(len(idxPointerAxisRelativeDirection)-1) {
		return fmt.Sprintf("PointerAxisRelativeDirection(%d)", v)
	}
	return strPointerAxisRelativeDirection[idxPointerAxisRelativeDirection[v]:idxPointerAxisRelativeDirection[v+1]]
}

func dispatchPointerEnter(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	surface, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}
	surfaceX, err := M.ReadFixed()
	if err != nil {
		return err
	}
	surfaceY, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "enter", serial, Object(surface), surfaceX, surfaceY)
		return nil
	}

	F := L.Enter
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "enter", serial, Object(surface), surfaceX, surfaceY)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), serial, Surface(surface), surfaceX, surfaceY)
	}
	return R
}

func dispatchPointerLeave(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	surface, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "leave", serial, Object(surface))
		return nil
	}

	F := L.Leave
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "leave", serial, Object(surface))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), serial, Surface(surface))
	}
	return R
}

func dispatchPointerMotion(O Object, M Message) error {
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	surfaceX, err := M.ReadFixed()
	if err != nil {
		return err
	}
	surfaceY, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "motion", time, surfaceX, surfaceY)
		return nil
	}

	F := L.Motion
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "motion", time, surfaceX, surfaceY)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), time, surfaceX, surfaceY)
	}
	return R
}

func dispatchPointerButton(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	button, err := M.ReadUint()
	if err != nil {
		return err
	}
	state, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "button", serial, time, button, uint32(state))
		return nil
	}

	F := L.Button
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "button", serial, time, button, uint32(state))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), serial, time, button, PointerButtonState(state))
	}
	return R
}

func dispatchPointerAxis(O Object, M Message) error {
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	axis, err := M.ReadUint()
	if err != nil {
		return err
	}
	value, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "axis", time, uint32(axis), value)
		return nil
	}

	F := L.Axis
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "axis", time, uint32(axis), value)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), time, PointerAxis(axis), value)
	}
	return R
}

func dispatchPointerFrame(O Object, M Message) error {

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "frame")
		return nil
	}

	F := L.Frame
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "frame")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O))
	}
	return R
}

func dispatchPointerAxisSource(O Object, M Message) error {
	axisSource, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "axis_source", uint32(axisSource))
		return nil
	}

	F := L.AxisSource
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "axis_source", uint32(axisSource))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), PointerAxisSource(axisSource))
	}
	return R
}

func dispatchPointerAxisStop(O Object, M Message) error {
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	axis, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "axis_stop", time, uint32(axis))
		return nil
	}

	F := L.AxisStop
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "axis_stop", time, uint32(axis))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), time, PointerAxis(axis))
	}
	return R
}

func dispatchPointerAxisDiscrete(O Object, M Message) error {
	axis, err := M.ReadUint()
	if err != nil {
		return err
	}
	discrete, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "axis_discrete", uint32(axis), discrete)
		return nil
	}

	F := L.AxisDiscrete
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "axis_discrete", uint32(axis), discrete)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), PointerAxis(axis), discrete)
	}
	return R
}

func dispatchPointerAxisValue120(O Object, M Message) error {
	axis, err := M.ReadUint()
	if err != nil {
		return err
	}
	value120, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "axis_value120", uint32(axis), value120)
		return nil
	}

	F := L.AxisValue120
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "axis_value120", uint32(axis), value120)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), PointerAxis(axis), value120)
	}
	return R
}

func dispatchPointerAxisRelativeDirection(O Object, M Message) error {
	axis, err := M.ReadUint()
	if err != nil {
		return err
	}
	direction, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "axis_relative_direction", uint32(axis), uint32(direction))
		return nil
	}

	F := L.AxisRelativeDirection
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "axis_relative_direction", uint32(axis), uint32(direction))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), PointerAxis(axis), PointerAxisRelativeDirection(direction))
	}
	return R
}

func dispatchPointerWarp(O Object, M Message) error {
	surfaceX, err := M.ReadFixed()
	if err != nil {
		return err
	}
	surfaceY, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(PointerListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "warp", surfaceX, surfaceY)
		return nil
	}

	F := L.Warp
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "warp", surfaceX, surfaceY)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Pointer(O), surfaceX, surfaceY)
	}
	return R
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
func (S *Pointer) SetCursor(serial uint32, surface Surface, hotspotX int32, hotspotY int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteUint(serial)
	M.WriteObject(Object(surface), true)
	M.WriteInt(hotspotX)
	M.WriteInt(hotspotY)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_cursor", serial, Object(surface), hotspotX, hotspotY)
	}
}

// # Release the pointer object
//
// Using this request a client can tell the server that it is not going to
// use the pointer object anymore.
//
// This request destroys the pointer proxy object, so clients must not call
// wl_pointer_destroy() after using this request.
func (S *Pointer) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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

type KeyboardListener struct {
	// # Keyboard mapping
	//
	// This event provides a file descriptor to the client which can be
	// memory-mapped in read-only mode to provide a keyboard mapping
	// description.
	//
	// From version 7 onwards, the fd must be mapped with MAP_PRIVATE by
	// the recipient, as MAP_SHARED may fail.
	Keymap func(data any, self Keyboard, format KeyboardKeymapFormat, fd int, size uint32) error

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
	//
	// Clients should not use the list of pressed keys to emulate key-press
	// events. The order of keys in the list is unspecified.
	Enter func(data any, self Keyboard, serial uint32, surface Surface, keys []byte) error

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
	Leave func(data any, self Keyboard, serial uint32, surface Surface) error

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
	//
	// Since version 10, compositors may send key events with the "repeated"
	// key state when a wl_keyboard.repeat_info event with a rate argument of
	// 0 has been received. This allows the compositor to take over the
	// responsibility of key repetition.
	Key func(data any, self Keyboard, serial uint32, time uint32, key uint32, state KeyboardKeyState) error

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
	Modifiers func(data any, self Keyboard, serial uint32, modsDepressed uint32, modsLatched uint32, modsLocked uint32, group uint32) error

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
	RepeatInfo func(data any, self Keyboard, rate int32, delay int32) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var KeyboardInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchKeyboardKeymap, dispatchKeyboardEnter, dispatchKeyboardLeave, dispatchKeyboardKey, dispatchKeyboardModifiers, dispatchKeyboardRepeatInfo},
	NumFd:    []int{1, 0, 0, 0, 0, 0},
	Name:     "wl_keyboard",
}

// Destroy renders the Keyboard inert and prepares to recycle its ID.
func (o *Keyboard) Destroy() {
	(*Object)(o).Destroy()
}

// SetListener sets the event listener for the Keyboard. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Keyboard) SetListener(listener KeyboardListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

// # Keyboard mapping format
//
// This specifies the format of the keymap provided to the
// client with the wl_keyboard.keymap event.
type KeyboardKeymapFormat int32

const (
	KeyboardKeymapFormatNoKeymap KeyboardKeymapFormat = 0 // No keymap; client must understand how to interpret the raw keycode
	KeyboardKeymapFormatXkbV1    KeyboardKeymapFormat = 1 // Libxkbcommon compatible, null-terminated string; to determine the xkb keycode, clients must add 8 to the key event keycode
)

const strKeyboardKeymapFormat = "no_keymapxkb_v1"

var idxKeyboardKeymapFormat = [...]uint8{0, 9, 15}

func (v KeyboardKeymapFormat) String() string {
	if v < 0 || v >= KeyboardKeymapFormat(len(idxKeyboardKeymapFormat)-1) {
		return fmt.Sprintf("KeyboardKeymapFormat(%d)", v)
	}
	return strKeyboardKeymapFormat[idxKeyboardKeymapFormat[v]:idxKeyboardKeymapFormat[v+1]]
}

// # Physical key state
//
// Describes the physical state of a key that produced the key event.
//
// Since version 10, the key can be in a "repeated" pseudo-state which
// means the same as "pressed", but is used to signal repetition in the
// key event.
//
// The key may only enter the repeated state after entering the pressed
// state and before entering the released state. This event may be
// generated multiple times while the key is down.
type KeyboardKeyState int32

const (
	KeyboardKeyStateReleased KeyboardKeyState = 0 // Key is not pressed
	KeyboardKeyStatePressed  KeyboardKeyState = 1 // Key is pressed
	KeyboardKeyStateRepeated KeyboardKeyState = 2 // Key was repeated
)

const strKeyboardKeyState = "releasedpressedrepeated"

var idxKeyboardKeyState = [...]uint8{0, 8, 15, 23}

func (v KeyboardKeyState) String() string {
	if v < 0 || v >= KeyboardKeyState(len(idxKeyboardKeyState)-1) {
		return fmt.Sprintf("KeyboardKeyState(%d)", v)
	}
	return strKeyboardKeyState[idxKeyboardKeyState[v]:idxKeyboardKeyState[v+1]]
}

func dispatchKeyboardKeymap(O Object, M Message) error {
	format, err := M.ReadUint()
	if err != nil {
		return err
	}
	fd := M.ReadFd()
	size, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(KeyboardListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "keymap", uint32(format), fd, size)
		return nil
	}

	F := L.Keymap
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "keymap", uint32(format), fd, size)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Keyboard(O), KeyboardKeymapFormat(format), fd, size)
	}
	return R
}

func dispatchKeyboardEnter(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	surface, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}
	keys, err := M.ReadArray()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(KeyboardListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "enter", serial, Object(surface), keys)
		return nil
	}

	F := L.Enter
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "enter", serial, Object(surface), keys)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Keyboard(O), serial, Surface(surface), keys)
	}
	return R
}

func dispatchKeyboardLeave(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	surface, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(KeyboardListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "leave", serial, Object(surface))
		return nil
	}

	F := L.Leave
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "leave", serial, Object(surface))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Keyboard(O), serial, Surface(surface))
	}
	return R
}

func dispatchKeyboardKey(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	key, err := M.ReadUint()
	if err != nil {
		return err
	}
	state, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(KeyboardListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "key", serial, time, key, uint32(state))
		return nil
	}

	F := L.Key
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "key", serial, time, key, uint32(state))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Keyboard(O), serial, time, key, KeyboardKeyState(state))
	}
	return R
}

func dispatchKeyboardModifiers(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	modsDepressed, err := M.ReadUint()
	if err != nil {
		return err
	}
	modsLatched, err := M.ReadUint()
	if err != nil {
		return err
	}
	modsLocked, err := M.ReadUint()
	if err != nil {
		return err
	}
	group, err := M.ReadUint()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(KeyboardListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "modifiers", serial, modsDepressed, modsLatched, modsLocked, group)
		return nil
	}

	F := L.Modifiers
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "modifiers", serial, modsDepressed, modsLatched, modsLocked, group)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Keyboard(O), serial, modsDepressed, modsLatched, modsLocked, group)
	}
	return R
}

func dispatchKeyboardRepeatInfo(O Object, M Message) error {
	rate, err := M.ReadInt()
	if err != nil {
		return err
	}
	delay, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(KeyboardListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "repeat_info", rate, delay)
		return nil
	}

	F := L.RepeatInfo
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "repeat_info", rate, delay)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Keyboard(O), rate, delay)
	}
	return R
}

// Release the keyboard object
func (S *Keyboard) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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

type TouchListener struct {
	// # Touch down event and beginning of a touch sequence
	//
	// A new touch point has appeared on the surface. This touch point is
	// assigned a unique ID. Future events from this touch point reference
	// this ID. The ID ceases to be valid after a touch up event and may be
	// reused in the future.
	Down func(data any, self Touch, serial uint32, time uint32, surface Surface, id int32, x float64, y float64) error

	// # End of a touch event sequence
	//
	// The touch point has disappeared. No further events will be sent for
	// this touch point and the touch point's ID is released and may be
	// reused in a future touch down event.
	Up func(data any, self Touch, serial uint32, time uint32, id int32) error

	// # Update of touch point coordinates
	//
	// A touch point has changed coordinates.
	Motion func(data any, self Touch, time uint32, id int32, x float64, y float64) error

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
	Frame func(data any, self Touch) error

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
	Cancel func(data any, self Touch) error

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
	// touchpoint location as reported by wl_touch.down or wl_touch.motion.
	//
	// This event is only sent by the compositor if the touch device supports
	// shape reports. The client has to make reasonable assumptions about the
	// shape if it did not receive this event.
	Shape func(data any, self Touch, id int32, major float64, minor float64) error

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
	Orientation func(data any, self Touch, id int32, orientation float64) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var TouchInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchTouchDown, dispatchTouchUp, dispatchTouchMotion, dispatchTouchFrame, dispatchTouchCancel, dispatchTouchShape, dispatchTouchOrientation},
	NumFd:    []int{0, 0, 0, 0, 0, 0, 0},
	Name:     "wl_touch",
}

// Destroy renders the Touch inert and prepares to recycle its ID.
func (o *Touch) Destroy() {
	(*Object)(o).Destroy()
}

// SetListener sets the event listener for the Touch. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Touch) SetListener(listener TouchListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

func dispatchTouchDown(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	surface, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}
	id, err := M.ReadInt()
	if err != nil {
		return err
	}
	x, err := M.ReadFixed()
	if err != nil {
		return err
	}
	y, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "down", serial, time, Object(surface), id, x, y)
		return nil
	}

	F := L.Down
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "down", serial, time, Object(surface), id, x, y)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O), serial, time, Surface(surface), id, x, y)
	}
	return R
}

func dispatchTouchUp(O Object, M Message) error {
	serial, err := M.ReadUint()
	if err != nil {
		return err
	}
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	id, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "up", serial, time, id)
		return nil
	}

	F := L.Up
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "up", serial, time, id)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O), serial, time, id)
	}
	return R
}

func dispatchTouchMotion(O Object, M Message) error {
	time, err := M.ReadUint()
	if err != nil {
		return err
	}
	id, err := M.ReadInt()
	if err != nil {
		return err
	}
	x, err := M.ReadFixed()
	if err != nil {
		return err
	}
	y, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "motion", time, id, x, y)
		return nil
	}

	F := L.Motion
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "motion", time, id, x, y)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O), time, id, x, y)
	}
	return R
}

func dispatchTouchFrame(O Object, M Message) error {

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "frame")
		return nil
	}

	F := L.Frame
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "frame")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O))
	}
	return R
}

func dispatchTouchCancel(O Object, M Message) error {

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "cancel")
		return nil
	}

	F := L.Cancel
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "cancel")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O))
	}
	return R
}

func dispatchTouchShape(O Object, M Message) error {
	id, err := M.ReadInt()
	if err != nil {
		return err
	}
	major, err := M.ReadFixed()
	if err != nil {
		return err
	}
	minor, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "shape", id, major, minor)
		return nil
	}

	F := L.Shape
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "shape", id, major, minor)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O), id, major, minor)
	}
	return R
}

func dispatchTouchOrientation(O Object, M Message) error {
	id, err := M.ReadInt()
	if err != nil {
		return err
	}
	orientation, err := M.ReadFixed()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(TouchListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "orientation", id, orientation)
		return nil
	}

	F := L.Orientation
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "orientation", id, orientation)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Touch(O), id, orientation)
	}
	return R
}

// Release the touch object
func (S *Touch) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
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

type OutputListener struct {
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
	Geometry func(data any, self Output, x int32, y int32, physicalWidth int32, physicalHeight int32, subpixel OutputSubpixel, make string, model string, transform OutputTransform) error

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
	Mode func(data any, self Output, flags OutputMode, width int32, height int32, refresh int32) error

	// # Sent all information about output
	//
	// This event is sent after all other properties have been
	// sent after binding to the output object and after any
	// other property changes done after that. This allows
	// changes to the output properties to be seen as
	// atomic, even if they happen via multiple events.
	Done func(data any, self Output) error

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
	Scale func(data any, self Output, factor int32) error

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
	Name func(data any, self Output, name string) error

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
	Description func(data any, self Output, description string) error

	// Unexported. Forbids unkeyed struct initialization.
	_ struct{}
}

// Note: Do not modify this variable.
var OutputInterface = Interface{
	ErrorStr: nil,
	Dispatch: []func(Object, Message) error{dispatchOutputGeometry, dispatchOutputMode, dispatchOutputDone, dispatchOutputScale, dispatchOutputName, dispatchOutputDescription},
	NumFd:    []int{0, 0, 0, 0, 0, 0},
	Name:     "wl_output",
}

// Destroy renders the Output inert and prepares to recycle its ID.
func (o *Output) Destroy() {
	(*Object)(o).Destroy()
}

// SetListener sets the event listener for the Output. Overwriting an existing
// listener is illegal and will result in a panic.
func (o *Output) SetListener(listener OutputListener, data any) {
	(*Object)(o).SetListener(listener, data)
}

// # Subpixel geometry information
//
// This enumeration describes how the physical
// pixels on an output are laid out.
type OutputSubpixel int32

const (
	OutputSubpixelUnknown       OutputSubpixel = 0 // Unknown geometry
	OutputSubpixelNone          OutputSubpixel = 1 // No geometry
	OutputSubpixelHorizontalRgb OutputSubpixel = 2 // Horizontal RGB
	OutputSubpixelHorizontalBgr OutputSubpixel = 3 // Horizontal BGR
	OutputSubpixelVerticalRgb   OutputSubpixel = 4 // Vertical RGB
	OutputSubpixelVerticalBgr   OutputSubpixel = 5 // Vertical BGR
)

const strOutputSubpixel = "unknownnonehorizontal_rgbhorizontal_bgrvertical_rgbvertical_bgr"

var idxOutputSubpixel = [...]uint8{0, 7, 11, 25, 39, 51, 63}

func (v OutputSubpixel) String() string {
	if v < 0 || v >= OutputSubpixel(len(idxOutputSubpixel)-1) {
		return fmt.Sprintf("OutputSubpixel(%d)", v)
	}
	return strOutputSubpixel[idxOutputSubpixel[v]:idxOutputSubpixel[v+1]]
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

const strOutputTransform = "normal90180270flippedflipped_90flipped_180flipped_270"

var idxOutputTransform = [...]uint8{0, 6, 8, 11, 14, 21, 31, 42, 53}

func (v OutputTransform) String() string {
	if v < 0 || v >= OutputTransform(len(idxOutputTransform)-1) {
		return fmt.Sprintf("OutputTransform(%d)", v)
	}
	return strOutputTransform[idxOutputTransform[v]:idxOutputTransform[v+1]]
}

// # Mode information
//
// These flags describe properties of an output mode.
// They are used in the flags bitfield of the mode event.
type OutputMode uint32

const (
	OutputModeCurrent   OutputMode = 0x1 // Indicates this is the current mode
	OutputModePreferred OutputMode = 0x2 // Indicates this is the preferred mode
)

func (v OutputMode) String() string {
	return fmt.Sprintf("OutputMode(%x)", uint32(v))
}

func dispatchOutputGeometry(O Object, M Message) error {
	x, err := M.ReadInt()
	if err != nil {
		return err
	}
	y, err := M.ReadInt()
	if err != nil {
		return err
	}
	physicalWidth, err := M.ReadInt()
	if err != nil {
		return err
	}
	physicalHeight, err := M.ReadInt()
	if err != nil {
		return err
	}
	subpixel, err := M.ReadInt()
	if err != nil {
		return err
	}
	make, err := M.ReadString(false)
	if err != nil {
		return err
	}
	model, err := M.ReadString(false)
	if err != nil {
		return err
	}
	transform, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(OutputListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "geometry", x, y, physicalWidth, physicalHeight, int32(subpixel), make, model, int32(transform))
		return nil
	}

	F := L.Geometry
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "geometry", x, y, physicalWidth, physicalHeight, int32(subpixel), make, model, int32(transform))
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Output(O), x, y, physicalWidth, physicalHeight, OutputSubpixel(subpixel), make, model, OutputTransform(transform))
	}
	return R
}

func dispatchOutputMode(O Object, M Message) error {
	flags, err := M.ReadUint()
	if err != nil {
		return err
	}
	width, err := M.ReadInt()
	if err != nil {
		return err
	}
	height, err := M.ReadInt()
	if err != nil {
		return err
	}
	refresh, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(OutputListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "mode", uint32(flags), width, height, refresh)
		return nil
	}

	F := L.Mode
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "mode", uint32(flags), width, height, refresh)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Output(O), OutputMode(flags), width, height, refresh)
	}
	return R
}

func dispatchOutputDone(O Object, M Message) error {

	L, K := O.GetListener().(OutputListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "done")
		return nil
	}

	F := L.Done
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "done")
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Output(O))
	}
	return R
}

func dispatchOutputScale(O Object, M Message) error {
	factor, err := M.ReadInt()
	if err != nil {
		return err
	}

	L, K := O.GetListener().(OutputListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "scale", factor)
		return nil
	}

	F := L.Scale
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "scale", factor)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Output(O), factor)
	}
	return R
}

func dispatchOutputName(O Object, M Message) error {
	name, err := M.ReadString(false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(OutputListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "name", name)
		return nil
	}

	F := L.Name
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "name", name)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Output(O), name)
	}
	return R
}

func dispatchOutputDescription(O Object, M Message) error {
	description, err := M.ReadString(false)
	if err != nil {
		return err
	}

	L, K := O.GetListener().(OutputListener)
	if !K && O.Debug() {
		M.DebugEvent(O.GetDisplay(), true, "description", description)
		return nil
	}

	F := L.Description
	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), F == nil, "description", description)
	}

	var R error
	if F != nil {
		R = F(O.GetData(), Output(O), description)
	}
	return R
}

// # Release the output object
//
// Using this request a client can tell the server that it is not going to
// use the output object anymore.
func (S *Output) Release() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "release")
	}
	O.Destroy()
}

// # Region interface
//
// A region object describes an area.
//
// Region objects are used to describe the opaque and input
// regions of a surface.
type Region Object

// Note: Do not modify this variable.
var RegionInterface = Interface{
	ErrorStr: nil,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_region",
}

// # Destroy region
//
// Destroy the region.  This will invalidate the object ID.
func (S *Region) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
}

// # Add rectangle to region
//
// Add the specified rectangle to the region.
func (S *Region) Add(x int32, y int32, width int32, height int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteInt(width)
	M.WriteInt(height)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "add", x, y, width, height)
	}
}

// # Subtract rectangle from region
//
// Subtract the specified rectangle from the region.
func (S *Region) Subtract(x int32, y int32, width int32, height int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteInt(width)
	M.WriteInt(height)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "subtract", x, y, width, height)
	}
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
var SubcompositorInterface = Interface{
	ErrorStr: errorStrSubcompositor,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_subcompositor",
}

func errorStrSubcompositor(code uint32) string {
	return SubcompositorError(code).String()
}

type SubcompositorError int32

const (
	SubcompositorErrorBadSurface SubcompositorError = 0 // The to-be sub-surface is invalid
	SubcompositorErrorBadParent  SubcompositorError = 1 // The to-be sub-surface parent is invalid
)

const strSubcompositorError = "bad_surfacebad_parent"

var idxSubcompositorError = [...]uint8{0, 11, 21}

func (v SubcompositorError) String() string {
	if v < 0 || v >= SubcompositorError(len(idxSubcompositorError)-1) {
		return fmt.Sprintf("SubcompositorError(%d)", v)
	}
	return strSubcompositorError[idxSubcompositorError[v]:idxSubcompositorError[v+1]]
}

// # Unbind from the subcompositor interface
//
// Informs the server that the client will not be using this
// protocol object anymore. This does not affect any other
// objects, wl_subsurface objects included.
func (S *Subcompositor) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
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
func (S *Subcompositor) GetSubsurface(surface Surface, parent Surface) Subsurface {
	O := (*Object)(S)
	M := NewMessage(0)
	R := M.WriteNewIdStatic(*O, &SubsurfaceInterface)
	M.WriteObject(Object(surface), false)
	M.WriteObject(Object(parent), false)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "get_subsurface", NewId(R), Object(surface), Object(parent))
	}
	return Subsurface(R)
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
// A sub-surface can be in one of two modes. The possible modes are
// synchronized and desynchronized, see methods wl_subsurface.set_sync and
// wl_subsurface.set_desync.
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
// If a surface behaves as in synchronized mode, it is effectively
// synchronized, otherwise it is effectively desynchronized.
//
// A sub-surface is initially in the synchronized mode.
//
// The wl_subsurface interface has requests which modify double-buffered
// state of the parent surface (wl_subsurface.set_position, .place_above and
// .place_below).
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
var SubsurfaceInterface = Interface{
	ErrorStr: errorStrSubsurface,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_subsurface",
}

func errorStrSubsurface(code uint32) string {
	return SubsurfaceError(code).String()
}

type SubsurfaceError int32

const (
	SubsurfaceErrorBadSurface SubsurfaceError = 0 // wl_surface is not a sibling or the parent
)

const strSubsurfaceError = "bad_surface"

var idxSubsurfaceError = [...]uint8{0, 11}

func (v SubsurfaceError) String() string {
	if v < 0 || v >= SubsurfaceError(len(idxSubsurfaceError)-1) {
		return fmt.Sprintf("SubsurfaceError(%d)", v)
	}
	return strSubsurfaceError[idxSubsurfaceError[v]:idxSubsurfaceError[v+1]]
}

// # Remove sub-surface interface
//
// The sub-surface interface is removed from the wl_surface object
// that was turned into a sub-surface with a
// wl_subcompositor.get_subsurface request. The wl_surface's association
// to the parent is deleted. The wl_surface is unmapped immediately.
func (S *Subsurface) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
}

// # Reposition the sub-surface
//
// This sets the position of the sub-surface, relative to the parent
// surface.
//
// The sub-surface will be moved so that its origin (top left
// corner pixel) will be at the location x, y of the parent surface
// coordinate system. The coordinates are not restricted to the parent
// surface area. Negative values are allowed.
//
// The initial position is 0, 0.
//
// Position is double-buffered state on the parent surface, see
// wl_subsurface and wl_surface.commit for more information.
func (S *Subsurface) SetPosition(x int32, y int32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteInt(x)
	M.WriteInt(y)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_position", x, y)
	}
}

// # Restack the sub-surface
//
// This sub-surface is taken from the stack, and put back just
// above the reference surface, changing the z-order of the sub-surfaces.
// The reference surface must be one of the sibling surfaces, or the
// parent surface. Using any other surface, including this sub-surface,
// will cause a protocol error.
//
// A new sub-surface is initially added as the top-most in the stack
// of its siblings and parent.
//
// Z-order is double-buffered state on the parent surface, see
// wl_subsurface and wl_surface.commit for more information.
func (S *Subsurface) PlaceAbove(sibling Surface) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(sibling), false)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "place_above", Object(sibling))
	}
}

// # Restack the sub-surface
//
// The sub-surface is placed just below the reference surface.
//
// See wl_subsurface.place_above.
func (S *Subsurface) PlaceBelow(sibling Surface) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(sibling), false)
	M.WriteHeader(O.GetId(), 3)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "place_below", Object(sibling))
	}
}

// # Set sub-surface to synchronized mode
//
// Change the commit behaviour of the sub-surface to synchronized
// mode.
//
// See wl_subsurface and wl_surface.commit for more information.
func (S *Subsurface) SetSync() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 4)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_sync")
	}
}

// # Set sub-surface to desynchronized mode
//
// Change the commit behaviour of the sub-surface to desynchronized
// mode.
//
// See wl_subsurface and wl_surface.commit for more information.
func (S *Subsurface) SetDesync() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 5)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "set_desync")
	}
}

// # Wayland protocol fixes
//
// This global fixes problems with other core-protocol interfaces that
// cannot be fixed in these interfaces themselves.
type Fixes Object

// Note: Do not modify this variable.
var FixesInterface = Interface{
	ErrorStr: errorStrFixes,
	Dispatch: nil,
	NumFd:    nil,
	Name:     "wl_fixes",
}

func errorStrFixes(code uint32) string {
	return FixesError(code).String()
}

// # wl_fixes error values
//
// These errors can be emitted in response to wl_fixes requests.
type FixesError int32

const (
	FixesErrorInvalidAckRemove FixesError = 0 // Unknown global or the global is not removed
)

const strFixesError = "invalid_ack_remove"

var idxFixesError = [...]uint8{0, 18}

func (v FixesError) String() string {
	if v < 0 || v >= FixesError(len(idxFixesError)-1) {
		return fmt.Sprintf("FixesError(%d)", v)
	}
	return strFixesError[idxFixesError[v]:idxFixesError[v+1]]
}

// Destroys this object
func (S *Fixes) Destroy() {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteHeader(O.GetId(), 0)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy")
	}
	O.Destroy()
}

// # Destroy a wl_registry
//
// This request destroys a wl_registry object.
//
// The client should no longer use the wl_registry after making this
// request.
//
// The compositor will emit a wl_display.delete_id event with the object ID
// of the registry and will no longer emit any events on the registry. The
// client should re-use the object ID once it receives the
// wl_display.delete_id event.
func (S *Fixes) DestroyRegistry(registry Registry) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(registry), false)
	M.WriteHeader(O.GetId(), 1)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "destroy_registry", Object(registry))
	}
}

// # Acknowledge global removal
//
// Acknowledge the removal of the specified global.
//
// If no global with the specified name exists or the global is not removed,
// the wl_fixes.invalid_ack_remove protocol error will be posted.
//
// Due to the Wayland protocol being asynchronous, the wl_global objects
// cannot be destroyed immediately. For example, if a wl_global is removed
// and a client attempts to bind that global around same time, it can
// result in a protocol error due to an unknown global name in the bind
// request.
//
// In order to avoid crashing clients, the compositor should remove the
// wl_global once it is guaranteed that no more bind requests will come.
//
// The wl_fixes.ack_global_remove() request is used to signal to the
// compositor that the client will not bind the given global anymore. After
// all clients acknowledge the removal of the global, the compositor can
// safely destroy it.
//
// The client must call the wl_fixes.ack_global_remove() request in
// response to a wl_registry.global_remove() event even if it did not bind
// the corresponding global.
func (S *Fixes) AckGlobalRemove(registry Registry, name uint32) {
	O := (*Object)(S)
	M := NewMessage(0)
	M.WriteObject(Object(registry), false)
	M.WriteUint(name)
	M.WriteHeader(O.GetId(), 2)
	O.Enqueue(M)

	if O.Debug() {
		M.DebugRequest(O.GetDisplay(), "ack_global_remove", Object(registry), name)
	}
}
