package wl

import "errors"

var (
	// ErrAlreadyClosed indicates that a Wayland display has already been closed
	// and no more operations can be performed with it.
	ErrAlreadyClosed = errors.New("already closed")

	// ErrInvalidObject indicates that a received Wayland message contained an
	// object argument referencing an object which did not exist.
	ErrInvalidObject = errors.New("invalid object")

	// ErrInvalidOpcode indicates that a received Wayland message contained an
	// invalid opcode which could not be dispatched.
	ErrInvalidOpcode = errors.New("invalid opcode")

	// ErrLongMessage indicates that a request was too long to be written into
	// a Wayland message buffer. This will never be returned from a function as
	// an error but will be instead thrown as a panic.
	ErrLongMessage = errors.New("message too long")

	// ErrShortMessage indicates that a received Wayland message was
	// unexpectedly truncated, dropping one or more arguments.
	ErrShortMessage = errors.New("truncated message")

	// ErrZeroLength indicates that a received Wayland message contained a
	// zero-length string (i.e. an illegal string with no null terminator.)
	ErrZeroLength = errors.New("zero-length string")
)
