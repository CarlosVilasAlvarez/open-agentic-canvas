package chromium

import (
	"context"
	"encoding/json"
	"io"
)

// Conn exposes the protocol connection to the tests.
type Conn struct{ c *conn }

// NewConn builds a connection over any pair of streams.
func NewConn(in io.Reader, out io.Writer) Conn { return Conn{newConn(in, out)} }

// Call sends a command and waits for its reply.
func (c Conn) Call(ctx context.Context, session, method string, params, result any) error {
	return c.c.call(ctx, session, method, params, result)
}

// Listen subscribes to the events of a session.
func (c Conn) Listen(session string, handler func(string, json.RawMessage)) {
	c.c.listen(session, handler)
}

// Done is closed when the input ends.
func (c Conn) Done() <-chan struct{} { return c.c.done }

// Latin mends the letters of a text that Chromium garbled.
func Latin(text string) string { return latin(text) }
