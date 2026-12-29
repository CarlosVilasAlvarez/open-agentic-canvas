// Package mcp serves the operations as MCP tools over standard input and output: JSON-RPC 2.0,
// one message per line.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	httpapi "github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/http"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
)

// versions are the protocol versions spoken here, newest first.
var versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// The JSON-RPC error codes.
const (
	parseError     = -32700
	invalidRequest = -32600
	noMethod       = -32601
	invalidParams  = -32602
)

const largestMessage = 33 << 20

const instructions = `This server designs screens, pages and prototypes as files in the project's design/ folder.
1. Call status to see what there is, and guide once to learn how to work here.
2. Read guide with topic format before writing a board: it is HTML with a few additions.
3. Learn what exists with outline, read and find; change it with edit. Everything can be undone.
4. Look at your work with screenshot, run check, then show it to the person watching.`

// Server answers one client.
type Server struct {
	Registry *operations.Registry
	Version  string
	// Call does an operation and returns its text and pictures.
	Call func(ctx context.Context, operation string, input json.RawMessage) (httpapi.Answer, error)
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

// Serve reads messages until the input or the context ends.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, largestMessage)
	encoder := json.NewEncoder(out)
	for ctx.Err() == nil && lines.Scan() {
		reply, ok := s.handle(ctx, bytes.TrimSpace(lines.Bytes()))
		if !ok {
			continue
		}
		if err := encoder.Encode(reply); err != nil {
			return fmt.Errorf("answer: %w", err)
		}
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("read a message: %w", err)
	}
	return nil
}

// handle answers one line. Blank lines, notifications and replies to us get no answer.
func (s *Server) handle(ctx context.Context, line []byte) (response, bool) {
	if len(line) == 0 {
		return response{}, false
	}
	reply := response{JSONRPC: "2.0", ID: json.RawMessage("null")}
	var message request
	if err := json.Unmarshal(line, &message); err != nil {
		code := invalidRequest
		if !json.Valid(line) {
			code = parseError
		}
		reply.Error = &rpcError{code, "not a JSON-RPC message"}
		return reply, true
	}
	if message.ID == nil || message.Method == "" {
		return response{}, false
	}
	reply.ID = message.ID
	result, err := s.dispatch(ctx, message)
	if err != nil {
		reply.Error = err
		return reply, true
	}
	reply.Result = result
	return reply, true
}

func (s *Server) dispatch(ctx context.Context, message request) (any, *rpcError) {
	switch message.Method {
	case "initialize":
		return s.initialize(message.Params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools()}, nil
	case "tools/call":
		return s.call(ctx, message.Params)
	}
	return nil, &rpcError{noMethod, "there is no method " + message.Method}
}

// initialize speaks the client's version when it can, else the newest.
func (s *Server) initialize(params json.RawMessage) any {
	var asked struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	// Without a readable version the newest is offered and the client decides.
	_ = json.Unmarshal(params, &asked)
	version := versions[0]
	if slices.Contains(versions, asked.ProtocolVersion) {
		version = asked.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "oac", "version": s.Version},
		"instructions":    instructions,
	}
}

type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations map[string]bool `json:"annotations"`
}

func (s *Server) tools() []tool {
	list := []tool{}
	for _, o := range s.Registry.All() {
		description := o.Summary
		if o.Details != "" {
			description += ". " + o.Details
		}
		list = append(list, tool{
			Name: o.Name, Description: description, InputSchema: o.Schema(),
			Annotations: map[string]bool{"readOnlyHint": !o.Writes},
		})
	}
	return list
}

type content struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     []byte `json:"data,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
}

type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

func (s *Server) call(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var asked struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &asked); err != nil {
		return nil, &rpcError{invalidParams, "send name and arguments"}
	}
	if _, ok := s.Registry.Get(asked.Name); !ok {
		return nil, &rpcError{invalidParams, "there is no tool " + asked.Name}
	}
	if len(asked.Arguments) == 0 {
		asked.Arguments = json.RawMessage("{}")
	}
	answer, err := s.Call(ctx, asked.Name, asked.Arguments)
	if err != nil {
		return toolResult{Content: []content{{Type: "text", Text: explain(err)}}, IsError: true}, nil
	}
	result := toolResult{Content: []content{{Type: "text", Text: answer.Text}}}
	for _, p := range answer.Pictures {
		result.Content = append(result.Content, content{Type: "image", Data: p.Data, MIMEType: p.MIME})
	}
	return result, nil
}

// explain writes an error as the text of a tool result, so the agent can act on it.
func explain(err error) string {
	var f *fault.Error
	if !errors.As(err, &f) {
		return "internal: " + err.Error()
	}
	text := f.Code + ": " + f.Message
	if f.Fix != "" {
		text += "\nfix: " + f.Fix
	}
	return text
}
