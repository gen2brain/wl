package wire

import (
	"fmt"
	"net"
)

// displayListener contains functions for user code to provide to its own
// DisplayListener type to handle wl_display events.
type displayListener[T IsWrapper[U], U Type] struct {
	Error    func(T, *Object, uint32, *string) error
	DeleteId func(T, uint32) error
}

// displayError is the builtin handler for the wl_display.error event.
func displayError[T IsWrapper[U], U Type](self T, o *Object, code uint32, msg *string) error {
	var errStr, msgStr string
	if o.iface.ErrorStr != nil {
		errStr = o.iface.ErrorStr(code)
	} else {
		errStr = fmt.Sprintf("%d", code)
	}
	if msg != nil {
		msgStr = *msg
	}

	return fmt.Errorf(
		"%s#%d: error %s: %s\n",
		o.iface.Name, o.id, errStr, msgStr,
	)
}

// displayDeleteId is the builtin handler for the wl_display.delete_id event.
func displayDeleteId[T IsWrapper[U], U Type](self T, id uint32) error {
	c := Unwrap(self).conn

	o := c.obj.Get(id)
	if o == nil {
		return fmt.Errorf(
			"received wl_display.delete_id for invalid object %d",
			id,
		)
	}

	if o.g.Inert() {
		_ = c.obj.Delete(id)
	} else {
		o.g.MarkIdDeleted()
	}

	return nil
}

// MakeDisplay creates a new [Conn] and a display object belonging to it, and
// returns the display object along with functions for handling builtin display
// events.
func MakeDisplay[T IsWrapper[U], U Type](unix *net.UnixConn) (T, displayListener[T, U]) {
	var v U
	iface := v.Interface()

	c := newConn(unix)
	o := c.addDynamic(iface, 1, 0)
	if o.id != 1 {
		panic("failed to add display")
	}
	return wrapUnchecked[T](o), displayListener[T, U]{
		Error:    displayError[T],
		DeleteId: displayDeleteId[T],
	}
}
