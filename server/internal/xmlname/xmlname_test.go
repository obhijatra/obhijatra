// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xmlname

import "testing"

func TestNames(t *testing.T) {
	for _, s := range []string{"a", "_", "Age2", "a-b.c_d", "é", "নাম", "উৎস", "১ম", "ক্ষেত্র", "র‍্যাব", "a·b", "\U00011103\U00011127", "名前"} {
		if !Is(s) {
			t.Errorf("%q should be a name", s)
		}
	}
	for _, s := range []string{"", "2a", "-a", ".a", "a b", "a:b", "a/b", "a×b", "a\u00b5", "·a", "\u0301a", "a\"b", "a\\b", "a\x00", "\xff", "a;"} {
		if Is(s) {
			t.Errorf("%q should not be a name", s)
		}
	}
}
