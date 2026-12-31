// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package settings

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	name := filepath.Join(t.TempDir(), "settings.env")
	if o, err := Read(name); o != nil || err != nil {
		t.Error("a file that is not there:", o, err)
	}
	if o, err := Read(""); o != nil || err != nil {
		t.Error("no file wanted:", o, err)
	}
	all := map[string]string{"OBHIJATRA_DATA": `C:\Program Data\x=y #1`, "OBHIJATRA_DATABASE": "postgres://a:p%20w'\"$@h/d", "OBHIJATRA_URL": ""}
	text, err := Text(all)
	if err != nil {
		t.Fatal(err)
	}
	// Somebody edited it with a simple program on Windows.
	if err := os.WriteFile(name, []byte("\ufeff"+text+"\r\n  OBHIJATRA_LOG = /a b/c \r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	delete(all, "OBHIJATRA_URL")
	all["OBHIJATRA_LOG"] = "/a b/c"
	if got, err := Read(name); err != nil || !maps.Equal(got, all) {
		t.Errorf("%q %v", got, err)
	}
	for _, bad := range []string{"a\nOBHIJATRA_INSECURE_HTTP=1", " x", "x\r"} {
		if text, err := Text(map[string]string{"OBHIJATRA_URL": bad}); err == nil {
			t.Errorf("%q", text)
		}
	}
	for _, bad := range []string{"hello", "PATH=/x", "OBHIJATRA_DATA"} {
		if err := os.WriteFile(name, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := Read(name); err == nil {
			t.Errorf("%q: %q", bad, got)
		}
	}
}

func TestPath(t *testing.T) {
	t.Setenv("OBHIJATRA_SETTINGS", "")
	if Path() != "" {
		t.Error("asked for none, got", Path())
	}
	t.Setenv("OBHIJATRA_SETTINGS", "x")
	if Path() != "x" {
		t.Error(Path())
	}
	if err := os.Unsetenv("OBHIJATRA_SETTINGS"); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(Path()) {
		t.Error(Path())
	}
}
