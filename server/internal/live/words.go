// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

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

// small words say nothing about what follows them ("the river", "to sleep"), and alone they are seldom an answer. "In",
// "on" and the like count, because "on time" is not "time", and so does "it": some people work in IT.
var small = strings.Fields("a an the and or to ও এবং আর বা")

// key is what two entries have in common that count as one in this word cloud.
func (c Content) key(word string) string {
	if c.Similar {
		return nearly(word)
	}
	return Key(word)
}

// nearly is what two entries have in common that are nearly equal. It is the same for an entry and for its own key.
func nearly(word string) string {
	k := unaccented(Key(word))
	for {
		first, rest, more := strings.Cut(k, " ")
		if !more || !slices.Contains(small, first) {
			return k
		}
		k = unaccented(Key(rest))
	}
}

// empty reports whether an entry is nothing but small words. A host can put it back: it may be a grade or a blood group.
func (c Content) empty(key string) bool {
	return c.Similar && !slices.ContainsFunc(strings.Fields(key), func(w string) bool { return !slices.Contains(small, w) })
}

// unaccented drops the accents of Latin letters. In other scripts such signs make another word, in Bangla the vowels.
func unaccented(s string) string {
	latin := false
	return norm.NFC.String(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) && latin {
			return -1
		}
		latin = unicode.Is(unicode.Latin, r)
		return r
	}, norm.NFD.String(s)))
}

// lower returns a text in small letters, as it is compared. A few capitals with a mark are two signs and their small
// letters one, so what is kept in one sign is looked at again afterwards.
func lower(s string) string {
	return spelling.Kept(strings.ToLower(spelling.Kept(visible(s))))
}

// visible drops signs that nobody sees, such as those that only say how letters are to be joined, or that a heart is to
// be drawn in colour.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Variation_Selector) {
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

// What stands before the key of a word on the list of those that hosts have taken out. No key begins with these signs.
const (
	// putBack: a host wants to see this one after all.
	putBack = " "
	// broadly: it was taken out while nearly equal words counted as one, and so everything nearly equal is out, also
	// what somebody writes later and when words count one by one again.
	broadly = "\t"
)

// takenOut is the list of the words that hosts have taken out and put back, ready to be asked.
type takenOut struct {
	c                    Content
	one, broad, returned map[string]bool
}

func (c Content) takenOut(list []string) takenOut {
	o := takenOut{c, map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, k := range list {
		switch {
		case strings.HasPrefix(k, putBack):
			o.returned[c.key(k)] = true
		case strings.HasPrefix(k, broadly):
			o.broad[nearly(k)] = true
		default:
			o.one[c.key(k)] = true
		}
	}
	return o
}

// has reports whether the entries with this key are out. While nearly equal words count as one, what was taken out like
// that is out as a whole.
func (o takenOut) has(key string) bool {
	return o.one[key] || o.broad[nearly(key)] && (o.c.Similar || !o.returned[key]) || o.c.empty(key) && !o.returned[key]
}

// takeOut returns the list with a word taken out or put back.
func (c Content) takeOut(list []string, word string, out bool) []string {
	k := Key(word)
	list = slices.DeleteFunc(slices.Clone(list), func(have string) bool {
		return (c.Similar || !strings.HasPrefix(have, broadly)) && c.key(have) == c.key(k)
	})
	switch still := c.takenOut(list).has(c.key(k)); {
	case out && c.Similar:
		return append(list, broadly+k)
	case out && !still:
		return append(list, k)
	case !out && still:
		return append(list, putBack+k)
	}
	return list
}

// cloud joins what each participant wrote, most frequent first. out is the list of what hosts have taken out and put
// back; those that are out, those with blocked words, and small words that nobody has put back are in the second list.
func (c Content) cloud(entries [][]string, out []string, blocked Blocked) (shown, left []Word) {
	type word struct {
		n         int64
		spellings map[string]int64
	}
	taken := c.takenOut(out)
	// An entry with a blocked word counts by itself, so that it neither joins the others nor takes them along.
	const alone = "\n"
	all := map[string]*word{}
	for _, mine := range entries {
		seen := map[string]bool{}
		for _, text := range mine {
			k := c.key(text)
			if blocked.In(text) {
				k = alone + Key(text)
			}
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
		one := Word{best, w.n, strings.HasPrefix(k, alone) || blocked.In(k)}
		if one.Blocked || taken.has(k) {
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
