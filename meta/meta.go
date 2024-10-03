// Package meta provides facilities for working with Wayland protocol
// definitions written in XML.
//
// The Wayland protocol DTD (Document Type Definition) can be found in the
// upstream Wayland repository.
package meta

import (
	"encoding/xml"
	"strings"
)

const (
	TypeInt    Type = "int"
	TypeUint   Type = "uint"
	TypeFixed  Type = "fixed"
	TypeString Type = "string"
	TypeObject Type = "object"
	TypeNewId  Type = "new_id"
	TypeArray  Type = "array"
	TypeFd     Type = "fd"

	ReqDestructor string = "destructor"
)

type Protocol struct {
	Name        string      `xml:"name,attr"`
	Copyright   string      `xml:"copyright"`
	Description Description `xml:"description"`

	Interfaces []Interface `xml:"interface"`
}

type Description struct {
	Content string `xml:",chardata"`
	Summary string `xml:"summary,attr"`
}

type Interface struct {
	Name        string      `xml:"name,attr"`
	Version     int         `xml:"version,attr"`
	Description Description `xml:"description"`

	Requests []Request `xml:"request"`
	Events   []Event   `xml:"event"`
	Enums    []Enum    `xml:"enum"`
}

type Request struct {
	Name            string      `xml:"name,attr"`
	Description     Description `xml:"description"`
	Since           int         `xml:"since,attr"`
	DeprecatedSince int         `xml:"deprecated-since,attr"`

	Type string `xml:"type,attr"`
	Args []Arg  `xml:"arg"`
}

type Arg struct {
	Name        string      `xml:"name,attr"`
	Summary     string      `xml:"summary,attr"`
	Description Description `xml:"description"`

	Type      Type   `xml:"type,attr"`
	Interface string `xml:"interface,attr"`
	Enum      string `xml:"enum,attr"`
	Nullable  bool   `xml:"allow-null,attr"`
}

type Type string

type Event Request

type Enum struct {
	Name        string      `xml:"name,attr"`
	Description Description `xml:"description"`
	Since       int         `xml:"since,attr"`
	Bitfield    bool        `xml:"bitfield,attr"`

	Entries []Entry `xml:"entry"`
}

type Entry struct {
	Name            string      `xml:"name,attr"`
	Description     Description `xml:"description"`
	Summary         string      `xml:"summary,attr"`
	Since           int         `xml:"since,attr"`
	DeprecatedSince int         `xml:"deprecated-since,attr"`

	Value string `xml:"value,attr"`
}

// Parse attempts to parse a Wayland protocol definition XML.
func Parse(data []byte) (Protocol, error) {
	var proto Protocol
	if err := xml.Unmarshal(data, &proto); err != nil {
		return proto, err
	}

	// For some reason, some wayland-protocols XMLs have newlines in the middle
	// of string literals. Find and remove them.
	for i := range proto.Interfaces {
		iface := &proto.Interfaces[i]

		for i := range iface.Enums {
			fixupEnum(&iface.Enums[i])
		}
		for i := range iface.Events {
			fixupEvent(&iface.Events[i])
		}
		for i := range iface.Requests {
			fixupRequest(&iface.Requests[i])
		}
	}

	return proto, nil
}

// fixupEnum fixes summary strings for the given Enum.
func fixupEnum(enum *Enum) {
	for i := range enum.Entries {
		entry := &enum.Entries[i]

		entry.Summary = fixupString(entry.Summary)
		entry.Description.Summary = fixupString(entry.Description.Summary)
	}

	enum.Description.Summary = fixupString(enum.Description.Summary)
}

// fixupEvent fixes summary strings for the given Event.
func fixupEvent(event *Event) {
	for i := range event.Args {
		arg := &event.Args[i]

		arg.Summary = fixupString(arg.Summary)
		arg.Description.Summary = fixupString(arg.Description.Summary)
	}

	event.Description.Summary = fixupString(event.Description.Summary)
}

// fixupRequest fixes summary strings for the given Request.
func fixupRequest(req *Request) {
	fixupEvent((*Event)(req))
}

// fixupString removes any newlines and leading/trailing spaces inside XML
// string literals.
func fixupString(str string) string {
	lines := strings.Split(str, "\n")
	if len(lines) == 1 {
		// No processing is needed since there is not a newline in the middle
		// of the string.
		return str
	}

	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, " ")
}

// Empty returns whether or not this description is empty (i.e. it has neither
// a summary nor content.)
func (d Description) Empty() bool {
	return !d.HasContent() && !d.HasSummary()
}

// HasContent returns whether or not this description has any main content.
func (d Description) HasContent() bool {
	return d.Content != ""
}

// HasSummary returns whether or not this description has a summary.
func (d Description) HasSummary() bool {
	return d.Summary != ""
}

// Type returns the Go type that represents the enum. If the enum is a bitfield
// its type should be `uint32`, otherwise, it should be `int32`.
func (e Enum) Type() string {
	if e.Bitfield {
		return "uint32"
	} else {
		return "int32"
	}
}

// NumFds returns the number of file descriptor arguments contained by the
// event.
func (e Event) NumFds() int {
	numFd := 0
	for _, arg := range e.Args {
		if arg.Type == TypeFd {
			numFd += 1
		}
	}
	return numFd
}

// NumFds returns the number of file descriptor arguments contained by the
// request.
func (r Request) NumFds() int {
	return Event(r).NumFds()
}
