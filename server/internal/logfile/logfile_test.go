// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOldLinesMakeRoom(t *testing.T) {
	name := filepath.Join(t.TempDir(), "log")
	for start := range 2 { // the second goes on where the first ended
		l, err := Open(name)
		if err != nil {
			t.Fatal(err)
		}
		l.most = 100
		for i := range 30 {
			line := strings.Repeat(string(rune('a'+start)), 9) + "\n"
			if n, err := l.Write([]byte(line)); err != nil || n != 10 {
				t.Fatal(i, n, err)
			}
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := filepath.Glob(name + "*")
	if len(files) != 5 {
		t.Error(files)
	}
	for _, f := range files {
		if b, err := os.ReadFile(f); err != nil || len(b) != 100 {
			t.Error(f, len(b), err)
		}
	}
	if b, _ := os.ReadFile(name + ".4"); !strings.HasPrefix(string(b), "aaa") {
		t.Errorf("%s", b)
	}
	if b, _ := os.ReadFile(name); !strings.HasPrefix(string(b), "bbb") {
		t.Errorf("%s", b)
	}
	if _, err := Open(filepath.Join(name, "below")); err == nil {
		t.Error("no error")
	}
}
