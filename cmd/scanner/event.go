package main

import (
	"fmt"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// eventWriter generates efficient code for unmarshaling Wayland events.
type eventWriter struct {
	ctx   *ctx
	path  path
	iface meta.Interface
	event meta.Event
}

// Generate generates and writes unformatted Go source code to unmarshal the
// given Wayland protocol event.
//
// Events with a new_id argument without an attached interface are not supported
// and will cause code generation to terminate.
func (w *eventWriter) Generate() {
	if len(w.event.Args) == 0 {
		w.generateEmpty()
		return
	}

	if len(w.event.Args) == 0 {
		w.generateEmpty()
	} else {
		w.generate()
	}
}

// generateEmpty generates a stub to dispatch the given Wayland event.
// generateEmpty must only be used if the message contains no arguments.
func (w *eventWriter) generateEmpty() {
	ifaceName := pascalCase(w.iface.Name)
	eventName := pascalCase(w.event.Name)

	// Write the function signature.
	w.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, m %[3]s) error {\n",
		ifaceName,
		eventName,
		w.ctx.WlIdent("Message"),
	)

	// Write and close the function body.
	w.ctx.Fmt(
		"obj.GetListener().(%sListener).%s()\n",
		ifaceName,
		eventName,
	)
	w.writeEnd()
}

// generate writes code to unmarshal the given Wayland event.
func (w *eventWriter) generate() {
	ifaceName := pascalCase(w.iface.Name)
	eventName := pascalCase(w.event.Name)

	// Write the function signature.
	w.ctx.Fmt(
		"func dispatch%[1]s%[2]s(obj Object, m %[3]s) error {\n",
		ifaceName,
		eventName,
		w.ctx.WlIdent("Message"),
	)

	// Extract the arguments from the message buffer.
	for _, arg := range w.event.Args {
		switch arg.Type {
		case meta.TypeInt:
			w.ctx.Fmt(
				"arg%s, err := m.ReadInt()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeUint:
			w.ctx.Fmt(
				"arg%s, err := m.ReadUint()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeFixed:
			w.ctx.Fmt(
				"arg%s, err := m.ReadFixed()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeString:
			w.ctx.Fmt(
				"arg%s, err := m.ReadString(%t)\n",
				pascalCase(arg.Name),
				arg.Nullable,
			)
		case meta.TypeObject:
			w.ctx.Fmt(
				"arg%s, err := m.ReadObject((*%s)(&obj).GetDisplay(), %t)\n",
				pascalCase(arg.Name),
				w.ctx.WlIdent("Object"),
				arg.Nullable,
			)
		case meta.TypeNewId:
			w.ctx.Fmt(
				"arg%s, err := m.ReadNewId((%s)(obj), &%sInterface)\n",
				pascalCase(arg.Name),
				w.ctx.WlIdent("Object"),
				w.ctx.Ident(w.path.Arg(arg), arg.Interface),
			)
		case meta.TypeArray:
			w.ctx.Fmt(
				"arg%s, err := m.ReadArray()\n",
				pascalCase(arg.Name),
			)
		case meta.TypeFd:
			w.ctx.Fmt(
				"arg%s := m.ReadFd()\n",
				pascalCase(arg.Name),
			)
		}
		w.ctx.String("if err != nil { return err }\n")
	}

	// Call the user's event handler and close the function body.
	w.writeUserCall()
	w.writeEnd()
}

// writeEnd writes the end of the function body for a Wayland event dispatcher.
// If the event is a destructor, then the target object is destroyed.
func (w *eventWriter) writeEnd() {
	if w.event.Type == meta.ReqDestructor {
		w.ctx.String("obj.Destroy()\n")
	}
	w.ctx.String("return nil\n}\n\n")
}

// writeUserCall generates code to call the user's event handler for the given
// event.
func (w *eventWriter) writeUserCall() {
	// Write each argument. Some arguments will need to be casted to a different
	// type.
	args := make([]string, 0, len(w.event.Args))
	for _, arg := range w.event.Args {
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
				w.ctx.IdentEnum(w.path, w.iface, arg),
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
				w.ctx.Ident(w.path.Arg(arg), arg.Interface),
				argName,
			)
			args = append(args, casted)
		default:
			args = append(args, argName)
		}
	}

	// Write the method call.
	w.ctx.Fmt(
		"obj.GetListener().(%sListener).%s(%s)\n",
		pascalCase(w.iface.Name),
		pascalCase(w.event.Name),
		strings.Join(args, ","),
	)
}
