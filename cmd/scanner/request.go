package main

import (
	"fmt"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
)

// reqWriter generates efficient code for marshaling Wayland requests.
type reqWriter struct {
	ctx    *ctx
	path   path
	iface  meta.Interface
	req    meta.Request
	opcode int

	args    []string
	retType string
}

// Generate generates and writes unformatted Go source code to unmarshal the
// given Wayland protocol request.
func (w *reqWriter) Generate() {
	w.calculateSignature()
	w.generate()
}

// calculateSignature determines the argument list and return type of the given
// request and stores the results back into m.
//
// calculateSignature will terminate code generation if the given request has
// more than one new_id argument.
func (w *reqWriter) calculateSignature() {
	for _, arg := range w.req.Args {
		argName := camelCase(arg.Name)
		argType := w.ctx.ArgType(w.path.Arg(arg), w.iface, arg)

		// A new_id argument will be converted into a return. Multiple returns
		// are currently unsupported (and libwayland does not support them.)
		if arg.Type == meta.TypeNewId {
			if w.retType != "" {
				fail(w.path, "request cannot have multiple new_id arguments")
			}
			w.retType = argType

			// If the new_id argument does not have an interface attached, it
			// implicitly adds two arguments to the list (the interface name
			// and version, which are string and uint32, respectively.)
			if arg.Interface == "" {
				w.args = append(w.args, fmt.Sprintf(
					"%s *%s",
					argName, w.ctx.WlIdent("Interface"),
				))
				w.args = append(w.args, fmt.Sprintf("%sVersion uint32", argName))
			}

			continue
		}

		w.args = append(w.args, fmt.Sprintf("%s %s", argName, argType))
	}
}

// generate writes code to marshal the given Wayland request.
func (w *reqWriter) generate() {
	ifaceName := pascalCase(w.iface.Name)
	reqName := pascalCase(w.req.Name)

	// Write the method signature.
	w.ctx.Fmt(
		"func (S *%[1]s) %[2]s(%[3]s) %[4]s {\n",
		ifaceName,
		reqName,
		strings.Join(w.args, ","),
		w.retType,
	)

	// Cast the receiver into a *wl.Object.
	w.ctx.Fmt(
		"O := (*%s)(S)\n",
		w.ctx.WlIdent("Object"),
	)

	// Create the message buffer.
	w.ctx.Fmt(
		"M := %s(%d)\n",
		w.ctx.WlIdent("NewMessage"),
		w.req.NumFds(),
	)

	// Write each argument into the message.
	for _, arg := range w.req.Args {
		switch arg.Type {
		case meta.TypeInt:
			if arg.Enum != "" {
				w.ctx.Fmt(
					"M.WriteInt(int32(%s))\n",
					camelCase(arg.Name),
				)
			} else {
				w.ctx.Fmt(
					"M.WriteInt(%s)\n",
					camelCase(arg.Name),
				)
			}
		case meta.TypeUint:
			if arg.Enum != "" {
				w.ctx.Fmt(
					"M.WriteUint(uint32(%s))\n",
					camelCase(arg.Name),
				)
			} else {
				w.ctx.Fmt(
					"M.WriteUint(%s)\n",
					camelCase(arg.Name),
				)
			}
		case meta.TypeFixed:
			w.ctx.Fmt(
				"M.WriteFixed(%s)\n",
				camelCase(arg.Name),
			)
		case meta.TypeString:
			w.ctx.Fmt(
				"M.WriteString(%s, %t)\n",
				camelCase(arg.Name),
				arg.Nullable,
			)
		case meta.TypeObject:
			w.ctx.Fmt(
				"M.WriteObject(%s(%s), %t)\n",
				w.ctx.WlIdent("Object"),
				camelCase(arg.Name),
				arg.Nullable,
			)
		case meta.TypeNewId:
			if arg.Interface == "" {
				w.ctx.Fmt(
					"R := M.WriteNewIdDynamic(O.GetDisplay(), %[1]s, %[1]sVersion)\n",
					camelCase(arg.Name),
				)
			} else {
				w.ctx.Fmt(
					"R := M.WriteNewIdStatic(*O, &%sInterface)\n",
					w.ctx.Ident(w.path.Arg(arg), arg.Interface),
				)
			}
		case meta.TypeArray:
			w.ctx.Fmt(
				"M.WriteArray(%s)\n",
				camelCase(arg.Name),
			)
		case meta.TypeFd:
			w.ctx.Fmt(
				"M.WriteFd(%s)\n",
				camelCase(arg.Name),
			)
		}
	}

	// Write the end of the method.
	w.writeEnd()
}

// writeDebugLogger generates code to print a debug message describing this
// Wayland request.
func (w *reqWriter) writeDebugLogger() {
	w.ctx.String("if O.Debug() {\n")

	var args []string
	for _, arg := range w.req.Args {
		switch arg.Type {
		case meta.TypeUint:
			if arg.Enum == "" {
				args = append(args, camelCase(arg.Name))
			} else {
				args = append(args, fmt.Sprintf("uint32(%s)", camelCase(arg.Name)))
			}
		case meta.TypeInt:
			if arg.Enum == "" {
				args = append(args, camelCase(arg.Name))
			} else {
				args = append(args, fmt.Sprintf("int32(%s)", camelCase(arg.Name)))
			}
		case meta.TypeObject:
			name := fmt.Sprintf("%s(%s)", w.ctx.WlIdent("Object"), camelCase(arg.Name))
			args = append(args, name)
		case meta.TypeNewId:
			if arg.Interface == "" {
				args = append(args, fmt.Sprintf("%s.Name", camelCase(arg.Name)))
				args = append(args, fmt.Sprintf("%sVersion", camelCase(arg.Name)))
			}
			args = append(args, fmt.Sprintf("%s(R)", w.ctx.WlIdent("NewId")))
		default:
			args = append(args, camelCase(arg.Name))
		}
	}
	w.ctx.Fmt(
		"M.DebugRequest(O.GetDisplay(), %q, %s)\n",
		w.req.Name,
		strings.Join(args, ","),
	)

	w.ctx.String("}\n")
}

// writeEnd writes the end of the method body for the given Wayland request.
func (w *reqWriter) writeEnd() {
	w.ctx.Fmt(
		"M.WriteHeader(O.GetId(), %d)\n",
		w.opcode,
	)
	w.ctx.Fmt(
		"O.Enqueue(M)\n\n",
	)
	w.writeDebugLogger()

	if w.req.Type == meta.ReqDestructor {
		w.ctx.Fmt(
			"O.Destroy()\n",
		)
	}

	switch w.retType {
	case "":
		break
	case w.ctx.WlIdent("Object"):
		w.ctx.String("return R\n")
	default:
		w.ctx.Fmt(
			"return %s(R)\n",
			w.retType,
		)
	}

	w.ctx.String("}\n\n")
}
