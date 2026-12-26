// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"bytes"
	"encoding/json"
	"strconv"
	"unicode/utf8"
)

// maxNesting is far more than a workbook needs and far less than what troubles PostgreSQL.
const maxNesting = 100

// storableObject reports whether b is a JSON object that both databases can keep. PostgreSQL is
// stricter than JSON: it has no place for the character U+0000, for half a surrogate pair, for
// numbers with enormous exponents, or for very deep nesting.
func storableObject(b []byte) bool {
	if b = bytes.TrimSpace(b); len(b) == 0 || b[0] != '{' || !utf8.Valid(b) || !json.Valid(b) {
		return false
	}
	depth := 0
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '{' || c == '[':
			if depth++; depth > maxNesting {
				return false
			}
		case c == '}' || c == ']':
			depth--
		case c == '"':
			n, ok := storableString(b[i:])
			if !ok {
				return false
			}
			i += n - 1
		case c == '-' || c >= '0' && c <= '9':
			n := bytes.IndexFunc(b[i:], func(r rune) bool {
				return (r < '0' || r > '9') && r != '.' && r != '-' && r != '+' && r != 'e' && r != 'E'
			})
			_, exponent, _ := bytes.Cut(bytes.ToLower(b[i:i+n]), []byte("e"))
			if n > 1000 || len(exponent) > 4 {
				return false
			}
			i += n - 1
		}
	}
	return true
}

// storableString checks the string that b, which is valid JSON, begins with, and returns its length.
func storableString(b []byte) (length int, ok bool) {
	code := func(at int) uint64 {
		if b[at] != '\\' || b[at+1] != 'u' {
			return 0
		}
		n, _ := strconv.ParseUint(string(b[at+2:at+6]), 16, 32)
		return n
	}
	for i := 1; ; i++ {
		switch {
		case b[i] == '"':
			return i + 1, true
		case b[i] != '\\':
			continue
		case b[i+1] != 'u':
			i++
			continue
		}
		switch n := code(i); {
		case n == 0, n >= 0xdc00 && n < 0xe000:
			return 0, false
		case n >= 0xd800 && n < 0xdc00:
			if low := code(i + 6); low < 0xdc00 || low >= 0xe000 {
				return 0, false
			}
			i += 6
		}
		i += 5
	}
}
