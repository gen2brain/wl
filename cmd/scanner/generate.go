package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"strconv"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// TODO: Attempt to transform Wayland identifiers to qualified Go ones.
// TODO: Use doc comment [links] to reference other Go types.
// TODO: Only import used packages
// TODO: Figure out alternative to unix.Close.

var errNewIdNoIface = errors.New("new_id without interface in arg")

// generate attempts to generate formatted Go source code for the given Wayland
// protocol.
func generate(proto meta.Protocol, opts genOptions) ([]byte, error) {
	ctx := ctx{
		buf:   bytes.Buffer{},
		proto: proto,
		opts:  opts,
	}
	path := newPath(proto)

	// Write the header for the source file (copyright, doc comment, package.)
	writeCopyright(&ctx)
	if ctx.opts.packageDoc {
		writeDescription(&ctx, proto.Description)
	}
	writePackage(&ctx)

	// Write code for each interface in the protocol. Strip out the namespace
	// from each interface's name.
	for _, iface := range proto.Interfaces {
		path := path.Interface(iface)
		if ctx.ShouldIgnore(path) {
			continue
		}

		name, ok := strings.CutPrefix(iface.Name, ctx.opts.namespace+"_")
		if !ok {
			die(path, "interface in wrong namespace")
		}
		iface.Name = name

		writeInterface(&ctx, path, iface)
	}

	src, err := format.Source(ctx.buf.Bytes())
	if err != nil {
		return ctx.buf.Bytes(), fmt.Errorf("format source: %w", err)
	}
	return src, nil
}

// writeCopyright writes the copyright notice of a Wayland protocol to the top
// of a Go source file.
func writeCopyright(ctx *ctx) {
	lines := fixCommentBlock(ctx.proto.Copyright)
	for _, line := range lines {
		ctx.Fmt("// %s\n", line)
	}

	// Include a newline after the comment so that it cannot be interpreted as
	// a doc comment for the package.
	ctx.Byte('\n')
}

// writeDescription writes a Go doc comment containing text from the given
// Wayland protocol description element.
//
// The final `deprecatedSince` argument is optional and can be used to include a
// line at the end of the doc comment stating that this item has been deprecated
// since a specific version.
func writeDescription(ctx *ctx, desc meta.Description, deprecatedSince ...int) {
	// If the description only has one component (either a summary or body),
	// write just that text without any header. If it has both, the summary
	// should be written as a header with a trailing '#'.
	hasBody := desc.HasContent()
	hasSummary := desc.HasSummary()

	if hasSummary {
		if hasBody {
			ctx.Fmt("// # %s\n//\n", capitalize(desc.Summary))
		} else {
			ctx.Fmt("// %s\n", capitalize(desc.Summary))
		}
	}

	if hasBody {
		lines := fixCommentBlock(desc.Content)
		for _, line := range lines {
			ctx.Fmt("// %s\n", line)
		}
	}

	// If the caller provided a version from which this item was deprecated,
	// include a deprecation notice for godoc at the end of the doc comment.
	switch len(deprecatedSince) {
	case 0:
		return
	case 1:
		version := deprecatedSince[0]
		if version == 0 {
			return
		}

		if hasBody || hasSummary {
			// Include a blank separator line.
			ctx.String("//\n")
		}
		ctx.Fmt("// Deprecated: This item was deprecated in version %d.\n", version)
	default:
		panic("more than one deprecatedSince value provided")
	}
}

// writeEnum writes code (type definition, constants, Stringer implementation)
// for the given Wayland protocol enum. The caller should ensure that the
// provided enum has not been ignored by the user via `-ignore`.
func writeEnum(ctx *ctx, path path, enum meta.Enum, iface meta.Interface) {
	// Write the type declaration for this enum.
	writeDescription(ctx, enum.Description)
	ctx.Fmt(
		"type %s%s %s\n\n",
		pascalCase(iface.Name), pascalCase(enum.Name), enum.Type(),
	)

	ctx.Fmt(
		"const %s%sSince int = %d\n\n",
		pascalCase(iface.Name), pascalCase(enum.Name),
		enum.Since,
	)

	// Write the enum constants and an implementation of fmt.Stringer.
	writeEnumEntries(ctx, enum, iface)
	writeEnumStringer(ctx, path, enum, iface)
}

// writeEnumEntries writes constants for each of the given Wayland protocol
// enum's entries.
func writeEnumEntries(ctx *ctx, enum meta.Enum, iface meta.Interface) {
	ctx.String("const (\n")
	for _, entry := range enum.Entries {
		var summary string
		if entry.Summary != "" {
			summary = fmt.Sprintf("// %s", capitalize(entry.Summary))
		}

		writeDescription(ctx, entry.Description, entry.DeprecatedSince)
		ctx.Fmt(
			"%s%s%s %s%s = %s %s\n",
			pascalCase(iface.Name), pascalCase(enum.Name), pascalCase(entry.Name),
			pascalCase(iface.Name), pascalCase(enum.Name),
			entry.Value,
			summary,
		)

		if entry.Since > 0 {
			ctx.Fmt(
				"%s%s%sSince int = %d\n",
				pascalCase(iface.Name), pascalCase(enum.Name), pascalCase(entry.Name),
				entry.Since,
			)
		}
	}
	ctx.String(")\n\n")
}

// writeEnumStringer writes an implementation of fmt.Stringer for the given
// Wayland protocol enum.
func writeEnumStringer(ctx *ctx, path path, enum meta.Enum, iface meta.Interface) {
	strgen := stringer{
		ctx:   ctx,
		path:  path,
		enum:  enum,
		iface: iface,
	}
	strgen.Generate()
}

// writeInterface writes all of the code associated with the given Wayland
// protocol interface (type definition, enums, requests, etc). The caller should
// ensure that the provided interface has not been ignored by the user via
// `-ignore`.
func writeInterface(ctx *ctx, path path, iface meta.Interface) {
	writeInterfaceType(ctx, iface)

	if len(iface.Events) > 0 {
		writeInterfaceDispatcher(ctx, path, iface)
		writeInterfaceErrorStr(ctx, path, iface)
		writeInterfaceListenerType(ctx, path, iface)
	}

	for _, enum := range iface.Enums {
		path := path.Enum(enum)
		if ctx.ShouldIgnore(path) {
			continue
		}
		writeEnum(ctx, path, enum, iface)
	}

	for i, req := range iface.Requests {
		path := path.Request(req)
		if ctx.ShouldIgnore(path) {
			continue
		}
		writeRequest(ctx, path, i, req, iface)
	}
}

// writeInterfaceDispatcher writes a function to parse and dispatch events for
// the given Wayland protocol interface.
func writeInterfaceDispatcher(ctx *ctx, path path, iface meta.Interface) {
	// Determine and write the number of file descriptor arguments in each
	// event.
	var fds []string
	anyFd := false
	for _, event := range iface.Events {
		numFd := 0
		for _, arg := range event.Args {
			if arg.Type == meta.TypeFd {
				numFd += 1
				anyFd = true
			}
		}
		fds = append(fds, strconv.Itoa(numFd))
	}

	if anyFd {
		ctx.Fmt(
			"var _%s_fd = [...]int{%s}\n",
			pascalCase(iface.Name), strings.Join(fds, ","),
		)
	}

	// Write the dispatch method.
	//
	// The opcode and number of file descriptors should both be valid since they
	// are checked via a previous call to numFds in the core Display code.
	var fdCloser string = "return nil"
	if anyFd {
		fdCloser = `for _, f := range fd {
                        if err := unix.Close(f); err != nil {
                            return err
                        }
                    }
                    return nil`
	}
	ctx.Fmt(
		`func dispatch%[1]s(obj %[2]s, op uint16, msg []byte, fd []int) error {
            listenerAny := obj.GetListener()
            if listenerAny == nil {
                %[3]s
            }
            listener := listenerAny.(%[1]sListener)

            switch op {
        `,
		pascalCase(iface.Name), ctx.wlIdent("Object"), fdCloser,
	)
	for i, event := range iface.Events {
		path := path.Event(event)
		if ctx.ShouldIgnore(path) {
			continue
		}

		ctx.Fmt(
			"case %d: return dispatch%s%s(obj, listener, msg, fd)\n",
			i,
			pascalCase(iface.Name),
			pascalCase(event.Name),
		)
	}
	ctx.String("}\nreturn nil\n}\n\n")

	// Write the numFds method.
	var fdGetter string = "0"
	if anyFd {
		fdGetter = fmt.Sprintf("_%s_fd[op]", pascalCase(iface.Name))
	}
	ctx.Fmt(
		`func numFds%[1]s(op uint16) (int, error) {
            if op >= %[2]d {
                return 0, fmt.Errorf("%%w: %%d", %[3]s, op)
            }
            return %[4]s, nil
        }

        `,
		pascalCase(iface.Name),
		len(iface.Events),
		ctx.wlIdent("ErrInvalidOpcode"),
		fdGetter,
	)

	// Write the individual case dispatcher functions.
	for _, event := range iface.Events {
		u := unmarshaler{
			ctx:   ctx,
			path:  path.Event(event),
			iface: iface,
			event: event,
		}
		u.Generate()
	}
}

// writeInterfaceErrorStr writes the errorStr function for the given Wayland
// protocol interface.
func writeInterfaceErrorStr(ctx *ctx, path path, iface meta.Interface) {
	hasError := false
	for _, enum := range iface.Enums {
		if enum.Name == "error" {
			hasError = true
			break
		}
	}

	if hasError {
		ctx.Fmt(
			`func errorStr%[1]s(code uint32) string {
                return %[1]sError(code).String()
            }

            `,
			pascalCase(iface.Name),
		)
	} else {
		ctx.Fmt(
			`func errorStr%[1]s(code uint32) string {
                return fmt.Sprintf("invalid %[1]sError(%%d)", code)
            }

            `,
			pascalCase(iface.Name),
		)
	}
}

// writeInterfaceListenerType writes an interface definition for the given
// Wayland protocol interface's event handlers.
func writeInterfaceListenerType(ctx *ctx, path path, iface meta.Interface) {
	ctx.Fmt(
		"type %sListener interface {\n",
		pascalCase(iface.Name),
	)

	// Write the method signature for each event in the interface.
	for i, event := range iface.Events {
		path := path.Event(event)
		if ctx.ShouldIgnore(path) {
			continue
		}

		hasDescription := !event.Description.Empty()

		// Add 1 extra blank line of space around this method if it has a
		// doc comment.
		if hasDescription && i > 0 {
			ctx.Byte('\n')
		}
		writeInterfaceListenerSignature(ctx, path, event, iface)
		if hasDescription && i < len(iface.Events)-1 {
			ctx.Byte('\n')
		}
	}

	ctx.String("}\n\n")
}

// writeInterfaceListenerSignature writes the method signature for a single
// event in the Go listener interface for a Wayland protocol interface.
func writeInterfaceListenerSignature(ctx *ctx, path path, event meta.Event, iface meta.Interface) {
	var args []string

	writeDescription(ctx, event.Description, event.DeprecatedSince)
	ctx.Fmt("%s(", pascalCase(event.Name))

	for _, arg := range event.Args {
		path := path.Arg(arg)

		var argType string
		switch arg.Type {
		case meta.TypeInt:
			if arg.Enum != "" {
				argType = ctx.identEnum(path, iface, arg)
			} else {
				argType = "int32"
			}
		case meta.TypeUint:
			if arg.Enum != "" {
				argType = ctx.identEnum(path, iface, arg)
			} else {
				argType = "uint32"
			}
		case meta.TypeFixed:
			argType = "float64"
		case meta.TypeString:
			argType = "string"
		case meta.TypeObject:
			if arg.Interface != "" {
				argType = ctx.ident(path, arg.Interface)
			} else {
				argType = ctx.wlIdent("Object")
			}
		case meta.TypeNewId:
			if arg.Interface == "" {
				die(path, errNewIdNoIface)
			}
			argType = ctx.ident(path, arg.Interface)
		case meta.TypeArray:
			argType = "[]byte"
		case meta.TypeFd:
			argType = "int"
		}

		argName := fixKeyword(camelCase(arg.Name))
		args = append(args, fmt.Sprintf("%s %s", argName, argType))
	}

	ctx.Fmt("%s)\n", strings.Join(args, ","))
}

// writeInterfaceType writes a struct definition and methods for the given
// Wayland protocol interface.
func writeInterfaceType(ctx *ctx, iface meta.Interface) {
	// Write the type definition for the interface.
	writeDescription(ctx, iface.Description)
	ctx.Fmt(
		"type %s %s\n\n",
		pascalCase(iface.Name), ctx.wlIdent("Object"),
	)

	// Write the interface description.
	if len(iface.Events) > 0 {
		ctx.Fmt(
			`// Note: Do not modify this variable.
            var %[1]sInterface = %[2]s{
            Dispatch: dispatch%[1]s,
            NumFd: numFds%[1]s,
            ErrorStr: errorStr%[1]s,
            Name: "%[3]s",
        }

        `,
			pascalCase(iface.Name),
			ctx.wlIdent("Interface"),
			ctx.opts.namespace+"_"+iface.Name,
		)
	} else {
		ctx.String("// Note: Do not modify this variable.\n")
		ctx.Fmt(
			"var %[1]sInterface = %[2]s{Name: \"%[3]s\"}\n\n",
			pascalCase(iface.Name), ctx.wlIdent("Interface"), iface.Name,
		)
	}

	// Write the Destroy method (if needed) for this interface.
	hasDestructor := false
	for _, req := range iface.Requests {
		if req.Type == meta.ReqDestructor {
			hasDestructor = true
			break
		}
	}
	if !hasDestructor {
		ctx.Fmt(
			`// Destroy renders the %[1]s inert and prepares to recycle its ID.
            func (o *%[1]s) Destroy() {
                obj := (*%[2]s)(o)
                obj.Destroy()
            }

            `,
			pascalCase(iface.Name), ctx.wlIdent("Object"),
		)
	}

	// Write the SetListener method (if needed) for this interface.
	if len(iface.Events) > 0 {
		ctx.Fmt(
			`// SetListener sets the event listener for the %s. Overwriting an
        // existing listener is illegal and will result in a panic.
        func (o *%[1]s) SetListener(listener %[1]sListener) {
            obj := (*%[2]s)(o)
            obj.SetListener(listener)
        }

        `,
			pascalCase(iface.Name), ctx.wlIdent("Object"),
		)
	}
}

// writePackage writes the package header for the given Wayland protocol, as
// well as all of the necessary imports for the generated code.
func writePackage(ctx *ctx) {
	var imports = [...]string{
		"encoding/binary",
		"fmt",
		"math",
		"",
		"golang.org/x/sys/unix",
	}

	ctx.Fmt("package %s\n\n", ctx.opts.namespace)

	ctx.String("import (\n")
	for _, pkg := range imports {
		if pkg == "" {
			ctx.Byte('\n')
		} else {
			ctx.Fmt("\"%s\"\n", pkg)
		}
	}
	ctx.String(")\n\n")

	ctx.String("var _ = binary.NativeEndian\n")
	ctx.String("var _ = fmt.Errorf\n")
	ctx.String("var _ = math.Float32frombits\n")
	ctx.String("var _ = unix.Close\n\n")
}

// writeRequest writes a method to prepare and send the given Wayland protocol
// request. The caller should ensure that the provided request has not been
// ignored by the user via `-ignore`.
func writeRequest(ctx *ctx, path path, opcode int, req meta.Request, iface meta.Interface) {
	// This is enforced by libwayland's scanner implementation.
	if req.Name == "destroy" && req.Type != meta.ReqDestructor {
		die(path, "destroy request should be destructor type")
	}

	writeDescription(ctx, req.Description, req.DeprecatedSince)

	m := marshaler{
		ctx:    ctx,
		path:   path,
		iface:  iface,
		req:    req,
		opcode: opcode,
	}
	m.Generate()
}
