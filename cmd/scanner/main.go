package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tesselslate/wl/meta"
)

// genOptions contains various user-specified options which control how code is
// generated for a given Wayland protocol.
type genOptions struct {
	namespace string          // The namespace (package name) to use
	ignores   map[string]bool // Code generation blacklist
}

func main() {
	// Read in command line arguments.
	var ignores, namespace, output string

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
		namespace: namespace,
		ignores:   processIgnores(ignores),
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
