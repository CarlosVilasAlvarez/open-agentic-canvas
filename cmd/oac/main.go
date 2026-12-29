// Command oac is a local design canvas for agents.
package main

import (
	"context"
	"os"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/app"
)

// version is set when the binary is built.
var version = "dev"

func main() {
	os.Exit(app.Run(context.Background(), app.Process{
		Args: os.Args[1:], Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Version: version,
	}))
}
