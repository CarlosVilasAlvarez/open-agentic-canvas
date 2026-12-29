package delivering

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"mime"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// htmlPages names one file per board; a frame asked for by name gets its own.
func htmlPages(frames []canvas.Frame, targets []string) map[string]canvas.Frame {
	pages := map[string]canvas.Frame{}
	for _, frame := range frames {
		name := frame.Board
		if frame.ID != frame.Board && slices.Contains(targets, frame.ID) {
			name = frame.ID
		}
		if _, taken := pages[name]; !taken {
			pages[name] = frame
		}
	}
	return pages
}

// standalone lets a board work from file://: with no viewer around it, it plays the viewer's
// part itself. Links open the file of the board, and shared state travels in window.name.
func standalone(boards []string) string {
	list := `["` + strings.Join(boards, `","`) + `"]`
	return `<script>(()=>{const known=` + list + `;` +
		`window.parent={postMessage(m){if(m.type==='go'&&known.includes(m.board))location.href=m.board+'.html';` +
		`else if(m.type==='back')history.back();else if(m.type==='app')window.name=JSON.stringify(m.values)}};` +
		`addEventListener('DOMContentLoaded',()=>{if(window.name.startsWith('{'))window.__oac?.setApp(JSON.parse(window.name))})})()</script>`
}

// html writes each board as one file with everything inside.
func (s *Service) html(ctx context.Context, job Job) (Produced, error) {
	pages := htmlPages(job.Frames, job.In.Targets)
	names := slices.Sorted(maps.Keys(pages))
	now := s.deps.Workspace.Snapshot()
	inline := s.inliner()
	var files []Content
	for _, name := range names {
		doc, err := now.Build(pages[name])
		if err != nil {
			return Produced{}, err
		}
		text, err := inline.page(ctx, doc.HTML, names)
		if err != nil {
			return Produced{}, err
		}
		files = append(files, Content{name + ".html", []byte(text)})
	}
	return Produced{files, inline.notes}, nil
}

// Inliner puts what a page points at into the page.
type Inliner struct {
	service *Service
	// done maps a reference to what replaces it.
	done map[string]string
	// lost are the addresses that could not be downloaded: each try can take as long as one may.
	lost  map[string]bool
	notes []string
	// keep takes what was copied and returns what is written in its place: the thing itself, or a
	// mark for it when many documents share it.
	keep func(string) string
	// unfetched ends the note about a file that could not be copied.
	unfetched string
}

func (s *Service) inliner() *Inliner {
	return &Inliner{
		service: s, done: map[string]string{}, lost: map[string]bool{}, keep: func(text string) string { return text },
		unfetched: "it stays linked and needs a connection",
	}
}

var (
	assetRef  = regexp.MustCompile(`assets/[^\s"'()<>,?#]+`)
	remoteCSS = regexp.MustCompile(`@import\s+(?:url\(\s*)?["']?(https://[^"')\s]+)["']?\s*\)?\s*;`)
	// In a style attribute a double quote is written &quot;.
	remoteURL  = regexp.MustCompile(`url\(\s*(?:["']|&quot;)?(https://[^"')\s]+?)(?:["']|&quot;)?\s*\)`)
	endOfStyle = regexp.MustCompile(`(?i)</(style)`)
)

func (in *Inliner) note(text string) {
	if !slices.Contains(in.notes, text) {
		in.notes = append(in.notes, text)
	}
}

func (in *Inliner) page(ctx context.Context, doc string, boards []string) (string, error) {
	runtime := scriptElement(in.service.deps.RuntimeScript)
	loader := `<script src="` + board.RuntimePath + `"></script>`
	doc = strings.Replace(doc, loader, standalone(boards)+"\n"+runtime, 1)
	return in.files(ctx, doc)
}

// files puts the assets and the linked style sheets of a document into it.
func (in *Inliner) files(ctx context.Context, doc string) (string, error) {
	var failed error
	doc = assetRef.ReplaceAllStringFunc(doc, func(ref string) string {
		replaced, err := in.asset(ctx, ref)
		if err != nil {
			failed = err
		}
		return replaced
	})
	doc = remoteCSS.ReplaceAllStringFunc(doc, func(rule string) string {
		return in.sheet(ctx, remoteCSS.FindStringSubmatch(rule)[1], rule)
	})
	return doc, failed
}

// scriptElement writes a script into a page: its text must not end the element.
func scriptElement(code string) string {
	return "<script>" + strings.ReplaceAll(code, "</script", `<\/script`) + "</script>"
}

func dataURI(kind string, data []byte) string {
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func (in *Inliner) asset(ctx context.Context, ref string) (string, error) {
	if known, ok := in.done[ref]; ok {
		return known, nil
	}
	file, ok, err := in.service.deps.Workspace.ReadFile(ctx, workspace.AssetsDir+strings.TrimPrefix(ref, workspace.AssetsDir))
	var refused *fault.Error
	if errors.As(err, &refused) && refused.Kind == fault.Invalid {
		// It names no file: a text that speaks of assets/... is a text.
		return ref, nil
	}
	if err != nil {
		return ref, fmt.Errorf("read %s: %w", ref, err)
	}
	if !ok {
		in.note(ref + " is linked and does not exist")
		return ref, nil
	}
	in.done[ref] = in.keep(dataURI(mime.TypeByExtension(path.Ext(ref)), file.Data))
	return in.done[ref], nil
}

// sheet copies a linked style sheet, such as web fonts, with its files; when it cannot be fetched
// the link stays.
func (in *Inliner) sheet(ctx context.Context, address, rule string) string {
	if known, ok := in.done[address]; ok {
		return known
	}
	if in.lost[address] || in.service.deps.Fetcher == nil {
		return rule
	}
	css, _, err := in.service.deps.Fetcher.Fetch(ctx, address)
	if err != nil {
		in.lost[address] = true
		in.note("could not copy " + address + ": " + in.unfetched)
		return rule
	}
	text := remoteURL.ReplaceAllStringFunc(string(css), func(found string) string {
		data, ok := in.remote(ctx, remoteURL.FindStringSubmatch(found)[1])
		if !ok {
			in.note("could not copy some files of " + address + ": " + in.unfetched)
			return found
		}
		return "url(" + data + ")"
	})
	in.done[address] = in.keep(endOfStyle.ReplaceAllString(text, `<\/$1`))
	return in.done[address]
}

// remote downloads a file of the web as a data address, once however often it is linked: the
// weights of a variable font are one file.
func (in *Inliner) remote(ctx context.Context, address string) (string, bool) {
	if known, ok := in.done[address]; ok {
		return known, true
	}
	if in.lost[address] {
		return "", false
	}
	data, kind, err := in.service.deps.Fetcher.Fetch(ctx, address)
	if err != nil {
		in.lost[address] = true
		return "", false
	}
	// What a server says of its file goes into the page: only the name of the type does.
	kind, _, err = mime.ParseMediaType(kind)
	if err != nil {
		kind = "application/octet-stream"
	}
	in.done[address] = in.keep(dataURI(kind, data))
	return in.done[address], true
}
