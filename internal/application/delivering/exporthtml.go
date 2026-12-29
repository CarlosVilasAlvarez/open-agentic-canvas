package delivering

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"maps"
	"mime"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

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
func standalone(pages map[string]canvas.Frame) string {
	files := map[string]string{}
	for name := range pages {
		files[name] = name
	}
	// A link names a board, whose only page may be that of a frame.
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		if _, own := files[pages[name].Board]; !own {
			files[pages[name].Board] = name
		}
	}
	// Names are lowercase letters, digits and dashes: there is nothing to escape.
	var known []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		known = append(known, `"`+name+`":"`+files[name]+`"`)
	}
	return `<script>(()=>{const files={` + strings.Join(known, ",") + `};` +
		`window.parent={postMessage(m){if(m.type==='go'&&Object.hasOwn(files,m.board))location.href=files[m.board]+'.html';` +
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
		text, err := inline.page(ctx, doc.HTML, pages)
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
	// lost are the addresses that failed: a second try could take as long as the first.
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
	// pointing is where a page can name a file: a script, a style sheet or a tag, not its texts.
	pointing = regexp.MustCompile(`(?is)<script\b.*?</script>|<style\b.*?</style>|<[a-z](?:"[^"]*"|'[^']*'|[^>"'])*>`)
	// assetRef is any mention of a file.
	assetRef = regexp.MustCompile(`assets/[^\s"'()<>,?#]+`)
	// A file is named between quotes, in url() or in the list of a srcset, and served also as /assets/
	// and with a query. Longer addresses that hold assets/ are of other places.
	sourceSet   = regexp.MustCompile(`(?i)\bsrcset="[^"]*"`)
	assetInSet  = regexp.MustCompile(`(["\s,])(?:\./|/)?(assets/[^\s"',?#]+)(?:\?[^\s"',#]*)?`)
	quotedAsset = regexp.MustCompile("([\"'`])(?:\\./|/)?(assets/[^\"'`<>?#\\\\]+)(?:\\?[^\"'`<>#\\\\]*)?")
	assetInURL  = regexp.MustCompile(`(url\(\s*(?:&quot;|&#39;)?)(?:\./|/)?(assets/[^\s"'()<>,?#&]+)(?:\?[^\s"'()<>#&]*)?`)
	remoteCSS   = regexp.MustCompile(`@import\s+(?:url\(\s*)?["']?(https://[^"')\s]+)["']?\s*\)?\s*;`)
	// In a style attribute a double quote is written &quot;.
	remoteURL  = regexp.MustCompile(`url\(\s*(?:["']|&quot;)?(https://[^"')\s]+?)(?:["']|&quot;)?\s*\)`)
	endOfStyle = regexp.MustCompile(`(?i)</(style)`)
)

func (in *Inliner) note(text string) {
	if !slices.Contains(in.notes, text) {
		in.notes = append(in.notes, text)
	}
}

// exportPolicy is what a served board may do, as far as a <meta> can say it: whoever opens the file runs
// the scripts of the design, with no sandbox around them.
const exportPolicy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; ` +
	`style-src 'unsafe-inline' https:; img-src data: blob: https:; font-src data: https:; media-src data: blob: https:; ` +
	`connect-src 'none'; base-uri 'none'; form-action 'none'">`

func (in *Inliner) page(ctx context.Context, doc string, boards map[string]canvas.Frame) (string, error) {
	doc = strings.Replace(doc, "<head>", "<head>\n"+exportPolicy, 1)
	runtime := scriptElement(in.service.deps.RuntimeScript)
	loader := `<script src="` + board.RuntimePath + `"></script>`
	doc = strings.Replace(doc, loader, standalone(boards)+"\n"+runtime, 1)
	return in.files(ctx, doc)
}

// files puts the assets and the linked style sheets of a document into it.
func (in *Inliner) files(ctx context.Context, doc string) (string, error) {
	var failed error
	inlined := func(pattern *regexp.Regexp) func(string) string {
		return func(text string) string {
			return pattern.ReplaceAllStringFunc(text, func(found string) string {
				parts := pattern.FindStringSubmatch(found)
				data, ok, err := in.asset(ctx, parts[2])
				if err != nil {
					failed = err
				}
				if !ok {
					return found
				}
				return parts[1] + data
			})
		}
	}
	doc = pointing.ReplaceAllStringFunc(doc, func(part string) string {
		part = sourceSet.ReplaceAllStringFunc(part, inlined(assetInSet))
		return inlined(assetInURL)(inlined(quotedAsset)(part))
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

// asset returns what replaces the name of a file, false when it names none.
func (in *Inliner) asset(ctx context.Context, ref string) (data string, ok bool, err error) {
	if known, ok := in.done[ref]; ok {
		return known, true, nil
	}
	name, err := url.PathUnescape(html.UnescapeString(ref))
	if err != nil {
		name = ref
	}
	file, ok, err := in.service.deps.Workspace.ReadFile(ctx, name)
	var refused *fault.Error
	if errors.As(err, &refused) && refused.Kind == fault.Invalid {
		// It names no file: a text that speaks of assets/... is a text.
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", ref, err)
	}
	if !ok {
		in.note(ref + " is linked and does not exist")
		return "", false, nil
	}
	in.done[ref] = in.keep(dataURI(mime.TypeByExtension(path.Ext(name)), file.Data))
	return in.done[ref], true, nil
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
