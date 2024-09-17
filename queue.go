package wl

import (
	"encoding/binary"
	"errors"
)

// ring implements a basic growable ring buffer for arbitrary types.
type ring[T any] struct {
	data        []T // buffer
	read, write int // read/write pointers
	len         int // length of data
}

// queue implements a simple Wayland message queue which can be used for either
// reading events or writing requests.
type queue struct {
	data ring[byte]
	fd   ring[int]
}

// msgHdr contains a Wayland message header, which is 8 bytes in size. The first
// word (4 bytes) contains the object ID, and the last word contains the size
// of the message and the opcode.
type msgHdr [msgHdrSize]byte

const (
	// msgHdrSize is the size of a Wayland message header in bytes.
	msgHdrSize = 8

	// ringSize is the default capacity of a new ring buffer.
	ringSize = 128
)

// newRing creates a new ring buffer of the given type.
func newRing[T any]() ring[T] {
	return ring[T]{data: make([]T, ringSize)}
}

// newQueue creates a new empty queue.
func newQueue() queue {
	return queue{
		data: newRing[byte](),
		fd:   newRing[int](),
	}
}

// Id returns the ID of the object that this message is addressed to.
func (h msgHdr) Id() uint32 {
	return binary.NativeEndian.Uint32(h[:])
}

// Op returns the opcode of the message.
func (h msgHdr) Op() uint16 {
	upper := binary.NativeEndian.Uint32(h[4:])
	return uint16(upper & 0xFFFF)
}

// Size returns the total size of the message in bytes, including the 8-byte
// header.
func (h msgHdr) Size() uint16 {
	upper := binary.NativeEndian.Uint32(h[4:])
	return uint16(upper >> 16)
}

// AdvanceRead advances the ring buffer's read pointer by the given amount.
func (r *ring[T]) AdvanceRead(n int) {
	r.read = (r.read + n) % len(r.data)
	r.len -= n
}

// Peek attempts to fill the provided buffer with data from the start of the
// ring buffer without advancing the read pointer. The amount of data read into
// `p` will be returned.
func (r *ring[T]) Peek(p []T) int {
	// The read may cross the end of the backing slice, necessitating two
	// separate copies.
	toCopy := min(r.len, len(p))
	readSpace := len(r.data) - r.read
	n := min(readSpace, toCopy)
	copy(p, r.data[r.read:r.read+n])
	copy(p[n:], r.data) // No-op if n == len(p), only one copy

	return toCopy
}

// Write places the provided data at the end of the ring buffer, growing it as
// necessary.
func (r *ring[T]) Write(p []T) {
	// Check if there is sufficient space in the ring buffer to add the new
	// data.
	targetLen := len(p) + r.len
	if targetLen > len(r.data) {
		r.grow(targetLen * 2)
	}

	// The write may cross the end of the backing slice, necessitating two
	// separate copies.
	writeSpace := len(r.data) - r.write
	n := min(writeSpace, len(p))
	copy(r.data[r.write:r.write+n], p)
	copy(r.data, p[n:]) // No-op if n == len(p), only one copy

	r.advanceWrite(len(p))
}

// advanceWrite advances the ring buffer's write pointer by the given amount.
func (r *ring[T]) advanceWrite(n int) {
	r.write = (r.write + n) % len(r.data)
	r.len += n
}

// grow expands the ring buffer to the given capacity. The given new capacity is
// assumed to be at least as large as the current ring buffer capacity.
func (r *ring[T]) grow(cap int) {
	data := make([]T, cap)
	n := r.Peek(data)
	if n != r.len {
		panic("failed to read into new buffer")
	}

	r.data = data
	r.read = 0
	r.write = r.len
}

// NextMessage attempts to retrieve the next Wayland message from the queue.
// If there is an insufficient number of file descriptors or data, an error will
// be returned.
//
// If there is no message header at the start of the queue, NextMessage will
// panic.
func (q *queue) NextMessage(numFd int) ([]byte, []int, error) {
	hdr, ok := q.PeekHeader()
	if !ok {
		panic("no header in queue")
	}

	buf := make([]byte, hdr.Size())
	fd := make([]int, numFd)

	if n := q.data.Peek(buf); n != len(buf) {
		return nil, nil, errors.New("not enough data queued")
	}
	if n := q.fd.Peek(fd); n != len(fd) {
		return nil, nil, errors.New("not enough fds queued")
	}

	q.data.AdvanceRead(len(buf))
	q.fd.AdvanceRead(len(fd))

	return buf, fd, nil
}

// PeekHeader attempts to retrieve the next Wayland message header from the
// queue. The queue will not be modified regardless of whether or not a header
// is available.
func (q *queue) PeekHeader() (msgHdr, bool) {
	if q.data.len < msgHdrSize {
		return msgHdr{}, false
	}

	var h msgHdr
	n := q.data.Peek(h[:])
	if n != msgHdrSize {
		panic("failed to read into msgHdr")
	}

	return h, true
}

// Read attempts to fill the buffer `p` with as much data as it can, reading
// until either the end of the queue is reached or `p` is full. The number of
// bytes read into `p` will be returned.
func (q *queue) Read(p []byte) int {
	n := q.data.Peek(p)
	q.data.AdvanceRead(n)
	return n
}

// ReadFd attempts to fill the buffer `p` with as many file descriptors as it
// can, reading until either the end of the file descriptor queue is reached or
// `p` is full. The number of file descriptors read into `p` will be returned.
func (q *queue) ReadFd(p []int) int {
	n := q.fd.Peek(p)
	q.fd.AdvanceRead(n)
	return n
}

// Write adds additional bytes to the end of the queue.
func (q *queue) Write(p []byte) {
	q.data.Write(p)
}

// WriteFd adds additional file descriptors to the end of the queue.
func (q *queue) WriteFd(p []int) {
	q.fd.Write(p)
}
