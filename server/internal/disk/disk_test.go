// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestNewFoldersAreSynced(t *testing.T) {
	var synced []string
	defer func(was func(*os.File) error) { syncFile = was }(syncFile)
	syncFile = func(f *os.File) error { synced = append(synced, f.Name()); return f.Sync() }

	root := t.TempDir()
	a, ab, abc := filepath.Join(root, "a"), filepath.Join(root, "a", "b"), filepath.Join(root, "a", "b", "c")
	if err := MkdirAll(abc); err != nil {
		t.Fatal(err)
	}
	// Each new name is in the folder above it.
	if !slices.Equal(synced, []string{root, a, ab}) {
		t.Fatalf("synced %q", synced)
	}
	if st, err := os.Stat(abc); err != nil || !st.IsDir() {
		t.Fatal(err)
	}
	synced = nil
	if err := MkdirAll(abc); err != nil || len(synced) != 0 {
		t.Fatal("work for a folder that is there already:", synced, err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"file", filepath.Join("file", "below")} {
		if err := MkdirAll(filepath.Join(root, p)); err == nil {
			t.Errorf("%s: a file was taken for a folder", p)
		}
	}
	if err := SyncDir(filepath.Join(root, "missing")); err == nil {
		t.Error("synced a folder that is not there")
	}
}

func TestFree(t *testing.T) {
	dir := t.TempDir()
	free, err := Free(dir)
	if err != nil || free <= 0 {
		t.Fatal(free, err)
	}
	if _, err := Free(filepath.Join(dir, "missing")); err == nil {
		t.Error("room in a folder that is not there")
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note")
	for _, text := range []string{"one", "", "another"} {
		if err := WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(file); err != nil || string(b) != text {
			t.Errorf("%q %v", b, err)
		}
	}
	if list, err := os.ReadDir(dir); err != nil || len(list) != 1 {
		t.Error("something was left:", list, err)
	}
}

func TestNearest(t *testing.T) {
	dir := t.TempDir()
	for _, below := range []string{"", "a", filepath.Join("a", "b", "c")} {
		if got := Nearest(filepath.Join(dir, below)); got != dir {
			t.Errorf("%q: %s", below, got)
		}
	}
}

func TestUncached(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if able := Uncached(f); able != (runtime.GOOS == "linux" || runtime.GOOS == "darwin") {
		t.Error(able)
	}
	b := make([]byte, 4)
	if _, err := f.Read(b); err != nil || string(b) != "text" {
		t.Errorf("%q %v", b, err)
	}
}
