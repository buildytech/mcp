package macros

import (
	"sort"
	"strings"
)

// Status of a macro against a values file.
const (
	StatusFilled     = "filled"      // a value (with a source, when one is required)
	StatusDefault    = "default"     // no value, but every use has a |default
	StatusNeedsOwner = "needs-owner" // listed in the values file without a value
	StatusUnknown    = "unknown"     // not in the values file at all
	StatusUnsourced  = "unsourced"   // has a value but no source, and sources are required
)

// Row is one macro name across all places it is used.
type Row struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Count  int    `json:"count"`
	// Places are "file:line" (or "kind id field:line" for a remote site), in order, without repeats.
	Places []string `json:"places"`
	Source string   `json:"source,omitempty"`
	Needs  string   `json:"needs,omitempty"`
}

// Place is where one occurrence was found.
type Place struct {
	Where string
	Occ   Occurrence
}

// Summarize groups occurrences by macro name and gives each a status. values may be nil.
func Summarize(places []Place, values Values, requireSource bool) []Row {
	byName := map[string]*Row{}
	allDefault := map[string]bool{}
	var order []string
	for _, p := range places {
		if p.Occ.Escaped {
			continue
		}
		r, ok := byName[p.Occ.Name]
		if !ok {
			r = &Row{Name: p.Occ.Name}
			byName[p.Occ.Name] = r
			allDefault[p.Occ.Name] = true
			order = append(order, p.Occ.Name)
		}
		r.Count++
		if !p.Occ.HasDefault {
			allDefault[p.Occ.Name] = false
		}
		loc := p.Where
		if p.Occ.Line > 0 {
			loc += ":" + itoa(p.Occ.Line)
		}
		if !contains(r.Places, loc) {
			r.Places = append(r.Places, loc)
		}
	}
	rows := make([]Row, 0, len(order))
	for _, n := range order {
		r := byName[n]
		e, known := values[n]
		switch {
		case known && e.HasValue && requireSource && strings.TrimSpace(e.Source) == "":
			r.Status = StatusUnsourced
		case known && e.HasValue:
			r.Status = StatusFilled
		case allDefault[n]:
			r.Status = StatusDefault
		case known:
			r.Status = StatusNeedsOwner
		default:
			r.Status = StatusUnknown
		}
		if known {
			r.Source, r.Needs = e.Source, e.Needs
		}
		rows = append(rows, *r)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// TreePlaces turns scanned files into places for Summarize.
func TreePlaces(files []File) []Place {
	var out []Place
	for _, f := range files {
		for _, o := range f.Occurrences {
			out = append(out, Place{Where: f.Path, Occ: o})
		}
	}
	return out
}
