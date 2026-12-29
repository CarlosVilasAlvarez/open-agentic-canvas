//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
)

// A button in the top left corner, so that a place of the frame is known to be on it.
const payBoard = `<main data-id="page"><button data-id="pay" style="display:block;width:200px;height:60px">Pay</button></main>`

// say posts a note the way the person's own page does.
func say(t *testing.T, url, note string) answer {
	t.Helper()
	return do(t, "POST", url+"/view/notes", note, map[string]string{"Content-Type": "application/json", "Origin": url})
}

// said posts a note that has to be taken.
func said(t *testing.T, url, note string) noting.Note {
	t.Helper()
	got := say(t, url, note)
	var left noting.Note
	if got.status != 201 || json.Unmarshal([]byte(got.body), &left) != nil {
		t.Fatalf("%s: %d %s", note, got.status, got.body)
	}
	return left
}

// seenByThePerson are the notes as the viewer gets them.
func seenByThePerson(t *testing.T, url string) []noting.Note {
	t.Helper()
	got := do(t, "GET", url+"/view/notes", "", nil)
	var all struct{ Notes []noting.Note }
	if got.status != 200 || json.Unmarshal([]byte(got.body), &all) != nil {
		t.Fatalf("notes: %d %s", got.status, got.body)
	}
	return all.Notes
}

type ran struct {
	out, errs string
	exit      int
}

// later runs the command line in the background.
func (p *project) later(args ...string) <-chan ran {
	done := make(chan ran, 1)
	go func() {
		out, errs, exit := p.run("", args...)
		done <- ran{out, errs, exit}
	}()
	return done
}

// stillWaiting gives a command the time to be seen waiting.
func stillWaiting(t *testing.T, done <-chan ran) {
	t.Helper()
	select {
	case r := <-done:
		t.Fatalf("it did not wait: %+v", r)
	case <-time.After(500 * time.Millisecond):
	}
}

func finished(t *testing.T, done <-chan ran) ran {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(20 * time.Second):
		t.Fatal("still waiting")
		return ran{}
	}
}

const reminder = "new from the person on the canvas: 1. Read it with notes"

func TestNotes_goFromThePersonToAWaitingAgentAndBack(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	url := p.url()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	events := subscribe(t, ctx, url)

	waiting := p.later("notes", "--wait", "30")
	stillWaiting(t, waiting)
	said(t, url, `{"kind":"comment","frame":"cart","element":"cart/pay","x":10,"y":10,"text":"Make it larger"}`)
	if got := finished(t, waiting); got.exit != 0 || !strings.Contains(got.out, `1. cart/pay: "Make it larger"`) ||
		!strings.Contains(got.out, `notes {"done":[1]`) {
		t.Fatalf("%+v", got)
	}
	await(t, events, "event: notes")

	// Without an element, the place says what the note is about.
	if note := said(t, url, `{"kind":"comment","frame":"cart","x":100,"y":30,"text":"Green"}`); note.ID != 2 || note.Element != "cart/pay" {
		t.Errorf("%+v", note)
	}
	if out := p.ok("outline", "cart"); !strings.Contains(out, reminder) {
		t.Errorf("outline has no reminder:\n%s", out)
	}
	if out := p.ok("status"); strings.Contains(out, "Read it with notes") || !strings.Contains(out, "notes") {
		t.Errorf("status: %s", out)
	}
	if out := p.ok("notes"); !strings.Contains(out, `2. cart/pay: "Green"`) {
		t.Errorf("notes: %s", out)
	}
	if out := p.ok("outline", "cart"); strings.Contains(out, "from the person") {
		t.Errorf("reminded of what was read:\n%s", out)
	}

	if out := p.ok("notes", "--done", "1", "--done", "2", "--reply", "Both done"); out != "2 done\nno open notes\n" {
		t.Errorf("done: %q", out)
	}
	await(t, events, "event: notes")
	for _, note := range seenByThePerson(t, url) {
		if !note.Done || !note.Seen || note.Reply != "Both done" {
			t.Errorf("the person sees %+v", note)
		}
	}
	if out := p.ok("notes", "--all"); strings.Count(out, "(done: \"Both done\")") != 2 {
		t.Errorf("all: %s", out)
	}
	if out := p.ok("notes", "--wait", "1"); !strings.Contains(out, "left none meanwhile") {
		t.Errorf("after the wait: %s", out)
	}
	if _, errs, exit := p.run("", "notes", "--done", "7"); exit != 1 || !strings.HasPrefix(errs, "note.missing: ") {
		t.Errorf("exit %d: %q", exit, errs)
	}
	for _, id := range []string{"1", "2"} {
		if got := do(t, "DELETE", url+"/view/notes/"+id, "", map[string]string{"Origin": url}); got.status != 204 {
			t.Errorf("remove %s: %d %s", id, got.status, got.body)
		}
	}
	if got := do(t, "DELETE", url+"/view/notes/1", "", map[string]string{"Origin": url}); got.status != 404 || !strings.Contains(got.body, "note.missing") {
		t.Errorf("removed twice: %d %s", got.status, got.body)
	}
}

func TestNotes_outliveTheServer(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	said(t, p.url(), `{"kind":"comment","frame":"cart","element":"cart/pay","text":"Before the restart"}`)
	first, _ := p.record()
	p.ok("stop")
	if out := p.ok("notes"); !strings.Contains(out, `1. cart/pay: "Before the restart"`) {
		t.Errorf("after the restart: %s", out)
	}
	if second, _ := p.record(); second.PID == first.PID {
		t.Fatal("the server did not restart")
	}
	url := p.url()
	if note := said(t, url, `{"kind":"comment","frame":"cart","element":"cart/pay","text":"After"}`); note.ID != 2 {
		t.Errorf("%+v", note)
	}
	if all := seenByThePerson(t, url); len(all) != 2 || !all[0].Seen {
		t.Errorf("%+v", all)
	}
}

func TestNotes_aDamagedFileIsSetAsideNotLost(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	p.ok("stop")
	path := filepath.Join(p.root, "design/.oac/notes.json")
	const damaged = `[{"id":1,"text":"half of a fi`
	if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := p.ok("notes"); !strings.Contains(out, "no open notes") {
		t.Errorf("notes: %s", out)
	}
	aside, err := filepath.Glob(path + ".damaged-*")
	if err != nil || len(aside) != 1 {
		t.Fatalf("set aside: %v %v", aside, err)
	}
	if data, err := os.ReadFile(aside[0]); err != nil || string(data) != damaged {
		t.Errorf("set aside: %q %v", data, err)
	}
	said(t, p.url(), `{"kind":"comment","frame":"cart","element":"cart/pay","text":"a new start"}`)
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "a new start") {
		t.Errorf("notes.json: %q %v", data, err)
	}
}

func TestNotes_keepEveryOneWhenPersonAndAgentWriteAtOnce(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	url := p.url()
	const first, more = 5, 16
	for i := range first {
		said(t, url, fmt.Sprintf(`{"kind":"comment","frame":"cart","element":"cart/pay","text":"first %d"}`, i))
	}
	p.ok("notes")
	var writing sync.WaitGroup
	for i := range more {
		writing.Go(func() {
			// Every fourth one has to ask the browser what is at its place.
			element := "cart/pay"
			if i%4 == 0 {
				element = ""
			}
			note := fmt.Sprintf(`{"kind":"comment","frame":"cart","element":%q,"x":100,"y":30,"text":"more %d"}`, element, i)
			if got := say(t, url, note); got.status != 201 {
				t.Errorf("say %d: %d %s", i, got.status, got.body)
			}
		})
	}
	for id := 1; id <= first; id++ {
		writing.Go(func() {
			if _, errs, exit := p.run("", "notes", "--done", strconv.Itoa(id), "--reply", "ok"); exit != 0 {
				t.Errorf("done %d: %s", id, errs)
			}
		})
	}
	writing.Wait()

	check := func(all []noting.Note) {
		t.Helper()
		var ids []int
		done := 0
		texts := map[string]bool{}
		for _, note := range all {
			ids, texts[note.Text] = append(ids, note.ID), true
			if note.Done {
				done++
			}
		}
		slices.Sort(ids)
		if len(all) != first+more || len(slices.Compact(ids)) != first+more || len(texts) != first+more || done != first {
			t.Errorf("%d notes, %d ids, %d texts, %d done: %+v", len(all), len(ids), len(texts), done, all)
		}
	}
	check(seenByThePerson(t, url))
	p.ok("stop")
	check(seenByThePerson(t, p.url()))
}

// A server told to leave does not sit out the wait of an agent, nor leaves it without an answer.
func TestNotes_waitingEndsWhenTheServerStops(t *testing.T) {
	p := newProject(t)
	p.ok("status")
	waiting := p.later("notes", "--wait", "60")
	stillWaiting(t, waiting)
	start := time.Now()
	p.ok("stop")
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("stop took %v", took)
	}
	if got := finished(t, waiting); got.exit != 0 || !strings.Contains(got.out, "no open notes") {
		t.Errorf("%+v", got)
	}
	log, err := os.ReadFile(filepath.Join(p.root, "design/.oac/server.log"))
	if err != nil || strings.Contains(string(log), "internal") {
		t.Errorf("log: %v %s", err, log)
	}
}

func TestNotes_tickingNeverHidesAChangeOfMindThatWasNotRead(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	p.ok("variants", "cart", "Calm", "Bold")
	url := p.url()
	said(t, url, `{"kind":"choice","frame":"cart-b"}`)
	p.ok("notes")
	// The person changes their mind while the agent is still keeping the first choice.
	changed := said(t, url, `{"kind":"choice","frame":"cart-c"}`)
	_, errs, exit := p.run("", "notes", "--done", "1")
	if exit != 1 || !strings.HasPrefix(errs, "note.unread: ") {
		t.Errorf("exit %d: %q", exit, errs)
	}
	all := seenByThePerson(t, url)
	if len(all) != 1 || all[0].ID != changed.ID || all[0].Done {
		t.Errorf("%+v", all)
	}
	if out := p.ok("notes"); !strings.Contains(out, `variants {"keep":"cart-c"}`) {
		t.Errorf("notes: %s", out)
	}
	p.ok("notes", "--done", strconv.Itoa(changed.ID))
}

// A section the agent made to choose from has no board to keep, so the note must not say so.
func TestNotes_aChoiceSaysOnlyWhatTheSectionAllows(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	p.ok("canvas", "--changes", `[{"op":"add-section","id":"moods","title":"Moods","choose":true},
{"op":"add-frame","id":"calm","board":"cart","size":"phone","section":"moods"},
{"op":"add-frame","id":"bold","board":"cart","size":"phone","section":"moods"}]`)
	said(t, p.url(), `{"kind":"choice","frame":"bold"}`)
	out := p.ok("notes")
	if !strings.Contains(out, "bold: chooses it among those of section moods") || strings.Contains(out, "keep") {
		t.Errorf("notes: %s", out)
	}
}

func TestNotes_takeWordsOnlyFromTheCanvasOfItsOwners(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", payBoard, "--size", "phone")
	url := p.url()
	const note = `{"kind":"comment","frame":"cart","element":"cart/pay","text":"hello"}`
	const remote = "box.tail1234.ts.net"
	tailnet := func(more ...string) map[string]string {
		headers := map[string]string{"Host": remote, "Content-Type": "application/json", "Origin": "https://" + remote}
		for i := 0; i < len(more); i += 2 {
			headers[more[i]] = more[i+1]
		}
		return headers
	}
	own := map[string]string{"Content-Type": "application/json", "Origin": url}
	tests := []struct {
		name, method, path, body string
		headers                  map[string]string
		status                   int
		holds                    string
	}{
		{"no origin", "POST", "/view/notes", note, asJSON, 403, "http.origin"},
		{"foreign origin", "POST", "/view/notes", note, map[string]string{"Content-Type": "application/json", "Origin": "http://evil.test"}, 403, "http.origin"},
		{"a board", "POST", "/view/notes", note, map[string]string{"Content-Type": "application/json", "Origin": "null"}, 403, "http.origin"},
		{"a form", "POST", "/view/notes", note, map[string]string{"Content-Type": "text/plain", "Origin": url}, 415, "http.content_type"},
		{"not JSON", "POST", "/view/notes", "hello", own, 400, "note.syntax"},
		{"nothing said", "POST", "/view/notes", `{"kind":"comment","frame":"cart"}`, own, 400, "note.invalid"},
		{"no such frame", "POST", "/view/notes", `{"kind":"comment","frame":"gone","text":"a"}`, own, 404, "note.missing"},
		{"nothing to choose", "POST", "/view/notes", `{"kind":"choice","frame":"cart"}`, own, 400, "note.invalid"},
		{"a revision to come", "POST", "/view/notes", `{"kind":"return","frame":"cart","rev":99}`, own, 400, "note.invalid"},
		{"the internet through the tailnet", "POST", "/view/notes", note, tailnet("Tailscale-User-Login", "a@b.c", "Tailscale-Funnel-Request", "?1"), 403, "http.view_only"},
		{"an unnamed one of the tailnet", "POST", "/view/notes", note, tailnet(), 403, "http.view_only"},
		{"somebody of the tailnet", "POST", "/view/notes", note, tailnet("Tailscale-User-Login", "a@b.c"), 201, `"text":"hello"`},
		{"who looks from the tailnet", "GET", "/view/notes", "", map[string]string{"Host": remote}, 200, `"text":"hello"`},
		{"operations from the tailnet", "POST", "/api/notes", "{}", p.authorised(tailnet("Tailscale-User-Login", "a@b.c")), 403, "http.view_only"},
		{"remove without origin", "DELETE", "/view/notes/1", "", nil, 403, "http.origin"},
		{"remove by the tailnet", "DELETE", "/view/notes/1", "", tailnet("Tailscale-User-Login", "a@b.c"), 204, ""},
	}
	for _, test := range tests {
		got := do(t, test.method, url+test.path, test.body, test.headers)
		if got.status != test.status || !strings.Contains(got.body, test.holds) {
			t.Errorf("%s: %d %.300s", test.name, got.status, got.body)
		}
	}
}
