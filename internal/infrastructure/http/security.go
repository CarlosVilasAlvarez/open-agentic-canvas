package httpapi

import (
	"crypto/subtle"
	"mime"
	"net"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const (
	codeHost        = "http.host"
	codeOrigin      = "http.origin"
	codeContentType = "http.content_type"
	codeViewOnly    = "http.view_only"
	codeToken       = "http.token"
)

const maxBody = 32 << 20

// Suffix of Tailscale names, which `tailscale serve` passes on.
const tailnet = ".ts.net"

// A web page can reach a local server, by address or DNS rebinding, and must get nothing. The
// tailnet may look and leave notes; the operations are for agents on this computer.
func (s *Server) guard(next http.Handler) http.Handler {
	port := strconv.Itoa(s.deps.Port)
	d := door{token: s.deps.Token}
	for _, name := range []string{"127.0.0.1", "localhost", "::1"} {
		host := net.JoinHostPort(name, port)
		d.hosts = append(d.hosts, host)
		d.origins = append(d.origins, "http://"+host)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if broken := d.judge(r); broken != nil {
			s.refuse(w, broken.status, broken.refusal)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

type door struct {
	hosts, origins []string
	token          string
}

type rule struct {
	status        int
	refusal       *fault.Error
	brokenByThose func(d door, r *http.Request) bool
}

// The first rule broken answers, so the order matters.
var rules = []rule{
	{http.StatusForbidden, fault.New(fault.Invalid, codeHost,
		"this server only answers to its local address", "Use the address that `oac open` prints"),
		func(d door, r *http.Request) bool { return !inTailnet(r.Host) && !slices.Contains(d.hosts, r.Host) }},
	// A hostile network can make a name of the tailnet resolve here, but not over https, and only
	// there do browsers send this header, which no script can set.
	{http.StatusForbidden, fault.New(fault.Invalid, codeHost,
		"a tailnet name is only for browsers, over https", "Share the port with `tailscale serve --https` and open its https address in a browser"),
		func(_ door, r *http.Request) bool { return inTailnet(r.Host) && r.Header.Get("Sec-Fetch-Site") == "" }},
	{http.StatusForbidden, fault.New(fault.Invalid, codeViewOnly,
		"the canvas is view only from another computer", "Run oac on the computer that has the project"),
		func(_ door, r *http.Request) bool {
			return remote(r) && !viewing(r) && (!forNotes(r.URL.Path) || !introduced(r))
		}},
	{http.StatusForbidden, fault.New(fault.Invalid, codeOrigin,
		"other origins cannot use this server", "Ask from its own pages, such as the canvas. A program that is not a browser sends no Origin, except to leave a note, which needs that of this server"),
		func(d door, r *http.Request) bool {
			// A browser sends no Origin when it only reads, but it does say that another site asks.
			if from := r.Header.Get("Sec-Fetch-Site"); private(r.URL.Path) && (from == "cross-site" || from == "same-site") {
				return true
			}
			origin, sent := r.Header["Origin"]
			// A browser always says from where it writes.
			writes := forNotes(r.URL.Path) && !viewing(r)
			return (sent || writes) && private(r.URL.Path) && !d.owns(r, strings.Join(origin, ","))
		}},
	{http.StatusUnauthorized, fault.New(fault.Invalid, codeToken, "the operations need the token of this server",
		"Send the token of design/.oac/server.json as Authorization: Bearer; the command line and MCP do it themselves"),
		func(d door, r *http.Request) bool { return operates(r.URL.Path) && !d.opens(r) }},
	{http.StatusUnsupportedMediaType, fault.New(fault.Invalid, codeContentType,
		"the body must be JSON", "Send Content-Type: application/json"),
		func(_ door, r *http.Request) bool {
			return r.Method == http.MethodPost && private(r.URL.Path) && !isJSON(r.Header.Get("Content-Type"))
		}},
}

func (d door) judge(r *http.Request) *rule {
	for i := range rules {
		if rules[i].brokenByThose(d, r) {
			return &rules[i]
		}
	}
	return nil
}

func (d door) owns(r *http.Request, origin string) bool {
	return slices.Contains(d.origins, origin) || inTailnet(r.Host) && origin == "https://"+r.Host
}

// Only who can read the project can read the server's record, and so its token.
func (d door) opens(r *http.Request) bool {
	given, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return bearer && d.token != "" && subtle.ConstantTimeCompare([]byte(given), []byte(d.token)) == 1
}

func inTailnet(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	return strings.HasSuffix(name, tailnet)
}

// The caller chooses the Host, so the headers that Tailscale's proxy adds count as much.
func remote(r *http.Request) bool {
	return inTailnet(r.Host) || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Tailscale-Funnel-Request") != ""
}

func viewing(r *http.Request) bool {
	reads := r.Method == http.MethodGet || r.Method == http.MethodHead
	return reads && !operates(r.URL.Path)
}

func forNotes(path string) bool {
	return path == "/view/notes" || strings.HasPrefix(path, "/view/notes/")
}

// Tailscale names the tailnet user. A request from the internet (Funnel) must not reach the agent.
func introduced(r *http.Request) bool {
	return r.Header.Get("Tailscale-User-Login") != "" && r.Header.Get("Tailscale-Funnel-Request") == ""
}

func operates(path string) bool { return path == "/api" || strings.HasPrefix(path, "/api/") }

// Boards have an opaque origin, and so can any page: share only a font or an SVG mask. The
// browser sets Sec-Fetch-Dest. A font cannot be read back; a known SVG can (see SECURITY.md).
func openToBoards(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Add("Vary", "Origin, Sec-Fetch-Dest")
	loaded := r.Header.Get("Sec-Fetch-Dest")
	usable := loaded == "font" || loaded == "image" && path.Ext(name) == ".svg"
	if usable && r.Header.Get("Origin") == "null" {
		w.Header().Set("Access-Control-Allow-Origin", "null")
	}
}

// What only the server's own pages may see.
func private(path string) bool {
	for _, prefix := range []string{"/api", "/view"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	return err == nil && media == "application/json"
}
