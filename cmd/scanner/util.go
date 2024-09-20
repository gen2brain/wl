package main

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/tesselslate/wl/meta"
)

// keywordFixes contains a list of Go keywords and alternative strings they can
// be replaced with (should they appear as e.g. an argument name in an event or
// request.)
var keywordFixes = map[string]string{
	// Underscore prefix
	"case":    "_case",
	"chan":    "_chan",
	"const":   "_const",
	"default": "_default",
	"defer":   "_defer",
	"else":    "_else",
	"for":     "_for",
	"go":      "_go",
	"goto":    "_goto",
	"if":      "_if",
	"import":  "_import",
	"map":     "_map",
	"range":   "_range",
	"select":  "_select",
	"struct":  "_struct",
	"switch":  "_switch",
	"var":     "_var",

	// Shortened/modified
	"break":       "brk",
	"continue":    "cont",
	"fallthrough": "fallthru",
	"func":        "fn",
	"interface":   "iface",
	"package":     "pkg",
	"return":      "ret",
	"type":        "typ",
}

// argType returns the qualified name of the Go type which represents the given
// Wayland message argument.
func argType(ctx *ctx, path path, iface meta.Interface, arg meta.Arg) string {
	switch arg.Type {
	case meta.TypeInt:
		if arg.Enum == "" {
			return "int32"
		} else {
			return ctx.identEnum(path, iface, arg)
		}
	case meta.TypeUint:
		if arg.Enum == "" {
			return "uint32"
		} else {
			return ctx.identEnum(path, iface, arg)
		}
	case meta.TypeFixed:
		return "float64"
	case meta.TypeString:
		return "string"
	case meta.TypeObject:
		if arg.Interface == "" {
			return ctx.wlIdent("Object")
		} else {
			return ctx.ident(path, arg.Interface)
		}
	case meta.TypeNewId:
		if arg.Interface == "" {
			return ctx.wlIdent("Object")
		} else {
			return ctx.ident(path, arg.Interface)
		}
	case meta.TypeArray:
		return "[]byte"
	case meta.TypeFd:
		return "int"
	}

	panic("unreachable")
}

// camelCase converts an identifier from snake_case to camelCase.
func camelCase(str string) string {
	parts := strings.Split(str, "_")
	for i, part := range parts {
		firstRune := true

		parts[i] = strings.Map(func(r rune) rune {
			if i > 0 && firstRune {
				firstRune = false
				return unicode.ToTitle(r)
			} else {
				return unicode.ToLower(r)
			}
		}, part)
	}
	return strings.Join(parts, "")
}

// capitalize changes the first letter of the string to title case as long as it
// is not part of an identifier (i.e. the first word does not have an
// underscore.)
func capitalize(str string) string {
	// Check that the first word of the string is not an identifier.
	underscore := strings.Index(str, "_")
	space := strings.Index(str, " ")

	if underscore != -1 && underscore < space {
		return str
	}

	// Change the first letter of the string to title case.
	firstRune := true

	return strings.Map(func(r rune) rune {
		if firstRune {
			firstRune = false
			return unicode.ToTitle(r)
		} else {
			return r
		}
	}, str)
}

// die prints the provided error message to the console and exits with code 1.
func die(msg ...any) {
	fmt.Println(msg...)
	os.Exit(1)
}

// fixContentBlock fixes a string acquired from within a Wayland protocol XML
// element to remove common indentation in addition to any leading and trailing
// blank lines.
//
// It is assumed that the first line of the block content will have the level of
// indentation that should be stripped away from every line.
func fixCommentBlock(block string) []string {
	lines := strings.Split(strings.ReplaceAll(block, "\t", ""), "\n")

	// Remove the first line if it is blank.
	if len(lines) == 0 {
		return nil
	}
	if strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}

	// Remove the last line if it is blank.
	if len(lines) == 0 {
		return nil
	}
	if strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	// Remove indentation which is present in all lines.
	indent := take(lines[0], func(c rune) bool {
		return unicode.IsSpace(c)
	})
	for i := range lines {
		lines[i] = strings.TrimPrefix(lines[i], indent)
	}

	return lines
}

// fixKeyword replaces the given string with a slightly modified version if it
// overlaps with a normal Go keyword, i.e. "interface" -> "iface".
func fixKeyword(str string) string {
	if kwFix, ok := keywordFixes[str]; ok {
		return kwFix
	}
	return str
}

// mapIter iterates over a map with a constant iteration order by sorting its
// keys. The provided function `f` is called for each key value pair.
func mapIter[K cmp.Ordered, V any](m map[K]V, f func(K, V)) {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	for _, k := range keys {
		f(k, m[k])
	}
}

// pascalCase converts an identifier from snake_case to PascalCase.
func pascalCase(str string) string {
	parts := strings.Split(str, "_")
	for i, part := range parts {
		firstRune := true

		parts[i] = strings.Map(func(r rune) rune {
			if firstRune {
				firstRune = false
				return unicode.ToTitle(r)
			} else {
				return unicode.ToLower(r)
			}
		}, part)
	}
	return strings.Join(parts, "")
}

// smallestType returns the name of the smallest unsigned integer type which
// can fit values up to an including `n`.
func smallestType(n int) string {
	if n <= math.MaxUint8 {
		return "uint8"
	} else if n <= math.MaxUint16 {
		return "uint16"
	} else if n <= math.MaxUint32 {
		return "uint32"
	} else {
		// Even uint32 support is probably overkill.
		panic("n too large")
	}
}

// take returns the leading substring of `str` for which `f` returned true.
// The provided function `f` is called for each character of the provided string
// until it returns false.
func take(str string, f func(rune) bool) string {
	runes := []rune(str)
	for i := 0; i < len(runes); i++ {
		if !f(runes[i]) {
			return string(runes[:i])
		}
	}

	return str
}
