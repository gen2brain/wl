package wire

// Note that this file does not contain all of the methods present on [Conn],
// and that `helpers.go` has a few more which are intended exclusively for use
// in generated code and not the hand-written parts of the main wl package.

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Conn contains all of the state associated with a Wayland connection.
//
// A failure (i.e. a non-nil error return) from any of the following methods is
// fatal:
//
//   - [Conn.Dispatch]
//   - [Conn.Flush]
//   - [Conn.Write]
//
// Any errors returned by these methods are "sticky" and will be returned
// immediately on any future calls. Once a fatal error occurs, the Conn should
// be closed as no future action is possible.
type Conn struct {
	unix *net.UnixConn // Unix socket
	gen  uint64        // Generation index for new objects
	dbg  bool          // Whether to perform debug logging
	err  error         // Sticky error
	obj  objmap        // Object map

	rq rq // Incoming message queue
	wq wq // Outgoing message queue
}

// wq contains a queue for outgoing Wayland message data.
type wq struct {
	buf []byte
	fd  []int
}

// rq contains a queue for incoming Wayland message data.
type rq struct {
	buf ring[byte]
	fd  ring[int]

	// Persistent receive buffer for socket control messages. This is large
	// enough to be able to receive far more file descriptors than libwayland
	// ever sends (28 at a time, which fits in 128 bytes.)
	//
	// On Linux, this is more than enough to accept the maximum possible number
	// of file descriptors (SCM_MAX_FDS = 253.)
	cmsgbuf *[1024]byte
}

const (
	// maxFdsOut is the maximum number of file descriptors which can be sent in
	// a single call to [net.UnixConn.WriteMsgUnix].
	//
	// This limit is imposed by libwayland, which uses a 128-byte buffer for
	// receiving control messages (a 128-byte control message can contain 28
	// file descriptors.)
	maxFdsOut = 28
)

// AddChild attempts to create a new [Object] parented by p with the given
// iface. iface must not be nil.
//
// If id == 0, the object is assumed to be created by the client (i.e. it is the
// result of a request and *not* an event) and automatically assigned an
// available ID from the client object ID range, if one exists.
//
// If id != 0, the object *must* be created by the server (i.e. its ID must be
// within the server object ID range.)
func (c *Conn) AddChild(p *Object, iface *Interface, id uint32) (*Object, error) {
	if iface == nil {
		panic("AddChild called with nil iface")
	}

	o := &Object{
		conn:    c,
		iface:   iface,
		version: p.version,
		id:      id,
		g:       gflags(c.nextGen()),
	}

	if id == 0 {
		return o, c.obj.InsertNew(o)
	} else {
		return o, c.obj.InsertAt(o)
	}
}

// AddDynamic attempts to create a new [Object] with the given iface, version,
// and id.
//
// All of the following conditions are illegal and will result in a panic:
//
//   - iface == nil
//   - version == 0
//   - id >= [IdServerStart]
//
// If id == 0, the object will be automatically assigned an available ID from
// the client object ID range, if one exists.
func (c *Conn) AddDynamic(iface *Interface, version uint32, id uint32) (*Object, error) {
	if iface == nil {
		panic("AddDynamic called with iface == nil")
	}
	if version == 0 {
		panic("AddDynamic called with version == 0")
	}
	if id >= IdServerStart {
		panic("AddDynamic called with server object ID")
	}

	o := &Object{
		conn:    c,
		iface:   iface,
		version: version,
		id:      id,
		g:       gflags(c.nextGen()),
	}

	if id == 0 {
		return o, c.obj.InsertNew(o)
	} else {
		return o, c.obj.InsertAt(o)
	}
}

// Lookup attempts to retrieve one or more objects from c that were passed as
// arguments in an event, using out as the backing storage for the resulting
// objects.
//
// Ideally, len(objects) == cap(out) to avoid any unnecessary reallocations.
//
// Lookup does not check for any request-specific properties (i.e. whether
// any nils are valid.)
func (c *Conn) Lookup(objects []uint32, out []*Object) ([]*Object, error) {
	out = out[:0]

	for i, id := range objects {
		if id == 0 {
			out = append(out, nil)
			continue
		}

		o := c.obj.Get(id)
		if o == nil {
			return nil, fmt.Errorf("%w: %d", ErrIdInvalid, id)
		}

		if o.conn != c {
			return nil, fmt.Errorf(
				"obj %d (%s@%d): belongs to %p, not %p",
				i, o.iface.Name, o.id, o.conn, c,
			)
		}

		if o.g.Inert() {
			out = append(out, nil)
		} else {
			out = append(out, o)
		}
	}

	return out, nil
}

// Debug reports whether debug logging is enabled for c.
func (c *Conn) Debug() bool {
	return c.dbg
}

// DebugEvent prints a log message describing the given args as an event
// received by o.
func (c *Conn) DebugEvent(o *Object, discarded bool, name string, args ...any) {
	logMessage(o, "", discarded, name, args...)
}

// DebugRequest prints a log message describing the given args as a request
// sent by o.
func (c *Conn) DebugRequest(o *Object, name string, args ...any) {
	logMessage(o, " -> ", false, name, args...)
}

// Close closes the [Conn], rendering it unusable. Any pending call to
// [Conn.Read] will be canceled and return immediately with [os.ErrClosed].
//
// Close will return an error if it has already been called.
func (c *Conn) Close() error {
	for _, fd := range c.wq.fd {
		_ = unix.Close(fd)
	}
	c.wq.fd = c.wq.fd[:0]
	return c.unix.Close()
}

// Dispatch reads and dispatches any available events from the underlying Unix
// socket. If no events are available to be read, Dispatch will block until at
// least one full event is available, or the read deadline (if any) is reached.
//
// The return value indicates the number of dispatched events. It is possible
// for a call to Dispatch to dispatch zero events and succeed because the read
// deadline was exceeded.
//
// A non-nil error return is fatal and indicates that c can no longer be used.
func (c *Conn) Dispatch() (int, error) {
	if c.err != nil {
		return 0, c.err
	}

	n, err := c.dispatch()
	if err != nil || n > 0 {
		return n, c.setErr(err)
	}

	for n == 0 {
		err := c.read()
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return n, nil
			} else {
				return n, c.setErrFmt("read: %w", err)
			}
		}

		n2, err := c.dispatch()
		n += n2
		if err != nil {
			return n, c.setErr(err)
		}
	}

	return n, nil
}

// Flush writes any buffered outgoing messages to the underlying Unix socket.
//
// A non-nil error return is fatal and indicates that c can no longer be used.
func (c *Conn) Flush() error {
	if c.err != nil {
		return c.err
	}

	buf, fd := c.wq.buf, c.wq.fd
	for len(buf) > 0 {
		// Sending a control message (containing file descriptors) requires that
		// at least one byte of data is also sent.
		//
		// Thus, send 1-byte messages containing [maxFdsOut] file descriptors
		// until the number of remaining file descriptors is less than the
		// maximum.
		if len(fd) > maxFdsOut {
			err := writeAll(
				c.unix,
				take(&buf, 1),
				take(&fd, maxFdsOut),
			)
			if err != nil {
				return c.setErr(err)
			}

			continue
		}

		err := writeAll(
			c.unix,
			take(&buf, len(buf)),
			take(&fd, len(fd)),
		)
		if err != nil {
			return c.setErr(err)
		}
	}

	// It is technically possible for the above loop to complete successfully
	// while there are still queued file descriptors and no data to send them
	// with. However, it is so unrealistic that there is no point even checking
	// for it.
	//
	// This case would require a message to contain more than 8 * [maxFdsOut]
	// (i.e. 224) file descriptors. Practically, no such protocol will ever
	// exist, as libwayland imposes a limit of 20 arguments of any kind (as of
	// October 2026.)
	c.wq.buf = c.wq.buf[:0]
	c.wq.fd = c.wq.fd[:0]

	return nil
}

// SetReadDeadline sets the read deadline on the underlying Unix socket. Any
// pending and future calls to [Conn.Read] will time out after t has passed.
//
// A zero value for t means that [Conn.Read] will not time out.
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.unix.SetReadDeadline(t)
}

// Write appends m to c's write queue to be sent to the Wayland server upon the
// next call to [Conn.Flush].
//
// A non-nil error return is fatal and indicates that c can no longer be used.
func (c *Conn) Write(m Message) error {
	if c.err != nil {
		return c.err
	}

	c.wq.buf = append(c.wq.buf, m.Data...)

	if len(m.Fd) > 0 {
		nfd, err := dupAll(m.Fd)
		if err != nil {
			return c.setErrFmt("dup file descriptors: %w", err)
		}

		c.wq.fd = append(c.wq.fd, nfd...)
	}

	return nil
}

// dispatch dispatches any available events in c's read queue.
func (c *Conn) dispatch() (int, error) {
	n := 0

	for {
		// Attempt to peek at the next message header in the read queue, if one
		// exists.
		var h Header
		if ok := c.rq.buf.Peek(h[:]); !ok {
			break
		}

		// Check that the object being referenced exists and that message has a
		// valid opcode.
		id, op, sz := h.Id(), int(h.Op()), int(h.Len())
		o := c.obj.Get(id)
		if o == nil {
			return n, c.setErrFmt("%w: %d", ErrIdInvalid, id)
		}
		if op >= len(o.iface.NumFd) {
			return n, c.setErrFmt("%w: %s@%d (%d)", ErrOpInvalid, o.iface.Name, id, op)
		}

		// Check whether all of the data for the message is available, or if
		// more needs to be received.
		numFd := o.iface.NumFd[op]
		if numFd > c.rq.fd.Len() || sz > c.rq.buf.Len() {
			return n, nil
		}

		// At this point, a full message is available. Consume the message data.
		data := make([]byte, sz)
		_ = c.rq.buf.Read(data)
		fd := make([]int, numFd)
		_ = c.rq.fd.Read(fd)

		// If the object is inert, then do any necessary logging, close any
		// associated file descriptors and skip dispatching it.
		if o.g.Inert() {
			if c.dbg {
				logInert(o, NewMessage(data, fd))
			}

			for _, f := range fd {
				_ = unix.Close(f)
			}

			n += 1
			continue
		}

		// Dispatch the event.
		if err := o.disp.Dispatch(o, NewMessage(data, fd)); err != nil {
			return n, c.setErr(&DispatchErr{err})
		}
		n += 1
	}

	return n, nil
}

// nextGen returns the next generation index for c. It is assumed that c.gen
// will never wrap around to 0.
func (c *Conn) nextGen() uint64 {
	g := c.gen
	c.gen += 1
	return g
}

// read attempts to read new data from the underlying Unix socket, blocking
// until new data is read.
//
// If the deadline is exceeded, read will terminate early and return with
// [os.ErrDeadlineExceeded]. This is the only non-fatal error.
func (c *Conn) read() error {
	bufs := make([][]byte, 0, 2)
	b := &c.rq.buf
	r, w := b.Idx(b.r), b.Idx(b.w)
	bufs = append(bufs, b.buf[w:])
	if r != 0 {
		bufs = append(bufs, b.buf[:r])
	}

	// TODO: Try using golang.org/x/sys/unix's RecvmsgBuffers function on supported
	// platforms and see if it provides a meaningful performance boost.
	for _, buf := range bufs {
		done := false

		// TODO: Is it ever possible to receive file descriptors that need to be
		// handled alongside a (significant) non-nil error return? It does not
		// appear to be on Linux, at least.
		n, cn, _, _, err := c.unix.ReadMsgUnix(buf, c.rq.cmsgbuf[:])
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				// This is fine.
				done = true
			} else {
				return fmt.Errorf("readmsg: %w", err)
			}
		}

		if cn > 0 {
			scm, err := unix.ParseSocketControlMessage(c.rq.cmsgbuf[:cn])
			if err != nil {
				return fmt.Errorf("parse scm: %w", err)
			}

			for _, cmsg := range scm {
				// The only socket control messages which should be received are
				// SCM_RIGHTS messages containing file descriptors. This is
				// checked by [unix.ParseUnixRights].
				fd, err := unix.ParseUnixRights(&cmsg)
				if err != nil {
					continue
				}

				c.rq.fd.Write(fd)
			}
		}

		c.rq.buf.r += n

		if done {
			return os.ErrDeadlineExceeded
		}
	}

	return nil
}

// setErr sets a sticky error for c and returns a [ConnErr] containing err.
func (c *Conn) setErr(err error) error {
	c.err = &ConnErr{err}
	return c.err
}

// setErrFmt sets a sticky error for c using the given format and arguments,
// and returns a [ConnErr] containing the formatted error.
func (c *Conn) setErrFmt(format string, a ...any) error {
	c.err = &ConnErr{fmt.Errorf(format, a...)}
	return c.err
}

// FileConn attempts to create a new [Conn] from file.
//
// FileConn will not close file. It is the caller's responsibility to do so.
func FileConn(file *os.File) (*Conn, error) {
	raw, err := net.FileConn(file)
	if err != nil {
		return nil, fmt.Errorf("convert to net.Conn: %w", err)
	}

	unix, ok := raw.(*net.UnixConn)
	if !ok {
		raw.Close()
		return nil, fmt.Errorf("wrong connection type (%t)", raw)
	}

	return newConnWith(unix), nil
}

// NewConn attempts to create a new [Conn]. The rules for creating the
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
func NewConn(name string) (*Conn, error) {
	if socket, ok := os.LookupEnv("WAYLAND_SOCKET"); ok {
		val, err := strconv.ParseInt(socket, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse WAYLAND_SOCKET: %w", err)
		}

		file := os.NewFile(uintptr(val), "WAYLAND_SOCKET")
		defer file.Close()
		return FileConn(file)
	}

	if name != "" {
		return newConn(name)
	}
	if display, ok := os.LookupEnv("WAYLAND_DISPLAY"); ok {
		return newConn(display)
	}
	return newConn("wayland-0")
}

// newConn attempts to create a new [Conn] using the given name. If name is an
// absolute path (i.e. it begins with '/'), then it will be used as-is.
// Otherwise, it will be prefixed with the value of the XDG_RUNTIME_DIR
// environment variable.
func newConn(name string) (*Conn, error) {
	if len(name) == 0 {
		return nil, errors.New("cannot connect to empty socket name")
	}

	if name[0] != '/' {
		runtimeDir, ok := os.LookupEnv("XDG_RUNTIME_DIR")
		if !ok || len(runtimeDir) == 0 || runtimeDir[0] != '/' {
			return nil, errors.New("XDG_RUNTIME_DIR invalid or not set")
		}

		name = runtimeDir + "/" + name
	}

	unix, err := net.DialUnix("unix", nil, &net.UnixAddr{Net: "unix", Name: name})
	if err != nil {
		return nil, fmt.Errorf("dial unix: %w", err)
	}

	return newConnWith(unix), nil
}

// newConnWith creates a new [Conn] with the given Unix socket.
func newConnWith(unix *net.UnixConn) *Conn {
	c := &Conn{
		unix: unix,
	}

	// Enable debugging if configured.
	env, ok := os.LookupEnv("WAYLAND_DEBUG")
	if ok && (strings.Contains(env, "client") || strings.Contains(env, "1")) {
		c.dbg = true
	}

	// Insert the placeholder for the null object (ID 0).
	c.obj.client = append(c.obj.client, nil)

	// Prepare the read queue.
	c.rq.buf.Init(MaxMessageSize * 2)
	c.rq.fd.Init(32)
	c.rq.cmsgbuf = new([1024]byte)

	return c
}

// logInert prints out a debug log message for an event received by an inert
// object.
func logInert(o *Object, m Message) {
	h := m.ReadHeader()
	op, sz := int(h.Op()), int(h.Len())

	t := time.Now()
	fmt.Fprintf(
		os.Stderr,
		"[%02d:%02d:%02d.%06d] discarded [%s]#%d.[event %d] (%d fd, %d byte)\n",
		t.Hour(), t.Minute(), t.Second(), t.Nanosecond()%1000,
		o.iface.Name, o.id, op, sz, len(m.Fd),
	)
}

// logMessage prints out a debug log message for a Wayland message (either an
// event received by a live object, or a request sent by an object.)
func logMessage(o *Object, direction string, discarded bool, name string, args ...any) {
	b := strings.Builder{}

	qualifier := ""
	if discarded {
		qualifier = "discarded "
	}

	t := time.Now()
	fmt.Fprintf(
		&b,
		"[%02d:%02d:%02d.%06d] %s%s%s#%d.%s(",
		t.Hour(), t.Minute(), t.Second(), t.Nanosecond()%1000,
		direction, qualifier, o.iface.Name, o.id, name,
	)

	for i, arg := range args {
		if i > 0 {
			b.WriteString(", ")
		}

		switch arg := arg.(type) {
		case int32, uint32:
			fmt.Fprintf(&b, "%d", arg)
		case float64:
			fmt.Fprintf(&b, "%.03f", arg)
		case *string:
			if arg != nil {
				fmt.Fprintf(&b, "%q", *arg)
			} else {
				b.WriteString("nil")
			}
		case *Object:
			if arg != nil && !arg.g.Destroyed() {
				fmt.Fprintf(&b, "%s#%d", arg.iface.Name, arg.id)
			} else {
				b.WriteString("nil")
			}
		case *NewId:
			if arg != nil {
				fmt.Fprintf(&b, "new id %s#%d", arg.iface.Name, arg.id)
			} else {
				b.WriteString("nil")
			}
		case []byte:
			fmt.Fprintf(&b, "array[%d]", len(arg))
		case int:
			fmt.Fprintf(&b, "fd %d", arg)
		default:
			panic(fmt.Sprintf("received invalid type %T", arg))
		}
	}

	b.WriteString(")\n")
	fmt.Fprint(os.Stderr, b.String())
}

// dupAll attempts to duplicate all of the file descriptors contained in fd,
// returning a new slice of equal length containing the duplicated file
// descriptors.
//
// If dupAll fails, any newly duplicated file descriptors are closed and not
// leaked.
func dupAll(fd []int) ([]int, error) {
	if len(fd) == 0 {
		return nil, nil
	}

	nfd := make([]int, len(fd))
	for i, f := range fd {
		nf, err := unix.Dup(f)
		if err != nil {
			for j := range i {
				_ = unix.Close(nfd[j])
			}
			return nil, err
		}

		nfd[i] = nf
	}

	return nfd, nil
}

// writeAll attempts to write all of data and fd to c, closing any file
// descriptors contained in fd.
func writeAll(c *net.UnixConn, data []byte, fd []int) error {
	var cmsg []byte
	if len(fd) > 0 {
		cmsg = unix.UnixRights(fd...)
	}

	n, cn, err := c.WriteMsgUnix(data, cmsg, nil)
	for _, f := range fd {
		_ = unix.Close(f)
	}

	if err != nil {
		return fmt.Errorf("write msg: %w", err)
	}
	if n < len(data) || cn < len(cmsg) {
		return errors.New("write msg: truncated")
	}

	return nil
}

// take deletes and returns the first n elements of s.
func take[P ~*S, S ~[]E, E any](s P, n int) S {
	b := (*s)[:n]
	*s = (*s)[n:]
	return b
}
