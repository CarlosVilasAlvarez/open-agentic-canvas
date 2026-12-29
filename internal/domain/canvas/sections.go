package canvas

import (
	"cmp"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

func (c *Canvas) sectionIDs() seen {
	ids := seen{}
	for _, p := range c.Pages {
		for _, s := range p.Sections {
			ids[s.ID] = true
		}
	}
	return ids
}

// titled demands a title with text in it.
func titled(title *string) (string, error) {
	if value(title) == "" {
		return "", changeFault("title cannot be empty", "Send a title")
	}
	return *title, nil
}

// pageFor is the named page, else the page of the section it follows, else the fallback.
func (e *editor) pageFor(pageID, after string, fallback int) (int, error) {
	if pageID != "" {
		return e.pageOrLast(pageID)
	}
	if after == "" {
		return fallback, nil
	}
	at, err := e.section(after)
	return at.page, err
}

func (e *editor) addSection(ch Change) error {
	title, err := titled(ch.Title)
	if err != nil {
		return err
	}
	id, err := chooseID("section", ch.ID, cmp.Or(slug(title), "section"), e.canvas.sectionIDs())
	if err != nil {
		return err
	}
	page, err := e.pageFor(ch.Page, ch.After, len(e.canvas.Pages)-1)
	if err != nil {
		return err
	}
	return e.insertSection(page, Section{ID: id, Title: title, Note: value(ch.Note), Choose: ch.Choose != nil && *ch.Choose}, ch.After, false)
}

func (e *editor) updateSection(ch Change) error {
	at, err := e.section(ch.ID)
	if err != nil {
		return err
	}
	s := e.sectionAt(at)
	set(&s.Title, ch.Title)
	set(&s.Note, ch.Note)
	set(&s.Choose, ch.Choose)
	return nil
}

func (e *editor) takeSection(at position) Section {
	p := &e.canvas.Pages[at.page]
	s := p.Sections[at.section]
	p.Sections = slices.Delete(p.Sections, at.section, at.section+1)
	return s
}

func (e *editor) moveSection(ch Change) error {
	if ch.Page == "" && ch.After == "" && !ch.First {
		return changeFault("move-section has nowhere to go", "Send page, after or first")
	}
	at, err := e.section(ch.ID)
	if err != nil {
		return err
	}
	page, err := e.pageFor(ch.Page, ch.After, at.page)
	if err != nil {
		return err
	}
	s := e.takeSection(at)
	for _, f := range s.Frames {
		e.touched[f.ID] = true
	}
	return e.insertSection(page, s, ch.After, ch.First)
}

func (e *editor) removeSection(ch Change) error {
	at, err := e.section(ch.ID)
	if err != nil {
		return err
	}
	e.takeSection(at)
	return nil
}

func (e *editor) addPage(ch Change) error {
	title, err := titled(ch.Title)
	if err != nil {
		return err
	}
	taken := seen{}
	for _, p := range e.canvas.Pages {
		taken[p.ID] = true
	}
	id, err := chooseID("page", ch.ID, cmp.Or(slug(title), "page"), taken)
	if err != nil {
		return err
	}
	e.canvas.Pages = append(e.canvas.Pages, Page{ID: id, Title: title})
	return nil
}

func (e *editor) updatePage(ch Change) error {
	i, err := e.page(ch.ID)
	if err != nil {
		return err
	}
	e.canvas.Pages[i].Title = *ch.Title
	return nil
}

func (e *editor) removePage(ch Change) error {
	i, err := e.page(ch.ID)
	if err != nil {
		return err
	}
	if len(e.canvas.Pages) == 1 {
		return fault.New(fault.Conflict, codeLastPage, "the last page cannot be removed", "Add another page first")
	}
	e.canvas.Pages = slices.Delete(e.canvas.Pages, i, i+1)
	return nil
}

func (e *editor) setTitle(ch Change) error {
	e.canvas.Title = *ch.Title
	return nil
}
