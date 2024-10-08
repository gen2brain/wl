package wl

import (
	"fmt"
	"unsafe"
)

// DispatchFunc is the function pointer type used for dispatching events on
// Wayland protocol objects.
type DispatchFunc func(Object, Message) error

// ErrorStrFunc is the function pointer used to turn an error code for the
// given protocol interface into a string.
type ErrorStrFunc func(uint32) string

// Interface contains the description of a single Wayland protocol interface.
type Interface struct {
	NumFd    []int          // Number of file descriptors per opcode
	Dispatch []DispatchFunc // Event unmarshallers / dispatchers
	ErrorStr ErrorStrFunc   // Error code stringer function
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

// fidx represents an index into the free list, or the lack of one. fidx ensures
// that the zero value means "no index".
//
// If fidx contains an array index, data will be equal to idx + 1.
type fidx struct {
	data uint32
}

// halfmap contains all of the necessary data to maintain an object map for one
// ID range (either client or server).
type halfmap struct {
	data  []*objdata // Object data entries
	free  fidx       // Free list index, if any
	start uint32     // Starting ID for this halfmap
}

// idmap contains a mapping of IDs to Wayland objects for a single Wayland
// connection.
type idmap struct {
	client, server halfmap // Map halves
}

// objdata contains the internal data for a Wayland protocol object. It also
// serves as an intrusive freelist for halfmap.
type objdata struct {
	dpy      *Display // Owning display
	listener any      // User-provided data

	iface   *Interface // Object interface description
	id      uint32     // Object ID
	version uint32     // Object version

	flags objflags // Object flags
	free  fidx     // Intrusive freelist index. Used by halfmap
}

// objflags contains miscellaneous state for a Wayland protocol object, such as
// whether or not it is inert.
type objflags uint32

const (
	idClientStart uint32 = 0x00000001
	idClientEnd   uint32 = 0xFEFFFFFF
	idServerStart uint32 = 0xFF000000
	idServerEnd   uint32 = 0xFFFFFFFF
	idNull        uint32 = 0x00000000 // Null object ID
	idDisplay     uint32 = 0x00000001 // Display object ID

	flagFree  objflags = (1 << 30) // Free list flag
	flagInert objflags = (1 << 31) // Inert object flag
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

// newIdmap creates a new empty idmap.
func newIdmap() idmap {
	return idmap{
		client: halfmap{start: idClientStart},
		server: halfmap{start: idServerStart},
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
		o.dpy.id.Remove(o.objdata)
	} else {
		// Client-created objects must be marked inert, since the ID cannot be
		// reused until the server acknowledges their deletion.
		o.dpy.id.MakeInert(o.objdata)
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
func (o Object) MakeChild(id uint32, iface *Interface) (Object, error) {
	if iface == nil {
		panic("MakeChild called with nil interface description")
	}

	data := &objdata{
		dpy:     o.dpy,
		version: o.version,
		iface:   iface,
	}

	if id == 0 {
		return Object{data}, o.dpy.id.InsertAuto(data)
	} else {
		return Object{data}, o.dpy.id.InsertAt(data, id)
	}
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

// get converts the value stored within f to an array index if it exists.
func (f *fidx) get() (uint32, bool) {
	return f.data - 1, f.data != 0
}

// set sets the value of f to be equal to the given array index.
func (f *fidx) set(idx uint32) {
	f.data = idx + 1
}

// Get attempts to retrieve object data for an object with the given ID from the
// idmap. The returned objdata, if any, may be for an inert object.
func (m *idmap) Get(id uint32) *objdata {
	if id == idNull {
		return nil
	}

	half, hid := m.target(id)
	if uint32(len(half.data)) <= hid {
		return nil
	}

	data := half.data[hid]
	if !data.flags.IsFree() {
		return data
	} else {
		return nil
	}
}

// InsertAt attempts to insert a new object with the given data and ID into the
// idmap.
func (m *idmap) InsertAt(data *objdata, id uint32) error {
	if data == nil {
		panic(errNullData)
	}

	half, hid := m.target(id)
	halfLen := uint32(len(half.data))

	if halfLen == hid {
		// Append to the end of the object ID map.
		half.data = append(half.data, data)
	} else if hid < halfLen {
		if !half.data[hid].flags.IsFree() {
			return fmt.Errorf("%w: id=%d, hid=%d", errInsertOverwrite, id, hid)
		}

		// Update the freelist's starting index and replace the freelist objdata
		// entry.
		half.free = half.data[hid].free
		half.data[hid] = data
	} else {
		// If the given object ID does not respect the dense packing
		// requirement, the insertion attempt must not succeed.
		return fmt.Errorf("%w: id=%d, hid=%d", errIdPack, id, hid)
	}

	return nil
}

// InsertAuto attempts to insert a new object with the given data into any
// available client slot in the idmap. The id field of data will be modified to
// reflect its automatically assigned object ID.
func (m *idmap) InsertAuto(data *objdata) error {
	if data == nil {
		panic(errNullData)
	}

	half := &m.client
	halfLen := uint32(len(half.data))

	// No free objdata entries. Append to the end of the object ID map.
	free, ok := half.free.get()
	if !ok {
		// If there are no free objdata entries and all client object IDs have
		// been exhausted, there is not much we can do.
		if halfLen == idClientEnd {
			return errNoClientIds
		}

		// This ID calculation is correct since the client ID range starts at 1.
		half.data = append(half.data, data)
		data.id = uint32(len(half.data))
		return nil
	}

	// Ensure the freelist index is correct.
	if !half.data[free].flags.IsFree() {
		panic("freelist index points to live object")
	}

	// Update the freelist's starting index and replace the freelist objdata
	// entry.
	half.free = half.data[free].free
	half.data[free] = data
	data.id = free + idClientStart

	return nil
}

// MakeInert marks the given objdata as inert, meaning that it has been deleted
// client-side but the server has not yet acknowledged its deletion.
func (m *idmap) MakeInert(data *objdata) error {
	if data == nil {
		panic(errNullData)
	}

	entry := m.Get(data.id)
	if entry == nil {
		return fmt.Errorf("%w: id=%d", errNoObject, data.id)
	} else if entry != data {
		return fmt.Errorf("%w: entry=%p, data=%p", errMismatch, entry, data)
	}

	data.flags.SetInert()
	return nil
}

// Remove removes the provided object data from m, marking its entry as free.
func (m *idmap) Remove(data *objdata) error {
	if data == nil {
		panic(errNullData)
	}

	entry := m.Get(data.id)
	if entry == nil {
		return fmt.Errorf("%w: id=%d", errNoObject, data.id)
	} else if entry != data {
		return fmt.Errorf("%w: entry=%p, data=%p", errMismatch, entry, data)
	}

	// Turn the object data into a freelist entry and update the appropriate
	// halfmap's freelist index.
	//
	// Reallocate the object data so that other pointers do not reference the
	// freelist entry.
	half, hid := m.target(data.id)
	half.data[hid] = &objdata{free: half.free, flags: flagFree}
	half.free.set(hid)

	return nil
}

// target returns the halfmap which contains the given object ID, as well as
// the index of that object ID in the halfmap.
//
// target panics if id is equal to [idNull].
func (m *idmap) target(id uint32) (*halfmap, uint32) {
	if id == idNull {
		panic("cannot target null id")
	}

	if id >= idClientStart && id <= idClientEnd {
		return &m.client, id - idClientStart
	} else {
		return &m.server, id - idServerStart
	}
}

// IsFree returns whether or not o has the freelist entry bit set.
func (o *objflags) IsFree() bool {
	return (*o & flagFree) != 0
}

// IsInert returns whether or not o has the inert bit set.
func (o *objflags) IsInert() bool {
	return (*o & flagInert) != 0
}

// SetFree sets the freelist bit in o to true.
func (o *objflags) SetFree() {
	*o |= flagFree
}

// SetInert sets the inert bit in o to true.
func (o *objflags) SetInert() {
	*o |= flagInert
}
