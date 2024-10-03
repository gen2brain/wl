package main

import (
	"fmt"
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

	if len(u.event.Args) == 0 {
		u.generateEmpty()
	} else {
		u.generate()
	}
}

// generateEmpty generates a stub to dispatch the given Wayland event.
// generateEmpty should only be used if the message contains no arguments.
func (u *unmarshaler) generateEmpty() {
	ifaceName := pascalCase(u.iface.Name)
	eventName := pascalCase(u.event.Name)

	// Write the function signature.
	u.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, m %[3]s) error {\n",
		ifaceName,
		eventName,
		u.ctx.WlIdent("Message"),
	)

	// Write and close the function body.
	u.ctx.Fmt(
		"obj.GetListener().(%sListener).%s()\n",
		ifaceName,
		eventName,
	)
	u.writeEnd()
}

// generate writes code to unmarshal the given Wayland event.
func (u *unmarshaler) generate() {
	ifaceName := pascalCase(u.iface.Name)
	eventName := pascalCase(u.event.Name)

	// Write the function signature.
	u.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, m %[3]s) error {\n",
		ifaceName,
		eventName,
		u.ctx.WlIdent("Message"),
	)

	// Extract the arguments from the message buffer.
	for _, arg := range u.event.Args {
		switch arg.Type {
		case meta.TypeInt:
			u.ctx.Fmt(
				"arg%s, err := m.ReadInt()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeUint:
			u.ctx.Fmt(
				"arg%s, err := m.ReadUint()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeFixed:
			u.ctx.Fmt(
				"arg%s, err := m.ReadFixed()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeString:
			u.ctx.Fmt(
				"arg%s, err := m.ReadString(%t)\n",
				pascalCase(arg.Name),
				arg.Nullable,
			)
		case meta.TypeObject:
			u.ctx.Fmt(
				"arg%s, err := m.ReadObject((*%s)(&obj).GetDisplay(), %t)\n",
				pascalCase(arg.Name),
				u.ctx.WlIdent("Object"),
				arg.Nullable,
			)
		case meta.TypeNewId:
			u.ctx.Fmt(
				"arg%s, err := m.ReadNewId((%s)(obj), &%sInterface)\n",
				pascalCase(arg.Name),
				u.ctx.WlIdent("Object"),
				u.ctx.Ident(u.path.Arg(arg), arg.Interface),
			)
		case meta.TypeArray:
			u.ctx.Fmt(
				"arg%s, err := m.ReadArray()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeFd:
			u.ctx.Fmt(
				"arg%s := m.ReadFd()\n",
				pascalCase(arg.Name),
			)
		}
		u.ctx.String("if err != nil { return err }\n")
	}

	// Call the user's event handler and close the function body.
	u.writeUserCall()
	u.writeEnd()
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
				u.ctx.IdentEnum(u.path, u.iface, arg),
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
				u.ctx.Ident(u.path.Arg(arg), arg.Interface),
				argName,
			)
			args = append(args, casted)
		default:
			args = append(args, argName)
		}
	}

	// Write the method call.
	u.ctx.Fmt(
		"obj.GetListener().(%sListener).%s(%s)\n",
		pascalCase(u.iface.Name),
		pascalCase(u.event.Name),
		strings.Join(args, ","),
	)
}
