package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
)

// enumWriter generates code for a single Wayland protocol enum.
type enumWriter struct {
	ctx   *ctx
	path  path
	iface meta.Interface
	enum  meta.Enum
}

// Generate writes the code for the given Wayland protocol enum, including all
// constants and an implementation of [fmt.Stringer].
func (w *enumWriter) Generate() {
	w.writeType()
	w.writeEntries()
	w.writeStringer()
}

// smallestType returns the name of the smallest unsigned integer type which
// can fit values up to an including `n`.
func (w *enumWriter) smallestType(n int) string {
	if n <= math.MaxUint8 {
		return "uint8"
	} else if n <= math.MaxUint16 {
		return "uint16"
	} else if n <= math.MaxUint32 {
		return "uint32"
	}

	// Even uint32 support is probably overkill for enum strings.
	fail(w.path, "enum string names too large")
	panic("unreachable")
}

// writeEntries writes constants for each of the entries of the given Wayland
// protocol enum.
func (w *enumWriter) writeEntries() {
	typeName := pascalCase(w.iface.Name) + pascalCase(w.enum.Name)

	// Define all constants in one const block.
	w.ctx.String("const (\n")

	// Write each constant.
	for _, entry := range w.enum.Entries {
		var summary string
		if entry.Summary != "" {
			summary = fmt.Sprintf("// %s", capitalize(entry.Summary))
		}

		writeDescription(w.ctx, entry.Description, entry.DeprecatedSince)
		w.ctx.Fmt(
			"%s%s %s = %s %s\n",
			typeName,
			pascalCase(entry.Name),
			typeName,
			entry.Value,
			summary,
		)
	}

	// Close the const block.
	w.ctx.String(")\n\n")
}

// writeStringer writes an implementation of [fmt.Stringer] for the given
// Wayland protocol enum.
func (w *enumWriter) writeStringer() {
	// All of the Stringer implementations make use of fmt.Sprintf.
	w.ctx.importFmt = true

	if w.enum.Bitfield {
		w.writeStringerBitfield()
		return
	}

	// Check if the contiguous strategy can be used.
	// There must be an entry for each value in [0, len(w.enum.Entries))
	found := make(map[int64]bool)
	for _, entry := range w.enum.Entries {
		val, err := strconv.ParseInt(entry.Value, 0, 32)
		if err != nil {
			fail(w.path.Entry(entry), "parse value:", entry.Value)
		}

		found[val] = true
	}
	for i := range len(w.enum.Entries) {
		if !found[int64(i)] {
			// Enum values are not contiguous - generate the [fmt.Stringer]
			// implementation using the discontiguous strategy.
			w.writeStringerDiscont()
			return
		}
	}

	// Enum values are contiguous - generate the [fmt.Stringer] implementation
	// using the contiguous strategy.
	w.writeStringerCont()
}

// writeStringerBitfield writes an implementation of [fmt.Stringer] for the
// given Wayland protocol enum which prints out the hexadecimal representation
// of the value.
func (w *enumWriter) writeStringerBitfield() {
	typeName := pascalCase(w.iface.Name) + pascalCase(w.enum.Name)

	w.ctx.Fmt(
		`func (v %[1]s) String() string {
            return fmt.Sprintf("%[1]s(%%x)", uint32(v))
        }

        `,
		typeName,
	)
}

// writeStringerCont writes an implementation of [fmt.Stringer] for the given
// Wayland protocol enum by generating an array of names.
//
// writeStringerCont may only be used when the enum consists of one contiguous
// run of values from [0, n].
func (w *enumWriter) writeStringerCont() {
	typeName := pascalCase(w.iface.Name) + pascalCase(w.enum.Name)

	var builder strings.Builder
	indices := make([]int, 0, len(w.enum.Entries))

	// Write one string constant containing the names of each enum entry. Build
	// an array of indices for each name in the string, adding a final value
	// equal to the length of the string (used for slicing in the generated
	// String method.)
	for _, entry := range w.enum.Entries {
		indices = append(indices, builder.Len())
		builder.WriteString(entry.Name)
	}
	indices = append(indices, builder.Len())
	w.ctx.Fmt(
		"const str%s = \"%s\"\n\n",
		typeName,
		builder.String(),
	)

	// Write an array of integers containing the indices of each name in the
	// string, in addition to the final value containing the length of the
	// combined string in its entirety.
	indicesStr := make([]string, 0, len(w.enum.Entries))
	for _, index := range indices {
		indicesStr = append(indicesStr, strconv.Itoa(index))
	}
	w.ctx.Fmt(
		"var idx%s = [...]%s{%s}\n\n",
		typeName,
		w.smallestType(builder.Len()),
		strings.Join(indicesStr, ","),
	)

	// Write the String method to implement fmt.Stringer.
	w.ctx.Fmt(
		`func (v %[1]s) String() string {
            if v < 0 || v >= %[1]s(len(idx%[1]s)-1) {
                return fmt.Sprintf("%[1]s(%%d)", v)
            }
            return str%[1]s[idx%[1]s[v]:idx%[1]s[v+1]]
        }

        `,
		typeName,
	)
}

// writeStringerDiscont writes an implementation of [fmt.Stringer] for the given
// Wayland protocol enum by generating a map of values to names.
//
// writeStrongerDiscont should only be used when writeStringerCont is not a
// valid option, i.e. the enum does not consist of one contiguous run of values
// from [0, n].
func (w *enumWriter) writeStringerDiscont() {
	typeName := pascalCase(w.iface.Name) + pascalCase(w.enum.Name)

	type index struct {
		pos, len int
	}

	// Write one string constant containing the names of each enum entry. Build
	// a map of indices and lengths for each name in the string.
	var builder strings.Builder
	indices := make(map[string]index)
	for _, entry := range w.enum.Entries {
		indices[entry.Value] = index{builder.Len(), len(entry.Name)}
		builder.WriteString(entry.Name)
	}
	w.ctx.Fmt(
		"const str%s = \"%s\"\n\n",
		typeName,
		builder.String(),
	)

	// Write a map containing the substring for each entry. Ensure that the
	// generated map has a consistent order between runs by sorting the keys.
	indicesStr := make([]string, 0, len(w.enum.Entries))
	mapIter(indices, func(value string, index index) {
		indicesStr = append(indicesStr, fmt.Sprintf(
			"%s: str%s[%d:%d]",
			value,
			typeName,
			index.pos,
			index.pos+index.len,
		))
	})
	w.ctx.Fmt(
		"var map%s = map[%[1]s]string{%[2]s}\n\n",
		typeName,
		strings.Join(indicesStr, ","),
	)

	// Write the String method to implement fmt.Stringer.
	w.ctx.Fmt(
		`func (v %[1]s) String() string {
            if str, ok := map%[1]s[v]; ok {
                return str
            }
            return fmt.Sprintf("%[1]s(%%d)", v)
        }

        `,
		typeName,
	)
}

// writeType writes a Go type declaration for the given Wayland protocol enum.
func (w *enumWriter) writeType() {
	ifaceName := pascalCase(w.iface.Name)
	enumName := pascalCase(w.enum.Name)

	writeDescription(w.ctx, w.enum.Description)
	w.ctx.Fmt(
		"type %s%s %s\n\n",
		ifaceName,
		enumName,
		w.enum.Type(),
	)
}
