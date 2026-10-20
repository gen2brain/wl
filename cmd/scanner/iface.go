package main

import (
	"fmt"
	"strconv"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
	_ "codeberg.org/tesselslate/wl/wire"
)

// IfaceCtx contains shared state retained throughout code generation for a
// single Wayland protocol interface.
type IfaceCtx struct {
	*Ctx

	iface     *meta.Interface // Interface for which code is being generated
	camel     string          // camelCase version of the interface name
	pascal    string          // PascalCase version of the interface name
	hasEvents bool            // Whether iface has any events
	hasError  bool            // Whether iface has an "error" enum
}

// Iface writes all of the code for a single Wayland protocol interface.
func (c *Ctx) Iface(i *meta.Interface) {
	_, name, ok := strings.Cut(i.Name, "_")
	if !ok {
		exitf("interface %q does not have namespace %q", i.Name, c.opts.Namespace)
	}

	ic := IfaceCtx{
		Ctx:       c,
		iface:     i,
		camel:     camel(name),
		pascal:    pascal(name),
		hasEvents: len(i.Events) > 0,
	}

	for _, enum := range i.Enums {
		if enum.Name == "error" {
			ic.hasError = true
			break
		}
	}

	ic.Type()
	ic.Destructor()

	if ic.hasEvents {
		ic.Events()
	}

	for op, req := range i.Requests {
		ic.Req(&req, op)
	}
	for _, enum := range i.Enums {
		ic.Enum(&enum)
	}
}

// NumFd returns a string containing a slice literal with the number of file
// descriptors associated with each event.
func (c *IfaceCtx) NumFd() string {
	if !c.hasEvents {
		return "nil"
	}

	b := strings.Builder{}
	b.WriteString("[]int{")
	for i, event := range c.iface.Events {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(int64(event.NumFds()), 10))
	}
	b.WriteString("}")
	return b.String()
}

// Type writes the type definition for the interface, including the global
// [wire.Interface] variable, the type definition itself (using [wire.Wrapper]),
// and the [wire.Type] implementation.
func (c *IfaceCtx) Type() {
	c.Doc(c.iface.Description)
	c.Fmt(
		`type %[2]s wire.Wrapper[%[1]s]

		type %[1]s struct {}

		func (%[1]s) Interface() *wire.Interface {
			return &%[1]sIface
		}

		`, c.camel, c.pascal,
	)

	errorStr := "nil"
	if c.hasError {
		errorStr = fmt.Sprintf(
			"func(v uint32) string { return %sError(v).String() }",
			c.pascal,
		)
	}

	dispatcher := "nil"
	if c.hasEvents {
		dispatcher = fmt.Sprintf("&%sListener{}", c.pascal)
	}

	c.Fmt(
		`var %[1]sIface = wire.Interface{
			Name:       "%[2]s",
			Dispatcher: %[3]s,
			ErrorStr:   %[4]s,
			NumFd:      %[5]s,
		}

		`, c.camel, c.iface.Name, dispatcher, errorStr, c.NumFd(),
	)
}

// Events writes all of the code for the events of the interface, including the
// [wire.Dispatcher] implementation and a SetListener method.
func (c *IfaceCtx) Events() {
	c.Fmt(
		`// SetListener sets the listener for events received by the [%[1]s].
		func (S *%[1]s) SetListener(l *%[1]sListener) {
			if l == nil {
				wire.Unwrap(*S).SetDispatcher(%[2]sIface.Dispatcher)
			} else {
				wire.Unwrap(*S).SetDispatcher(l)
			}
		}

		`, c.pascal, c.camel,
	)

	c.Fmt("type %sListener struct{\n", c.pascal)
	c.Str("// Unkeyed initialization is prohibited.\n_ struct{}\n")
	for _, evt := range c.iface.Events {
		if isMultiline(evt.Description, evt.DeprecatedSince) {
			c.Byte('\n')
		}
		c.Doc(evt.Description, evt.DeprecatedSince)

		c.Fmt("%s func(%s) error\n", pascal(evt.Name), c.evtSignature(evt))
	}
	c.Str("}\n\n")

	// Generate the dispatcher implementation.
	c.Fmt(
		`func (S *%sListener) Dispatch(O *wire.Object, M wire.Message, D bool) error {
			if err := M.BoundsCheck(wire.HeaderSize); err != nil {
				return err
			}
			switch M.ReadHeader().Op() {
		`, c.pascal,
	)
	for op, evt := range c.iface.Events {
		c.Fmt("case %d:\n", op)
		c.Event(&evt)
	}
	c.Str("default:\nreturn wire.ErrOpInvalid\n}\nreturn nil}\n\n")
}

// Destructor writes the generic Destroy method for an interface, if one does
// not exist.
func (c *IfaceCtx) Destructor() {
	for _, req := range c.iface.Requests {
		if req.Name == "destroy" {
			if req.Type != meta.ReqDestructor {
				exitf("request named destroy but not destructor (%s)", c.iface.Name)
			}
			return
		}
	}

	c.Fmt(
		`func (S *%s) Destroy() {
			wire.Unwrap(*S).Destroy()
		}

		`, c.pascal,
	)
}

// Req writes the method to send a given [meta.Request].
func (c *IfaceCtx) Req(r *meta.Request, opcode int) {
	args, dbgArgs, typar, ret := c.reqSignature(r)
	fd := r.NumFds()

	c.Doc(r.Description, r.DeprecatedSince)
	c.Fmt(
		"func (S *%s) %s%s(%s) %s {\n",
		c.pascal, pascal(r.Name), typar, args, ret,
	)

	// Get the raw [wire.Object] and its [wire.Conn], the [wire.Builder] for
	// writing the message into, and whether debug logging is enabled.
	c.Str("O, C, M, D := wire.Prologue(*S)\n")
	if fd > 0 {
		c.Fmt("F := make([]int, 0, %d)\n", fd)
	}
	if ret != "" {
		c.Fmt("var R %s\n", ret)
	}

	// Write the code for writing each argument into message.
	for _, arg := range r.Args {
		name := camel(arg.Name)
		switch arg.Type {
		case meta.TypeInt:
			if arg.Enum == "" {
				c.Fmt("M.WriteInt(%s)\n", name)
			} else {
				c.Fmt("M.WriteInt(int32(%s))\n", name)
			}
		case meta.TypeUint:
			if arg.Enum == "" {
				c.Fmt("M.WriteUint(%s)\n", name)
			} else {
				c.Fmt("M.WriteUint(uint32(%s))\n", name)
			}
		case meta.TypeFixed:
			c.Fmt("M.WriteFixed(%s)\n", name)
		case meta.TypeString:
			c.Fmt("M.WriteString(%s)\n", name)
		case meta.TypeObject:
			c.Fmt("M.WriteUint(wire.Unwrap(%s).Id())\n", name)
		case meta.TypeNewId:
			if arg.Interface == "" {
				c.Str("R = wire.NewIdDyn[T](C, &M, version)\n")
			} else {
				ident, ok := c.GoIface(arg.Interface)
				if !ok {
					exitf("failed to resolve interface %q", arg.Interface)
				}
				c.Fmt("R = wire.NewIdChild[%s](C, &M, O)\n", ident)
			}
		case meta.TypeArray:
			c.Fmt("M.WriteArray(%s)\n", name)
		case meta.TypeFd:
			c.Fmt("F = append(F, %s)\n", name)
		}
	}

	// Write the epilogue for the method.
	fdbuf := "nil"
	if fd > 0 {
		fdbuf = "F"
	}
	c.Fmt(
		"wire.Write(C, O, M, %d, %s)\n",
		opcode, fdbuf,
	)

	c.Fmt(
		"if D {\nwire.DebugRequest(O, %q, %s)\n}\n",
		r.Name, dbgArgs,
	)
	if ret != "" {
		c.Str("return R\n")
	}
	c.Str("}\n\n")
}

// identEnum attempts to resolve an enum ident to a Go identifier.
//
// ident is assumed to follow the typical convention for Wayland protocols,
// where the first "element" of its name (before the first underscore) is its
// namespace. ident may also contain a period to indicate which interface the
// enum belongs to.
func (c *IfaceCtx) identEnum(ident string) (string, bool) {
	lhs, rhs, ok := strings.Cut(ident, ".")
	if !ok {
		return c.pascal + pascal(lhs), true
	}

	namespace, iface, ok := strings.Cut(lhs, "_")
	if !ok {
		return "", false
	}

	// If this item is part of the namespace for which code is currently being
	// generated, it can be assumed to be in the same package.
	if namespace == c.opts.Namespace {
		return pascal(iface) + pascal(rhs), true
	}

	if _, ok = c.opts.Imports[namespace]; !ok {
		return "", false
	}

	c.Use(namespace)
	return namespace + "." + pascal(iface) + pascal(rhs), true
}

// argType determines the Go type of a Wayland message argument.
func (c *IfaceCtx) argType(arg meta.Arg) string {
	switch arg.Type {
	case meta.TypeInt:
		if arg.Enum == "" {
			return "int32"
		} else {
			typ, ok := c.identEnum(arg.Enum)
			if !ok {
				exitf("failed to resolve enum %q", arg.Enum)
			}
			return typ
		}
	case meta.TypeUint:
		if arg.Enum == "" {
			return "uint32"
		} else {
			typ, ok := c.identEnum(arg.Enum)
			if !ok {
				exitf("failed to resolve enum %q", arg.Enum)
			}
			return typ
		}
	case meta.TypeFixed:
		return "float64"
	case meta.TypeString:
		return "*string"
	case meta.TypeObject, meta.TypeNewId:
		if arg.Interface == "" {
			return "*wire.Object"
		}

		typ, ok := c.GoIface(arg.Interface)
		if !ok {
			exitf("no Go type for %q", arg.Interface)
		}
		return typ
	case meta.TypeArray:
		return "[]byte"
	case meta.TypeFd:
		return "int"
	default:
		panic(fmt.Sprintf("unknown type %q", arg.Type))
	}
}

// evtSignature determines the argument list, as Go source code, for e.
func (c *IfaceCtx) evtSignature(e meta.Event) string {
	var raw []string

	raw = append(raw, fmt.Sprintf("self %s", c.pascal))

	for _, arg := range e.Args {
		name := camel(arg.Name)
		typ := c.argType(arg)

		raw = append(raw, fmt.Sprintf("%s %s", name, typ))
	}

	return strings.Join(raw, ",")
}

// reqSignature determines the argument list, type parameters (if any), and
// return type, as Go source code, for r.
func (c *IfaceCtx) reqSignature(r *meta.Request) (args string, dbgArgs string, typar string, ret string) {
	var raw, dbg []string

	for _, arg := range r.Args {
		name := camel(arg.Name)
		typ := c.argType(arg)

		switch arg.Type {
		case meta.TypeInt:
			raw = append(raw, fmt.Sprintf("%s %s", name, typ))
			if arg.Enum == "" {
				dbg = append(dbg, name)
			} else {
				dbg = append(dbg, fmt.Sprintf("int32(%s)", name))
			}
		case meta.TypeUint:
			raw = append(raw, fmt.Sprintf("%s %s", name, typ))
			if arg.Enum == "" {
				dbg = append(dbg, name)
			} else {
				dbg = append(dbg, fmt.Sprintf("uint32(%s)", name))
			}
		case meta.TypeObject:
			raw = append(raw, fmt.Sprintf("%s %s", name, typ))
			if arg.Interface == "" {
				dbg = append(dbg, name)
			} else {
				dbg = append(dbg, fmt.Sprintf("wire.Unwrap(%s)", name))
			}
		case meta.TypeNewId:
			// new_id arguments are converted into returns. As of now, libwayland
			// doesn't support multiple new_id arguments (and no protocol uses them)
			// so no support is needed.
			if ret != "" {
				exitf("%s.%s has more than one new_id arg", c.pascal, pascal(r.Name))
			}

			// If the new_id argument does not specify an interface, it
			// implictly adds two more arguments for the interface and version.
			// However, the interface is passed to the Go method via a type
			// parameter.
			if arg.Interface == "" {
				typar = "[T wire.IsWrapper[U], U wire.Type]"
				raw = append(raw, "version uint32")
				dbg = append(dbg, "(*wire.NewId)(wire.Unwrap(R))")
				ret = "T"
			} else {
				ret = typ
				dbg = append(dbg, "(*wire.NewId)(wire.Unwrap(R))")
			}
		default:
			raw = append(raw, fmt.Sprintf("%s %s", name, typ))
			dbg = append(dbg, name)
		}
	}

	return strings.Join(raw, ","), strings.Join(dbg, ","), typar, ret
}
