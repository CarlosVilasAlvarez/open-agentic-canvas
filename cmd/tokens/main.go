// Command tokens prints, as JSON, the tokens of the functions of the given Go files, for
// scripts/check-clones.mjs.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tokens:", err)
		os.Exit(1)
	}
}

func run(paths []string, stdout io.Writer) error {
	files := make([]sourceFile, 0, len(paths))
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read source: %w", err)
		}
		file, err := tokenize(path, source)
		if err != nil {
			return err
		}
		files = append(files, file)
	}
	return json.NewEncoder(stdout).Encode(files)
}
