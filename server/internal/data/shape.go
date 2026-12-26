// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Shape is what the records of a form look like: the fields of all its published versions, merged
// by path. Lists, charts and exports show records of different versions side by side with it.
type Shape struct {
	Languages       []string
	DefaultLanguage string
	// Fields are in the order of the newest version; fields that only older versions have follow the
	// one they used to follow.
	Fields []xform.Field
	// Versions maps version IDs to their names, for example "2026122601".
	Versions map[string]string

	byPath map[string]int
}

// Field returns a field by path.
func (sh *Shape) Field(path string) (xform.Field, bool) {
	i, ok := sh.byPath[path]
	if !ok {
		return xform.Field{}, false
	}
	return sh.Fields[i], true
}

// Repeats returns the paths of the repeats around a field, outermost first, and the path of the
// field within the innermost.
func (sh *Shape) Repeats(path string) (repeats []string, rest string) {
	rest = path
	for i, c := range path {
		if c != '/' {
			continue
		}
		if f, ok := sh.Field(path[:i]); ok && f.Kind == xform.KindRepeat {
			repeats, rest = append(repeats, path[:i]), path[i+1:]
		}
	}
	return repeats, rest
}

// locate says where a field is inside the stored answers.
func (sh *Shape) locate(f xform.Field) *store.JSONField {
	repeats, rest := sh.Repeats(f.Path)
	out := &store.JSONField{Path: strings.Split(rest, "/"), Kind: store.FieldText}
	above := ""
	for _, r := range repeats {
		out.Repeats = append(out.Repeats, strings.Split(strings.TrimPrefix(r, above), "/"))
		above = r + "/"
	}
	switch f.Type {
	case "int", "decimal":
		out.Kind = store.FieldNumber
	case "select", "rank":
		out.Kind = store.FieldList
	}
	return out
}

// Merge combines the schemas of a form's versions, newest first.
func Merge(schemas []*xform.Schema) *Shape {
	sh := &Shape{Versions: map[string]string{}, byPath: map[string]int{}}
	for i, s := range schemas {
		if i == 0 {
			sh.DefaultLanguage = s.DefaultLanguage
		}
		for _, l := range s.Languages {
			if !slices.Contains(sh.Languages, l) {
				sh.Languages = append(sh.Languages, l)
			}
		}
		sh.add(s.Fields)
	}
	return sh
}

func (sh *Shape) add(fields []xform.Field) {
	// New fields are collected by the field they follow and put in afterwards, in one pass.
	follow := map[string][]xform.Field{}
	anchor := ""
	added := false
	for _, f := range fields {
		if i, ok := sh.byPath[f.Path]; ok {
			sh.Fields[i] = mergeField(sh.Fields[i], f)
			anchor = f.Path
			continue
		}
		follow[anchor] = append(follow[anchor], cloneField(f))
		added = true
	}
	if !added {
		return
	}
	merged := slices.Clone(follow[""])
	for _, f := range sh.Fields {
		merged = append(append(merged, f), follow[f.Path]...)
	}
	sh.Fields = merged
	for i, f := range merged {
		sh.byPath[f.Path] = i
	}
}

func cloneField(f xform.Field) xform.Field {
	f.Choices = slices.Clone(f.Choices)
	return f
}

// mergeField adds what an older version knew about a field.
func mergeField(now, old xform.Field) xform.Field {
	if now.Kind != old.Kind && (now.Kind == xform.KindRepeat || old.Kind == xform.KindRepeat) {
		// A group that was once a repeat, or the other way round, holds one or more instances.
		now.Kind = xform.KindRepeat
	}
	now.Type = widerType(now.Type, old.Type)
	if now.ChoicesFrom == "" {
		now.ChoicesFrom = old.ChoicesFrom
	}
	for _, c := range old.Choices {
		if !slices.ContainsFunc(now.Choices, func(n xform.Choice) bool { return n.Value == c.Value }) {
			now.Choices = append(now.Choices, c)
		}
	}
	return now
}

func widerType(a, b string) string {
	pair := func(x, y string) bool { return a == x && b == y || a == y && b == x }
	switch {
	case a == b || b == "":
		return a
	case a == "":
		return b
	case pair("int", "decimal"):
		return "decimal"
	case pair("select", "select1"):
		return "select"
	}
	return "string"
}

// shapes remembers merged schemas. Published versions never change, so a list of version IDs
// identifies the result.
type shapes struct {
	mu   sync.Mutex
	have map[string]shapeOf
}

type shapeOf struct {
	versions string
	shape    *Shape
}

const shapesKept = 50

// Shape returns the merged fields of a form.
func (s Service) Shape(t *store.Tx, form string) (*Shape, error) {
	vs, err := t.SubmissionVersions(form)
	if err != nil {
		return nil, err
	}
	var ids strings.Builder
	for _, v := range vs {
		ids.WriteString(v.ID + " ")
	}
	if s.shapes != nil {
		s.shapes.mu.Lock()
		known := s.shapes.have[form]
		s.shapes.mu.Unlock()
		if known.shape != nil && known.versions == ids.String() {
			return known.shape, nil
		}
	}
	schemas := make([]*xform.Schema, 0, len(vs))
	names := map[string]string{}
	for _, v := range vs {
		sch, err := s.schema(t, form, v.ID)
		if err != nil {
			return nil, fmt.Errorf("schema of version %s: %w", v.ID, err)
		}
		schemas = append(schemas, sch)
		names[v.ID] = v.Version
	}
	sh := Merge(schemas)
	sh.Versions = names
	if s.shapes != nil {
		s.shapes.mu.Lock()
		defer s.shapes.mu.Unlock()
		if len(s.shapes.have) >= shapesKept {
			clear(s.shapes.have)
		}
		s.shapes.have[form] = shapeOf{ids.String(), sh}
	}
	return sh, nil
}
