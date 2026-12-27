// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package xmlname knows which names XML 1.0 allows since its fifth edition, which is the rule of
// ODK's tools. Go's own XML reader follows an older edition; internal/xform bridges the gap.
package xmlname

import "unicode/utf8"

// Starts reports whether a name can begin with r: NameStartChar without the colon. This takes in all
// letters, vowel signs and digits of Bangla.
func Starts(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_',
		r >= 0xC0 && r <= 0x2FF && r != 0xD7 && r != 0xF7,
		r >= 0x370 && r <= 0x1FFF && r != 0x37E,
		r == 0x200C, r == 0x200D, r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF,
		r >= 0x3001 && r <= 0xD7FF, r >= 0xF900 && r <= 0xFDCF, r >= 0xFDF0 && r <= 0xFFFD,
		r >= 0x10000 && r <= 0xEFFFF:
		return true
	}
	return false
}

// Continues reports whether r can stand further on in a name: NameChar without the colon.
func Continues(r rune) bool {
	return Starts(r) || r >= '0' && r <= '9' || r == '-' || r == '.' || r == 0xB7 ||
		r >= 0x300 && r <= 0x36F || r == 0x203F || r == 0x2040
}

// Is reports whether s is a name without a colon, such as that of a field in a form.
func Is(s string) bool {
	if s == "" || !utf8.ValidString(s) {
		return false
	}
	for i, r := range s {
		if !Starts(r) && (i == 0 || !Continues(r)) {
			return false
		}
	}
	return true
}
