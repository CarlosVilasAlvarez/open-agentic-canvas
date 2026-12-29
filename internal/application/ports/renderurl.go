package ports

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

// RenderURL is where the server shows a frame; rev 0 is the design as it is now.
func RenderURL(base string, frame canvas.Frame, rev int) (string, error) {
	query := url.Values{"size": {frame.Size}}
	if frame.Theme != "" {
		query.Set("theme", frame.Theme)
	}
	if len(frame.State) > 0 {
		state, err := json.Marshal(frame.State)
		if err != nil {
			return "", fmt.Errorf("encode the state of %s: %w", frame.ID, err)
		}
		query.Set("state", string(state))
	}
	at := "/render/"
	if rev != 0 {
		at += fmt.Sprintf("at/%d/", rev)
	}
	return base + at + url.PathEscape(frame.ID) + "?" + query.Encode(), nil
}
