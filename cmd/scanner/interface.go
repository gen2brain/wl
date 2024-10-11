package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// ifaceWriter generates code for a single Wayland protocol interface.
type ifaceWriter struct {
	ctx   *ctx
	path  path
	iface meta.Interface

	hasError, hasEvents bool
}

// Generate writes the code for the given Wayland protocol interface, including
// the interface implementation and all request methods.
func (w *ifaceWriter) Generate() {
	w.hasEvents = len(w.iface.Events) > 0
	for _, enum := range w.iface.Enums {
		if enum.Name == "error" {
			w.hasError = true
			break
		}
	}

	writeDescription(w.ctx, w.iface.Description)
	w.writeType()

	if w.hasEvents {
		w.writeDispatcherBase()
		w.writeDispatcherIface()
	}

	w.writeImpl()
	w.writeDestructor()

	if w.hasError {
		w.writeErrorStr()
	}

	if w.hasEvents {
		w.writeSetListener()
	}

	for _, enum := range w.iface.Enums {
		w := enumWriter{
			ctx:   w.ctx,
			path:  w.path.Enum(enum),
			iface: w.iface,
			enum:  enum,
		}

		w.Generate()
	}

	for _, evt := range w.iface.Events {
		u := eventWriter{
			ctx:   w.ctx,
			path:  w.path.Event(evt),
			iface: w.iface,
			event: evt,
		}

		u.Generate()
	}

	for op, req := range w.iface.Requests {
		m := reqWriter{
			ctx:    w.ctx,
			path:   w.path.Request(req),
			iface:  w.iface,
			req:    req,
			opcode: op,
		}

		writeDescription(w.ctx, req.Description, req.DeprecatedSince)
		m.Generate()
	}
}

// dispatchArray generates and returns Go code for a slice containing all
// dispatcher functions for the given interface.
func (w *ifaceWriter) dispatchArray() string {
	if len(w.iface.Events) == 0 {
		return "nil"
	}

	dispatchers := make([]string, 0, len(w.iface.Events))
	for _, evt := range w.iface.Events {
		dispatcher := fmt.Sprintf(
			"dispatch%s%s",
			pascalCase(w.iface.Name),
			pascalCase(evt.Name),
		)

		dispatchers = append(dispatchers, dispatcher)
	}

	return fmt.Sprintf(
		"[]func(%s, %s) error{%s}",
		w.ctx.WlIdent("Object"),
		w.ctx.WlIdent("Message"),
		strings.Join(dispatchers, ","),
	)
}

// numFdArray generates and returns Go code for a slice containing the number of
// file descriptors attached to each event.
func (w *ifaceWriter) numFdArray() string {
	if len(w.iface.Events) == 0 {
		return "nil"
	}

	numFds := make([]string, 0, len(w.iface.Events))
	for _, evt := range w.iface.Events {
		numFds = append(numFds, strconv.Itoa(evt.NumFds()))
	}
	return fmt.Sprintf("[]int{%s}", strings.Join(numFds, ","))
}

// writeDestructor writes the Destroy method for the given Wayland protocol
// interface if one is not already defined.
//
// writeDestructor additionally asserts that if a request named `destroy`
// exists, it is a destructor. This is also checked by libwayland's scanner
// implementation.
func (w *ifaceWriter) writeDestructor() {
	hasDestructor := false
	for _, req := range w.iface.Requests {
		isDestructor := req.Type == meta.ReqDestructor

		if req.Name == "destroy" && !isDestructor {
			fail(
				w.path.Request(req),
				"request named destroy but is not a destructor",
			)
		}

		if isDestructor {
			hasDestructor = true
		}
	}

	if !hasDestructor {
		w.ctx.Fmt(
			`// Destroy renders the %[1]s inert and prepares to recycle its ID.
            func (o *%[1]s) Destroy() {
                (*%[2]s)(o).Destroy()
            }

            `,
			pascalCase(w.iface.Name),
			w.ctx.WlIdent("Object"),
		)
	}
}

// writeDispatcherBase writes the base struct which implements the listener
// interface for the given Wayland protocol interface. There must be at least 1
// event defined in the interface.
func (w *ifaceWriter) writeDispatcherBase() {
	// Write the struct type.
	w.ctx.Fmt(
		"type %sListenerBase struct { _ struct{} }\n\n",
		pascalCase(w.iface.Name),
	)

	// Write the private listener base method for forced backwards-compat.
	w.ctx.Fmt(
		"func (*%[1]sListenerBase) private_%[1]s() {}\n",
		pascalCase(w.iface.Name),
	)

	// Write a no-op method for each event in the interface.
	for _, evt := range w.iface.Events {
		args := make([]string, 0, len(evt.Args))
		for _, arg := range evt.Args {
			argName := camelCase(arg.Name)
			argType := w.ctx.ArgType(w.path.Event(evt).Arg(arg), w.iface, arg)

			args = append(args, fmt.Sprintf("%s %s", argName, argType))
		}

		w.ctx.Fmt(
			"func (*%sListenerBase) %s(%s) {}\n",
			pascalCase(w.iface.Name),
			pascalCase(evt.Name),
			strings.Join(args, ","),
		)
	}
}

// writeDispatcherIface writes the listener interface for the given Wayland
// protocol interface. There must be at least 1 event defined in the interface.
func (w *ifaceWriter) writeDispatcherIface() {
	// Begin writing the interface type.
	w.ctx.Fmt(
		"type %sListener interface {\n",
		pascalCase(w.iface.Name),
	)

	// Write a private method which forces users to embed the base listener
	// struct to ensure backwards compatibility if/when new events are added.
	w.ctx.Fmt(
		"// Private. Enforces embedding of %sListenerBase for backwards compatibility.\n",
		pascalCase(w.iface.Name),
	)
	w.ctx.Fmt(
		"private_%s()\n\n",
		pascalCase(w.iface.Name),
	)

	// Write a method for each event in the interface. If a method has a
	// description comment, it should be given one line of padding above and
	// below.
	for op, evt := range w.iface.Events {
		hasDesc := !evt.Description.Empty()
		first := op == 0
		last := op == len(w.iface.Events)-1

		if hasDesc && !first {
			w.ctx.Byte('\n')
		}
		writeDescription(w.ctx, evt.Description, evt.DeprecatedSince)
		w.writeDispatcherMethod(w.path.Event(evt), evt)

		if hasDesc && !last {
			w.ctx.Byte('\n')
		}
	}

	// Close the interface type.
	w.ctx.String("}\n\n")
}

// writeDispatcherMethod writes the method signature for a single Wayland
// protocol event.
func (w *ifaceWriter) writeDispatcherMethod(path path, evt meta.Event) {
	args := make([]string, 0, len(evt.Args))
	for _, arg := range evt.Args {
		argName := camelCase(arg.Name)
		argType := w.ctx.ArgType(path, w.iface, arg)

		args = append(args, fmt.Sprintf("%s %s", argName, argType))
	}

	w.ctx.Fmt(
		"%s(%s)\n",
		pascalCase(evt.Name),
		strings.Join(args, ","),
	)
}

// writeErrorStr writes the ErrorStr method for the given Wayland protocol
// interface. It is assumed that the error enum, if one exists, is simply
// called `error`.
func (w *ifaceWriter) writeErrorStr() {
	if !w.hasError {
		return
	}

	// Write the method. We can rely on an implementation of fmt.Stringer
	// already existing for the error enum.
	w.ctx.Fmt(
		`func errorStr%[1]s(code uint32) string {
            return %[1]sError(code).String()
        }

        `,
		pascalCase(w.iface.Name),
	)
}

// writeImpl writes the [wl.Interface] variable for the given Wayland protocol
// interface.
func (w *ifaceWriter) writeImpl() {
	ifaceName := pascalCase(w.iface.Name)

	var errorStr string
	if w.hasError {
		errorStr = fmt.Sprintf("errorStr%s", ifaceName)
	} else {
		errorStr = "nil"
	}

	// Write the interface implementation.
	w.ctx.Fmt(
		`// Note: Do not modify this variable.
        var %[1]sInterface = %[2]s{
            ErrorStr: %[3]s,
            Dispatch: %[4]s,
            NumFd: %[5]s,
            Name: "%[6]s_%[7]s",
        }
        `,
		ifaceName,
		w.ctx.WlIdent("Interface"),
		errorStr,
		w.dispatchArray(),
		w.numFdArray(),
		w.ctx.opts.namespace,
		w.iface.Name,
	)
}

// writeSetListener writes the SetListener method for the given Wayland protocol
// interface. There must be at least 1 event defined in the interface.
func (w *ifaceWriter) writeSetListener() {
	w.ctx.Fmt(
		`// SetListener sets the event listener for the %[1]s. Overwriting an existing
        // listener is illegal and will result in a panic.
        func (o *%[1]s) SetListener(listener %[1]sListener) {
            (*%[2]s)(o).SetListener(listener)
        }

        `,
		pascalCase(w.iface.Name),
		w.ctx.WlIdent("Object"),
	)
}

// writeType writes the Go type declaration for the given Wayland protocol
// interface.
func (w *ifaceWriter) writeType() {
	w.ctx.Fmt(
		"type %[1]s %[2]s\n\n",
		pascalCase(w.iface.Name),
		w.ctx.WlIdent("Object"),
	)
}
