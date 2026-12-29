// Package cli is the command line: it turns arguments into operations, sends them to the server of
// the project and prints what comes back.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
)

// The exit codes.
const (
	exitOK = iota
	exitFailed
	exitUsage
)

// Server is what the command line asks of the server of a project.
type Server interface {
	Call(ctx context.Context, operation string, input json.RawMessage, accept string) ([]byte, error)
	Ensure(ctx context.Context) (ServerInfo, error)
	Stop(ctx context.Context) (bool, error)
}

// ServeOptions is how to run the server in the foreground.
type ServeOptions struct {
	Config config.Config
	// Idle ends the server after that long without use; 0 keeps it.
	Idle time.Duration
}

// App is the command line with everything it needs from outside.
type App struct {
	Registry *operations.Registry
	Version  string
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	Config   config.Config
	// Dir is the current folder.
	Dir string
	// Connect returns the server of the configured project.
	Connect func(config.Config) Server
	// Browser says why the configured browser cannot be used, or nothing.
	Browser func(config.Config) error
	Serve   func(ctx context.Context, options ServeOptions) error
	MCP     func(ctx context.Context, server Server) error
}

type command struct {
	name   string
	config config.Config
	args   []string
	json   bool
}

// Run does what the arguments say and returns the exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	rest, project, asJSON, err := globals(args)
	if err == nil {
		c := command{name: "help", config: a.Config, json: asJSON}
		if len(rest) > 0 {
			c.name, c.args = rest[0], rest[1:]
		}
		if slices.Contains(c.args, "--help") || slices.Contains(c.args, "-h") {
			c.name, c.args = "help", []string{c.name}
		}
		if project != "" {
			c.config.Project = project
		}
		err = a.dispatch(ctx, c)
	}
	if err == nil {
		return exitOK
	}
	return a.report(err)
}

func (a *App) dispatch(ctx context.Context, c command) error {
	own, ok := a.commands()[c.name]
	if ok && len(c.args) > 0 && !own.takesArguments {
		return misused("Run `oac "+c.name+"` alone, or see `oac help`", "%s does not take %q", c.name, c.args[0])
	}
	if ok {
		return own.run(ctx, c)
	}
	return a.operate(ctx, c)
}

// ownCommand is what this program does by itself, next to the operations of the server.
type ownCommand struct {
	run            func(context.Context, command) error
	takesArguments bool
}

func (a *App) commands() map[string]ownCommand {
	help := ownCommand{run: func(_ context.Context, c command) error { return a.help(c.args) }, takesArguments: true}
	version := ownCommand{run: func(context.Context, command) error { return a.print(a.Version) }}
	return map[string]ownCommand{
		"help": help, "--help": help, "-h": help,
		"version": version, "--version": version,
		"init":  {run: func(_ context.Context, c command) error { return a.init(c) }},
		"serve": {run: a.serve, takesArguments: true},
		"open":  {run: a.open},
		"stop":  {run: a.stop},
		"mcp":   {run: func(ctx context.Context, c command) error { return a.MCP(ctx, a.Connect(c.config)) }},
	}
}

func (a *App) print(text string) error {
	if _, err := fmt.Fprintln(a.Stdout, strings.TrimRight(text, "\n")); err != nil {
		return fmt.Errorf("write the output: %w", err)
	}
	return nil
}

func (a *App) help(args []string) error {
	if len(args) == 0 {
		return a.print(overview(a.Registry))
	}
	if _, ok := a.commands()[args[0]]; ok {
		return a.print(commandsHelp)
	}
	o, err := a.lookup(args[0])
	if err != nil {
		return err
	}
	return a.print(detail(o))
}

func (a *App) lookup(name string) (operations.Operation, error) {
	o, ok := a.Registry.Get(name)
	if !ok {
		return o, misused("Run `oac help`: the operations are "+strings.Join(a.Registry.Names(), ", "), "there is no command %q", name)
	}
	return o, nil
}

func (a *App) operate(ctx context.Context, c command) error {
	o, err := a.lookup(c.name)
	if err != nil {
		return err
	}
	data, err := input(o, c.args, a.Stdin, a.Dir)
	if err != nil {
		return err
	}
	accept := "text/plain"
	if c.json {
		accept = "application/json"
	}
	body, err := a.Connect(c.config).Call(ctx, c.name, data, accept)
	if err != nil {
		return err
	}
	return a.print(string(body))
}

func (a *App) init(c command) error {
	root := c.config.Project
	if !filepath.IsAbs(root) {
		root = filepath.Join(a.Dir, root)
	}
	created, err := initialise(root)
	if err != nil {
		return err
	}
	if len(created) == 0 {
		return a.print("design/ is already there; nothing changed")
	}
	text := "created " + strings.Join(created, ", ") + "\n" +
		"`oac open` prints the address of the canvas; your agent starts with `oac guide`"
	// The files are made all the same: the browser can come later.
	if err := a.Browser(c.config); err != nil {
		text += "\n\n" + err.Error()
	}
	return a.print(text)
}

func (a *App) serve(ctx context.Context, c command) error {
	options := ServeOptions{Config: c.config}
	for len(c.args) > 0 {
		name, value, joined := strings.Cut(c.args[0], "=")
		used := 1
		if !joined && len(c.args) > 1 {
			value, used = c.args[1], 2
		}
		if err := options.set(name, value); err != nil {
			return err
		}
		c.args = c.args[used:]
	}
	return a.Serve(ctx, options)
}

func (o *ServeOptions) set(flag, value string) error {
	const form = "Write oac serve [--port N] [--idle 30m]"
	switch flag {
	case "--port":
		port, err := config.ParsePort(flag, value)
		if err != nil {
			return err
		}
		o.Config.Port = port
	case "--idle":
		idle, err := time.ParseDuration(value)
		if err != nil || idle < 0 {
			return misused(form, "--idle: %q is not a time such as 30m", value)
		}
		o.Idle = idle
	default:
		return misused(form, "serve does not take %q", flag)
	}
	return nil
}

func (a *App) open(ctx context.Context, c command) error {
	info, err := a.Connect(c.config).Ensure(ctx)
	if err != nil {
		return err
	}
	return a.print(info.URL() + "/")
}

func (a *App) stop(ctx context.Context, c command) error {
	stopped, err := a.Connect(c.config).Stop(ctx)
	if err != nil {
		return err
	}
	if !stopped {
		return a.print("no server is running")
	}
	return a.print("stopped")
}

// report writes an error the way an agent reads it and returns the exit code.
func (a *App) report(err error) int {
	code, message, fix, exit := "internal", err.Error(), "", exitFailed
	var f *fault.Error
	var usage *usageError
	switch {
	case errors.As(err, &usage):
		code, message, fix, exit = "usage", usage.message, usage.fix, exitUsage
	case errors.As(err, &f):
		code, message, fix = f.Code, f.Message, f.Fix
	}
	text := code + ": " + message + "\n"
	if fix != "" {
		text += "fix: " + fix + "\n"
	}
	// There is nowhere to report a failure to write an error.
	_, _ = io.WriteString(a.Stderr, text)
	return exit
}
