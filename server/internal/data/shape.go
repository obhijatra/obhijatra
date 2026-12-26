// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// PlainMark ends the path of a question that is a group or a repeat in other versions of the form.
// The group or repeat has the path as it is: who# stands beside who. No XML name has this character.
const PlainMark = "#"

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
	// Plain has the fields marked with PlainMark, by path, with the IDs of the versions in which
	// they are questions.
	Plain map[string][]string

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

// FieldIn returns the field that a path stands for in the answers of one version.
func (sh *Shape) FieldIn(version, path string) (xform.Field, bool) {
	if slices.Contains(sh.Plain[path+PlainMark], version) {
		path += PlainMark
	}
	return sh.Field(path)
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
	out := &store.JSONField{Path: strings.Split(strings.TrimSuffix(rest, PlainMark), "/"), Kind: store.FieldText, Versions: sh.versions(f.Path)}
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

// versions returns the IDs of the versions in which a path stands for this field, or nil if that is
// so in all of them.
func (sh *Shape) versions(path string) []string {
	if in, ok := sh.Plain[path]; ok {
		return in
	}
	var not []string
	for i, c := range path + "/" {
		if c == '/' {
			not = append(not, sh.Plain[path[:i]+PlainMark]...)
		}
	}
	if not == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(sh.Versions)), func(id string) bool { return slices.Contains(not, id) })
}

// Answers reads the stored answers of a record. What it answers to questions that are a group or a
// repeat in other versions gets their marked name, see PlainMark.
func (sh *Shape) Answers(version string, data json.RawMessage) (map[string]any, error) {
	m, err := Decode(data)
	if err != nil {
		return nil, err
	}
	for _, path := range sh.plainIn(version) {
		markPlain([]map[string]any{m}, path)
	}
	return m, nil
}

// marked is Answers for the website, which looks for answers by the paths of the fields.
func (sh *Shape) marked(version string, data json.RawMessage) (json.RawMessage, error) {
	if data == nil || len(sh.plainIn(version)) == 0 {
		return data, nil
	}
	m, err := sh.Answers(version, data)
	return json.RawMessage(store.JSON(m)), err
}

// plainIn returns the questions of a version that are a group or a repeat in others.
func (sh *Shape) plainIn(version string) []string {
	var out []string
	for path, versions := range sh.Plain {
		if slices.Contains(versions, version) {
			out = append(out, strings.TrimSuffix(path, PlainMark))
		}
	}
	return out
}

func markPlain(in []map[string]any, path string) {
	head, rest, more := strings.Cut(path, "/")
	for _, m := range in {
		if more {
			markPlain(Instances(m[head]), rest)
		} else if v, ok := m[head]; ok {
			delete(m, head)
			m[head+PlainMark] = v
		}
	}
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
		i, ok := sh.byPath[f.Path]
		if ok && isPlain(f) != isPlain(sh.Fields[i]) {
			if isPlain(f) {
				f.Path += PlainMark
				i, ok = sh.byPath[f.Path]
			} else {
				anchor, ok = sh.mark(i), false
			}
		}
		if ok {
			sh.Fields[i] = mergeField(sh.Fields[i], f)
			anchor = f.Path
			continue
		}
		f.Choices = slices.Clip(f.Choices) // adding to them must not change the version
		follow[anchor] = append(follow[anchor], f)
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

func isPlain(f xform.Field) bool { return f.Kind == xform.KindValue }

// mark makes room for a group or repeat of the same name, and returns the new path.
func (sh *Shape) mark(i int) string {
	f := &sh.Fields[i]
	delete(sh.byPath, f.Path)
	f.Path += PlainMark
	sh.byPath[f.Path] = i
	return f.Path
}

// mergeField adds what an older version knew about a field.
func mergeField(now, old xform.Field) xform.Field {
	if now.Kind != old.Kind {
		// A group that was once a repeat, or the other way round, holds one or more instances.
		now.Kind = xform.KindRepeat
	}
	now.Type = widerType(now.Type, old.Type)
	if now.ChoicesFrom == "" {
		now.ChoicesFrom = old.ChoicesFrom
	}
	now.Choices = mergeChoices(now.Choices, old.Choices)
	return now
}

// mergeChoices adds the choices that only the older version has. Wording that has changed is that of
// the newer version, unless the older one used the code for several things: which of them a record
// means is not known here, so none may get lost.
func mergeChoices(now, old []xform.Choice) []xform.Choice {
	same := func(a, b xform.Choice) bool { return a.Value == b.Value && maps.Equal(a.Label, b.Label) }
	if len(old) <= len(now) && slices.EqualFunc(now[:len(old)], old, same) {
		return now // as in most versions
	}
	have := make(map[string]bool, len(now))
	for _, c := range now {
		have[c.Value] = true
	}
	uses := make(map[string]int, len(old))
	for _, c := range old {
		uses[c.Value]++
	}
	said := map[string]bool{}
	for _, c := range now {
		if uses[c.Value] > 1 {
			said[wording(c)] = true
		}
	}
	for _, c := range old {
		if uses[c.Value] == 1 {
			if !have[c.Value] {
				now = append(now, c)
			}
		} else if w := wording(c); !said[w] {
			said[w] = true
			now = append(now, c)
		}
	}
	return now
}

// wording tells choices of the same code apart.
func wording(c xform.Choice) string {
	parts := []string{c.Value}
	for _, l := range slices.Sorted(maps.Keys(c.Label)) {
		parts = append(parts, l, c.Label[l])
	}
	return strings.Join(parts, "\x00")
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
	have map[string]*shapeOf
}

type shapeOf struct {
	// mu is held while the shape is made, so that whoever asks meanwhile waits for it.
	mu       sync.Mutex
	versions string
	shape    *Shape
}

const shapesKept = 50

func (x *shapes) of(form string) *shapeOf {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.have[form] == nil {
		if len(x.have) >= shapesKept {
			clear(x.have)
		}
		x.have[form] = &shapeOf{}
	}
	return x.have[form]
}

// Shape returns the merged fields of a form.
func (s Service) Shape(t *store.Tx, form string) (*Shape, error) {
	vs, err := t.SubmissionVersions(form)
	if err != nil {
		return nil, err
	}
	if s.shapes == nil {
		return s.merged(t, form, vs)
	}
	var ids strings.Builder
	for _, v := range vs {
		ids.WriteString(v.ID + " ")
	}
	known := s.shapes.of(form)
	known.mu.Lock()
	defer known.mu.Unlock()
	if known.shape != nil && known.versions == ids.String() {
		return known.shape, nil
	}
	sh, err := s.merged(t, form, vs)
	if err == nil {
		known.versions, known.shape = ids.String(), sh
	}
	return sh, err
}

func (s Service) merged(t *store.Tx, form string, vs []store.FormVersion) (*Shape, error) {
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
	sh.Versions, sh.Plain = names, map[string][]string{}
	for i, sch := range schemas {
		for _, f := range sch.Fields {
			path := f.Path + PlainMark
			if _, ok := sh.byPath[path]; ok && isPlain(f) {
				sh.Plain[path] = append(sh.Plain[path], vs[i].ID)
			}
		}
	}
	return sh, nil
}
