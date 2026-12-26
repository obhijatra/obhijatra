// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strings"
)

// itemset says where the choices of a question are: in which secondary instance, at which steps
// ("root/item"), and which children hold the value and the label.
type itemset struct {
	instance, steps string
	value, label    string
	// itext is set when the label child holds the name of a translated text instead of wording.
	itext bool
}

func (p *parser) itemset(e *elem) (itemset, error) {
	var s itemset
	s.instance, s.steps = listAddress(e.get("nodeset"))
	err := p.r.children(func(e *elem) error {
		ref := e.get("ref")
		switch e.name {
		case "value":
			s.value = childName(ref)
		case "label":
			if m := itextOfChild.FindStringSubmatch(ref); m != nil {
				s.label, s.itext = childName(m[1]), true
			} else {
				s.label = childName(ref)
			}
		}
		return nil
	})
	return s, err
}

var itextOfChild = regexp.MustCompile(`^\s*jr:itext\(\s*([^'"()]+?)\s*\)\s*$`)

func childName(ref string) string {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "./")
	if !nameText(ref) {
		return ""
	}
	return local(ref)
}

var listStart = regexp.MustCompile(`^\s*(?:randomize\(\s*)?instance\(\s*(?:'([^']*)'|"([^"]*)")\s*\)\s*/`)

// listAddress reads the secondary instance and the steps of an itemset such as
// randomize(instance('crops')/root/item[zone = /data/zone], 42). Conditions are dropped: they need
// answers. Choices taken from the record itself, such as a repeat, give "".
func listAddress(nodeset string) (instance, steps string) {
	m := listStart.FindStringSubmatch(nodeset)
	if m == nil {
		return "", ""
	}
	var b strings.Builder
	depth, quote := 0, rune(0)
	for _, r := range nodeset[len(m[0]):] {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			continue
		case depth > 0 && (r == '\'' || r == '"'):
			quote = r
			continue
		case r == '[':
			depth++
			continue
		case r == ']':
			depth--
			continue
		case depth > 0:
			continue
		}
		if r == ',' || r == ')' {
			break
		}
		b.WriteRune(r)
	}
	parts := strings.Split(b.String(), "/")
	for i := range parts {
		if parts[i] = strings.TrimSpace(parts[i]); !nameText(parts[i]) {
			return "", ""
		}
		parts[i] = local(parts[i])
	}
	return m[1] + m[2], strings.Join(parts, "/")
}

// fillLists gives every question its choices. Each list in the form is read once, however many
// questions use it, and they all share the result.
func (p *parser) fillLists() error {
	wanted := map[string]map[string][]itemset{} // by instance, then by steps
	for _, n := range p.nodes {
		s := n.list
		if s.instance == "" || n.field.ChoicesFrom != "" {
			continue
		}
		in := p.instances[s.instance]
		if in.inside == nil {
			n.field.ChoicesFrom = in.file
			continue
		}
		if p.lists[s] != nil {
			continue
		}
		p.lists[s] = &[]Choice{}
		if wanted[s.instance] == nil {
			wanted[s.instance] = map[string][]itemset{}
		}
		wanted[s.instance][s.steps] = append(wanted[s.instance][s.steps], s)
	}
	for id, lists := range wanted {
		if err := p.readList(p.instances[id].inside, lists); err != nil {
			return err
		}
	}
	for _, n := range p.nodes {
		if l := p.lists[n.list]; l != nil && n.field.ChoicesFrom == "" {
			n.field.Choices = *l
		}
	}
	return nil
}

func (p *parser) readList(b []byte, lists map[string][]itemset) error {
	r := &reader{d: xml.NewDecoder(bytes.NewReader(b)), back: p.r.back, why: ErrForm, part: true}
	var walk func(e *elem, at string) error
	walk = func(e *elem, at string) error {
		at += e.name
		sets := lists[at]
		if sets == nil {
			return r.children(func(e *elem) error { return walk(e, at+"/") })
		}
		parts := map[string]string{}
		err := r.children(func(e *elem) error {
			text, err := r.inside(nil)
			parts[e.name] = strings.TrimSpace(text)
			return err
		})
		if err != nil {
			return err
		}
		for _, s := range sets {
			if err := p.oneMoreChoice(); err != nil {
				return err
			}
			c := Choice{Value: parts[s.value], Label: Text{}}
			if label := parts[s.label]; s.itext {
				if t := p.text(label, ""); t != nil {
					c.Label = t
				}
			} else if label != "" {
				c.Label = Text{"": label}
			}
			*p.lists[s] = append(*p.lists[s], c)
		}
		return nil
	}
	return r.root(func(e *elem) error { return walk(e, "") })
}
