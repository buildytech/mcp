package macros

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestRemoteReadAndFill(t *testing.T) {
	var mu sync.Mutex
	var updates []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			w.WriteHeader(401)
			return
		}
		var req struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var sc any
		switch req.Params.Name {
		case "list_entries":
			sc = map[string]any{"data": []any{map[string]any{"id": "E1"}, map[string]any{"id": "E2"}}, "page": 1, "per_page": 100, "total": 2}
		case "get_entry":
			if req.Params.Arguments["id"] == "E1" {
				sc = map[string]any{"id": "E1", "kind": "page", "title": "Terms", "version": 3, "content": "Mail [[MAIL]] and [[GAP]]",
					"metadata": map[string]any{"action_href": map[string]any{"value": "[[LINK]]"}}}
			} else {
				sc = map[string]any{"id": "E2", "kind": "post", "title": "Plain", "version": 1, "content": "nothing"}
			}
		case "get_settings":
			sc = map[string]any{"description": "Site of [[MAIL]]"}
		case "get_dictionary":
			sc = map[string]any{"locale": "en", "messages": map[string]any{"nav.x": "[[MAIL]]"}}
		case "update_entry", "update_settings":
			mu.Lock()
			updates = append(updates, map[string]any{"tool": req.Params.Name, "args": req.Params.Arguments})
			mu.Unlock()
			sc = map[string]any{"ok": true}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{"structuredContent": sc}})
	}))
	defer srv.Close()
	c := &HTTPCaller{URL: srv.URL, Token: "secret-token"}
	ctx := context.Background()
	fields, err := ReadRemote(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	pl := RemotePlaces(fields)
	if len(pl) != 5 {
		t.Fatalf("places %d: %+v", len(pl), pl)
	}
	vals := map[string]string{"MAIL": "a@b.example", "LINK": "/contact"}
	changes, err := FillRemote(ctx, c, fields, Options{Values: vals}, true)
	if err != nil || len(updates) != 0 || len(changes) != 4 {
		t.Fatalf("dry run: %v %d %d", err, len(updates), len(changes))
	}
	if _, err := FillRemote(ctx, c, fields, Options{Values: vals}, false); err != nil {
		t.Fatal(err)
	}
	if len(updates) != 2 {
		t.Fatalf("updates %+v", updates)
	}
	e := updates[0]["args"].(map[string]any)
	entry := e["entry"].(map[string]any)
	if e["id"] != "E1" || e["version"] != float64(3) || entry["content"] != "Mail a@b.example and [[GAP]]" ||
		entry["metadata"].(map[string]any)["action_href"].(map[string]any)["value"] != "/contact" || entry["title"] != nil {
		t.Fatalf("%+v", e)
	}
	if updates[1]["tool"] != "update_settings" {
		t.Fatalf("%+v", updates[1])
	}
	bad := &HTTPCaller{URL: srv.URL, Token: "wrong"}
	if _, err := bad.Call(ctx, "get_settings", nil); err == nil || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("err %v", err)
	}
}
