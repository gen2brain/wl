package main

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"unicode"

	"github.com/tesselslate/wl/meta"
)

// ctx contains all shared state used during code generation for a given
// Wayland protocol.
type ctx struct {
	buf   bytes.Buffer
	proto meta.Protocol
	opts  genOptions
}

// path contains the "path" for which code is currently being generated (i.e.
// interface -> [event|request|enum] -> ...)
type path []string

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
//
// TODO: Attempt to clean up Wayland protocol identifiers (e.g. wl_display) to
// instead correspond to their Go names.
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

// writeEnum writes unformatted Go source code for the given Wayland protocol
// enum. The caller should ensure that the provided enum has not been ignored by
// the user via `-ignore`.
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

// writeEnumEntries writes unformatted Go source code to declare constants for
// each of the given Wayland protocol enum's entries.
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

// writeEnumStringer writes unformatted Go source code to implement fmt.Stringer
// for the given Wayland protocol enum.
func writeEnumStringer(ctx *ctx, path path, enum meta.Enum, iface meta.Interface) {
	strgen := stringer{
		ctx:   ctx,
		path:  path,
		enum:  enum,
		iface: iface,
	}
	strgen.Generate()
}

// writeEvent writes unformatted Go source code for the given Wayland protocol
// event. The caller should ensure that the provided event has not been ignored
// by the user via `-ignore`.
func writeEvent(ctx *ctx, path path, event meta.Event, iface meta.Interface) {
	// TODO
}

// writeInterface writes unformatted Go source code for the given Wayland
// protocol interface. The caller should ensure that the provided interface has
// not been ignored by the user via `-ignore`.
func writeInterface(ctx *ctx, path path, iface meta.Interface) {
	writeInterfaceType(ctx, path, iface)

	for _, enum := range iface.Enums {
		path := path.Enum(enum)
		if ctx.ShouldIgnore(path) {
			continue
		}
		writeEnum(ctx, path, enum, iface)
	}

	for _, event := range iface.Events {
		path := path.Event(event)
		if ctx.ShouldIgnore(path) {
			continue
		}
		writeEvent(ctx, path, event, iface)
	}

	for _, req := range iface.Requests {
		path := path.Request(req)
		if ctx.ShouldIgnore(path) {
			continue
		}
		writeRequest(ctx, path, req, iface)
	}
}

// writeInterfaceType writes a struct definition and methods for the given
// Wayland protocol interface.
func writeInterfaceType(ctx *ctx, path path, iface meta.Interface) {
	// TODO: template
}

// writePackage writes the package header for the given Wayland protocol, as
// well as all of the necessary imports for the generated code.
func writePackage(ctx *ctx) {
	// TODO: import wl package for other namespaces
	var imports = [...]string{
		"encoding/binary",
		"errors",
		"fmt",
		"math",
	}

	ctx.Fmt("package %s\n\n", ctx.opts.namespace)

	ctx.String("import (\n")
	for _, pkg := range imports {
		ctx.Fmt("\"%s\"\n", pkg)
	}
	ctx.String(")\n\n")

	// TODO: Only import used packages. This works to silence unused package
	// errors, but it would be better to just not import packages if they aren't
	// required by the protocol we are generating code for.
	ctx.String("var _ = binary.NativeEndian\n")
	ctx.String("var _ = errors.New\n")
	ctx.String("var _ = fmt.Errorf\n")
	ctx.String("var _ = math.Float32frombits\n\n")
}

// writeRequest generates unformatted Go source code for the given Wayland
// protocol request. The caller should ensure that the provided request has not
// been ignored by the user via `-ignore`.
func writeRequest(ctx *ctx, path path, req meta.Request, iface meta.Interface) {
	// TODO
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
