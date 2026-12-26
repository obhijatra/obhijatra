// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var update = flag.Bool("update", false, "write the generated TypeScript types")

func TestTypeScript(t *testing.T) {
	s, _ := testkit.Open(t, "")
	want := New(s).TypeScript()
	path := filepath.FromSlash("../../../web/src/lib/api/types.gen.ts")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("web/src/lib/api/types.gen.ts is out of date: run go test ./internal/httpapi -run TestTypeScript -update")
	}
}
