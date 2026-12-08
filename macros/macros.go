// Package macros finds and fills [[name]] inserts in text.
//
// Syntax:
//
//	[[name]]          a macro; it is replaced by the value of name
//	[[name|default]]  the same, with a default used when there is no value
//	\[[               a literal "[[" (the escape rule); never read as a macro
//
// A name starts with a letter or an underscore and goes on with letters, digits, "_", "-" and ".";
// letters of any script are allowed and names are case sensitive. Anything else after "[[" (a
// space, a comma, a bracket, an empty name) is not a macro, so shell tests ("[[ -f x ]]"), Go
// types ("[[]string]") and nested array literals are left alone. A default runs to the first
// "]]" and holds no line break.
//
// Fill is a single pass and idempotent: values may not contain "[[", so its output never gains
// a macro, and a second run changes nothing. Escapes stay escaped in a normal run (so partly
// filled text can be filled again) and are turned into a literal "[[" only by Final.
//
// The package has no dependency on BuildY or on any starter; it works on strings, files and, in
// remote.go, on the tools of a site's MCP server.
package macros

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Occurrence is one macro (or one escaped "[[") found in a text.
type Occurrence struct {
	// Name is the macro name; empty for an escape.
	Name string `json:"name,omitempty"`
	// Default is the text after "|"; HasDefault tells an empty default from none.
	Default    string `json:"default,omitempty"`
	HasDefault bool   `json:"has_default,omitempty"`
	// Escaped marks a "\[[" (a literal, not a macro).
	Escaped bool `json:"escaped,omitempty"`
	// Start and End are byte offsets of the whole token, Line and Col (both from 1, Col in
	// runes) its position.
	Start int `json:"start"`
	End   int `json:"end"`
	Line  int `json:"line"`
	Col   int `json:"col"`
	// Raw is the token as written.
	Raw string `json:"raw"`
	// Context is the line the token is on (trimmed, shortened).
	Context string `json:"context,omitempty"`
	// Kind and Block say where the token stands (see Classify); set by ScanTree and Classify.
	Kind  string `json:"kind,omitempty"`
	Block string `json:"block,omitempty"`
}

// Scan returns every macro and every escape in src, in order.
func Scan(src string) []Occurrence {
	var out []Occurrence
	line, lineStart := 1, 0
	i := 0
	for i < len(src) {
		c := src[i]
		if c == '\n' {
			line++
			lineStart = i + 1
			i++
			continue
		}
		if c == '\\' && strings.HasPrefix(src[i+1:], "[[") {
			out = append(out, occurrence(src, Occurrence{Escaped: true, Start: i, End: i + 3}, line, lineStart))
			i += 3
			continue
		}
		if c == '[' && strings.HasPrefix(src[i:], "[[") {
			if o, ok := parseMacro(src, i); ok {
				out = append(out, occurrence(src, o, line, lineStart))
				i = o.End
				continue
			}
		}
		i++
	}
	return out
}

func occurrence(src string, o Occurrence, line, lineStart int) Occurrence {
	o.Line = line
	o.Col = utf8.RuneCountInString(src[lineStart:o.Start]) + 1
	o.Raw = src[o.Start:o.End]
	end := strings.IndexByte(src[lineStart:], '\n')
	if end < 0 {
		end = len(src) - lineStart
	}
	ctx := strings.TrimSpace(src[lineStart : lineStart+end])
	if utf8.RuneCountInString(ctx) > 160 {
		ctx = string([]rune(ctx)[:160]) + "..."
	}
	o.Context = ctx
	return o
}

func parseMacro(src string, at int) (Occurrence, bool) {
	i := at + 2
	nameStart := i
	for i < len(src) {
		r, n := utf8.DecodeRuneInString(src[i:])
		ok := unicode.IsLetter(r) || r == '_'
		if i > nameStart {
			ok = ok || unicode.IsDigit(r) || r == '-' || r == '.'
		}
		if !ok {
			break
		}
		i += n
	}
	if i == nameStart {
		return Occurrence{}, false
	}
	o := Occurrence{Name: src[nameStart:i], Start: at}
	switch {
	case strings.HasPrefix(src[i:], "]]"):
		o.End = i + 2
		return o, true
	case i < len(src) && src[i] == '|':
		rest := src[i+1:]
		end := strings.Index(rest, "]]")
		if end < 0 || strings.ContainsAny(rest[:end], "\r\n") {
			return Occurrence{}, false
		}
		o.Default, o.HasDefault = rest[:end], true
		o.End = i + 1 + end + 2
		return o, true
	}
	return Occurrence{}, false
}

// Escaper turns a value into text that is safe in the place a macro stands (for example inside a
// JSON string). It is applied to values and defaults.
type Escaper func(string) string

// Options controls Fill.
type Options struct {
	// Values maps a macro name to its text. A name that is absent, or whose value is not in the
	// map, is unfilled (or takes its default).
	Values map[string]string
	// NoDefaults ignores "|default" parts: a macro without a value stays unfilled.
	NoDefaults bool
	// Final turns "\[[" into a literal "[[". Use it for the last pass before publishing; run it
	// once, because its output has no escapes left.
	Final bool
	// Escape, if set, is applied to every inserted text.
	Escape Escaper
}

// Result is the outcome of Fill.
type Result struct {
	Out string `json:"-"`
	// Filled took a value, Defaulted took its "|default", Unfilled stayed as written.
	Filled    []Occurrence `json:"filled,omitempty"`
	Defaulted []Occurrence `json:"defaulted,omitempty"`
	Unfilled  []Occurrence `json:"unfilled,omitempty"`
	// Changed tells whether Out differs from the input.
	Changed bool `json:"changed"`
}

// ErrValueHasMacro is returned for a value that contains "[[": it would make Fill produce a macro
// (or, through an escape, a text that reads differently the second time).
var ErrValueHasMacro = errors.New("a macro value may not contain \"[[\"")

// CheckValues reports the first value that cannot be inserted.
func CheckValues(values map[string]string) error {
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if strings.Contains(values[n], "[[") {
			return fmt.Errorf("%s: %w", n, ErrValueHasMacro)
		}
	}
	return nil
}

// Fill replaces the macros of src. It returns an error only for unusable values.
func Fill(src string, o Options) (Result, error) {
	if err := CheckValues(o.Values); err != nil {
		return Result{}, err
	}
	var b strings.Builder
	var res Result
	last := 0
	for _, m := range Scan(src) {
		b.WriteString(src[last:m.Start])
		last = m.End
		if m.Escaped {
			if o.Final {
				b.WriteString("[[")
			} else {
				b.WriteString(m.Raw)
			}
			continue
		}
		text, ok := o.Values[m.Name]
		switch {
		case ok:
			res.Filled = append(res.Filled, m)
		case m.HasDefault && !o.NoDefaults:
			text, ok = m.Default, true
			res.Defaulted = append(res.Defaulted, m)
		default:
			res.Unfilled = append(res.Unfilled, m)
			b.WriteString(m.Raw)
			continue
		}
		if strings.Contains(text, "[[") {
			return Result{}, fmt.Errorf("%s: %w", m.Name, ErrValueHasMacro)
		}
		if o.Escape != nil {
			text = o.Escape(text)
		}
		b.WriteString(text)
	}
	b.WriteString(src[last:])
	res.Out = b.String()
	res.Changed = res.Out != src
	return res, nil
}

// Names returns the distinct macro names of the occurrences (escapes skipped), in first-seen order.
func Names(occ []Occurrence) []string {
	seen := map[string]bool{}
	var out []string
	for _, o := range occ {
		if o.Escaped || seen[o.Name] {
			continue
		}
		seen[o.Name] = true
		out = append(out, o.Name)
	}
	return out
}
