// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package id makes identifiers and random tokens.
package id

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"sync/atomic"
	"time"
)

// New returns a UUIDv7 in lower case. IDs made later by this program sort later, also within one
// millisecond and when the clock is set back.
func New() string { return v7(made.next(time.Now())) }

// NewAt returns a UUIDv7 for the given time. Those of one millisecond are in no order.
func NewAt(t time.Time) string {
	var r [2]byte
	mustRead(r[:])
	return v7(uint64(t.UnixMilli())<<12 | uint64(r[0]&0x0f)<<8 | uint64(r[1]))
}

// sequence is the newest time given out: milliseconds, then a counter of 12 bits (RFC 9562, section
// 6.2, method 1). A full counter runs over into the next millisecond.
type sequence struct{ last atomic.Uint64 }

var made sequence

func (s *sequence) next(t time.Time) uint64 {
	for {
		last := s.last.Load()
		n := max(uint64(t.UnixMilli())<<12, last+1)
		if s.last.CompareAndSwap(last, n) {
			return n
		}
	}
}

// v7 puts the time and the 12 bits after it in front of 62 random bits.
func v7(at uint64) string {
	var b [16]byte
	mustRead(b[8:])
	binary.BigEndian.PutUint64(b[:], at>>12<<16|0x7000|at&0x0fff)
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

// Token returns n random bytes as base64url text that ends in a letter or a digit. Programs that find links in plain
// text leave a hyphen at the end out, and whoever presses such a link then comes with half a token.
func Token(n int) string {
	b := make([]byte, n)
	for {
		mustRead(b)
		if t := base64.RawURLEncoding.EncodeToString(b); !strings.HasSuffix(t, "-") && !strings.HasSuffix(t, "_") {
			return t
		}
	}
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
