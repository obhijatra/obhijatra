// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package id makes identifiers and random tokens.
package id

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"
)

// New returns a UUIDv7 in lower case. IDs made later sort later.
func New() string { return NewAt(time.Now()) }

// NewAt returns a UUIDv7 for the given time.
func NewAt(t time.Time) string {
	var b [16]byte
	mustRead(b[:])
	ms := uint64(t.UnixMilli())
	b[0], b[1], b[2] = byte(ms>>40), byte(ms>>32), byte(ms>>24)
	b[3], b[4], b[5] = byte(ms>>16), byte(ms>>8), byte(ms)
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	return format(b)
}

// Random returns a UUIDv4, for identifiers that must not reveal when they were made.
func Random() string {
	var b [16]byte
	mustRead(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return format(b)
}

func format(b [16]byte) string {
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Valid reports whether s is a UUID in the lower-case form this server makes.
func Valid(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}

// Token returns n random bytes as base64url text.
func Token(n int) string {
	b := make([]byte, n)
	mustRead(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// CodeAlphabet has no letters that are easily confused (no I, L, O or U).
const CodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Code returns n random characters from CodeAlphabet, for codes people type.
func Code(n int) string {
	b := make([]byte, n)
	mustRead(b)
	for i := range b {
		b[i] = CodeAlphabet[int(b[i])&31]
	}
	return string(b)
}

// NormaliseCode undoes what people do to codes: lower case, spaces, hyphens and look-alike letters.
func NormaliseCode(s string) string {
	var out strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case ' ', '-', '\t', '\n', '\r', '\u00a0':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		out.WriteRune(r)
	}
	return out.String()
}

func mustRead(b []byte) {
	if _, err := rand.Read(b); err != nil {
		panic("no secure random source: " + err.Error())
	}
}
