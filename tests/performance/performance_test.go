//go:build performance

// Package performance_test holds the budgets of docs/performance.md against the real binary.
package performance_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	boards = 50
	limit  = time.Minute
)

const board = `<script type="application/json" data-state>{"open":false}</script>
<style>.page{padding:var(--space-4);display:grid;gap:var(--space-2)} .row{display:flex;justify-content:space-between}</style>
<main data-id="page" class="page"><h1 data-id="title">Screen %d</h1>
%s<c-button data-id="save" label="Save %d" data-on-click="toggle(open)"></c-button></main>`

const button = `<script type="application/json" data-props>{"label":""}</script>
<style>.button{min-height:44px;background:var(--color-ink);color:#fff}</style><button class="button">{{label}}</button>`

// run starts oac in a project, waits for it and returns its output.
func run(t *testing.T, binary, root string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	command := exec.CommandContext(ctx, binary, append([]string{"--project", root}, args...)...)
	command.WaitDelay = time.Second
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("oac %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func setUp(t *testing.T) (binary, root string) {
	t.Helper()
	binary, root = filepath.Join(t.TempDir(), "oac"), t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../cmd/oac").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	files := map[string]string{
		"components/button.html": button,
		"tokens.json":            `{"color":{"ink":"#17191e"},"space":{"2":"8px","4":"16px"}}`,
	}
	var frames []string
	for i := range boards {
		var rows strings.Builder
		for j := range 40 {
			fmt.Fprintf(&rows, "<div data-id=\"row-%d\" class=\"row\"><span>Item %d</span><b>%d</b></div>\n", j, j, i*j)
		}
		files[fmt.Sprintf("boards/screen-%d.html", i)] = fmt.Sprintf(board, i, rows.String(), i)
		frames = append(frames,
			fmt.Sprintf(`{"id":"screen-%d","board":"screen-%d","size":"phone"}`, i, i),
			fmt.Sprintf(`{"id":"screen-%d-wide","board":"screen-%d","size":"laptop"}`, i, i))
	}
	files["canvas.json"] = `{"title":"Large","pages":[{"id":"all","sections":[{"id":"all","frames":[` + strings.Join(frames, ",") + `]}]}]}`
	for path, text := range files {
		full := filepath.Join(root, "design", path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { run(t, binary, root, "stop") })
	return binary, root
}

// within runs an action many times and fails when the slower tenth is over the budget.
func within(t *testing.T, name string, budget time.Duration, times int, action func(i int)) {
	t.Helper()
	action(-1)
	took := make([]time.Duration, times)
	for i := range took {
		start := time.Now()
		action(i)
		took[i] = time.Since(start)
	}
	slices.Sort(took)
	half, tenth := took[times/2], took[times*9/10]
	t.Logf("%-28s half %-9v slower tenth %-9v budget %v", name, half.Round(10*time.Microsecond), tenth.Round(10*time.Microsecond), budget)
	if tenth > budget {
		t.Errorf("%s takes %v, over its budget of %v", name, tenth, budget)
	}
}

// token is what the operations of the server under test ask for.
var token string

func tokenOf(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "design/.oac/server.json"))
	var record struct{ Token string }
	if err == nil {
		err = json.Unmarshal(data, &record)
	}
	if err != nil {
		t.Fatal(err)
	}
	return record.Token
}

func post(t *testing.T, url, body string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	finish(t, response)
}

func get(t *testing.T, url string) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	finish(t, response)
}

func finish(t *testing.T, response *http.Response) {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.Body.Close() != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %.300s", response.StatusCode, body)
	}
}

func TestBudgets(t *testing.T) {
	binary, root := setUp(t)
	start := time.Now()
	run(t, binary, root, "status")
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("the server takes %v to start", took)
	} else {
		t.Logf("server start with %d frames: %v", 2*boards, took.Round(time.Millisecond))
	}
	url := strings.TrimSuffix(strings.TrimSpace(run(t, binary, root, "open")), "/")
	token = tokenOf(t, root)

	within(t, "command line", 30*time.Millisecond, 50, func(int) { run(t, binary, root, "status") })
	reads := map[string]string{
		"status":  `{}`,
		"outline": `{"target":"screen-7"}`,
		"read":    `{"target":"screen-7/row-3"}`,
		"find":    `{"text":"item 7"}`,
	}
	for name, input := range reads {
		within(t, name, 5*time.Millisecond, 200, func(int) { post(t, url+"/api/"+name, input) })
	}
	edit := func(i int) {
		post(t, url+"/api/edit", fmt.Sprintf(`{"target":"screen-7","changes":[{"at":"title","text":"Edited %d"}]}`, i))
	}
	within(t, "edit", 10*time.Millisecond, 100, edit)
	within(t, "build a frame", 5*time.Millisecond, 100, func(i int) {
		get(t, fmt.Sprintf("%s/render/screen-%d", url, (i+boards)%boards))
	})
	events := listen(t, url)
	within(t, "edit to viewer event", 20*time.Millisecond, 100, func(i int) {
		edit(1000 + i)
		select {
		case <-events:
		case <-time.After(limit):
			t.Fatal("no event")
		}
	})
	within(t, "screenshot", 150*time.Millisecond, 20, func(i int) {
		edit(2000 + i)
		post(t, url+"/api/screenshot", `{"target":"screen-7"}`)
	})
}

// listen returns a channel that receives something for every `frames` event.
func listen(t *testing.T, url string) <-chan struct{} {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url+"/view/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan struct{}, 1000)
	go func() {
		defer response.Body.Close()
		lines := bufio.NewScanner(response.Body)
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "event: frames") {
				events <- struct{}{}
			}
		}
	}()
	return events
}
