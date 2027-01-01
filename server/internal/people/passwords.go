// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"crypto/hmac"
	"crypto/sha256"
	"strings"
	"unicode"
	"unicode/utf8"
)

func mac(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

// Bases of the passwords people pick when asked for ten characters. A password is refused when,
// after dropping digits and symbols from its ends, one of these is all that is left.
var commonBases = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`password passwort passw0rd p@ssword p@ssw0rd qwerty qwertyuiop qwertyui asdfgh asdfghjkl
		zxcvbnm letmein welcome admin administrator administration iloveyou monkey dragon football cricket
		sunshine princess superman batman starwars whatever trustno bangladesh bangla dhaka chittagong
		chattogram sylhet khulna rajshahi obhijatra survey surveyadmin login master secret changeme
		default computer internet samsung android iphone google facebook amarsonarbangla amarbangla
		bismillah allah allahuakbar muhammad mohammad inshallah qwertyqwerty abcdefgh abcdefghij abcdefghijk abc abcd`) {
		commonBases[w] = true
	}
}

func common(lower string) bool {
	core := strings.TrimFunc(lower, func(r rune) bool { return !unicode.IsLetter(r) })
	if core == "" {
		// Only digits and symbols: refuse runs and dates, which is nearly all of them.
		return utf8.RuneCountInString(lower) < 16
	}
	return commonBases[core]
}
