package wl

import (
	"encoding/binary"
	"slices"
	"testing"
)

// makeBytes creates a byte slice of the given size, where the value of each
// byte in the slice equals its index.
func makeBytes(n int) []byte {
	p := make([]byte, n)
	for i := range p {
		p[i] = byte(i)
	}

	return p
}

// makeUpperHdr returns the upper word of a Wayland message header with the
// given opcode and message size.
func makeUpperHdr(op uint16, sz uint16) uint32 {
	return (uint32(sz) << 16) | uint32(op)
}

// TestMsgHdr ensures that the msgHdr methods correctly parse Wayland message
// headers.
func TestMsgHdr(t *testing.T) {
	raw := [2]uint32{0x2, makeUpperHdr(1, 8)}
	var hdr msgHdr

	binary.NativeEndian.PutUint32(hdr[:], raw[0])
	binary.NativeEndian.PutUint32(hdr[4:], raw[1])

	if id := hdr.Id(); id != 2 {
		t.Fatalf("expected id = 2, got %d", id)
	}
	if sz := hdr.Size(); sz != 8 {
		t.Fatalf("expected size = 8, got %d", sz)
	}
	if op := hdr.Op(); op != 1 {
		t.Fatalf("expected op = 1, got %d", op)
	}
}

// TestRingCap ensures that new ring buffers have the correct starting capacity.
func TestRingCap(t *testing.T) {
	r := newRing[byte]()
	if len(r.data) != ringSize {
		t.Fatalf("expected new ring to have %d capacity, got %d", ringSize, len(r.data))
	}
}

// TestRing tests that the ring buffer behaves as expected when reading and
// writing with various buffer sizes.
func TestRing(t *testing.T) {
	// Write more than the full ring buffer capacity. Ensure that reading back
	// the buffer contents gives the same result.
	r := newRing[byte]()
	p := makeBytes(ringSize / 2)
	for i := 0; i < 4; i += 1 {
		r.Write(p)
	}
	for i := 0; i < 4; i += 1 {
		var buf [ringSize / 2]byte
		if n := r.Peek(buf[:]); n != len(buf) {
			t.Fatalf("expected to read %d bytes, got %d", len(buf), n)
		}
		r.AdvanceRead(len(buf))

		if !slices.Equal(buf[:], p) {
			t.Fatalf("got %v, expected %v", buf[:], p)
		}
	}

	// Write and read from the ring buffer to advance the read/write pointers
	// past the end of the backing slice.
	r = newRing[byte]()
	p = makeBytes(ringSize - 1)
	for i := 0; i < 4; i += 1 {
		r.Write(p)

		var buf [ringSize - 1]byte
		if n := r.Peek(buf[:]); n != len(buf) {
			t.Fatalf("expected to read %d bytes, got %d", len(buf), n)
		}
		r.AdvanceRead(len(buf))

		if !slices.Equal(buf[:], p) {
			t.Fatalf("got %v, expected %v", buf[:], p)
		}
	}
}
