package adopting

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

const (
	codeOutside = "adopt.outside"
	codeMissing = "adopt.missing"
	codeType    = "adopt.type"
	codeSize    = "adopt.size"
)

// Bounds of the search: far beyond a theme, they only stop generated output.
const (
	maxSheets    = 200
	maxImports   = 50
	maxDesigns   = 5
	maxSheetSize = 1 << 20
	listedOthers = 5
)

// file is one source of the look.
type file struct{ path, text string }

// sources are the files that say what the project looks like.
type sources struct {
	sheets, configs, designs []file
	notes                    []string
}

var (
	tailwindMarker = regexp.MustCompile(`@theme\b|@tailwind\b|@import\s+(?:url\(\s*)?["']tailwindcss`)
	importRule     = regexp.MustCompile(`@import\s+(?:url\(\s*)?["']([^"'\n]+)["']`)
	configName     = regexp.MustCompile(`^tailwind\.config\.(js|cjs|mjs|ts)$`)
	designName     = regexp.MustCompile(`(tokens[^/]*|\.tokens)\.json$`)
)

// sources reads the files that were named, or finds them.
func (s *Service) sources(ctx context.Context, files, from []string) (sources, error) {
	r := &reader{ctx: ctx, project: s.project, listed: map[string]bool{}}
	for _, name := range files {
		r.listed[name] = true
	}
	if len(from) > 0 {
		return r.named(from)
	}
	return r.find(files), nil
}

// reader reads source files and follows what they import.
type reader struct {
	ctx     context.Context
	project Project
	listed  map[string]bool
}

// load reads a file of the project that is no larger than a theme.
func (r *reader) load(name string) (string, error) {
	data, err := r.project.ReadProject(r.ctx, name)
	if err != nil {
		return "", fault.Newf(fault.NotFound, codeMissing, "cannot read %s in the project", name).
			WithFix("Give a file of the project, relative to its folder")
	}
	if len(data) > maxSheetSize {
		return "", fault.Newf(fault.Invalid, codeSize, "%s is over 1 MB, more than a theme takes", name).
			WithFix("Give the file that declares the theme, not what is built from it")
	}
	return string(data), nil
}

// read is load for a file found by searching, which is passed over when it cannot be taken.
func (r *reader) read(name string) (string, bool) {
	text, err := r.load(name)
	return text, err == nil
}

// closure is a style sheet after the local ones it imports, as CSS applies them.
func (r *reader) closure(entry file, seen map[string]bool) []file {
	seen[entry.path] = true
	var all []file
	for _, m := range importRule.FindAllStringSubmatch(entry.text, -1) {
		name := path.Join(path.Dir(entry.path), m[1])
		if strings.Contains(m[1], ":") || !r.listed[name] || seen[name] || len(seen) >= maxImports {
			continue
		}
		if text, ok := r.read(name); ok {
			all = append(all, r.closure(file{name, text}, seen)...)
		}
	}
	return append(all, entry)
}

func (r *reader) named(from []string) (sources, error) {
	var out sources
	seen := map[string]bool{}
	for _, asked := range from {
		f, err := r.asked(asked)
		if err != nil {
			return sources{}, err
		}
		out.take(r, f, seen)
	}
	return out, nil
}

// asked reads a file that was named.
func (r *reader) asked(asked string) (file, error) {
	name := path.Clean(asked)
	if !filepath.IsLocal(name) {
		return file{}, fault.Newf(fault.Invalid, codeOutside, "%s is outside the project", asked).
			WithFix("Give paths relative to the project folder")
	}
	if !slices.Contains(readable, path.Ext(name)) {
		return file{}, fault.Newf(fault.Invalid, codeType, "%s is not a file adopt reads", asked).
			WithFix("Give .css files, a tailwind.config.{js,cjs,mjs,ts} or design tokens .json")
	}
	text, err := r.load(name)
	return file{name, text}, err
}

// readable are the extensions of the files that can be named.
var readable = []string{".css", ".js", ".cjs", ".mjs", ".ts", ".json"}

// take puts a named file where its extension says.
func (s *sources) take(r *reader, f file, seen map[string]bool) {
	switch path.Ext(f.path) {
	case ".css":
		if !seen[f.path] {
			s.sheets = append(s.sheets, r.closure(f, seen)...)
		}
	case ".json":
		s.designs = append(s.designs, f)
	default:
		s.configs = append(s.configs, f)
	}
}

// candidate is a style sheet that may be the theme, with what it imports.
type candidate struct {
	path      string
	files     []file
	variables int
	tailwind  bool
}

func (r *reader) candidate(entry file) (candidate, bool) {
	c := candidate{path: entry.path, files: r.closure(entry, map[string]bool{})}
	for _, f := range c.files {
		c.tailwind = c.tailwind || tailwindMarker.MatchString(f.text)
		for _, values := range tokens.Flatten(tokens.ImportCSS(f.text)) {
			c.variables += len(values)
		}
	}
	return c, c.tailwind || c.variables > 0
}

// better ranks the theme first: it has variables, it is Tailwind's, and it has the most.
func better(a, b candidate) int {
	return cmp.Or(
		compare(b.variables > 0, a.variables > 0), compare(b.tailwind, a.tailwind),
		cmp.Compare(b.variables, a.variables), cmp.Compare(len(b.files), len(a.files)),
		cmp.Compare(len(a.path), len(b.path)), strings.Compare(a.path, b.path),
	)
}

// compare orders false before true.
func compare(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func (r *reader) candidates(files []string) []candidate {
	var found []candidate
	read := 0
	for _, name := range files {
		if path.Ext(name) != ".css" || strings.HasSuffix(name, ".min.css") || read >= maxSheets {
			continue
		}
		read++
		if text, ok := r.read(name); ok {
			if c, ok := r.candidate(file{name, text}); ok {
				found = append(found, c)
			}
		}
	}
	slices.SortFunc(found, better)
	return found
}

func (r *reader) find(files []string) sources {
	var out sources
	theme := ""
	if found := r.candidates(files); len(found) > 0 {
		theme, out.sheets = found[0].path, found[0].files
		out.leftOut(found)
	}
	out.takeConfig(r, files, theme)
	for _, name := range files {
		if !designName.MatchString(name) || len(out.designs) >= maxDesigns {
			continue
		}
		if text, ok := r.read(name); ok && tokens.IsDTCG([]byte(text)) {
			out.designs = append(out.designs, file{name, text})
		}
	}
	return out
}

// leftOut names the style sheets with variables that are not part of the chosen theme.
func (s *sources) leftOut(found []candidate) {
	taken := map[string]bool{}
	for _, f := range s.sheets {
		taken[f.path] = true
	}
	var others []string
	for _, c := range found[1:] {
		if !taken[c.path] && c.variables > 0 {
			others = append(others, c.path)
		}
	}
	if len(others) > 0 {
		list := strings.Join(others[:min(len(others), listedOthers)], ", ")
		if len(others) > listedOthers {
			list += fmt.Sprintf(" and %d more", len(others)-listedOthers)
		}
		s.notes = append(s.notes, "left out other style sheets with variables: "+list+". Pass the ones you want in from, with "+found[0].path)
	}
}

// shared counts the folders that two paths have in common.
func shared(a, b string) int {
	x, y := strings.Split(path.Dir(a), "/"), strings.Split(path.Dir(b), "/")
	n := 0
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	return n
}

// takeConfig adds the Tailwind configuration closest to the theme.
func (s *sources) takeConfig(r *reader, files []string, theme string) {
	var configs []string
	for _, name := range files {
		if configName.MatchString(path.Base(name)) {
			configs = append(configs, name)
		}
	}
	if len(configs) == 0 {
		return
	}
	slices.SortStableFunc(configs, func(a, b string) int {
		return cmp.Or(cmp.Compare(shared(b, theme), shared(a, theme)), cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")))
	})
	if s.ignoresConfig() {
		s.notes = append(s.notes, configs[0]+" is not used by this Tailwind 4 theme (no @config), so it was not read")
		return
	}
	if text, ok := r.read(configs[0]); ok {
		s.configs = append(s.configs, file{configs[0], text})
	}
	if len(configs) > 1 {
		s.notes = append(s.notes, "other Tailwind configurations, not read: "+strings.Join(configs[1:min(len(configs), listedOthers+1)], ", "))
	}
}

// ignoresConfig tells a Tailwind 4 theme, which only reads a configuration it names.
func (s *sources) ignoresConfig() bool {
	version4 := false
	for _, f := range s.sheets {
		if strings.Contains(f.text, "@config") {
			return false
		}
		version4 = version4 || strings.Contains(f.text, "@theme") || strings.Contains(f.text, `"tailwindcss`) || strings.Contains(f.text, `'tailwindcss`)
	}
	return version4
}
