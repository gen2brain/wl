package wl

import (
	"fmt"
	"unsafe"
)

// DispatchFunc is the function pointer type used for dispatching events on
// Wayland protocol objects.
type DispatchFunc func(Object, Message) error

// Interface contains the description of a single Wayland protocol interface.
type Interface struct {
	NumFd    []int          // Number of file descriptors per opcode
	Dispatch []DispatchFunc // Event unmarshallers / dispatchers
	ErrorStr errorStrFunc   // Error code stringer function
	Name     string         // Name, as it appears in the protocol XML
}

// Object is the base of every Wayland protocol object.
type Object struct {
	// Object data. This is hidden from the user so that Objects are
	// functionally immutable. Even if a user assigns one Object to another,
	// they cannot change the underlying object data in the object map.
	//
	// This also has some positive performance implications (e.g. cheaper
	// comparisons and fewer map writes.)
	*objdata
}

// objdata contains the internal data for a Wayland protocol object.
type objdata struct {
	dpy      *Display // Owning display
	listener any      // User-provided data

	iface   *Interface // Interface description for the object
	id      uint32     // Object ID, must only be modified by objmap
	version uint32     // Object version. MSB is used to store inertness
}

// objmap contains a mapping of all available Wayland objects on a connection to
// their IDs. ID allocation is performed in a manner compliant with the Wayland
// specification, such that the ID `N` will not be used before `N-1`.
type objmap struct {
	client    map[uint32]Object // Client-created objects
	server    map[uint32]Object // Server-created objects
	clientMax uint32            // Maximum ID in use for client-created objects
}

// errorStrFunc is the function pointer used to turn an error code for the
// given protocol interface into a string.
type errorStrFunc func(uint32) string

// ID mapping ranges
const (
	idClientStart uint32 = 0x00000001
	idClientEnd   uint32 = 0xFEFFFFFF
	idServerStart uint32 = 0xFF000000
	idServerEnd   uint32 = 0xFFFFFFFF
)

const (
	idNull    uint32 = 0x00000000 // Null object ID
	idDisplay uint32 = 0x00000001 // Display object ID
)

// Assert that [*objdata] and [Object] have equal memory layout (size and
// alignment are equal.) These checks are in place to ensure [IsNull] is safe.
var (
	_ [unsafe.Alignof((*objdata)(nil))]struct{} = [unsafe.Alignof(Object{})]struct{}{}
	_ [unsafe.Sizeof((*objdata)(nil))]struct{}  = [unsafe.Sizeof(Object{})]struct{}{}
)

// IsNull returns whether or not the given Wayland protocol object is null.
func IsNull[T ~struct{ *objdata }](obj T) bool {
	// This is cursed, but it needs to be done since Go does not allow access to
	// the objdata field of obj. This is safe as far as I can tell, since:
	//
	//   1. It is not possible for users to construct a type which will pass the
	//      type constraint check but which has a layout different from Object.
	//   2. Object (which is the only type that should be able to satisfy the
	//      type constraint) is equal in layout to *objdata.
	//
	// It would be possible to instead have cmd/scanner generate an IsNull
	// method for every interface, but I don't like the amount of duplication
	// that entails. SetListener at least provides a benefit (interface type
	// checking.)
	data := *(**objdata)(unsafe.Pointer(&obj))
	return data == nil
}

// newObjmap creates a new empty objmap.
func newObjmap() objmap {
	return objmap{
		client: make(map[uint32]Object),
		server: make(map[uint32]Object),
	}
}

// Destroy renders the Object inert and prepares to recycle its ID.
//
// Note: Destroy should only be called by auto-generated code. It is not
// intended for general use.
func (o Object) Destroy() {
	if o.id >= idServerStart && o.id <= idServerEnd {
		// Server-created objects can be deleted outright, since the server
		// will be notified of their deletion and decides when the ID can be
		// reused.
		o.dpy.obj.Delete(o)
	} else {
		// Client-created objects must be marked inert, since the ID cannot be
		// reused until the server acknowledges their deletion.
		o.dpy.obj.MakeInert(o)
	}
}

// Enqueue writes the given request into the message queue of the Object's
// owning Display.
//
// Note: Enqueue should only be called by auto-generated code. It is not
// intended for general use.
func (o Object) Enqueue(m Message) {
	o.dpy.write(m)
}

// GetDisplay returns the Display that this Object belongs to.
func (o Object) GetDisplay() *Display {
	return o.dpy
}

// GetId returns the ID of the Object.
func (o Object) GetId() uint32 {
	return o.id
}

// GetListener returns the listener object of unknown type (if any) associated
// with this Object.
func (o Object) GetListener() any {
	return o.listener
}

// MakeChild creates a child object (i.e. one with the same version but a new ID
// and interface.)
//
// If an ID of 0 is provided, a new ID will be automatically assigned.
//
// Note: MakeChild should only be called by auto-generated code. It is not
// intended for general use.
func (o Object) MakeChild(id uint32, iface *Interface) Object {
	if iface == nil {
		panic("MakeChild called with nil implementation")
	}

	obj := Object{
		objdata: &objdata{
			dpy:     o.dpy,
			version: o.version,
			iface:   iface,
		},
	}

	if id == 0 {
		o.dpy.obj.InsertAuto(obj)
	} else {
		o.dpy.obj.InsertAt(obj, id)
	}
	return obj
}

// SetListener attempts to attach additional state of an unknown type to the
// Object. Overwriting a non-nil value from a previous call to SetListener is
// illegal and will result in a panic.
//
// Note: SetListener should only be called by auto-generated code. It is not
// intended for general use.
func (o Object) SetListener(listener any) {
	if o.listener != nil {
		panic("cannot overwrite listener object")
	}

	o.listener = listener
}

// isInert returns whether or not o is inert.
func (o Object) isInert() bool {
	return (o.version & (1 << 31)) != 0
}

// setInert marks o as inert.
func (o Object) setInert() {
	o.version |= (1 << 31)
}

// Delete removes the provided Object from the objmap. If the provided Object
// does not exist, Delete will panic.
func (m *objmap) Delete(obj Object) {
	target := m.targetMap(obj.id)

	mapObj, ok := target[obj.id]
	if !ok {
		panic(fmt.Sprintf("cannot find object %d", obj.id))
	}
	if obj.objdata != mapObj.objdata {
		panic(errInequalObject)
	}

	delete(target, obj.id)
}

// Get attempts to retrieve the object with the specified ID from the objmap.
func (m *objmap) Get(id uint32) (Object, bool) {
	// targetMap will panic if given a null ID. Receiving null IDs is a common
	// case when parsing protocol messages, so handling those cases gracefully
	// here simplifies the generated code for reading and dispatching events.
	if id == idNull {
		return Object{}, true
	}

	target := m.targetMap(id)
	obj, ok := target[id]

	return obj, ok
}

// InsertAt inserts the given Object into the specified location in the objmap.
// The modified object will be returned.
//
// If an object with the given ID already exists, InsertAt will panic. If the
// given object is invalid (i.e. equal to the zero value or without an
// implementation), InsertAt will panic.
func (m *objmap) InsertAt(obj Object, id uint32) {
	if obj.objdata == nil {
		panic(errInsertNull)
	}

	target := m.targetMap(id)
	if _, ok := target[id]; ok {
		panic("cannot overwrite existing object with InsertAt")
	}

	obj.id = id
	target[id] = obj
}

// InsertAuto inserts the given Object into the client-side object map,
// assigning it the first available ID from the client object ID range. The
// modified Object and used ID will be returned.
//
// If there are no available client IDs, InsertAuto will panic. If the given
// object is invalid (i.e. equal to the zero value or without an
// implementation), InsertAuto will panic.
func (m *objmap) InsertAuto(obj Object) {
	if obj.objdata == nil {
		panic(errInsertNull)
	}

	// Fast path: Client IDs are currently densely packed
	if len(m.client) == int(m.clientMax) {
		if m.clientMax == idClientEnd {
			panic(errNoClientIds)
		}

		m.clientMax += 1
		id := m.clientMax

		obj.id = id
		m.client[id] = obj
		return
	}

	// Slow path: Client IDs are not currently densely packed
	// TODO: Use a data structure to more efficiently lookup which IDs are
	// unused.
	for id := idClientStart; id < idClientEnd; id += 1 {
		_, ok := m.client[id]
		if ok {
			continue
		}

		obj.id = id
		m.client[id] = obj
		return
	}

	panic(errNoClientIds)
}

// MakeInert marks the given Object as "inert" in the objmap, meaning that it
// has been deleted client-side but its deletion has not yet been acknowledged
// by the server.
//
// If the given object does not exist in the map, MakeInert will panic.
func (m *objmap) MakeInert(obj Object) {
	target := m.targetMap(obj.id)

	mapObj, ok := target[obj.id]
	if !ok {
		panic(fmt.Sprintf("cannot find object %d", obj.id))
	}
	if obj != mapObj {
		panic(errInequalObject)
	}

	obj.setInert()
}

// targetMap returns the correct Go map object for the given object ID. If
// [idNull] is given, targetMap will panic.
func (m *objmap) targetMap(id uint32) map[uint32]Object {
	if id == idNull {
		panic("targetMap(0) is illegal")
	}

	if id >= idClientStart && id <= idClientEnd {
		return m.client
	} else if id >= idServerStart && id <= idServerEnd {
		return m.server
	} else {
		panic("unreachable")
	}
}
