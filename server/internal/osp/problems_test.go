// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import "testing"

func TestOlderThan(t *testing.T) {
	for _, x := range []struct {
		version, least string
		older          bool
	}{
		{"0.9", "0.10", true}, {"0.10.0", "0.10", false}, {"0.10", "0.10.1", true}, {"1", "0.99.9", false}, {"0.1.0-beta", "0.1.0", false},
		{"", "0.1.0", false}, {"new", "0.1.0", false}, {"0.0.1", "", false}, {"0.-1", "0.1", false},
	} {
		if olderThan(x.version, x.least) != x.older {
			t.Errorf("%q is older than %q: want %v", x.version, x.least, x.older)
		}
	}
}
