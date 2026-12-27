// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package spelling

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/transform"
)

// XML reads XML as it is kept. A letter that stands there as a number, such as &#x9DF;, becomes the letter, and
// the file says UTF-8 of itself: programs that write numbers often say us-ascii.
func XML(r io.Reader) io.Reader {
	return kept(transform.NewReader(valid(r), &rewriter{next: xmlPiece}))
}

// GeoJSON reads JSON as it is kept. A letter that stands there as a code, such as \u09df, becomes the letter.
func GeoJSON(r io.Reader) io.Reader {
	return kept(transform.NewReader(valid(r), &rewriter{next: jsonPiece}))
}

// rewriter copies a text piece by piece. next says how long the first piece of rest is, what is written for it
// and what to remember for the piece after it. A length of 0 asks for more of the text, unless this is the last.
type rewriter struct {
	next   func(before string, rest []byte, last bool) (length int, written []byte, after string)
	before string
}

func (w *rewriter) Reset() { w.before = "" }

func (w *rewriter) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	for nSrc < len(src) {
		length, written, after := w.next(w.before, src[nSrc:], atEOF)
		switch {
		case length == 0:
			return nDst, nSrc, transform.ErrShortSrc
		case len(written) > len(dst)-nDst:
			return nDst, nSrc, transform.ErrShortDst
		}
		nDst += copy(dst[nDst:], written)
		nSrc += length
		w.before = after
	}
	return nDst, nSrc, nil
}

// upTo is the piece before the first of some characters.
func upTo(chars string, rest []byte) []byte {
	if at := bytes.IndexAny(rest, chars); at >= 0 {
		return rest[:at]
	}
	return rest
}

// isLetter reports whether a code stands for a character that needs none, neither in XML nor in JSON.
func isLetter(code uint64) bool {
	return code >= utf8.RuneSelf && code <= utf8.MaxRune && utf8.ValidRune(rune(code))
}

var (
	xmlCode     = regexp.MustCompile(`^&#(?:x([0-9A-Fa-f]{1,8})|([0-9]{1,10}));`)
	xmlEncoding = regexp.MustCompile(`^<\?xml\s[^>]*?\sencoding\s*=\s*["']([^"'>]*)["']`)
	// In these, a code is only text.
	xmlQuotes = []struct{ from, to string }{{"<!--", "-->"}, {"<![CDATA[", "]]>"}, {"<?", "?>"}}
)

const (
	longestCode = len("&#0123456789;")
	// longestXML is more than the beginning of a file up to its encoding needs.
	longestXML = 200
	// stroke is the mark that composing would melt into the > of the tag before it.
	stroke = 0x338
)

// xmlPiece reads a piece of XML. What it remembers is the end of the quote in which the text is.
func xmlPiece(end string, rest []byte, last bool) (int, []byte, string) {
	if end != "" {
		if at := bytes.Index(rest, []byte(end)); at >= 0 {
			return at + len(end), rest[:at+len(end)], ""
		}
		n := len(rest)
		if !last {
			n = max(0, n-len(end)+1)
		}
		return n, rest[:n], end
	}
	if text := upTo("<&", rest); len(text) > 0 {
		return len(text), text, ""
	}
	if len(rest) < longestXML && !last {
		return 0, nil, ""
	}
	start := rest[:min(len(rest), longestXML)]
	if length, letter := xmlLetter(start); length > 0 {
		return length, utf8.AppendRune(nil, letter), ""
	}
	if length, written := utf8Said(start); length > 0 {
		return length, written, "?>"
	}
	for _, q := range xmlQuotes {
		if bytes.HasPrefix(start, []byte(q.from)) {
			return len(q.from), start[:len(q.from)], q.to
		}
	}
	return 1, start[:1], ""
}

// xmlLetter reads a letter that is written as a number. The length is 0 when it is none or has to stay a number.
func xmlLetter(b []byte) (length int, letter rune) {
	if b[0] != '&' {
		return 0, 0
	}
	// Bounded, because a pattern takes longer the more there is to look at.
	m := xmlCode.FindSubmatch(b[:min(len(b), longestCode)])
	if m == nil {
		return 0, 0
	}
	code, _ := strconv.ParseUint(string(m[1]), 16, 32)
	if len(m[2]) > 0 {
		code, _ = strconv.ParseUint(string(m[2]), 10, 64)
	}
	if !isLetter(code) || code == stroke {
		return 0, 0
	}
	return len(m[0]), rune(code)
}

// utf8Said reads the beginning of a file up to its encoding and writes UTF-8 instead. The length is 0 when it says
// so already, or nothing.
func utf8Said(b []byte) (length int, written []byte) {
	if !bytes.HasPrefix(b, []byte("<?xml")) {
		return 0, nil
	}
	m := xmlEncoding.FindSubmatchIndex(b)
	if m == nil || strings.EqualFold(string(b[m[2]:m[3]]), "utf-8") {
		return 0, nil
	}
	return m[3], slices.Concat(b[:m[2]], []byte("UTF-8"))
}

// The halves of a pair, a single code, or anything else after a backslash.
var jsonCode = regexp.MustCompile(`^\\(?:u([Dd][89ABab][0-9A-Fa-f]{2})\\u([Dd][C-Fc-f][0-9A-Fa-f]{2})|u([0-9A-Fa-f]{4})|[^u])`)

const longestJSON = len(`\ud83d\ude00`)

// jsonPiece reads a piece of JSON. What it remembers is a code that stayed: composing would melt a mark into its
// last letter, and \n with a tilde is no code any more.
func jsonPiece(code string, rest []byte, last bool) (int, []byte, string) {
	if text := upTo(`\`, rest); len(text) > 0 {
		return len(text), text, ""
	}
	if len(rest) < longestJSON && !last {
		return 0, nil, code
	}
	m := jsonCode.FindSubmatch(rest[:min(len(rest), longestJSON)])
	if m == nil {
		return 1, rest[:1], ""
	}
	hex := func(b []byte) rune {
		n, _ := strconv.ParseUint(string(b), 16, 32)
		return rune(n)
	}
	letter := hex(m[3])
	if len(m[1]) > 0 {
		letter = utf16.DecodeRune(hex(m[1]), hex(m[2]))
	}
	isMark := letter >= 0x300 && letter <= 0x36f
	if isLetter(uint64(letter)) && (code == "" || !isMark) {
		return len(m[0]), utf8.AppendRune(nil, letter), ""
	}
	return len(m[0]), m[0], string(m[0])
}
