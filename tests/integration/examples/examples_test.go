//go:build integration

// Package examples_test holds the examples to what the tool asks of any design.
package examples_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/tests/testkit"
)

var binary string

func TestMain(m *testing.M) { testkit.Main(m, &binary) }

// open copies an example, so that its server and history stay out of the repository.
func open(t *testing.T, design string) testkit.Project {
	t.Helper()
	p := testkit.Project{T: t, Binary: binary, Root: t.TempDir()}
	if err := os.CopyFS(filepath.Join(p.Root, "design"), os.DirFS(design)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(p.Root, "design", ".oac")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Run("stop") })
	return p
}

func TestExamples(t *testing.T) {
	designs, err := filepath.Glob("../../../examples/*/design")
	if err != nil || len(designs) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	for _, design := range designs {
		t.Run(filepath.Base(filepath.Dir(design)), func(t *testing.T) {
			p := open(t, design)
			if status := p.Run("status"); strings.Contains(status, "problems") {
				t.Errorf("the example has problems:\n%s", status)
			}
			if check := p.Run("check"); !strings.HasPrefix(check, "0 errors, 0 warnings") && !strings.HasPrefix(check, "no problems") {
				t.Errorf("check finds:\n%s", check)
			}
			flows, err := filepath.Glob(filepath.Join(design, "flows", "*.json"))
			if err != nil {
				t.Fatal(err)
			}
			for _, flow := range flows {
				plays(p, strings.TrimSuffix(filepath.Base(flow), ".json"))
			}
		})
	}
}

func TestExampleApp(t *testing.T) {
	const example = "../../../examples/bakery/"
	app := http.NewServeMux()
	app.Handle("/", http.FileServer(http.Dir(example+"web/html")))
	app.HandleFunc("/tokens.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, example+"web/tokens.css")
	})
	server := httptest.NewServer(app)
	defer server.Close()
	p := open(t, example+"design")
	for frame, address := range map[string]string{
		"breads": "", "breads-desktop": "", "breads-dark": "theme=dark", "ready": "screen=ready",
		"pay-declined": "screen=pay&status=declined&email=ana@example.com",
	} {
		if out := p.Run("compare", frame, server.URL+"/?"+address); !strings.HasPrefix(out, "100% the same") || strings.Contains(out, "moved") {
			t.Errorf("%s: %s", frame, out)
		}
	}
}

func plays(p testkit.Project, flow string) {
	p.T.Helper()
	var out struct {
		OK       bool     `json:"ok"`
		Problems []string `json:"problems"`
	}
	text := p.Run("play", flow, "--json")
	if err := json.Unmarshal([]byte(text), &out); err != nil || !out.OK || len(out.Problems) > 0 {
		p.T.Errorf("%s does not play cleanly: %v\n%s", flow, err, text)
	}
}
