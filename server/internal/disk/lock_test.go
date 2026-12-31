// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"errors"
	"path/filepath"
	"runtime"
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

// Where a disk begins tells whether a folder is still on the disk that it was on.
func TestWhereADiskBegins(t *testing.T) {
	here := t.TempDir()
	begins := Begins(here)
	if begins == "" {
		t.Skip("not known on this system")
	}
	if !Within(here, begins) && runtime.GOOS != "darwin" { // there the folder for tests is behind a link
		t.Errorf("%s does not begin at %s", here, begins)
	}
	if got := Begins(filepath.Join(here, "not", "there", "yet")); got != begins {
		t.Errorf("a folder that is not there yet: %s, want %s", got, begins)
	}
	if same, known := Same(begins, here); !same || !known {
		t.Error("another disk")
	}
	if runtime.GOOS == "linux" {
		if got := Begins("/dev/shm/not-there"); got != "/dev/shm" && got != "/dev" {
			t.Error(got)
		}
		if got := Begins("/not-there"); got != "/" {
			t.Error(got)
		}
	}
	if runtime.GOOS == "windows" {
		if got := Begins(`B:\not\there`); got != "" {
			t.Errorf("a drive that is not there: %q", got)
		}
	}
	for _, x := range []struct {
		folder, other string
		want          bool
	}{{"a/b", "a", true}, {"a", "a", true}, {"a", "a/b", false}, {"ab", "a", false}, {"/", "/media/x", false}, {"/media/x", "/", true}} {
		if got := Within(filepath.FromSlash(x.folder), filepath.FromSlash(x.other)); got != x.want {
			t.Errorf("%s in %s: %v", x.folder, x.other, got)
		}
	}
}
