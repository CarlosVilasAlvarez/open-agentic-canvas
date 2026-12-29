package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	httpapi "github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/http"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/mcp"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/operations"
)

func speak(t *testing.T, lines ...string) []string {
	t.Helper()
	nothing := func(context.Context, struct{}) (int, error) { return 0, nil }
	s := &mcp.Server{
		Version: "v1",
		Registry: operations.NewRegistry(
			operations.Define(operations.Operation{Name: "look", Summary: "Looks", Details: "Closely."}, nothing),
			operations.Define(operations.Operation{Name: "break", Writes: true}, nothing),
			operations.Define(operations.Operation{Name: "crash"}, nothing),
		),
		Call: func(_ context.Context, operation string, in json.RawMessage) (httpapi.Answer, error) {
			switch operation {
			case "break":
				return httpapi.Answer{}, fault.New(fault.Invalid, "a.b", "no", "do this")
			case "crash":
				return httpapi.Answer{}, errors.New("odd")
			}
			return httpapi.Answer{Text: "saw " + string(in), Pictures: []httpapi.Picture{{MIME: "image/png", Data: []byte("png")}}}, nil
		},
	}
	var out strings.Builder
	if err := s.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(out.String()), "\n")
}

func TestServe_answersEachMessage(t *testing.T) {
	call := func(params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + `}`
	}
	tests := []struct{ name, line, want string }{
		{"known version", `{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":"2024-11-05"}}`, `"protocolVersion":"2024-11-05"`},
		{"unknown version", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999"}}`, `"protocolVersion":"2025-11-25"`},
		{"instructions", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, `Call status`},
		{"ping", `{"jsonrpc":"2.0","id":7,"method":"ping"}`, `{"jsonrpc":"2.0","id":7,"result":{}}`},
		{"list", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, `{"name":"look","description":"Looks. Closely.","inputSchema":{"additionalProperties":false,"properties":{},"type":"object"},"annotations":{"readOnlyHint":true}}`},
		{"writing tool", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, `"readOnlyHint":false`},
		{"call", call(`{"name":"look"}`), `{"type":"text","text":"saw {}"},{"type":"image","data":"cG5n","mimeType":"image/png"}`},
		{"operation error", call(`{"name":"break","arguments":{}}`), `"text":"a.b: no\nfix: do this"}],"isError":true`},
		{"other error", call(`{"name":"crash"}`), `"internal: odd"`},
		{"unknown tool", call(`{"name":"nope"}`), `"code":-32602`},
		{"bad params", call(`[1]`), `"code":-32602`},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"nope"}`, `"code":-32601`},
		{"not JSON", `{`, `"id":null,"error":{"code":-32700`},
		{"not a request", `[]`, `"code":-32600`},
	}
	for _, test := range tests {
		if got := speak(t, test.line); len(got) != 1 || !strings.Contains(got[0], test.want) {
			t.Errorf("%s: %s", test.name, got)
		}
	}
}

func TestServe_staysQuietForNotificationsAndReplies(t *testing.T) {
	got := speak(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, "", `{"jsonrpc":"2.0","id":1,"result":{}}`)
	if len(got) != 1 || got[0] != "" {
		t.Errorf("got %q", got)
	}
}
