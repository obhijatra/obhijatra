// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package spelling brings text into the one form in which it is kept, because the same word can be typed in
// ways that look alike (contracts/xform-profile.md, section 3; examples in contracts/vectors/spelling.json).
package spelling

import (
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// dotted are the letters of India and Bangladesh with a dot below that NFC takes apart, although a keyboard has
// a key for them: Unicode's composition exclusions for these scripts. A range of letters in a pattern, such as
// [ড়-য়], can only be written with the one sign.
const dotted = "\u0958\u0959\u095a\u095b\u095c\u095d\u095e\u095f" + // Devanagari
	"\u09dc\u09dd\u09df" + // Bangla
	"\u0a33\u0a36\u0a59\u0a5a\u0a5b\u0a5e" + // Gurmukhi
	"\u0b5c\u0b5d" // Oriya

// join writes them as one sign; undotted are the same letters without their dot.
var join, undotted = func() (*strings.Replacer, string) {
	var pairs []string
	var letters strings.Builder
	for _, letter := range dotted {
		two := norm.NFC.String(string(letter))
		first, _ := utf8.DecodeRuneInString(two)
		letters.WriteRune(first)
		pairs = append(pairs, two, string(letter))
	}
	return strings.NewReplacer(pairs...), letters.String()
}()

// Kept returns a text as it is kept: NFC, but with the dotted letters as one sign.
func Kept(text string) string { return join.Replace(norm.NFC.String(text)) }

// Reader reads a text as it is kept. For what is not UTF-8 it gives encoding.ErrInvalidUTF8.
func Reader(r io.Reader) io.Reader { return kept(valid(r)) }

func valid(r io.Reader) io.Reader { return transform.NewReader(r, encoding.UTF8Validator) }

func kept(r io.Reader) io.Reader { return transform.NewReader(norm.NFC.Reader(r), joiner{}) }

// joiner writes the dotted letters of a text in NFC as one sign.
type joiner struct{ transform.NopResetter }

func (joiner) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	n := len(src)
	if !atEOF {
		n = wholeLetters(src)
		// What comes next may be the dot of the last letter.
		if last, size := utf8.DecodeLastRune(src[:n]); strings.ContainsRune(undotted, last) {
			n -= size
		}
	}
	if n < len(src) {
		err = transform.ErrShortSrc
	}
	out := join.Replace(string(src[:n]))
	if len(out) > len(dst) {
		return 0, 0, transform.ErrShortDst
	}
	return copy(dst, out), n, err
}

// wholeLetters returns the length of b without the beginning of a letter at its end.
func wholeLetters(b []byte) int {
	n := len(b) - 1
	for n > 0 && !utf8.RuneStart(b[n]) {
		n--
	}
	if n < 0 || utf8.FullRune(b[n:]) {
		return len(b)
	}
	return n
}
