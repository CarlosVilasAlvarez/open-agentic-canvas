package canvas

import "slices"

func (c *Canvas) Section(id string) (Section, bool) {
	return c.sectionWhere(func(s Section) bool { return s.ID == id })
}

func (c *Canvas) SectionOf(frame string) (Section, bool) {
	return c.sectionWhere(func(s Section) bool {
		return slices.ContainsFunc(s.Frames, func(f Frame) bool { return f.ID == frame })
	})
}

func (c *Canvas) sectionWhere(match func(Section) bool) (Section, bool) {
	for _, page := range c.Pages {
		if at := slices.IndexFunc(page.Sections, match); at >= 0 {
			return page.Sections[at], true
		}
	}
	return Section{}, false
}
