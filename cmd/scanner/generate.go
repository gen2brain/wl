package main

import (
	"bytes"
	"fmt"
	"go/format"
	"go/token"
	"regexp"
	"strings"
	"unicode"

	"codeberg.org/tesselslate/wl/meta"
)

// Ctx contains shared state retained throughout code generation.
type Ctx struct {
	buf   bytes.Buffer  // Output buffer
	proto meta.Protocol // Protocol
	opts  Opts          // Generation options

	// imports contains the set of all namespaces which need to be imported.
	imports map[string]bool
}

// identRegexp is a regular expression for finding identifiers for Wayland
// protocol items in documentation in order to replace them with doc links.
//
// It matches the following kinds of patterns, placing each dot/double-colon
// delimited element into a capturing group:
//
//  1. wl_surface
//  2. wl_surface.attach
//  3. wl_surface::attach
//
// The first element *must* contain an underscore after at least one lowercase
// letter. Both elements must be comprised entirely of lowercase English letters
// and underscores.
//
// The identifier as a whole must be preceded by a space or an opening
// parenthesis, bracket, or brace (or be located at the beginning of a line.)
//
// The identifier as a whole must be followed by a space, period (with no
// following letter/underscore), comma, semicolon, *single* colon, or a closing
// parenthesis, bracket, or brace (or be located at the end of a line.)
//
// The leading and trailing characters are also captured to ensure that the
// string can be reconstructed without deleting them.
//
// TODO: Handle request names followed by parentheses.
var identRegexp = regexp.MustCompile(
	`(?m)([\s\(\[\{]|^)(?:(?:([a-z]+_[a-z_]+)(?:\.|::)([a-z_]+))|([a-z]+_[a-z_]+))([,;\s\)\]\}]|$|(?::[^:]|:$)|(?:\.[^a-z_]|\.$))`,
)

// Ident attempts to resolve ident to a Go identifier. If used == false, any
// necessary imports will be marked as unused (i.e. `_ "package"`) to allow
// doc links to work correctly, unless they are marked as used elsewhere.
//
// ident is assumed to follow the typical convention for Wayland protocols,
// where the first "element" of its name (before the first underscore) is its
// namespace.
func (c *Ctx) Ident(ident string, used bool) (string, bool) {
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

	if used {
		c.Use(namespace)
	} else {
		c.UseDoc(namespace)
	}
	return namespace + "." + pascal(item), true
}

// FixIdents transforms s to convert identifiers for Wayland protocol items into
// Go doc links. When link == false or it is not possible to unambiguously
// determine the doc link to use, FixIdents will use Go-style identifiers
// instead.
//
// See [identRegexp] for more details on how the matching works.
func (c *Ctx) FixIdents(s string, link bool) string {
	return identRegexp.ReplaceAllStringFunc(s, func(m string) string {
		// The regex has 5 capturing groups:
		//
		//  1. leading characters
		//  2. interface (multi-part identifier)
		//  3. item (multi-part identifier)
		//  4. interface (single-part identifier)
		//  5. trailing characters
		sm := identRegexp.FindStringSubmatch(m)
		if len(sm) != 6 {
			exitf("invalid regex match (got %d submatches, expected 6)", len(sm))
		}
		l, r := sm[1], sm[5]

		if sm[2] != "" {
			// TODO: Figure out a way to reliably determine the type of protocol
			// item this identifier is referring to be able to generate the
			// correct doc link.
			return m
		} else {
			if c.opts.NoForeignDoc {
				namespace, _, _ := strings.Cut(sm[4], "_")
				if namespace != c.opts.Namespace {
					return m
				}
			}
			ident, ok := c.Ident(sm[4], false)
			if ok {
				if link {
					return fmt.Sprintf("%s[%s]%s", l, ident, r)
				} else {
					return fmt.Sprintf("%s%s%s", l, ident, r)
				}
			} else {
				return m
			}
		}
	})
}

// Use marks namespace as needed in the generated code.
func (c *Ctx) Use(namespace string) {
	c.imports[namespace] = true
}

// UseDoc marks namespace as needed for doc links in the generated code.
func (c *Ctx) UseDoc(namespace string) {
	used := c.imports[namespace]
	c.imports[namespace] = used || false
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

	// Otherwise, write a multi-line import statement. In this case, there may
	// be imports which are needed for doc comment links but not actually used
	// in any code.
	type Import struct {
		Name string
		Used bool
	}

	imports := []Import{{wireImport, true}}
	for namespace, used := range c.imports {
		path, ok := c.opts.Imports[namespace]
		if !ok {
			exitf("unknown namespace: %q", namespace)
		}

		imports = append(imports, Import{path, used})
	}

	c.Str("import (\n")
	for _, line := range imports {
		if line.Used {
			c.Fmt("%q\n", line.Name)
		} else {
			c.Fmt("_ %q\n", line.Name)
		}
	}
	c.Str(")\n\n")
}

// Doc writes a formatted Go doc comment with the contents of d to the output
// buffer.
//
// A deprecation version for the protocol item to which d is attached may be
// optionally provided, which will append a deprecation notice to the resulting
// doc comment.
func (c *Ctx) Doc(d meta.Description, deprecated ...int) {
	hasContent, hasSummary := d.HasContent(), d.HasSummary()

	if hasSummary {
		c.docSummary(c.FixIdents(d.Summary, !hasContent), hasContent)

		// Write a blank line between the summary (header) and main content.
		if hasContent {
			c.Str("//\n")
		}
	}
	if hasContent {
		c.docContent(c.FixIdents(d.Content, true))
	}

	if len(deprecated) == 1 && deprecated[0] != 0 {
		// Write a blank line between the documentation and deprecation notice.
		if hasSummary || hasContent {
			c.Str("//\n")
		}

		c.Fmt("// Deprecated: Since version %d.\n", deprecated[0])
	}
}

// docContent writes s to the output buffer as (part of) a formatted Go doc
// comment.
func (c *Ctx) docContent(s string) {
	lines := strings.Split(strings.ReplaceAll(s, "\t", " "), "\n")

	// Remove leading and trailing empty lines.
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	if len(lines) == 0 {
		return
	}
	indent := commonIndent(lines)

	for _, line := range lines {
		if line != "" {
			c.Fmt("// %s\n", line[indent:])
		} else {
			c.Str("//\n")
		}
	}
}

// docSummary writes s to the output buffer as (part of) a formatted Go doc
// comment.
//
// If s is a header to a larger doc comment, it is formatted as a header in the
// comment (i.e. prepended with a '#'.)
func (c *Ctx) docSummary(s string, header bool) {
	c.Str("// ")
	if header {
		c.Str("# ")
	}

	// Capitalize the first word if it does not appear to be an identifier for
	// a Wayland protocol item.
	words := strings.Split(s, " ")
	if len(words) == 0 {
		exitf("empty summary")
	}
	if !strings.Contains(words[0], "_") && !strings.Contains(words[0], ".") {
		words[0] = capitalize(words[0])
	}

	c.Str(strings.Join(words, " "))
	c.Byte('\n')
}

// Generate attempts to generate code for proto.
func Generate(proto meta.Protocol, opts Opts) ([]byte, error) {
	ctx := Ctx{proto: proto, opts: opts, imports: make(map[string]bool)}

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

// capitalize changes the first letter of word to title case.
func capitalize(word string) string {
	first := true
	return strings.Map(func(r rune) rune {
		if first {
			first = false
			return unicode.ToTitle(r)
		} else {
			return r
		}
	}, word)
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

// commonIndent determines the longest common whitespace prefix for all of the
// given lines.
func commonIndent(lines []string) int {
	// Determine the longest shared whitespace prefix, skipping empty lines.
	indent := 0

	for ; ; indent += 1 {
		for _, line := range lines {
			if len(line) == 0 {
				continue
			}

			if indent >= len(line) || line[indent] != ' ' {
				return indent
			}
		}
	}
}

// isMultiline reports whether or not the given description will require
// multiple lines of output.
func isMultiline(d meta.Description, deprecated ...int) bool {
	c, s := d.HasContent(), d.HasSummary()
	if c && s {
		return true
	}
	if len(deprecated) == 1 && (c || s) {
		return true
	}

	return strings.IndexByte(d.Content, '\n') != -1
}
