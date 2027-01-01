// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"errors"
	"strings"
	"testing"
)

// The rules of docs/decisions/0016-passwords.md count characters, so they are the same in every script. A Bangla
// letter or digit is three bytes long.
func TestPasswordsInEveryScript(t *testing.T) {
	for password, want := range map[string]error{
		"four cows":        ErrPasswordShort, // nine
		"পাঁচ গরু":         ErrPasswordShort, // eight, in 22 bytes
		"cows graze":       nil,
		"নদীতে পানি":       nil, // ten
		"1234567890":       ErrPasswordWeak,
		"১২৩৪৫৬৭৮৯০":       ErrPasswordWeak,
		"০১৭১১২২৩৩৪৪":      ErrPasswordWeak, // like a telephone number
		"৩১.১২.২০২৬":       ErrPasswordWeak,
		"123456789012345":  ErrPasswordWeak, // 15
		"১২৩৪৫৬৭৮৯০১২৩৪৫":  ErrPasswordWeak,
		"1234567890123456": nil,
		"১২৩৪৫৬৭৮৯০১২৩৪৫৬": nil,
		"aaaaaaaaaaaa":     ErrPasswordWeak,
		"কককককককককক":       ErrPasswordWeak,

		// Little more than the name or the address, up to five characters.
		"Shirin Akter12":      ErrPasswordWeak,
		"shirin akter12345":   ErrPasswordWeak,
		"shirin akter123456":  nil,
		"শিরিন আক্তার১২":      ErrPasswordWeak,
		"শিরিন আক্তার১২৩৪৫":   ErrPasswordWeak,
		"শিরিন আক্তার১২৩৪৫৬":  nil,
		"শিরিন ভালো গান করেন": nil,
		"s.akter.49!!":        ErrPasswordWeak,
		"রা\u09dfহান কবির৭":   ErrPasswordWeak, // one code for য়, where the name has two
		"রায়হান কবির৭":       ErrPasswordWeak,

		"Jose Nunez\u0301":   ErrPasswordWeak, // the accent would make another letter of the last one
		"শিরিন আক্তারﷺ":      ErrPasswordWeak, // one sign that stands for eighteen characters
		"Jose Nunez½½½½½":    ErrPasswordWeak,
		"Jose\u200b Nunez12": ErrPasswordWeak, // with a sign that nobody sees
		"Jose Nunez½½½½½½½½": nil,

		"password123": ErrPasswordWeak,
		"পাসওয়ার্ড১২৩": nil, // the words that come to everybody's mind are in Latin letters only

		strings.Repeat("ab", 512):        nil,
		strings.Repeat("কখ", 512):        nil,
		strings.Repeat("কখ", 513):        ErrPasswordWeak,
		"12" + strings.Repeat("ab", 512): ErrPasswordWeak,
	} {
		if got := checkPassword(password, "s.akter.49@example.org", "Shirin Akter", "Jose Nunez", "শিরিন আক্তার", "রায়হান কবির"); !errors.Is(got, want) {
			t.Errorf("%.60q: %v, want %v", password, got, want)
		}
	}
}
