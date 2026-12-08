package macros

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Caller runs one tool of a site's MCP server and returns its structuredContent. A tool refusal
// (isError) must come back as an error that carries the site's message.
type Caller interface {
	Call(ctx context.Context, tool string, args map[string]any) (map[string]any, error)
}

// HTTPCaller talks to /mcp of a BuildY managed site over streamable HTTP (stateless JSON-RPC).
// The token is sent as a bearer header and is never part of an error message.
type HTTPCaller struct {
	// URL is the full endpoint, e.g. https://example.org/mcp.
	URL    string
	Token  string
	Client *http.Client
	id     int
}

// Call implements Caller.
func (h *HTTPCaller) Call(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	h.id++
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": h.id, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+h.Token)
	c := h.Client
	if c == nil {
		c = &http.Client{Timeout: 60 * time.Second}
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, redact(err, h.Token)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, redact(err, h.Token)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", tool, res.StatusCode)
	}
	var rpc struct {
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &rpc); err != nil {
		return nil, fmt.Errorf("%s: not a JSON-RPC answer", tool)
	}
	if rpc.Error != nil {
		return nil, fmt.Errorf("%s: JSON-RPC error %d: %s", tool, rpc.Error.Code, rpc.Error.Message)
	}
	if rpc.Result.IsError {
		code, _ := rpc.Result.StructuredContent["error"].(string)
		msg, _ := rpc.Result.StructuredContent["message"].(string)
		scope, _ := rpc.Result.StructuredContent["scope"].(string)
		if scope != "" {
			msg += " (scope " + scope + ")"
		}
		return nil, fmt.Errorf("%s: %s: %s", tool, code, msg)
	}
	return rpc.Result.StructuredContent, nil
}

func redact(err error, token string) error {
	if token == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), token, "***"))
}

// A Field is one text of a remote site that can hold a macro.
type Field struct {
	// Area is entries, settings or dictionary.
	Area string `json:"area"`
	// ID is the entry id (empty for settings and dictionary); Title and Kind describe it.
	ID    string `json:"id,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Title string `json:"title,omitempty"`
	// Name is the field: title, excerpt, content, metadata.<key>, description, or a dictionary key.
	Name string `json:"field"`
	Text string `json:"-"`
	// Version of the entry when it was read.
	Version int64 `json:"-"`
	// ReadOnly fields (the dictionary) can be listed but not filled through MCP.
	ReadOnly bool `json:"read_only,omitempty"`
}

// Where is the label used in reports.
func (f Field) Where() string {
	switch f.Area {
	case "entries":
		return fmt.Sprintf("entry %s %s", f.ID, f.Name)
	case "settings":
		return "settings " + f.Name
	}
	return f.Area + " " + f.Name
}

// ReadRemote reads the texts of a site through its MCP tools: every entry (drafts too when the
// token may read them), the site settings and the dictionary. It writes nothing.
func ReadRemote(ctx context.Context, c Caller) ([]Field, error) {
	var out []Field
	for page := 1; ; page++ {
		list, err := c.Call(ctx, "list_entries", map[string]any{"page": page, "per_page": 100})
		if err != nil {
			return nil, err
		}
		data, _ := list["data"].([]any)
		for _, d := range data {
			row, _ := d.(map[string]any)
			id, _ := row["id"].(string)
			if id == "" {
				continue
			}
			e, err := c.Call(ctx, "get_entry", map[string]any{"id": id})
			if err != nil {
				return nil, err
			}
			out = append(out, entryFields(id, e)...)
		}
		total, _ := list["total"].(float64)
		per, _ := list["per_page"].(float64)
		if per == 0 {
			per = 100
		}
		if len(data) == 0 || float64(page)*per >= total {
			break
		}
	}
	if s, err := c.Call(ctx, "get_settings", map[string]any{}); err == nil {
		if d, ok := s["description"].(string); ok {
			out = append(out, Field{Area: "settings", Name: "description", Text: d})
		}
	}
	if d, err := c.Call(ctx, "get_dictionary", map[string]any{}); err == nil {
		msgs, _ := d["messages"].(map[string]any)
		keys := make([]string, 0, len(msgs))
		for k := range msgs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if s, ok := msgs[k].(string); ok {
				out = append(out, Field{Area: "dictionary", Name: k, Text: s, ReadOnly: true})
			}
		}
	}
	return out, nil
}

func entryFields(id string, e map[string]any) []Field {
	kind, _ := e["kind"].(string)
	title, _ := e["title"].(string)
	ver, _ := e["version"].(float64)
	mk := func(name, text string) Field {
		return Field{Area: "entries", ID: id, Kind: kind, Title: title, Name: name, Text: text, Version: int64(ver)}
	}
	var out []Field
	for _, n := range []string{"title", "excerpt", "content"} {
		if s, ok := e[n].(string); ok {
			out = append(out, mk(n, s))
		}
	}
	if md, ok := e["metadata"].(map[string]any); ok {
		keys := make([]string, 0, len(md))
		for k := range md {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			switch v := md[k].(type) {
			case string:
				out = append(out, mk("metadata."+k, v))
			case map[string]any:
				if s, ok := v["value"].(string); ok {
					out = append(out, mk("metadata."+k, s))
				}
			}
		}
	}
	return out
}

// RemotePlaces returns the macros found in fields, for Summarize.
func RemotePlaces(fields []Field) []Place {
	var out []Place
	for _, f := range fields {
		if !strings.Contains(f.Text, "[[") {
			continue
		}
		for _, o := range Scan(f.Text) {
			out = append(out, Place{Where: f.Where(), Occ: o})
		}
	}
	return out
}

// FieldChange is the filled text of one remote field.
type FieldChange struct {
	Field
	Result
}

// FillRemote fills the macros in fields and, unless dry, saves each changed entry with one
// update_entry call (only the changed fields; the entry's version is sent) and the settings with
// update_settings. Dictionary strings are never written (the tool is read only): they come back
// as unfilled in the changes. Saves keep a revision on the site, so a fill can be undone from the
// revision list.
func FillRemote(ctx context.Context, c Caller, fields []Field, o Options, dry bool) ([]FieldChange, error) {
	var changes []FieldChange
	byEntry := map[string]map[string]any{}
	var entryOrder []string
	versions := map[string]int64{}
	settings := map[string]any{}
	for _, f := range fields {
		if !strings.Contains(f.Text, "[[") {
			continue
		}
		r, err := Fill(f.Text, o)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Where(), err)
		}
		changes = append(changes, FieldChange{Field: f, Result: r})
		if !r.Changed || f.ReadOnly {
			continue
		}
		switch f.Area {
		case "entries":
			e, ok := byEntry[f.ID]
			if !ok {
				e = map[string]any{}
				byEntry[f.ID] = e
				entryOrder = append(entryOrder, f.ID)
				versions[f.ID] = f.Version
			}
			if key, ok := strings.CutPrefix(f.Name, "metadata."); ok {
				md, _ := e["metadata"].(map[string]any)
				if md == nil {
					md = map[string]any{}
					e["metadata"] = md
				}
				md[key] = map[string]any{"value": r.Out}
			} else {
				e[f.Name] = r.Out
			}
		case "settings":
			settings[f.Name] = r.Out
		}
	}
	if dry {
		return changes, nil
	}
	for _, id := range entryOrder {
		args := map[string]any{"id": id, "entry": byEntry[id]}
		if v := versions[id]; v > 0 {
			args["version"] = v
		}
		if _, err := c.Call(ctx, "update_entry", args); err != nil {
			return changes, fmt.Errorf("entry %s: %w", id, err)
		}
	}
	if len(settings) > 0 {
		if _, err := c.Call(ctx, "update_settings", map[string]any{"settings": settings}); err != nil {
			return changes, err
		}
	}
	return changes, nil
}
