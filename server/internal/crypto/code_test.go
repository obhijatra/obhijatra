// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"testing"
)

func TestSecretWithACode(t *testing.T) {
	b, err := WithCode("ABCD1234", []byte("the secret"))
	if err != nil || bytes.Contains(b, []byte("secret")) {
		t.Fatalf("%q %v", b, err)
	}
	if got, err := OpenCode("ABCD1234", b); err != nil || string(got) != "the secret" {
		t.Fatalf("%q %v", got, err)
	}
	for _, wrong := range []string{"ABCD1235", "abcd1234", ""} {
		if _, err := OpenCode(wrong, b); !errors.Is(err, ErrCode) {
			t.Errorf("%q: %v", wrong, err)
		}
	}
	if _, err := OpenCode("ABCD1234", b[:len(b)-3]); err == nil || errors.Is(err, ErrCode) {
		t.Errorf("damaged: %v", err)
	}
}

// What age itself writes is what this writes.
func TestBech32(t *testing.T) {
	for i := range 32 {
		b := bytes.Repeat([]byte{0xa5, byte(i), 0xff}, 11)[:32]
		text := bech32("AGE-SECRET-KEY-PQ-", b)
		s, err := ParseSealer(text)
		if err != nil {
			t.Fatal(text, err)
		}
		if s.Secret() != text {
			t.Errorf("age writes %s, this %s", s.Secret(), text)
		}
	}
}

func TestTheKeyFileOpensBackups(t *testing.T) {
	k, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Seal([]byte("rows"), k.Backup().Recipient())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "keys.json")
	if err := k.Save(file); err != nil {
		t.Fatal(err)
	}
	same, err := LoadKeys(file)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(bytes.NewReader(b), same.Backup())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || string(got) != "rows" {
		t.Fatalf("%q %v", got, err)
	}
	other, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(bytes.NewReader(b), other.Backup()); err == nil {
		t.Fatal("another server's key file opens it")
	}
}
