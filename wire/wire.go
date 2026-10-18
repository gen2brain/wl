// Package wire implements the Wayland [wire format] and provides APIs for use
// in auto-generated bindings.
//
// This package is not intended to be used directly and should not be imported
// outside of generated code.
//
// [wire format]: https://wayland.freedesktop.org/docs/book/Protocol.html
package wire

import (
	"encoding/binary"
	"io"
)

// Header contains the information from a Wayland message's header. More
// information on the format of Wayland messages can be found in the official
// [wire format] documentation.
//
// [wire format]: https://wayland.freedesktop.org/docs/book/Protocol.html
type Header [HeaderSize]byte

// Message contains the information from a single Wayland message. More
// information on the format of Wayland messages can be found in the
// official [wire format] documentation.
//
// Messages can only be read once, as all reading methods read and
// subsequently remove data from the message.
//
// All fixed-length reading methods, such as [Message.ReadHeader], **do not**
// perform bounds checks and will panic if there is not enough data present.
// [Message.BoundsCheck] must be used both to ensure that there is sufficient
// data and to allow the compiler to eliminate panicking bounds checks from
// subsequent reads (after inlining).
//
// [wire format]: https://wayland.freedesktop.org/docs/book/Protocol.html
type Message struct {
	// Data contains the data bytes of the Message. It can be consumed by using
	// the available reading methods, such as [Message.ReadInt].
	Data []byte

	// Fd contains the file descriptors of the Message (if any).
	Fd []int
}

// Builder is used to efficiently build a Wayland [Message].
//
// [Builder.Start] must be called before any arguments are written, or else the
// resulting [Message] will be corrupted.
type Builder struct {
	data []byte
}

const (
	// HeaderSize contains the size of a Wayland message header in bytes.
	HeaderSize = 8

	// MaxMessageSize contains the maximum Wayland message size in bytes.
	//
	// This limit is imposed by libwayland, which does not accept messages
	// greater than 4KiB even though the protocol permits messages up to 64KiB
	// by virtue of storing the message length as a uint16.
	MaxMessageSize = 4096
)

// Id returns the object ID to which the [Message] associated with h is addressed.
func (h Header) Id() uint32 {
	return binary.NativeEndian.Uint32(h[:4])
}

// Op returns the opcode of the [Message] associated with h.
func (h Header) Op() uint16 {
	oplen := binary.NativeEndian.Uint32(h[4:])
	return uint16(oplen >> 16)
}

// Len returns the length, in bytes, of the [Message] associated with h.
func (h Header) Len() uint16 {
	oplen := binary.NativeEndian.Uint32(h[4:])
	return uint16(oplen & 0xFFFF)
}

// BoundsCheck tests whether n bytes of data remain in m, returning
// [io.ErrUnexpectedEOF] if the remaining data is too short and nil otherwise.
func (m Message) BoundsCheck(n int) error {
	if len(m.Data) < n {
		return io.ErrUnexpectedEOF
	}
	return nil
}

// ReadHeader reads an 8-byte Wayland message [Header] from m.
func (m *Message) ReadHeader() Header {
	return Header(m.read(8))
}

// ReadFixed reads a 32-bit fixed-point number from m.
func (m *Message) ReadFixed() float64 {
	return uintToFixed(m.ReadUint())
}

// ReadInt reads a signed 32-bit integer from m.
func (m *Message) ReadInt() int32 {
	return int32(m.ReadUint())
}

// ReadUint reads an unsigned 32-bit integer from m.
func (m *Message) ReadUint() uint32 {
	return binary.NativeEndian.Uint32(m.read(4))
}

// ReadArray reads a byte array from m. If m is too short, [io.ErrUnexpectedEOF]
// will be returned.
func (m *Message) ReadArray() ([]byte, error) {
	length := m.ReadUint()
	pad := int(padLength(length))
	if err := m.BoundsCheck(pad); err != nil {
		return nil, err
	}

	return m.read(pad)[:length], nil
}

// ReadString reads a string from m. If m is too short, [io.ErrUnexpectedEOF]
// will be returned.
func (m *Message) ReadString() (*string, error) {
	data, err := m.ReadArray()
	if err != nil {
		return nil, err
	}

	if len(data) == 0 {
		return nil, nil
	}

	// Remove the trailing null terminator.
	str := string(data[:len(data)-1])
	return &str, nil
}

// read reads n bytes of data and removes them from the buffer.
func (m *Message) read(n int) []byte {
	buf := m.Data[:n]
	m.Data = m.Data[n:]
	return buf
}

// Len returns the number of accumulated bytes, including the implicit [Header].
func (b *Builder) Len() int {
	return max(len(b.data), HeaderSize)
}

// Message returns the accumulated [Message] and clears b's buffer. The
// accumulated [Message] must not have a length greater than [MaxMessageSize]
// or [ErrLongMsg] will be returned.
//
// Any file descriptors contained in fd must not be closed until the resulting
// [Message] is written to a [Conn].
func (b *Builder) Message(object uint32, opcode uint16, fd []int) (Message, error) {
	if len(b.data) > MaxMessageSize {
		return Message{}, ErrLongMsg
	}

	b.setHeader(object, opcode)
	msg := NewMessage(b.data, fd)

	b.data = nil

	return msg, nil
}

// Start prepares b for writing.
func (b *Builder) Start() {
	b.data = make([]byte, HeaderSize, 64)
}

// WriteFixed writes a 32-bit fixed-point number to b.
func (b *Builder) WriteFixed(f float64) {
	b.WriteUint(fixedToUint(f))
}

// WriteInt writes a 32-bit signed integer to b.
func (b *Builder) WriteInt(i int32) {
	b.WriteUint(uint32(i))
}

// WriteUint writes a 32-bit unsigned integer to b.
func (b *Builder) WriteUint(u uint32) {
	b.data = binary.NativeEndian.AppendUint32(b.data, u)
}

// WriteArray writes a byte array to b.
func (b *Builder) WriteArray(arr []byte) {
	b.WriteUint(uint32(len(arr)))
	b.data = append(b.data, arr...)
	b.pad()
}

// WriteString writes a string to b.
func (b *Builder) WriteString(s *string) {
	// TODO: Forbid interior null bytes and non-UTF-8 content.
	if s == nil {
		b.WriteUint(0)
		return
	}

	b.WriteUint(uint32(len(*s) + 1))
	b.data = append(b.data, *s...)
	b.data = append(b.data, 0)
	b.pad()
}

// pad adds padding, if needed, to increase the length of b.data to the next
// multiple of 4.
func (b *Builder) pad() {
	if len(b.data)&0x3 == 0 {
		return
	}

	zero := [4]byte{}
	needed := 4 - (len(b.data) & 0x3)
	b.data = append(b.data, zero[:needed]...)
}

// setHeader populates the fields of b's message header.
func (b *Builder) setHeader(object uint32, opcode uint16) {
	h := NewHeader(object, opcode, uint16(len(b.data)))
	copy(b.data, h[:])
}

// NewHeader encodes an object ID, opcode, and message length into a [Header].
func NewHeader(id uint32, op uint16, length uint16) Header {
	h := Header{}
	oplen := (uint32(op) << 16) | uint32(length)
	binary.NativeEndian.PutUint32(h[:4], id)
	binary.NativeEndian.PutUint32(h[4:], oplen)
	return h
}

// NewMessage creates a new [Message] with the given data.
func NewMessage(data []byte, fd []int) Message {
	return Message{data, fd}
}

// fixedToUint converts f from a floating point number into the Wayland
// fixed-point representation.
func fixedToUint(f float64) uint32 {
	return uint32(f * 256.0)
}

// padLength returns the next multiple of 4 greater than or equal to n.
func padLength(n uint32) uint32 {
	return (n + 3) & ^uint32(3)
}

// uintToFixed converts n from Wayland fixed-point representation to a floating
// point number.
func uintToFixed(n uint32) float64 {
	return float64(int32(n)) / 256.0
}
