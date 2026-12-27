// Package mcp implements a Model Context Protocol server over JSON-RPC 2.0 so
// other agents can inspect and plan the Eisenhower Matrix tasks. It has no
// external dependencies and talks to the same SQLite repository as the UI.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/riversoong/matrix/internal/store"
	"github.com/riversoong/matrix/internal/version"
)

// errCancelled is the MCP JSON-RPC error code for a cancelled request.
const errCancelled = -32800

const (
	serverName    = "eisenhower-matrix"
	serverVersion = version.Version
)

// Supported MCP protocol versions, newest first.
var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Server serves MCP requests backed by a task repository.
type Server struct {
	repo store.Repository
}

// New creates a server over repo.
func New(repo store.Repository) *Server { return &Server{repo: repo} }

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is a JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Tool describes one MCP tool in tools/list.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// Content is one text item of a tools/call result.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallResult is the payload returned by tools/call.
type CallResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

func textResult(v any) CallResult {
	return CallResult{Content: []Content{{Type: "text", Text: prettyJSON(v)}}}
}

func errorResult(err error) CallResult {
	return CallResult{Content: []Content{{Type: "text", Text: err.Error()}}, IsError: true}
}

func prettyJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// Handle processes one JSON-RPC message or a batch array, returning the
// responses (notifications produce none).
func (s *Server) Handle(raw []byte) []*Response {
	return s.HandleContext(context.Background(), raw)
}

// HandleContext is Handle with a request context, so client disconnects or
// cancellation stop tool work early.
func (s *Server) HandleContext(ctx context.Context, raw []byte) []*Response {
	trimmed := []byte(strings.TrimSpace(string(raw)))
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			return []*Response{fail(json.RawMessage("null"), -32700, "parse error: "+err.Error())}
		}
		if len(batch) == 0 {
			return []*Response{fail(json.RawMessage("null"), -32600, "invalid request: empty batch")}
		}
		var out []*Response
		for _, item := range batch {
			if resp := s.HandleMessageContext(ctx, item); resp != nil {
				out = append(out, resp)
			}
		}
		return out
	}
	if resp := s.HandleMessageContext(ctx, trimmed); resp != nil {
		return []*Response{resp}
	}
	return nil
}

// HandleMessage processes one JSON-RPC message and returns its response, or nil
// for a notification (which has no id and must not be answered).
func (s *Server) HandleMessage(raw []byte) *Response {
	return s.HandleMessageContext(context.Background(), raw)
}

// HandleMessageContext is HandleMessage with a request context.
func (s *Server) HandleMessageContext(ctx context.Context, raw []byte) *Response {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return fail(json.RawMessage("null"), -32700, "parse error: "+err.Error())
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return fail(req.ID, -32600, "invalid request")
	}
	if len(req.ID) == 0 {
		s.dispatch(ctx, req.Method, req.Params)
		return nil
	}

	result, rpcErr := s.call(ctx, req.Method, req.Params)
	if rpcErr != nil {
		return &Response{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
	}
	return &Response{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func fail(id json.RawMessage, code int, msg string) *Response {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &Response{JSONRPC: "2.0", ID: id, Error: &RPCError{Code: code, Message: msg}}
}

func (s *Server) call(ctx context.Context, method string, params json.RawMessage) (any, *RPCError) {
	if err := ctx.Err(); err != nil {
		return nil, &RPCError{Code: errCancelled, Message: "request cancelled"}
	}
	switch method {
	case "initialize":
		version := protocolVersions[0] // prefer the newest supported version
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		for _, supported := range protocolVersions {
			if p.ProtocolVersion == supported {
				version = supported
				break
			}
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.Tools()}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &RPCError{Code: -32602, Message: "invalid params: " + err.Error()}
		}
		res := s.callTool(ctx, p.Name, p.Arguments)
		if err := ctx.Err(); err != nil {
			return nil, &RPCError{Code: errCancelled, Message: "request cancelled"}
		}
		return res, nil
	default:
		return nil, &RPCError{Code: -32601, Message: "method not found: " + method}
	}
}

// dispatch handles notifications, which produce no response.
func (s *Server) dispatch(ctx context.Context, method string, params json.RawMessage) {
	// notifications/initialized, notifications/cancelled and unknown
	// notifications are acknowledged by silence, per the MCP specification.
}
