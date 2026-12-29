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

// problems collects what went wrong in the page of one tab, without repeats and in order.
type problems struct {
	mu   sync.Mutex
	list []string
	// paths maps a request in flight to the path it asked for.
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

// add records a problem; the caller holds the lock.
func (p *problems) add(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if len(text) > problemLength {
		text = strings.ToValidUTF8(text[:problemLength], "") + "..."
	}
	if !slices.Contains(p.list, text) {
		p.list = append(p.list, text)
	}
}

// remoteValue is a JavaScript value as the protocol describes it.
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

// latin mends a text whose Latin-1 letters Chromium sent as negative bytes: ñ, 0xF1, as U+FFF1.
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

// pathOf keeps only the path of a URL: hosts and ports change between runs.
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

// observe takes one protocol event and records the problem it reports, if any.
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

// pageEvent is the union of the fields read from the events that can report a problem.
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
