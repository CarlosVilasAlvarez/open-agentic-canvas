package delivering

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const codeImport = "import.page"

// quoteJS writes a text as a JavaScript string.
func quoteJS(text string) string {
	// Marshalling a string cannot fail.
	data, _ := json.Marshal(text)
	return string(data)
}

// maxAsset bounds one picture or font that comes in with a page.
const maxAsset = 8 << 20

// mostAssets bounds how many files a page brings.
const mostAssets = 1000

// assetToken stands for a file in a captured page.
var assetToken = regexp.MustCompile(`^oac-asset-\d+\.$`)

// Captured is what the capture bundle reads from a page.
type Captured struct {
	HTML    string   `json:"html"`
	CSS     string   `json:"css"`
	Imports []string `json:"imports"`
	Assets  []struct {
		Token string `json:"token"`
		URL   string `json:"url"`
	} `json:"assets"`
	Title string `json:"title"`
}

// Origin is where an imported page comes from: an address, or a file of the project.
type Origin struct {
	url, file, html string
}

// openPage loads the page to copy and installs the capture bundle.
func (s *Service) openPage(ctx context.Context, from Origin, width int) (ports.Page, error) {
	address := from.url
	if address == "" {
		address = "about:blank"
	}
	page, err := s.deps.Browser.Open(ctx, ports.PageSpec{URL: address, Width: width, Height: guessHeight(width)})
	if err != nil {
		return nil, fault.Newf(fault.Invalid, codeImport, "cannot open %s: %v", from.name(), err).
			WithFix("Check that the address answers, or send file instead")
	}
	if err := s.prepare(ctx, page, from); err != nil {
		page.Close()
		return nil, err
	}
	return page, nil
}

func (s *Service) prepare(ctx context.Context, page ports.Page, from Origin) error {
	if err := answered(ctx, page, from); err != nil {
		return err
	}
	if from.html != "" {
		write := "document.open();document.write(" + quoteJS(from.html) + ");document.close();void 0"
		if err := page.Evaluate(ctx, write, nil); err != nil {
			return fmt.Errorf("load %s: %w", from.name(), err)
		}
	}
	if err := page.Evaluate(ctx, s.deps.CaptureScript+"\n;void 0", nil); err != nil {
		return fmt.Errorf("prepare %s: %w", from.name(), err)
	}
	return nil
}

// answered refuses a page that the server says is an error, which is a page all the same.
func answered(ctx context.Context, page ports.Page, from Origin) error {
	if from.url == "" {
		return nil
	}
	var status int
	if err := page.Evaluate(ctx, "performance.getEntriesByType('navigation')[0]?.responseStatus ?? 0", &status); err != nil {
		return fmt.Errorf("read the status of %s: %w", from.url, err)
	}
	if status < http.StatusBadRequest {
		return nil
	}
	return fault.Newf(fault.Invalid, codeImport, "%s answers HTTP %d", from.url, status).
		WithFix("Check the address: it must show the page to copy")
}

func (o Origin) name() string {
	if o.url != "" {
		return o.url
	}
	return o.file
}

// capture copies the page that a browser shows.
func (s *Service) capture(ctx context.Context, from Origin, width int) (*Captured, error) {
	page, err := s.openPage(ctx, from, width)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	out := &Captured{}
	if err := page.Evaluate(ctx, "window.oacCapture.page()", out); err != nil {
		return nil, fmt.Errorf("copy %s: %w", from.name(), err)
	}
	return out, nil
}

type Assets struct {
	service *Service
	from    Origin
	board   string
	files   map[string][]byte
	notes   []string
}

func (a *Assets) resolve(ctx context.Context, page *Captured) (html, css string) {
	var pairs []string
	taken := map[string]bool{}
	for i, asset := range page.Assets {
		// The page ran with the code that lists them, and could have changed it.
		if i == mostAssets || !assetToken.MatchString(asset.Token) {
			a.notes = append(a.notes, "the other files of the page were not copied")
			break
		}
		data, kind, err := a.read(ctx, asset.URL)
		at := markup.EscapeAttr(asset.URL)
		if err != nil || len(data) > maxAsset {
			a.notes = append(a.notes, "not copied: "+short(asset.URL))
		} else {
			name := assetName(taken, "assets/"+a.board+"/", suggestedName(asset.URL, kind))
			a.files[name] = data
			at = name
		}
		pairs = append(pairs, asset.Token, at)
	}
	replace := strings.NewReplacer(pairs...)
	return replace.Replace(page.HTML), replace.Replace(page.CSS)
}

func short(address string) string {
	if len(address) > 80 {
		return address[:77] + "..."
	}
	return address
}

// read gets one file: from a data address, from the web or next to the imported file.
func (a *Assets) read(ctx context.Context, address string) ([]byte, string, error) {
	switch {
	case strings.HasPrefix(address, "data:"):
		return decodeData(address)
	case strings.HasPrefix(address, "http://"), strings.HasPrefix(address, "https://"):
		if a.service.deps.Fetcher == nil {
			return nil, "", fault.New(fault.Unavailable, codeImport, "nothing can download", "")
		}
		return a.service.deps.Fetcher.FetchFor(ctx, a.from.url, address)
	case a.from.file != "" && !strings.Contains(address, ":"):
		plain, _, _ := strings.Cut(address, "?")
		plain, _, _ = strings.Cut(plain, "#")
		if decoded, err := url.PathUnescape(plain); err == nil {
			plain = decoded
		}
		beside, ok := nearby(path.Dir(a.from.file), plain)
		if !ok {
			return nil, "", fault.Newf(fault.Invalid, codeImport, "%s is not a file that a page may bring", address)
		}
		data, err := a.service.deps.Project.ReadProject(ctx, beside)
		return data, mime.TypeByExtension(path.Ext(plain)), err
	}
	return nil, "", fault.Newf(fault.Invalid, codeImport, "cannot read %s", address)
}

// broughtExtensions are the files of a page that can be copied from disk: a page could otherwise
// name any file of the project and have it published with the design.
var broughtExtensions = []string{
	".apng", ".avif", ".bmp", ".gif", ".ico", ".jpeg", ".jpg", ".png", ".svg", ".webp",
	".eot", ".otf", ".ttf", ".woff", ".woff2",
	".m4a", ".mov", ".mp3", ".mp4", ".ogg", ".wav", ".webm",
	".css",
}

// nearby is the path of a file that a page in the folder names, when it may be copied: in that
// folder or below, never hidden.
func nearby(folder, name string) (string, bool) {
	found := path.Join(folder, name)
	inside := folder == "." && found != ".." && !strings.HasPrefix(found, "../") ||
		strings.HasPrefix(found, strings.TrimSuffix(folder, "/")+"/")
	hidden := slices.ContainsFunc(strings.Split(found, "/"), func(part string) bool { return strings.HasPrefix(part, ".") })
	return found, inside && !hidden && slices.Contains(broughtExtensions, strings.ToLower(path.Ext(found)))
}

func decodeData(address string) ([]byte, string, error) {
	head, body, ok := strings.Cut(strings.TrimPrefix(address, "data:"), ",")
	if !ok {
		return nil, "", fault.New(fault.Invalid, codeImport, "a broken data address", "")
	}
	kind, encoded := strings.CutSuffix(head, ";base64")
	kind, _, _ = strings.Cut(kind, ";")
	if encoded {
		data, err := base64.StdEncoding.DecodeString(body)
		return data, kind, err
	}
	data, err := url.PathUnescape(body)
	return []byte(data), kind, err
}

var extensions = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
	"image/avif": ".avif", "image/svg+xml": ".svg", "image/x-icon": ".ico", "font/woff": ".woff",
	"font/woff2": ".woff2", "font/ttf": ".ttf", "font/otf": ".otf", "video/mp4": ".mp4",
}

// suggestedName is the readable name that the address and the kind of a file give.
func suggestedName(address, kind string) string {
	name := "image"
	if !strings.HasPrefix(address, "data:") {
		plain, _, _ := strings.Cut(address, "?")
		name = path.Base(plain)
	}
	extension := path.Ext(name)
	stem := nameSlug(strings.TrimSuffix(name, extension))
	media, _, _ := strings.Cut(kind, ";")
	if known, ok := extensions[media]; ok {
		extension = known
	}
	return cmp.Or(stem, "file") + extension
}

// assetName puts a file of a page in the folder of its board, under a name not taken yet.
func assetName(taken map[string]bool, folder, name string) string {
	extension := path.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	candidate := folder + name
	for n := 2; taken[candidate]; n++ {
		candidate = folder + stem + "-" + strconv.Itoa(n) + extension
	}
	taken[candidate] = true
	return candidate
}

func nameSlug(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	name := strings.Join(words, "-")
	return strings.Trim(name[:min(len(name), 40)], "-")
}
