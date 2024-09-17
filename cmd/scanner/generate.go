package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"strconv"
	"strings"
	"unicode"

	"github.com/tesselslate/wl/meta"
)

// TODO: Attempt to transform Wayland identifiers to qualified Go ones.
// TODO: Use doc comment [links] to reference other Go types.
// TODO: Only import used packages
// TODO: Figure out alternative to unix.Close.
//
// TODO: Perform bounds checks and optimize generated code
//   - Perform all bounds checks upfront
//   - Determine array length ahead of time where possible (for requests)
//   - Check if bounds checks are eliminated properly with binary.NativeEndian

// ctx contains all shared state used during code generation for a given
// Wayland protocol.
type ctx struct {
	buf   bytes.Buffer
	proto meta.Protocol
	opts  genOptions
}

// path contains the "path" for which code is currently being generated (i.e.
// interface -> [event|request|enum] -> [arg|entry])
type path []string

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
		fmt.Println(string(ctx.buf.Bytes()))
		return nil, fmt.Errorf("format source: %w", err)
	}
	return src, nil
}

// writeCopyright writes the copyright notice of a Wayland protocol to the top
// of a Go source file.
func writeCopyright(ctx *ctx) {
	text := ctx.proto.Copyright
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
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
		// The body of a description consists of character data inside its XML
		// element. Each line can have an arbitrary amount of indentation, but
		// we want to preserve nested indentation (e.g. for lists.)
		//
		// We assume that the first line of the description content will have
		// the level of indentation that we would like to strip away from every
		// line.
		//
		// Description bodies will tend to have blank lines at their start or
		// end, so those must also be removed.
		lines := strings.Split(strings.ReplaceAll(desc.Content, "\t", ""), "\n")

		// Remove the first line if it is blank.
		if len(lines) == 0 {
			return
		}
		if strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}

		// Remove the last line if it is blank.
		if len(lines) == 0 {
			return
		}
		if strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}

		indent := take(lines[0], func(c rune) bool {
			return unicode.IsSpace(c)
		})

		for _, line := range lines {
			line = strings.TrimPrefix(line, indent)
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

		ctx.Fmt("case %d:\n", i)
		writeInterfaceDispatcherCase(ctx, path, event, iface)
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
                return 0, fmt.Errorf("invalid opcode %%d", op)
            }
            return %[3]s, nil
        }

        `,
		pascalCase(iface.Name), len(iface.Events), fdGetter,
	)
}

// writeInterfaceDispatcherCase writes the code for a single event (switch case)
// in a dispatcher method for a Wayland protocol interface.
func writeInterfaceDispatcherCase(ctx *ctx, path path, event meta.Event, iface meta.Interface) {
	// There are four arguments available (although only three are relevant):
	//
	//   - obj  wl.Object   The object the event is being processed for
	//   - op   uint16      The opcode of the event
	//   - msg  []byte      The raw bytes of the message sent over the wire
	//   - fd   []int       The file descriptors sent with the message (if any)

	// If the event has no arguments, call the user handler immediately.
	if len(event.Args) == 0 {
		ctx.Fmt("listener.%s()\n", pascalCase(event.Name))
		return
	}

	// Write the code to extract each argument from the raw message.
	fd := 0
	ctx.Fmt("n := 8\n")
	for _, arg := range event.Args {
		path := path.Arg(arg)

		switch arg.Type {
		case meta.TypeInt:
			ctx.Fmt(
				`%s := int32(binary.NativeEndian.Uint32(msg[n:]))
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeUint:
			ctx.Fmt(
				`%s := binary.NativeEndian.Uint32(msg[n:])
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeFixed:
			ctx.Fmt(
				`%s := float64(binary.NativeEndian.Uint32(msg[n:])) / 256.0
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeString:
			ctx.Fmt(
				`%[1]s_Len := binary.NativeEndian.Uint32(msg[n:])
                %[1]s_LenRound := (%[1]s_Len + 3) & ^uint32(0x3)
                %[1]s := string(msg[n+4:n+3+int(%[1]s_Len)])
                n += 4 + int(%[1]s_LenRound)
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeObject:
			ctx.Fmt(
				`%s, ok := obj.GetDisplay().GetObject(binary.NativeEndian.Uint32(msg[n:]))
                if !ok {
                    return errors.New("object arg does not exist")
                }
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeNewId:
			if arg.Interface == "" {
				die(path, errNewIdNoIface)
			} else {
				ctx.Fmt(
					`%[1]s := obj.MakeChild(binary.NativeEndian.Uint32(msg[n:]), &%[2]sInterface)
                    n += 4
                    `,
					fixKeyword(camelCase(arg.Name)),
					ctx.ident(path, arg.Interface),
				)
			}
		case meta.TypeArray:
			ctx.Fmt(
				`%[1]s_Len := binary.NativeEndian.Uint32(msg[n:])
                %[1]s_LenRound := (%[1]s_Len + 3) & ^uint32(0x3)
                %[1]s := msg[n+4:n+4+int(%[1]s_Len)]
                n += 4 + int(%[1]s_LenRound)
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeFd:
			ctx.Fmt(
				"%s := fd[%d]\n",
				fixKeyword(camelCase(arg.Name)), fd,
			)
			fd += 1
		}
	}

	// Call the user-provided event listener.
	var args []string

	ctx.Fmt("listener.%s(", pascalCase(event.Name))
	for _, arg := range event.Args {
		switch arg.Type {
		case meta.TypeFixed, meta.TypeString, meta.TypeArray, meta.TypeFd:
			args = append(args, fixKeyword(camelCase(arg.Name)))
		case meta.TypeInt, meta.TypeUint:
			if arg.Enum != "" {
				args = append(
					args,
					fmt.Sprintf(
						"%s(%s)",
						ctx.identEnum(path, iface, arg),
						fixKeyword(camelCase(arg.Name)),
					),
				)
			} else {
				args = append(args, fixKeyword(camelCase(arg.Name)))
			}
		case meta.TypeObject, meta.TypeNewId:
			if arg.Interface != "" {
				args = append(
					args,
					fmt.Sprintf(
						"%s(%s)",
						ctx.ident(path, arg.Interface),
						fixKeyword(camelCase(arg.Name)),
					),
				)
			} else {
				args = append(args, fixKeyword(camelCase(arg.Name)))
			}
		}
	}

	ctx.Fmt("%s)\n", strings.Join(args, ","))

	// If this event is a destructor, then the object must be destroyed.
	if event.Type == meta.ReqDestructor {
		ctx.String("obj.Destroy()\n")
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
		"errors",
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
	ctx.String("var _ = errors.New\n")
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

	// Write the method signature.
	var args []string
	var ret *meta.Arg
	numFd := 0
	for _, arg := range req.Args {
		path := path.Arg(arg)

		// new_id arguments require special handling, since they will either:
		//   a. Not have an argument (just a return value)
		//   b. Require two arguments (interface, version)
		if arg.Type == meta.TypeNewId {
			if ret != nil {
				die(path, "second new_id arg")
			}
			ret = &arg

			if arg.Interface == "" {
				argName := fixKeyword(camelCase(arg.Name))
				args = append(
					args,
					fmt.Sprintf("%sInterface *%s", argName, ctx.wlIdent("Interface")),
				)
				args = append(
					args,
					fmt.Sprintf("%sVersion uint32", argName),
				)
			}

			continue
		}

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
		case meta.TypeArray:
			argType = "[]byte"
		case meta.TypeFd:
			argType = "int"
			numFd += 1
		}

		argName := fixKeyword(camelCase(arg.Name))
		args = append(args, fmt.Sprintf("%s %s", argName, argType))
	}
	writeDescription(ctx, req.Description, req.DeprecatedSince)
	if ret != nil {
		var retType string
		if ret.Interface == "" {
			retType = ctx.wlIdent("Object")
		} else {
			retType = ctx.ident(path, ret.Interface)
		}

		ctx.Fmt(
			"func (o *%s) %s(%s) %s {\n",
			pascalCase(iface.Name), pascalCase(req.Name),
			strings.Join(args, ","), retType,
		)
	} else {
		ctx.Fmt(
			"func (o *%s) %s(%s) {\n",
			pascalCase(iface.Name), pascalCase(req.Name),
			strings.Join(args, ","),
		)
	}

	// Write the method body. libwayland has a hard limit of 4096 bytes for
	// messages (including the header).
	ctx.String("var _buf [4096]byte\n")
	if numFd == 0 {
		ctx.String("var _fd [0]int\n")
	} else {
		// numFd will be reused to count the indices into which file descriptors
		// should be placed.
		ctx.Fmt("var _fd [%d]int\n", numFd)
		numFd = 0
	}

	// Put each individual argument into the buffer.
	ctx.String("n := 8\n\n")
	for _, arg := range req.Args {
		switch arg.Type {
		case meta.TypeInt:
			ctx.Fmt(
				`binary.NativeEndian.PutUint32(_buf[n:], uint32(%[1]s))
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeUint:
			var u32str string
			if arg.Enum == "" {
				u32str = fmt.Sprintf("%s", fixKeyword(camelCase(arg.Name)))
			} else {
				u32str = fmt.Sprintf("uint32(%s)", fixKeyword(camelCase(arg.Name)))
			}
			ctx.Fmt(
				`binary.NativeEndian.PutUint32(_buf[n:], %[1]s)
                n += 4
                `,
				u32str,
			)
		case meta.TypeFixed:
			ctx.Fmt(
				`%[1]s_Bits := math.Float32bits(float32(%[1]s / 256.0))
                binary.NativeEndian.PutUint32(_buf[n:], %[1]s_Bits)
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeString:
			ctx.Fmt(
				`binary.NativeEndian.PutUint32(_buf[n:], uint32(len(%[1]s)))
                copy(_buf[n+4:], %[1]s)
                n += 4 + ((len(%[1]s) + 4) & ^0x3)
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeObject:
			ctx.Fmt(
				`%[1]s_Id := (*%[2]s)(&%[1]s).GetId()
                binary.NativeEndian.PutUint32(_buf[n:], %[1]s_Id)
                n += 4
                `,
				fixKeyword(camelCase(arg.Name)), ctx.wlIdent("Object"),
			)
		case meta.TypeNewId:
			if arg.Interface == "" {
				ctx.Fmt(
					`
                    %[1]s := (*%[2]s)(o).GetDisplay().NewObject(0, %[1]sInterface, %[1]sVersion)
                    %[1]s_Id := %[1]s.GetId()
                    %[1]s_IfaceLen := uint32(len(%[1]sInterface.Name)) + 1
                    %[1]s_IfaceLenRound := int((%[1]s_IfaceLen + 3) & ^uint32(0x3))
                    binary.NativeEndian.PutUint32(_buf[n:], %[1]s_IfaceLen)
                    copy(_buf[n+4:], %[1]sInterface.Name)
                    binary.NativeEndian.PutUint32(_buf[n+4+%[1]s_IfaceLenRound:], %[1]sVersion)
                    binary.NativeEndian.PutUint32(_buf[n+8+%[1]s_IfaceLenRound:], %[1]s_Id)
                    n += 12 + %[1]s_IfaceLenRound
                    `,
					fixKeyword(camelCase(arg.Name)),
					ctx.wlIdent("Object"),
				)
			} else {
				ctx.Fmt(
					`
                    %[1]s_Obj := (*%[2]s)(o).MakeChild(0, &%[3]sInterface)
                    %[1]s_Id := %[1]s_Obj.GetId()
                    %[1]s := (%[3]s)(%[1]s_Obj)
                    binary.NativeEndian.PutUint32(_buf[n:], %[1]s_Id)
                    n += 4
                    `,
					fixKeyword(camelCase(arg.Name)),
					ctx.wlIdent("Object"),
					ctx.ident(path, arg.Interface),
				)
			}
		case meta.TypeArray:
			ctx.Fmt(
				`binary.NativeEndian.PutUint32(_buf[n:], uint32(len(%[1]s)))
                copy(_buf[n+4:], %[1]s)
                n += 4 + ((len(%[1]s) + 3) & ^0x3)
                `,
				fixKeyword(camelCase(arg.Name)),
			)
		case meta.TypeFd:
			ctx.Fmt(
				"_fd[%d] = %s\n",
				numFd, fixKeyword(camelCase(arg.Name)),
			)
			numFd += 1
		}
	}

	// Put the message header in the buffer and send the request.
	ctx.Fmt(
		`var _hdr = uint32((n << 16) | %[2]d)
        binary.NativeEndian.PutUint32(_buf[:], (*%[1]s)(o).GetId())
        binary.NativeEndian.PutUint32(_buf[4:], _hdr)
        (*%[1]s)(o).Enqueue(_buf[:n], _fd[:])
        `,
		ctx.wlIdent("Object"), opcode,
	)

	// If this request is a destructor, then the object must be destroyed.
	if req.Type == meta.ReqDestructor {
		ctx.String("(*Object)(o).Destroy()\n")
	}

	if ret != nil {
		ctx.Fmt("return %s\n", fixKeyword(camelCase(ret.Name)))
	}
	ctx.String("}\n\n")
}

// Byte writes a single byte to the ctx's buffer. Byte is equivalent to
// c.buf.WriteByte(b).
func (c *ctx) Byte(b byte) {
	c.buf.WriteByte(b)
}

// Fmt writes formatted text to the ctx's buffer. Fmt is equivalent to
// c.buf.WriteString(fmt.Sprintf(format, args)).
func (c *ctx) Fmt(format string, args ...any) {
	c.buf.WriteString(fmt.Sprintf(format, args...))
}

// String writes a string to the ctx's buffer. String is equivalent to
// c.buf.WriteString(str).
func (c *ctx) String(str string) {
	c.buf.WriteString(str)
}

// ShouldIgnore returns whether or not the given protocol item (interface,
// request, event, enum) should be ignored.
func (c *ctx) ShouldIgnore(p path) bool {
	switch len(p) {
	case 2: // [protocol, interface]
		ignore, ok := c.opts.ignores[p[1]]
		if ok && ignore.ignoreAll {
			return true
		}
		return false
	case 3: // [protocol, interface, enum|event|request]
		ignore, ok := c.opts.ignores[p[1]]
		if !ok {
			return false
		}

		_, ok = ignore.idents[p[2]]
		return ok
	default:
		return false
	}
}

// ident returns the qualified identifier for the given item in any Wayland
// protocol package (e.g. wl, xdg).
func (c *ctx) ident(path path, ident string) string {
	namespace, parts, ok := strings.Cut(ident, "_")
	if !ok {
		die(path, "identifier without namespace:", ident)
	}

	if namespace == c.opts.namespace {
		return pascalCase(parts)
	} else {
		return namespace + "." + pascalCase(parts)
	}
}

// identEnum returns the qualified identifier for the given Wayland protocol
// enum, as specified by the `enum` field of an XML <arg /> element.
func (c *ctx) identEnum(path path, iface meta.Interface, arg meta.Arg) string {
	enum := arg.Enum

	// If there is no dot operator, the specified enum is a member of the
	// interface this event/request argument belongs to.
	if !strings.Contains(enum, ".") {
		return pascalCase(iface.Name) + pascalCase(arg.Enum)
	}

	// If there is a dot operator, we need to first get the fully qualified
	// identifier for the interface to which the specified enum belongs.
	ifaceName, enumName, _ := strings.Cut(arg.Enum, ".")
	return c.ident(path, ifaceName) + pascalCase(enumName)
}

// wlIdent returns the qualified identifier for the given item in the wl
// package.
//
// If code is being generated for the base Wayland protocol, this function is
// a no-op, otherwise, the identifier is prefixed with `wl.`
func (c *ctx) wlIdent(ident string) string {
	if c.opts.namespace != "wl" {
		return "wl" + ident
	} else {
		return ident
	}
}

// newPath creates a new path for the given protocol.
func newPath(proto meta.Protocol) path {
	return path{proto.Name}
}

// Arg adds an event/request argument to the given path and returns the new
// extended path.
func (p path) Arg(arg meta.Arg) path {
	return append(p, arg.Name)
}

// Entry adds an enum entry to the given path and returns the new extended path.
func (p path) Entry(entry meta.Entry) path {
	return append(p, entry.Name)
}

// Enum adds an enum to the given path and returns the new extended path.
func (p path) Enum(enum meta.Enum) path {
	return append(p, enum.Name)
}

// Event adds an event to the given path and returns the new extended path.
func (p path) Event(event meta.Event) path {
	return append(p, event.Name)
}

// Interface adds an interface to the given path and returns the new extended
// path.
func (p path) Interface(iface meta.Interface) path {
	return append(p, iface.Name)
}

// Request adds a request to the given path and returns the new extended path.
func (p path) Request(req meta.Request) path {
	return append(p, req.Name)
}

// String implements fmt.Stringer.
func (p path) String() string {
	return strings.Join(p, ".") + ":"
}
