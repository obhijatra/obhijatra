// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/xmlname"
)

const (
	maxFields  = 50_000
	maxChoices = 200_000
	maxPath    = 1000 // bytes
	maxIDRunes = 255
	// The newest version of ODK's entities specification this package understands.
	entitiesYear, entitiesMinor = 2025, 1
)

// Parse reads a form. A refusal is a *Refusal that wraps ErrForm.
func Parse(form []byte) (*Schema, error) {
	r, err := newReader(form, ErrForm, 0)
	if err != nil {
		return nil, err
	}
	p := &parser{
		r:     r,
		s:     &Schema{Languages: []string{}, Fields: []Field{}, Files: []string{}, Entities: []EntityRule{}},
		nodes: map[string]*node{}, bindIDs: map[string]string{}, texts: map[string]Text{},
		instances: map[string]instance{}, lists: map[itemset]*[]Choice{}, files: map[string]bool{},
	}
	if err := r.root(p.document); err != nil {
		return nil, err
	}
	if p.root == nil {
		return nil, r.refuse("no_instance", "")
	}
	return p.finish()
}

// node is one node of the primary instance.
type node struct {
	field Field
	kids  []*node
	attrs []attr
	// twice is set when the node stands more than once in the same place.
	twice bool
	// Bodies seen for this node.
	control, group, repeat bool
	calculated             bool // by an action, not by its bind
	preloaded              bool
	saveTo                 string
	list                   itemset
}

// instance is a secondary instance: a file, or a piece of the form that holds a list.
type instance struct {
	file   string
	inside []byte
}

type parser struct {
	r     *reader
	s     *Schema
	root  *node
	name  string // of the root element
	nodes map[string]*node

	binds     []*elem
	bindIDs   map[string]string
	actions   []action
	texts     map[string]Text
	instances map[string]instance
	lists     map[itemset]*[]Choice
	files     map[string]bool
	fields    int
	choices   int
	wording   int
}

type action struct{ name, ref, context string }

func (p *parser) document(e *elem) error {
	if e.name == "model" {
		return p.unknown(e)
	}
	return p.r.children(func(e *elem) error {
		switch e.name {
		case "head":
			return p.r.children(func(e *elem) error {
				switch e.name {
				case "title":
					title, err := p.r.inside(nil)
					p.s.Title = strings.Join(strings.Fields(title), " ")
					return err
				case "model":
					if p.root != nil {
						return nil // a second model is not part of the profile
					}
					return p.model(e)
				}
				return p.unknown(e)
			})
		case "body":
			if p.root == nil {
				return p.r.refuse("no_instance", "")
			}
			return p.body("", nil)
		}
		return p.unknown(e)
	})
}

// unknown reads past an element that means nothing here. JavaRosa, the engine of the phones, looks inside such elements
// for the model and takes the first that it meets. So one that stands in another place than the head would be another
// form than the one that is read here, and could send its records to another server (Submissions).
func (p *parser) unknown(e *elem) error {
	if e.name == "model" {
		return p.r.refuse("model_hidden", "")
	}
	return p.r.children(p.unknown)
}

func (p *parser) model(e *elem) error {
	if v := e.in(nsEntities, "entities-version"); v != "" && !entitiesKnown(v) {
		return p.r.refuse("entities_version", v)
	}
	first := true
	err := p.r.children(func(e *elem) error {
		switch e.name {
		case "itext":
			return p.itext()
		case "instance":
			if first {
				first = false
				return p.r.children(p.primary)
			}
			return p.secondary(e)
		case "bind":
			p.binds = append(p.binds, e)
		case "submission":
			p.s.EncryptionKey = strings.TrimSpace(e.get("base64RsaPublicKey"))
			p.s.Sending = Sending{URL: e.get("action"), AutoSend: e.in(nsOpenRosa, "auto-send"), AutoDelete: e.in(nsOpenRosa, "auto-delete"), Editable: e.in(nsODK, "client-editable") == "true"}
		case "setvalue", "setgeopoint", "recordaudio":
			p.actions = append(p.actions, action{e.name, e.get("ref"), ""})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if p.root == nil {
		return p.r.refuse("no_instance", "")
	}
	return p.bindAll()
}

// entitiesKnown reports whether v ("2024.1.0") is a version this package can read.
func entitiesKnown(v string) bool {
	parts := strings.Split(v, ".")
	year, err := strconv.Atoi(parts[0])
	if err != nil || year > entitiesYear {
		return false
	}
	if year < entitiesYear || len(parts) < 2 {
		return true
	}
	minor, err := strconv.Atoi(parts[1])
	return err == nil && minor <= entitiesMinor
}

// primary reads the primary instance: the shape of every record.
func (p *parser) primary(e *elem) error {
	if p.root != nil {
		return nil
	}
	p.s.ID = strings.TrimSpace(e.get("id"))
	if p.s.ID == "" || !shortText(p.s.ID) {
		return p.r.refuse("no_form_id", "")
	}
	p.s.Version = versionOf(e)
	if !shortText(p.s.Version) {
		return p.r.refuse("version_too_long", "")
	}
	p.name = e.name
	p.root = &node{attrs: e.attrs}
	return p.shape(p.root)
}

func versionOf(e *elem) string {
	if v := e.get("version"); v != "" {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(e.in(nsOpenRosa, "version"))
}

func shortText(s string) bool {
	return utf8.RuneCountInString(s) <= maxIDRunes && strings.IndexFunc(s, unicode.IsControl) < 0
}

func (p *parser) shape(n *node) error {
	var here map[string]bool
	return p.r.children(func(e *elem) error {
		path := e.name
		if n != p.root {
			path = n.field.Path + "/" + e.name
		}
		if len(path) > maxPath {
			return p.r.refuse("path_too_long", "")
		}
		kid := p.nodes[path]
		if kid == nil {
			if p.fields++; p.fields > maxFields {
				return p.r.refuse("too_many_fields", "")
			}
			kid = &node{field: Field{Path: path}, attrs: e.attrs}
			p.nodes[path] = kid
			n.kids = append(n.kids, kid)
		}
		// Templates and first instances of a repeat stand side by side. Anything else that does
		// could not be told apart in a record.
		if here[e.name] {
			kid.twice = true
		}
		if here == nil {
			here = map[string]bool{}
		}
		here[e.name] = true
		return p.shape(kid)
	})
}

// secondary notes where a list comes from. Lists inside the form are read later, when the questions
// that use them have said which parts they need.
func (p *parser) secondary(e *elem) error {
	id, src := e.get("id"), e.get("src")
	if src != "" {
		p.instances[id] = instance{file: p.file(src)}
		return nil
	}
	from := p.r.d.InputOffset()
	if err := p.r.children(nil); err != nil {
		return err
	}
	p.instances[id] = instance{inside: p.r.src[from:p.r.d.InputOffset()]}
	return nil
}

// file returns the name of the attachment that a jr:// address asks for and notes that the form
// needs it. Addresses that are not files, such as jr://instance/last-saved, give "".
func (p *parser) file(address string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(address), "jr://")
	kind, name, _ := strings.Cut(rest, "/")
	if !ok || name == "" || kind == "instance" || strings.Contains(name, outputMark) {
		return ""
	}
	p.files[name] = true
	return name
}

// where turns a reference into a path without the root, and an attribute if it names one. context is
// the path that relative references start from. References with conditions or functions are not paths.
func (p *parser) where(ref, context string) (path, attribute string, ok bool) {
	ref = strings.TrimSpace(ref)
	rest, absolute := strings.CutPrefix(ref, "/")
	if ref == "" || len(ref) > 4*maxPath {
		return "", "", false
	}
	var at []string
	if !absolute {
		rest = strings.TrimPrefix(rest, "current()/")
		if context != "" {
			at = strings.Split(context, "/")
		}
	}
	steps := strings.Split(rest, "/")
	if absolute {
		if local(steps[0]) != p.name {
			return "", "", false
		}
		steps = steps[1:]
	}
	for i, s := range steps {
		switch {
		case s == ".":
		case s == "..":
			if len(at) == 0 {
				return "", "", false
			}
			at = at[:len(at)-1]
		case strings.HasPrefix(s, "@") && i == len(steps)-1:
			attribute = local(s[1:])
		case nameText(s):
			at = append(at, local(s))
		default:
			return "", "", false
		}
	}
	return strings.Join(at, "/"), attribute, true
}

// local drops the prefix of a name.
func local(name string) string {
	if _, after, ok := strings.Cut(name, ":"); ok {
		return after
	}
	return name
}

// nameText reports whether a step of a reference is a name, perhaps with a prefix.
func nameText(s string) bool {
	prefix, _, ok := strings.Cut(s, ":")
	return xmlname.Is(local(s)) && (!ok || xmlname.Is(prefix))
}

// bindAll applies the binds, which may stand before or after the instance.
func (p *parser) bindAll() error {
	for _, b := range p.binds {
		path, attribute, ok := p.where(b.get("nodeset"), "")
		n := p.at(path)
		if !ok || n == nil || attribute != "" && !slices.ContainsFunc(n.attrs, func(a attr) bool { return a.name == attribute }) {
			return p.r.refuse("bind_outside", cut(b.get("nodeset")))
		}
		if id := b.get("id"); id != "" {
			p.bindIDs[id] = path
		}
		if attribute != "" || n == p.root {
			continue
		}
		f := &n.field
		if t := b.get("type"); t != "" {
			f.Type = dataType(t)
		}
		f.ReadOnly = f.ReadOnly || always(b.get("readonly"))
		f.Required = f.Required || always(b.get("required"))
		f.Calculated = f.Calculated || b.has("", "calculate")
		n.preloaded = n.preloaded || b.in(nsJavaRosa, "preload") != ""
		if s := b.in(nsEntities, "saveto"); s != "" {
			n.saveTo = s
		}
	}
	p.binds = nil
	return nil
}

func (p *parser) at(path string) *node {
	if path == "" {
		return p.root
	}
	return p.nodes[path]
}

// always reports whether a condition is true whatever the answers are.
func always(expression string) bool { return strings.TrimSpace(expression) == "true()" }

func cut(s string) string {
	if len(s) > 200 {
		return strings.ToValidUTF8(s[:200], "") + "…"
	}
	return s
}

// Names that other tools use for the types of the specification. Unknown types are text.
var types = map[string]string{
	"string": "string", "int": "int", "integer": "int", "long": "int", "decimal": "decimal", "double": "decimal", "float": "decimal",
	"boolean": "boolean", "date": "date", "time": "time", "dateTime": "dateTime", "geopoint": "geopoint", "geotrace": "geotrace",
	"geoshape": "geoshape", "binary": "binary", "base64Binary": "binary", "barcode": "barcode", "intent": "intent",
	"select": "select", "select1": "select1", "rank": "rank",
}

func dataType(t string) string {
	if known := types[local(strings.TrimSpace(t))]; known != "" {
		return known
	}
	return "string"
}

// body reads groups, repeats and controls. context is the path of the group or repeat around them;
// label is where a group that only wraps a repeat leaves its label for it.
func (p *parser) body(context string, label *Text) error {
	return p.r.children(func(e *elem) error { return p.part(e, context, label) })
}

func (p *parser) part(e *elem, context string, label *Text) error {
	switch e.name {
	case "group":
		return p.group(e, context)
	case "repeat":
		return p.repeat(e, context, label)
	case "input", "secret", "select", "select1", "rank", "upload", "range", "trigger":
		return p.control(e, context)
	case "setvalue", "setgeopoint", "recordaudio":
		p.actions = append(p.actions, action{e.name, e.get("ref"), context})
		return nil
	case "label", "hint", "help", "alert":
		return nil
	}
	return p.body(context, nil)
}

func (p *parser) group(e *elem, context string) error {
	n := (*node)(nil)
	if path, ok := p.target(e, context); ok {
		n = p.at(path)
		if n != nil {
			context = path
		}
	}
	var label Text
	err := p.r.children(func(e *elem) (err error) {
		if e.name == "label" {
			label, err = p.label(e, context)
			return err
		}
		return p.part(e, context, &label)
	})
	if err != nil || n == nil || n == p.root {
		return err
	}
	n.group = true
	if len(n.field.Label) == 0 {
		n.field.Label = label
	}
	if n.field.Appearance == "" {
		n.field.Appearance = strings.TrimSpace(e.get("appearance"))
	}
	return nil
}

func (p *parser) repeat(e *elem, context string, outer *Text) error {
	path, ok := p.target(e, context)
	n := p.nodes[path]
	if !ok || n == nil {
		return p.r.refuse("control_outside", cut(e.get("nodeset")))
	}
	if n.repeat || n.control {
		return p.r.refuse("two_controls", path)
	}
	n.repeat = true
	if outer != nil {
		n.field.Label = *outer
	}
	if a := strings.TrimSpace(e.get("appearance")); a != "" {
		n.field.Appearance = a
	}
	return p.r.children(func(e *elem) error {
		if e.name == "label" {
			label, err := p.label(e, path)
			if len(label) > 0 {
				n.field.Label = label
			}
			return err
		}
		return p.part(e, path, nil)
	})
}

// target finds the node that a body element is for.
func (p *parser) target(e *elem, context string) (string, bool) {
	for _, name := range []string{"ref", "nodeset"} {
		if v := e.get(name); v != "" {
			path, attribute, ok := p.where(v, context)
			return path, ok && attribute == ""
		}
	}
	path, ok := p.bindIDs[e.get("bind")]
	return path, ok
}

func (p *parser) control(e *elem, context string) error {
	path, ok := p.target(e, context)
	n := p.nodes[path]
	if !ok || n == nil {
		return p.r.refuse("control_outside", cut(e.get("ref")))
	}
	if n.control || n.repeat {
		return p.r.refuse("two_controls", path)
	}
	n.control = true
	f := &n.field
	f.Control, f.Appearance = e.name, strings.TrimSpace(e.get("appearance"))
	switch e.name {
	case "secret":
		f.Control = "input"
	case "select", "select1", "rank":
		f.Type = e.name
	case "upload":
		f.Type, f.Media = "binary", strings.TrimSpace(e.get("mediatype"))
	case "input":
		if e.get("query") != "" {
			// A list too long for the form: the apps look the choices up in a file of their own.
			f.Control, f.Type, f.ChoicesFrom = "select1", "select1", queryFile
			p.files[f.ChoicesFrom] = true
		}
	}
	var items []Choice
	err := p.r.children(func(e *elem) (err error) {
		switch e.name {
		case "label":
			f.Label, err = p.label(e, path)
			return err
		case "hint":
			f.Hint, err = p.label(e, path)
			return err
		case "item":
			c, err := p.item(path)
			items = append(items, c)
			return errors.Join(err, p.oneMoreChoice())
		case "itemset":
			n.list, err = p.itemset(e)
			return err
		}
		return p.part(e, path, nil)
	})
	if err != nil {
		return err
	}
	if m := searchCall.FindStringSubmatch(f.Appearance); m != nil {
		// The items name columns of the file, not choices.
		f.ChoicesFrom = m[1]
		if !strings.HasSuffix(strings.ToLower(f.ChoicesFrom), ".csv") {
			f.ChoicesFrom += ".csv"
		}
		p.files[f.ChoicesFrom] = true
		return nil
	}
	f.Choices = items
	return nil
}

// queryFile is where the apps look for the choices of a question with the attribute query.
const queryFile = "itemsets.csv"

var searchCall = regexp.MustCompile(`(?:^|\s)search\(\s*['"]([^'"]+)['"]`)

func (p *parser) oneMoreChoice() error {
	if p.choices++; p.choices > maxChoices {
		return p.r.refuse("too_many_choices", "")
	}
	return nil
}

func (p *parser) item(context string) (Choice, error) {
	c := Choice{Label: Text{}}
	err := p.r.children(func(e *elem) (err error) {
		switch e.name {
		case "value":
			c.Value, err = p.r.inside(nil)
			c.Value = strings.TrimSpace(c.Value)
		case "label":
			var t Text
			if t, err = p.label(e, context); t != nil {
				c.Label = t
			}
		}
		return err
	})
	return c, err
}

// finish puts everything together once the whole form has been read.
func (p *parser) finish() (*Schema, error) {
	for _, a := range p.actions {
		path, attribute, ok := p.where(a.ref, a.context)
		n := p.nodes[path]
		if !ok || n == nil || attribute != "" || n.control {
			continue
		}
		switch a.name {
		case "setvalue":
			n.calculated = true
		case "recordaudio":
			n.field.Media = "audio/*"
			n.preloaded = true
		default:
			n.preloaded = true
		}
	}
	if err := p.fillLists(); err != nil {
		return nil, err
	}
	if p.wording > maxWording {
		return nil, p.r.refuse("too_large", "")
	}
	if err := p.describe(p.root, nil, false); err != nil {
		return nil, err
	}
	for f := range p.files {
		p.s.Files = append(p.s.Files, f)
	}
	slices.Sort(p.s.Files)
	if p.s.Title == "" {
		p.s.Title = p.s.ID
	}
	p.s.index = newIndex(p.s)
	return p.s, nil
}

// describe lists the nodes below n in order. rule is the nearest entity around them.
func (p *parser) describe(n *node, rule *int, meta bool) error {
	for _, k := range n.kids {
		if name(k.field.Path) != "meta" {
			continue
		}
		for _, e := range k.kids {
			if name(e.field.Path) == "entity" {
				i, err := p.rule(n, e)
				if err != nil {
					return err
				}
				rule = &i
			}
		}
	}
	for _, k := range n.kids {
		f := &k.field
		switch {
		case k.repeat:
			f.Kind = KindRepeat
		case len(k.kids) > 0 || k.group:
			f.Kind = KindGroup
		default:
			f.Kind = KindValue
		}
		if k.twice && !k.repeat {
			return p.r.refuse("duplicate_field", f.Path)
		}
		inMeta := meta || name(f.Path) == "meta" && (n == p.root || slices.ContainsFunc(k.kids, func(e *node) bool { return name(e.field.Path) == "entity" }))
		f.Meta = inMeta || k.preloaded && !k.control
		if f.Kind == KindValue {
			if f.Type == "" {
				f.Type = "string"
			}
			f.Calculated = f.Calculated || k.calculated
			if f.Path == "meta/audit" {
				f.Media = "text/csv"
			}
		} else {
			f.Type, f.Control, f.Media, f.Choices, f.ChoicesFrom = "", "", "", nil, ""
		}
		if k.saveTo != "" {
			if rule == nil {
				return p.r.refuse("entity_missing", f.Path)
			}
			p.s.Entities[*rule].SaveTo[k.saveTo] = f.Path
		}
		p.s.Fields = append(p.s.Fields, *f)
		if err := p.describe(k, rule, inMeta); err != nil {
			return err
		}
	}
	return nil
}

// rule adds the entity declared in e, which belongs to the records or repeats made of at.
func (p *parser) rule(at, e *node) (int, error) {
	list := ""
	r := EntityRule{At: at.field.Path, SaveTo: map[string]string{}}
	for _, a := range e.attrs {
		switch a.name {
		case "dataset":
			list = strings.TrimSpace(a.value)
		case "create":
			r.Create = true
		case "update":
			r.Update = true
		}
	}
	if list == "" || !shortText(list) {
		return 0, p.r.refuse("entity_list_missing", e.field.Path)
	}
	r.List = list
	p.s.Entities = append(p.s.Entities, r)
	return len(p.s.Entities) - 1, nil
}

// name returns the last part of a path.
func name(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// parent returns the path of the group or repeat around a field; empty at the top.
func parent(path string) string { return path[:max(0, strings.LastIndexByte(path, '/'))] }
