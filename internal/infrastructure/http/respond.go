package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
)

// Failure is the body of an error response.
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

// statuses maps the kinds of fault; any other error is a 500.
var statuses = map[fault.Kind]int{
	fault.Invalid:     http.StatusBadRequest,
	fault.NotFound:    http.StatusNotFound,
	fault.Conflict:    http.StatusConflict,
	fault.Unavailable: http.StatusServiceUnavailable,
}

// Kind returns the kind of fault that a status stands for.
func Kind(status int) fault.Kind {
	for kind, s := range statuses {
		if s == status {
			return kind
		}
	}
	return fault.Invalid
}

func (s *Server) json(w http.ResponseWriter, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		s.deps.Log.Error("encode a response", "error", err)
		status, data = http.StatusInternalServerError, []byte(`{"code":"internal","message":"something went wrong"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	s.send(w, data)
}

// send writes a body. A failure means the client left, which is worth no more than a trace.
func (s *Server) send(w http.ResponseWriter, data []byte) {
	if _, err := w.Write(data); err != nil {
		s.deps.Log.Debug("send a response", "error", err)
	}
}

// refuse answers with a fault and a chosen status.
func (s *Server) refuse(w http.ResponseWriter, status int, f *fault.Error) {
	s.json(w, status, Failure{Code: f.Code, Message: f.Message, Fix: f.Fix})
}

// fail answers with an error. What an agent did not cause is logged and never shown.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var f *fault.Error
	if errors.As(err, &f) {
		if status, ok := statuses[f.Kind]; ok {
			s.refuse(w, status, f)
			return
		}
	}
	s.deps.Log.Error("request failed", "error", err)
	if refusal, ok := disk.Refusal(err); ok {
		s.refuse(w, http.StatusServiceUnavailable, refusal)
		return
	}
	s.json(w, http.StatusInternalServerError, Failure{
		Code: "internal", Message: "something went wrong inside oac", Fix: "Read design/.oac/server.log",
	})
}
