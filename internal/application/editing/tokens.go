package editing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

const (
	codeImport  = "tokens.import"
	codeReshape = "tokens.reshape"
)

// TokenRename moves a token or a group.
type TokenRename struct {
	From string `json:"from" required:"true" doc:"dotted path, such as color.ink or color"`
	To   string `json:"to" required:"true" doc:"new dotted path, such as color.text"`
}

// TokenImport reads tokens from CSS or a W3C design tokens file. Set one of css, json and path.
type TokenImport struct {
	CSS   string `json:"css,omitempty" doc:"CSS with custom properties"`
	JSON  string `json:"json,omitempty" doc:"W3C design tokens or a nested object of values"`
	Path  string `json:"path,omitempty" doc:"a .css or .json file inside the project folder"`
	Merge *bool  `json:"merge,omitempty" doc:"default true; false replaces all tokens with the imported ones"`
}

// TokensInput reads or changes tokens. Without fields it reads them.
type TokensInput struct {
	Set    map[string]any `json:"set,omitempty" doc:"values by dotted path, such as {\"color.ink\":\"#111\"}; null deletes"`
	Rename *TokenRename   `json:"rename,omitempty" doc:"renames a token or group and every use of it"`
	Import *TokenImport   `json:"import,omitempty" doc:"reads tokens from CSS or design tokens"`
}

// TokensOutput is what changed, or the tokens.
type TokensOutput struct {
	Output
	Listing string `json:"tokens,omitempty"`
}

// Text is the listing when tokens were read.
func (o TokensOutput) Text() string {
	if o.Listing != "" {
		return o.Listing
	}
	return o.Output.Text()
}

// Tokens reads or changes the design tokens: it imports, then renames, then sets.
func (s *Service) Tokens(ctx context.Context, in TokensInput) (TokensOutput, error) {
	snapshot := s.workspace.Snapshot()
	set, err := snapshot.Tokens()
	if err != nil {
		return TokensOutput{}, err
	}
	did := in.summary()
	if did == "" {
		return TokensOutput{Output: Output{Rev: snapshot.Rev, Changed: []string{}}, Listing: listing(set)}, nil
	}
	b := newBatch(snapshot)
	if in.Import != nil {
		if set, err = s.imported(ctx, set, *in.Import); err != nil {
			return TokensOutput{}, err
		}
	}
	if in.Rename != nil {
		next, err := set.Rename(in.Rename.From, in.Rename.To)
		if err != nil {
			return TokensOutput{}, err
		}
		if err := restyle(b, renames(set, *in.Rename)); err != nil {
			return TokensOutput{}, err
		}
		set = next
	}
	if len(in.Set) > 0 {
		if set, err = updated(set, in.Set); err != nil {
			return TokensOutput{}, err
		}
	}
	b.put(workspace.TokensFile, string(set.Encode()))
	out, err := s.commit(ctx, "tokens", did, b.changes())
	return TokensOutput{Output: out}, err
}

// updated sets the values, and refuses those that would turn a group into a value or back: that
// drops every token of the group without saying so.
func updated(set *tokens.Set, values map[string]any) (*tokens.Set, error) {
	next, err := set.Update(values)
	if err != nil {
		return nil, err
	}
	var was, is map[string]any
	if err := errors.Join(json.Unmarshal(set.Encode(), &was), json.Unmarshal(next.Encode(), &is)); err != nil {
		return nil, fmt.Errorf("compare the tokens: %w", err)
	}
	if path, found := reshaped(was, is, "", values); found {
		return nil, fault.Newf(fault.Conflict, codeReshape, "%q would change between a token and a group, dropping what it has now", path).
			WithFix(`Delete it first in the same call: {%q:null, ...}`, path)
	}
	return next, nil
}

// reshaped finds a path that is a group in one tree and a value in the other, unless the call
// deletes it first.
func reshaped(was, is map[string]any, prefix string, asked map[string]any) (string, bool) {
	for _, key := range slices.Sorted(maps.Keys(was)) {
		now, kept := is[key]
		value, deleted := asked[prefix+key]
		if !kept || deleted && value == nil {
			continue
		}
		before, group := was[key].(map[string]any)
		after, stays := now.(map[string]any)
		if group != stays {
			return prefix + key, true
		}
		if path, found := reshaped(before, after, prefix+key+".", asked); group && found {
			return path, true
		}
	}
	return "", false
}

// summary says what the input changes, empty when it only reads.
func (in TokensInput) summary() string {
	var did []string
	if in.Import != nil {
		did = append(did, "import")
	}
	if in.Rename != nil {
		did = append(did, "rename "+in.Rename.From+" to "+in.Rename.To)
	}
	if len(in.Set) > 0 {
		did = append(did, "set "+count(len(in.Set), "token"))
	}
	return strings.Join(did, ", ")
}

func (s *Service) imported(ctx context.Context, set *tokens.Set, in TokenImport) (*tokens.Set, error) {
	css, design, err := s.importText(ctx, in)
	if err != nil {
		return nil, err
	}
	changes := tokens.ImportCSS(css)
	if design != "" {
		if changes, err = tokens.ImportDTCG([]byte(design)); err != nil {
			return nil, err
		}
	}
	if len(changes) == 0 {
		return nil, fault.New(fault.Invalid, codeImport, "there are no tokens to import",
			"Send CSS with custom properties under :root, or a design tokens object")
	}
	if in.Merge != nil && !*in.Merge {
		if set, err = tokens.Parse(workspace.TokensFile, nil); err != nil {
			return nil, err
		}
	}
	return set.Update(changes)
}

// importText returns what to import, as CSS or as JSON.
func (s *Service) importText(ctx context.Context, in TokenImport) (css, json string, err error) {
	sent := 0
	for _, value := range []string{in.CSS, in.JSON, in.Path} {
		if value != "" {
			sent++
		}
	}
	wrong := func(message, fix string) error { return fault.New(fault.Invalid, codeImport, message, fix) }
	switch {
	case sent != 1:
		return "", "", wrong("import needs exactly one of css, json or path", `Send {"import":{"path":"src/theme.css"}}`)
	case in.Path == "":
		return in.CSS, in.JSON, nil
	}
	extension := path.Ext(in.Path)
	if extension != ".css" && extension != ".json" {
		return "", "", wrong(in.Path+" is not a .css or .json file", "Send one of those, or its content as css or json")
	}
	if s.project == nil {
		return "", "", fault.New(fault.Unavailable, codeImport, "project files cannot be read here", "Send the content as css or json")
	}
	data, err := s.project.ReadProject(ctx, in.Path)
	if err != nil {
		return "", "", fmt.Errorf("read %s: %w", in.Path, err)
	}
	if extension == ".css" {
		return string(data), "", nil
	}
	return "", string(data), nil
}

// restyle rewrites every use of renamed variables and text classes.
func restyle(b *batch, names map[string]string) error {
	for _, p := range append(b.sources(), workspace.StylesFile) {
		if err := retoken(b, p, names); err != nil {
			return err
		}
	}
	return nil
}

// moved returns the path after a rename, and false when the rename does not touch it.
func moved(dotted, from, to string) (string, bool) {
	rest, ok := strings.CutPrefix(dotted, from)
	if !ok || rest != "" && rest[0] != '.' {
		return "", false
	}
	return to + rest, true
}

// renames maps the CSS variables that a rename changes. A text style has a class of the same name
// as its variable, so the map serves both.
func renames(set *tokens.Set, in TokenRename) map[string]string {
	names := map[string]string{}
	dashed := func(dotted string) string { return strings.ReplaceAll(dotted, ".", "-") }
	paths := themed(set)
	for _, token := range set.All() {
		paths = append(paths, token.Path)
	}
	for _, p := range paths {
		if next, ok := moved(p, in.From, in.To); ok {
			names[dashed(p)] = dashed(next)
		}
	}
	for _, style := range set.TextStyles() {
		next, ok := moved("text."+style.Name, in.From, in.To)
		if !ok {
			continue
		}
		for _, suffix := range []string{"", "-size", "-weight", "-line", "-spacing"} {
			names["text-"+style.Name+suffix] = dashed(next) + suffix
		}
	}
	return names
}
