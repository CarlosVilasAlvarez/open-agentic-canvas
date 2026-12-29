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

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeHost        = "http.host"
	codeOrigin      = "http.origin"
	codeContentType = "http.content_type"
	codeViewOnly    = "http.view_only"
	codeToken       = "http.token"
)

const maxBody = 32 << 20

// tailnet ends the names of the computers in a Tailscale network. `tailscale serve` passes them on.
// No site can make such a name resolve to this computer, so it is safe to answer to them.
const tailnet = ".ts.net"

// guard keeps out other sites: a page on the internet can reach a local server, by its address or
// by a name that resolves to it, and it must get nothing. People in the same tailnet may look and
// leave notes, and nothing else: the operations are for agents on this computer.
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

// door is what a request is judged against.
type door struct {
	hosts, origins []string
	token          string
}

// rule is one way of being turned away.
type rule struct {
	status        int
	refusal       *fault.Error
	brokenByThose func(d door, r *http.Request) bool
}

// rules are tried in order.
var rules = []rule{
	{http.StatusForbidden, fault.New(fault.Invalid, codeHost,
		"this server only answers to its local address", "Use the address that `oac open` prints"),
		func(d door, r *http.Request) bool { return !inTailnet(r.Host) && !slices.Contains(d.hosts, r.Host) }},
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

// judge returns the rule that a request breaks, nil when it breaks none.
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

// opens says whether the caller could read the record of this server, which only who can read the
// project can.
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

// remote says whether a request comes from another computer. Who asks chooses the Host, so what the
// proxy of Tailscale adds counts as much.
func remote(r *http.Request) bool {
	return inTailnet(r.Host) || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Tailscale-Funnel-Request") != ""
}

// viewing says whether a request only looks at the canvas.
func viewing(r *http.Request) bool {
	reads := r.Method == http.MethodGet || r.Method == http.MethodHead
	return reads && !operates(r.URL.Path)
}

// forNotes says whether a path is one of the notes that the person leaves for the agent.
func forNotes(path string) bool {
	return path == "/view/notes" || strings.HasPrefix(path, "/view/notes/")
}

// introduced says whether Tailscale names who makes the request: somebody of the tailnet. Whoever
// comes from the internet, if the canvas is ever shown there, must not speak to the agent.
func introduced(r *http.Request) bool {
	return r.Header.Get("Tailscale-User-Login") != "" && r.Header.Get("Tailscale-Funnel-Request") == ""
}

// operates says whether a path is one of the operations.
func operates(path string) bool { return path == "/api" || strings.HasPrefix(path, "/api/") }

// openToBoards lets a board, whose origin is opaque, use a file that browsers only load with
// permission: a font, or an SVG as a mask. Any page can have an opaque origin, so nothing else is
// shared. The browser says what a file is loaded as, and no script can change it. What is loaded as
// a font cannot be read back; the picture of an SVG whose name is known can, as SECURITY.md says.
func openToBoards(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Add("Vary", "Origin, Sec-Fetch-Dest")
	loaded := r.Header.Get("Sec-Fetch-Dest")
	usable := loaded == "font" || loaded == "image" && path.Ext(name) == ".svg"
	if usable && r.Header.Get("Origin") == "null" {
		w.Header().Set("Access-Control-Allow-Origin", "null")
	}
}

// private says whether a path holds what only the server's own pages may see.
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
