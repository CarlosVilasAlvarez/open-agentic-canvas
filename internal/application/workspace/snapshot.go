package workspace

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

// The files with a fixed place.
const (
	CanvasFile = "canvas.json"
	TokensFile = "tokens.json"
	StylesFile = "styles.css"
	AppFile    = "app.json"
	AssetsDir  = "assets/"
)

// Path returns where a board, a component or a flow lives.
func (k Kind) Path(name string) string { return k.dir + name + k.extension }

// Kind is a family of files with names.
type Kind struct{ Name, dir, extension string }

// The families of files.
var (
	Boards     = Kind{"board", "boards/", ".html"}
	Components = Kind{"component", "components/", ".html"}
	Flows      = Kind{"flow", "flows/", ".json"}
)

// nameOf returns the name of a file of the family.
func (k Kind) nameOf(path string) (string, bool) {
	name, inDir := strings.CutPrefix(path, k.dir)
	name, ok := strings.CutSuffix(name, k.extension)
	return name, inDir && ok && canvas.ValidName(name)
}

// Hash identifies a content.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// Snapshot is the whole design at one revision. It never changes, so it is read without locks.
type Snapshot struct {
	Rev   int
	files map[string]File
	memo  *memo
	// kit and assets change when anything that every board shares does.
	kit, assets string
}

func newSnapshot(rev int, files map[string]File, memo *memo) *Snapshot {
	s := &Snapshot{Rev: rev, files: files, memo: memo}
	s.kit = s.hashOf(append(s.Paths(Components.dir), TokensFile, StylesFile, AppFile))
	s.assets = s.hashOf(s.Paths(AssetsDir))
	return s
}

func (s *Snapshot) hashOf(paths []string) string {
	var b strings.Builder
	for _, path := range paths {
		b.WriteString(path + s.files[path].Hash + "\n")
	}
	return Hash([]byte(b.String()))
}

// File returns a file by its path.
func (s *Snapshot) File(path string) (File, bool) {
	file, ok := s.files[path]
	return file, ok
}

// Paths lists the files whose path starts with the prefix, sorted.
func (s *Snapshot) Paths(prefix string) []string {
	var paths []string
	for path := range s.files {
		if strings.HasPrefix(path, prefix) {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return paths
}

// Names lists the boards, components or flows.
func (s *Snapshot) Names(kind Kind) []string {
	var names []string
	for _, path := range s.Paths(kind.dir) {
		if name, ok := kind.nameOf(path); ok {
			names = append(names, name)
		}
	}
	return names
}

// Board returns a parsed board, or why it cannot be read.
func (s *Snapshot) Board(name string) (*board.Board, error) {
	return parsed(s, Boards, name, func(path, text string) (*board.Board, error) {
		return board.Parse(name, path, text)
	})
}

// Component returns a parsed component, or why it cannot be read.
func (s *Snapshot) Component(name string) (*board.Component, error) {
	return parsed(s, Components, name, func(path, text string) (*board.Component, error) {
		return board.ParseComponent(name, path, text)
	})
}

// Flow returns a flow, or why it cannot be read.
func (s *Snapshot) Flow(name string) (*flow.Flow, error) {
	return parsed(s, Flows, name, func(path, text string) (*flow.Flow, error) {
		return flow.Parse(path, []byte(text))
	})
}

func parsed[T any](s *Snapshot, kind Kind, name string, parse func(path, text string) (T, error)) (T, error) {
	path := kind.Path(name)
	file, ok := s.files[path]
	if !ok {
		var none T
		return none, s.Missing(kind, name)
	}
	if file.Unreadable {
		var none T
		return none, unreadable(path)
	}
	return remember(s.memo, path+"@"+file.Hash, func() (T, error) { return parse(path, string(file.Data)) })
}

// Missing says that there is no such file, and which there are.
func (s *Snapshot) Missing(kind Kind, name string) *fault.Error {
	missing := fault.Newf(fault.NotFound, kind.Name+".missing", "there is no %s %q", kind.Name, name)
	names := s.Names(kind)
	if len(names) == 0 {
		return missing.WithFix("There are none yet: write %s", kind.Path(name))
	}
	return missing.WithFix("There are: %s", strings.Join(names, ", "))
}

// Canvas returns what is on the canvas. It must not be changed: clone it first.
func (s *Snapshot) Canvas() (*canvas.Canvas, error) {
	file := s.files[CanvasFile]
	if file.Unreadable {
		return nil, unreadable(CanvasFile)
	}
	return remember(s.memo, "canvas@"+file.Hash, func() (*canvas.Canvas, error) {
		return canvas.Parse(CanvasFile, file.Data)
	})
}

// Tokens returns the design tokens.
func (s *Snapshot) Tokens() (*tokens.Set, error) {
	file := s.files[TokensFile]
	if file.Unreadable {
		return nil, unreadable(TokensFile)
	}
	return remember(s.memo, "tokens@"+file.Hash, func() (*tokens.Set, error) {
		return tokens.Parse(TokensFile, file.Data)
	})
}

// App returns the declaration of the state that boards share.
func (s *Snapshot) App() (map[string]any, error) {
	file, ok := s.files[AppFile]
	if !ok {
		return nil, nil
	}
	if file.Unreadable {
		return nil, unreadable(AppFile)
	}
	var app map[string]any
	if err := json.Unmarshal(file.Data, &app); err != nil {
		return nil, fault.Newf(fault.Invalid, "app.syntax", "%s is not a JSON object: %s", AppFile, err)
	}
	return app, nil
}

// Kit returns what every board is built with. Components that cannot be read are left out.
func (s *Snapshot) Kit() (board.Kit, error) {
	set, err := s.Tokens()
	if err != nil {
		return board.Kit{}, err
	}
	app, err := s.App()
	if err != nil {
		return board.Kit{}, err
	}
	return remember(s.memo, "kit@"+s.kit, func() (board.Kit, error) {
		components := map[string]*board.Component{}
		for _, name := range s.Names(Components) {
			if component, err := s.Component(name); err == nil {
				components[name] = component
			}
		}
		styles := string(s.files[StylesFile].Data)
		return board.Kit{TokensCSS: set.CSS(), Styles: styles, Components: components, App: app}, nil
	})
}

// Frame returns how a target is shown: a frame, or a board on its own at its first frame's size.
func (s *Snapshot) Frame(target string) (canvas.Frame, error) {
	c, err := s.Canvas()
	if err != nil {
		return canvas.Frame{}, err
	}
	if frame, ok := c.Frame(target); ok {
		return frame, nil
	}
	if _, ok := s.files[Boards.Path(target)]; !ok {
		return canvas.Frame{}, s.Missing(Boards, target)
	}
	if frames := c.FramesOf(target); len(frames) > 0 {
		return canvas.Frame{ID: target, Board: target, Size: frames[0].Size}, nil
	}
	return canvas.Frame{ID: target, Board: target, Size: "desktop"}, nil
}

// Document is a frame ready for a browser.
type Document struct {
	*board.Built
	Frame canvas.Frame
	Size  canvas.Size
	// Hash identifies the picture: the same hash looks the same.
	Hash string
}

// Build returns the document of a frame.
func (s *Snapshot) Build(frame canvas.Frame) (*Document, error) {
	source, err := s.Board(frame.Board)
	if err != nil {
		return nil, err
	}
	kit, err := s.Kit()
	if err != nil {
		return nil, err
	}
	key, err := json.Marshal([]any{frame.ID, s.files[Boards.Path(frame.Board)].Hash, s.kit, frame.State, frame.Size, frame.Theme, s.assets})
	if err != nil {
		return nil, err
	}
	return remember(s.memo, "build@"+string(key), func() (*Document, error) {
		size, err := canvas.ParseSize(frame.Size)
		if err != nil {
			return nil, err
		}
		built, err := source.Build(kit, board.View{Frame: frame.ID, Theme: frame.Theme, State: frame.State, Size: size})
		if err != nil {
			return nil, s.explain(err)
		}
		return &Document{Built: built, Frame: frame, Size: size, Hash: Hash([]byte(built.HTML + frame.Size + s.assets))}, nil
	})
}

// explain says why a component is missing when its file exists but cannot be read.
func (s *Snapshot) explain(err error) error {
	missing := new(fault.Error)
	if !errors.As(err, &missing) || missing.Code != "component.missing" {
		return err
	}
	for _, name := range s.Names(Components) {
		if _, broken := s.Component(name); broken != nil && strings.Contains(missing.Message, `"`+name+`"`) {
			return broken
		}
	}
	return err
}

// Problem is something wrong in a file that is already in the design.
type Problem struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

// Problems lists the files that cannot be read and the frames that cannot be built.
func (s *Snapshot) Problems() []Problem {
	found := map[Problem]bool{}
	note := func(path string, err error) {
		if err == nil {
			return
		}
		problem := Problem{Path: path, Code: "internal", Message: err.Error()}
		if f := new(fault.Error); errors.As(err, &f) {
			problem.Code, problem.Message, problem.Fix = f.Code, f.Message, f.Fix
		}
		found[problem] = true
	}
	for path := range s.files {
		note(path, s.read(path))
	}
	for _, name := range s.Names(Boards) {
		frame, err := s.Frame(name)
		if err == nil {
			_, err = s.Build(frame)
		}
		// A board that cannot be built because of another file has nothing of its own to correct.
		if err != nil && !slices.ContainsFunc(slices.Collect(maps.Keys(found)), sameAs(err)) {
			note(Boards.Path(name), err)
		}
	}
	return slices.SortedFunc(maps.Keys(found), func(a, b Problem) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Message, b.Message))
	})
}

// sameAs says whether a problem tells the same as an error.
func sameAs(err error) func(Problem) bool {
	f := new(fault.Error)
	return func(p Problem) bool { return errors.As(err, &f) && p.Code == f.Code && p.Message == f.Message }
}

// read parses a file and returns what is wrong with it.
func (s *Snapshot) read(path string) error {
	if s.files[path].Unreadable {
		return unreadable(path)
	}
	var err error
	switch path {
	case CanvasFile:
		_, err = s.Canvas()
	case TokensFile:
		_, err = s.Tokens()
	case AppFile:
		_, err = s.App()
	default:
		if name, ok := Boards.nameOf(path); ok {
			_, err = s.Board(name)
		} else if name, ok := Components.nameOf(path); ok {
			_, err = s.Component(name)
		} else if name, ok := Flows.nameOf(path); ok {
			_, err = s.Flow(name)
		}
	}
	return err
}
