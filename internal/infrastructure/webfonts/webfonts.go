// Package webfonts serves the web fonts of Google Fonts from this machine. Boards run in an opaque
// origin, for which a browser reuses no download: each frame would fetch its fonts again. A copy is
// kept the first time, so later frames open at once and work without a connection.
package webfonts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// Path is where the server answers for the fonts.
const Path = "/_fonts/"

// services are the hosts of the font files by the first part of the local path.
var services = map[string]string{"css": "https://fonts.googleapis.com/", "files": "https://fonts.gstatic.com/"}

// known matches the paths of the service that a board can need. Any other is refused, because a page of
// another site could use them to fill the disk.
var known = regexp.MustCompile(`^(css/(css2?|icon)\?|files/(s|l|icon)/)`)

// sheet is a link to a style sheet of the service, in CSS or HTML.
var sheet = regexp.MustCompile(`(["'(])https://fonts\.googleapis\.com/([^"')\s<>]*)`)

// Proxies drop the parts of a query that have a bare semicolon, as every list of weights does. The
// one that ends an HTML ampersand stays.
var bare = strings.NewReplacer("&amp;", "&amp;", ";", "%3B")

// Localize makes a page take its fonts from this server.
func Localize(html string) string {
	if !strings.Contains(html, services["css"]) {
		return html
	}
	return sheet.ReplaceAllStringFunc(html, func(link string) string {
		parts := sheet.FindStringSubmatch(link)
		return parts[1] + Path + "css/" + bare.Replace(parts[2])
	})
}

// Fetcher downloads a file.
type Fetcher interface {
	Fetch(ctx context.Context, address string) (data []byte, kind string, err error)
}

// Files keeps the copies between runs.
type Files interface {
	LoadFont(ctx context.Context, name string) ([]byte, bool, error)
	SaveFont(ctx context.Context, name string, data []byte) error
}

// Store has the fonts used so far.
type Store struct {
	fetcher Fetcher
	files   Files

	mutex   sync.Mutex
	arrives map[string]*download
}

// download is one on its way, shared by everyone who asked for it.
type download struct {
	done chan struct{}
	data []byte
	err  error
}

// New returns a store.
func New(fetcher Fetcher, files Files) *Store {
	return &Store{fetcher: fetcher, files: files, arrives: map[string]*download{}}
}

// Get returns a file by its path after Path, with its query, and its content type.
func (s *Store) Get(ctx context.Context, name string) (data []byte, kind string, err error) {
	name = strings.ReplaceAll(name, "%3B", ";")
	service, rest, _ := strings.Cut(name, "/")
	if !known.MatchString(name) {
		return nil, "", fault.Newf(fault.NotFound, "font.missing", "there is no font %s", name)
	}
	kind = "text/css; charset=utf-8"
	if service == "files" {
		kind = "font/" + strings.TrimPrefix(path.Ext(rest), ".")
	}
	sum := sha256.Sum256([]byte(name))
	kept := hex.EncodeToString(sum[:16])
	data, err = s.shared(ctx, kept, services[service]+rest)
	return data, kind, err
}

// shared reads or downloads a file once, however many ask for it at the same time. It looks on disk
// too: a caller that looked first could miss a download that ends right after.
func (s *Store) shared(ctx context.Context, name, address string) ([]byte, error) {
	s.mutex.Lock()
	d, inFlight := s.arrives[name]
	if !inFlight {
		d = &download{done: make(chan struct{})}
		s.arrives[name] = d
	}
	s.mutex.Unlock()
	if inFlight {
		select {
		case <-d.done:
			return d.data, d.err
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
	// Whoever asked first may leave while others still wait.
	d.data, d.err = s.download(context.WithoutCancel(ctx), name, address)
	s.mutex.Lock()
	delete(s.arrives, name)
	s.mutex.Unlock()
	close(d.done)
	return d.data, d.err
}

// download returns the copy that is kept, or makes it.
func (s *Store) download(ctx context.Context, name, address string) ([]byte, error) {
	if data, ok, err := s.files.LoadFont(ctx, name); ok || err != nil {
		return data, err
	}
	data, _, err := s.fetcher.Fetch(ctx, address)
	if err != nil {
		return nil, err
	}
	data = []byte(strings.ReplaceAll(string(data), services["files"], Path+"files/"))
	return data, s.files.SaveFont(ctx, name, data)
}
