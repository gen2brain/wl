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

		w := ifaceWriter{
			ctx:   &ctx,
			path:  path,
			iface: iface,
		}

		w.Generate()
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
