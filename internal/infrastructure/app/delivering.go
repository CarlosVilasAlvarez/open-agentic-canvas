package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codeFetch = "fetch.failed"

// measurer lets a handoff measure frames with the inspection of the rendering feature.
type measurer struct{ renderer *rendering.Service }

// Measure inspects one frame.
func (m measurer) Measure(ctx context.Context, frame string) (delivering.Layout, error) {
	found, err := m.renderer.Inspect(ctx, rendering.InspectInput{Target: frame})
	if err != nil {
		return delivering.Layout{}, err
	}
	layout := delivering.Layout{Width: found.Width, Height: found.Height, Media: found.Media}
	for _, n := range found.Elements {
		styles := map[string]delivering.Style{}
		for name, s := range n.Styles {
			styles[name] = delivering.Style{Value: s.Value, Token: s.Token}
		}
		layout.Elements = append(layout.Elements, delivering.Measured{
			ID: n.ID, Depth: n.Depth, Tag: n.Tag, Component: n.Component, Role: n.Role, Name: n.Name, Text: n.Text,
			X: n.Box.X, Y: n.Box.Y, Width: n.Box.Width, Height: n.Box.Height, Hidden: n.Hidden,
			Styles: styles, TextStyle: n.TextStyle,
		})
	}
	for _, a := range found.Animations {
		layout.Animations = append(layout.Animations, delivering.Motion{
			ID: a.ID, Name: a.Name, Type: a.Type, Easing: a.Easing, Duration: a.Duration, Delay: a.Delay,
			Iterations: a.Iterations, Properties: a.Properties, Keyframes: a.Keyframes,
		})
	}
	return layout, nil
}

const (
	fetchTime  = 20 * time.Second
	fetchLimit = 16 << 20
	// Font services answer an unknown client with whole TrueType files, and a current browser
	// with much smaller WOFF2 subsets.
	fetchAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"
)

// downloader gets the files that an imported page or an exported one links on the web.
type downloader struct{ client *http.Client }

func newDownloader() downloader { return downloader{&http.Client{Timeout: fetchTime}} }

// Fetch downloads one file over http or https.
func (d downloader) Fetch(ctx context.Context, address string) (data []byte, kind string, err error) {
	if !strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
		return nil, "", fault.Newf(fault.Invalid, codeFetch, "%s is not an http address", address)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, "", fault.Newf(fault.Invalid, codeFetch, "%s is not an address: %v", address, err)
	}
	request.Header.Set("User-Agent", fetchAgent)
	response, err := d.client.Do(request)
	if err != nil {
		return nil, "", fault.Newf(fault.Unavailable, codeFetch, "cannot download %s: %v", address, err)
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode != http.StatusOK {
		return nil, "", fault.Newf(fault.Unavailable, codeFetch, "%s answered %s", address, response.Status)
	}
	data, err = io.ReadAll(io.LimitReader(response.Body, fetchLimit+1))
	if err == nil && len(data) > fetchLimit {
		err = fault.Newf(fault.Invalid, codeFetch, "%s is too large", address)
	}
	return data, response.Header.Get("Content-Type"), err
}
