// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// MaxBytes is the largest form or record this package reads.
const MaxBytes = 20 << 20

const (
	maxDepth  = 100
	maxAttrs  = 100
	maxSpaces = 100 // name spaces in force at one place
)

// Name spaces of the ODK XForms specification.
const (
	nsJavaRosa = "http://openrosa.org/javarosa"
	nsOpenRosa = "http://openrosa.org/xforms"
	nsODK      = "http://www.opendatakit.org/xforms"
	nsEntities = "http://www.opendatakit.org/xforms/entities"
	nsXML      = "http://www.w3.org/XML/1998/namespace"
)

var byteOrderMark = []byte("\ufeff")

// elem is the start of an element. Elements are known by their local name: tools use different
// prefixes for the same thing.
type elem struct {
	name  string
	attrs []attr
}

type attr struct{ space, name, value string }

// get returns an attribute that has no prefix.
func (e *elem) get(name string) string { return e.in("", name) }

// in returns an attribute from a name space.
func (e *elem) in(space, name string) string {
	for _, a := range e.attrs {
		if a.name == name && a.space == space {
			return a.value
		}
	}
	return ""
}

// has reports whether an attribute is there, even if it is empty.
func (e *elem) has(space, name string) bool {
	for _, a := range e.attrs {
		if a.name == name && a.space == space {
			return true
		}
	}
	return false
}

// reader walks through XML without building a tree. On top of what encoding/xml checks it refuses
// document types, deep nesting, repeated attributes, unknown prefixes and anything outside the one
// outermost element, so that every other parser reads the same thing.
type reader struct {
	d    *xml.Decoder
	src  []byte        // what d reads
	back map[rune]rune // see respell
	why  error         // ErrForm or ErrRecord
	open []openElem
	max  int // elements still allowed; 0 for no limit
	n    int
	// part is set when reading a piece cut out of a larger document, which lacks its prefixes.
	part bool
}

type openElem struct {
	name   xml.Name
	spaces *space
}

// space is one name space declaration; outer ones follow.
type space struct {
	prefix, uri string
	outer       *space
	n           int
}

func (s *space) find(prefix string) (string, bool) {
	for ; s != nil; s = s.outer {
		if s.prefix == prefix {
			return s.uri, true
		}
	}
	return "", false
}

func newReader(b []byte, why error, max int) (*reader, error) {
	r := &reader{why: why, max: max}
	if len(b) > MaxBytes {
		return nil, r.refuse("too_large", "")
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, r.refuse("not_xml", "not UTF-8")
	}
	// The apps look for these anywhere in the text, comments included, before their own parser sees
	// it. A form accepted here must not be refused there.
	if containsFold(b, "<!DOCTYPE") || containsFold(b, "<!ENTITY") {
		return nil, r.refuse("doctype", "")
	}
	var ok bool
	if r.src, r.back, ok = respell(bytes.TrimPrefix(b, byteOrderMark)); !ok {
		return nil, r.refuse("not_xml", "a name has a letter that XML does not allow there")
	}
	r.d = xml.NewDecoder(bytes.NewReader(r.src))
	return r, nil
}

func containsFold(b []byte, upper string) bool {
	for {
		i := bytes.Index(b, []byte("<!"))
		if i < 0 {
			return false
		}
		b = b[i:]
		if len(b) >= len(upper) && strings.EqualFold(string(b[:len(upper)]), upper) {
			return true
		}
		b = b[2:]
	}
}

// next returns the next start (with its elem) or text; an end is a nil elem and nil text.
func (r *reader) next() (*elem, []byte, error) {
	for {
		t, err := r.d.RawToken()
		if err != nil {
			if errors.Is(err, io.EOF) {
				if len(r.open) > 0 {
					return nil, nil, r.refuse("not_xml", "it ends too early")
				}
				return nil, nil, io.EOF
			}
			// The message may quote the text, which can be an answer, so only the line is given.
			var bad *xml.SyntaxError
			if errors.As(err, &bad) {
				return nil, nil, r.refuse("not_xml", fmt.Sprintf("line %d", bad.Line))
			}
			return nil, nil, r.refuse("not_xml", "")
		}
		switch t := t.(type) {
		case xml.StartElement:
			t.Name = r.respelt(t.Name)
			for i := range t.Attr {
				t.Attr[i].Name = r.respelt(t.Attr[i].Name)
			}
			e, err := r.start(t)
			return e, nil, err
		case xml.EndElement:
			if len(r.open) == 0 || r.open[len(r.open)-1].name != r.respelt(t.Name) {
				return nil, nil, r.refuse("not_xml", "a closing tag does not match")
			}
			r.open = r.open[:len(r.open)-1]
			return nil, nil, nil
		case xml.CharData:
			if len(t) == 0 {
				continue
			}
			return nil, t, nil
		case xml.Directive:
			return nil, nil, r.refuse("doctype", "")
		}
	}
}

func (r *reader) start(t xml.StartElement) (*elem, error) {
	if len(r.open) >= maxDepth {
		return nil, r.refuse("too_deep", "")
	}
	if r.n++; r.max > 0 && r.n > r.max {
		return nil, r.refuse("too_many_elements", "")
	}
	if len(t.Attr) > maxAttrs {
		return nil, r.refuse("too_many_attributes", t.Name.Local)
	}
	if strings.Contains(t.Name.Local, ":") {
		return nil, r.refuse("not_xml", "a name starts or ends with a colon")
	}
	var in *space
	if len(r.open) > 0 {
		in = r.open[len(r.open)-1].spaces
	}
	for _, a := range t.Attr {
		prefix := ""
		switch {
		case a.Name.Space == "xmlns":
			prefix = a.Name.Local
		case a.Name.Space != "" || a.Name.Local != "xmlns":
			continue
		}
		s := &space{prefix: prefix, uri: a.Value, outer: in, n: 1}
		if in != nil {
			s.n += in.n
		}
		if s.n > maxSpaces {
			return nil, r.refuse("too_many_attributes", t.Name.Local)
		}
		in = s
	}
	e := &elem{name: t.Name.Local}
	if _, err := r.uri(in, t.Name.Space); err != nil {
		return nil, err
	}
	for i, a := range t.Attr {
		for _, b := range t.Attr[:i] {
			if a.Name == b.Name {
				return nil, r.refuse("not_xml", "an attribute is given twice")
			}
		}
		if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
			continue
		}
		uri, err := r.uri(in, a.Name.Space)
		if err != nil {
			return nil, err
		}
		if uri != "" && e.has(uri, a.Name.Local) {
			return nil, r.refuse("not_xml", "an attribute is given twice")
		}
		e.attrs = append(e.attrs, attr{uri, a.Name.Local, a.Value})
	}
	r.open = append(r.open, openElem{t.Name, in})
	return e, nil
}

func (r *reader) uri(in *space, prefix string) (string, error) {
	if prefix == "" {
		// Attributes without a prefix are in no name space, and elements are known by local name.
		return "", nil
	}
	if prefix == "xml" {
		return nsXML, nil
	}
	uri, ok := in.find(prefix)
	if !ok && !r.part {
		return "", r.refuse("not_xml", "unknown prefix "+prefix)
	}
	return uri, nil
}

// root reads the outermost element and calls fn inside it.
func (r *reader) root(fn func(*elem) error) error {
	seen := false
	for {
		e, text, err := r.next()
		switch {
		case errors.Is(err, io.EOF):
			if !seen {
				return r.refuse("not_xml", "it is empty")
			}
			return nil
		case err != nil:
			return err
		case e != nil:
			if seen {
				return r.refuse("not_xml", "it has two outermost elements")
			}
			seen = true
			if err := r.finish(func() error { return fn(e) }); err != nil {
				return err
			}
			if r.part {
				return nil
			}
		case len(bytes.TrimSpace(text)) > 0:
			return r.refuse("not_xml", "it has text outside the outermost element")
		}
	}
}

// finish runs fn, which may read some or all of the element just opened, and skips the rest of it.
func (r *reader) finish(fn func() error) error {
	outside := len(r.open) - 1
	if err := fn(); err != nil {
		return err
	}
	for len(r.open) > outside {
		if _, _, err := r.next(); err != nil {
			return err
		}
	}
	return nil
}

// inside calls each for every child of the element just opened and returns the text that stands
// directly inside it. What each leaves unread is skipped.
func (r *reader) inside(each func(*elem) error) (string, error) {
	return r.mixed(func(e *elem, _ *strings.Builder) error {
		if each == nil {
			return nil
		}
		return each(e)
	})
}

// children is inside for elements whose text does not matter.
func (r *reader) children(each func(*elem) error) error {
	_, err := r.inside(each)
	return err
}

// mixed is inside for children that become part of the text; each adds to the text so far.
func (r *reader) mixed(each func(*elem, *strings.Builder) error) (string, error) {
	var b strings.Builder
	for {
		e, text, err := r.next()
		switch {
		case err != nil:
			return "", err
		case e != nil:
			if err := r.finish(func() error { return each(e, &b) }); err != nil {
				return "", err
			}
		case text != nil:
			b.Write(text)
		default:
			return b.String(), nil
		}
	}
}

func (r *reader) refuse(code, detail string) error { return &Refusal{r.why, code, detail} }

// Refusal says why a form or record was refused. It wraps ErrForm or ErrRecord.
type Refusal struct {
	kind error
	// Code is short snake_case; the website has the wording.
	Code string
	// Detail names the place in the form: a field path, a file name, a line. Never an answer.
	Detail string
}

func (r *Refusal) Error() string {
	if r.Detail == "" {
		return fmt.Sprintf("%v: %s", r.kind, r.Code)
	}
	return fmt.Sprintf("%v: %s: %s", r.kind, r.Code, r.Detail)
}

func (r *Refusal) Unwrap() error { return r.kind }
