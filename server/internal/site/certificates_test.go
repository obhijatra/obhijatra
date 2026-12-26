// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestCertificatesAreEncrypted(t *testing.T) {
	ctx := context.Background()
	s, _ := testkit.Open(t, "")
	c := s.Certificates()
	const name, account = "survey.example.org", "acme_account+key"
	pem := []byte("-----BEGIN TEST KEY-----\nmade up for this test\n")

	if _, err := c.Get(ctx, name); !errors.Is(err, autocert.ErrCacheMiss) {
		t.Fatal("nothing is stored yet:", err)
	}
	if err := errors.Join(c.Put(ctx, name, pem), c.Put(ctx, account, pem)); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{name, account} {
		if got, err := c.Get(ctx, n); err != nil || !bytes.Equal(got, pem) {
			t.Fatalf("%s: %q %v", n, got, err)
		}
	}
	dir := filepath.Join(s.Config.Data, "certificates")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil || bytes.Contains(b, []byte("KEY")) || bytes.Contains(b, []byte("made up")) {
			t.Errorf("%s can be read without the key file: %v", f.Name(), err)
		}
	}

	// Entries that cannot be opened count as missing, so that the server asks for a new certificate:
	// one written before they were encrypted, and one that was moved.
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile(filepath.Join(dir, name), pem, 0o600), os.WriteFile(filepath.Join(dir, account), b, 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{name, account} {
		if got, err := c.Get(ctx, n); !errors.Is(err, autocert.ErrCacheMiss) {
			t.Errorf("%s: %q %v", n, got, err)
		}
	}
	if err := errors.Join(c.Delete(ctx, name), c.Delete(ctx, name)); err != nil {
		t.Fatal(err)
	}
}
