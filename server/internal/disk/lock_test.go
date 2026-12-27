// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestLock(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lock")
	a, err := Lock(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(file); !errors.Is(err, ErrLocked) {
		t.Fatal("two hold it:", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := Lock(file)
	if err != nil {
		t.Fatal("not free again:", err)
	}
	_ = b.Close()
	if _, err := Lock(filepath.Join(file, "below")); err == nil || errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
}

func TestSameDisk(t *testing.T) {
	dir := t.TempDir()
	if same, known := Same(dir, filepath.Dir(dir)); !same || !known {
		t.Error(same, known)
	}
	if _, known := Same(dir, filepath.Join(dir, "missing")); known {
		t.Error("knows where a missing folder is")
	}
}
