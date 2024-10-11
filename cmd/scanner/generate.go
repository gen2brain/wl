package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// TODO: Attempt to transform Wayland identifiers to qualified Go ones.
// TODO: Use doc comment [links] to reference other Go types.

var errNewIdNoIface = errors.New("new_id without interface in arg")

// generate attempts to generate formatted Go source code for the given Wayland
// protocol.
func generate(proto meta.Protocol, opts genOptions) ([]byte, error) {
	ctx := ctx{
		buf:     bytes.Buffer{},
		proto:   proto,
		opts:    opts,
		imports: make(map[string]bool),
	}
	path := newPath(proto)

	// Write code for each interface in the protocol. Strip out the namespace
	// from each interface's name.
	for _, iface := range proto.Interfaces {
		path := path.Interface(iface)
		if ctx.opts.ignores[iface.Name] {
			continue
		}

		name, ok := strings.CutPrefix(iface.Name, ctx.opts.namespace+"_")
		if !ok {
			fail(path, "interface in wrong namespace")
		}
		iface.Name = name

		w := ifaceWriter{
			ctx:   &ctx,
			path:  path,
			iface: iface,
		}

		w.Generate()
	}

	// Write the header for the source file (copyright, doc comment, package.)
	pkgBuf := bytes.Buffer{}
	writeCopyright(&pkgBuf, proto.Copyright)
	writePackage(&pkgBuf, ctx)

	pkgBuf.Write(ctx.buf.Bytes())

	src, err := format.Source(pkgBuf.Bytes())
	if err != nil {
		return ctx.buf.Bytes(), fmt.Errorf("format source: %w", err)
	}
	return src, nil
}

// writeCopyright writes the copyright notice of a Wayland protocol to the top
// of a Go source file.
func writeCopyright(b *bytes.Buffer, copyright string) {
	lines := removeCommonIndentation(copyright)
	for _, line := range lines {
		b.WriteString("// ")
		b.WriteString(line)
		b.WriteByte('\n')
	}

	// Include a newline after the comment so that it cannot be interpreted as
	// a doc comment for the package.
	b.WriteByte('\n')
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
		lines := removeCommonIndentation(desc.Content)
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

// writePackage writes the package header for the given Wayland protocol, as
// well as all of the necessary imports for the generated code.
func writePackage(b *bytes.Buffer, ctx ctx) {
	b.WriteString(fmt.Sprintf("package %s\n\n", ctx.opts.namespace))

	// Determine which imports are needed.
	var imports []string
	for namespace := range ctx.imports {
		pkg, ok := ctx.opts.imports[namespace]
		if !ok {
			fail("no import path for namespace", namespace)
		}
		imports = append(imports, pkg)
	}

	// Write the import statement.
	if ctx.importFmt {
		imports = append(imports, "fmt")
	}
	numImports := len(imports)

	switch numImports {
	case 0:
		// No imports. This should never happen, since everything other than the
		// base Wayland protocol will at least import wl.
		return
	case 1:
		b.WriteString(fmt.Sprintf("import \"%s\"\n\n", imports[0]))
	default:
		// Split the necessary packages between the standard library and
		// external packages so that they can be separated with a blank line.
		var ext, std []string
		for _, pkg := range imports {
			if strings.Contains(pkg, ".") {
				ext = append(ext, pkg)
			} else {
				std = append(std, pkg)
			}
		}

		b.WriteString("import (\n")
		for _, pkg := range std {
			b.WriteString(fmt.Sprintf("\"%s\"\n", pkg))
		}
		b.WriteByte('\n')
		for _, pkg := range ext {
			b.WriteString(fmt.Sprintf("\"%s\"\n", pkg))
		}
		b.WriteString(")\n\n")
	}
}
