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
	// Package fmt is required by the event dispatcher function to return an
	// error if the user did not provide a callback function.
	w.ctx.importFmt = true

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

	// Call the user's callback function and close the method body.
	w.writeEnd(nil)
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
	w.writeEnd(w.getUserCallArgs())
}

// getUserCallArgs returns a list of arguments to pass to the user's event
// callback.
func (w *eventWriter) getUserCallArgs() []string {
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

	return args
}

// writeDebugLogger generates code to print a debug message describing this
// Wayland event.
func (w *eventWriter) writeDebugLogger(discarded bool) {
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
		"M.DebugEvent(O.GetDisplay(), %t, %q, %s)\n",
		discarded,
		w.event.Name,
		strings.Join(args, ","),
	)
}

// writeEnd writes the end of the function body for a Wayland event dispatcher.
// If the event is a destructor, then the target object is destroyed.
func (w *eventWriter) writeEnd(args []string) {
	ifaceName := pascalCase(w.iface.Name)
	eventName := pascalCase(w.event.Name)

	// Attempt to retrieve the listener for this object. If the user has not
	// provided a listener, log the event as discarded (if needed) and return.
	w.ctx.Fmt(
		"\nL, K := O.GetListener().(%sListener)\n",
		ifaceName,
	)
	w.ctx.String("if !K && O.Debug() {\n")
	w.writeDebugLogger(true)
	w.ctx.String("return nil }\n\n")

	// Attempt to retrieve the function pointer for this event callback. If it
	// is nil, return an error.
	w.ctx.Fmt(
		"F := L.%s\n",
		eventName,
	)
	w.ctx.Fmt(
		"if F == nil { return fmt.Errorf(\"%s.%s has nil callback\") }\n",
		ifaceName,
		eventName,
	)

	// Call the user's listener and close the method body.
	w.ctx.String("if O.Debug() {")
	w.writeDebugLogger(false)
	w.ctx.String("}\n\n")

	args = append([]string{
		"O.GetData()",
		fmt.Sprintf("%s(O)", ifaceName),
	}, args...)
	w.ctx.Fmt(
		"R := F(%s)\n",
		strings.Join(args, ","),
	)

	if w.event.Type == meta.ReqDestructor {
		w.ctx.String("O.Destroy()\n\n")
	}
	w.ctx.String("return R\n}\n\n")
}
