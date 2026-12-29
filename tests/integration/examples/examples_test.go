//go:build integration

// Package examples_test holds the examples to what the tool asks of any design.
package examples_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const limit = 90 * time.Second

type project struct {
	t            *testing.T
	binary, root string
}

// open copies an example, so that its server and history stay out of the repository.
func open(t *testing.T, binary, design string) project {
	t.Helper()
	p := project{t: t, binary: binary, root: t.TempDir()}
	source := os.DirFS(design)
	if err := os.CopyFS(filepath.Join(p.root, "design"), source); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(p.root, "design", ".oac")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.run("stop") })
	return p
}

func (p project) run(args ...string) string {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	command := exec.CommandContext(ctx, p.binary, append([]string{"--project", p.root}, args...)...)
	command.WaitDelay = time.Second
	var out, problems strings.Builder
	command.Stdout, command.Stderr = &out, &problems
	if err := command.Run(); err != nil {
		p.t.Errorf("oac %s: %v\n%s%s", strings.Join(args, " "), err, out.String(), problems.String())
	}
	return out.String()
}

func build(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "oac")
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../../cmd/oac").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return binary
}

func TestExamples(t *testing.T) {
	binary := build(t)
	designs, err := filepath.Glob("../../../examples/*/design")
	if err != nil || len(designs) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	for _, design := range designs {
		t.Run(filepath.Base(filepath.Dir(design)), func(t *testing.T) {
			p := open(t, binary, design)
			if status := p.run("status"); strings.Contains(status, "problems") {
				t.Errorf("the example has problems:\n%s", status)
			}
			if check := p.run("check"); !strings.HasPrefix(check, "0 errors, 0 warnings") && !strings.HasPrefix(check, "no problems") {
				t.Errorf("check finds:\n%s", check)
			}
			flows, err := filepath.Glob(filepath.Join(design, "flows", "*.json"))
			if err != nil {
				t.Fatal(err)
			}
			for _, flow := range flows {
				p.plays(strings.TrimSuffix(filepath.Base(flow), ".json"))
			}
		})
	}
}

// TestExampleApp compares the app written from the handoff of the bakery with its design.
func TestExampleApp(t *testing.T) {
	const example = "../../../examples/bakery/"
	app := http.NewServeMux()
	app.Handle("/", http.FileServer(http.Dir(example+"web/html")))
	app.HandleFunc("/tokens.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, example+"web/tokens.css")
	})
	server := httptest.NewServer(app)
	defer server.Close()
	p := open(t, build(t), example+"design")
	for frame, address := range map[string]string{
		"breads": "", "breads-desktop": "", "breads-dark": "theme=dark", "ready": "screen=ready",
		"pay-declined": "screen=pay&status=declined&email=ana@example.com",
	} {
		if out := p.run("compare", frame, server.URL+"/?"+address); !strings.HasPrefix(out, "100% the same") || strings.Contains(out, "moved") {
			t.Errorf("%s: %s", frame, out)
		}
	}
}

func (p project) plays(flow string) {
	p.t.Helper()
	var out struct {
		OK       bool     `json:"ok"`
		Problems []string `json:"problems"`
	}
	text := p.run("play", flow, "--json")
	if err := json.Unmarshal([]byte(text), &out); err != nil || !out.OK || len(out.Problems) > 0 {
		p.t.Errorf("%s does not play cleanly: %v\n%s", flow, err, text)
	}
}
