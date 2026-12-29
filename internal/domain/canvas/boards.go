package canvas

import (
	"slices"
	"strings"
)

// RenameBoard points the frames of a board to its new name, and renames the frames whose id is
// the board's name or starts with it and "-", and the section of its variants.
func (c *Canvas) RenameBoard(from, to string) {
	taken := c.frameIDs()
	c.eachFrame(func(f *Frame) {
		if f.Board != from {
			return
		}
		f.Board = to
		rest, ok := strings.CutPrefix(f.ID, from)
		if !ok || (rest != "" && rest[0] != '-') {
			return
		}
		delete(taken, f.ID)
		f.ID = free(to+rest, taken)
		taken[f.ID] = true
	})
	c.renameVariants(from, to)
}

// renameVariants renames the section of the variants of a board, which is named after it.
func (c *Canvas) renameVariants(from, to string) {
	taken := c.sectionIDs()
	for _, p := range c.Pages {
		for i := range p.Sections {
			if p.Sections[i].ID == from+VariantsSuffix {
				p.Sections[i].ID = free(to+VariantsSuffix, taken)
			}
		}
	}
}

// RemoveBoard removes the frames of a board and returns their ids.
func (c *Canvas) RemoveBoard(board string) []string {
	var removed []string
	for _, f := range c.FramesOf(board) {
		removed = append(removed, f.ID)
	}
	for _, p := range c.Pages {
		for i := range p.Sections {
			p.Sections[i].Frames = slices.DeleteFunc(p.Sections[i].Frames, func(f Frame) bool { return f.Board == board })
		}
	}
	return removed
}

func (c *Canvas) frameIDs() seen {
	ids := seen{}
	c.eachFrame(func(f *Frame) { ids[f.ID] = true })
	return ids
}
