package wl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Display contains all of the state associated with a Wayland connection and
// handles reading and dispatching events and writing requests.
type Display struct {
	conn   *net.UnixConn // Unix socket connection
	rq, wq queue         // Socket read/write queues
	rqData chan msg      // Data to be placed into the read queue

	closed      bool          // Whether the Unix socket has been closed
	done        chan struct{} // Signals that the reader goroutine has stopped
	stopReading chan struct{} // Signals that the reader goroutine should stop
	readErr     chan error    // Contains the error, if any, from the reader

	obj   objmap // Map of all available Wayland objects
	proxy Object // Client-side proxy for wl_display (object 1)
}

// msg contains data from the reader goroutine to be added to the read queue.
type msg struct {
	data []byte
	fd   []int
}

// roundtripListener is used to listen for [CallbackListener.Done] events when
// the user calls [Display.Roundtrip].
type roundtripListener struct {
	done bool
}

var (
	ErrAlreadyClosed = errors.New("already closed")
)

// readQueueSize contains the maximum number of data or file descriptor buffers
// which can be waiting in the read queue channels.
const readQueueSize = 128

// NewDisplay attempts to open a connection to a Wayland server. The following
// rules are used to determine which Wayland display to open a connection with:
//
//   - If the provided name is empty, fall back to the WAYLAND_DISPLAY
//     environment variable.
//   - If the WAYLAND_DISPLAY environment variable is empty, fall back to
//     "wayland-0".
//   - If the given name is an absolute path (i.e. it begins with '/'), use it
//     directly when opening the Unix socket.
//   - If the given name is a relative path, prefix it with the XDG_RUNTIME_DIR
//     environment variable.
//
// NewDisplay does not make use of the WAYLAND_SOCKET environment variable.
func NewDisplay(name string) (*Display, error) {
	name = getDisplayName(name)
	if !strings.HasPrefix(name, "/") {
		dir, ok := os.LookupEnv("XDG_RUNTIME_DIR")
		if !ok {
			return nil, errors.New("XDG_RUNTIME_DIR not set")
		}

		name = fmt.Sprintf("%s/%s", dir, name)
	}

	conn, err := net.Dial("unix", name)
	if err != nil {
		return nil, fmt.Errorf("dial unix: %w", err)
	}
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("cast net.Conn: not *net.UnixConn")
	}

	// Create and return the Display.
	dpy := &Display{
		conn:        unixConn,
		rq:          newQueue(),
		wq:          newQueue(),
		rqData:      make(chan msg, readQueueSize),
		done:        make(chan struct{}, 1),
		stopReading: make(chan struct{}, 1),
		readErr:     make(chan error, 1),
		obj:         newObjmap(),
	}

	dpy.proxy = Object{
		dpy:     dpy,
		id:      idDisplay,
		version: 1,

		listener: dpy,
		iface:    &DisplayInterface,
	}
	dpy.obj.InsertAt(dpy.proxy, idDisplay)

	go dpy.read()

	return dpy, nil
}

// getDisplayName returns the name of the display to open a connection with,
// following the rules outlined by [NewDisplay].
//
// Relative paths are not converted into absolute paths by this function.
func getDisplayName(name string) string {
	if name != "" {
		return name
	}

	name, ok := os.LookupEnv("WAYLAND_DISPLAY")
	if ok {
		return name
	}

	return "wayland-0"
}

// Close closes the Display, rendering it unusable for any further I/O
// operations.
func (d *Display) Close() error {
	if d.closed {
		return ErrAlreadyClosed
	}
	d.closed = true

	// Stop the reader goroutine and wait for it to return.
	if err := d.conn.SetReadDeadline(time.Now()); err != nil {
		return fmt.Errorf("set read deadline: %w", err)
	}
	d.stopReading <- struct{}{}
	<-d.done

	return d.conn.Close()
}

// Dispatch reads and dispatches any queued events from the Wayland socket. If
// no events are available to be read, Dispatch will block until at least one
// full event is available.
//
// A non-nil error return is fatal and signifies that the Display should be
// disposed of.
func (d *Display) Dispatch() error {
	// Process all queued data from the reader.
	for {
		done := false
		select {
		case msg := <-d.rqData:
			d.rq.Write(msg.data)
			d.rq.WriteFd(msg.fd)
		case err := <-d.readErr:
			return err
		default:
			done = true
		}
		if done {
			break
		}
	}

	// Attempt to dispatch events. If no full event is available to dispatch,
	// continue processing data as it arrives from the reader until a full event
	// is available in the read queue.
	for {
		n, err := d.dispatch()
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}

		msg := <-d.rqData
		d.rq.Write(msg.data)
		d.rq.WriteFd(msg.fd)
	}
}

// Flush writes any queued messages to the Wayland socket.
//
// A non-nil error return is fatal and signifies that the Display should be
// disposed of.
func (d *Display) Flush() error {
	// Stack-allocated buffers for writing to the Wayland connection
	var (
		buf [65536]byte
		fd  [512]int
	)

	for {
		bufN := d.wq.Read(buf[:])
		fdN := d.wq.ReadFd(fd[:])

		// This case should never occur, since file descriptors are only added
		// to the write queue along with at least a message header.
		if bufN == 0 && fdN > 0 {
			panic("cannot write file descriptor without data")
		}

		// If there is no more data to send, then we are done.
		if bufN == 0 {
			return nil
		}

		// Encode any file descriptors into a byte slice to send over the wire.
		var fdbuf []byte
		if fdN > 0 {
			fdbuf = unix.UnixRights(fd[:fdN]...)
		}

		// Write the data to the socket.
		n, oobn, err := d.conn.WriteMsgUnix(buf[:bufN], fdbuf, nil)
		if err != nil {
			return fmt.Errorf("write msg: %w", err)
		}
		if n < bufN || oobn < len(fdbuf) {
			return errors.New("wrote short message")
		}
	}
}

// GetObject attempts to get the Object with the specified ID. If no such object
// exists in the Wayland connection, [wl.Null] will be returned.
func (d *Display) GetObject(id uint32) (Object, bool) {
	obj, ok := d.obj.Get(id)
	if obj.inert {
		return Null, false
	}
	return obj, ok
}

// NewObject creates a new Object with the specified ID, interface description,
// and version.
//
// If an ID of 0 is provided, a new ID will be automatically assigned.
//
// Note: NewObject should only be called by auto-generated code. It is not
// intended for general use.
func (d *Display) NewObject(id uint32, iface *Interface, version uint32) Object {
	if iface == nil {
		panic("NewObject called with nil implementation")
	}

	obj := Object{
		dpy:     d,
		id:      id,
		version: version,
		iface:   iface,
	}

	if id == 0 {
		obj, _ := d.obj.InsertAuto(obj)
		return obj
	} else {
		obj := d.obj.InsertAt(obj, id)
		return obj
	}
}

// Roundtrip blocks until the Wayland server on the other end of the connection
// has processed all previous requests.
//
// A non-nil error return is fatal and signifies that the Display should be
// disposed of.
func (d *Display) Roundtrip() error {
	callback := d.Sync()
	listener := roundtripListener{}
	callback.SetListener(&listener)

	for !listener.done {
		if err := d.Flush(); err != nil {
			return fmt.Errorf("flush: %w", err)
		}
		if err := d.Dispatch(); err != nil {
			return fmt.Errorf("dispatch: %w", err)
		}
	}

	return nil
}

// dispatch reads all available events from the queue and calls their dispatch
// handlers.
func (d *Display) dispatch() (int, error) {
	n := 0
	for {
		// Check if a message header is available at the start of the read
		// queue.
		hdr, ok := d.rq.PeekHeader()
		if !ok {
			return n, nil
		}

		// Look up the object that this event is addressed to and determine the
		// number of file descriptors associated with the event.
		id := hdr.Id()
		op := hdr.Op()
		obj, ok := d.obj.Get(id)
		if !ok {
			return n, fmt.Errorf("cannot dispatch event for non-existent object %d", id)
		}
		numFd, err := obj.iface.NumFd(op)
		if err != nil {
			return n, fmt.Errorf("get fd count: %w", err)
		}

		// Read the file descriptors from the queue. If the object is inert,
		// close the file descriptors and continue dispatching new events.
		data, fds, err := d.rq.NextMessage(numFd)
		if err != nil {
			// The message has not been sent in full yet. There are no more
			// full messages to read at this time.
			return n, nil
		}
		if obj.inert {
			for _, fd := range fds {
				_ = unix.Close(fd)
			}
			n += 1
			continue
		}

		// Dispatch the event.
		if err := obj.iface.Dispatch(obj, op, data, fds); err != nil {
			return n, fmt.Errorf("interface dispatch: %w", err)
		}
		n += 1
	}
}

// read blocks until data is available to be read from the Wayland socket. All
// available data will be read from the socket and placed into the Display's
// read queue for dispatching.
func (d *Display) read() {
	defer func() {
		d.done <- struct{}{}
	}()

	var (
		// Stack-allocated buffers for reading from the Wayland connection
		buf   [65536]byte
		fdbuf [512]byte

		// File descriptors read from the socket
		fd []int
	)

	// Wait for data to become available. Read from the socket until EOF or
	// display closure.
	var n, oobn int
	var err error
	for !errors.Is(err, io.EOF) {
		clear(fd)

		// Read data from the Unix socket.
		n, oobn, _, _, err = d.conn.ReadMsgUnix(buf[:], fdbuf[:])
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return
		}
		if err != nil && !errors.Is(err, io.EOF) {
			d.readErr <- fmt.Errorf("read msg: %w", err)
			return
		}

		// Parse any socket control messages to receive file descriptors.
		if oobn > 0 {
			scm, err := unix.ParseSocketControlMessage(fdbuf[:oobn])
			if err != nil {
				d.readErr <- fmt.Errorf("parse cmsg: %w", err)
				return
			}

			for _, cmsg := range scm {
				// Only process socket control messages with file descriptors.
				if cmsg.Header.Level != unix.SOL_SOCKET || cmsg.Header.Type != unix.SCM_RIGHTS {
					continue
				}

				fds, err := unix.ParseUnixRights(&cmsg)
				if err != nil {
					d.readErr <- fmt.Errorf("parse unix rights: %w", err)
					return
				}

				fd = append(fd, fds...)
			}
		}

		// Queue the data to be read later. If the channel is full and the
		// Display is closed, stop reading.
		select {
		case d.rqData <- msg{buf[:n], fd}:
		case <-d.stopReading:
			return
		}
	}
}

// write places the given Wayland message into the Display's write queue.
func (d *Display) write(msg []byte, fd []int) {
	d.wq.Write(msg)
	d.wq.WriteFd(fd)
}

// handleDeleteId handles delete_id events for the global display object.
func (d *Display) handleDeleteId(id uint32) error {
	obj, ok := d.obj.Get(id)
	if !ok {
		return fmt.Errorf("received delete_id for non-existent object %d", id)
	}
	if !obj.inert {
		return fmt.Errorf("received delete_id for non-inert object %d", id)
	}

	d.obj.Delete(obj)
	return nil
}

// handleError handles protocol error events for the global display object.
func (d *Display) handleError(obj Object, code uint32, msg string) error {
	return fmt.Errorf(
		"protocol error: %s@%d: (%s) %q",
		obj.iface.Name, obj.id, obj.iface.ErrorStr(code), msg,
	)
}

func (l *roundtripListener) Done(data uint32) {
	l.done = true
}

// # Display interface implementation
//
// The following code is a modified version of the code which `cmd/scanner`
// generates for wl_display. It is simpler to roll it by hand than it is to
// add a special case to the scanner just for the wl_display interface.

// Note: Do not modify this variable.
var DisplayInterface = Interface{
	Dispatch: dispatchDisplay,
	NumFd:    numFdsDisplay,
	ErrorStr: errorStrDisplay,
	Name:     "wl_display",
}

func dispatchDisplay(obj Object, op uint16, msg []byte, fd []int) error {
	dpy := obj.listener.(*Display)

	switch op {
	case 0:
		n := 8
		objectId, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[n:]))
		if !ok {
			return errors.New("object arg does not exist")
		}
		n += 4
		code := binary.NativeEndian.Uint32(msg[n:])
		n += 4
		message_Len := binary.NativeEndian.Uint32(msg[n:])
		message_LenRound := (message_Len + 3) & ^uint32(0x3)
		message := string(msg[n+4 : n+3+int(message_Len)])
		n += 4 + int(message_LenRound)
		return dpy.handleError(objectId, code, message)
	case 1:
		n := 8
		id := binary.NativeEndian.Uint32(msg[n:])
		n += 4
		return dpy.handleDeleteId(id)
	}
	return nil
}

func numFdsDisplay(op uint16) (int, error) {
	if op >= 2 {
		return 0, fmt.Errorf("invalid opcode %d", op)
	}
	return 0, nil
}

func errorStrDisplay(code uint32) string {
	return DisplayError(code).String()
}

// # Global error values
//
// These errors are global and can be emitted in response to any
// server request.
type DisplayError int32

const DisplayErrorSince int = 0

const (
	DisplayErrorInvalidObject  DisplayError = 0 // Server couldn't find object
	DisplayErrorInvalidMethod  DisplayError = 1 // Method doesn't exist on the specified interface or malformed request
	DisplayErrorNoMemory       DisplayError = 2 // Server is out of memory
	DisplayErrorImplementation DisplayError = 3 // Implementation error in compositor
)

const _DisplayError_str = "invalid_objectinvalid_methodno_memoryimplementation"

var _DisplayError_idx = [...]uint8{0, 14, 28, 37, 51}

func (x DisplayError) String() string {
	if x < 0 || x >= DisplayError(len(_DisplayError_idx)-1) {
		return fmt.Sprintf("DisplayError(%d)", x)
	}
	return _DisplayError_str[_DisplayError_idx[x]:_DisplayError_idx[x+1]]
}

// # Asynchronous roundtrip
//
// The sync request asks the server to emit the 'done' event
// on the returned wl_callback object.  Since requests are
// handled in-order and events are delivered in-order, this can
// be used as a barrier to ensure all previous requests and the
// resulting events have been handled.
//
// The object returned by this request will be destroyed by the
// compositor after the callback is fired and as such the client must not
// attempt to use it after that point.
//
// The callback_data passed in the callback is undefined and should be ignored.
func (o *Display) Sync() Callback {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	callback_Obj := o.proxy.MakeChild(0, &CallbackInterface)
	callback_Id := callback_Obj.GetId()
	callback := (Callback)(callback_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], callback_Id)
	n += 4
	var _hdr = uint32((n << 16) | 0)
	binary.NativeEndian.PutUint32(_buf[:], o.proxy.GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	o.proxy.Enqueue(_buf[:n], _fd[:])
	return callback
}

// # Get global registry object
//
// This request creates a registry object that allows the client
// to list and bind the global objects available from the
// compositor.
//
// It should be noted that the server side resources consumed in
// response to a get_registry request can only be released when the
// client disconnects, not when the client side proxy is destroyed.
// Therefore, clients should invoke get_registry as infrequently as
// possible to avoid wasting memory.
func (o *Display) GetRegistry() Registry {
	var _buf [4096]byte
	var _fd [0]int
	n := 8

	registry_Obj := o.proxy.MakeChild(0, &RegistryInterface)
	registry_Id := registry_Obj.GetId()
	registry := (Registry)(registry_Obj)
	binary.NativeEndian.PutUint32(_buf[n:], registry_Id)
	n += 4
	var _hdr = uint32((n << 16) | 1)
	binary.NativeEndian.PutUint32(_buf[:], o.proxy.GetId())
	binary.NativeEndian.PutUint32(_buf[4:], _hdr)
	o.proxy.Enqueue(_buf[:n], _fd[:])
	return registry
}
