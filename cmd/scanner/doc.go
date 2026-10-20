package main

import (
	"regexp"
	"strings"
	"unicode"

	"codeberg.org/tesselslate/wl/meta"
)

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

// Doc writes a formatted Go doc comment with the contents of d to the output
// buffer.
//
// A deprecation version for the protocol item to which d is attached may be
// optionally provided, which will append a deprecation notice to the resulting
// doc comment.
func (c *Ctx) Doc(d meta.Description, deprecated ...int) {
	hasContent, hasSummary := d.HasContent(), d.HasSummary()

	if hasSummary {
		c.docSummary(c.docLinks(d.Summary, !hasContent), hasContent)

		// Write a blank line between the summary (header) and main content.
		if hasContent {
			c.Str("//\n")
		}
	}
	if hasContent {
		c.docContent(c.docLinks(d.Content, true))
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

// docLinks transforms s to convert identifiers for Wayland protocol items into
// Go doc links. When link == false, docLinks will use Go-style identifiers
// instead (i.e. assuming c.namespace == "wl", wl_shm -> Shm).
//
// docLinks does not convert any references to Wayland protocol interfaces in
// other namespaces into doc links for 2 reasons:
//
//  1. Links to other packages require them to be imported. This can create
//     import cycles.
//  2. When a doc link would refer to a request or enum in another package,
//     it is not possible to determine which of the two it refers to, and thus
//     which identifier to use (requests are `Iface.Req`, while enums are
//     `IfaceEnum`.)
//
// See [identRegexp] for more details on how the matching works.
func (c *Ctx) docLinks(s string, link bool) string {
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

		var iface, member string
		l, r := sm[1], sm[5]
		if sm[2] != "" {
			iface = sm[2]
			member = sm[3]
		} else {
			iface = sm[4]
		}

		namespace, item, _ := strings.Cut(iface, "_")
		if namespace != c.opts.Namespace {
			return m
		}

		var s string
		if member != "" {
			iface, ok := c.ifaces[iface]
			if !ok {
				return m
			}

			typ, ok := iface[member]
			if !ok {
				return m
			}

			switch typ {
			case itemEnum:
				s = pascal(item) + pascal(member)
			case itemReq:
				s = pascal(item) + "." + pascal(member)
			case itemEvent:
				s = pascal(item) + "Listener." + pascal(member)
			default:
				panic("invalid item type")
			}
		} else {
			s = pascal(item)
		}

		if link {
			s = "[" + s + "]"
		}
		return l + s + r
	})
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
