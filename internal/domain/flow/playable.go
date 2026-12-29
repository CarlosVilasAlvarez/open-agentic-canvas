package flow

// Playable is what the player shows: a flow, or a frame or board without steps. It lives here
// because the feature that resolves it and the one that writes it into a file may not import each
// other.
type Playable struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Start  string            `json:"start"`
	Board  string            `json:"board"`
	Width  int               `json:"width"`
	Height int               `json:"height"`
	Size   string            `json:"size"`
	Theme  string            `json:"theme"`
	State  map[string]any    `json:"state"`
	Steps  []Step            `json:"steps"`
	Boards map[string]string `json:"boards"`
}
