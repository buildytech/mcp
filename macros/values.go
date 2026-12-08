package macros

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Entry is one macro in a values file.
//
// In JSON it is either a plain string (the value) or an object:
//
//	{"value": "...", "source": "where the value comes from", "needs": "what is missing"}
//
// An entry without a value is a known gap: it is reported as needing an owner and never filled.
type Entry struct {
	Value  string `json:"value,omitempty"`
	Source string `json:"source,omitempty"`
	Needs  string `json:"needs,omitempty"`
	// Type and Group override what InferType and InferGroup would say.
	Type  string `json:"type,omitempty"`
	Group string `json:"group,omitempty"`
	// HasValue tells an empty value that was set from a missing one.
	HasValue bool `json:"-"`
}

// UnmarshalJSON accepts a string or an object.
func (e *Entry) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*e = Entry{Value: s, HasValue: true}
		return nil
	}
	var raw struct {
		Value  *string `json:"value"`
		Source string  `json:"source"`
		Needs  string  `json:"needs"`
		Type   string  `json:"type"`
		Group  string  `json:"group"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*e = Entry{Source: raw.Source, Needs: raw.Needs, Type: raw.Type, Group: raw.Group}
	if raw.Value != nil {
		e.Value, e.HasValue = *raw.Value, true
	}
	return nil
}

// MarshalJSON writes the compact form: a bare string when there is nothing but a value.
func (e Entry) MarshalJSON() ([]byte, error) {
	if e.Source == "" && e.Needs == "" && e.Type == "" && e.Group == "" && e.HasValue {
		return json.Marshal(e.Value)
	}
	type obj struct {
		Value  *string `json:"value,omitempty"`
		Source string  `json:"source,omitempty"`
		Needs  string  `json:"needs,omitempty"`
		Type   string  `json:"type,omitempty"`
		Group  string  `json:"group,omitempty"`
	}
	o := obj{Source: e.Source, Needs: e.Needs, Type: e.Type, Group: e.Group}
	if e.HasValue {
		o.Value = &e.Value
	}
	return json.Marshal(o)
}

// Values is a values file: macro name to entry.
//
//	{"macros": {"NAME": "text", "OTHER": {"value": "...", "source": "..."}, "GAP": {"needs": "..."}}}
//
// A file without the "macros" key is read as the map itself.
type Values map[string]Entry

// ParseValues reads a values file from JSON.
func ParseValues(data []byte) (Values, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("values file: %w", err)
	}
	body := data
	if m, ok := top["macros"]; ok {
		body = m
	}
	var v Values
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("values file: %w", err)
	}
	return v, nil
}

// LoadValues reads a values file from disk.
func LoadValues(path string) (Values, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseValues(data)
}

// Usable returns the values Fill may insert. With requireSource an entry without a source is not
// usable (so a value nobody can trace never reaches a page); those names are returned in
// unsourced. Entries without a value are skipped silently: they are the known gaps.
func (v Values) Usable(requireSource bool) (values map[string]string, unsourced []string) {
	values = map[string]string{}
	for name, e := range v {
		if !e.HasValue {
			continue
		}
		if requireSource && strings.TrimSpace(e.Source) == "" {
			unsourced = append(unsourced, name)
			continue
		}
		values[name] = e.Value
	}
	sort.Strings(unsourced)
	return values, unsourced
}

// Gaps lists the names of entries that have no value, with what they need.
func (v Values) Gaps() map[string]string {
	out := map[string]string{}
	for name, e := range v {
		if !e.HasValue {
			out[name] = e.Needs
		}
	}
	return out
}

// FileName is the conventional values file in a project's root.
const FileName = "macros.json"

// Applied records one value that was written into the text in place of its macro, so a changed value can be
// written again: Places maps a location (a file path, or an id the caller picks for a database field) to how many
// times the value was inserted there.
type Applied struct {
	Value  string         `json:"value"`
	At     string         `json:"at,omitempty"`
	Places map[string]int `json:"places"`
}

// Doc is a whole values file: the values and what was applied.
type Doc struct {
	Macros  Values             `json:"macros"`
	Applied map[string]Applied `json:"applied,omitempty"`
}

// ParseDoc reads a values file (a bare map is read as macros).
func ParseDoc(data []byte) (Doc, error) {
	v, err := ParseValues(data)
	if err != nil {
		return Doc{}, err
	}
	d := Doc{Macros: v}
	var top struct {
		Applied map[string]Applied `json:"applied"`
	}
	if json.Unmarshal(data, &top) == nil {
		d.Applied = top.Applied
	}
	if d.Macros == nil {
		d.Macros = Values{}
	}
	// A bare map has no "applied" key of its own; drop it if it was read as a macro.
	delete(d.Macros, "applied")
	return d, nil
}

// LoadDoc reads a values file from disk; a missing file is an empty Doc.
func LoadDoc(path string) (Doc, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Doc{Macros: Values{}}, nil
	}
	if err != nil {
		return Doc{}, err
	}
	return ParseDoc(data)
}

// Marshal writes the file: indented, keys sorted, a final newline (a readable, stable diff).
func (d Doc) Marshal() ([]byte, error) {
	if d.Macros == nil {
		d.Macros = Values{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
