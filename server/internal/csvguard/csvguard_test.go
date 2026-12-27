// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package csvguard

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestGuard(t *testing.T) {
	for value, want := range map[string]string{
		"": "", "Rina": "Rina", "=1+1": "'=1+1", "@x": "'@x", "-x": "'-x", "'=y": "''=y", "'plain": "'plain", "\t=1": "'\t'=1", "\tx": "'\tx", "\r\nx": "'\r\nx",
		"+8801700000000": "+8801700000000", "+880 17 00": "+880 17 00", "-3.5": "-3.5", "-3+1": "'-3+1",
		"x;=1+cmd|' /C calc'!A0;y": "x;'=1+cmd|' /C calc'!A0;y", "a\t=1": "a\t'=1", "a\n=1\n-2\n- b": "a\n'=1\n-2\n'- b", "x;-5;+880 17;@": "x;-5;+880 17;'@",
		`x;"=1+1;y`: `x;'"=1+1;y`, `x;"'"@y`: `x;'"'"@y`, "a=b; c-d": "a=b; c-d", "mail@example.org": "mail@example.org",
	} {
		if got := Guard(value); got != want {
			t.Errorf("%q: %q, want %q", value, got, want)
		}
	}
}

// Whatever is typed, no part of it starts a cell with a formula, and nothing changes for whoever
// imports the file again.
func FuzzGuard(f *testing.F) {
	for _, s := range []string{"x;=1+1", "a\n\"=1", "'\t'=x", "''-5;'-5", `;""'@`, "a\r\n=b", "\t'x", "x;\"\n=1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, value string) {
		guarded := Guard(value)
		if Undo(guarded) != value {
			t.Fatalf("%q comes back as %q", value, Undo(guarded))
		}
		var b bytes.Buffer
		w := csv.NewWriter(&b)
		if err := w.Write([]string{"id", guarded, "z"}); err != nil {
			t.Fatal(err)
		}
		w.Flush()
		for _, cell := range strings.FieldsFunc(b.String(), func(r rune) bool { return strings.ContainsRune(separators, r) }) {
			if cell = strings.TrimLeft(cell, `"`); cell != "" && strings.Contains("=+-@", cell[:1]) && !harmless.MatchString(strings.TrimRight(cell, `",z`)) {
				t.Fatalf("%q still has the formula %q", value, cell)
			}
		}
	})
}
