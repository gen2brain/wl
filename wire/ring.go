package wire

// ring contains a growable ring buffer.
type ring[T any] struct {
	buf  []T
	mask int
	r, w int
}

// Grow expands the capacity of b to be able to store at least n elements.
func (b *ring[T]) Grow(n int) {
	ncap := len(b.buf)
	for ncap < n {
		ncap *= 2
	}

	nbuf := make([]T, ncap)
	nmask := ncap - 1

	sz := b.w - b.r
	b.copy(nbuf, sz)

	b.buf = nbuf
	b.mask = nmask
	b.r = 0
	b.w = sz
}

// Idx computes the index into b's backing buffer for a read/write pointer equal
// to i.
func (b *ring[T]) Idx(i int) int {
	return i & b.mask
}

// Init initializes b for use with the given starting sz. sz must be a power of
// two.
func (b *ring[T]) Init(sz int) {
	b.buf = make([]T, sz)
	b.mask = sz - 1
	b.r = 0
	b.w = 0
}

// Cap returns the current capacity of b.
func (b *ring[T]) Cap() int {
	return len(b.buf)
}

// Len returns the current length of b.
func (b *ring[T]) Len() int {
	return b.w - b.r
}

// Peek attempts to fill p with the first n elements of b.
func (b *ring[T]) Peek(p []T) bool {
	avail := b.w - b.r
	if avail < len(p) {
		return false
	}

	b.copy(p, len(p))
	return true
}

// Read attempts to fill p with the first n elements of b, returning whether
// there was sufficient data available in r to fill p.
//
// If p is successfully filled, b's read pointer is advanced by len(p).
func (b *ring[T]) Read(p []T) bool {
	ok := b.Peek(p)
	if ok {
		b.r += len(p)
		if b.r > b.w {
			panic("cannot advance read pointer past write pointer")
		}
	}
	return ok
}

// Write appends the data in p to b.
func (b *ring[T]) Write(p []T) {
	need := (b.w - b.r) + len(p)
	if need > len(b.buf) {
		b.Grow(need)
	}

	lo, hi := b.Idx(b.w), b.Idx(b.w+len(p))
	if lo <= hi {
		copy(b.buf[lo:], p)
	} else {
		n := copy(b.buf[lo:], p)
		copy(b.buf[:hi], p[n:])
	}

	b.w += len(p)
}

// copy copies the first n elements of b into p. copy assumes that there are
// sufficient elements available in b and that len(p) >= n.
func (b *ring[T]) copy(p []T, n int) {
	lo, hi := b.Idx(b.r), b.Idx(b.r+n)
	if lo <= hi {
		copy(p, b.buf[lo:hi])
	} else {
		n := copy(p, b.buf[lo:])
		copy(p[n:], b.buf[:hi])
	}
}
