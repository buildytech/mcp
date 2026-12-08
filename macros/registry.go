package macros

import "sort"

// Variable statuses in a registry.
const (
	VarEmpty   = "empty"   // used as a macro, no value yet
	VarFilled  = "filled"  // used as a macro, has a value that Apply would insert
	VarApplied = "applied" // the value was applied: no macro left, the value is recorded with its places
	VarUnused  = "unused"  // in the values file only
)

// Var is one variable of a project: a macro name with its uses and its value.
type Var struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Group  string `json:"group"`
	Status string `json:"status"`
	Value  string `json:"value"`
	Source string `json:"source,omitempty"`
	Needs  string `json:"needs,omitempty"`
	// Count is the number of macro uses left; Places lists them as "where:line".
	Count  int      `json:"count"`
	Places []string `json:"places"`
	// Applied is how many times the recorded value stands in the text, and where.
	AppliedCount  int      `json:"appliedCount,omitempty"`
	AppliedPlaces []string `json:"appliedPlaces,omitempty"`
	// Default is the |default of a use, when one has it.
	Default string `json:"default,omitempty"`
}

// Registry groups the macro uses found in a project (places) with its values file. Names come from both: a value
// with no use left is still listed (applied or unused), so it can be changed later.
func Registry(places []Place, doc Doc) []Var {
	byName := map[string]*Var{}
	kinds := map[string][]string{}
	get := func(name string) *Var {
		v, ok := byName[name]
		if !ok {
			v = &Var{Name: name, Places: []string{}}
			byName[name] = v
		}
		return v
	}
	for _, p := range places {
		if p.Occ.Escaped {
			continue
		}
		v := get(p.Occ.Name)
		v.Count++
		loc := p.Where
		if p.Occ.Line > 0 {
			loc += ":" + itoa(p.Occ.Line)
		}
		if !contains(v.Places, loc) {
			v.Places = append(v.Places, loc)
		}
		if p.Occ.HasDefault && v.Default == "" {
			v.Default = p.Occ.Default
		}
		if p.Occ.Kind != "" {
			kinds[p.Occ.Name] = append(kinds[p.Occ.Name], p.Occ.Kind)
		}
	}
	for name := range doc.Macros {
		get(name)
	}
	for name := range doc.Applied {
		get(name)
	}
	out := make([]Var, 0, len(byName))
	for name, v := range byName {
		e := doc.Macros[name]
		v.Value, v.Source, v.Needs = e.Value, e.Source, e.Needs
		if a, ok := doc.Applied[name]; ok {
			keys := make([]string, 0, len(a.Places))
			for k, n := range a.Places {
				v.AppliedCount += n
				keys = append(keys, k)
			}
			sort.Strings(keys)
			v.AppliedPlaces = keys
		}
		v.Type = e.Type
		if v.Type == "" {
			v.Type = InferType(name, kinds[name])
		}
		v.Group = e.Group
		if v.Group == "" {
			v.Group = InferGroup(name, v.Type, append(append([]string{}, v.Places...), v.AppliedPlaces...))
		}
		switch {
		case v.Count > 0 && e.HasValue && e.Value != "":
			v.Status = VarFilled
		case v.Count > 0:
			v.Status = VarEmpty
		case v.AppliedCount > 0:
			v.Status = VarApplied
		default:
			v.Status = VarUnused
		}
		out = append(out, *v)
	}
	order := map[string]int{}
	for i, g := range Groups {
		order[g] = i
	}
	sort.Slice(out, func(i, j int) bool {
		gi, gj := order[out[i].Group], order[out[j].Group]
		if gi != gj {
			return gi < gj
		}
		return out[i].Name < out[j].Name
	})
	return out
}
