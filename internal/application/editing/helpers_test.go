package editing_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

var ctx = context.Background()

type project map[string]string

func (p project) ReadProject(_ context.Context, path string) ([]byte, error) {
	if text, ok := p[path]; ok {
		return []byte(text), nil
	}
	return nil, fault.Newf(fault.NotFound, "project.missing", "there is no %s", path)
}

type fixture struct {
	t         *testing.T
	service   *editing.Service
	workspace *workspace.Workspace
	disk      *testdoubles.Disk
}

func start(t *testing.T, files map[string]string) fixture {
	t.Helper()
	w, disk, err := testdoubles.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	service := editing.New(editing.Deps{Workspace: w, Project: project{
		"src/a.css": ":root{--color-ink:#000}", "src/a.json": `{"space":{"1":"4px"}}`,
	}})
	return fixture{t, service, w, disk}
}

func (f fixture) file(path, want string) {
	f.t.Helper()
	if got := f.disk.Text(path); got != want {
		f.t.Errorf("%s:\n%s\nwant:\n%s", path, got, want)
	}
}

func (f fixture) ok(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// committed checks that the last revision is one of the action.
func (f fixture) committed(rev int, action string) {
	f.t.Helper()
	last := f.workspace.Revisions(1)[0]
	if last.Rev != rev || last.Action != action || last.Summary == "" {
		f.t.Errorf("revision = %d %s %q, want %d %s", last.Rev, last.Action, last.Summary, rev, action)
	}
}

func (f fixture) fails(err error, code, inText string) {
	f.t.Helper()
	found := new(fault.Error)
	if !errors.As(err, &found) {
		f.t.Fatalf("error = %v, want the fault %s", err, code)
	}
	if found.Code != code || !strings.Contains(found.Error(), inText) {
		f.t.Errorf("fault = %s %q, want %s with %q", found.Code, found.Error(), code, inText)
	}
}

func has(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func contains(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("%q does not contain %q", got, part)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func canvasWith(frames string) string {
	return `{"pages":[{"id":"main","sections":[{"id":"shop","frames":[` + frames + `]}]}]}`
}

const cartFrame = `{"id":"cart","board":"cart","size":"phone"}`
