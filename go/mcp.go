// Package mcp is the site side of the BuildY MCP contract for Go sites: the stateless streamable
// HTTP transport of /mcp (every POST is one JSON-RPC message or a batch, answered as
// application/json; no server-sent stream, so GET and DELETE are 405), the scope check and the
// tool list from the contract (github.com/buildytech/mcp/contract). A site brings its token check
// and one Handler per contract tool; New refuses a missing or an unknown handler.
//
// Import it as mcp "github.com/buildytech/mcp/go".
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/buildytech/mcp/contract"
)

// Path is the endpoint on the site origin.
const Path = "/mcp"

// Token is a site's authenticated API token.
type Token interface {
	// Can reports whether the token grants scope (a :write scope grants the matching :read).
	Can(scope string) bool
}

// Handler runs one tool. A result that is not a JSON object is wrapped as {"data": result} in
// structuredContent. Return a *ToolError for a refusal the agent should read, ErrNotFound for a
// missing record; any other error goes through Config.Errors.
type Handler func(ctx context.Context, tok Token, args Args) (any, error)

// ErrNotFound answers the contract's not_found tool error.
var ErrNotFound = errors.New("not found")

// ToolError is a refusal with a body for structuredContent and a short message for the text.
type ToolError struct {
	Body    any
	Message string
}

func (e *ToolError) Error() string { return e.Message }

// Problem is the error body every BuildY site answers ({error, message, scope?}).
type Problem struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Scope   string `json:"scope,omitempty"`
}

// Config is a site's MCP server.
type Config struct {
	// Title and Version go to serverInfo (the site's name and version).
	Title, Version string
	// Handlers has one entry per contract tool.
	Handlers map[string]Handler
	// Errors maps a site's own error to a *ToolError or ErrNotFound (nil or any other answer: the
	// generic error). It sees only errors that are neither already.
	Errors func(err error) error
	// Contract overrides the embedded contract (tests).
	Contract *contract.Contract
}

// Server answers /mcp for one site.
type Server struct {
	cfg      Config
	contract *contract.Contract
}

// New checks that the handlers cover the contract exactly.
func New(cfg Config) (*Server, error) {
	c := cfg.Contract
	if c == nil {
		var err error
		if c, err = contract.Load(); err != nil {
			return nil, err
		}
	}
	var errs []error
	for _, t := range c.Tools {
		if cfg.Handlers[t.Name] == nil {
			errs = append(errs, fmt.Errorf("no handler for the contract tool %s", t.Name))
		}
	}
	for name := range cfg.Handlers {
		if _, ok := c.Tool(name); !ok {
			errs = append(errs, fmt.Errorf("handler %s is not in the contract (add it to contract/tools.json first)", name))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, contract: c}, nil
}

// Contract is the contract the server serves.
func (s *Server) Contract() *contract.Contract { return s.contract }

// Reply is what to answer: the status and a JSON body (nil body: 202 with no content).
type Reply struct {
	Status int
	Body   []byte
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// listed is a tool as tools/list shows it.
type listed struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

func jsonReply(status int, v any) Reply {
	b, _ := json.Marshal(v)
	return Reply{Status: status, Body: b}
}

// Serve answers one POST body for an authenticated token (the site checks the token and the
// origin first: see SameOrigin, Unauthorized).
func (s *Server) Serve(ctx context.Context, tok Token, body io.Reader) Reply {
	max := s.contract.Server.MaxBodyBytes
	raw, err := io.ReadAll(io.LimitReader(body, int64(max)+1))
	if err != nil || len(raw) > max {
		return jsonReply(http.StatusRequestEntityTooLarge, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "the request is too large"}})
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(raw, &batch); err != nil || len(batch) == 0 {
			return jsonReply(http.StatusOK, parseError())
		}
		var out []rpcResponse
		for _, req := range batch {
			if resp, ok := s.handle(ctx, tok, req); ok {
				out = append(out, resp)
			}
		}
		if len(out) == 0 {
			return Reply{Status: http.StatusAccepted}
		}
		return jsonReply(http.StatusOK, out)
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return jsonReply(http.StatusOK, parseError())
	}
	resp, ok := s.handle(ctx, tok, req)
	if !ok {
		return Reply{Status: http.StatusAccepted}
	}
	return jsonReply(http.StatusOK, resp)
}

func parseError() rpcResponse {
	return rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}}
}

// handle answers one message (false = a notification or a response: nothing to send).
func (s *Server) handle(ctx context.Context, tok Token, req rpcRequest) (rpcResponse, bool) {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return rpcResponse{}, false
	}
	out := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if req.JSONRPC != "2.0" || req.Method == "" {
		out.Error = &rpcError{Code: -32600, Message: "invalid request"}
		return out, true
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		versions := s.contract.Server.ProtocolVersions
		v := versions[0]
		if slices.Contains(versions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		out.Result = map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": s.contract.Server.Name, "title": s.cfg.Title, "version": s.cfg.Version},
			"instructions":    s.contract.Server.Instructions,
		}
	case "ping":
		out.Result = map[string]any{}
	case "tools/list":
		list := []listed{}
		for _, t := range s.contract.Tools {
			if t.Scope == "" || tok.Can(t.Scope) {
				list = append(list, listed{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: t.InputSchema})
			}
		}
		out.Result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			out.Error = &rpcError{Code: -32602, Message: "invalid params"}
			return out, true
		}
		t, ok := s.contract.Tool(p.Name)
		if !ok {
			out.Error = &rpcError{Code: -32602, Message: "unknown tool " + p.Name}
			return out, true
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		out.Result = s.call(ctx, tok, t, p.Arguments)
	default:
		out.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return out, true
}

func toolError(v any, msg string) map[string]any {
	raw, _ := json.Marshal(v)
	return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": msg + "\n" + string(raw)}}, "structuredContent": v}
}

// Forbidden is the tool error of a token without the tool's scope.
func Forbidden(scope string) Problem {
	return Problem{Error: "forbidden", Message: "the token lacks the scope " + scope, Scope: scope}
}

// call runs a tool: its result as structured content and JSON text, or a tool error.
func (s *Server) call(ctx context.Context, tok Token, t contract.Tool, args map[string]any) map[string]any {
	if t.Scope != "" && !tok.Can(t.Scope) {
		return toolError(Forbidden(t.Scope), "forbidden")
	}
	v, err := s.cfg.Handlers[t.Name](ctx, tok, Args(args))
	if err != nil {
		var te *ToolError
		if !errors.Is(err, ErrNotFound) && !errors.As(err, &te) && s.cfg.Errors != nil {
			if mapped := s.cfg.Errors(err); mapped != nil {
				err = mapped
			}
		}
		switch {
		case errors.Is(err, ErrNotFound):
			return toolError(Problem{Error: "not_found", Message: "no such record (or the token cannot see it)"}, "not found")
		case errors.As(err, &te):
			return toolError(te.Body, te.Message)
		}
		return toolError(Problem{Error: "error", Message: "the site could not do it"}, "error")
	}
	raw, _ := json.Marshal(v)
	var structured any
	_ = json.Unmarshal(raw, &structured)
	if _, ok := structured.(map[string]any); !ok {
		structured = map[string]any{"data": structured}
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(raw)}}, "structuredContent": structured}
}

// SameOrigin rejects a browser page of another origin (DNS rebinding): an Origin header, when
// sent, must be this host. origin is the Origin header, host the request's Host.
func SameOrigin(origin, host string) bool {
	if origin == "" || origin == "null" {
		return origin == ""
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, host)
}

// CrossOrigin is the 403 body of a refused cross-origin request.
var CrossOrigin = Problem{Error: "forbidden", Message: "cross-origin requests to /mcp are refused"}

// NotAllowed is the 405 body for GET and DELETE (answer it with Allow: POST).
var NotAllowed = Problem{Error: "method_not_allowed", Message: "POST JSON-RPC messages to /mcp (no server-sent stream)"}

// Args are a tool call's arguments.
type Args map[string]any

// Str is a trimmed string argument ("" when missing or not a string).
func (a Args) Str(k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

// Int is an integer argument (0 when missing).
func (a Args) Int(k string) int {
	f, _ := a[k].(float64)
	return int(f)
}

// Obj is an object argument (nil when missing).
func (a Args) Obj(k string) map[string]any {
	m, _ := a[k].(map[string]any)
	return m
}
