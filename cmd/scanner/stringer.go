package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// stringer contains various pieces of state used for generating an
// implementation of fmt.Stringer for a Wayland protocol enum.
//
// Two of the three strategies employed by golang.org/x/tools/cmd/stringer
// may be used to generate the implementation.
type stringer struct {
	ctx   *ctx
	path  path
	enum  meta.Enum
	iface meta.Interface
}

// Generate generates and writes unformatted Go source code to implement
// fmt.Stringer for a Wayland protocol enum.
//
// If the given enum is a bitfield, then the generated String() method will
// simply print out its value in hexadecimal form for easy reading. Otherwise,
// one of two strategies will be employed:
//
//   - If the given enum consists of one contiguous run of values from [0, n],
//     then an array of indices will be used.
//   - Otherwise, a map of strings will be used.
//
// There is no special strategy for multiple contiguous runs because it is not
// particularly common (and requires more complicated code generation.)
func (s *stringer) Generate() {
	if s.enum.Bitfield {
		s.genBitfield()
		return
	}

	// Check if the contiguous strategy can be used.
	// There must be an entry for each value in [0, len(s.enum.Entries))
	found := make(map[int]bool)
	for _, entry := range s.enum.Entries {
		x, err := strconv.ParseInt(entry.Value, 0, 32)
		if err != nil {
			die(s.path.Entry(entry), "parse value:", entry)
		}

		found[int(x)] = true
	}

	for i := range len(s.enum.Entries) {
		if !found[i] {
			// Missing value - generate using discontiguous strategy.
			s.genDiscontiguous()
			return
		}
	}

	// All values present - generate using contiguous strategy.
	s.genContiguous()
}

// genBitfield implements fmt.Stringer for bitfield enums by simply printing
// out a hexadecimal representation of their value.
func (s *stringer) genBitfield() {
	s.ctx.Fmt(
		`func (x %[1]s%[2]s) String() string {
            return fmt.Sprintf("%[1]s%[2]s(%%x)", uint32(x))
        }

        `,
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
	)
}

// genContiguous implements fmt.Stringer by generating an array of indices used
// to take a substring from one large string containing the names of each enum
// entry.
//
// This strategy may only be used when the enum consists of one contiguous run
// of values from [0, n].
func (s *stringer) genContiguous() {
	var builder strings.Builder
	var indices []int

	for _, entry := range s.enum.Entries {
		indices = append(indices, builder.Len())
		builder.WriteString(entry.Name)
	}
	indices = append(indices, builder.Len())

	// Write the single string containing the names of each entry.
	s.ctx.Fmt(
		"const _%s%s_str = \"%s\"\n",
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
		builder.String(),
	)

	// Write an array of integers containing the indices of each name in the
	// string.
	var indicesStrings []string
	for _, index := range indices {
		indicesStrings = append(indicesStrings, strconv.Itoa(index))
	}
	indicesArray := fmt.Sprintf(
		"[...]%s{%s}",
		smallestType(builder.Len()), strings.Join(indicesStrings, ","),
	)

	s.ctx.Fmt(
		"var _%s%s_idx = %s\n\n",
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
		indicesArray,
	)

	// Write the String() method to implement fmt.Stringer.
	s.ctx.Fmt(
		`func (x %[1]s%[2]s) String() string {
            if x < 0 || x >= %[1]s%[2]s(len(_%[1]s%[2]s_idx)-1) {
                return fmt.Sprintf("%[1]s%[2]s(%%d)", x)
            }
            return _%[1]s%[2]s_str[_%[1]s%[2]s_idx[x]:_%[1]s%[2]s_idx[x+1]]
        }

        `,
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
	)
}

// genDiscontiguous implements fmt.Stringer by generating a map of
// value -> string for each entry of the given enum.
//
// This strategy should only be used when the continuous strategy can not be
// used.
func (s *stringer) genDiscontiguous() {
	type index struct {
		idx, len int
	}

	var builder strings.Builder
	indices := make(map[string]index)

	for _, entry := range s.enum.Entries {
		indices[entry.Value] = index{
			idx: builder.Len(),
			len: len(entry.Name),
		}
		builder.WriteString(entry.Name)
	}

	// Write the single string containing the names of each entry.
	s.ctx.Fmt(
		"const _%s%s_str = \"%s\"\n",
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
		builder.String(),
	)

	// Write a map containing a substring for each entry. Sort the keys in order
	// to have a constant iteration order so that the generated code does not
	// change between runs.
	var indicesStrings []string
	mapIter(indices, func(value string, index index) {
		indicesStr := fmt.Sprintf(
			"%s: _%s%s_str[%d:%d]",
			value,
			pascalCase(s.iface.Name), pascalCase(s.enum.Name),
			index.idx, index.idx+index.len,
		)
		indicesStrings = append(indicesStrings, indicesStr)
	})
	indicesMap := fmt.Sprintf(
		"map[%s%s]string{%s}",
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
		strings.Join(indicesStrings, ","),
	)

	s.ctx.Fmt(
		"var _%s%s_map = %s\n\n",
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
		indicesMap,
	)

	// Write the String() method to implement fmt.Stringer.
	s.ctx.Fmt(
		`func (x %[1]s%[2]s) String() string {
            if str, ok := _%[1]s%[2]s_map[x]; ok {
                return str
            }
            return fmt.Sprintf("%[1]s%[2]s(%%d)", x)
        }

        `,
		pascalCase(s.iface.Name), pascalCase(s.enum.Name),
	)
}
