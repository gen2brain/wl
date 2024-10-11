package main

import (
	"fmt"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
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
		"func dispatch%[1]s%[2]s(O %[3]s, M %[4]s) error {\n",
		ifaceName,
		eventName,
		w.ctx.WlIdent("Object"),
		w.ctx.WlIdent("Message"),
	)

	// Retrieve the user's event listener function at the start of the function
	// and ensure that it is non-nil.
	w.writeFuncCheck()

	// Call the user's listener and close the method body.
	w.ctx.Fmt(
		"R := F(O.GetData(), %s(O))\n",
		ifaceName,
	)
	w.writeEnd()
}

// generate writes code to unmarshal the given Wayland event.
func (w *eventWriter) generate() {
	ifaceName := pascalCase(w.iface.Name)
	eventName := pascalCase(w.event.Name)

	// Write the function signature.
	w.ctx.Fmt(
		"func dispatch%[1]s%[2]s(O %[3]s, M %[4]s) error {\n",
		ifaceName,
		eventName,
		w.ctx.WlIdent("Object"),
		w.ctx.WlIdent("Message"),
	)

	// Retrieve the user's event listener function at the start of the function
	// and ensure that it is non-nil.
	w.writeFuncCheck()

	// Extract the arguments from the message buffer.
	for _, arg := range w.event.Args {
		switch arg.Type {
		case meta.TypeInt:
			w.ctx.Fmt(
				"%s, err := M.ReadInt()\n",
				camelCase(arg.Name),
			)
		case meta.TypeUint:
			w.ctx.Fmt(
				"%s, err := M.ReadUint()\n",
				camelCase(arg.Name),
			)
		case meta.TypeFixed:
			w.ctx.Fmt(
				"%s, err := M.ReadFixed()\n",
				camelCase(arg.Name),
			)
		case meta.TypeString:
			w.ctx.Fmt(
				"%s, err := M.ReadString(%t)\n",
				camelCase(arg.Name),
				arg.Nullable,
			)
		case meta.TypeObject:
			w.ctx.Fmt(
				"%s, err := M.ReadObject(O.GetDisplay(), %t)\n",
				camelCase(arg.Name),
				arg.Nullable,
			)
		case meta.TypeNewId:
			w.ctx.Fmt(
				"%s, err := M.ReadNewId(O, &%sInterface)\n",
				camelCase(arg.Name),
				w.ctx.Ident(w.path.Arg(arg), arg.Interface),
			)
		case meta.TypeArray:
			w.ctx.Fmt(
				"%s, err := M.ReadArray()\n",
				camelCase(arg.Name),
			)
		case meta.TypeFd:
			w.ctx.Fmt(
				"%s := M.ReadFd()\n",
				camelCase(arg.Name),
			)
		}

		if arg.Type != meta.TypeFd {
			w.ctx.String("if err != nil { return err }\n")
		}
	}

	// Call the user's event handler and close the function body.
	w.writeDebugLogger()
	w.writeUserCall()
	w.writeEnd()
}

// writeDebugLogger generates code to print a debug message describing this
// Wayland event.
func (w *eventWriter) writeDebugLogger() {
	w.ctx.String("\nif O.Debug() {\n")

	var args []string
	for _, arg := range w.event.Args {
		switch arg.Type {
		case meta.TypeUint:
			if arg.Enum == "" {
				args = append(args, camelCase(arg.Name))
			} else {
				args = append(args, fmt.Sprintf("uint32(%s)", camelCase(arg.Name)))
			}
		case meta.TypeInt:
			if arg.Enum == "" {
				args = append(args, camelCase(arg.Name))
			} else {
				args = append(args, fmt.Sprintf("int32(%s)", camelCase(arg.Name)))
			}
		case meta.TypeObject:
			name := fmt.Sprintf("%s(%s)", w.ctx.WlIdent("Object"), camelCase(arg.Name))
			args = append(args, name)
		case meta.TypeNewId:
			name := fmt.Sprintf(
				"%s(%s)",
				w.ctx.WlIdent("NewId"), camelCase(arg.Name),
			)
			args = append(args, name)
		default:
			args = append(args, camelCase(arg.Name))
		}
	}
	w.ctx.Fmt(
		"M.DebugEvent(O.GetDisplay(), %q, %s)\n",
		w.event.Name,
		strings.Join(args, ","),
	)

	w.ctx.String("}\n")
}

// writeEnd writes the end of the function body for a Wayland event dispatcher.
// If the event is a destructor, then the target object is destroyed.
func (w *eventWriter) writeEnd() {
	if w.event.Type == meta.ReqDestructor {
		w.ctx.String("O.Destroy()\n\n")
	}
	w.ctx.String("return R\n}\n\n")
}

// writeFuncCheck generates code to retrieve the function pointer for this event
// and ensure that it is non-nil.
func (w *eventWriter) writeFuncCheck() {
	w.ctx.importFmt = true

	w.ctx.Fmt(
		"F := O.GetListener().(%sListener).%s\n",
		pascalCase(w.iface.Name),
		pascalCase(w.event.Name),
	)
	w.ctx.Fmt(
		"if F == nil { return fmt.Errorf(\"%s.%s has nil callback\") }\n\n",
		pascalCase(w.iface.Name),
		pascalCase(w.event.Name),
	)
}

// writeUserCall generates code to call the user's event handler for the given
// event.
func (w *eventWriter) writeUserCall() {
	// Write each argument. Some arguments will need to be casted to a different
	// type.
	args := make([]string, 0, len(w.event.Args))
	for _, arg := range w.event.Args {
		argName := camelCase(arg.Name)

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
		"R := F(O.GetData(), %s(O), %s)\n",
		pascalCase(w.iface.Name),
		strings.Join(args, ","),
	)
}
