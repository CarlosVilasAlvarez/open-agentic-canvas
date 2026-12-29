//go:build integration

package server_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/chromium"
)

// tab is a page of the viewer as the person has it open. The client has no input of its own, so
// keys and presses are events made in the page.
type tab struct {
	t    *testing.T
	ctx  context.Context
	page ports.Page
}

func watch(t *testing.T, url string) tab {
	t.Helper()
	browser := chromium.New(chromium.Options{Binary: os.Getenv("OAC_CHROMIUM")})
	t.Cleanup(func() {
		if err := browser.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	t.Cleanup(cancel)
	page, err := browser.Open(ctx, ports.PageSpec{URL: url, Width: 1280, Height: 800})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(page.Close)
	return tab{t, ctx, page}
}

func (b tab) run(script string) {
	b.t.Helper()
	if err := b.page.Evaluate(b.ctx, script, nil); err != nil {
		b.t.Fatalf("%s: %v", script, err)
	}
}

// until waits for an expression of the page to be true.
func (b tab) until(expression string) {
	b.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var holds bool
		if err := b.page.Evaluate(b.ctx, "Boolean("+expression+")", &holds); err != nil {
			b.t.Fatalf("%s: %v", expression, err)
		}
		if holds {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("never: %s (%s)", expression, strings.Join(b.page.Problems(), "; "))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (b tab) key(on, key string) {
	b.t.Helper()
	b.run(fmt.Sprintf(`%s.dispatchEvent(new KeyboardEvent('keydown', {key: %q, bubbles: true, cancelable: true}))`, on, key))
}

// clean says that nothing failed in the page.
func (b tab) clean() {
	b.t.Helper()
	if problems := b.page.Problems(); len(problems) > 0 {
		b.t.Errorf("problems of the page: %q", problems)
	}
}

func TestViewer_thePersonAddsANoteByPointing(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	url := p.url()
	b := watch(t, url+"/")
	const frame = `document.querySelector('.frame[data-id="cart"]')`
	b.until(frame + ` && ` + frame + `.querySelector('iframe')`)
	b.key("window", "n")
	b.until(`document.querySelector('#note').getAttribute('aria-pressed') === 'true'`)
	// A press on the button, which is in the top left corner of the frame.
	b.run(`(() => {
const frame = ` + frame + `, box = frame.getBoundingClientRect(), zoom = box.width / 390;
const at = {clientX: box.x + 100 * zoom, clientY: box.y + 30 * zoom, pointerId: 1, button: 0, bubbles: true};
frame.dispatchEvent(new PointerEvent('pointerdown', at));
frame.dispatchEvent(new PointerEvent('pointerup', at));
})()`)
	b.until(`document.querySelector('.card textarea')`)
	b.run(`document.querySelector('.card textarea').value = 'Say the price on it'`)
	b.key(`document.querySelector('.card textarea')`, "Enter")
	b.until(`document.querySelector('.card').hidden && document.querySelector('.pin')`)
	all := seenByThePerson(t, url)
	if len(all) != 1 || all[0].Kind != "comment" || all[0].Element != "cart/pay" || all[0].Text != "Say the price on it" {
		t.Errorf("%+v", all)
	}
	b.clean()
}

func TestViewer_thePersonChoosesOnTheComparePageWithTheKeyboard(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	p.ok("variants", "cart", "Calm", "Bold")
	url := p.url()
	b := watch(t, url+"/compare/cart-variants")
	const picked = `[...document.querySelectorAll('#strip button')].findIndex(e => e.getAttribute('aria-current') === 'true')`
	b.until(`document.querySelectorAll('#strip button').length === 3 && ` + picked + ` === 0`)
	b.key("window", "ArrowRight")
	b.key("window", "ArrowRight")
	b.until(picked + ` === 2`)
	b.key("window", "ArrowLeft")
	b.until(picked + ` === 1`)
	b.key("window", "3")
	b.until(picked + ` === 2`)
	b.run(`document.querySelector('#ask').click()`)
	b.until(`document.querySelector('#ask').disabled && document.querySelector('#ask').textContent === 'Chosen'`)
	if all := seenByThePerson(t, url); len(all) != 1 || all[0].Kind != "choice" || all[0].Frame != "cart-c" {
		t.Errorf("%+v", all)
	}
	b.clean()
}

func TestViewer_thePersonAsksToGoBackOnTheHistoryPage(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>First</h1></main>", "--size", "phone")
	url := p.url()
	first := p.rev(url)
	p.ok("write", "cart", "<main><h1>Second</h1></main>")
	b := watch(t, url+"/history/cart")
	b.until(`document.querySelectorAll('#strip button').length === 2 && !document.querySelector('#act').hidden`)
	b.until(`document.querySelector('#ask').textContent === 'Ask to go back to this'`)
	b.run(`document.querySelector('#ask').click()`)
	b.until(`document.querySelector('#ask').disabled && document.querySelector('#ask').textContent === 'Asked'`)
	if all := seenByThePerson(t, url); len(all) != 1 || all[0].Kind != "return" || all[0].Frame != "cart" || all[0].Rev != first {
		t.Errorf("want revision %d: %+v", first, all)
	}
	if out := p.ok("notes"); !strings.Contains(out, fmt.Sprintf(`screenshot {"target":"cart","rev":%d}`, first)) {
		t.Errorf("notes: %s", out)
	}
	// The design as it is has nothing to ask for.
	b.key("window", "1")
	b.until(`document.querySelector('#ask').hidden`)
	b.clean()
}
