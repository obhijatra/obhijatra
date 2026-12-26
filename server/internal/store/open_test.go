// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"strings"
	"testing"
)

// TestMigrationsHaveTheirOwnNumbers: of two files with one number, the second would never run.
func TestMigrationsHaveTheirOwnNumbers(t *testing.T) {
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	seen := map[string]string{}
	for _, f := range files {
		n, _, _ := strings.Cut(f.Name(), "_")
		if seen[n] != "" || len(n) != 4 {
			t.Errorf("%s and %s", f.Name(), seen[n])
		}
		seen[n] = f.Name()
	}
}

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

func TestNumberOfReaders(t *testing.T) {
	for _, c := range []struct{ asked, processors, want int }{{0, 1, 4}, {0, 4, 16}, {0, 64, 16}, {3, 64, 1}, {40, 2, 38}} {
		if n, err := readersFor(c.asked, c.processors); n != c.want || err != nil {
			t.Errorf("asked for %d on %d processors: %d %v, want %d", c.asked, c.processors, n, err, c.want)
		}
	}
}
