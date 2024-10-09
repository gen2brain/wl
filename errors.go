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

	// ErrNonNullable indicates that a message with a non-nullable argument
	// contained a null value.
	ErrNonNullable = errors.New("null in non-nullable arg")

	// ErrShortMessage indicates that a received Wayland message was
	// unexpectedly truncated, dropping one or more arguments.
	ErrShortMessage = errors.New("truncated message")

	// errIdPack indicates that a call to [*idmap.InsertAt] provided an ID which
	// did not respect the Wayland protocol's requirements for ID packing.
	errIdPack = errors.New("id too large")

	// errInsertOverwrite indicates that an attempt to overwrite an existing
	// object when inserting a new one was made.
	errInsertOverwrite = errors.New("cannot overwrite object")

	// errMismatch indicates that an attempt to modify object data in an idmap
	// (i.e. by removing it) passed object data which did not match the map
	// entry.
	errMismatch = errors.New("mismatched object data")

	// errNoObject indicates that an attempt to lookup an object failed because
	// it did not exist.
	errNoObject = errors.New("no object found")

	// errNoSpace indicates that an attempt to insert an object into an
	// objmap failed because there were no available object IDs remaining.
	errNoSpace = errors.New("no available object IDs")

	// errNullData indicates that null object data was provided to an idmap.
	errNullData = errors.New("cannot use null object")

	// errWrongHalf indicates that an object map operation was attempted in an
	// invalid halfmap.
	errWrongHalf = errors.New("operation in wrong halfmap")
)
