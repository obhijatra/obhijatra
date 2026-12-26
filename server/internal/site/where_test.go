// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWhereNeverShowsAPassword(t *testing.T) {
	for address, want := range map[string]string{
		"postgres://ob:hush@db.example.org:5432/survey?sslmode=disable": "postgres://db.example.org:5432/survey",
		"postgres://db.example.org/survey?user=ob&password=hush":        "postgres://db.example.org/survey",
		"host=db.example.org user=ob password=hush":                     "the database named by --database",
		"postgres://ob:hush%zz@db.example.org/survey":                   "the database named by --database",
	} {
		if got := (Config{DatabaseURL: address}).Where(); got != want || strings.Contains(got, "hush") {
			t.Errorf("%s: got %s, want %s", address, got, want)
		}
	}
	if got := (Config{Data: "obhijatra-data"}).Where(); !filepath.IsAbs(got) || filepath.Base(got) != "obhijatra-data" {
		t.Errorf("not a full path: %s", got)
	}
}
