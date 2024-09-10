package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/tesselslate/wl/meta"
)

var errHelp = errors.New("usage: scanner input_file output_file package_name")

func main() {
	if err := run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 4 {
		return errHelp
	}

	inputFile, err := os.ReadFile(os.Args[1])
	if err != nil {
		return fmt.Errorf("failed to read input file: %w", err)
	}

	proto, err := meta.Parse(inputFile)
	if err != nil {
		return fmt.Errorf("failed to parse input file: %w", err)
	}

	packageName := os.Args[3]
	src, err := generate(proto, packageName)
	if err != nil {
		return fmt.Errorf("failed to generate code: %w", err)
	}

	outputFile := os.Args[2]
	if err := os.WriteFile(outputFile, src, 0644); err != nil {
		return fmt.Errorf("failed to write code: %w", err)
	}

	return nil
}
