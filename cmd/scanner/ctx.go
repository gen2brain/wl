package main

import (
	"bytes"
	"fmt"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
)

// ctx contains all shared state used during code generation for a given
// Wayland protocol.
type ctx struct {
	buf   bytes.Buffer
	proto meta.Protocol
	opts  genOptions

	imports   map[string]bool
	importFmt bool
}

// path contains the "path" for which code is currently being generated (i.e.
// interface -> [event|request|enum] -> [arg|entry])
type path []string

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

// ArgType returns the qualified name of the Go type which represents the given
// Wayland message argument.
func (c *ctx) ArgType(path path, iface meta.Interface, arg meta.Arg) string {
	switch arg.Type {
	case meta.TypeInt:
		if arg.Enum == "" {
			return "int32"
		} else {
			return c.IdentEnum(path, iface, arg)
		}
	case meta.TypeUint:
		if arg.Enum == "" {
			return "uint32"
		} else {
			return c.IdentEnum(path, iface, arg)
		}
	case meta.TypeFixed:
		return "float64"
	case meta.TypeString:
		return "string"
	case meta.TypeObject:
		if arg.Interface == "" {
			return c.WlIdent("Object")
		} else {
			return c.Ident(path, arg.Interface)
		}
	case meta.TypeNewId:
		if arg.Interface == "" {
			return c.WlIdent("Object")
		} else {
			return c.Ident(path, arg.Interface)
		}
	case meta.TypeArray:
		return "[]byte"
	case meta.TypeFd:
		return "int"
	}

	panic("unreachable")
}

// Ident returns the qualified identifier for the given item in any Wayland
// protocol package (e.g. wl, xdg).
func (c *ctx) Ident(path path, ident string) string {
	namespace, parts, ok := strings.Cut(ident, "_")
	if !ok {
		fail(path, "identifier without namespace:", ident)
	}

	if namespace == c.opts.namespace {
		return pascalCase(parts)
	} else {
		c.imports[namespace] = true
		return namespace + "." + pascalCase(parts)
	}
}

// IdentEnum returns the qualified identifier for the given Wayland protocol
// enum, as specified by the `enum` field of an XML <arg /> element.
func (c *ctx) IdentEnum(path path, iface meta.Interface, arg meta.Arg) string {
	enum := arg.Enum

	// If there is no dot operator, the specified enum is a member of the
	// interface this event/request argument belongs to.
	if !strings.Contains(enum, ".") {
		return pascalCase(iface.Name) + pascalCase(arg.Enum)
	}

	// If there is a dot operator, we need to first get the fully qualified
	// identifier for the interface to which the specified enum belongs.
	ifaceName, enumName, _ := strings.Cut(arg.Enum, ".")
	return c.Ident(path, ifaceName) + pascalCase(enumName)
}

// WlIdent returns the qualified identifier for the given item in the wl
// package.
//
// If code is being generated for the base Wayland protocol, this function is
// a no-op, otherwise, the identifier is prefixed with `wl.`
func (c *ctx) WlIdent(ident string) string {
	if c.opts.namespace != "wl" {
		c.imports["wl"] = true
		return "wl." + ident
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
	// This method should only be called by fmt.Fprintln (see [fail]), so we
	// want to append a colon to separate the path from whatever follows.
	return strings.Join(p, ".") + ":"
}
