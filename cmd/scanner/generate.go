package main

import (
	"bytes"
	"fmt"
	"go/format"
	"go/token"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
)

// Ctx contains shared state retained throughout code generation.
type Ctx struct {
	buf   bytes.Buffer  // Output buffer
	proto meta.Protocol // Protocol
	opts  Opts          // Generation options

	// imports contains the set of all namespaces which need to be imported.
	imports map[string]struct{}

	// ifaces contains a map of all Wayland protocol interfaces belonging to
	// proto and each of their items (requests, events, enums).
	ifaces map[string]map[string]int
}

// Item types
const (
	itemEvent = 0
	itemReq   = 1
	itemEnum  = 2
)

// GoIface attempts to transform ident (an interface name from a Wayland
// protocol definition) into a (qualified) identifier for the Go type which
// implements it. If the Go type is in another package, the returned name will
// be appropriately qualified and that package will be imported.
//
// ident is assumed to follow the typical convention for Wayland protocols,
// where the first "element" of its name (before the first underscore) is its
// namespace.
func (c *Ctx) GoIface(ident string) (string, bool) {
	namespace, item, ok := strings.Cut(ident, "_")
	if !ok {
		return "", false
	}

	// If this item is part of the namespace for which code is currently being
	// generated, it can be assumed to be in the same package.
	if namespace == c.opts.Namespace {
		for _, iface := range c.proto.Interfaces {
			if iface.Name == ident {
				return pascal(item), true
			}
		}
		return "", false
	}

	if _, ok = c.opts.Imports[namespace]; !ok {
		return "", false
	}

	c.Use(namespace)
	return namespace + "." + pascal(item), true
}

// Use marks namespace as needed in the generated code.
func (c *Ctx) Use(namespace string) {
	c.imports[namespace] = struct{}{}
}

// Byte writes a single byte to the output buffer.
func (c *Ctx) Byte(b byte) {
	_ = c.buf.WriteByte(b)
}

// Fmt writes a formatted string to the output buffer.
func (c *Ctx) Fmt(format string, a ...any) {
	_, _ = fmt.Fprintf(&c.buf, format, a...)
}

// Str writes a string to the output buffer.
func (c *Ctx) Str(s string) {
	_, _ = c.buf.WriteString(s)
}

// Copyright writes a formatted comment containing the copyright statement for
// the current protocol.
func (c *Ctx) Copyright() {
	// Write a blank line after the copyright comment to ensure it does not
	// attach to the next statement.
	c.docContent(c.proto.Copyright)
	c.Byte('\n')
}

// Package writes the package and import statement for the current protocol.
func (c *Ctx) Package() {
	c.Fmt("package %s\n\n", c.opts.Namespace)

	// If the package needs no other protocols, a one-line import statement
	// for the wire package will suffice.
	if len(c.imports) == 0 {
		c.Fmt("import %q\n\n", wireImport)
		return
	}

	imports := []string{wireImport}
	for namespace := range c.imports {
		path, ok := c.opts.Imports[namespace]
		if !ok {
			exitf("unknown namespace: %q", namespace)
		}

		imports = append(imports, path)
	}

	c.Str("import (\n")
	for _, imp := range imports {
		c.Fmt("%q\n", imp)
	}
	c.Str(")\n\n")
}

// Generate attempts to generate code for proto.
func Generate(proto meta.Protocol, opts Opts) ([]byte, error) {
	ctx := Ctx{
		proto:   proto,
		opts:    opts,
		imports: make(map[string]struct{}),
		ifaces:  genIfaces(proto),
	}

	for _, iface := range proto.Interfaces {
		ctx.Iface(&iface)
	}

	// Make a copy of the generated source, then assign a new buffer to ctx for
	// writing the package header (copyright, package name, and imports.)
	srcBuf := ctx.buf
	ctx.buf = bytes.Buffer{}

	ctx.Copyright()
	ctx.Package()

	// Copy the generated source code back into the new buffer with the package
	// header, and then format it.
	ctx.buf.Write(srcBuf.Bytes())

	// go/format is not idempotent. There are some cases where the formatting
	// changes after the first invocation (notably with bulleted lists in doc
	// comments), so just run it twice to try to resolve the issues.
	//
	// See (for example): go.dev/issue/73958
	src, err := format.Source(ctx.buf.Bytes())
	if err != nil {
		return ctx.buf.Bytes(), fmt.Errorf("fmt 1: %w", err)
	}
	src2, err := format.Source(src)
	if err != nil {
		return ctx.buf.Bytes(), fmt.Errorf("fmt 2: %w", err)
	}

	return src2, nil
}

// genIfaces generates a map of interface names to their items.
func genIfaces(p meta.Protocol) map[string]map[string]int {
	m := make(map[string]map[string]int)

	for _, iface := range p.Interfaces {
		sm := make(map[string]int)
		for _, evt := range iface.Events {
			sm[evt.Name] = itemEvent
		}
		for _, enum := range iface.Enums {
			sm[enum.Name] = itemEnum
		}
		for _, req := range iface.Requests {
			sm[req.Name] = itemReq
		}
		m[iface.Name] = sm
	}

	return m
}

// camel converts a snake_case string to camelCase.
func camel(snake string) string {
	elems := strings.Split(snake, "_")
	for i := 1; i < len(elems); i += 1 {
		elems[i] = capitalize(elems[i])
	}

	// Check that the resulting string is not a Go keyword. If it is, then
	// prepend an underscore.
	s := strings.Join(elems, "")
	if token.IsKeyword(s) {
		return "_" + s
	} else {
		return s
	}
}

// pascal converts a snake_case string to PascalCase.
func pascal(snake string) string {
	elems := strings.Split(snake, "_")
	for i := range len(elems) {
		elems[i] = capitalize(elems[i])
	}
	return strings.Join(elems, "")
}
