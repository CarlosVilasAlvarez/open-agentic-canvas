//go:build performance

// Package performance_test holds the budgets of docs/performance.md against the real binary.
package performance_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/tests/testkit"
)

const (
	boards     = 50
	eventLimit = time.Minute
)

const board = `<script type="application/json" data-state>{"open":false}</script>
<style>.page{padding:var(--space-4);display:grid;gap:var(--space-2)} .row{display:flex;justify-content:space-between}</style>
<main data-id="page" class="page"><h1 data-id="title">Screen %d</h1>
%s<c-button data-id="save" label="Save %d" data-on-click="toggle(open)"></c-button></main>`

const button = `<script type="application/json" data-props>{"label":""}</script>
<style>.button{min-height:44px;background:var(--color-ink);color:#fff}</style><button class="button">{{label}}</button>`

func setUp(t *testing.T) testkit.Project {
	t.Helper()
	p := testkit.Project{T: t, Binary: testkit.Build(t), Root: t.TempDir()}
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
	for name, text := range files {
		testkit.WriteDesign(t, p.Root, name, text)
	}
	t.Cleanup(func() { p.Run("stop") })
	return p
}

func within(t *testing.T, name string, budget time.Duration, times int, action func(i int)) {
	t.Helper()
	action(0)
	took := make([]time.Duration, times)
	for i := range took {
		start := time.Now()
		action(i + 1)
		took[i] = time.Since(start)
	}
	slices.Sort(took)
	half, tenth := took[times/2], took[times*9/10]
	t.Logf("%-28s half %-9v slower tenth %-9v budget %v", name, half.Round(10*time.Microsecond), tenth.Round(10*time.Microsecond), budget)
	if tenth > budget {
		t.Errorf("%s takes %v, over its budget of %v", name, tenth, budget)
	}
}

type api struct{ url, token string }

func connect(t *testing.T, p testkit.Project) api {
	t.Helper()
	url := strings.TrimSuffix(strings.TrimSpace(p.Run("open")), "/")
	data, err := os.ReadFile(filepath.Join(p.Root, "design/.oac/server.json"))
	var record struct{ Token string }
	if err == nil {
		err = json.Unmarshal(data, &record)
	}
	if err != nil {
		t.Fatal(err)
	}
	return api{url, record.Token}
}

func (a api) call(t *testing.T, operation, body string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, a.url+"/api/"+operation, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+a.token)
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
	p := setUp(t)
	start := time.Now()
	p.Run("status")
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("the server takes %v to start", took)
	} else {
		t.Logf("server start with %d frames: %v", 2*boards, took.Round(time.Millisecond))
	}
	server := connect(t, p)

	within(t, "command line", 30*time.Millisecond, 50, func(int) { p.Run("status") })
	reads := map[string]string{
		"status":  `{}`,
		"outline": `{"target":"screen-7"}`,
		"read":    `{"target":"screen-7/row-3"}`,
		"find":    `{"text":"item 7"}`,
	}
	for name, input := range reads {
		within(t, name, 5*time.Millisecond, 200, func(int) { server.call(t, name, input) })
	}
	edit := func(i int) {
		server.call(t, "edit", fmt.Sprintf(`{"target":"screen-7","changes":[{"at":"title","text":"Edited %d"}]}`, i))
	}
	within(t, "edit", 10*time.Millisecond, 100, edit)
	within(t, "build a frame", 5*time.Millisecond, 100, func(i int) {
		get(t, fmt.Sprintf("%s/render/screen-%d", server.url, i%boards))
	})
	events := listen(t, server.url)
	within(t, "edit to viewer event", 20*time.Millisecond, 100, func(i int) {
		edit(1000 + i)
		select {
		case <-events:
		case <-time.After(eventLimit):
			t.Fatal("no event")
		}
	})
	within(t, "screenshot", 150*time.Millisecond, 20, func(i int) {
		edit(2000 + i)
		server.call(t, "screenshot", `{"target":"screen-7"}`)
	})
}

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
		defer func() { _ = response.Body.Close() }()
		lines := bufio.NewScanner(response.Body)
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "event: frames") {
				events <- struct{}{}
			}
		}
	}()
	return events
}
