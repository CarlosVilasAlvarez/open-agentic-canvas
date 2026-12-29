package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/rendering"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const codeFetch = "fetch.failed"

type Measurer struct{ Renderer *rendering.Service }

func (m Measurer) Measure(ctx context.Context, frame string) (delivering.Layout, error) {
	found, err := m.Renderer.Inspect(ctx, rendering.InspectInput{Target: frame})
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
	// Font services send whole TrueType files to unknown clients and WOFF2 subsets to current browsers.
	fetchAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"
)

type downloader struct{}

func (d downloader) Fetch(ctx context.Context, address string) (data []byte, kind string, err error) {
	return d.FetchFor(ctx, "", address)
}

// A web page must not reach this computer or its network by a link or a redirect;
// only pages on the same host may.
func (d downloader) FetchFor(ctx context.Context, page, address string) (data []byte, kind string, err error) {
	if !strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
		return nil, "", fault.Newf(fault.Invalid, codeFetch, "%s is not an http address", address)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, "", fault.Newf(fault.Invalid, codeFetch, "%s is not an address: %v", address, err)
	}
	request.Header.Set("User-Agent", fetchAgent)
	response, err := clientFor(page, request).Do(request)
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

// One client per download: a connection opened for one page must not be reused by another.
func clientFor(page string, request *http.Request) *http.Client {
	var known []string
	if from, err := url.Parse(page); err == nil && from.Host != "" {
		known = append(known, from.Hostname())
	}
	if proxy, err := http.ProxyFromEnvironment(request); err == nil && proxy != nil {
		known = append(known, proxy.Hostname())
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		dialer := net.Dialer{Timeout: fetchTime}
		if host, _, err := net.SplitHostPort(address); err != nil || !slices.Contains(known, host) {
			dialer.Control = onlyPublic
		}
		return dialer.DialContext(ctx, network, address)
	}
	return &http.Client{Timeout: fetchTime, Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: dial, ForceAttemptHTTP2: true, DisableKeepAlives: true,
		TLSHandshakeTimeout: fetchTime,
	}}
}

// CGNAT range, used by providers and Tailscale; IsPrivate does not cover it.
var sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")

// A Dialer.Control hook sees the resolved address, so a DNS name cannot get around it.
func onlyPublic(_, address string, _ syscall.RawConn) error {
	to, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("read the address %s: %w", address, err)
	}
	ip := to.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || sharedNetwork.Contains(ip) {
		return fault.New(fault.Invalid, "fetch.local", "the address is in the local network", "Import a page of that same computer to bring its files")
	}
	return nil
}
