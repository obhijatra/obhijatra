// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"strings"
	"testing"
)

func TestOldPostgresIsRefused(t *testing.T) {
	for _, v := range []string{"160000", "160016", "170002", "180000"} {
		if err := checkPostgres(v); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	for _, v := range []string{"90624", "150013", "", "Aurora"} {
		if err := checkPostgres(v); err == nil {
			t.Errorf("%q was accepted", v)
		}
	}
	if err := checkPostgres("150013"); !strings.Contains(err.Error(), "PostgreSQL 15") || !strings.Contains(err.Error(), "16 or newer") {
		t.Errorf("the message does not say what to do: %v", err)
	}
}
