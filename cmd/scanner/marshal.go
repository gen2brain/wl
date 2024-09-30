package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// marshaler generates efficient code for marshaling Wayland messages.
type marshaler struct {
	ctx    *ctx
	path   path
	iface  meta.Interface
	req    meta.Request
	opcode int

	numFds  int
	args    []string
	retType string
}

// maxMsgSize contains the maximum Wayland message size in bytes. libwayland
// does not accept messages greater than 4 kilobytes in length, so 4096 bytes
// is the functional limit (even though the protocol specification allows for
// up to 65535 bytes, since message length is stored as a uint16.)
const maxMsgSize = 4096

// Generate generates and writes unformatted Go source code to unmarshal the
// given Wayland protocol request.
//
// As of Go 1.23.0, the Go compiler takes quite a bit of coaxing to eliminate
// unnecessary bounds checks in the generated code. In particular, slices passed
// to [binary.NativeEndian.PutUint32] should always be of length 4.
func (m *marshaler) Generate() {
	for _, arg := range m.req.Args {
		if arg.Type == meta.TypeFd {
			m.numFds += 1
		}
	}

	m.calculateSignature()

	argIndices, ok := m.findIndices()
	if ok {
		m.generateConstLen(argIndices)
	} else {
		m.generateVarLen()
	}
}

// calculateSignature determines the argument list and return type of the given
// request and stores the results back into m.
//
// calculateSignature will terminate code generation if the given request has
// more than one new_id argument.
func (m *marshaler) calculateSignature() {
	for _, arg := range m.req.Args {
		argName := camelCase(fixKeyword(arg.Name))
		argType := argType(m.ctx, m.path.Arg(arg), m.iface, arg)

		// A new_id argument will be converted into a return. Multiple returns
		// are currently unsupported (and libwayland does not support them.)
		if arg.Type == meta.TypeNewId {
			if m.retType != "" {
				die(m.path, "request cannot have multiple new_id arguments")
			}
			m.retType = argType

			// If the new_id argument does not have an interface attached, it
			// implicitly adds two arguments to the list (the interface name
			// and version, which are string and uint32, respectively.)
			if arg.Interface == "" {
				m.args = append(m.args, fmt.Sprintf(
					"%s *%s",
					argName, m.ctx.wlIdent("Interface"),
				))
				m.args = append(m.args, fmt.Sprintf("%sVersion uint32", argName))
			}

			continue
		}

		m.args = append(m.args, fmt.Sprintf("%s %s", argName, argType))
	}
}

// findIndices iterates over the given request's arguments in order to determine
// how to index into the buffer containing the raw bytes of a Wayland request.
//
// If the given request contains any variable-length arguments (strings, arrays,
// new_ids without an interface), then findIndices will return an empty slice.
func (m *marshaler) findIndices() ([]int, bool) {
	// Do not find constant indices for the request arguments if there are
	// variable-length arguments.
	for _, arg := range m.req.Args {
		if arg.Type == meta.TypeArray || arg.Type == meta.TypeString {
			return nil, false
		}

		// new_id arguments without an interface implicitly add two additional
		// arguments (string and uint32) to specify the interface and version
		// the new object should have.
		if arg.Type == meta.TypeNewId && arg.Interface == "" {
			return nil, false
		}
	}

	// Determine the indices for each argument in the request.
	//
	//   - File descriptors are not present in the message data and are instead
	//     passed in Unix socket control messages.
	//   - Wayland message headers are 8 bytes, so the first 8 bytes should be
	//     skipped.
	indices := make([]int, 0, len(m.req.Args))
	n := 8
	for _, arg := range m.req.Args {
		if arg.Type == meta.TypeFd {
			indices = append(indices, -1)
			continue
		}

		indices = append(indices, n)
		n += 4
	}
	return indices, true
}

// generateConstLen generates code to marshal the given Wayland request with
// constant indices into the message buffer. generateConstLen may only be used
// if the message does not contain any variable-length arguments.
func (m *marshaler) generateConstLen(indices []int) {
	ifaceName := pascalCase(m.iface.Name)
	reqName := pascalCase(m.req.Name)

	// Write the method signature.
	m.ctx.Fmt(
		"func (_o *%[1]s) %[2]s(%[3]s) %[4]s {\n",
		ifaceName,
		reqName,
		strings.Join(m.args, ","),
		m.retType,
	)

	// Create the message buffers.
	sz := (len(m.req.Args)-m.numFds)*4 + 8
	m.ctx.Fmt(
		"var _b [%d]byte\n",
		sz,
	)
	m.ctx.Fmt(
		"var _f [%d]int\n\n",
		m.numFds,
	)

	// Write each argument into the message buffers.
	fd := 0
	for i, arg := range m.req.Args {
		switch arg.Type {
		case meta.TypeInt:
			m.writeInt(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeUint:
			m.writeUint(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeFixed:
			m.writeFixed(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeObject:
			m.writeObject(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeNewId:
			m.writeNewIdConst(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeFd:
			m.writeFd(arg, fd)
			fd += 1
		}
	}

	// Place the message into the Display's write queue and close the method
	// body.
	m.writeHeader(strconv.Itoa(sz))
	m.writeEnd(false)
}

// generateVarLen generates code to unmarshal the given Wayland request without
// using constant indices into the message buffer. generateVarLen should only be
// used if the message contains variable-length arguments, such as strings and
// arrays.
func (m *marshaler) generateVarLen() {
	// Constant indices. The variable length strategy maintains a read pointer
	// for the sake of keeping the code generation easy to understand.
	const (
		idxA = "_n"
		idxB = "_n+4"
	)

	ifaceName := pascalCase(m.iface.Name)
	reqName := pascalCase(m.req.Name)

	// Write the method signature.
	m.ctx.Fmt(
		"func (_o *%[1]s) %[2]s(%[3]s) %[4]s {\n",
		ifaceName,
		reqName,
		strings.Join(m.args, ","),
		m.retType,
	)

	// Create the message buffers. Performing bounds checks up front adds a lot
	// of additional complexity to what is going to be a relatively slow
	// function anyway. It is simpler to keep a pointer and perform a bounds
	// check fo reach individual argument.
	m.ctx.Fmt(
		"var _b [%d]byte\n",
		maxMsgSize,
	)
	m.ctx.Fmt(
		"var _f [%d]int\n\n",
		m.numFds,
	)
	m.ctx.String("_n := uint32(8)\n")

	// Write each argument into the message buffers.
	fd := 0
	for _, arg := range m.req.Args {
		switch arg.Type {
		case meta.TypeInt:
			m.ctx.Fmt(
				"if uint32(len(_b)) < _n + 4 { panic(%s) }\n",
				m.ctx.wlIdent("ErrLongMessage"),
			)
			m.writeInt(arg, idxA, idxB)
			m.ctx.String("_n += 4\n")
		case meta.TypeUint:
			m.ctx.Fmt(
				"if uint32(len(_b)) < _n + 4 { panic(%s) }\n",
				m.ctx.wlIdent("ErrLongMessage"),
			)
			m.writeUint(arg, idxA, idxB)
			m.ctx.String("_n += 4\n")
		case meta.TypeFixed:
			m.ctx.Fmt(
				"if uint32(len(_b)) < _n + 4 { panic(%s) }\n",
				m.ctx.wlIdent("ErrLongMessage"),
			)
			m.writeFixed(arg, idxA, idxB)
			m.ctx.String("_n += 4\n")
		case meta.TypeString:
			// writeString inserts its own bounds check.
			m.writeString(arg)
		case meta.TypeObject:
			m.ctx.Fmt(
				"if uint32(len(_b)) < _n + 4 { panic(%s) }\n",
				m.ctx.wlIdent("ErrLongMessage"),
			)
			m.writeObject(arg, idxA, idxB)
			m.ctx.String("_n += 4\n")
		case meta.TypeNewId:
			if arg.Interface == "" {
				// writeNewIdDyn inserts its own bounds check.
				m.writeNewIdDyn(arg)
			} else {
				m.ctx.Fmt(
					"if uint32(len(_b)) < _n + 4 { panic(%s) }\n",
					m.ctx.wlIdent("ErrLongMessage"),
				)
				m.writeNewIdConst(arg, idxA, idxB)
				m.ctx.String("_n += 4\n")
			}
		case meta.TypeArray:
			// writeArray inserts its own bounds check.
			m.writeArray(arg)
		case meta.TypeFd:
			m.writeFd(arg, fd)
			fd += 1
		}
	}

	// Place the message into the Display's write queue and close the method
	// body.
	m.writeHeader("_n")
	m.writeEnd(true)
}

// writeInt generates code to write the given `int` argument into a Wayland
// message buffer.
func (m *marshaler) writeInt(arg meta.Arg, idxA, idxB string) {
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[%[1]s:%[2]s], uint32(%[3]s))\n",
		idxA,
		idxB,
		camelCase(fixKeyword(arg.Name)),
	)
}

// writeUint generates code to write the given `unt` argument into a Wayland
// message buffer.
func (m *marshaler) writeUint(arg meta.Arg, idxA, idxB string) {
	// If the argument is of an enum type, then it must be explicitly casted to
	// uint32.
	if arg.Enum == "" {
		m.ctx.Fmt(
			"binary.NativeEndian.PutUint32(_b[%[1]s:%[2]s], %[3]s)\n",
			idxA,
			idxB,
			camelCase(fixKeyword(arg.Name)),
		)
	} else {
		m.ctx.Fmt(
			"binary.NativeEndian.PutUint32(_b[%[1]s:%[2]s], uint32(%[3]s))\n",
			idxA,
			idxB,
			camelCase(fixKeyword(arg.Name)),
		)
	}
}

// writeFixed generates code to write the given `fixed` argument into a Wayland
// message buffer.
func (m *marshaler) writeFixed(arg meta.Arg, idxA, idxB string) {
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[%[1]s:%[2]s], math.Float32bits(float32(%[3]s * 256.0)))\n",
		idxA,
		idxB,
		camelCase(fixKeyword(arg.Name)),
	)
}

// writeString generates code to write the given `string` argument into a
// Wayland message buffer.
//
// The generated code assumes that there is a write pointer into the buffer
// called `n`.
func (m *marshaler) writeString(arg meta.Arg) {
	if arg.Nullable {
		m.ctx.Fmt(
			`if len(%[1]s) == 0 {
                binary.NativeEndian.PutUint32(_b[_n:_n+4], 0)
            } else {
            `,
			camelCase(fixKeyword(arg.Name)),
		)
	}

	m.ctx.Fmt(
		"%[1]s_lr := uint32(len(%[1]s) + 4) & ^uint32(0x3)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"if uint32(len(_b)) < _n + 4 + %[1]s_lr { panic(%[2]s) }\n",
		camelCase(fixKeyword(arg.Name)),
		m.ctx.wlIdent("ErrLongMessage"),
	)
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[_n:_n+4], uint32(len(%[1]s) + 1))\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"copy(_b[_n+4:], %[1]s)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"_n += 4 + %[1]s_lr\n",
		camelCase(fixKeyword(arg.Name)),
	)

	if arg.Nullable {
		m.ctx.String("}\n")
	}
}

// writeObject generates code to write the given `object` argument into a
// Wayland message buffer.
func (m *marshaler) writeObject(arg meta.Arg, idxA, idxB string) {
	if !arg.Nullable {
		m.ctx.Fmt(
			"if (*%[1]s)(&%[2]s).GetId() == 0 { panic(%[3]s) }\n",
			m.ctx.wlIdent("Object"),
			camelCase(fixKeyword(arg.Name)),
			m.ctx.wlIdent("ErrNonNullable"),
		)
	}

	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[%[1]s:%[2]s], (*%[3]s)(&%[4]s).GetId())\n",
		idxA,
		idxB,
		m.ctx.wlIdent("Object"),
		camelCase(fixKeyword(arg.Name)),
	)
}

// writeNewIdConst generates code to write the given `new_id` argument into a
// Wayland message buffer. The given argument must have an interface attached.
func (m *marshaler) writeNewIdConst(arg meta.Arg, idxA, idxB string) {
	m.ctx.Fmt(
		"%[1]s_obj := (*%[2]s)(_o).MakeChild(0, &%[3]sInterface)\n",
		camelCase(fixKeyword(arg.Name)),
		m.ctx.wlIdent("Object"),
		m.ctx.ident(m.path.Arg(arg), arg.Interface),
	)
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[%[1]s:%[2]s], %[3]s_obj.GetId())\n",
		idxA,
		idxB,
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"_r := %[1]s(%[2]s_obj)\n",
		m.ctx.ident(m.path.Arg(arg), arg.Interface),
		camelCase(fixKeyword(arg.Name)),
	)
}

// writeNewIdDyn generates code to write the given `new_id` argument into a
// Wayland message buffer. The given argument must not have an interface
// attached.
//
// The generated code assumes that there is a write pointer into the buffer
// called `n`.
func (m *marshaler) writeNewIdDyn(arg meta.Arg) {
	// new_id arguments without an interface expand to three arguments:
	//
	//   - name     string
	//   - version  uint32
	//   - id       new_id
	//
	// TODO: Make other functions more reuseable (i.e. accept a name, not an
	// argument) so that writeNewIdDyn does not have to duplicate their code.

	// Write the interface name.
	m.ctx.Fmt(
		"%[1]s_lr := uint32(len(%[1]s.Name) + 4) & ^uint32(0x3)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"if uint32(len(_b)) < _n + 12 + %[1]s_lr { panic(%[2]s) }\n",
		camelCase(fixKeyword(arg.Name)),
		m.ctx.wlIdent("ErrLongMessage"),
	)
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[_n:_n+4], uint32(len(%[1]s.Name) + 1))\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"copy(_b[_n+4:], %[1]s.Name)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"_n += 4 + %[1]s_lr\n",
		camelCase(fixKeyword(arg.Name)),
	)

	// Write the interface version.
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[_n:_n+4], %[1]sVersion)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.String("_n += 4\n")

	// Write the object ID and create the object.
	m.ctx.Fmt(
		"_r := (*%[2]s)(_o).GetDisplay().NewObject(0, %[1]s, %[1]sVersion)\n",
		camelCase(fixKeyword(arg.Name)),
		m.ctx.wlIdent("Object"),
	)
	m.ctx.String("binary.NativeEndian.PutUint32(_b[_n:_n+4], _r.GetId())\n")
	m.ctx.String("_n += 4\n")
}

// writeArray generates code to write the given `array` argument into a Wayland
// message buffer.
//
// The generated code assumes that there is a write pointer into the buffer
// called `n`.
func (m *marshaler) writeArray(arg meta.Arg) {
	m.ctx.Fmt(
		"%[1]s_lr := uint32(len(%[1]s) + 3) & ^uint32(0x3)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"if uint32(len(_b)) < _n + 4 + %[1]s_lr { panic(%[2]s) }\n",
		camelCase(fixKeyword(arg.Name)),
		m.ctx.wlIdent("ErrLongMessage"),
	)
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[_n:_n+4], len(%[1]s))\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"copy(_b[_n+4:], %[1]s)\n",
		camelCase(fixKeyword(arg.Name)),
	)
	m.ctx.Fmt(
		"_n += 4 + %[1]s_lr\n",
		camelCase(fixKeyword(arg.Name)),
	)
}

// writeFd generates code to write the given `fd` argument into a Wayland
// message buffer.
func (m *marshaler) writeFd(arg meta.Arg, idx int) {
	m.ctx.Fmt(
		"_f[%[1]d] = %[2]s\n",
		idx,
		camelCase(fixKeyword(arg.Name)),
	)
}

// writeEnd writes the end of a method body for a Wayland request marshaler. If
// the event is a destructor, then the calling object is destroyed.
func (m *marshaler) writeEnd(varlen bool) {
	if varlen {
		m.ctx.Fmt(
			"(*%[1]s)(_o).Enqueue(_b[:_n], _f[:])\n",
			m.ctx.wlIdent("Object"),
		)
	} else {
		m.ctx.Fmt(
			"(*%[1]s)(_o).Enqueue(_b[:], _f[:])\n",
			m.ctx.wlIdent("Object"),
		)
	}

	if m.req.Type == meta.ReqDestructor {
		m.ctx.Fmt(
			"(*%[1]s)(_o).Destroy()\n",
			m.ctx.wlIdent("Object"),
		)
	}
	if m.retType != "" {
		m.ctx.String("return _r\n")
	}
	m.ctx.String("}\n\n")
}

// writeHeader generates code to write the header for the given request into
// a Wayland message buffer.f
func (m *marshaler) writeHeader(size string) {
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[0:4], (*%[1]s)(_o).GetId())\n",
		m.ctx.wlIdent("Object"),
	)
	m.ctx.Fmt(
		"binary.NativeEndian.PutUint32(_b[4:8], (%s << 16) | %d)\n",
		size,
		m.opcode,
	)
}
