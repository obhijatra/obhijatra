// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"bytes"
	"slices"
)

// ReadsAsFile says whether a question looks up its choices in the file with this name itself, with search() or the
// attribute query. Other survey apps do that only with a file that lies beside the form, never with a shared list that
// they keep apart.
func (s *Schema) ReadsAsFile(name string) bool {
	return slices.ContainsFunc(s.Fields, func(f Field) bool {
		return f.ChoicesFrom == name && (name == queryFile || searchCall.MatchString(f.Appearance))
	})
}

// Span is a piece of a text, from the byte From up to, but without, the byte To.
type Span struct{ From, To int64 }

// Submissions finds the submission elements in the model of a form that Parse has accepted. Such an element tells
// other survey apps to send records to another address than this server's, to encrypt them with a key that this
// server does not have, or to delete them by themselves. Whoever passes a form on to such an app leaves it out.
func Submissions(form []byte) (out []Span) {
	word := []byte("submission")
	if !bytes.Contains(form, word) {
		return nil
	}
	var open [][]byte // the names of the elements around this place, without their prefixes
	inModel := func() bool { return len(open) == 3 && string(open[1]) == "head" && string(open[2]) == "model" }
	from := -1
	for at := 0; ; {
		i := bytes.IndexByte(form[at:], '<')
		if i < 0 {
			return out
		}
		at += i
		start := at
		switch rest := form[at:]; {
		case bytes.HasPrefix(rest, []byte("<!--")):
			at = after(form, at+4, "-->")
			continue
		case bytes.HasPrefix(rest, []byte("<![CDATA[")):
			at = after(form, at+9, "]]>")
			continue
		case bytes.HasPrefix(rest, []byte("<?")):
			at = after(form, at+2, "?>")
			continue
		}
		at = tag(form, at+1, func(int, rune, bool) {})
		switch inside := bytes.TrimSuffix(form[start+1:at], []byte(">")); {
		case bytes.HasPrefix(inside, []byte("/")):
			if len(open) == 0 {
				return out // Parse would not have accepted this
			}
			open = open[:len(open)-1]
			if from >= 0 && inModel() {
				out, from = append(out, Span{int64(from), int64(at)}), -1
			}
		default:
			alone := bytes.HasSuffix(inside, []byte("/"))
			name := inside
			if i := bytes.IndexAny(name, "/ \t\r\n"); i >= 0 {
				name = name[:i]
			}
			name = name[bytes.IndexByte(name, ':')+1:]
			ours := from < 0 && inModel() && bytes.Equal(name, word)
			switch {
			case ours && alone:
				out = append(out, Span{int64(start), int64(at)})
			case ours:
				from = start
			}
			if !alone {
				open = append(open, name)
			}
		}
	}
}
