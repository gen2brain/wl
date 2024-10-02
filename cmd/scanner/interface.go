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
func (i *ifaceWriter) Generate() {
	i.hasEvents = len(i.iface.Events) > 0
	for _, enum := range i.iface.Enums {
		if enum.Name == "error" {
			i.hasError = true
			break
		}
	}

	writeDescription(i.ctx, i.iface.Description)
	i.writeType()

	if i.hasEvents {
		i.writeDispatcherType()
	}

	i.writeImpl()
	i.writeDestructor()

	if i.hasError {
		i.writeErrorStr()
	}

	if i.hasEvents {
		i.writeDispatcher()
		i.writeNumFd()
		i.writeSetListener()
	}

	for _, enum := range i.iface.Enums {
		w := enumWriter{
			ctx:   i.ctx,
			path:  i.path.Enum(enum),
			iface: i.iface,
			enum:  enum,
		}

		w.Generate()
	}

	for _, evt := range i.iface.Events {
		u := unmarshaler{
			ctx:   i.ctx,
			path:  i.path.Event(evt),
			iface: i.iface,
			event: evt,
		}

		u.Generate()
	}

	for op, req := range i.iface.Requests {
		m := marshaler{
			ctx:    i.ctx,
			path:   i.path.Request(req),
			iface:  i.iface,
			req:    req,
			opcode: op,
		}

		writeDescription(i.ctx, req.Description, req.DeprecatedSince)
		m.Generate()
	}
}

// writeDestructor writes the Destroy method for the given Wayland protocol
// interface if one is not already defined.
//
// writeDestructor additionally asserts that if a request named `destroy`
// exists, it is a destructor. This is also checked by libwayland's scanner
// implementation.
func (i *ifaceWriter) writeDestructor() {
	hasDestructor := false
	for _, req := range i.iface.Requests {
		isDestructor := req.Type == meta.ReqDestructor

		if req.Name == "destroy" && !isDestructor {
			die(
				i.path.Request(req),
				"request named destroy but is not a destructor",
			)
		}

		if isDestructor {
			hasDestructor = true
		}
	}

	if !hasDestructor {
		i.ctx.Fmt(
			`// Destroy renders the %[1]s inert and prepares to recycle its ID.
            func (o *%[1]s) Destroy() {
                (*%[2]s)(o).Destroy()
            }

            `,
			pascalCase(i.iface.Name),
			i.ctx.WlIdent("Object"),
		)
	}
}

// writeDispatcher writes the Dispatch method for the given Wayland protocol
// interface. There must be at least 1 event defined in the interface.
func (i *ifaceWriter) writeDispatcher() {
	ifaceName := pascalCase(i.iface.Name)

	// Write an array containing the dispatcher function for each event in the
	// interface.
	dispatchers := make([]string, 0, len(i.iface.Events))
	for _, evt := range i.iface.Events {
		dispatchers = append(dispatchers, fmt.Sprintf(
			"dispatch%s%s",
			ifaceName,
			pascalCase(evt.Name),
		))
	}
	i.ctx.Fmt(
		"var _%[1]s_ops = [...]func(%[2]s, %[1]sListener, %[3]s) error{%[4]s}\n\n",
		ifaceName,
		i.ctx.WlIdent("Object"),
		i.ctx.WlIdent("Message"),
		strings.Join(dispatchers, ","),
	)

	// Write the method. The Display should have already confirmed that the
	// opcode is valid by asking for the number of file descriptors.
	i.ctx.Fmt(
		`func dispatch%[1]s(obj Object, opcode uint16, m %[2]s) error {
            l := obj.GetListener()
            if l == nil {
                for _, f := range m.fd {
                    if err := syscall.Close(f); err != nil {
                        return err
                    }
                }
                return nil
            }

            return _%[1]s_ops[opcode](obj, l.(%[1]sListener), m)
        }

        `,
		ifaceName,
		i.ctx.WlIdent("Message"),
	)
}

// writeDispatcherType writes the listener interface for the given Wayland
// protocol interface. There must be at least 1 event defined in the interface.
func (i *ifaceWriter) writeDispatcherType() {
	// Begin writing the interface type.
	i.ctx.Fmt(
		"type %sListener interface {\n",
		pascalCase(i.iface.Name),
	)

	// Write a method for each event in the interface. If a method has a
	// description comment, it should be given one line of padding above and
	// below.
	for op, evt := range i.iface.Events {
		hasDesc := !evt.Description.Empty()
		first := op == 0
		last := op == len(i.iface.Events)-1

		if hasDesc && !first {
			i.ctx.Byte('\n')
		}
		writeDescription(i.ctx, evt.Description, evt.DeprecatedSince)
		i.writeDispatcherMethod(i.path.Event(evt), evt)

		if hasDesc && !last {
			i.ctx.Byte('\n')
		}
	}

	// Close the interface type.
	i.ctx.String("}\n\n")
}

// writeDispatcherMethod writes the method signature for a single Wayland
// protocol event.
func (i *ifaceWriter) writeDispatcherMethod(path path, evt meta.Event) {
	args := make([]string, 0, len(evt.Args))
	for _, arg := range evt.Args {
		argName := camelCase(fixKeyword(arg.Name))
		argType := argType(i.ctx, path, i.iface, arg)

		args = append(args, fmt.Sprintf("%s %s", argName, argType))
	}

	i.ctx.Fmt(
		"%s(%s)\n",
		pascalCase(evt.Name),
		strings.Join(args, ","),
	)
}

// writeErrorStr writes the ErrorStr method for the given Wayland protocol
// interface. It is assumed that the error enum, if one exists, is simply
// called `error`.
func (i *ifaceWriter) writeErrorStr() {
	if !i.hasError {
		return
	}

	// Write the method. We can rely on an implementation of fmt.Stringer
	// already existing for the error enum.
	i.ctx.Fmt(
		`func errorStr%[1]s(code uint32) string {
            return %[1]sError(code).String()
        }

        `,
		pascalCase(i.iface.Name),
	)
}

// writeImpl writes the [wl.Interface] variable for the given Wayland protocol
// interface.
func (i *ifaceWriter) writeImpl() {
	ifaceName := pascalCase(i.iface.Name)

	// Determine which methods exist.
	var dispatch, errorStr, numFd string

	if i.hasEvents {
		dispatch = fmt.Sprintf("dispatch%s", ifaceName)
		numFd = fmt.Sprintf("numFd%s", ifaceName)
	} else {
		dispatch = "nil"
		numFd = "nil"
	}

	if i.hasError {
		errorStr = fmt.Sprintf("errorStr%s", ifaceName)
	} else {
		errorStr = "nil"
	}

	// Write the interface implementation.
	i.ctx.Fmt(
		`// Note: Do not modify this variable.
        var %[1]sInterface = %[2]s{
            Dispatch: %[3]s,
            ErrorStr: %[4]s,
            NumFd: %[5]s,
            Name: "%[6]s_%[7]s",
        }
        `,
		ifaceName,
		i.ctx.WlIdent("Interface"),
		dispatch,
		errorStr,
		numFd,
		i.ctx.opts.namespace,
		i.iface.Name,
	)
}

// writeNumFd writes the NumFd method for the given Wayland protocol interface.
// There must be at least 1 event defined in the interface.
func (i *ifaceWriter) writeNumFd() {
	ifaceName := pascalCase(i.iface.Name)

	// Write an array containing the number of file descriptors associated with
	// each event in the interface.
	numFds := make([]string, 0, len(i.iface.Events))
	for _, evt := range i.iface.Events {
		n := 0
		for _, arg := range evt.Args {
			if arg.Type == meta.TypeFd {
				n += 1
			}
		}
		numFds = append(numFds, strconv.Itoa(n))
	}
	i.ctx.Fmt(
		"var _%[1]s_fd = [...]int{%[2]s}\n\n",
		ifaceName,
		strings.Join(numFds, ","),
	)

	// Write the method.
	i.ctx.Fmt(
		`func numFd%[1]s(opcode uint16) (int, error) {
            if opcode > uint16(len(_%[1]s_fd)) {
                return 0, %[2]s
            }
            return _%[1]s_fd[opcode], nil
        }

        `,
		ifaceName,
		i.ctx.WlIdent("ErrInvalidOpcode"),
	)
}

// writeSetListener writes the SetListener method for the given Wayland protocol
// interface. There must be at least 1 event defined in the interface.
func (i *ifaceWriter) writeSetListener() {
	i.ctx.Fmt(
		`// SetListener sets the event listener for the %[1]s. Overwriting an existing
        // listener is illegal and will result in a panic.
        func (o *%[1]s) SetListener(listener %[1]sListener) {
            (*%[2]s)(o).SetListener(listener)
        }

        `,
		pascalCase(i.iface.Name),
		i.ctx.WlIdent("Object"),
	)
}

// writeType writes the Go type declaration for the given Wayland protocol
// interface.
func (i *ifaceWriter) writeType() {
	i.ctx.Fmt(
		"type %[1]s %[2]s\n\n",
		pascalCase(i.iface.Name),
		i.ctx.WlIdent("Object"),
	)
}
