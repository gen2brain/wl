package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"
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

// camelCase transforms the given name from snake_case to camelCase and ensures
// that it does not return a Go keyword (e.g. interface).
//
// See [keywordFixes] for the output if name is a Go keyword.
func camelCase(name string) string {
	if name, ok := keywordFixes[name]; ok {
		return name
	}

	parts := strings.Split(name, "_")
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

// capitalize changes the first word of summary to be capitalized as long as it
// does not contain an underscore.
func capitalize(summary string) string {
	underscore := strings.Index(summary, "_")
	space := strings.Index(summary, " ")
	if underscore != -1 && underscore < space {
		return summary
	}

	// Capitalize the first word.
	firstRune := true
	summary = strings.Map(func(r rune) rune {
		if firstRune {
			firstRune = false
			return unicode.ToTitle(r)
		} else {
			return r
		}
	}, summary)
	return summary
}

// fail prints the provided error message to the console and exits with code 1.
func fail(msg ...any) {
	fmt.Fprintln(os.Stderr, msg...)
	os.Exit(1)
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

// removeCommonIndentation splits block into lines, removes the largest common
// whitespace prefix from each line, and returns the result.
func removeCommonIndentation(block string) []string {
	lines := strings.Split(strings.ReplaceAll(block, "\t", " "), "\n")

	// Remove leading and trailing blank lines.
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	// Determine the largest common whitespace prefix.
	n := 0

outer:
	for n = 0; len(lines) > 0; n += 1 {
		for _, line := range lines {
			if len(line) == 0 {
				// Blank line. Skip.
				continue
			}

			if n >= len(line) || line[n] != ' ' {
				break outer
			}
		}
	}

	// Remove the common whitespace prefix from all lines.
	for i, line := range lines {
		if len(line) >= n {
			lines[i] = line[n:]
		}
	}
	return lines
}
