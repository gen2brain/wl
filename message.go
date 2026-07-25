package wl

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// Message provides a convenient way for auto-generated code to write Wayland
// request messages and read Wayland event messages.
//
// Although Message provides methods for both reading and writing, any single
// Message should only ever be used for one of the two. A single Message cannot
// be both written to and read from.
//
// Note: Message should only be used by auto-generated code. It is not intended
// for general use.
type Message struct {
	buf []byte
	fd  []int

	bufPtr, fdPtr int
}

// maxMsgSize contains the maximum Wayland message size in bytes. libwayland
// does not accept messages greater than 4 kilobytes in length, so 4096 bytes
// is the functional limit (even though the protocol specification allows for
// up to 65535 bytes, since message length is stored as a uint16.)
const maxMsgSize = 4096

// NewMessage creates a new Message for writing requests with the given file
// descriptor capacity.
func NewMessage(numFd int) Message {
	return Message{
		buf:    make([]byte, maxMsgSize),
		fd:     make([]int, numFd),
		bufPtr: msgHdrSize,
	}
}

// newMessageFrom creates a new Message for unmarshalling an event with the
// given data.
func newMessageFrom(buf []byte, fd []int) Message {
	return Message{buf, fd, msgHdrSize, 0}
}

// DebugEvent prints out a log message describing the given arguments as an
// event.
func (m *Message) DebugEvent(dpy *Display, discarded bool, name string, args ...any) {
	m.debug(dpy, false, discarded, name, args...)
}

// DebugRequest prints out a log message describing the given arguments as a
// request.
func (m *Message) DebugRequest(dpy *Display, name string, args ...any) {
	m.debug(dpy, true, false, name, args...)
}

// ReadInt attempts to read a 4-byte integer from m.
//
// If m is too short, then ReadInt will return [ErrShortMessage].
func (m *Message) ReadInt() (int32, error) {
	value, err := m.ReadUint()
	return int32(value), err
}

// ReadUint attempts to read a 4-byte unsigned integer from m.
//
// If m is too short, then ReadUint will return [ErrShortMessage].
func (m *Message) ReadUint() (uint32, error) {
	if m.bufPtr+4 > len(m.buf) {
		return 0, ErrShortMessage
	}

	value := binary.NativeEndian.Uint32(m.buf[m.bufPtr : m.bufPtr+4])
	m.bufPtr += 4
	return value, nil
}

// ReadFixed attempts to read a 4-byte fixed point number from m.
//
// If m is too short, then ReadFixed will return [ErrShortMessage].
func (m *Message) ReadFixed() (float64, error) {
	if m.bufPtr+4 > len(m.buf) {
		return 0, ErrShortMessage
	}

	value := int32(binary.NativeEndian.Uint32(m.buf[m.bufPtr : m.bufPtr+4]))
	m.bufPtr += 4
	return float64(value) / 256.0, nil
}

// ReadString attempts to read a variable-length string from m.
//
// If m is too short, then ReadString will return [ErrShortMessage]. If nullable
// is false but m contains a null string, then ReadString will return
// [ErrNonNullable].
func (m *Message) ReadString(nullable bool) (string, error) {
	bytes, err := m.ReadArray()
	if err != nil {
		return "", err
	}
	if len(bytes) == 0 && !nullable {
		return "", ErrNonNullable
	}

	// Remove the trailing null terminator.
	str := string(bytes[:len(bytes)-1])
	return str, nil
}

// ReadObject attempts to read an object ID from m.
//
// If m is too short, then ReadObject will return [ErrShortMessage]. If nullable
// is false but m contains a null object ID, then ReadObject will return
// [ErrNonNullable]. If no object with the given ID exists, then ReadObject will
// return [ErrInvalidObject].
//
// A null object may be returned due to race conditions inherent to the Wayland
// protocol.
func (m *Message) ReadObject(dpy *Display, nullable bool) (Object, error) {
	id, err := m.ReadUint()
	if err != nil {
		return Object{}, err
	}
	if id == idNull {
		if nullable {
			return Object{}, nil
		} else {
			return Object{}, ErrNonNullable
		}
	}

	objdata := dpy.id.Get(id)
	if objdata == nil {
		return Object{}, ErrInvalidObject
	}
	if objdata.flags.IsInert() {
		// It is possible for a race to occur where an object has been deleted
		// (made inert) on the client side, but the server sends an event
		// referencing that object before acknowledging its deletion.
		return Object{}, nil
	}
	return Object{objdata}, nil
}

// ReadNewId attempts to read an object ID from m and create a new child object
// for parent who is implemented by iface.
//
// If m is too short, then ReadNewId will return [ErrShortMessage]. If m
// contains a null object ID, then ReadNewId will return [ErrNonNullable].
func (m *Message) ReadNewId(parent Object, iface *Interface) (Object, error) {
	id, err := m.ReadUint()
	if err != nil {
		return Object{}, err
	}
	if id == idNull {
		return Object{}, ErrNonNullable
	}

	return parent.MakeChild(id, iface)
}

// ReadArray attempts to read a byte array from m.
//
// If m is too short, then ReadArray will return [ErrShortMessage].
func (m *Message) ReadArray() ([]byte, error) {
	rawLen, err := m.ReadUint()
	if err != nil {
		return nil, err
	}

	roundLen := (rawLen + 3) & ^uint32(0x3)
	if m.bufPtr+int(roundLen) > len(m.buf) {
		return nil, ErrShortMessage
	}

	arr := m.buf[m.bufPtr : m.bufPtr+int(rawLen)]
	m.bufPtr += int(roundLen)
	return arr, nil
}

// ReadFd attempts to read a file descriptor from m.
//
// If m is too short, ReadFd will panic. m should always contain a sufficient
// number of file descriptors due to checks performed during event dispatch.
func (m *Message) ReadFd() int {
	if m.fdPtr == len(m.fd) {
		panic(ErrShortMessage)
	}

	fd := m.fd[m.fdPtr]
	m.fdPtr += 1
	return fd
}

// WriteInt attempts to write a 4-byte integer to m.
//
// If m is too short, then WriteInt will panic.
func (m *Message) WriteInt(x int32) {
	if m.bufPtr+4 > len(m.buf) {
		panic(ErrShortMessage)
	}

	binary.NativeEndian.PutUint32(m.buf[m.bufPtr:m.bufPtr+4], uint32(x))
	m.bufPtr += 4
}

// WriteUint attempts to write a 4-byte unsigned integer to m.
//
// If m is too short, then WriteUint will panic.
func (m *Message) WriteUint(x uint32) {
	if m.bufPtr+4 > len(m.buf) {
		panic(ErrShortMessage)
	}

	binary.NativeEndian.PutUint32(m.buf[m.bufPtr:m.bufPtr+4], x)
	m.bufPtr += 4
}

// WriteFixed attempts to write a 4-byte fixed point number to m.
//
// If m is too short, then WriteFixed will panic.
func (m *Message) WriteFixed(x float64) {
	if m.bufPtr+4 > len(m.buf) {
		panic(ErrShortMessage)
	}

	binary.NativeEndian.PutUint32(m.buf[m.bufPtr:m.bufPtr+4], uint32(x*256.0))
	m.bufPtr += 4
}

// WriteString attempts to write a variable-length string to m.
//
// If m is too short, then WriteString will panic.
func (m *Message) WriteString(x string, nullable bool) {
	if m.bufPtr+4 > len(m.buf) {
		panic(ErrShortMessage)
	}

	// If the argument is nullable, then there is no need to send an empty
	// 1-byte string comprised of just a null terminator.
	if len(x) == 0 && nullable {
		m.WriteUint(0)
		return
	}

	// Include the null terminator in the string length.
	strLen := uint32(len(x) + 1)
	roundLen := int((strLen + 3) & ^uint32(0x3))
	if m.bufPtr+roundLen > len(m.buf) {
		panic(ErrShortMessage)
	}

	m.WriteUint(strLen)
	copy(m.buf[m.bufPtr:], x)

	m.bufPtr += roundLen
}

// WriteObject attempts to write an object ID to m.
//
// If m is too short, then WriteObject will panic. If nullable is false but x
// contains a null object, then WriteObject will panic.
func (m *Message) WriteObject(x Object, nullable bool) {
	if x.objdata == nil {
		if !nullable {
			panic(ErrNonNullable)
		}

		m.WriteUint(0)
		return
	}

	m.WriteUint(x.GetId())
}

// WriteNewIdDynamic writes a new object ID to m and creates a new Object with
// that ID in addition to the specified interface and version.
//
// If m is too short or no more object IDs are available, then WriteNewIdDynamic
// will panic.
func (m *Message) WriteNewIdDynamic(dpy *Display, iface *Interface, version uint32) Object {
	obj := dpy.NewObject(iface, version)
	m.WriteString(iface.Name, false)
	m.WriteUint(version)
	m.WriteUint(obj.GetId())

	return obj
}

// WriteNewIdStatic writes a new object ID to m and creates a new Object with
// that ID.
//
// If m is too short or no more object IDs are available, then WriteNewIdStatic
// will panic.
func (m *Message) WriteNewIdStatic(x Object, iface *Interface) Object {
	obj, err := x.MakeChild(0, iface)
	if err != nil {
		panic(err)
	}
	m.WriteUint(obj.GetId())

	return obj
}

// WriteArray attempts to write an array of bytes to m.
//
// If m is too short, then WriteArray will panic.
func (m *Message) WriteArray(x []byte) {
	if m.bufPtr+4 > len(m.buf) {
		panic(ErrShortMessage)
	}

	roundLen := int(uint32(len(x)+3) & ^uint32(0x3))
	if m.bufPtr+roundLen > len(m.buf) {
		panic(ErrShortMessage)
	}

	m.WriteUint(uint32(len(x)))
	copy(m.buf[m.bufPtr:], x)

	m.bufPtr += roundLen
}

// WriteFd attempts to write a file descriptor to m.
//
// If m is too short, then WriteFd will panic.
func (m *Message) WriteFd(x int) {
	if m.fdPtr == len(m.fd) {
		panic(ErrShortMessage)
	}

	m.fd[m.fdPtr] = x
	m.fdPtr += 1
}

// WriteHeader writes a Wayland message header into m.
func (m *Message) WriteHeader(id uint32, op uint16) {
	binary.NativeEndian.PutUint32(m.buf[0:4], id)
	binary.NativeEndian.PutUint32(m.buf[4:8], (uint32(m.bufPtr)<<16)|uint32(op))
}

// debug prints out a human-readable description of the given Message to stderr.
func (m *Message) debug(dpy *Display, outbound, discarded bool, name string, args ...any) {
	var ts unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_REALTIME, &ts)
	usec := uint32(ts.Sec*1000000 + ts.Nsec/1000)

	id := binary.NativeEndian.Uint32(m.buf[0:4])
	data := dpy.id.Get(id)

	var direction string
	if outbound {
		direction = " -> "
	}

	var qualifier string
	if discarded {
		qualifier = "discarded "
	}

	var b strings.Builder
	fmt.Fprintf(
		&b, "[%7d.%03d] %s%s%s#%d.%s(",
		(usec/1000)%10000000, usec%1000,
		direction, qualifier, data.iface.Name,
		id, name,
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
		case string:
			fmt.Fprintf(&b, "%q", arg)
		case Object:
			if arg.objdata != nil {
				fmt.Fprintf(&b, "%s#%d", arg.iface.Name, arg.id)
			} else {
				b.WriteString("nil")
			}
		case NewId:
			fmt.Fprintf(&b, "new id %s#%d", arg.iface.Name, arg.id)
		case []byte:
			fmt.Fprintf(&b, "array[%d]", len(arg))
		case int:
			fmt.Fprintf(&b, "fd %d", arg)
		default:
			panic(fmt.Sprintf("cannot log type %T", arg))
		}
	}
	b.WriteString(")\n")

	fmt.Fprint(os.Stderr, b.String())
}

// getObjdata attempts to retrieve the object data attached to the object of m.
func (m *Message) getObjdata(dpy *Display) *objdata {
	id := binary.NativeEndian.Uint32(m.buf[0:4])
	return dpy.id.Get(id)
}
