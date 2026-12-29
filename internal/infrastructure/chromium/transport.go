package chromium

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// ProtocolError is Chromium refusing a DevTools command.
type ProtocolError struct {
	Method  string
	Code    int
	Message string
}

// Error implements error.
func (e *ProtocolError) Error() string {
	return fmt.Sprintf("chromium: %s: %s (%d)", e.Method, e.Message, e.Code)
}

func lostBrowser() error {
	return fault.New(fault.Unavailable, "browser.crashed", "Chromium stopped while working", "send the request again")
}

// message is any frame of the DevTools protocol: a command, its reply or an event.
type message struct {
	ID        int64           `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// eventHandler receives the events of one session. It runs on the reading goroutine and must not
// block.
type eventHandler func(method string, params json.RawMessage)

// conn speaks NUL-delimited JSON over a pair of pipes and matches replies to commands.
type conn struct {
	writing sync.Mutex
	out     io.Writer

	mu       sync.Mutex
	lastID   int64
	pending  map[int64]chan message
	handlers map[string]eventHandler

	// done is closed when nothing more can be read.
	done chan struct{}
}

func newConn(in io.Reader, out io.Writer) *conn {
	c := &conn{
		out:      out,
		pending:  map[int64]chan message{},
		handlers: map[string]eventHandler{},
		done:     make(chan struct{}),
	}
	go c.read(bufio.NewReader(in))
	return c
}

func (c *conn) read(in *bufio.Reader) {
	defer close(c.done)
	for {
		frame, err := in.ReadBytes(0)
		if err != nil {
			// Whatever the reason, the browser is unreachable: waiting callers learn it from done.
			return
		}
		var m message
		if json.Unmarshal(frame[:len(frame)-1], &m) != nil {
			// A frame we cannot parse means the stream is corrupt.
			return
		}
		c.dispatch(m)
	}
}

func (c *conn) dispatch(m message) {
	c.mu.Lock()
	reply := c.pending[m.ID]
	delete(c.pending, m.ID)
	handler := c.handlers[m.SessionID]
	c.mu.Unlock()
	switch {
	case reply != nil:
		reply <- m
	case m.ID == 0 && handler != nil:
		handler(m.Method, m.Params)
	}
}

// listen sends the events of a session to handler; a nil handler stops it.
func (c *conn) listen(sessionID string, handler eventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if handler == nil {
		delete(c.handlers, sessionID)
		return
	}
	c.handlers[sessionID] = handler
}

func (c *conn) alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// call sends a command and decodes its reply into result (nil to ignore it).
func (c *conn) call(ctx context.Context, sessionID, method string, params, result any) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	id, reply := c.expect()
	defer c.forget(id)
	if err := c.send(id, sessionID, method, params); err != nil {
		return err
	}
	select {
	case m := <-reply:
		return decodeReply(method, m, result)
	case <-c.done:
		return lostBrowser()
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (c *conn) expect() (int64, chan message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastID++
	reply := make(chan message, 1)
	c.pending[c.lastID] = reply
	return c.lastID, reply
}

func (c *conn) forget(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, id)
}

func (c *conn) send(id int64, sessionID, method string, params any) error {
	m := message{ID: id, SessionID: sessionID, Method: method}
	if params != nil {
		encoded, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("chromium: encode %s: %w", method, err)
		}
		m.Params = encoded
	}
	frame, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("chromium: encode %s: %w", method, err)
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	if _, err := c.out.Write(append(frame, 0)); err != nil {
		return lostBrowser()
	}
	return nil
}

func decodeReply(method string, m message, result any) error {
	if m.Error != nil {
		return &ProtocolError{Method: method, Code: m.Error.Code, Message: m.Error.Message}
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(m.Result, result); err != nil {
		return fmt.Errorf("chromium: decode the reply of %s: %w", method, err)
	}
	return nil
}
