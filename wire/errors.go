package wire

import (
	"errors"
	"fmt"
)

// ConnErr records a fatal connection error.
type ConnErr struct {
	inner error
}

// DispatchErr records an error returned by a call to a [Dispatcher]. Instances
// of DispatchErr are wrapped in ConnErr, as they are still considered fatal.
type DispatchErr struct {
	inner error
}

var (
	// ErrIdInvalid means that an invalid object ID was given.
	ErrIdInvalid = errors.New("invalid object ID")

	// ErrIdPack means that an attempt was made to create an object with an ID
	// that did not respect ID packing requirements (i.e. ID > N+1, where N is
	// the previous greatest object ID.)
	ErrIdPack = errors.New("object ID does not respect packing requirements")

	// ErrIdUsed means that an attempt was made to create an object with an ID
	// that was already in use.
	ErrIdUsed = errors.New("object ID already in use")

	// ErrLongMsg means that a Wayland message exceeded [MaxMessageSize] bytes.
	ErrLongMsg = errors.New("message exceeds maximum allowed length")

	// ErrObjectLimit means that too many objects have been created by the
	// client.
	ErrObjectLimit = errors.New("too many live objects")

	// ErrOpInvalid means that a message contained an invalid opcode.
	ErrOpInvalid = errors.New("invalid opcode")
)

// Error implements the error interface.
func (e *ConnErr) Error() string {
	return fmt.Sprintf("conn err: %s", e.inner.Error())
}

// Unwrap returns the inner error contained by e.
func (e *ConnErr) Unwrap() error {
	return e.inner
}

// Error implements the error interface.
func (e *DispatchErr) Error() string {
	return fmt.Sprintf("dispatch: %s", e.inner.Error())
}

// Unwrap returns the inner error contained by e.
func (e *DispatchErr) Unwrap() error {
	return e.inner
}
