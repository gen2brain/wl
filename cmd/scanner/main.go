package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// ifaceIgnore specifies which parts of a Wayland protocol interface should not
// have code generated for.
type ifaceIgnore struct {
	// If true, no code should be generated for this interface.
	ignoreAll bool

	// The set of all identifiers (events, requests, enums) which should not have
	// code generated for them.
	idents map[string]struct{}
}

// genOptions contains various user-specified options which control how code is
// generated for a given Wayland protocol.
type genOptions struct {
	packageDoc bool                   // Whether to write a doc comment for the package
	namespace  string                 // The namespace (package name) to use
	ignores    map[string]ifaceIgnore // Code generation blacklist
}

func main() {
	// Read in command line arguments.
	var packageDoc bool
	var ignores, namespace, output string

	flag.BoolVar(&packageDoc, "package-doc", false, "whether to write a package doc comment")
	flag.StringVar(&ignores, "ignore", "", "interfaces to avoid code generation for")
	flag.StringVar(&namespace, "namespace", "wl", "namespace for wayland protocol objects")
	flag.StringVar(&output, "out", "", "output go file")

	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	// Create a struct containing code generation options (e.g. which
	// interfaces, requests, etc to avoid generating code for).
	opts := genOptions{
		packageDoc: packageDoc,
		namespace:  namespace,
		ignores:    processIgnores(ignores),
	}

	// Determine the output file.
	inputFile := args[0]
	if output == "" {
		output = inputFile

		ext := filepath.Ext(output)
		if ext != "" {
			output, _ = strings.CutSuffix(output, ext)
		}

		output = output + ".go"
	}

	// Read the XML and generate code for the protocol.
	xml, err := os.ReadFile(inputFile)
	if err != nil {
		fmt.Println("failed to read XML:", err)
		os.Exit(1)
	}

	proto, err := meta.Parse(xml)
	if err != nil {
		fmt.Println("failed to parse XML:", err)
		os.Exit(1)
	}

	src, err := generate(proto, opts)
	if err != nil {
		fmt.Println("failed to generate:", err)
		if err := os.WriteFile(output, src, 0644); err == nil {
			fmt.Println("partial output written")
		}
		os.Exit(1)
	}

	// Write the generated code.
	if err := os.WriteFile(output, src, 0644); err != nil {
		fmt.Println("failed to write code:", err)
		os.Exit(1)
	}
}

// processIgnores processes the `-ignore` command line option to determine which
// parts of the protocol to generate code for.
//
// Examples of valid `-ignore` syntax:
//
//	wl_display                         Ignore wl_display entirely
//	wl_display:get_registry|delete_id  Ignore the get_registry request and
//	                                   delete_id event when generating code
//	                                   for wl_display
//	wl_display,wl_compositor           Ignore wl_display and wl_compositor
//	                                   entirely
//	wl_display:sync,wl_compositor      Ignore the sync event when generating
//	                                   code for wl_display and ignore
//	                                   wl_compositor entirely
func processIgnores(str string) map[string]ifaceIgnore {
	if str == "" {
		return nil
	}

	ignores := make(map[string]ifaceIgnore)

	parts := strings.Split(str, ",")
	for _, part := range parts {
		if !strings.Contains(part, ":") {
			ignores[part] = ifaceIgnore{ignoreAll: true}
			continue
		}

		iface, idents, ok := strings.Cut(part, ":")
		if !ok {
			fmt.Println("invalid ignores:", str)
			os.Exit(1)
		}

		ignore := ifaceIgnore{idents: make(map[string]struct{})}
		for _, ident := range strings.Split(idents, "|") {
			ignore.idents[ident] = struct{}{}
		}
		ignores[iface] = ignore
	}

	return ignores
}
