package chromium_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/chromium"
)

// peer plays Chromium's end of the pipes.
type peer struct {
	commands *bufio.Reader
	replies  *io.PipeWriter
}

func connect(t *testing.T) (chromium.Conn, peer) {
	t.Helper()
	commandsRead, commandsWrite := io.Pipe()
	repliesRead, repliesWrite := io.Pipe()
	t.Cleanup(func() {
		_ = repliesWrite.Close()
		_ = commandsRead.Close()
	})
	return chromium.NewConn(repliesRead, commandsWrite), peer{bufio.NewReader(commandsRead), repliesWrite}
}

type command struct {
	ID        int    `json:"id"`
	SessionID string `json:"sessionId"`
	Method    string `json:"method"`
}

func (p peer) receive(t *testing.T) command {
	t.Helper()
	frame, err := p.commands.ReadBytes(0)
	if err != nil {
		t.Fatal(err)
	}
	var c command
	if err := json.Unmarshal(frame[:len(frame)-1], &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (p peer) send(t *testing.T, frames ...string) {
	t.Helper()
	for _, frame := range frames {
		if _, err := io.WriteString(p.replies, frame+"\x00"); err != nil {
			t.Fatal(err)
		}
	}
}

type answer struct {
	value string
	err   error
}

func call(ctx context.Context, conn chromium.Conn, method string) <-chan answer {
	done := make(chan answer, 1)
	go func() {
		var result struct{ Value string }
		err := conn.Call(ctx, "s1", method, nil, &result)
		done <- answer{result.Value, err}
	}()
	return done
}

func TestConn_matchesRepliesThatArriveOutOfOrder(t *testing.T) {
	conn, remote := connect(t)
	first := call(t.Context(), conn, "A.a")
	a := remote.receive(t)
	second := call(t.Context(), conn, "B.b")
	b := remote.receive(t)
	if a.SessionID != "s1" || a.Method != "A.a" || a.ID == b.ID {
		t.Fatalf("commands %+v %+v", a, b)
	}
	reply := func(id int, value string) string {
		encoded, err := json.Marshal(map[string]any{"id": id, "result": map[string]string{"value": value}})
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	remote.send(t, reply(b.ID, "second"), reply(a.ID, "first"))
	if got := <-first; got.value != "first" || got.err != nil {
		t.Fatalf("first: %+v", got)
	}
	if got := <-second; got.value != "second" || got.err != nil {
		t.Fatalf("second: %+v", got)
	}
}

func TestConn_deliversEventsSplitAcrossWrites(t *testing.T) {
	conn, remote := connect(t)
	events := make(chan string, 1)
	conn.Listen("s1", func(method string, params json.RawMessage) { events <- method + " " + string(params) })
	for _, part := range []string{`{"method":"Page.x","sess`, `ionId":"s1","params":{"n":1}}` + "\x00"} {
		if _, err := io.WriteString(remote.replies, part); err != nil {
			t.Fatal(err)
		}
	}
	if got := <-events; got != `Page.x {"n":1}` {
		t.Fatal(got)
	}
}

func TestConn_reportsARefusedCommand(t *testing.T) {
	conn, remote := connect(t)
	done := call(t.Context(), conn, "A.a")
	remote.receive(t)
	remote.send(t, `{"id":1,"error":{"code":-32000,"message":"nope"}}`)
	var refused *chromium.ProtocolError
	if got := <-done; !errors.As(got.err, &refused) || refused.Message != "nope" {
		t.Fatal(got.err)
	}
}

func TestConn_failsWaitingCallsWhenTheStreamEnds(t *testing.T) {
	conn, remote := connect(t)
	done := call(t.Context(), conn, "A.a")
	remote.receive(t)
	if err := remote.replies.Close(); err != nil {
		t.Fatal(err)
	}
	var lost *fault.Error
	if got := <-done; !errors.As(got.err, &lost) || lost.Code != "browser.crashed" {
		t.Fatal(got.err)
	}
	<-conn.Done()
}

func TestConn_givesUpWhenTheContextIsCancelled(t *testing.T) {
	conn, remote := connect(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := call(ctx, conn, "A.a")
	remote.receive(t)
	cancel()
	if got := <-done; !errors.Is(got.err, context.Canceled) {
		t.Fatal(got.err)
	}
}
