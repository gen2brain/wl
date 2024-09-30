package main

import (
	"fmt"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// marshaler generates efficient code for marshaling Wayland messages.
type marshaler struct {
	ctx    *ctx
	path   path
	iface  meta.Interface
	req    meta.Request
	opcode int

	numFds  int
	args    []string
	retType string
}

// Generate generates and writes unformatted Go source code to unmarshal the
// given Wayland protocol request.
func (m *marshaler) Generate() {
	for _, arg := range m.req.Args {
		if arg.Type == meta.TypeFd {
			m.numFds += 1
		}
	}

	m.calculateSignature()
	m.generate()
}

// calculateSignature determines the argument list and return type of the given
// request and stores the results back into m.
//
// calculateSignature will terminate code generation if the given request has
// more than one new_id argument.
func (m *marshaler) calculateSignature() {
	for _, arg := range m.req.Args {
		argName := camelCase(fixKeyword(arg.Name))
		argType := argType(m.ctx, m.path.Arg(arg), m.iface, arg)

		// A new_id argument will be converted into a return. Multiple returns
		// are currently unsupported (and libwayland does not support them.)
		if arg.Type == meta.TypeNewId {
			if m.retType != "" {
				die(m.path, "request cannot have multiple new_id arguments")
			}
			m.retType = argType

			// If the new_id argument does not have an interface attached, it
			// implicitly adds two arguments to the list (the interface name
			// and version, which are string and uint32, respectively.)
			if arg.Interface == "" {
				m.args = append(m.args, fmt.Sprintf(
					"%s *%s",
					argName, m.ctx.wlIdent("Interface"),
				))
				m.args = append(m.args, fmt.Sprintf("%sVersion uint32", argName))
			}

			continue
		}

		m.args = append(m.args, fmt.Sprintf("%s %s", argName, argType))
	}
}

// generate writes code to marshal the given Wayland request.
func (m *marshaler) generate() {
	ifaceName := pascalCase(m.iface.Name)
	reqName := pascalCase(m.req.Name)

	// Write the method signature.
	m.ctx.Fmt(
		"func (O *%[1]s) %[2]s(%[3]s) %[4]s {\n",
		ifaceName,
		reqName,
		strings.Join(m.args, ","),
		m.retType,
	)

	// Create the message buffer.
	m.ctx.Fmt(
		"M := %s(%d)\n",
		m.ctx.wlIdent("NewMessage"),
		m.numFds,
	)

	// Write each argument into the message.
	for _, arg := range m.req.Args {
		switch arg.Type {
		case meta.TypeInt:
			if arg.Enum != "" {
				m.ctx.Fmt(
					"M.WriteInt(int32(%s))\n",
					camelCase(fixKeyword(arg.Name)),
				)
			} else {
				m.ctx.Fmt(
					"M.WriteInt(%s)\n",
					camelCase(fixKeyword(arg.Name)),
				)
			}
		case meta.TypeUint:
			if arg.Enum != "" {
				m.ctx.Fmt(
					"M.WriteUint(uint32(%s))\n",
					camelCase(fixKeyword(arg.Name)),
				)
			} else {
				m.ctx.Fmt(
					"M.WriteUint(%s)\n",
					camelCase(fixKeyword(arg.Name)),
				)
			}
		case meta.TypeFixed:
			m.ctx.Fmt(
				"M.WriteFixed(%s)\n",
				camelCase(fixKeyword(arg.Name)),
			)
		case meta.TypeString:
			m.ctx.Fmt(
				"M.WriteString(%s, %t)\n",
				camelCase(fixKeyword(arg.Name)),
				arg.Nullable,
			)
		case meta.TypeObject:
			m.ctx.Fmt(
				"M.WriteObject(%s(%s), %t)\n",
				m.ctx.wlIdent("Object"),
				camelCase(fixKeyword(arg.Name)),
				arg.Nullable,
			)
		case meta.TypeNewId:
			if arg.Interface == "" {
				m.ctx.Fmt(
					"R := M.WriteNewIdDynamic((*%[1]s)(O).GetDisplay(), %[2]s, %[2]sVersion)\n",
					m.ctx.wlIdent("Object"),
					camelCase(fixKeyword(arg.Name)),
				)
			} else {
				m.ctx.Fmt(
					"R := M.WriteNewIdStatic(%s(*O), &%sInterface)\n",
					m.ctx.wlIdent("Object"),
					m.ctx.ident(m.path.Arg(arg), arg.Interface),
				)
			}
		case meta.TypeArray:
			m.ctx.Fmt(
				"M.WriteArray(%s)\n",
				camelCase(fixKeyword(arg.Name)),
			)
		case meta.TypeFd:
			m.ctx.Fmt(
				"M.WriteFd(%s)\n",
				camelCase(fixKeyword(arg.Name)),
			)
		}
	}

	// Write the end of the method.
	m.writeEnd()
}

// writeEnd writes the end of the method body for the given Wayland request.
func (m *marshaler) writeEnd() {
	m.ctx.Fmt(
		"M.WriteHeader((*%s)(O).GetId(), %d)\n",
		m.ctx.wlIdent("Object"),
		m.opcode,
	)
	m.ctx.Fmt(
		"(*%s)(O).Enqueue(M)\n",
		m.ctx.wlIdent("Object"),
	)

	if m.req.Type == meta.ReqDestructor {
		m.ctx.Fmt(
			"(*%s)(O).Destroy()\n",
			m.ctx.wlIdent("Object"),
		)
	}

	switch m.retType {
	case "":
		break
	case m.ctx.wlIdent("Object"):
		m.ctx.String("return R\n")
	default:
		m.ctx.Fmt(
			"return %s(R)\n",
			m.retType,
		)
	}

	m.ctx.String("}\n\n")
}
