// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"errors"
	"strings"
)

// ErrForm wraps every reason for refusing a form; the text after it is a code from the profile.
var ErrForm = errors.New("form refused")

// ErrRecord wraps every reason why a record cannot be read against its form.
var ErrRecord = errors.New("record refused")

const (
	// A record of a large household survey has a few thousand elements. The limit keeps one hostile
	// record from filling the memory of a small server.
	maxRecordElements = 250_000
	maxUnknown        = 200
)

// index finds the fields of a schema by walking down from the root. It is made once and only read.
type index struct {
	top    *place
	fields map[string]*place
}

// place is one field with what reading a record needs to know about it.
type place struct {
	field   *Field
	kids    map[string]*place
	choices map[string]bool // nil when the choices are not in the form

	holds  *EntityRule // the records or repeats made here have an entity
	entity *EntityRule // this is the entity element itself
	label  *EntityRule // this is the entity's label
	saves  []save
}

type save struct {
	rule     *EntityRule
	property string
}

func newIndex(s *Schema) *index {
	ix := &index{top: &place{field: &Field{Kind: KindGroup}}, fields: make(map[string]*place, len(s.Fields))}
	lists := map[*Choice]map[string]bool{}
	for i := range s.Fields {
		f := &s.Fields[i]
		p := ix.place(f.Path)
		p.field = f
		if len(f.Choices) == 0 || f.ChoicesFrom != "" {
			continue
		}
		set := lists[&f.Choices[0]]
		if set == nil {
			set = make(map[string]bool, len(f.Choices))
			for _, c := range f.Choices {
				set[c.Value] = true
			}
			lists[&f.Choices[0]] = set
		}
		p.choices = set
	}
	for i := range s.Entities {
		r := &s.Entities[i]
		meta := "meta/entity"
		if r.At != "" {
			meta = r.At + "/" + meta
		}
		ix.place(r.At).holds = r
		ix.place(meta).entity = r
		ix.place(meta + "/label").label = r
		for property, path := range r.SaveTo {
			p := ix.place(path)
			p.saves = append(p.saves, save{r, property})
		}
	}
	return ix
}

// place returns the place for a path, making it and those above it if needed.
func (ix *index) place(path string) *place {
	if path == "" {
		return ix.top
	}
	if p := ix.fields[path]; p != nil {
		return p
	}
	up := ix.place(parent(path))
	p := &place{field: &Field{Path: path, Kind: KindGroup}}
	if up.kids == nil {
		up.kids = map[string]*place{}
	}
	up.kids[name(path)] = p
	ix.fields[path] = p
	return p
}

// Field returns the field at a path.
func (s *Schema) Field(path string) (Field, bool) {
	ix := s.index
	if ix == nil {
		ix = newIndex(s)
	}
	p := ix.fields[path]
	if p == nil {
		return Field{}, false
	}
	return *p.field, true
}

// Identify returns the form and version a record says it belongs to, before the form is known.
func Identify(record []byte) (form, version string, err error) {
	r, err := newReader(record, ErrRecord, maxRecordElements)
	if err != nil {
		return "", "", err
	}
	err = r.root(func(e *elem) error {
		form, version = strings.TrimSpace(e.get("id")), versionOf(e)
		return nil
	})
	if err == nil && form == "" {
		err = r.refuse("no_form_id", "")
	}
	return form, version, err
}

// Read reads a record made with this version of the form. A refusal is a *Refusal that wraps
// ErrRecord. Anything unexpected inside the record is kept or listed, never refused.
func (s *Schema) Read(record []byte) (*Record, error) {
	r, err := newReader(record, ErrRecord, maxRecordElements)
	if err != nil {
		return nil, err
	}
	ix := s.index
	if ix == nil {
		ix = newIndex(s)
	}
	b := &builder{
		r:       r,
		out:     &Record{Files: []string{}, Unknown: []string{}, Flags: []Flag{}, Entities: []EntityChange{}},
		flagged: map[Flag]bool{}, files: map[string]bool{}, open: map[*EntityRule]*EntityChange{},
	}
	err = r.root(func(e *elem) (err error) {
		b.out.FormID, b.out.Version = strings.TrimSpace(e.get("id")), versionOf(e)
		switch {
		case e.get("encrypted") == "yes":
			return r.refuse("encrypted", "")
		case b.out.FormID != s.ID:
			return r.refuse("wrong_form", "")
		case b.out.Version != s.Version:
			return r.refuse("wrong_version", "")
		}
		b.out.Data, err = b.group(ix.top)
		return err
	})
	if err != nil {
		return nil, err
	}
	if b.out.Instance == "" || !shortText(b.out.Instance) || !shortText(b.out.Replaces) {
		return nil, r.refuse("no_instance_id", "")
	}
	for _, c := range b.changes {
		if c.Create || c.Update || c.Undeclared {
			if c.Values == nil {
				c.Values = map[string]string{}
			}
			b.out.Entities = append(b.out.Entities, *c)
		}
	}
	return b.out, nil
}

// builder turns one record into data.
type builder struct {
	r       *reader
	out     *Record
	flagged map[Flag]bool
	files   map[string]bool
	// open holds the entity being described at each level around the present element.
	open    map[*EntityRule]*EntityChange
	changes []*EntityChange
}

func (b *builder) group(p *place) (map[string]any, error) {
	if p.holds != nil {
		// In the order they begin, so that a household comes before its members.
		c := &EntityChange{List: p.holds.List}
		b.changes = append(b.changes, c)
		around := b.open[p.holds]
		b.open[p.holds] = c
		defer func() { b.open[p.holds] = around }()
	}
	data := map[string]any{}
	var seen map[string]bool
	text, err := b.r.inside(func(e *elem) error {
		if e.has(nsJavaRosa, "template") {
			return nil
		}
		k := p.kids[e.name]
		if k == nil && p.field.Path == "" && e.name == "meta" {
			// Every record has this block, whatever the form says.
			k = &place{field: &Field{Path: "meta", Kind: KindGroup, Meta: true}}
		}
		if p.field.Path == "meta" {
			if done, err := b.identity(e, k); done || err != nil {
				return err
			}
		}
		if k == nil || seen[e.name] && k.field.Kind != KindRepeat {
			b.unknown(p.field.Path, e.name)
			return nil
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		seen[e.name] = true
		return b.field(e, k, data)
	})
	if p.field.Path != "" && strings.TrimSpace(text) != "" {
		b.flag(p.field.Path, "type")
	}
	return data, err
}

// identity reads the parts of the meta block that every record has. deprecatedID is added by the
// app that corrects a record, so forms do not list it.
func (b *builder) identity(e *elem, k *place) (done bool, err error) {
	var to *string
	switch e.name {
	case "instanceID":
		to = &b.out.Instance
	case "deprecatedID":
		to = &b.out.Replaces
	case "instanceName":
		to = &b.out.Name
	}
	if to == nil || k != nil {
		return false, nil
	}
	text, err := b.r.inside(nil)
	*to = strings.TrimSpace(text)
	return true, err
}

func (b *builder) field(e *elem, k *place, data map[string]any) error {
	if k.entity != nil {
		if c := b.open[k.entity]; c != nil {
			describeEntity(c, k.entity, e)
		}
	}
	switch k.field.Kind {
	case KindGroup, KindRepeat:
		v, err := b.group(k)
		if err != nil {
			return err
		}
		if k.field.Kind == KindRepeat {
			list, _ := data[e.name].([]any)
			data[e.name] = append(list, v)
		} else if len(v) > 0 {
			data[e.name] = v
		}
		return nil
	}
	text, err := b.r.inside(func(kid *elem) error {
		b.unknown(k.field.Path, kid.name)
		return nil
	})
	if err != nil {
		return err
	}
	b.value(k, text, data)
	return nil
}

func (b *builder) value(k *place, text string, data map[string]any) {
	f := k.field
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		text = ""
	}
	for _, s := range k.saves {
		if c := b.open[s.rule]; c != nil {
			// An empty answer empties the property; a question that was not asked leaves it alone.
			if c.Values == nil {
				c.Values = map[string]string{}
			}
			c.Values[s.property] = text
		}
	}
	switch {
	case k.label != nil && b.open[k.label] != nil:
		b.open[k.label].Label = trimmed
	case f.Path == "meta/instanceID":
		b.out.Instance = trimmed
	case f.Path == "meta/deprecatedID":
		b.out.Replaces = trimmed
	case f.Path == "meta/instanceName":
		b.out.Name = trimmed
	}
	if text == "" {
		return
	}
	v, ok := convert(f.Type, text)
	if !ok {
		b.flag(f.Path, "type")
	}
	if k.choices != nil && !known(k.choices, v) {
		b.flag(f.Path, "choice")
	}
	if f.Type == "binary" && !b.files[trimmed] {
		b.files[trimmed] = true
		b.out.Files = append(b.out.Files, trimmed)
	}
	data[name(f.Path)] = v
}

func known(choices map[string]bool, v any) bool {
	switch v := v.(type) {
	case string:
		return choices[v]
	case []any:
		for _, one := range v {
			if s, ok := one.(string); !ok || !choices[s] {
				return false
			}
		}
	}
	return true
}

// flag marks a field once, however often a repeat shows the same problem.
func (b *builder) flag(path, code string) {
	f := Flag{path, code}
	if !b.flagged[f] {
		b.flagged[f] = true
		b.out.Flags = append(b.out.Flags, f)
	}
}

func (b *builder) unknown(path, name string) {
	if path != "" {
		name = path + "/" + name
	}
	if len(b.out.Unknown) == maxUnknown || len(name) > maxPath || b.flagged[Flag{name, "unknown"}] {
		return
	}
	b.out.Unknown = append(b.out.Unknown, name)
	b.flag(name, "unknown")
}

// describeEntity reads the attributes of an entity element. A record is data, and what it may do to a list
// is for the form to say.
func describeEntity(c *EntityChange, rule *EntityRule, e *elem) {
	version := func(name string) int64 {
		if v, ok := convert("int", e.get(name)); ok {
			return wholeNumber(v)
		}
		return 0
	}
	c.ID = strings.TrimSpace(e.get("id"))
	create, update := truthy(e.get("create")), truthy(e.get("update"))
	c.Create, c.Update = create && rule.Create, update && rule.Update
	c.Undeclared = create != c.Create || update != c.Update
	c.Base, c.Trunk, c.Branch = version("baseVersion"), version("trunkVersion"), strings.TrimSpace(e.get("branchId"))
}

func truthy(s string) bool {
	s = strings.TrimSpace(s)
	return s == "1" || s == "true"
}
