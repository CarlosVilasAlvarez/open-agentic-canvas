package delivering_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/pixels"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

// project is the files of a project in memory, with the pictures kept and the web.
type project struct {
	mutex sync.Mutex
	files map[string]string
	web   map[string]string
}

func (p *project) ReadProject(_ context.Context, name string) ([]byte, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	text, ok := p.files[name]
	if !ok {
		return nil, fault.Newf(fault.NotFound, "file.missing", "no %s", name)
	}
	return []byte(text), nil
}

func (p *project) SaveProject(_ context.Context, name string, data []byte) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.files[name] = string(data)
	return nil
}

func (p *project) SaveShot(ctx context.Context, name string, data []byte) (string, error) {
	return "shots/" + name, p.SaveProject(ctx, "shots/"+name, data)
}

func (p *project) FetchFor(ctx context.Context, _, address string) ([]byte, string, error) {
	return p.Fetch(ctx, address)
}

func (p *project) Fetch(_ context.Context, address string) ([]byte, string, error) {
	text, ok := p.web[address]
	if !ok {
		return nil, "", errors.New("not there")
	}
	return []byte(text), "text/css", nil
}

type measure map[string]delivering.Layout

func (m measure) Measure(_ context.Context, frame string) (delivering.Layout, error) {
	return m[frame], nil
}

// painted is a browser whose pictures are real PNG files: white, with a black square on the
// pages of the web.
type painted struct{ *testdoubles.Browser }

type paintedPage struct {
	ports.Page
	spec ports.PageSpec
}

func (b painted) Open(ctx context.Context, spec ports.PageSpec) (ports.Page, error) {
	page, err := b.Browser.Open(ctx, spec)
	return paintedPage{page, spec}, err
}

func (p paintedPage) Screenshot(context.Context, ports.Shot) ([]byte, error) {
	img := pixels.New(40, 40)
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	if strings.HasPrefix(p.spec.URL, "http://other") {
		for y := range 10 {
			for x := range 10 {
				copy(img.Pix[4*(y*40+x):], []byte{0, 0, 0, 255})
			}
		}
	}
	return img.Encode()
}

type fixture struct {
	service *delivering.Service
	project *project
	browser *testdoubles.Browser
	design  *workspace.Workspace
	disk    *testdoubles.Disk
	answers map[string]any
}

var shop = map[string]string{
	"canvas.json": `{"title":"Shop","pages":[{"id":"main","sections":[{"id":"cart","title":"Cart","note":"Pay fast","frames":[
{"id":"cart","board":"cart","size":"phone"},{"id":"cart-desktop","board":"cart","size":"desktop"},{"id":"done","board":"done","size":"phone"}]}]}]}`,
	"tokens.json":    `{"color":{"ink":"#102030"}}`,
	"styles.css":     `@import url("https://fonts.test/f.css");`,
	"assets/dot.svg": `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	"boards/cart.html": `<script type="application/json" data-state>{"status":{"values":["idle","sent"],"default":"idle"}}</script>
<main><h1>Your cart</h1><img src="assets/dot.svg" alt="dot"><p data-if="status == 'sent'">Sent</p>
<button data-id="pay" data-on-click="status = 'sent'">Pay</button><c-tag label="new"></c-tag><a data-id="next" href="board:done">Next</a></main>`,
	"boards/done.html":    `<main><h1>Done</h1></main>`,
	"components/tag.html": `<script type="application/json" data-props>{"label":{"default":"x","values":["x","new"]}}</script><span><slot></slot>{{label}}</span>`,
	"flows/buy.json":      `{"start":"cart","steps":[{"tap":"pay","note":"once"},{"set":{"status":"idle"}},{"type":"pay","text":"1"},{"expect":"done"}]}`,
}

func open(t *testing.T, design map[string]string) *fixture {
	t.Helper()
	w, disk, err := testdoubles.Open(maps.Clone(design))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		project: &project{files: map[string]string{}, web: map[string]string{"https://fonts.test/f.css": "@font-face{src:url(https://fonts.test/a.woff2)}", "https://fonts.test/a.woff2": "font"}},
		browser: &testdoubles.Browser{}, design: w, disk: disk, answers: map[string]any{},
	}
	f.browser.Answer = f.answer
	layouts := measure{
		"cart": {Width: 390, Height: 844, Elements: []delivering.Measured{
			{ID: "cart/main", Tag: "main", Width: 390, Height: 844, Styles: map[string]delivering.Style{"color": {Value: "rgb(16, 32, 48)", Token: "color-ink"}}},
			{ID: "cart/pay", Depth: 1, Tag: "button", Text: "Pay", Styles: map[string]delivering.Style{"display": {Value: "block"}}},
		}, Animations: []delivering.Motion{{ID: "cart/pay", Name: "pop", Type: "css animation", Duration: 300, Delay: 20, Iterations: 2, Easing: "ease", Properties: []string{"opacity"},
			Keyframes: []map[string]any{{"opacity": "0"}, {"opacity": "1"}}}}},
		"cart-desktop": {Width: 1440, Height: 900, Elements: []delivering.Measured{
			{ID: "cart/main", Tag: "main", Width: 1440, Height: 900, Styles: map[string]delivering.Style{"display": {Value: "grid"}}},
		}},
	}
	f.service = delivering.New(delivering.Deps{
		Workspace: w, Browser: painted{f.browser}, BaseURL: func() string { return "http://boards" },
		Project: f.project, Shots: f.project, Measure: layouts, Fetcher: f.project,
		CaptureScript: "capture", RuntimeScript: "runtime",
	})
	return f
}

// answer gives the value of the first key that the expression contains.
func (f *fixture) answer(_ ports.PageSpec, expression string) (any, error) {
	for _, key := range slices.Sorted(maps.Keys(f.answers)) {
		if strings.Contains(expression, key) {
			if err, ok := f.answers[key].(error); ok {
				return nil, err
			}
			return f.answers[key], nil
		}
	}
	return nil, nil
}

func (f *fixture) file(name string) string {
	file, _ := f.design.Snapshot().File(name)
	return string(file.Data)
}

func wantFault(t *testing.T, err error, code string) {
	t.Helper()
	found := new(fault.Error)
	if !errors.As(err, &found) || found.Code != code {
		t.Fatalf("error %v, want %s", err, code)
	}
}

// minimalPDF is a one page file the way a browser writes it.
func minimalPDF() []byte {
	objects := []string{
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/Contents 4 0 R>>", "<</Length 2>>stream\nq\nendstream",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, body := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	at := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<</Size 5/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", at)
	return []byte(b.String())
}

type printing struct{ painted }

type printingPage struct{ ports.Page }

func (b printing) Open(ctx context.Context, spec ports.PageSpec) (ports.Page, error) {
	page, err := b.painted.Open(ctx, spec)
	return printingPage{page}, err
}

func (printingPage) PDF(context.Context) ([]byte, error) { return minimalPDF(), nil }
