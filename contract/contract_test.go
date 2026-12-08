package contract

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestTheContractIsValid(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Tools) == 0 || c.Default().ID != RecommendedID {
		t.Fatalf("tools %d, default %q", len(c.Tools), c.Default().ID)
	}
	var rec []string
	for _, tool := range c.Tools {
		if tool.Recommended {
			rec = append(rec, tool.Name)
		}
	}
	var got []string
	for _, tool := range c.ToolsFor(c.Default().Scopes) {
		got = append(got, tool.Name)
	}
	if !slices.Equal(rec, got) {
		t.Fatalf("recommended flags %v, preset grants %v", rec, got)
	}
}

func TestGrants(t *testing.T) {
	for _, tc := range []struct {
		scopes []string
		scope  string
		want   bool
	}{
		{nil, "", true},
		{[]string{"entries:write"}, "entries:read", true},
		{[]string{"entries:read"}, "entries:write", false},
		{[]string{"terms:write"}, "entries:read", false},
		{[]string{"graph:read"}, "graph:read", true},
	} {
		if got := Grants(tc.scopes, tc.scope); got != tc.want {
			t.Errorf("Grants(%v, %q) = %v", tc.scopes, tc.scope, got)
		}
	}
}

func TestCheckRefusesADriftedFlag(t *testing.T) {
	var c Contract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	for i, tool := range c.Tools {
		if tool.Scope == "comments:write" {
			c.Tools[i].Recommended = true
			break
		}
	}
	if c.Check() == nil {
		t.Fatal("a recommended flag the preset does not grant must fail the check")
	}
	c2 := c
	c2.Presets = append(slices.Clone(c.Presets), Preset{ID: "admin", Title: "x", Description: "x", Scopes: []string{"tokens:write"}})
	if c2.Check() == nil {
		t.Fatal("tokens:write in a preset must fail the check")
	}
}
