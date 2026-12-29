package chromium

import (
	"context"
	"encoding/json"
	"io"
)

type Conn struct{ c *conn }

func NewConn(in io.Reader, out io.Writer) Conn { return Conn{newConn(in, out)} }

func (c Conn) Call(ctx context.Context, session, method string, params, result any) error {
	return c.c.call(ctx, session, method, params, result)
}

func (c Conn) Listen(session string, handler func(string, json.RawMessage)) {
	c.c.listen(session, handler)
}

func (c Conn) Done() <-chan struct{} { return c.c.done }

func Latin(text string) string { return latin(text) }
