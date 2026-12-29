package chromium

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"unicode"
)

const problemLength = 300

type problems struct {
	mu   sync.Mutex
	list []string
	// Path asked for, by request ID.
	paths map[string]string
}

func (p *problems) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list, p.paths = nil, map[string]string{}
}

func (p *problems) all() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.list)
}

// The caller holds the lock.
func (p *problems) add(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if len(text) > problemLength {
		text = strings.ToValidUTF8(text[:problemLength], "") + "..."
	}
	if !slices.Contains(p.list, text) {
		p.list = append(p.list, text)
	}
}

type remoteValue struct {
	Value       json.RawMessage `json:"value"`
	Description string          `json:"description"`
	Type        string          `json:"type"`
}

func (v remoteValue) text() string {
	var s string
	switch {
	case v.Description != "":
		return withoutStack(v.Description)
	case json.Unmarshal(v.Value, &s) == nil && v.Value != nil:
		return s
	case v.Value != nil:
		return string(v.Value)
	default:
		return v.Type
	}
}

func withoutStack(description string) string {
	text, _, _ := strings.Cut(description, "\n    at ")
	return text
}

type exceptionDetails struct {
	Text      string       `json:"text"`
	Exception *remoteValue `json:"exception"`
}

func (e exceptionDetails) message() string {
	if e.Exception == nil {
		return latin(e.Text)
	}
	return e.Exception.text()
}

// Chromium sends Latin-1 letters as negative bytes: ñ, 0xF1, arrives as U+FFF1.
func latin(text string) string {
	const firstNegative = 0xFF80
	letters := []rune(text)
	for i, letter := range letters {
		switch {
		case letter >= firstNegative && letter <= 0xFFFF:
			letters[i] = letter & 0xFF
		case letter > unicode.MaxASCII:
			return text // Sent as it is.
		}
	}
	return string(letters)
}

// Only the path: hosts and ports change between runs.
func pathOf(address string) string {
	u, err := url.Parse(address)
	switch {
	case err != nil:
		return "an unreadable address"
	case u.Path == "":
		return u.Scheme + ":"
	default:
		return u.Path
	}
}

func (p *problems) observe(method string, params json.RawMessage) {
	record, known := recorders[method]
	if !known {
		return
	}
	var event pageEvent
	if json.Unmarshal(params, &event) != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	record(p, event)
}

type pageEvent struct {
	ExceptionDetails exceptionDetails `json:"exceptionDetails"`
	Type             string           `json:"type"`
	Args             []remoteValue    `json:"args"`
	RequestID        string           `json:"requestId"`
	ErrorText        string           `json:"errorText"`
	Canceled         bool             `json:"canceled"`
	Request          struct {
		URL string `json:"url"`
	} `json:"request"`
	Response struct {
		URL    string `json:"url"`
		Status int    `json:"status"`
	} `json:"response"`
}

var recorders = map[string]func(*problems, pageEvent){
	"Runtime.exceptionThrown": func(p *problems, e pageEvent) {
		p.add("exception: %s", e.ExceptionDetails.message())
	},
	"Runtime.consoleAPICalled": func(p *problems, e pageEvent) {
		if e.Type != "error" && e.Type != "assert" {
			return
		}
		parts := make([]string, len(e.Args))
		for i, arg := range e.Args {
			parts[i] = arg.text()
		}
		p.add("console error: %s", strings.Join(parts, " "))
	},
	"Network.requestWillBeSent": func(p *problems, e pageEvent) {
		p.paths[e.RequestID] = pathOf(e.Request.URL)
	},
	"Network.loadingFailed": func(p *problems, e pageEvent) {
		if !e.Canceled {
			p.add("request failed: %s (%s)", p.paths[e.RequestID], e.ErrorText)
		}
	},
	"Network.responseReceived": func(p *problems, e pageEvent) {
		if e.Response.Status >= 400 {
			p.add("HTTP %d: %s", e.Response.Status, pathOf(e.Response.URL))
		}
	},
}
