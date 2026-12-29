// Package webfonts serves Google Fonts from this machine. Boards have an opaque origin, for which a
// browser reuses no download, so copies are kept here.
package webfonts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const Path = "/_fonts/"

var services = map[string]string{"css": "https://fonts.googleapis.com/", "files": "https://fonts.gstatic.com/"}

// Anything else is refused: another site could use it to fill the disk.
var known = regexp.MustCompile(`^(css/(css2?|icon)\?|files/(s|l|icon)/)`)

var sheet = regexp.MustCompile(`(["'(])https://fonts\.googleapis\.com/([^"')\s<>]*)`)

// Proxies drop query parts with a bare semicolon, as in lists of weights. The one of &amp; stays.
var bare = strings.NewReplacer("&amp;", "&amp;", ";", "%3B")

func Localize(html string) string {
	if !strings.Contains(html, services["css"]) {
		return html
	}
	return sheet.ReplaceAllStringFunc(html, func(link string) string {
		parts := sheet.FindStringSubmatch(link)
		return parts[1] + Path + "css/" + bare.Replace(parts[2])
	})
}

type Fetcher interface {
	Fetch(ctx context.Context, address string) (data []byte, kind string, err error)
}

type Files interface {
	LoadFont(ctx context.Context, name string) ([]byte, bool, error)
	SaveFont(ctx context.Context, name string, data []byte) error
}

type Store struct {
	fetcher Fetcher
	files   Files

	mutex   sync.Mutex
	arrives map[string]*download
}

type download struct {
	done chan struct{}
	data []byte
	err  error
}

func New(fetcher Fetcher, files Files) *Store {
	return &Store{fetcher: fetcher, files: files, arrives: map[string]*download{}}
}

// name is what follows Path, query included.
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

// The disk is read here too: a caller that looked first could miss a download that ends right after.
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
