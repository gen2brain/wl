package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"codeberg.org/tesselslate/wl/meta"
)

// genOptions contains various user-specified options which control how code is
// generated for a given Wayland protocol.
type genOptions struct {
	namespace string            // The namespace (package name) to use
	ignores   map[string]bool   // Code generation blacklist
	imports   map[string]string // Namespace -> import path
}

//go:embed imports.csv
var defaultImportCsv []byte

func main() {
	// Read in command line arguments.
	var ignores, imports, namespace, output string

	flag.StringVar(&ignores, "ignore", "", "interfaces to avoid code generation for")
	flag.StringVar(&imports, "imports", "", "path to imports CSV file")
	flag.StringVar(&namespace, "namespace", "wl", "namespace for wayland protocol objects")
	flag.StringVar(&output, "out", "", "output go file")

	var importsData []byte
	if imports == "" {
		importsData = defaultImportCsv
	} else {
		data, err := os.ReadFile(imports)
		if err != nil {
			fmt.Println("Read imports file:", err)
			os.Exit(1)
		}
		importsData = data
	}

	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	// Create a struct containing code generation options (e.g. which
	// interfaces, requests, etc to avoid generating code for).
	opts := genOptions{
		namespace: namespace,
		ignores:   processIgnores(ignores),
		imports:   processImports(importsData),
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
func processIgnores(str string) map[string]bool {
	if str == "" {
		return nil
	}

	ignores := make(map[string]bool)

	parts := strings.Split(str, ",")
	for _, part := range parts {
		ignores[part] = true
	}

	return ignores
}

// processImports reads and processes the `-imports` command line option to
// determine which namespaces are available and can be imported from.
func processImports(data []byte) map[string]string {
	r := csv.NewReader(bytes.NewBuffer(data))
	records, err := r.ReadAll()
	if err != nil {
		fmt.Println("Parse imports CSV:", err)
		os.Exit(1)
	}

	imports := make(map[string]string)
	for _, record := range records {
		if len(record) != 2 {
			fmt.Println("Invalid imports CSV record:", record)
			os.Exit(1)
		}
		imports[record[0]] = record[1]
	}
	return imports
}
