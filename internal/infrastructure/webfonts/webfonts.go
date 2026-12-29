// Package webfonts serves Google Fonts from this machine. Boards have an opaque origin, for which a
// browser reuses no download, so copies are kept here.
package webfonts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const Path = "/_fonts/"

// In a style sheet, relative to its own address and so behind the same key.
const besideSheet = "../files/"

var services = map[string]string{"css": "https://fonts.googleapis.com/", "files": "https://fonts.gstatic.com/"}

var known = regexp.MustCompile(`^(css/(css2?|icon)\?|files/(s|l|icon)/)`)

var sheet = regexp.MustCompile(`(["'(])https://fonts\.googleapis\.com/([^"')\s<>]*)`)

// Proxies drop query parts with a bare semicolon, as in lists of weights. The one of &amp; stays.
var bare = strings.NewReplacer("&amp;", "&amp;", ";", "%3B")

func (s *Store) Localize(html string) string {
	if !strings.Contains(html, services["css"]) {
		return html
	}
	return sheet.ReplaceAllStringFunc(html, func(link string) string {
		parts := sheet.FindStringSubmatch(link)
		return parts[1] + Path + s.key + "/css/" + bare.Replace(parts[2])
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
	// Another site asks for a style sheet with the same headers as a board, so only a secret in the
	// address tells them apart.
	key string

	mutex   sync.Mutex
	arrives map[string]*download
}

type download struct {
	done chan struct{}
	data []byte
	err  error
}

func New(fetcher Fetcher, files Files) *Store {
	return &Store{fetcher: fetcher, files: files, key: rand.Text(), arrives: map[string]*download{}}
}

// name is what follows Path, query included.
func (s *Store) Get(ctx context.Context, name string) (data []byte, kind string, err error) {
	key, name, _ := strings.Cut(strings.ReplaceAll(name, "%3B", ";"), "/")
	service, rest, _ := strings.Cut(name, "/")
	if key != s.key || !known.MatchString(name) {
		return nil, "", fault.Newf(fault.NotFound, "font.missing", "there is no font %s", name)
	}
	address := services[service] + rest
	sum := sha256.Sum256([]byte(address))
	data, err = s.shared(ctx, hex.EncodeToString(sum[:16]), address)
	if err != nil {
		return nil, "", err
	}
	if service == "files" {
		return data, fontType(data), nil
	}
	return bytes.ReplaceAll(data, []byte(services["files"]), []byte(besideSheet)), "text/css; charset=utf-8", nil
}

// Not every address of a font ends in its extension.
func fontType(data []byte) string {
	if kind := http.DetectContentType(data); strings.HasPrefix(kind, "font/") {
		return kind
	}
	return "application/octet-stream"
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
	return data, s.files.SaveFont(ctx, name, data)
}
