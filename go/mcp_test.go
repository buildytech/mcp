package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/buildytech/mcp/contract"
)

var errSite = errors.New("site: no row")

type scopes []string

func (s scopes) Can(scope string) bool { return contract.Grants(s, scope) }

func server(t *testing.T) *Server {
	t.Helper()
	h := map[string]Handler{}
	for _, tool := range contract.Must().Tools {
		h[tool.Name] = func(_ context.Context, _ Token, a Args) (any, error) {
			switch a.Str("id") {
			case "missing":
				return nil, ErrNotFound
			case "refused":
				return nil, &ToolError{Body: Problem{Error: "invalid", Message: "bad"}, Message: "bad"}
			case "boom":
				return nil, errors.New("db down")
			case "mapped":
				return nil, errSite
			case "list":
				return []int{1, 2}, nil
			}
			return map[string]any{"ok": true, "id": a.Str("id")}, nil
		}
	}
	s, err := New(Config{Title: "Demo", Version: "1", Handlers: h, Errors: func(err error) error {
		if errors.Is(err, errSite) {
			return ErrNotFound
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func post(t *testing.T, s *Server, tok Token, body string) (int, map[string]any) {
	t.Helper()
	r := s.Serve(context.Background(), tok, strings.NewReader(body))
	if r.Body == nil {
		return r.Status, nil
	}
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("%s: %v", r.Body, err)
	}
	return r.Status, m
}

func TestNewChecksTheHandlers(t *testing.T) {
	if _, err := New(Config{Handlers: map[string]Handler{}}); err == nil || !strings.Contains(err.Error(), "no handler for the contract tool manifest") {
		t.Fatalf("missing handlers: %v", err)
	}
	h := map[string]Handler{"not_in_contract": func(context.Context, Token, Args) (any, error) { return nil, nil }}
	for _, tool := range contract.Must().Tools {
		h[tool.Name] = h["not_in_contract"]
	}
	if _, err := New(Config{Handlers: h}); err == nil || !strings.Contains(err.Error(), "not_in_contract") {
		t.Fatalf("extra handler: %v", err)
	}
}

func TestToolsListFollowsTheScopes(t *testing.T) {
	s := server(t)
	c := contract.Must()
	rec := c.Default().Scopes
	_, m := post(t, s, scopes(rec), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := m["result"].(map[string]any)["tools"].([]any)
	var want []string
	for _, tool := range c.Tools {
		if tool.Recommended {
			want = append(want, tool.Name)
		}
	}
	if len(tools) != len(want) {
		t.Fatalf("recommended token sees %d tools, want %d", len(tools), len(want))
	}
	for i, tool := range tools {
		tm := tool.(map[string]any)
		if tm["name"] != want[i] || tm["inputSchema"] == nil || tm["scope"] != nil || tm["recommended"] != nil {
			t.Fatalf("tool %d: %v", i, tm)
		}
	}
	editor, _ := c.Preset("editor")
	_, m = post(t, s, scopes(editor.Scopes), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if n := len(m["result"].(map[string]any)["tools"].([]any)); n != len(c.Tools) {
		t.Fatalf("editor sees %d of %d", n, len(c.Tools))
	}
}

func TestToolCalls(t *testing.T) {
	s := server(t)
	tok := scopes{"entries:read"}
	call := func(name, id string) map[string]any {
		_, m := post(t, s, tok, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"`+name+`","arguments":{"id":"`+id+`"}}}`)
		return m["result"].(map[string]any)
	}
	if r := call("get_entry", "a"); r["isError"] != nil || r["structuredContent"].(map[string]any)["id"] != "a" {
		t.Fatalf("ok call: %v", r)
	}
	if r := call("create_entry", "a"); r["isError"] != true || r["structuredContent"].(map[string]any)["scope"] != "entries:write" {
		t.Fatalf("forbidden: %v", r)
	}
	if r := call("get_entry", "missing"); r["structuredContent"].(map[string]any)["error"] != "not_found" {
		t.Fatalf("not found: %v", r)
	}
	if r := call("get_entry", "refused"); r["structuredContent"].(map[string]any)["error"] != "invalid" {
		t.Fatalf("refused: %v", r)
	}
	if r := call("get_entry", "boom"); r["structuredContent"].(map[string]any)["error"] != "error" {
		t.Fatalf("error: %v", r)
	}
	if r := call("get_entry", "mapped"); r["structuredContent"].(map[string]any)["error"] != "not_found" {
		t.Fatalf("mapped: %v", r)
	}
	if r := call("get_entry", "list"); r["structuredContent"].(map[string]any)["data"] == nil {
		t.Fatalf("wrapped: %v", r)
	}
	_, m := post(t, s, tok, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"nope"}}`)
	if m["error"].(map[string]any)["code"] != float64(-32602) {
		t.Fatalf("unknown tool: %v", m)
	}
}

func TestProtocol(t *testing.T) {
	s := server(t)
	tok := scopes{}
	_, m := post(t, s, tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	res := m["result"].(map[string]any)
	if res["protocolVersion"] != "2025-03-26" || res["serverInfo"].(map[string]any)["name"] != "buildy-site" || res["instructions"] == "" {
		t.Fatalf("initialize: %v", res)
	}
	_, m = post(t, s, tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if m["result"].(map[string]any)["protocolVersion"] != contract.Must().Server.ProtocolVersions[0] {
		t.Fatalf("unknown version: %v", m)
	}
	if st, m := post(t, s, tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); st != http.StatusAccepted || m != nil {
		t.Fatalf("notification: %d %v", st, m)
	}
	if _, m := post(t, s, tok, `{nope`); m["error"].(map[string]any)["code"] != float64(-32700) {
		t.Fatalf("parse error: %v", m)
	}
	if _, m := post(t, s, tok, `{"jsonrpc":"1.0","id":1,"method":"ping"}`); m["error"].(map[string]any)["code"] != float64(-32600) {
		t.Fatalf("invalid: %v", m)
	}
	if _, m := post(t, s, tok, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`); m["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatalf("unknown method: %v", m)
	}
	r := s.Serve(context.Background(), tok, strings.NewReader(`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"x"},{"jsonrpc":"2.0","id":2,"method":"ping"}]`))
	var batch []map[string]any
	if err := json.Unmarshal(r.Body, &batch); err != nil || len(batch) != 2 {
		t.Fatalf("batch: %s", r.Body)
	}
	big := strings.Repeat(" ", contract.Must().Server.MaxBodyBytes+1)
	if r := s.Serve(context.Background(), tok, strings.NewReader(big)); r.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large: %d", r.Status)
	}
}

func TestSameOrigin(t *testing.T) {
	for _, tc := range []struct {
		origin, host string
		want         bool
	}{
		{"", "a.example", true},
		{"null", "a.example", false},
		{"https://a.example", "a.example", true},
		{"https://evil.example", "a.example", false},
	} {
		if got := SameOrigin(tc.origin, tc.host); got != tc.want {
			t.Errorf("SameOrigin(%q, %q) = %v", tc.origin, tc.host, got)
		}
	}
}
