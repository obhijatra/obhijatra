// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"bytes"
	"encoding/xml"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/xmlname"
)

// encoding/xml knows only the names of XML 1.0 before its fifth edition, which leaves out letters
// that Unicode got later, among them the Bangla letter khanda ta (U+09CE). ODK's tools allow them.
//
// respell puts another letter in the place of each letter that encoding/xml would refuse, and only
// inside tags and outside quotes, where nothing but names can stand; the text and the attributes of a
// document stay as they are. The letters it uses occur in no other name of the document, so back
// tells exactly which letter was meant. All checks of the reader run on the result as usual.
//
// ok is false when a tag holds a letter that XML does not allow there.
func respell(b []byte) (out []byte, back map[rune]rune, ok bool) {
	used, to := map[rune]bool{}, map[rune]rune{}
	type spot struct {
		r     rune
		first bool
	}
	takes := map[spot]bool{}
	ok = true
	eachNameLetter(b, func(_ int, r rune, first bool) {
		s := spot{r, first}
		known, seen := takes[s]
		if !seen {
			ok = ok && (xmlname.Starts(r) || !first && xmlname.Continues(r))
			known = decoderTakes(r, first)
			takes[s] = known
		}
		used[r] = true
		if !known {
			to[r] = 0
		}
	})
	if !ok || len(to) == 0 {
		return b, nil, ok
	}
	// Chinese characters are plenty, and every edition of XML allows them anywhere in a name.
	back = make(map[rune]rune, len(to))
	free := rune(0x4E00)
	for r := range to {
		for used[free] {
			free++
		}
		if free > 0x9FA5 {
			return b, nil, false // nobody needs thousands of different letters in names
		}
		to[r], back[free] = free, r
		free++
	}
	out = make([]byte, 0, len(b)+len(b)/8)
	from := 0
	eachNameLetter(b, func(at int, r rune, _ bool) {
		if y := to[r]; y != 0 {
			out = utf8.AppendRune(append(out, b[from:at]...), y)
			from = at + utf8.RuneLen(r)
		}
	})
	return append(out, b[from:]...), back, true
}

// decoderTakes asks encoding/xml itself, so this stays right if its tables ever change.
func decoderTakes(r rune, first bool) bool {
	doc := "<a" + string(r) + "/>"
	if first {
		doc = "<" + string(r) + "/>"
	}
	_, err := xml.NewDecoder(strings.NewReader(doc)).RawToken()
	return err == nil
}

// eachNameLetter calls fn for every letter outside ASCII that stands in a tag, outside quotes, with
// its place and whether it begins a name.
func eachNameLetter(b []byte, fn func(at int, r rune, first bool)) {
	for at := 0; ; {
		i := bytes.IndexByte(b[at:], '<')
		if i < 0 {
			return
		}
		at += i
		switch rest := b[at:]; {
		case bytes.HasPrefix(rest, []byte("<!--")):
			at = after(b, at+4, "-->")
		case bytes.HasPrefix(rest, []byte("<![CDATA[")):
			at = after(b, at+9, "]]>")
		case bytes.HasPrefix(rest, []byte("<?")):
			at = after(b, at+2, "?>")
		default:
			at = tag(b, at+1, fn)
		}
	}
}

// after returns the place behind the next end, or the end of b.
func after(b []byte, at int, end string) int {
	if i := bytes.Index(b[at:], []byte(end)); i >= 0 {
		return at + i + len(end)
	}
	return len(b)
}

func tag(b []byte, at int, fn func(int, rune, bool)) int {
	inName := false
	for at < len(b) {
		switch c := b[at]; {
		case c == '>':
			return at + 1
		case c == '<':
			return at // broken, and the decoder will say so
		case c == '"' || c == '\'':
			at, inName = after(b, at+1, string(rune(c))), false
		case c < utf8.RuneSelf:
			at, inName = at+1, c == ':' || xmlname.Continues(rune(c))
		default:
			r, size := utf8.DecodeRune(b[at:])
			fn(at, r, !inName)
			at, inName = at+size, true
		}
	}
	return at
}

// respelt undoes respell for one name.
func (r *reader) respelt(n xml.Name) xml.Name {
	if r.back == nil {
		return n
	}
	return xml.Name{Space: r.letters(n.Space), Local: r.letters(n.Local)}
}

func (r *reader) letters(s string) string {
	return strings.Map(func(c rune) rune {
		if was, ok := r.back[c]; ok {
			return was
		}
		return c
	}, s)
}
