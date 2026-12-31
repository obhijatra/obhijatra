// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/obhijatra/obhijatra/server/internal/spelling"
)

// Key is what two spellings of a word have in common (contracts/live-v1.md, section 3).
func Key(word string) string {
	word = strings.Join(strings.Fields(lower(word)), " ")
	if bare := strings.TrimFunc(word, func(r rune) bool { return unicode.IsPunct(r) || r == ' ' }); bare != "" {
		return bare
	}
	return word
}

// lower returns a text in small letters, as it is compared. A few capitals with a mark are two signs and their small
// letters one, so what is kept in one sign is looked at again afterwards.
func lower(s string) string {
	return spelling.Kept(strings.ToLower(spelling.Kept(visible(s))))
}

// visible drops signs that nobody sees, such as those that only say how letters are to be joined.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// Blocked is a list of words that hosts want to look at first.
type Blocked struct{ keys []string }

// NewBlocked reads a list of words or short phrases.
func NewBlocked(words []string) Blocked {
	var b Blocked
	for _, w := range words {
		if k := spoken(w); k != "  " {
			b.keys = append(b.keys, k)
		}
	}
	return b
}

// In reports whether one of the words stands in text as a word of its own.
func (b Blocked) In(text string) bool {
	if len(b.keys) == 0 {
		return false
	}
	text = spoken(text)
	return slices.ContainsFunc(b.keys, func(k string) bool { return strings.Contains(text, k) })
}

// spoken returns the words of a text with a space before and after each.
func spoken(text string) string {
	words := strings.FieldsFunc(lower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r)
	})
	return " " + strings.Join(words, " ") + " "
}

// Word is a word of a cloud and how many people wrote it.
type Word struct {
	Text string `json:"text"`
	N    int64  `json:"n"`
	// Blocked is set when the settings of the session leave it out, so that putting it back changes nothing.
	Blocked bool `json:"blocked,omitempty"`
}

// cloud joins what each participant wrote, most frequent first. out holds words that hosts have taken out;
// they, and those with blocked words, are in the second list.
func cloud(entries [][]string, out map[string]bool, blocked Blocked) (shown, left []Word) {
	type word struct {
		n         int64
		spellings map[string]int64
	}
	all := map[string]*word{}
	for _, mine := range entries {
		seen := map[string]bool{}
		for _, text := range mine {
			k := Key(text)
			if seen[k] {
				continue
			}
			seen[k] = true
			w := all[k]
			if w == nil {
				w = &word{spellings: map[string]int64{}}
				all[k] = w
			}
			w.n++
			w.spellings[text]++
		}
	}
	shown, left = []Word{}, []Word{}
	for k, w := range all {
		best := ""
		for text, n := range w.spellings {
			if best == "" || n > w.spellings[best] || n == w.spellings[best] && text < best {
				best = text
			}
		}
		one := Word{best, w.n, blocked.In(best) || blocked.In(k)}
		if out[k] || one.Blocked {
			left = append(left, one)
		} else {
			shown = append(shown, one)
		}
	}
	for _, ws := range []*[]Word{&shown, &left} {
		slices.SortFunc(*ws, func(a, b Word) int { return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Text, b.Text)) })
	}
	return shown, left
}
