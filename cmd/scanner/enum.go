package main

import (
	_ "fmt"
	"math"
	"strconv"

	"codeberg.org/tesselslate/wl/meta"
)

// EnumCtx contains shared state retained throughout code generation for a
// single Wayland protocol enum.
type EnumCtx struct {
	*IfaceCtx

	enum   *meta.Enum // Enum for which code is being generated
	pascal string     // PascalCase version of the enum name
}

// Enum writes all of the code for a given [meta.Enum], including the type
// definition, constant values, and an implementation of [fmt.Stringer].
func (c *IfaceCtx) Enum(e *meta.Enum) {
	ec := EnumCtx{
		IfaceCtx: c,
		enum:     e,
		pascal:   pascal(e.Name),
	}

	ec.Type()
	ec.Constants()
	ec.Stringer()
}

// Type writes the type definition for the enum.
func (c *EnumCtx) Type() {
	c.Doc(c.enum.Description)
	c.Fmt(
		"type %s%s %s\n\n",
		c.IfaceCtx.pascal, c.pascal, c.enum.Type(),
	)
}

// Entry writes the constant for a single enum entry.
func (c *EnumCtx) Entry(e *meta.Entry) {
	c.Fmt(
		"%[1]s%[2]s%[3]s %[1]s%[2]s = %[4]s",
		c.IfaceCtx.pascal, c.pascal, pascal(e.Name), e.Value,
	)
}

// Constants writes the constants for the enum.
func (c *EnumCtx) Constants() {
	c.Str("const (\n")
	for _, entry := range c.enum.Entries {
		// If the doc comment will need multiple lines, it should be placed
		// on the line before the constant, rather than placing it after the
		// constant.
		desc := entry.Description
		multi := isMultiline(desc, entry.DeprecatedSince)

		if multi {
			c.Byte('\n')
			c.Doc(desc, entry.DeprecatedSince)
			c.Entry(&entry)
			c.Byte('\n')
		} else {
			c.Entry(&entry)
			if desc.Empty() {
				c.Byte('\n')
			} else {
				c.Doc(desc, entry.DeprecatedSince)
			}
		}
	}
	c.Str(")\n\n")
}

// Stringer writes an [fmt.Stringer] implementation for the enum.
func (c *EnumCtx) Stringer() {
	// Bitfield enums have their own simple Stringer implementation.
	if c.enum.Bitfield {
		c.stringerBitfield()
		return
	}

	// Check if the contiguous implementation can be used, where all of the
	// enum values are from 0 to N without any gaps.
	found := make(map[int64]struct{})
	for _, entry := range c.enum.Entries {
		val, err := strconv.ParseInt(entry.Value, 0, 32)
		if err != nil {
			exitf("failed to parse enum value: %s", entry.Value)
		}

		found[val] = struct{}{}
	}
	for i := range len(c.enum.Entries) {
		if _, ok := found[int64(i)]; !ok {
			c.stringerDiscont()
			return
		}
	}

	c.stringerCont()
}

// stringerBitfield writes an [fmt.Stringer] implementation for the enum,
// assuming that enum is a bitfield.
func (c *EnumCtx) stringerBitfield() {
	c.Fmt(
		`func (v %[1]s%[2]s) String() string {
			return wire.FmtEnumUint("%[1]s%[2]s", uint32(v))
		}

		`, c.IfaceCtx.pascal, c.pascal,
	)
}

// stringerCont writes an [fmt.Stringer] implementation for the enum, assuming
// that all enum values are contiguous from 0 to N.
func (c *EnumCtx) stringerCont() {
	indices := c.stringerLiteral()
	idxType := smallestType(indices[len(indices)-1])

	c.Fmt(
		"var idx%s%s = [...]%s{",
		c.IfaceCtx.pascal, c.pascal, idxType,
	)
	for _, idx := range indices {
		c.Fmt("%d,", idx)
	}
	c.Str("}\n\n")

	c.Fmt(
		`func (v %[1]s) String() string {
			if v < 0 || v >= %[1]s(len(idx%[1]s)-1) {
				return wire.FmtEnumInt("%[1]s", int32(v))
			}
			return str%[1]s[idx%[1]s[v]:idx%[1]s[v+1]]
		}

		`, c.IfaceCtx.pascal+c.pascal,
	)
}

// stringerDiscont writes an [fmt.Stringer] implementation for the enum, without
// any assumptions as to the values of the enum.
func (c *EnumCtx) stringerDiscont() {
	indices := c.stringerLiteral()

	c.Fmt(
		"var map%[1]s%[2]s = map[%[1]s%[2]s]string{",
		c.IfaceCtx.pascal, c.pascal,
	)
	for i := range len(c.enum.Entries) {
		val := c.enum.Entries[i].Value
		c.Fmt(
			"%s: str%s%s[%d:%d],",
			val, c.IfaceCtx.pascal, c.pascal, indices[i], indices[i+1],
		)
	}
	c.Str("}\n\n")

	c.Fmt(
		`func (v %[1]s) String() string {
			if str, ok := map%[1]s[v]; ok {
				return str
			}
			return wire.FmtEnumInt("%[1]s", int32(v))
		}

		`, c.IfaceCtx.pascal+c.pascal,
	)
}

// stringerLiteral writes a single string literal containing the name of each
// enum entry back to back and returns a slice of the starting index of each
// name in the literal, with the length of the string as the last value.
func (c *EnumCtx) stringerLiteral() []int {
	c.Fmt(
		"const str%s%s = \"",
		c.IfaceCtx.pascal, c.pascal,
	)

	indices := make([]int, 0, len(c.enum.Entries))
	l := 0
	for _, entry := range c.enum.Entries {
		c.Str(entry.Name)
		indices = append(indices, l)
		l += len(entry.Name)
	}
	c.Str("\"\n\n")
	indices = append(indices, l)

	return indices
}

// smallestType returns the name of the smallest unsigned integer type which can
// fit values up to and including n.
func smallestType(n int) string {
	if n <= math.MaxUint8 {
		return "uint8"
	} else if n <= math.MaxUint16 {
		return "uint16"
	} else if n <= math.MaxUint32 {
		return "uint32"
	} else {
		return "uint64"
	}
}
