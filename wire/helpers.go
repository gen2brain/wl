package wire

import (
	"fmt"
	"strconv"
	"strings"
)

// Wrapper provides a typed wrapper around raw object data. A Wrapper of one
// type cannot be casted into a wrapper of another type.
type Wrapper[T Type] struct {
	// Marker field to prevent different types of Wrappers from being casted
	// into one another.
	_ [0]*T

	// Object data.
	raw *Object
}

// Type provides information about a single Wayland interface.
type Type interface {
	// Interface returns the definition for a Wayland protocol interface.
	//
	// The returned value must not be modified.
	Interface() *Interface
}

// IsWrapper is a constraint that permits any [Wrapper] type.
type IsWrapper[T Type] interface {
	~struct {
		_   [0]*T
		raw *Object
	}
}

// DebugEvent prints a log message describing the given args as an event
// received by o.
func DebugEvent(o *Object, discarded bool, name string, args ...any) {
	logMessage(o, "", discarded, name, args...)
}

// DebugRequest prints a log message describing the given args as a request
// sent by o.
func DebugRequest(o *Object, name string, args ...any) {
	logMessage(o, " -> ", false, name, args...)
}

// fmtEnumInt creates a formatted string representation of a signed Wayland
// enum with the given integer value.
func fmtEnumInt(typ string, val int32) string {
	b := strings.Builder{}
	b.Grow(len(typ) + 13) // name, 2 parentheses, 10 digits, sign

	b.WriteString(typ)
	b.WriteByte('(')
	b.WriteString(strconv.FormatInt(int64(val), 10))
	b.WriteByte(')')

	return b.String()
}

// FmtEnumIntArr creates a formatted string representation of a signed Wayland
// enum with the given integer value, using the provided data to look up the
// name.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func FmtEnumIntArr(typ string, s string, a []uint32, val int32) string {
	if val <= 0 || val >= int32(len(a)-1) {
		return fmtEnumInt(typ, val)
	}
	return s[a[val]:a[val+1]]
}

// FmtEnumIntMap creates a formatted string representation of a signed Wayland
// enum with the given integer value, using the provided map to look up the
// name.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func FmtEnumIntMap(typ string, m map[int32]string, val int32) string {
	if str, ok := m[val]; ok {
		return str
	}
	return fmtEnumInt(typ, val)
}

// FmtEnumUint creates a formatted string representation of an unsigned Wayland
// enum with the given integer value.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func FmtEnumUint(typ string, val uint32) string {
	b := strings.Builder{}
	b.Grow(len(typ) + 14) // name, 2 parentheses, 0x, 10 digits

	b.WriteString(typ)
	b.WriteString("(0x")
	b.WriteString(strconv.FormatUint(uint64(val), 16))
	b.WriteByte(')')

	return b.String()
}

// Lookup attempts to retrieve one or more objects from c that were passed as
// arguments in an event, using out as the backing storage for the resulting
// objects.
//
// Ideally, len(objects) == cap(out) to avoid any unnecessary reallocations.
//
// Lookup does not check for any request-specific properties (i.e. whether
// any nils are valid.)
func Lookup(c *Conn, objects []uint32, out []*Object) ([]*Object, error) {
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

// ReadNewId creates a new Wayland object as a child of p, reading the ID from m
// and using the given interface, and returns both the wrapped object and the
// raw object.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func ReadNewId[T IsWrapper[U], U Type](c *Conn, m Message, p *Object) (T, *Object) {
	var v U
	iface := v.Interface()

	id := m.ReadUint()
	o := c.addChild(p, iface, id)
	return wrapUnchecked[T](o), o
}

// NewIdChild creates a new Wayland object with the given interface as a child
// of o, writes the appropriate arguments to the provided [Builder], and returns
// the new object.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func NewIdChild[T IsWrapper[U], U Type](c *Conn, b *Builder, p *Object) T {
	var v U
	iface := v.Interface()

	o := c.addChild(p, iface, 0)
	b.WriteUint(o.id)
	return wrapUnchecked[T](o)
}

// NewIdDyn creates a new Wayland object with the given interface and version,
// writes the appropriate arguments to the provided [Builder], and returns the
// new object.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func NewIdDyn[T IsWrapper[U], U Type](c *Conn, b *Builder, version uint32) T {
	var v U
	iface := v.Interface()

	o := c.addDynamic(iface, version, 0)
	b.WriteString(&v.Interface().Name)
	b.WriteUint(version)
	b.WriteUint(o.id)
	return wrapUnchecked[T](o)
}

// Write extracts the finished message from the provided [Builder] and writes it
// to c.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func Write(c *Conn, o *Object, b Builder, op uint16, fd []int) {
	m, err := b.Message(o.id, op, fd)
	if err != nil {
		c.setErrFmt("marshal: %w", err)
		return
	}
	if err := c.write(m); err != nil {
		c.setErrFmt("write: %w", err)
	}
}

// Prologue returns some basic information needed by generated code for
// processing requests.
//
// This function exists to simplify generated code which would otherwise inline
// the contents of this function.
func Prologue[T IsWrapper[U], U Type](obj T) (o *Object, c *Conn, b Builder, dbg bool) {
	o = Unwrap(obj)
	c = o.conn
	b.Start()
	dbg = o.conn.dbg

	return o, c, b, dbg
}

// Unwrap returns a pointer to the object data contained in obj.
func Unwrap[T IsWrapper[U], U Type](obj T) *Object {
	return Wrapper[U](obj).raw
}

// Wrap returns a typed wrapper for the object data contained in raw.
//
// If U.Interface() != raw.Interface(), then Wrap will panic.
func Wrap[T IsWrapper[U], U Type](raw *Object) T {
	var v U
	if v.Interface() != raw.iface {
		panic("attempted to wrap with wrong interface")
	}

	return wrapUnchecked[T](raw)
}

// wrapUnchecked returns a typed wrapper for the object data in raw without
// checking that raw's interface and the provided type match.
func wrapUnchecked[T IsWrapper[U], U Type](raw *Object) T {
	return T(Wrapper[U]{raw: raw})
}
