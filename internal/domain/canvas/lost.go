package canvas

// Lost lists the changes that add again the frames that an earlier canvas had of the boards, where
// it had them.
func (c *Canvas) Lost(earlier *Canvas, boards map[string]bool) []Change {
	var changes []Change
	for _, page := range earlier.Pages {
		for _, section := range page.Sections {
			previous := ""
			for _, f := range section.Frames {
				_, there := c.Frame(f.ID)
				if !there && boards[f.Board] {
					changes = append(changes, Change{
						Op: "add-frame", ID: f.ID, Board: f.Board, Size: &f.Size, State: f.State, Theme: &f.Theme,
						Title: &f.Title, Section: section.ID, Page: page.ID, After: previous,
					})
					there = true
				}
				if there {
					previous = f.ID
				}
			}
		}
	}
	return changes
}
