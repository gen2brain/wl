// Scanner generates bindings for Wayland protocols.
//
// Usage:
//
//		scanner [flags] [xml] [go]
//
//			-namespace [namespace]
//
//				The name of the package which code is being generated for. All
//				interfaces contained in the provided protocol XML must begin with this
//				prefix.
//
//			-imports [csv]
//
//				The path to an alternative imports CSV file. By default, scanner embeds
//				a mapping of package names to import paths which includes wl itself, as
//				well as wl-protocols (https://codeberg.org/tesselslate/wl-protocols).
//
//				If provided, the CSV file must have 2 columns. The first column must
//				contain namespaces, and the second must contain the package paths
//				corresponding to those namespaces.
//
//			-noforeigndoc
//
//	         Disables doc links to bindings in other packages.
//
// While scanner does perform some validation of the provided protocol XML, it
// should not be used as a tool for protocol development, and the original
// wayland-scanner from libwayland should be used instead.
package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"os"

	"codeberg.org/tesselslate/wl/meta"
)

// Opts contains various command-line options which control how code is
// generated for a given Wayland protocol.
type Opts struct {
	// The input file (XML) and output file (go).
	In, Out string

	// The namespace (package name) to use. It is required that all of the
	// interfaces being processed start with "Namespace_".
	Namespace string

	// Imports contains a mapping of namespaces to Go package paths.
	Imports map[string]string

	// Whether doc links to other packages are prohibited.
	NoForeignDoc bool
}

// defaultImportsCsv contains the default imports.csv file, with paths for wl
// and wl-protocols.
//
//go:embed imports.csv
var defaultImportsCsv []byte

// wireImport contains the default path for the wire package, which needs to be
// imported by all generated code.
const wireImport = "codeberg.org/tesselslate/wl/wire"

func main() {
	opts, err := readOpts()
	if err != nil {
		exit(err)
	}

	xml, err := os.ReadFile(opts.In)
	if err != nil {
		exitf("read xml: %s", err)
	}

	proto, err := meta.Parse(xml)
	if err != nil {
		exitf("parse xml: %s", err)
	}

	src, err := Generate(proto, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, fmt.Errorf("generate: %w", err))
		if err := os.WriteFile(opts.Out, src, 0644); err == nil {
			fmt.Fprintln(os.Stderr, "partial output written")
		}
		os.Exit(1)
	}

	if err := os.WriteFile(opts.Out, src, 0644); err != nil {
		exitf("write src: %s", err)
	}
}

// exit prints err to stderr and terminates with a failure code.
func exit(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// exitf prints a formatted error to stderr and terminates with a failure code.
func exitf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format, a...)
	fmt.Fprint(os.Stderr, "\n")
	os.Exit(1)
}

// parseImports attempts to parse a CSV mapping namespaces to Go package paths.
func parseImports(data []byte) (map[string]string, error) {
	r := csv.NewReader(bytes.NewBuffer(data))
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read csv: %w", err)
	}

	imports := make(map[string]string)
	for _, record := range records {
		if len(record) != 2 {
			return nil, fmt.Errorf("invalid csv record: %v", record)
		}
		imports[record[0]] = record[1]
	}

	return imports, nil
}

// readOpts attempts to read the user's command-line options into a new [Opts].
//
// If the provided command-line options fail to parse, then readOpts will call
// [os.Exit].
func readOpts() (opts Opts, err error) {
	var imports string
	flag.StringVar(&opts.Namespace, "namespace", "wl", "namespace for wayland protocol objects")
	flag.StringVar(&imports, "imports", "", "path to imports CSV file")
	flag.BoolVar(&opts.NoForeignDoc, "noforeigndoc", true, "whether foreign doc links are allowed")

	flag.Parse()
	args := flag.Args()
	if len(args) != 2 {
		fmt.Printf("Usage:\n\n  %s [flags] [xml] [go]\n\n", os.Args[0])
		flag.PrintDefaults()
		fmt.Println()
		os.Exit(1)
	}

	// Input/output files
	opts.In = args[0]
	opts.Out = args[1]
	if opts.In == "" {
		return opts, errors.New("no input file provided")
	}
	if opts.Out == "" {
		return opts, errors.New("no output file provided")
	}

	// Namespace
	if opts.Namespace == "" {
		return opts, errors.New("no namespace provided")
	}

	// Imports
	importsData := defaultImportsCsv
	if imports != "" {
		importsData, err = os.ReadFile(imports)
		if err != nil {
			return opts, fmt.Errorf("read imports: %w", err)
		}
	}
	opts.Imports, err = parseImports(importsData)
	if err != nil {
		return opts, fmt.Errorf("parse imports: %w", err)
	}

	return opts, nil
}
