package main

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"unicode"

	"github.com/tesselslate/wl/meta"
)

// TODO: There are a lot of considerations for how to format comments better.
//
// - Convert identifiers from snake_case to CamelCase?
// - Handle package name? e.g. wl_surface -> wl.Surface
//   - Omit package name if in the same package
// - Avoid capitalizing certain words? (e.g. libxkbcommon)

type genCtx struct {
	buf       *bytes.Buffer
	namespace string

	iface *meta.Interface
}

// commentLength contains the length which comment lines should attempted to be
// wrapped to in the generated source code.
//
// Comments may be indented one level by formatting the source code.
const commentLength = 80

// generate attempts to produce formatted Go source code for a given Wayland
// protocol.
func generate(proto meta.Protocol, packageName string) ([]byte, error) {
	ctx := genCtx{
		buf:       &bytes.Buffer{},
		namespace: packageName,
	}

	writeProtocol(ctx, proto, packageName)
	return format.Source(ctx.buf.Bytes())
}

// camelCase converts the given string from snake_case to CamelCase.
func camelCase(ident string) string {
	parts := strings.Split(ident, "_")
	for i, part := range parts {
		first := true
		parts[i] = strings.Map(func(c rune) rune {
			if first {
				first = false
				return unicode.ToTitle(c)
			} else {
				return unicode.ToLower(c)
			}
		}, part)
	}
	return strings.Join(parts, "")
}

// capitalize returns the provided text but with the first word (if it is not an
// identifier) capitalized.
func capitalize(text string) string {
	if len(text) == 0 {
		return ""
	}

	word, _, _ := strings.Cut(text, " ")
	if strings.Contains(word, "_") {
		return text
	}

	first := true
	return strings.Map(func(c rune) rune {
		if first {
			first = false
			return unicode.ToTitle(c)
		} else {
			return unicode.ToLower(c)
		}
	}, text)
}

// fixupIdent transforms an identifier (e.g. wl_surface) from a Wayland protocol
// to remove the namespace and convert from snake_case to CamelCase.
func fixupIdent(ctx genCtx, ident string) string {
	ident, _ = strings.CutPrefix(ident, ctx.namespace+"_")
	return camelCase(ident)
}

// wrapText attempts to wrap the provided text into one or more lines with
// the given line length limit. If a word is too long to fit within the length
// limit, it will be put on its own line.
func wrapText(text string, length int) []string {
	var lines []string

	line := strings.Builder{}
	for _, word := range strings.Fields(text) {
		if len(word)+line.Len() >= length {
			lines = append(lines, line.String())
			line.Reset()
		}

		if line.Len() > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(word)
	}
	lines = append(lines, line.String())

	return lines
}

// writeDescription writes a comment with the contents of the given description.
func writeDescription(ctx genCtx, desc meta.Description) {
	// If there is a summary (which should be one short line), it should be
	// written first. If there is a longer description which follows, it should
	// be made into a header and given an extra line of spacing below.
	if desc.HasSummary() {
		summary := capitalize(desc.Summary)
		if desc.HasContent() {
			ctx.WriteFmt("// # %s\n//\n", summary)
		} else {
			ctx.WriteFmt("// %s\n", summary)
		}
	}

	if desc.HasContent() {
		lines := wrapText(desc.Content, commentLength)
		for _, line := range lines {
			ctx.WriteFmt("// %s\n", line)
		}
	}
}

// writeEnum writes unformatted Go source code for the given Wayland protocol
// enumeration.
func writeEnum(ctx genCtx, enum meta.Enum) {
	fullName := fixupIdent(ctx, ctx.iface.Name) + camelCase(enum.Name)

	// Write the description (if any) and type declaration for the enum.
	writeDescription(ctx, enum.Description)
	ctx.WriteFmt("type %s %s\n\n", fullName, enum.Type())

	if enum.Since >= 1 {
		ctx.WriteFmt(
			"const %sSince int = %d\n\n",
			fullName, enum.Since,
		)
	}

	// Write the constants for each of the enum's entries.
	//
	// First, write out all of the entries themselves. Values for `since` can be
	// written afterward in a separate group of constants.
	anySince := false
	ctx.WriteString("const (\n")
	for i, entry := range enum.Entries {
		entryName := camelCase(entry.Name)
		hasDescription := !entry.Description.Empty()

		var summary string
		if entry.Summary != "" {
			summary = fmt.Sprintf("// %s", capitalize(entry.Summary))
		}

		// If this entry has a description, then it should be given additional
		// space between other entries.
		if hasDescription {
			ctx.WriteByte('\n')
			writeDescription(ctx, entry.Description)
		}
		if entry.DeprecatedSince >= 1 {
			ctx.WriteFmt(
				"//\n// Deprecated: This entry was deprecated in version %d.\n",
				entry.DeprecatedSince,
			)
		}
		ctx.WriteFmt(
			"%s%s %s = %s %s\n",
			fullName, entryName, fullName, entry.Value, summary,
		)
		if hasDescription && i < len(enum.Entries)-1 {
			ctx.WriteByte('\n')
		}

		if entry.Since >= 1 {
			anySince = true
		}
	}

	// Write out constants for `since`.
	if anySince {
		ctx.WriteByte('\n')
		for _, entry := range enum.Entries {
			entryName := camelCase(entry.Name)

			if entry.Since >= 1 {
				ctx.WriteFmt(
					"%s%sSince int = %d\n",
					fullName, entryName, entry.Since,
				)
			}
		}
	}
	ctx.WriteString(")\n\n")
}

// writeInterface writes unformatted Go source code for the given Wayland
// protocol interface.
func writeInterface(ctx genCtx, iface meta.Interface) {
	// TODO: Requests, events

	ctx.iface = &iface
	ifaceName := fixupIdent(ctx, iface.Name)

	// Write a constant containing the interface's version.
	ctx.WriteFmt(
		"const %sVersion int = %d\n\n",
		ifaceName, iface.Version,
	)

	// Generate the code for each of the interface's enums, if any.
	for _, enum := range iface.Enums {
		writeEnum(ctx, enum)
	}
}

// writeProtocol writes unformatted Go source code for the given Wayland
// protocol.
func writeProtocol(ctx genCtx, proto meta.Protocol, packageName string) {
	// Write the protocol description (if any) and copyright/license info.
	if !proto.Description.Empty() {
		writeDescription(ctx, proto.Description)
		ctx.WriteString("//\n")
	}
	for _, line := range strings.Split(proto.Copyright, "\n") {
		line = strings.Trim(line, " \t")
		ctx.WriteFmt("// %s\n", line)
	}
	ctx.WriteFmt("package %s\n", packageName)

	// Generate the code for each of the protocol's interfaces.
	for _, iface := range proto.Interfaces {
		writeInterface(ctx, iface)
	}
}

func (ctx genCtx) WriteByte(b byte) error {
	return ctx.buf.WriteByte(b)
}

func (ctx genCtx) WriteFmt(fmtStr string, args ...any) (int, error) {
	return ctx.buf.WriteString(fmt.Sprintf(fmtStr, args...))
}

func (ctx genCtx) WriteString(str string) (int, error) {
	return ctx.buf.WriteString(str)
}
