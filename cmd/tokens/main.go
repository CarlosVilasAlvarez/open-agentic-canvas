// Command tokens prints, as JSON, what scripts/check-clones.mjs needs to find copied Go code: the
// tokens of every function of the files it is given. It is a developer tool, not part of the
// server image.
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
