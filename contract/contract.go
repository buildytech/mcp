// Package contract is the BuildY site MCP contract (tools.json): the tools a managed site serves at
// /mcp, the token scopes and the token presets. It is the one source of truth; hosts read the
// presets from here, sites register their handlers against it (package
// github.com/buildytech/mcp/go).
package contract

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

//go:embed tools.json
var raw []byte

// JSON is the contract file as committed (tools.json).
func JSON() []byte { return slices.Clone(raw) }

// Contract is tools.json.
type Contract struct {
	Version string   `json:"version"`
	Server  Server   `json:"server"`
	Scopes  []Scope  `json:"scopes"`
	Presets []Preset `json:"presets"`
	Tools   []Tool   `json:"tools"`
}

// Server is what the initialize answer and the transport use.
type Server struct {
	Name             string   `json:"name"`
	Path             string   `json:"path"`
	ProtocolVersions []string `json:"protocolVersions"`
	MaxBodyBytes     int      `json:"maxBodyBytes"`
	Instructions     string   `json:"instructions"`
}

// Scope is one token scope.
type Scope struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Preset is a named scope set a host offers when it issues a token.
type Preset struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Default     bool     `json:"default"`
	Scopes      []string `json:"scopes"`
}

// Tool is one MCP tool. Scope "" = any valid token.
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Task        string          `json:"task"`
	Description string          `json:"description"`
	Scope       string          `json:"scope"`
	Recommended bool            `json:"recommended"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// RecommendedID is the id of the default preset.
const RecommendedID = "recommended"

var (
	once   sync.Once
	loaded *Contract
	err    error
)

// Load parses and checks the embedded contract (once).
func Load() (*Contract, error) {
	once.Do(func() { loaded, err = Parse(raw) })
	return loaded, err
}

// Must is Load that panics on a broken contract (the tests of this module keep it valid).
func Must() *Contract {
	c, err := Load()
	if err != nil {
		panic("buildy mcp contract: " + err.Error())
	}
	return c
}

// Parse reads a contract and checks it (see Check).
func Parse(b []byte) (*Contract, error) {
	var c Contract
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if err := c.Check(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Grants reports whether a set of scopes grants scope: "" is granted to any token, and a :write
// scope grants the :read scope of the same resource.
func Grants(scopes []string, scope string) bool {
	if scope == "" || slices.Contains(scopes, scope) {
		return true
	}
	if res, ok := strings.CutSuffix(scope, ":read"); ok {
		return slices.Contains(scopes, res+":write")
	}
	return false
}

// ScopeNames are the scope names in contract order.
func (c *Contract) ScopeNames() []string {
	out := make([]string, 0, len(c.Scopes))
	for _, s := range c.Scopes {
		out = append(out, s.Name)
	}
	return out
}

// Preset finds a preset by id.
func (c *Contract) Preset(id string) (Preset, bool) {
	i := slices.IndexFunc(c.Presets, func(p Preset) bool { return p.ID == id })
	if i < 0 {
		return Preset{}, false
	}
	return c.Presets[i], true
}

// Default is the default preset (the recommended one).
func (c *Contract) Default() Preset {
	for _, p := range c.Presets {
		if p.Default {
			return p
		}
	}
	return Preset{}
}

// Tool finds a tool by name.
func (c *Contract) Tool(name string) (Tool, bool) {
	i := slices.IndexFunc(c.Tools, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return c.Tools[i], true
}

// ToolsFor are the tools a token with these scopes sees in tools/list, in contract order.
func (c *Contract) ToolsFor(scopes []string) []Tool {
	var out []Tool
	for _, t := range c.Tools {
		if Grants(scopes, t.Scope) {
			out = append(out, t)
		}
	}
	return out
}

// Check validates what JSON Schema cannot: unique names, known scopes, one default preset with id
// "recommended", no preset with tokens:write, and every tool's recommended flag equal to what the
// recommended preset grants.
func (c *Contract) Check() error {
	var errs []error
	if c.Version == "" || c.Server.Name == "" || c.Server.Path != "/mcp" || len(c.Server.ProtocolVersions) == 0 || c.Server.MaxBodyBytes <= 0 {
		errs = append(errs, errors.New("version and server (name, path /mcp, protocolVersions, maxBodyBytes) are required"))
	}
	known := map[string]bool{}
	for _, s := range c.Scopes {
		if known[s.Name] {
			errs = append(errs, fmt.Errorf("scope %s twice", s.Name))
		}
		known[s.Name] = true
	}
	defaults := 0
	ids := map[string]bool{}
	for _, p := range c.Presets {
		if ids[p.ID] {
			errs = append(errs, fmt.Errorf("preset %s twice", p.ID))
		}
		ids[p.ID] = true
		if p.Default {
			defaults++
			if p.ID != RecommendedID {
				errs = append(errs, fmt.Errorf("the default preset must be %q, not %q", RecommendedID, p.ID))
			}
		}
		for _, s := range p.Scopes {
			if !known[s] {
				errs = append(errs, fmt.Errorf("preset %s: unknown scope %s", p.ID, s))
			}
			if s == "tokens:write" {
				errs = append(errs, fmt.Errorf("preset %s: tokens:write is never part of a preset", p.ID))
			}
		}
	}
	if defaults != 1 {
		errs = append(errs, fmt.Errorf("exactly one default preset, found %d", defaults))
	}
	rec, _ := c.Preset(RecommendedID)
	names := map[string]bool{}
	for _, t := range c.Tools {
		if names[t.Name] {
			errs = append(errs, fmt.Errorf("tool %s twice", t.Name))
		}
		names[t.Name] = true
		if t.Scope != "" && !known[t.Scope] {
			errs = append(errs, fmt.Errorf("tool %s: unknown scope %s", t.Name, t.Scope))
		}
		if want := Grants(rec.Scopes, t.Scope); t.Recommended != want {
			errs = append(errs, fmt.Errorf("tool %s: recommended is %v but the recommended preset grants it: %v", t.Name, t.Recommended, want))
		}
		var schema map[string]any
		if json.Unmarshal(t.InputSchema, &schema) != nil || schema["type"] != "object" {
			errs = append(errs, fmt.Errorf("tool %s: inputSchema must be a JSON Schema object with type object", t.Name))
		}
	}
	return errors.Join(errs...)
}
