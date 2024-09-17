package wl

import "fmt"

// Interface contains the description of a single Wayland protocol interface.
type Interface struct {
	Dispatch dispatchFunc // Event dispatcher function
	NumFd    numFdFunc    // File descriptor count function
	ErrorStr errorStrFunc // Error code stringer function
	Name     string       // Name, as it appears in the protocol XML
}

// Object is the base of every Wayland protocol object.
type Object struct {
	dpy     *Display // Owning display
	id      uint32   // Object ID, should only be modified by objmap
	version uint32   // Object version
	inert   bool     // Whether the object is inert (waiting for deletion)

	// listener is an object (of unknown type) which is connected to the
	// Object by the user.
	listener any

	// Interface description for the object.
	iface *Interface
}

// objmap contains a mapping of all available Wayland objects on a connection to
// their IDs. ID allocation is performed in a manner compliant with the Wayland
// specification, such that the ID `N` will not be used before `N-1`.
type objmap struct {
	client    map[uint32]Object // Client-created objects
	server    map[uint32]Object // Server-created objects
	clientMax uint32            // Maximum ID in use for client-created objects
}

// dispatchFunc is the function pointer type used for dispatching events on
// Wayland protocol objects.
type dispatchFunc func(Object, uint16, []byte, []int) error

// errorStrFunc is the function pointer used to turn an error code for the
// given protocol interface into a string.
type errorStrFunc func(uint32) string

// numFdFunc is the function pointer type used to determine how many file
// descriptors are needed to process an event on a Wayland protocol object.
type numFdFunc func(uint16) (int, error)

// Null represents a null Wayland object.
var Null = Object{}

// ID mapping ranges
const (
	idClientStart uint32 = 0x00000001
	idClientEnd   uint32 = 0xFEFFFFFF
	idServerStart uint32 = 0xFF000000
	idServerEnd   uint32 = 0xFFFFFFFF
	idNull        uint32 = 0x00000000
	idDisplay     uint32 = 0x00000001
)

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
func (o *Object) Destroy() {
	*o = o.dpy.obj.MakeInert(*o)
}

// Enqueue writes the given request into the message queue of the Object's
// owning Display.
//
// Note: Enqueue should only be called by auto-generated code. It is not
// intended for general use.
func (o *Object) Enqueue(msg []byte, fd []int) {
	o.dpy.write(msg, fd)
}

// GetDisplay returns the Display that this Object belongs to.
func (o *Object) GetDisplay() *Display {
	return o.dpy
}

// GetId returns the ID of the Object.
func (o *Object) GetId() uint32 {
	return o.id
}

// GetListener returns the listener object of unknown type (if any) associated
// with this Object.
func (o *Object) GetListener() any {
	return o.listener
}

// MakeChild creates a child object (i.e. one with the same version but a new ID
// and interface.)
//
// If an ID of 0 is provided, a new ID will be automatically assigned.
//
// Note: MakeChild should only be called by auto-generated code. It is not
// intended for general use.
func (o *Object) MakeChild(id uint32, iface *Interface) Object {
	if iface == nil {
		panic("MakeChild called with nil implementation")
	}

	obj := Object{
		dpy:     o.dpy,
		version: o.version,
		iface:   iface,
	}

	if id == 0 {
		obj, _ := o.dpy.obj.InsertAuto(obj)
		return obj
	} else {
		obj := o.dpy.obj.InsertAt(obj, id)
		return obj
	}
}

// SetListener attempts to attach additional state of an unknown type to the
// Object. Overwriting a non-nil value from a previous call to SetListener is
// illegal and will result in a panic.
//
// Note: SetListener should only be called by auto-generated code. It is not
// intended for general use.
func (o *Object) SetListener(listener any) {
	if o.listener != nil {
		panic("cannot overwrite listener object")
	}

	*o = o.dpy.obj.SetListener(*o, listener)
}

// Delete removes the provided Object from the objmap. If the provided Object
// does not exist, Delete will panic.
func (m *objmap) Delete(obj Object) {
	target := m.targetMap(obj.id)
	mapObj, ok := target[obj.id]
	if !ok {
		panic(fmt.Sprintf("cannot find object %d", obj.id))
	}
	if obj != mapObj {
		panic("object has been modified without updating map")
	}

	delete(target, obj.id)
}

// Get attempts to retrieve the object with the specified ID from the objmap. If
// an inert object exists with the given ID, it will not be returned and Get
// will behave as if it does not exist.
func (m *objmap) Get(id uint32) (Object, bool) {
	// targetMap will panic if given a null ID. Receiving null IDs is a common
	// case when parsing protocol messages, so handling those cases gracefully
	// here simplifies the generated code for reading and dispatching events.
	if id == idNull {
		return Null, true
	}

	target := m.targetMap(id)
	obj, ok := target[id]

	// Do not acknowledge the existence of inert objects.
	if obj.inert {
		return obj, false
	}
	return obj, ok
}

// InsertAt inserts the given Object into the specified location in the objmap.
// The modified object will be returned.
//
// If an object with the given ID already exists, InsertAt will panic. If the
// given object is invalid (i.e. equal to the zero value or without an
// implementation), InsertAt will panic.
func (m *objmap) InsertAt(obj Object, id uint32) Object {
	if obj == (Object{}) {
		panic("cannot insert zero value Object")
	}

	target := m.targetMap(id)
	if _, ok := target[id]; ok {
		panic("cannot overwrite existing object with InsertAt")
	}
	obj.id = id
	target[id] = obj
	return obj
}

// InsertAuto inserts the given Object into the client-side object map,
// assigning it the first available ID from the client object ID range. The
// modified Object and used ID will be returned.
//
// If there are no available client IDs, InsertAuto will panic. If the given
// object is invalid (i.e. equal to the zero value or without an
// implementation), InsertAuto will panic.
func (m *objmap) InsertAuto(obj Object) (Object, uint32) {
	if obj == (Object{}) {
		panic("cannot insert zero value Object")
	}

	// Fast path: Client IDs are currently densely packed
	if len(m.client) == int(m.clientMax) {
		if m.clientMax == idClientEnd {
			panic("no available client object IDs")
		}

		m.clientMax += 1
		id := m.clientMax

		obj.id = id
		m.client[id] = obj
		return obj, id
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
		return obj, id
	}

	panic("no available client object IDs")
}

// MakeInert marks the given Object as "inert" in the objmap, meaning that it
// has been deleted client-side but its deletion has not yet been acknowledged
// by the server.
//
// If the given object does not exist in the map, MakeInert will panic.
func (m *objmap) MakeInert(obj Object) Object {
	target := m.targetMap(obj.id)
	mapObj, ok := target[obj.id]
	if !ok {
		panic(fmt.Sprintf("cannot find object %d", obj.id))
	}
	if obj != mapObj {
		panic("object has been modified without updating map")
	}

	obj.inert = true
	target[obj.id] = obj
	return obj
}

// SetListener updates the listener for the given Object in the object map.
// Overwriting a non-nil value from a previous call to SetListener is illegal
// and will result in a panic.
func (m *objmap) SetListener(obj Object, listener any) Object {
	target := m.targetMap(obj.id)
	mapObj, ok := target[obj.id]
	if !ok {
		panic(fmt.Sprintf("cannot find object %d", obj.id))
	}
	if obj != mapObj {
		panic("object has been modified without updating map")
	}

	obj.listener = listener
	target[obj.id] = obj
	return obj
}

// targetMap returns the correct Go map object for the given object ID. If
// [idNull] is given, targetMap will panic.
func (m *objmap) targetMap(id uint32) map[uint32]Object {
	if id == idNull {
		panic("cannot interact with null object")
	}

	if id >= idClientStart && id <= idClientEnd {
		return m.client
	} else if id >= idServerStart && id <= idServerEnd {
		return m.server
	} else {
		panic("unreachable")
	}
}
