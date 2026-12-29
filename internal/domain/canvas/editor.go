package canvas

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// editor applies changes to a canvas that nobody else sees yet.
type editor struct {
	canvas  *Canvas
	touched map[string]bool // frames that were moved
}

// position locates a page, a section of it and a frame of the section.
type position struct{ page, section, frame int }

func missing(kind, id string, known []string) error {
	message := fmt.Sprintf("there is no %s %q", kind, id)
	return fault.New(fault.NotFound, codeMissing, message, fmt.Sprintf("The %ss are: %s", kind, strings.Join(known, ", ")))
}

func (e *editor) findPage(id string) int {
	return slices.IndexFunc(e.canvas.Pages, func(p Page) bool { return p.ID == id })
}

func (e *editor) page(id string) (int, error) {
	if i := e.findPage(id); i >= 0 {
		return i, nil
	}
	var known []string
	for _, p := range e.canvas.Pages {
		known = append(known, p.ID)
	}
	return 0, missing("page", id, known)
}

func (e *editor) findSection(id string) (position, bool) {
	for i, p := range e.canvas.Pages {
		if j := slices.IndexFunc(p.Sections, func(s Section) bool { return s.ID == id }); j >= 0 {
			return position{page: i, section: j}, true
		}
	}
	return position{}, false
}

func (e *editor) section(id string) (position, error) {
	if at, ok := e.findSection(id); ok {
		return at, nil
	}
	var known []string
	for _, p := range e.canvas.Pages {
		for _, s := range p.Sections {
			known = append(known, s.ID)
		}
	}
	return position{}, missing("section", id, known)
}

func (e *editor) sectionAt(at position) *Section {
	return &e.canvas.Pages[at.page].Sections[at.section]
}

func (e *editor) findFrame(id string) (position, error) {
	var known []string
	for i, p := range e.canvas.Pages {
		for j, s := range p.Sections {
			for k, f := range s.Frames {
				if f.ID == id {
					return position{i, j, k}, nil
				}
				known = append(known, f.ID)
			}
		}
	}
	return position{}, missing("frame", id, known)
}

// humanise turns an id into a title: "cart-error" gives "Cart error".
func humanise(id string) string {
	title := strings.ReplaceAll(id, "-", " ")
	return strings.ToUpper(title[:1]) + title[1:]
}

// slug turns free text into a name, empty when nothing of it can be used.
func slug(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	return strings.Join(words, "-")
}

// free returns id, or id with the first number that makes it unused.
func free(id string, taken seen) string {
	candidate := id
	for n := 2; taken[candidate]; n++ {
		candidate = id + "-" + strconv.Itoa(n)
	}
	return candidate
}

// chooseID validates an explicit id, or derives an unused one.
func chooseID(kind, explicit, derived string, taken seen) (string, error) {
	if explicit == "" {
		return free(derived, taken), nil
	}
	return explicit, taken.add(kind, explicit)
}

// pageOrLast returns the named page, creating it when needed, or the last one.
func (e *editor) pageOrLast(id string) (int, error) {
	if id == "" {
		return len(e.canvas.Pages) - 1, nil
	}
	if i := e.findPage(id); i >= 0 {
		return i, nil
	}
	if err := (seen{}).add("page", id); err != nil {
		return 0, err
	}
	e.canvas.Pages = append(e.canvas.Pages, Page{ID: id, Title: humanise(id)})
	return len(e.canvas.Pages) - 1, nil
}

// destination returns the section a frame goes to, creating it and its page when needed.
func (e *editor) destination(sectionID, pageID string) (position, error) {
	if at, ok := e.findSection(sectionID); ok {
		if on := e.canvas.Pages[at.page].ID; pageID != "" && on != pageID {
			message := fmt.Sprintf("section %q is on page %q, not %q", sectionID, on, pageID)
			return at, changeFault(message, "Leave page out, or name a section of that page")
		}
		return at, nil
	}
	if err := (seen{}).add("section", sectionID); err != nil {
		return position{}, err
	}
	i, err := e.pageOrLast(pageID)
	if err != nil {
		return position{}, err
	}
	p := &e.canvas.Pages[i]
	p.Sections = append(p.Sections, Section{ID: sectionID, Title: humanise(sectionID)})
	return position{page: i, section: len(p.Sections) - 1}, nil
}

// insertAt says where to put an item: first, after the item with an id, or last.
func insertAt[T any](list []T, idOf func(T) string, kind, after string, first bool) (int, error) {
	switch {
	case first && after != "":
		return 0, changeFault("after and first cannot go together", "Send one of them")
	case first:
		return 0, nil
	case after == "":
		return len(list), nil
	}
	known := make([]string, len(list))
	for i, item := range list {
		known[i] = idOf(item)
	}
	if i := slices.Index(known, after); i >= 0 {
		return i + 1, nil
	}
	return 0, missing(kind, after, known)
}

func (e *editor) insertFrame(at position, f Frame, after string, first bool) error {
	s := e.sectionAt(at)
	i, err := insertAt(s.Frames, func(f Frame) string { return f.ID }, "frame", after, first)
	if err != nil {
		return err
	}
	s.Frames = slices.Insert(s.Frames, i, f)
	return nil
}

func (e *editor) insertSection(page int, s Section, after string, first bool) error {
	p := &e.canvas.Pages[page]
	i, err := insertAt(p.Sections, func(s Section) string { return s.ID }, "section", after, first)
	if err != nil {
		return err
	}
	p.Sections = slices.Insert(p.Sections, i, s)
	return nil
}

func (e *editor) takeFrame(at position) Frame {
	s := e.sectionAt(at)
	f := s.Frames[at.frame]
	s.Frames = slices.Delete(s.Frames, at.frame, at.frame+1)
	return f
}
