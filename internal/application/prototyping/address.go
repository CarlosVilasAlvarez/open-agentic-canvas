package prototyping

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// renderURL is where a board is served at the size of the flow.
func renderURL(base, target string, p *flow.Playable, state map[string]any) string {
	query := url.Values{"size": {p.Size}}
	if p.Theme != "" {
		query.Set("theme", p.Theme)
	}
	if len(state) > 0 {
		if data, err := json.Marshal(state); err == nil {
			query.Set("state", string(data))
		}
	}
	return base + "/render/" + url.PathEscape(target) + "?" + query.Encode()
}

// javascript writes a call with one value as its argument.
func javascript(function string, argument any) (string, error) {
	data, err := json.Marshal(argument)
	if err != nil {
		return "", fmt.Errorf("write the argument of %s: %w", function, err)
	}
	return function + "(" + string(data) + ")", nil
}
