// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package changes

import (
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
)

func TestBetween(t *testing.T) {
	all := read("intro\n\n## 1.10.0, 5 March 2028\n\nten\n\n## 1.9.0\nnine\n### Part\nmore\n\n## 1.0.0\n\none\n")
	if len(all) != 3 || all[0] != (Entry{"1.10.0", "1.10.0, 5 March 2028", "ten"}) || all[1].Text != "nine\n### Part\nmore" {
		t.Fatalf("%q", all)
	}
	for _, c := range []struct {
		from, to string
		n        int
	}{{"1.0.0", "1.10.0", 2}, {"1.0.0", "1.9.5", 1}, {"1.9.0", "1.9.0", 0}, {"", "2.0.0", 3}, {"1.10.0-dev", "1.10.0", 1}} {
		if got := between(all, c.from, c.to); len(got) != c.n {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestCompare(t *testing.T) {
	inOrder := []string{"", "0.1.0-dev", "0.1.0", "v0.2.0", "0.10.0-a", "0.10.0-b", "0.10.0", "1.0.0"}
	for i, a := range inOrder {
		for j, b := range inOrder {
			if got := Compare(a, b); got < 0 != (i < j) || got > 0 != (i > j) {
				t.Errorf("%q and %q: %d", a, b, got)
			}
		}
	}
}

// Nobody forgets to say what is new: the newest entry is for the version that is being made.
func TestThisVersionHasAnEntry(t *testing.T) {
	all := All()
	want := site.Version
	if len(all) == 0 || Compare(want, all[0].Version) > 0 {
		t.Fatalf("CHANGES.md says nothing about %s", want)
	}
	for i, e := range all {
		if e.Text == "" || i > 0 && Compare(all[i-1].Version, e.Version) <= 0 {
			t.Errorf("%q has no text or is in the wrong place", e.Title)
		}
	}
}
