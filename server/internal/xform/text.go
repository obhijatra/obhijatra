// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// outputMark stands around the expression of an <output> until it is known which question shows the
// text, because the expression may be relative to it. XML cannot contain this character.
const outputMark = "\x00"

// untranslated is the language name pyxform gives to a form whose columns name no language.
const untranslated = "default"

// missing is what pyxform writes where a translation has not been filled in.
const missing = "-"

// maxWording limits all labels, hints and choices together, in bytes.
const maxWording = 2 * MaxBytes

// itext reads the translated texts.
func (p *parser) itext() error {
	first := ""
	err := p.r.children(func(e *elem) error {
		if e.name != "translation" {
			return nil
		}
		lang := strings.TrimSpace(e.get("lang"))
		if !slices.Contains(p.s.Languages, lang) {
			p.s.Languages = append(p.s.Languages, lang)
		}
		if first == "" {
			first = lang
		}
		if d := e.get("default"); d == "true()" || d == "true" {
			p.s.DefaultLanguage = lang
		}
		return p.r.children(func(e *elem) error {
			if e.name != "text" {
				return nil
			}
			return p.translation(e.get("id"), lang)
		})
	})
	if err != nil {
		return err
	}
	if p.s.DefaultLanguage == "" {
		p.s.DefaultLanguage = first
	}
	plain := len(p.s.Languages) == 1 && (first == untranslated || first == "")
	if plain {
		p.s.Languages, p.s.DefaultLanguage = []string{}, ""
	}
	for id, t := range p.texts {
		p.texts[id] = tidy(t, plain)
	}
	return nil
}

// translation reads one text in one language: its wording, and the media that go with it.
func (p *parser) translation(id, lang string) error {
	wording := map[string]string{}
	err := p.r.children(func(e *elem) error {
		if e.name != "value" {
			return nil
		}
		text, err := p.words(func(expression string) string { return outputMark + expression + outputMark })
		text = strings.TrimSpace(text)
		form := e.get("form")
		if form == "" || form == "long" || form == "short" {
			wording[form] = text
		} else {
			p.file(text)
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, form := range []string{"", "long", "short"} {
		if w := wording[form]; w != "" {
			if p.texts[id] == nil {
				p.texts[id] = Text{}
			}
			p.texts[id][lang] = w
			return nil
		}
	}
	return nil
}

// tidy drops the marks for missing translations, so that readers fall back to a language that has
// the text. A text that is "-" in every language is kept.
func tidy(t Text, plain bool) Text {
	real := false
	for _, w := range t {
		real = real || w != missing
	}
	out := Text{}
	for lang, w := range t {
		if real && w == missing {
			continue
		}
		if plain {
			lang = ""
		}
		out[lang] = w
	}
	return out
}

// words returns the text of the element just opened. output says what stands for an <output>.
func (p *parser) words(output func(expression string) string) (string, error) {
	return p.r.mixed(func(e *elem, b *strings.Builder) error {
		if e.name == "output" {
			expression := e.get("value")
			if expression == "" {
				expression = e.get("ref")
			}
			b.WriteString(output(expression))
			return nil
		}
		inner, err := p.words(output)
		b.WriteString(inner)
		return err
	})
}

var itextRef = regexp.MustCompile(`^\s*jr:itext\(\s*(?:'([^']*)'|"([^"]*)")\s*\)\s*$`)

// label reads a label or hint: a reference to a translated text, or the text itself.
func (p *parser) label(e *elem, context string) (Text, error) {
	text, err := p.words(func(expression string) string { return p.output(expression, context) })
	if err != nil {
		return nil, err
	}
	if m := itextRef.FindStringSubmatch(e.get("ref")); m != nil {
		if t := p.text(m[1]+m[2], context); len(t) > 0 {
			return t, nil
		}
	}
	if text = strings.TrimSpace(text); text == "" {
		return nil, nil
	}
	return Text{"": text}, nil
}

// text returns a translated text as shown at a question.
func (p *parser) text(id, context string) Text {
	t := p.texts[id]
	copied := false
	for lang, w := range t {
		// One long text shown at every question would be written out once for each.
		if p.wording += len(w); p.wording > maxWording {
			return nil
		}
		if !strings.Contains(w, outputMark) {
			continue
		}
		if !copied {
			// The same text may be shown elsewhere, where a relative reference means something else.
			t, copied = maps.Clone(t), true
		}
		parts := strings.Split(w, outputMark)
		for i := 1; i < len(parts); i += 2 {
			parts[i] = p.output(parts[i], context)
		}
		t[lang] = strings.Join(parts, "")
	}
	return t
}

var choiceName = regexp.MustCompile(`^\s*jr:choice-name\(\s*([^,\s]+)\s*,`)

// output is what stands in a label for a value of the record: ${path}, or an ellipsis for anything
// that is more than the answer to one question.
func (p *parser) output(expression, context string) string {
	if m := choiceName.FindStringSubmatch(expression); m != nil {
		expression = m[1]
	}
	path, attribute, ok := p.where(expression, context)
	if !ok || attribute != "" || p.nodes[path] == nil {
		return "…"
	}
	return "${" + path + "}"
}

// In returns the wording in a language, or in the form's default language, or whatever there is.
func (t Text) In(language, fallback string) string {
	for _, l := range []string{language, fallback, ""} {
		if w := t[l]; w != "" {
			return w
		}
	}
	for _, l := range slices.Sorted(maps.Keys(t)) {
		if t[l] != "" {
			return t[l]
		}
	}
	return ""
}
