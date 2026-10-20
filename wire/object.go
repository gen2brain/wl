package wire

// Object contains all of the data for a Wayland protocol object.
type Object struct {
	conn    *Conn      // Owning connection
	iface   *Interface // Interface description
	disp    Dispatcher // Interface-specific dispatcher, from generated code
	version uint32     // Object version
	id      uint32     // Object ID

	// Generation index. This is incremented for each [Object] created by a
	// single [Conn] and can be used for sanity checks.
	//
	// This field is also used to store flags for each object and is the only
	// field which can be modified after an object is created.
	//
	// TODO: Add generation index into Wrapper, use []Object for objmap
	g gflags
}

// Interface contains information about a single Wayland interface.
type Interface struct {
	// Name contains the name of the Interface as it is used in the wire format.
	Name string

	// Dispatcher may contain a default [Dispatcher] implementation for the
	// Interface. If the Interface has events, this must be non-nil.
	Dispatcher Dispatcher

	// ErrorStr may contain a function for transforming error codes associated
	// with the Interface into their string representations.
	ErrorStr ErrorStrFunc

	// NumFd contains the number of file descriptors associated with each
	// incoming message.
	NumFd []int
}

// ErrorStrFunc is used for transforming error codes into their string
// representations.
type ErrorStrFunc func(uint32) string

// NewId is equivalent to [Object]. It is only used to signify a difference
// between object and new_id arguments when writing debug log messages.
type NewId Object

// Dispatcher is the interface that wraps the Dispatch method, allowing for
// Wayland objects to handle incoming messages.
type Dispatcher interface {
	Dispatch(*Object, Message, bool) error
}

// gflags stores an object's generation index and its flags.
//
// The generation index can be used for sanity checking and is unique for each
// [Object] created by a [Conn] (so long as no more than 2^56 objects are made.)
//
// # Flags
//
// The inert flag indicates that an [Object] has been destroyed by the client.
// An inert [Object] cannot be fully destroyed (i.e. removed from its [objmap])
// until the server acknowledges its deletion with a delete_id event, or else
// previously sent events cannot be properly handled.
//
// The ID deleted flag indicates that an [Object] has been destroyed by the
// server (i.e. a delete_id event has been received). An [Object] whose ID has
// been deleted will not be fully destroyed (i.e. removed from its [objmap])
// until the client calls a destructor method on it.
//
// Any partially deleted object (i.e. one which is either inert or had its ID
// deleted by the server) is treated as "destroyed." It is illegal to perform
// any request on a destroyed object, though it is legal to use them as
// arguments in requests made by other objects (they will be treated as null
// objects.)
type gflags uint64

// objmap contains a map of all Wayland objects belonging to a connection.
type objmap struct {
	client, server []*Object
	free           []uint32 // List of free indices in client
}

// Significant object IDs
const (
	IdNull        = 0
	IdDisplay     = 1
	IdClientStart = IdNull     // Start of client object ID range
	IdClientEnd   = 0xfeffffff // End of client object ID range
	IdServerStart = 0xff000000 // Start of server object ID range
	IdServerEnd   = 0xffffffff // End of server object ID range

	// maxClientObjects is the maximum number of objects which can exist in the
	// client half of an [objmap].
	//
	// This limit is imposed by libwayland, which does not allow the last
	// 0x0fffff objects of the server object ID range to be used. The reasons
	// for this are not clear to me, but in practice any application hitting
	// this limit is probably buggy anyway.
	maxClientObjects = 0xf00000
)

// Flags and masks for [gflags]
const (
	maskGen       = 0x0fffffffffffffff
	flagInert     = 0x1000000000000000
	flagIdDeleted = 0x2000000000000000
)

// Destroy makes o inert.
func (o *Object) Destroy() {
	if o.g.Inert() {
		panic("already destroyed object")
	}
	o.g.MarkInert()
}

// SetDispatcher sets the event dispatcher for o.
func (o *Object) SetDispatcher(disp Dispatcher) {
	o.disp = disp
}

// Conn returns the conn of o.
func (o *Object) Conn() *Conn {
	return o.conn
}

// Gen returns the generation index of o.
func (o *Object) Gen() uint64 {
	return o.g.Gen()
}

// Id returns the id of o.
func (o *Object) Id() uint32 {
	return o.id
}

// Interface returns the interface of o.
func (o *Object) Interface() *Interface {
	return o.iface
}

// Version returns the version of o.
func (o *Object) Version() uint32 {
	return o.version
}

// Destroyed returns whether or not g has been destroyed (either by the client
// or the server.)
func (g *gflags) Destroyed() bool {
	return *g&(flagInert|flagIdDeleted) != 0
}

// IdDeleted returns whether or not g has the ID deleted flag set.
func (g *gflags) IdDeleted() bool {
	return *g&flagIdDeleted != 0
}

// Inert returns whether or not g has the inert flag set.
func (g *gflags) Inert() bool {
	return *g&flagInert != 0
}

// Gen returns the generation index of g.
func (g *gflags) Gen() uint64 {
	return uint64(*g & maskGen)
}

// MarkIdDeleted sets the ID deleted flag of g.
func (g *gflags) MarkIdDeleted() {
	*g |= flagIdDeleted
}

// MarkInert sets the inert flag of g.
func (g *gflags) MarkInert() {
	*g |= flagInert
}

// Delete attempts to delete an object with the given id.
func (m *objmap) Delete(id uint32) error {
	slot := m.slot(id)
	if slot == nil {
		return ErrIdInvalid
	}

	o := *slot
	if o == nil {
		return ErrIdInvalid
	}
	*slot = nil

	// If the deleted object was contained in m.client, add its ID (index) to
	// the freelist for future insertions.
	if id <= IdClientEnd {
		m.free = append(m.free, id-IdClientStart)
	}

	return nil
}

// Get attempts to look up an object with the given id. The returned object may
// have flags set (i.e. been deleted by the client or server).
func (m *objmap) Get(id uint32) *Object {
	slot := m.slot(id)
	if slot == nil {
		return nil
	} else {
		return *slot
	}
}

// InsertAt attempts to insert o into m, using the slot corresponding to o.id.
//
// o is always considered to be a server-created object. If o.id is not within
// the server object ID range, InsertAt will return an error.
func (m *objmap) InsertAt(o *Object) error {
	if o.id < IdServerStart {
		return ErrIdInvalid
	}

	idx := o.id - IdServerStart
	l := uint32(len(m.server))

	if idx > l {
		return ErrIdPack
	} else if idx == l {
		m.server = append(m.server, o)
	} else {
		if m.server[idx] != nil {
			return ErrIdUsed
		}
		m.server[idx] = o
	}

	return nil
}

// InsertNew attempts to insert o into any free slot in m. If successful, o.id
// will be updated to reflect its given object ID.
//
// o is always considered to be a client-created object, and thus given an ID
// from the client object ID range.
func (m *objmap) InsertNew(o *Object) error {
	l := len(m.free)

	if l > 0 {
		o.id = m.free[l-1]
		m.free = m.free[:l-1]

		if m.client[o.id] != nil {
			panic("objmap slot in freelist was occupied")
		}
		m.client[o.id] = o
		return nil
	}

	l = len(m.client)
	if l == maxClientObjects {
		return ErrObjectLimit
	}

	o.id = uint32(l)
	m.client = append(m.client, o)
	return nil
}

// slot returns a pointer to the slot for an object with id in m. If none
// exists, a nil pointer is returned. Thus, slot is not suitable for use in
// insertion operations.
func (m *objmap) slot(id uint32) **Object {
	if id >= IdServerStart {
		idx := id - IdServerStart
		if idx > uint32(len(m.server)) {
			return nil
		}
		return &m.server[idx]
	} else {
		idx := id - IdClientStart
		if idx > uint32(len(m.client)) {
			return nil
		}
		return &m.client[idx]
	}
}
