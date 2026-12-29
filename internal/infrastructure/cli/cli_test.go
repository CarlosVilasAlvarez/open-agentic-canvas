package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/cli"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/operations"
)

type input struct {
	Target  string         `json:"target" required:"true" doc:"what"`
	To      string         `json:"to,omitempty" enum:"a,b"`
	All     bool           `json:"all,omitempty"`
	Names   []string       `json:"names,omitempty"`
	Changes []struct{}     `json:"changes,omitempty"`
	Set     map[string]any `json:"set,omitempty"`
	Extra   any            `json:"extra,omitempty"`
}

func registry() *operations.Registry {
	nothing := func(context.Context, input) (int, error) { return 0, nil }
	return operations.NewRegistry(
		operations.Define(operations.Operation{Name: "one", Summary: "Does one.", Details: "Details.", Example: `{"target":"a"}`, Positional: []string{"target", "to"}}, nothing),
		operations.Define(operations.Operation{Name: "many", Summary: "Does many", Positional: []string{"names"}}, nothing),
	)
}

type server struct {
	operation, accept string
	input             json.RawMessage
	stopped           bool
	err               error
	browser           error
}

func (s *server) Call(_ context.Context, operation string, in json.RawMessage, accept string) ([]byte, error) {
	s.operation, s.input, s.accept = operation, in, accept
	return []byte("done\n"), s.err
}

func (s *server) Ensure(context.Context) (cli.ServerInfo, error) {
	return cli.ServerInfo{Port: 4700}, s.err
}

func (s *server) Stop(context.Context) (bool, error) { return s.stopped, s.err }

type outcome struct {
	exit           int
	stdout, stderr string
	project        string
	served         cli.ServeOptions
	spoke          bool
}

func run(t *testing.T, s *server, args ...string) outcome {
	t.Helper()
	var out, errs bytes.Buffer
	var got outcome
	app := &cli.App{
		Registry: registry(), Version: "v1", Dir: t.Name(), Stdin: strings.NewReader("from stdin"), Stdout: &out, Stderr: &errs,
		Connect:    func(c config.Config) cli.Server { got.project = c.Project; return s },
		Browser:    func(config.Config) error { return s.browser },
		TryBrowser: func(context.Context, config.Config) (string, error) { return "Chrome/1", s.browser },
		Serve:      func(_ context.Context, o cli.ServeOptions) error { got.served = o; return nil },
		MCP:        func(context.Context, cli.Server) error { got.spoke = true; return nil },
	}
	got.exit = app.Run(context.Background(), args)
	got.stdout, got.stderr = out.String(), errs.String()
	return got
}

func TestRun_buildsTheInputFromTheArguments(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"one", "cart", "a"}, `{"target":"cart","to":"a"}`},
		{[]string{"one", "--target=cart", "--all"}, `{"all":"true","target":"cart"}`},
		{[]string{"one", "--all", "false", "cart"}, `{"all":"false","target":"cart"}`},
		{[]string{"one", "--names", "a", "--names", "b"}, `{"names":["a","b"]}`},
		{[]string{"one", "--names", `["a","b"]`}, `{"names":["a","b"]}`},
		{[]string{"one", "--changes", `{"op":1}`}, `{"changes":["{\"op\":1}"]}`},
		{[]string{"one", "--set", `{"a":1}`}, `{"set":"{\"a\":1}"}`},
		{[]string{"one", "--extra", `{"a":1}`}, `{"extra":{"a":1}}`},
		{[]string{"one", "--extra", `word`}, `{"extra":"word"}`},
		{[]string{"one", "-"}, `{"target":"from stdin"}`},
		{[]string{"one", "--unknown", "1"}, `{"unknown":"1"}`},
		{[]string{"one", "@"}, `{"target":"@"}`},
		{[]string{"one", "@import url(x);"}, `{"target":"@import url(x);"}`},
		{[]string{"many", "a", "b"}, `{"names":["a","b"]}`},
	}
	for _, test := range tests {
		s := &server{}
		if got := run(t, s, test.args...); got.exit != 0 || string(s.input) != test.want {
			t.Errorf("%v: exit %d, input %s, %s", test.args, got.exit, s.input, got.stderr)
		}
	}
}

func TestRun_sendsTheOperationAndPrintsTheAnswer(t *testing.T) {
	s := &server{}
	got := run(t, s, "--project", "/p", "one", "a")
	if got.stdout != "done\n" || s.accept != "text/plain" || s.operation != "one" || got.project != "/p" {
		t.Errorf("%+v %+v", got, s)
	}
	got = run(t, s, "one", "a", "--json", "--project=/q")
	if s.accept != "application/json" || got.project != "/q" {
		t.Errorf("%+v %+v", got, s)
	}
}

func TestRun_reportsMistakesWithAFix(t *testing.T) {
	tests := []struct {
		args   []string
		exit   int
		stderr string
	}{
		{[]string{"nope"}, 2, `there is no command "nope"`},
		{[]string{"help", "nope"}, 2, "one, many"},
		{[]string{"one", "a", "a", "c"}, 2, `does not take the argument "c"`},
		{[]string{"one", "--to"}, 2, "--to has no value"},
		{[]string{"one", "--to", "a", "--to", "b"}, 2, "--to is given twice"},
		{[]string{"one", "@nope.txt"}, 2, "cannot read @nope.txt"},
		{[]string{"--project"}, 2, "--project has no value"},
		{[]string{"serve", "--port", "x"}, 1, "config.invalid"},
		{[]string{"serve", "--idle", "x"}, 2, "not a time"},
		{[]string{"serve", "--nope"}, 2, "serve does not take"},
		{[]string{"open", "cart"}, 2, `open does not take "cart"`},
		{[]string{"init", "folder"}, 2, `init does not take "folder"`},
		{[]string{"stop", "--now"}, 2, `stop does not take "--now"`},
		{[]string{"mcp", "x"}, 2, `mcp does not take "x"`},
		{[]string{"doctor", "x"}, 2, `doctor does not take "x"`},
		{[]string{"version", "x"}, 2, `version does not take "x"`},
	}
	for _, test := range tests {
		got := run(t, &server{}, test.args...)
		if got.exit != test.exit || !strings.Contains(got.stderr, test.stderr) || !strings.Contains(got.stderr, "\nfix: ") {
			t.Errorf("%v: exit %d, %q", test.args, got.exit, got.stderr)
		}
	}
}

func TestRun_printsFaultsAsCodeMessageAndFix(t *testing.T) {
	got := run(t, &server{err: fault.New(fault.Conflict, "a.b", "no", "do this")}, "one", "x")
	if got.exit != 1 || got.stderr != "a.b: no\nfix: do this\n" {
		t.Errorf("%+v", got)
	}
	for _, command := range []string{"open", "stop"} {
		got = run(t, &server{err: errors.New("odd")}, command)
		if got.exit != 1 || !strings.HasPrefix(got.stderr, "internal: odd\nfix: Run `oac doctor`") {
			t.Errorf("%s: %+v", command, got)
		}
	}
}

func TestRun_hasItsOwnCommands(t *testing.T) {
	tests := []struct {
		args   []string
		stdout string
	}{
		{nil, "one <target> [to]"},
		{[]string{"help"}, "operations"},
		{[]string{"help", "one"}, "--target string required: what"},
		{[]string{"one", "--help"}, "--to string (a, b)"},
		{[]string{"help", "one"}, "--extra any"},
		{[]string{"help", "one"}, `{"target":"a"}`},
		{[]string{"version"}, "v1"},
		{[]string{"help", "serve"}, "serve [--port N]"},
		{[]string{"serve", "--help"}, "serve [--port N]"},
		{[]string{"init", "--help"}, "create design/ here"},
		{[]string{"stop", "-h"}, "stop the server"},
		{[]string{"open"}, "http://127.0.0.1:4700/"},
		{[]string{"stop"}, "no server is running"},
	}
	for _, test := range tests {
		got := run(t, &server{}, test.args...)
		if got.exit != 0 || !strings.Contains(got.stdout, test.stdout) {
			t.Errorf("%v: %+v", test.args, got)
		}
	}
	if got := run(t, &server{stopped: true}, "stop"); got.stdout != "stopped\n" {
		t.Errorf("%+v", got)
	}
	got := run(t, &server{}, "serve", "--port=4800", "--idle", "2s")
	if got.served.Config.Port != 4800 || got.served.Idle != 2*time.Second {
		t.Errorf("%+v", got.served)
	}
	if got := run(t, &server{}, "mcp", "--help"); got.spoke {
		t.Error("mcp --help ran it")
	}
	if got := run(t, &server{}, "mcp"); !got.spoke {
		t.Error("mcp did not run")
	}
}

func TestDoctor(t *testing.T) {
	for name, c := range map[string]struct {
		server server
		exit   int
		says   []string
	}{
		"all is well":     {server{}, 0, []string{"ok: oac v1", "ok: browser, Chrome/1", "ok: canvas, at http://127.0.0.1:4700/"}},
		"no browser":      {server{browser: fault.New(fault.Unavailable, "a.b", "no browser", "get one")}, 1, []string{"problem: browser, no browser\n  fix: get one", "ok: canvas", "1 of 2 checks failed"}},
		"no server":       {server{err: errors.New("odd")}, 1, []string{"ok: browser", "problem: canvas, odd\n  fix: "}},
		"before oac init": {server{err: fault.New(fault.NotFound, config.CodeNoProject, "none", "init")}, 0, []string{"ok: canvas, none here yet: run `oac init`"}},
	} {
		got := run(t, &c.server, "doctor")
		for _, want := range c.says {
			if got.exit != c.exit || !strings.Contains(got.stdout+got.stderr, want) {
				t.Errorf("%s: misses %q: %+v", name, want, got)
			}
		}
	}
}

func TestRun_warnsEarlyThatThereIsNoBrowser(t *testing.T) {
	for _, command := range []string{"open", "serve"} {
		got := run(t, &server{browser: fault.New(fault.Unavailable, "a.b", "no browser", "get one")}, command)
		if got.exit != 0 || got.stderr != "warning: no browser\nfix: get one\n" || strings.Contains(got.stdout, "browser") {
			t.Errorf("%s: %+v", command, got)
		}
	}
}
