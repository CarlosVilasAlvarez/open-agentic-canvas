package delivering

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

const formatPrototype = "prototype"

// prototypePolicy keeps a shared file from the network: everything it needs is inside. It is the
// policy of a served board as far as a <meta> can say it; the sandbox is set on the frames.
const prototypePolicy = "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; " +
	"img-src data: blob:; font-src data:; media-src data: blob:; connect-src 'none'; base-uri 'none'; form-action 'none'"

var policyTag = `<meta http-equiv="Content-Security-Policy" content="` + prototypePolicy + `">`

// The places of the player's page that change in a shared file.
const (
	playerCharset = `<meta charset="utf-8" />`
	playerIcon    = `href="/_oac/player.svg"`
	playerStyle   = `<link rel="stylesheet" href="/_oac/player.css" />`
	playerScript  = `<script src="/_oac/player.js"></script>`
)

var (
	// linkedFile is a picture or a film that an element loads from the web.
	linkedFile = regexp.MustCompile(`\b(src|poster)="(https://[^"]+)"`)
	// served is what only the server of the tool can answer.
	served = regexp.MustCompile(`["'(]/(_oac|_fonts|render|view)/`)
)

// shared is what the player of a shared file reads instead of asking a server. A board is a
// document with marks, __oac_part_N__, where Parts[N] goes; a part may hold earlier ones.
type shared struct {
	Playable flow.Playable     `json:"playable"`
	Parts    []string          `json:"parts"`
	Start    string            `json:"start,omitempty"`
	Boards   map[string]string `json:"boards"`
}

// prototypes writes each target as one file that plays on its own.
func (s *Service) prototypes(ctx context.Context, job Job) (Produced, error) {
	targets, err := s.prototypeTargets(job.In.Targets)
	if err != nil {
		return Produced{}, err
	}
	var produced Produced
	for _, target := range targets {
		data, notes, err := s.prototype(ctx, target)
		if err != nil {
			return Produced{}, err
		}
		produced.Files = append(produced.Files, Content{target + ".html", data})
		for _, note := range notes {
			produced.Notes = append(produced.Notes, target+": "+note)
		}
	}
	return produced, nil
}

func (s *Service) prototypeTargets(named []string) ([]string, error) {
	targets := named
	if len(targets) == 0 {
		targets = s.deps.Workspace.Snapshot().Names(workspace.Flows)
	}
	if len(targets) == 0 {
		return nil, fault.New(fault.NotFound, codeNothing, "there are no flows to export",
			"Name a frame or board in targets, or write flows/<flow>.json")
	}
	unique := slices.Clone(targets)
	slices.Sort(unique)
	return slices.Compact(unique), nil
}

// prototype makes the file of one target.
func (s *Service) prototype(ctx context.Context, target string) ([]byte, []string, error) {
	playable, err := s.deps.Prototypes.Playable(target)
	if err != nil {
		return nil, nil, err
	}
	found, err := reachable(s.deps.Workspace.Snapshot(), playable)
	if err != nil {
		return nil, nil, err
	}
	bundle := s.bundle(*playable)
	bundle.data.Playable.Boards = map[string]string{}
	for _, name := range found.names {
		text, err := bundle.document(ctx, found.documents[name])
		if err != nil {
			return nil, nil, err
		}
		bundle.data.Boards[name] = text
		bundle.data.Playable.Boards[name] = playable.Boards[name]
	}
	start, err := bundle.document(ctx, found.start)
	if err != nil {
		return nil, nil, err
	}
	if start != bundle.data.Boards[playable.Board] {
		bundle.data.Start = start
	}
	page, err := s.playerPage(&bundle.data)
	return page, append(found.notes, bundle.inline.notes...), err
}

// bundling gathers the documents of one file and what they share.
type bundling struct {
	data   shared
	inline *Inliner
}

func (s *Service) bundle(playable flow.Playable) *bundling {
	b := &bundling{data: shared{Playable: playable, Boards: map[string]string{}}, inline: s.inliner()}
	b.inline.unfetched = "it is not in the file"
	b.inline.keep = b.part
	// The first part is the runtime of the boards.
	b.part(scriptElement(s.deps.RuntimeScript))
	return b
}

// part stores a text once and returns the mark that stands for it.
func (b *bundling) part(text string) string {
	b.data.Parts = append(b.data.Parts, text)
	return fmt.Sprintf("__oac_part_%d__", len(b.data.Parts)-1)
}

// document makes a built board ready for a frame of a shared file.
func (b *bundling) document(ctx context.Context, doc *workspace.Document) (string, error) {
	text := strings.Replace(doc.HTML, `<script src="`+board.RuntimePath+`"></script>`, "__oac_part_0__", 1)
	text = strings.Replace(text, "<head>", "<head>\n"+policyTag, 1)
	text, err := b.inline.files(ctx, text)
	if err != nil {
		return "", err
	}
	text = b.linked(ctx, text)
	if served.MatchString(text) {
		b.inline.note(doc.Frame.Board + " asks the server of the tool for something, which a shared file cannot")
	}
	if strings.Contains(text, "assets/{{") {
		b.inline.note(doc.Frame.Board + " works out the name of an asset while it runs, so that asset is not in the file")
	}
	return text, nil
}

// linked copies the pictures and fonts that a document takes from the web.
func (b *bundling) linked(ctx context.Context, text string) string {
	if b.inline.service.deps.Fetcher == nil {
		return text
	}
	copied := func(found, address, before, after string) string {
		data, ok := b.inline.remote(ctx, html.UnescapeString(address))
		if !ok {
			b.inline.note("could not copy " + address + ": " + b.inline.unfetched)
			return found
		}
		return before + data + after
	}
	text = linkedFile.ReplaceAllStringFunc(text, func(found string) string {
		parts := linkedFile.FindStringSubmatch(found)
		return copied(found, parts[2], parts[1]+`="`, `"`)
	})
	return remoteURL.ReplaceAllStringFunc(text, func(found string) string {
		return copied(found, remoteURL.FindStringSubmatch(found)[1], "url(", ")")
	})
}

// playerPage is the player's own page with everything inside and its data embedded.
func (s *Service) playerPage(data *shared) ([]byte, error) {
	// Marshal escapes <, >, & and the line separators, so no board can end the element early.
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("write the data of the player: %w", err)
	}
	files := s.deps.Player
	icon := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(files.Icon))
	page := strings.NewReplacer(
		playerCharset, playerCharset+"\n"+policyTag,
		playerIcon, `href="`+icon+`"`,
		playerStyle, "<style>"+strings.ReplaceAll(files.Style, "</style", `<\/style`)+"</style>",
		playerScript, `<script type="application/json" id="oac-shared">`+string(encoded)+"</script>\n"+scriptElement(files.Script),
	).Replace(files.Page)
	return []byte(page), nil
}
