package wl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Display contains all of the state associated with a Wayland connection and
// handles reading and dispatching events and writing requests.
type Display struct {
	conn   *net.UnixConn // Unix socket connection
	debug  bool          // Whether WAYLAND_DEBUG was set
	closed bool          // Whether the Unix socket has been closed
	rq, wq queue         // Socket read/write queues
	rqData chan msg      // Data to be placed into the read queue

	done    chan struct{} // Signals that the reader goroutine has stopped
	stop    chan struct{} // Signals that the reader goroutine should stop
	readErr chan error    // Contains the error, if any, from the reader

	id    idmap  // Map of all available Wayland objects
	proxy Object // Client-side proxy for wl_display (object 1)
}

// msg contains data from the reader goroutine to be added to the read queue.
type msg struct {
	data []byte
	fd   []int
}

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

	debug := false
	if env, ok := os.LookupEnv("WAYLAND_DEBUG"); ok {
		debug = strings.Contains(env, "client") || strings.Contains(env, "1")
	}

	// Create and return the Display.
	dpy := &Display{
		conn:    unixConn,
		debug:   debug,
		rq:      newQueue(),
		wq:      newQueue(),
		rqData:  make(chan msg, readQueueSize),
		done:    make(chan struct{}),
		stop:    make(chan struct{}),
		readErr: make(chan error, 1),
		id:      newIdmap(),
	}

	proxyData := &objdata{
		dpy:      dpy,
		listener: dpy,

		iface:   &DisplayInterface,
		version: 1,
	}
	dpy.proxy = Object{proxyData}
	if err := dpy.id.InsertAuto(proxyData); err != nil {
		panic(err)
	}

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

	close(d.stop)
	<-d.done

	return d.conn.Close()
}

// Dispatch reads and dispatches any queued events from the Wayland socket. If
// no events are available to be read, Dispatch will block until at least one
// full event is available.
//
// A non-nil error return is fatal and signifies that the Display should be
// closed.
func (d *Display) Dispatch() error {
	return d.DispatchContext(context.Background())
}

// DispatchContext is like Dispatch, but also returns ctx.Err() when ctx is done before a full event is available.
func (d *Display) DispatchContext(ctx context.Context) error {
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

		select {
		case msg := <-d.rqData:
			d.rq.Write(msg.data)
			d.rq.WriteFd(msg.fd)
		case err := <-d.readErr:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Flush writes any queued messages to the Wayland socket.
//
// A non-nil error return is fatal and signifies that the Display should be
// closed.
func (d *Display) Flush() error {
	// Stack-allocated buffers for writing to the Wayland connection
	var (
		buf [4096]byte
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

		// Close each file descriptor.
		for _, fd := range fd[:fdN] {
			if err := unix.Close(fd); err != nil {
				return fmt.Errorf("close fd %d: %w", fd, err)
			}
		}
	}
}

// NewObject creates a new Object with the given interface description and
// version, but with an automatically generated client object ID.
//
// Note: NewObject should only be called by auto-generated code. It is not
// intended for general use.
func (d *Display) NewObject(iface *Interface, version uint32) Object {
	if iface == nil {
		panic("NewObject called with nil implementation")
	}

	data := &objdata{
		dpy: d,

		iface:   iface,
		version: version,
	}

	d.id.InsertAuto(data)
	return Object{data}
}

// Roundtrip blocks until the Wayland server on the other end of the connection
// has processed all previous requests.
//
// A non-nil error return is fatal and signifies that the Display should be
// closed.
func (d *Display) Roundtrip() error {
	done := false
	listener := CallbackListener{
		Done: func(data any, self Callback, callbackData uint32) error {
			done = true
			return nil
		},
	}

	callback := d.Sync()
	callback.SetListener(listener, &done)

	for !done {
		if err := d.Flush(); err != nil {
			return fmt.Errorf("flush: %w", err)
		}
		if err := d.Dispatch(); err != nil {
			return fmt.Errorf("dispatch: %w", err)
		}
	}

	return nil
}

// debugInertEvent prints out a debug log message for an event received by an
// inert object.
func (d *Display) debugInertEvent(data *objdata, op uint16, msg []byte, fds []int) {
	var ts unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_REALTIME, &ts)
	usec := uint32(ts.Sec*1000000 + ts.Nsec/1000)

	fmt.Fprintf(
		os.Stderr, "[%7d.%03d] discarded [%s]#%d.[event %d] (%d fd, %d byte)\n",
		(usec/1000)%10000000, usec%1000,
		data.iface.Name, data.id, op, len(fds), len(msg),
	)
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
		objdata := d.id.Get(id)
		if objdata == nil {
			return n, fmt.Errorf("cannot dispatch event for non-existent object %d", id)
		}

		if len(objdata.iface.NumFd) <= int(op) {
			return n, fmt.Errorf("%w: %d", ErrInvalidOpcode, op)
		}
		numFd := objdata.iface.NumFd[op]

		// Read the file descriptors from the queue. If the object is inert or
		// does not have a listener attached, close the file descriptors and
		// continue dispatching new events.
		data, fds, err := d.rq.NextMessage(numFd)
		if err != nil {
			// The message has not been sent in full yet. There are no more
			// full messages to read at this time.
			return n, nil
		}

		inert := objdata.flags.IsInert()
		if inert {
			// If WAYLAND_DEBUG was set, log the event to stderr.
			if d.debug {
				d.debugInertEvent(objdata, op, data, fds)
			}

			// Close all file descriptors associated with the event.
			for _, fd := range fds {
				_ = unix.Close(fd)
			}
			n += 1
			continue
		}

		// Dispatch the event.
		if err := objdata.iface.Dispatch[op](Object{objdata}, newMessageFrom(data, fds)); err != nil {
			return n, fmt.Errorf("interface dispatch: %w", err)
		}
		n += 1
	}
}

// read blocks until data is available to be read from the Wayland socket. All
// available data will be read from the socket and placed into the Display's
// read queue for dispatching.
func (d *Display) read() {
	defer close(d.done)

	var (
		// Stack-allocated buffers for reading from the Wayland connection
		buf   [4096]byte
		fdbuf [512]byte

		// File descriptors read from the socket
		fd []int
	)

	// Wait for data to become available. Read from the socket until EOF or
	// display closure.
	var n, oobn int
	var err error
	for !errors.Is(err, io.EOF) {
		fd = fd[:0]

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
		case d.rqData <- msg{slices.Clone(buf[:n]), slices.Clone(fd)}:
		case <-d.stop:
			return
		}
	}
}

// write places the given Wayland message into the Display's write queue.
func (d *Display) write(m Message) {
	d.wq.Write(m.buf[:m.bufPtr])

	var err error
	for i, fd := range m.fd {
		m.fd[i], err = unix.Dup(fd)
		if err != nil {
			panic(fmt.Errorf("dup fd %d: %w", fd, err))
		}
	}
	d.wq.WriteFd(m.fd)
}

// handleDeleteId handles delete_id events for the global display object.
func (d *Display) handleDeleteId(id uint32) error {
	objdata := d.id.Get(id)
	if objdata == nil {
		return fmt.Errorf("received delete_id for non-existent object %d", id)
	}
	if !objdata.flags.IsInert() {
		return fmt.Errorf("received delete_id for non-inert object %d", id)
	}

	d.id.Remove(objdata)
	return nil
}

// handleError handles protocol error events for the global display object.
func (d *Display) handleError(obj Object, code uint32, msg string) error {
	return fmt.Errorf(
		"protocol error: %s@%d: (%s) %q",
		obj.iface.Name, obj.id, obj.iface.ErrorStr(code), msg,
	)
}

// # Display interface implementation
//
// The following code is a modified version of the code which `cmd/scanner`
// generates for wl_display. It is simpler to roll it by hand than it is to
// add a special case to the scanner just for the wl_display interface.

// Note: Do not modify this variable.
var DisplayInterface = Interface{
	ErrorStr: errorStrDisplay,
	Dispatch: []func(Object, Message) error{dispatchDisplayError, dispatchDisplayDeleteId},
	NumFd:    []int{0, 0},
	Name:     "wl_display",
}

func errorStrDisplay(code uint32) string {
	return DisplayError(code).String()
}

// # Global error values
//
// These errors are global and can be emitted in response to any
// server request.
type DisplayError int32

const (
	DisplayErrorInvalidObject  DisplayError = 0 // Server couldn't find object
	DisplayErrorInvalidMethod  DisplayError = 1 // Method doesn't exist on the specified interface or malformed request
	DisplayErrorNoMemory       DisplayError = 2 // Server is out of memory
	DisplayErrorImplementation DisplayError = 3 // Implementation error in compositor
)

const strDisplayError = "invalid_objectinvalid_methodno_memoryimplementation"

var idxDisplayError = [...]uint8{0, 14, 28, 37, 51}

func (v DisplayError) String() string {
	if v < 0 || v >= DisplayError(len(idxDisplayError)-1) {
		return fmt.Sprintf("DisplayError(%d)", v)
	}
	return strDisplayError[idxDisplayError[v]:idxDisplayError[v+1]]
}

func dispatchDisplayError(O Object, M Message) error {
	objectId, err := M.ReadObject(O.GetDisplay(), false)
	if err != nil {
		return err
	}
	code, err := M.ReadUint()
	if err != nil {
		return err
	}
	message, err := M.ReadString(false)
	if err != nil {
		return err
	}

	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), false, "error", Object(objectId), code, message)
	}
	return O.dpy.handleError(objectId, code, message)
}

func dispatchDisplayDeleteId(O Object, M Message) error {
	id, err := M.ReadUint()
	if err != nil {
		return err
	}

	if O.Debug() {
		M.DebugEvent(O.GetDisplay(), false, "delete_id", id)
	}
	return O.dpy.handleDeleteId(id)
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
func (d *Display) Sync() Callback {
	M := NewMessage(0)
	R := M.WriteNewIdStatic(d.proxy, &CallbackInterface)
	M.WriteHeader(idDisplay, 0)
	d.write(M)

	if d.debug {
		M.DebugRequest(d, "sync", NewId(R))
	}
	return Callback(R)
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
func (d *Display) GetRegistry() Registry {
	M := NewMessage(0)
	R := M.WriteNewIdStatic(d.proxy, &RegistryInterface)
	M.WriteHeader(idDisplay, 1)
	d.write(M)

	if d.debug {
		M.DebugRequest(d, "get_registry", NewId(R))
	}
	return Registry(R)
}
