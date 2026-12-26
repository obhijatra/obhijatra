// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"maps"
	"slices"
	"strings"
)

// Levels of a change.
const (
	Safe   = "safe"
	Warn   = "warn"
	Danger = "danger"
)

// wider lists the type changes under which every earlier answer still fits.
var wider = map[[2]string]bool{
	{"int", "decimal"}: true, {"int", "string"}: true, {"decimal", "string"}: true,
}

// Compare lists what changed from old to new, in the order of the new form, removed fields last.
// The meta block is left out: it holds no answers.
func Compare(old, new *Schema) []Change {
	out := []Change{}
	before, after := byPath(old), byPath(new)
	moved, from := pairs(old, new, before, after)
	for i := range new.Fields {
		f := &new.Fields[i]
		if hidden(f) {
			continue
		}
		o := before[f.Path]
		if o == nil {
			if o = moved[f.Path]; o == nil {
				out = append(out, Change{Path: f.Path, Level: Safe, Code: "added"})
				continue
			}
			// When a group moves, its fields move with it; saying so once is enough.
			if up := moved[parent(f.Path)]; up == nil || up.Path != parent(o.Path) {
				out = append(out, Change{Path: f.Path, Level: Warn, Code: "moved", From: o.Path, To: f.Path})
			}
		}
		out = append(out, compareField(o, f, old.DefaultLanguage, new.DefaultLanguage)...)
	}
	for i := range old.Fields {
		f := &old.Fields[i]
		if !hidden(f) && after[f.Path] == nil && !from[f.Path] {
			out = append(out, Change{Path: f.Path, Level: Safe, Code: "removed"})
		}
	}
	return out
}

// Added returns the paths in new that old does not have.
func Added(old, new *Schema) []string {
	var out []string
	before := byPath(old)
	for i := range new.Fields {
		if f := &new.Fields[i]; !hidden(f) && before[f.Path] == nil {
			out = append(out, f.Path)
		}
	}
	return out
}

// CompareAt lists what changed from old to new in the fields at certain paths, in the order of old.
func CompareAt(old, new *Schema, paths []string) []Change {
	var out []Change
	after := byPath(new)
	for i := range old.Fields {
		f := &old.Fields[i]
		if n := after[f.Path]; n != nil && !hidden(f) && slices.Contains(paths, f.Path) {
			out = append(out, compareField(f, n, old.DefaultLanguage, new.DefaultLanguage)...)
		}
	}
	return out
}

func hidden(f *Field) bool {
	return f.Meta && (f.Path == "meta" || strings.HasPrefix(f.Path, "meta/") || strings.HasSuffix(f.Path, "/meta") || strings.Contains(f.Path, "/meta/"))
}

func byPath(s *Schema) map[string]*Field {
	m := make(map[string]*Field, len(s.Fields))
	for i := range s.Fields {
		m[s.Fields[i].Path] = &s.Fields[i]
	}
	return m
}

// pairs finds fields that are gone from one place and new in another under the same name. It
// returns the old field by new path, and the set of old paths. A name that is not unique on either
// side is no evidence of a move.
func pairs(old, new *Schema, before, after map[string]*Field) (moved map[string]*Field, from map[string]bool) {
	alone := func(s *Schema, other map[string]*Field) map[string]*Field {
		m := map[string]*Field{}
		for i := range s.Fields {
			f := &s.Fields[i]
			if hidden(f) || other[f.Path] != nil {
				continue
			}
			key := f.Kind + "/" + name(f.Path)
			if _, twice := m[key]; twice {
				m[key] = nil
			} else {
				m[key] = f
			}
		}
		return m
	}
	gone := alone(old, after)
	moved, from = map[string]*Field{}, map[string]bool{}
	for key, f := range alone(new, before) {
		if o := gone[key]; f != nil && o != nil {
			moved[f.Path], from[o.Path] = o, true
		}
	}
	return moved, from
}

func compareField(o, n *Field, oldLanguage, newLanguage string) []Change {
	if o.Kind != n.Kind {
		return []Change{{Path: n.Path, Level: Danger, Code: "shape", From: o.Kind, To: n.Kind}}
	}
	var out []Change
	if o.Type != n.Type {
		c := Change{Path: n.Path, Level: Danger, Code: "type", From: o.Type, To: n.Type}
		if wider[[2]string{o.Type, n.Type}] {
			c.Level, c.Code = Warn, "type_wider"
		}
		out = append(out, c)
	}
	for _, t := range [][2]Text{{o.Label, n.Label}, {o.Hint, n.Hint}} {
		if from, to, ok := reworded(t[0], t[1], oldLanguage, newLanguage); ok {
			out = append(out, Change{Path: n.Path, Level: Safe, Code: "label", From: from, To: to})
			break
		}
	}
	// Only lists that are in both forms can be compared; files are not read here.
	if len(o.Choices) == 0 || len(n.Choices) == 0 {
		return out
	}
	have, will := labels(o.Choices), labels(n.Choices)
	if gone := without(o.Choices, will); gone != "" {
		out = append(out, Change{Path: n.Path, Level: Warn, Code: "choice_removed", From: gone})
	}
	if added := without(n.Choices, have); added != "" {
		out = append(out, Change{Path: n.Path, Level: Safe, Code: "choice_added", To: added})
	}
	for _, c := range n.Choices {
		was, ok := have[c.Value]
		if !ok {
			continue
		}
		if from, to, ok := reworded(was, will[c.Value], oldLanguage, newLanguage); ok {
			// One example is enough to show that the wording of the list changed.
			return append(out, Change{Path: n.Path, Level: Safe, Code: "label", From: from, To: to})
		}
	}
	return out
}

// reworded reports whether a text says something else in a language that both forms have. A language
// that is new or gone does not count: that would mark every question of the form.
func reworded(o, n Text, oldLanguage, newLanguage string) (from, to string, changed bool) {
	from, to = o.In(oldLanguage, ""), n.In(oldLanguage, newLanguage)
	if from != to {
		return from, to, true
	}
	for _, l := range slices.Sorted(maps.Keys(o)) {
		if w, both := n[l]; both && w != o[l] {
			return o[l], w, true
		}
	}
	return "", "", false
}

func labels(choices []Choice) map[string]Text {
	m := make(map[string]Text, len(choices))
	for _, c := range choices {
		if _, twice := m[c.Value]; !twice {
			m[c.Value] = c.Label
		}
	}
	return m
}

// without lists the values that are not in other, at most twenty of them.
func without(choices []Choice, other map[string]Text) string {
	var out []string
	for _, c := range choices {
		if _, ok := other[c.Value]; ok {
			continue
		}
		if len(out) == 20 {
			out = append(out, "…")
			break
		}
		out = append(out, c.Value)
	}
	return strings.Join(out, ", ")
}
