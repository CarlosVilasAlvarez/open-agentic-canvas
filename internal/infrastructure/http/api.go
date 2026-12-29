package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
)

const (
	codeUnknownOperation = "operation.unknown"
	codeMethod           = "http.method"
	codeTooLarge         = "http.too_large"
)

// Bundle is the media type of the answer that carries the text and the pictures together, which
// is what a client that speaks for an agent needs.
const Bundle = "application/vnd.oac.result+json"

// Answer is the body of a Bundle response.
type Answer struct {
	Text     string    `json:"text"`
	Pictures []Picture `json:"pictures,omitempty"`
}

// Picture is an image in a JSON response. Data is only there when asked for.
type Picture struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Path string `json:"path,omitempty"`
	Data []byte `json:"data,omitempty"`
}

type described struct {
	Name    string         `json:"name"`
	Summary string         `json:"summary"`
	Writes  bool           `json:"writes"`
	Details string         `json:"details,omitempty"`
	Schema  map[string]any `json:"schema,omitempty"`
	Example string         `json:"example,omitempty"`
}

// reference lists the operations, with everything about them when ?full=1.
func (s *Server) reference(w http.ResponseWriter, r *http.Request) {
	full := r.URL.Query().Get("full") == "1"
	list := []described{}
	for _, o := range s.deps.Operations.All() {
		d := described{Name: o.Name, Summary: o.Summary, Writes: o.Writes}
		if full {
			d.Details, d.Schema, d.Example = o.Details, o.Schema(), o.Example
		}
		list = append(list, d)
	}
	s.json(w, http.StatusOK, map[string]any{"operations": list})
}

func (s *Server) call(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("operation")
	operation, ok := s.deps.Operations.Get(name)
	if !ok {
		s.fail(w, fault.Newf(fault.NotFound, codeUnknownOperation, "there is no operation %q", name).
			WithFix("The operations are %s", strings.Join(s.deps.Operations.Names(), ", ")))
		return
	}
	if r.Method != http.MethodPost && operation.Writes {
		w.Header().Set("Allow", http.MethodPost)
		s.refuse(w, http.StatusMethodNotAllowed, fault.New(fault.Invalid, codeMethod,
			name+" changes the design", "Send it with POST"))
		return
	}
	input, err := inputOf(r)
	if err != nil {
		s.badInput(w, err)
		return
	}
	if err := s.deps.Design.CatchUp(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	result, err := operation.Run(r.Context(), input)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.answer(w, r, result, s.reminder(name))
}

// reminder tells an agent in the middle of its work that the person has said something.
func (s *Server) reminder(operation string) string {
	if s.deps.Notes == nil || operation == "notes" || operation == "status" {
		return ""
	}
	_, unread := s.deps.Notes.Pending()
	if unread == 0 {
		return ""
	}
	return fmt.Sprintf("\nnew from the person on the canvas: %d. Read it with notes\n", unread)
}

// inputOf reads the fields from the body, or from the query of a GET.
func inputOf(r *http.Request) (json.RawMessage, error) {
	if r.Method == http.MethodPost {
		return io.ReadAll(r.Body)
	}
	fields := map[string]any{}
	for name, values := range r.URL.Query() {
		switch {
		case name == "pictures":
		case len(values) == 1:
			fields[name] = values[0]
		default:
			fields[name] = values
		}
	}
	return json.Marshal(fields)
}

func (s *Server) badInput(w http.ResponseWriter, err error) {
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		s.refuse(w, http.StatusRequestEntityTooLarge, fault.New(fault.Invalid, codeTooLarge,
			"the body is larger than 32 MB", "Send less, or put large files in design/assets"))
		return
	}
	s.fail(w, err)
}

// answer writes a result in the form the caller accepts.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, result operations.Result, reminder string) {
	accept := r.Header.Get("Accept")
	switch {
	case strings.Contains(accept, Bundle):
		s.json(w, http.StatusOK, Answer{Text: result.Text() + reminder, Pictures: pictures(result, true)})
	case strings.HasPrefix(accept, "text/plain"):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		s.send(w, []byte(result.Text()+reminder))
	default:
		body, err := withPictures(result, r.URL.Query().Get("pictures") == "inline")
		if err != nil {
			s.fail(w, err)
			return
		}
		s.json(w, http.StatusOK, body)
	}
}

func pictures(result operations.Result, inline bool) []Picture {
	var list []Picture
	for _, p := range result.Pictures() {
		picture := Picture{Name: p.Name, MIME: p.MIME, Path: p.Path}
		if inline {
			picture.Data = p.Data
		}
		list = append(list, picture)
	}
	return list
}

// withPictures puts the pictures of a result in its JSON.
func withPictures(result operations.Result, inline bool) (any, error) {
	list := pictures(result, inline)
	if list == nil {
		return result.Value, nil
	}
	data, err := json.Marshal(result.Value)
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, err
	}
	body["pictures"] = list
	return body, nil
}
