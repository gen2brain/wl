package main

import (
	"fmt"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
	_ "codeberg.org/tesselslate/wl/wire"
)

// EventCtx contains shared state retained throughout code generation for a
// single event dispatcher case.
//
// The following variables are available for the generated code:
//
//   - S (Listener)
//   - O ([*wire.Object])
//   - M ([wire.Message])
//   - D (bool)
type EventCtx struct {
	*IfaceCtx

	evt    *meta.Event // Event for which a dispatcher case is being generated
	pascal string      // PascalCase version of the event name
}

// Event writes the code to unmarshal and dispatch a single event.
func (c *IfaceCtx) Event(e *meta.Event) {
	ec := EventCtx{
		IfaceCtx: c,
		evt:      e,
		pascal:   pascal(e.Name),
	}

	ec.Unmarshaler()
}

// Unmarshaler writes the code to unmarshal and dispatch a single event.
func (c *EventCtx) Unmarshaler() {
	checks := c.boundsChecks()
	objCount := c.count(meta.TypeObject)

	if objCount > 0 {
		c.Fmt("B := make([]uint32, 0, %d)\n", objCount)
		c.Fmt("J := make([]*wire.Object, 0, %d)\n", objCount)
	}

	// TODO: Improve FD bounds checks.
	objI, fdI := 0, 0
	args := make([]string, 0, len(c.evt.Args))
	dbg := make([]string, 0, len(c.evt.Args))
	for i, arg := range c.evt.Args {
		if checks[i] != 0 {
			c.Fmt(
				"if err := M.BoundsCheck(%d); err != nil {\nreturn err\n}\n",
				checks[i],
			)
		}

		name := camel(arg.Name)
		switch arg.Type {
		case meta.TypeInt:
			if arg.Enum == "" {
				c.Fmt("%s := M.ReadInt()\n", name)
				dbg = append(dbg, name)
			} else {
				typ, ok := c.identEnum(arg.Enum)
				if !ok {
					exitf("failed to resolve enum %q", arg.Enum)
				}
				c.Fmt("%s := %s(M.ReadInt())\n", name, typ)
				dbg = append(dbg, fmt.Sprintf("int32(%s)", name))
			}

			args = append(args, name)
		case meta.TypeUint:
			if arg.Enum == "" {
				c.Fmt("%s := M.ReadUint()\n", name)
				dbg = append(dbg, name)
			} else {
				typ, ok := c.identEnum(arg.Enum)
				if !ok {
					exitf("failed to resolve enum %q", arg.Enum)
				}
				c.Fmt("%s := %s(M.ReadUint())\n", name, typ)
				dbg = append(dbg, fmt.Sprintf("uint32(%s)", name))
			}

			args = append(args, name)
		case meta.TypeFixed:
			c.Fmt("%s := M.ReadFixed()\n", name)

			args = append(args, name)
			dbg = append(dbg, name)
		case meta.TypeString:
			c.Fmt(
				"%s, err := M.ReadString()\nif err != nil {\nreturn err\n}\n",
				name,
			)

			args = append(args, name)
			dbg = append(dbg, name)
		case meta.TypeObject:
			c.Str("B = append(B, M.ReadUint())\n")

			if arg.Interface == "" {
				args = append(args, fmt.Sprintf("N[%d]", objI))
			} else {
				ident, ok := c.GoIface(arg.Interface)
				if !ok {
					exitf("failed to resolve interface %q", arg.Interface)
				}

				args = append(args, fmt.Sprintf(
					"wire.Wrap[%s](N[%d])",
					ident, objI,
				))
			}
			dbg = append(dbg, fmt.Sprintf("N[%d]", objI))
			objI += 1
		case meta.TypeNewId:
			ident, ok := c.GoIface(arg.Interface)
			if !ok {
				exitf("failed to resolve interface %q", arg.Interface)
			}
			c.Fmt("%s, _%s := wire.ReadNewId[%s](O.Conn(), M, O)\n", name, name, ident)

			args = append(args, fmt.Sprintf("%s", name))
			dbg = append(dbg, fmt.Sprintf("_%s", name))
		case meta.TypeArray:
			c.Fmt(
				"%s, err := M.ReadArray()\nif err != nil {\nreturn err\n}\n",
				name,
			)

			args = append(args, name)
			dbg = append(dbg, name)
		case meta.TypeFd:
			c.Fmt("%s := M.Fd[%d]\n", name, fdI)

			args = append(args, name)
			dbg = append(dbg, name)
			fdI += 1
		}
	}

	if objCount > 0 {
		c.Str("N, err := wire.Lookup(O.Conn(), B, J)\n")
		c.Str("if err != nil {\nreturn err\n}\n")
	}

	c.Fmt("F := S.%s\n", pascal(c.evt.Name))
	c.Fmt(
		"if D {\nwire.DebugEvent(O, F == nil, %q, %s)\n}\n",
		c.evt.Name, strings.Join(dbg, ","),
	)
	c.Fmt(
		"if F != nil {\nreturn F(wire.Wrap[%s](O), %s)\n}\n",
		c.IfaceCtx.pascal, strings.Join(args, ","),
	)
}

// boundsChecks calculates and returns a list of sizes to pass to calls to
// [wire.Message.BoundsCheck] for each argument in the event.
//
// A size of 0 means that no bounds check is required, as a previous check
// covers the given argument.
func (c *EventCtx) boundsChecks() []int {
	sizes := make([]int, len(c.evt.Args))

	i := 0
	for i < len(c.evt.Args) {
		size, end := c.bcRun(i)
		sizes[i] = size
		i = end
	}

	return sizes
}

// bcRun calculates a bounds check "run" (i.e. a consecutive sequence of
// fixed-size data which can be collapsed into a single bounds check.)
//
// The returned size indicates the number which should be provided to
// BoundsCheck before reading the nth argument from the event.
//
// The returned end indicates the index of the argument which will need a call
// to BoundsCheck before being read. It is possible for end == len(c.evt.Args),
// in which case no more bounds checks are required.
func (c *EventCtx) bcRun(n int) (size int, end int) {
	for end = n; end < len(c.evt.Args); end += 1 {
		switch c.evt.Args[end].Type {
		case meta.TypeFd:
			// File descriptors take no space.
		case meta.TypeInt, meta.TypeUint, meta.TypeFixed, meta.TypeObject, meta.TypeNewId:
			// Fixed size arguments which do not end a run.
			size += 4
		case meta.TypeString, meta.TypeArray:
			// Strings and arrays still have a fixed size header, but represent
			// the end of the run as they contain variable-size data.
			size += 4
			return size, end + 1
		}
	}
	return size, end
}

// count returns the number of arguments with type t.
func (c *EventCtx) count(t meta.Type) int {
	n := 0
	for _, arg := range c.evt.Args {
		if arg.Type == t {
			n += 1
		}
	}
	return n
}
