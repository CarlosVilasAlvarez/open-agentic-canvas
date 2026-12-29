// Package app is the composition root: the only place that knows every part and joins them.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/adopting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/prototyping"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/reading"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/chromium"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/cli"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/guide"
	httpapi "github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/http"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/mcp"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
)

// Process is what the program gets from the system.
type Process struct {
	Args    []string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Version string
}

// features are the services behind the operations.
type features struct {
	reading   *reading.Service
	adopting  *adopting.Service
	editing   *editing.Service
	rendering *rendering.Service
	playing   *prototyping.Service
	delivery  *delivering.Service
	noting    *noting.Service
}

// registry lists every operation. The features are only called when an operation runs, so the
// command line and MCP, which only describe them, give none.
func registry(f features, design operations.Design, viewers operations.Viewers) *operations.Registry {
	ops := append([]operations.Operation{guide.Operation()}, operations.Reading(f.reading)...)
	ops = append(ops, operations.Adopting(f.adopting)...)
	ops = append(ops, operations.Editing(f.editing)...)
	ops = append(ops, operations.Rendering(f.rendering)...)
	ops = append(ops, operations.Prototyping(f.playing)...)
	ops = append(ops, operations.Delivering(f.delivery)...)
	ops = append(ops, operations.Noting(f.noting)...)
	ops = append(ops, operations.Show(design, viewers))
	return operations.NewRegistry(ops...)
}

// Run does what the command line says and returns the exit code.
func Run(ctx context.Context, p Process) int {
	configured, err := config.FromEnv(os.Getenv)
	if err != nil {
		return fail(p.Stderr, err)
	}
	dir, err := os.Getwd()
	if err != nil {
		return fail(p.Stderr, fmt.Errorf("find the current folder: %w", err))
	}
	executable, err := os.Executable()
	if err != nil {
		return fail(p.Stderr, fmt.Errorf("find the program: %w", err))
	}
	operationList := registry(features{}, nil, nil)
	command := &cli.App{
		Registry: operationList, Version: p.Version, Config: configured, Dir: dir,
		Stdin: p.Stdin, Stdout: p.Stdout, Stderr: p.Stderr,
		Connect: func(c config.Config) cli.Server {
			return &cli.Client{
				Root:    func() (string, error) { return projectRoot(c, dir) },
				Version: p.Version, Executable: executable,
			}
		},
		Browser: func(c config.Config) error {
			_, err := chromium.Find(c.Chromium)
			return err
		},
		Serve: func(ctx context.Context, options cli.ServeOptions) error {
			root, err := projectRoot(options.Config, dir)
			if err != nil {
				return err
			}
			return serve(ctx, serveSpec{root: root, options: options, version: p.Version, out: p.Stdout, log: p.Stderr})
		},
		MCP: func(ctx context.Context, server cli.Server) error {
			speaker := &mcp.Server{Registry: operationList, Version: p.Version, Call: bundled(server)}
			return speaker.Serve(ctx, p.Stdin, p.Stdout)
		},
	}
	return command.Run(ctx, p.Args)
}

func fail(stderr io.Writer, err error) int {
	// There is nowhere to report a failure to write an error.
	_, _ = fmt.Fprintln(stderr, err)
	return 1
}

// projectRoot names each project by one path, however it was reached.
func projectRoot(c config.Config, dir string) (string, error) {
	root, err := config.Root(c.Project, dir, isDir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("find the project: %w", err)
	}
	return resolved, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// bundled asks the server for the text and pictures of an operation together.
func bundled(server cli.Server) func(context.Context, string, json.RawMessage) (httpapi.Answer, error) {
	return func(ctx context.Context, operation string, input json.RawMessage) (httpapi.Answer, error) {
		var answer httpapi.Answer
		body, err := server.Call(ctx, operation, input, httpapi.Bundle)
		if err != nil {
			return answer, err
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return answer, fmt.Errorf("read the answer of %s: %w", operation, err)
		}
		return answer, nil
	}
}
