package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// unmarshaler generates efficient code for unmarshaling Wayland messages.
type unmarshaler struct {
	ctx   *ctx
	path  path
	iface meta.Interface
	event meta.Event

	numFds int
}

// Generate generates and writes unformatted Go source code to unmarshal the
// given Wayland protocol event.
//
// Events with a new_id argument without an attached interface are not supported
// and will cause code generation to terminate.
//
// As of Go 1.23.0, the Go compiler takes quite a bit of coaxing to eliminate
// unnecessary bounds checks in the generated code. In particular, slices passed
// to [binary.NativeEndian.Uint32] should always be of length 4.
func (u *unmarshaler) Generate() {
	if len(u.event.Args) == 0 {
		u.generateEmpty()
		return
	}

	for _, arg := range u.event.Args {
		if arg.Type == meta.TypeFd {
			u.numFds += 1
		}
	}

	argIndices, ok := u.findIndices()
	if ok {
		u.generateConstLen(argIndices)
	} else {
		u.generateVarLen()
	}
}

// findIndices iterates over the given event's arguments in order to determine
// how to index into the buffer containing the raw bytes of a Wayland event.
//
// If the given event contains any variable-length arguments (strings, arrays)
// then findIndices will return an empty slice.
func (u *unmarshaler) findIndices() ([]int, bool) {
	// Do not find constant indices for the event arguments if there are
	// variable-length arguments.
	for _, arg := range u.event.Args {
		if arg.Type == meta.TypeArray || arg.Type == meta.TypeString {
			return nil, false
		}
	}

	// Determine the indices for each argument in the event.
	//
	//   - File descriptors are not present in the message data and are instead
	//     passed in Unix socket control messages.
	//   - Wayland message headers are 8 bytes, so the first 8 bytes should be
	//     skipped.
	indices := make([]int, 0, len(u.event.Args))
	n := 8
	for _, arg := range u.event.Args {
		if arg.Type == meta.TypeFd {
			indices = append(indices, -1)
			continue
		}

		indices = append(indices, n)
		n += 4
	}
	return indices, true
}

// generateConstLen generates code to unmarshal the given Wayland event with
// constant indices into the message buffer. generateConstLen may only be used
// if the message does not contain any variable-length arguments.
func (u *unmarshaler) generateConstLen(indices []int) {
	ifaceName := pascalCase(u.iface.Name)
	eventName := pascalCase(u.event.Name)

	// Write the function signature.
	u.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, listener %[1]sListener, msg []byte, fd []int) error {\n",
		ifaceName,
		eventName,
	)

	// Perform one bounds check at the start of the function. Ideally, the Go
	// compiler should be able to use this hint to eliminate bounds checks for
	// the remainder of the generated function.
	u.ctx.Fmt(
		"if len(msg) < %[1]d { return %[2]s }\n",
		(len(u.event.Args)-u.numFds)*4+8,
		u.ctx.wlIdent("ErrShortMessage"),
	)
	if u.numFds > 0 {
		u.ctx.Fmt(
			"_ = fd[%d]\n",
			u.numFds,
		)
	}

	// Extract the arguments from the message buffer.
	fd := 0
	for i, arg := range u.event.Args {
		switch arg.Type {
		case meta.TypeInt:
			u.getInt(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeUint:
			u.getUint(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeFixed:
			u.getFixed(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeObject:
			u.getObject(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeNewId:
			u.getNewId(arg, strconv.Itoa(indices[i]), strconv.Itoa(indices[i]+4))
		case meta.TypeFd:
			u.getFd(arg, fd)
			fd += 1
		}
	}

	// Call the user's event handler and close the function body.
	u.writeUserCall()
	u.writeEnd()
}

// generateEmpty generates a stub to dispatch the given Wayland event.
// generateEmpty should only be used if the message contains no arguments.
func (u *unmarshaler) generateEmpty() {
	ifaceName := pascalCase(u.iface.Name)
	eventName := pascalCase(u.event.Name)

	// Write the function signature.
	u.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, listener %[1]sListener, msg []byte, fd []int) error {\n",
		ifaceName,
		eventName,
	)

	// Write and close the function body.
	u.ctx.Fmt(
		"listener.%s()\n",
		eventName,
	)
	u.writeEnd()
}

// generateVarLen generates code to unmarshal the given Wayland event without
// using constant indices into the message buffer. generateVarLen should only be
// used if the message contains variable-length arguments, such as strings and
// arrays.
func (u *unmarshaler) generateVarLen() {
	// Constant indices. The variable length strategy maintains a read pointer
	// for the sake of keeping the code generation easy to understand.
	const (
		idxA = "n"
		idxB = "n+4"
	)

	ifaceName := pascalCase(u.iface.Name)
	eventName := pascalCase(u.event.Name)

	// Write the function signature.
	u.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, listener %[1]sListener, msg []byte, fd []int) error {\n",
		ifaceName,
		eventName,
	)

	// Performing bounds checks up front adds a lot of additional complexity to
	// what is going to be a relatively slow function anyway. It is simpler to
	// keep a pointer and perform a bounds check for each individual argument.
	if u.numFds > 0 {
		u.ctx.Fmt(
			"_ = fd[%d]\n",
			u.numFds,
		)
	}
	u.ctx.String("n := uint32(8)\n")

	// Extract the arguments from the message buffer.
	fd := 0
	for _, arg := range u.event.Args {
		switch arg.Type {
		case meta.TypeInt:
			u.ctx.Fmt(
				"if uint32(len(msg)) < n + 4 { return %s }\n",
				u.ctx.wlIdent("ErrShortMessage"),
			)
			u.getInt(arg, idxA, idxB)
			u.ctx.String("n += 4\n")
		case meta.TypeUint:
			u.ctx.Fmt(
				"if uint32(len(msg)) < n + 4 { return %s }\n",
				u.ctx.wlIdent("ErrShortMessage"),
			)
			u.getUint(arg, idxA, idxB)
			u.ctx.String("n += 4\n")
		case meta.TypeFixed:
			u.ctx.Fmt(
				"if uint32(len(msg)) < n + 4 { return %s }\n",
				u.ctx.wlIdent("ErrShortMessage"),
			)
			u.getFixed(arg, idxA, idxB)
			u.ctx.String("n += 4\n")
		case meta.TypeString:
			// getString inserts its own bounds check.
			u.getString(arg)
			u.ctx.Fmt(
				"n += 4 + arg%[1]s_lr\n",
				pascalCase(arg.Name),
			)
		case meta.TypeObject:
			u.ctx.Fmt(
				"if uint32(len(msg)) < n + 4 { return %s }\n",
				u.ctx.wlIdent("ErrShortMessage"),
			)
			u.getObject(arg, idxA, idxB)
			u.ctx.String("n += 4\n")
		case meta.TypeNewId:
			u.ctx.Fmt(
				"if uint32(len(msg)) < n + 4 { return %s }\n",
				u.ctx.wlIdent("ErrShortMessage"),
			)
			u.getNewId(arg, idxA, idxB)
			u.ctx.String("n += 4\n")
		case meta.TypeArray:
			// getArray inserts its own bounds check.
			u.getArray(arg)
			u.ctx.Fmt(
				"n += 4 + arg%[1]s_lr\n",
				pascalCase(arg.Name),
			)
		case meta.TypeFd:
			u.getFd(arg, fd)
			fd += 1
		}
	}

	// Call the user's event handler and close the function body.
	u.writeUserCall()
	u.writeEnd()
}

// getInt generates code to extract the given `int` argument from a Wayland
// message buffer.
func (u *unmarshaler) getInt(arg meta.Arg, idxA, idxB string) {
	u.ctx.Fmt(
		"arg%[1]s := int32(binary.NativeEndian.Uint32(msg[%[2]s:%[3]s]))\n",
		pascalCase(arg.Name),
		idxA,
		idxB,
	)
}

// getUint generates code to extract the given `uint` argument from a Wayland
// message buffer.
func (u *unmarshaler) getUint(arg meta.Arg, idxA, idxB string) {
	u.ctx.Fmt(
		"arg%[1]s := binary.NativeEndian.Uint32(msg[%[2]s:%[3]s])\n",
		pascalCase(arg.Name),
		idxA,
		idxB,
	)
}

// getFixed generates code to extract the given `fixed` argument from a Wayland
// message buffer.
func (u *unmarshaler) getFixed(arg meta.Arg, idxA, idxB string) {
	u.ctx.Fmt(
		"arg%[1]s := float64(math.Float32frombits(binary.NativeEndian.Uint32(msg[%[2]s:%[3]s]))) / 256.0\n",
		pascalCase(arg.Name),
		idxA,
		idxB,
	)
}

// getString generates code to extract the given `string` argument from a
// Wayland message buffer.
//
// The generated code assumes that there is a read pointer into the buffer
// called `n`.
func (u *unmarshaler) getString(arg meta.Arg) {
	u.ctx.Fmt(
		"arg%[1]s_l := binary.NativeEndian.Uint32(msg[n:n+4])\n",
		pascalCase(arg.Name),
	)

	if !arg.Nullable {
		u.ctx.Fmt(
			"if arg%[1]s_l == 0 { return %[2]s }\n",
			pascalCase(arg.Name),
			u.ctx.wlIdent("ErrNonNullable"),
		)
		u.ctx.Fmt(
			"arg%[1]s_lr := (arg%[1]s_l + 3) & ^uint32(0x3)\n",
			pascalCase(arg.Name),
		)
		u.ctx.Fmt(
			"if uint32(len(msg)) < n + 4 + arg%[1]s_lr { return %[2]s }\n",
			pascalCase(arg.Name),
			u.ctx.wlIdent("ErrShortMessage"),
		)
		u.ctx.Fmt(
			"arg%[1]s := string(msg[n+4:n+3+arg%[1]s_lr])\n",
			pascalCase(arg.Name),
		)
	} else {
		u.ctx.Fmt(
			"var arg%[1]s string\nvar arg%[1]s_lr uint32\n",
			pascalCase(arg.Name),
		)
		u.ctx.Fmt(
			"if arg%[1]s_l == 0 { arg%[1]s = \"\" } else {\n",
			pascalCase(arg.Name),
		)
		u.ctx.Fmt(
			"arg%[1]s_lr = (arg%[1]s_l + 3) & ^uint32(0x3)\n",
			pascalCase(arg.Name),
		)
		u.ctx.Fmt(
			"if uint32(len(msg)) < n + 4 + arg%[1]s_lr { return %[2]s }\n",
			pascalCase(arg.Name),
			u.ctx.wlIdent("ErrShortMessage"),
		)
		u.ctx.Fmt(
			"arg%[1]s = string(msg[n+4:n+3+arg%[1]s_lr])\n",
			pascalCase(arg.Name),
		)
		u.ctx.String("}\n")
	}
}

// getObject generates code to extract the given `object` argument from a
// Wayland message buffer.
func (u *unmarshaler) getObject(arg meta.Arg, idxA, idxB string) {
	u.ctx.Fmt(
		"arg%[1]s, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[%[2]s:%[3]s]))\n",
		pascalCase(arg.Name),
		idxA,
		idxB,
	)
	if !arg.Nullable {
		u.ctx.Fmt(
			"if arg%[1]s == %[2]s { return %[3]s }\n",
			pascalCase(arg.Name),
			u.ctx.wlIdent("Null"),
			u.ctx.wlIdent("ErrNonNullable"),
		)
	}
	u.ctx.Fmt(
		"if !ok { return %s }\n",
		u.ctx.wlIdent("ErrInvalidObject"),
	)
}

// getNewId generates code to extract the given `new_id` argument from a Wayland
// message buffer.
func (u *unmarshaler) getNewId(arg meta.Arg, idxA, idxB string) {
	if arg.Interface != "" {
		u.ctx.Fmt(
			"arg%[1]s := obj.MakeChild(binary.NativeEndian.Uint32(msg[%[3]s:%[4]s]), &%[2]sInterface)\n",
			pascalCase(arg.Name),
			u.ctx.ident(u.path.Arg(arg), arg.Interface),
			idxA,
			idxB,
		)
	} else {
		die(u.path.Arg(arg), "new_id arguments without an interface are unsupported in events")
	}
}

// getString generates code to extract the given `string` argument from a
// Wayland message buffer.
//
// The generated code assumes that there is a read pointer into the buffer
// called `n`.
func (u *unmarshaler) getArray(arg meta.Arg) {
	u.ctx.Fmt(
		"arg%[1]s_l := binary.NativeEndian.Uint32(msg[n:n+4])\n",
		pascalCase(arg.Name),
	)
	u.ctx.Fmt(
		"arg%[1]s_lr := (arg%[1]s_l + 3) & ^uint32(0x3)\n",
		pascalCase(arg.Name),
	)
	u.ctx.Fmt(
		"if uint32(len(msg)) < n + 4 + arg%[1]s_lr { return %[2]s }\n",
		pascalCase(arg.Name),
		u.ctx.wlIdent("ErrShortMessage"),
	)
	u.ctx.Fmt(
		"arg%[1]s := msg[n+4:n+4+arg%[1]s_lr]\n",
		pascalCase(arg.Name),
	)
}

// getFd generates code to extract the given `fd` argument from a given Wayland
// message.
func (u *unmarshaler) getFd(arg meta.Arg, idx int) {
	u.ctx.Fmt(
		"arg%[1]s := fd[%[2]d]\n",
		pascalCase(arg.Name),
		idx,
	)
}

// writeEnd writes the end of the function body for a Wayland event dispatcher.
// If the event is a destructor, then the target object is destroyed.
func (u *unmarshaler) writeEnd() {
	if u.event.Type == meta.ReqDestructor {
		u.ctx.String("obj.Destroy()\n")
	}
	u.ctx.String("return nil\n}\n\n")
}

// writeUserCall generates code to call the user's event handler for the given
// event.
func (u *unmarshaler) writeUserCall() {
	// Write each argument. Some arguments will need to be casted to a different
	// type.
	args := make([]string, 0, len(u.event.Args))
	for _, arg := range u.event.Args {
		argName := fmt.Sprintf("arg%s", pascalCase(arg.Name))

		switch arg.Type {
		case meta.TypeInt, meta.TypeUint:
			// If the argument does not have an enum specified, then it is just
			// a basic int32/uint32 and does not need to be casted.
			if arg.Enum == "" {
				args = append(args, argName)
				continue
			}

			casted := fmt.Sprintf(
				"%s(%s)",
				u.ctx.identEnum(u.path, u.iface, arg),
				argName,
			)
			args = append(args, casted)
		case meta.TypeObject, meta.TypeNewId:
			// If the argument does not have an interface specified, then it is
			// just a basic Object and does not need to be casted.
			if arg.Interface == "" {
				args = append(args, argName)
				continue
			}

			casted := fmt.Sprintf(
				"%s(%s)",
				u.ctx.ident(u.path.Arg(arg), arg.Interface),
				argName,
			)
			args = append(args, casted)
		default:
			args = append(args, argName)
		}
	}

	// Write the method call.
	u.ctx.Fmt(
		"listener.%s(%s)\n",
		pascalCase(u.event.Name),
		strings.Join(args, ","),
	)
}
