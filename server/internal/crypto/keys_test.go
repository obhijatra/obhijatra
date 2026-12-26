// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestKeyFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deep")
	p := filepath.Join(dir, "keys.json")
	if _, err := LoadKeys(p); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	k, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Save(p); err != nil {
		t.Fatal(err)
	}
	other, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Save(p); !errors.Is(err, fs.ErrExist) {
		t.Fatal("an existing key file was replaced", err)
	}
	again, err := LoadKeys(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(k.Database(), again.Database()) || len(k.Database()) != 64 {
		t.Fatal("database key changed after reload")
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Fatal("something besides the key file is left", left, err)
	}
	if st, err := os.Stat(p); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatal("others can read the key file", st.Mode(), err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, len(b) / 2, len(b) - 3} {
		if err := os.WriteFile(p, b[:n], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKeys(p); !errors.Is(err, ErrKeyFile) {
			t.Fatalf("%d bytes of a key file: %v", n, err)
		}
	}
}

// Two starts of the server at the same moment must end with one key file, made by the one that
// was told so.
func TestKeyFileMadeTwiceAtOnce(t *testing.T) {
	for range 50 {
		p := filepath.Join(t.TempDir(), "keys.json")
		keys, errs := make([]*Keys, 4), make([]error, 4)
		var wg sync.WaitGroup
		for i := range keys {
			keys[i], _ = NewKeys()
			wg.Go(func() { errs[i] = keys[i].Save(p) })
		}
		wg.Wait()
		stored, err := LoadKeys(p)
		if err != nil {
			t.Fatal(err)
		}
		saved := 0
		for i, k := range keys {
			if errs[i] == nil {
				saved++
				if !bytes.Equal(k.Database(), stored.Database()) {
					t.Fatal("a saved key file was replaced")
				}
			}
		}
		if saved != 1 {
			t.Fatalf("%d were told that their keys are saved: %v", saved, errs)
		}
	}
}

func TestSecretsAreTiedToTheirPlace(t *testing.T) {
	k, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := k.EncryptSecret("accounts|totp_secret|a", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := k.DecryptSecret("accounts|totp_secret|a", enc); err != nil || string(got) != "secret" {
		t.Fatal(string(got), err)
	}
	if _, err := k.DecryptSecret("accounts|totp_secret|b", enc); err == nil {
		t.Fatal("a secret moved to another row was opened")
	}
	enc[len(enc)-1] ^= 1
	if _, err := k.DecryptSecret("accounts|totp_secret|a", enc); err == nil {
		t.Fatal("a changed secret was opened")
	}
}

func TestSealing(t *testing.T) {
	a, _ := NewSealer()
	b, _ := NewSealer()
	sealed, err := Seal([]byte("answers"), a.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(bytes.NewReader(sealed), b, a)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(r); string(got) != "answers" {
		t.Fatalf("%q", got)
	}
	if _, err := Open(bytes.NewReader(sealed), b); err == nil {
		t.Fatal("opened with the wrong key")
	}
	again, err := ParseSealer(a.Secret())
	if err != nil || again.Recipient() != a.Recipient() {
		t.Fatal("sealing key does not survive saving", err)
	}
	if !ValidRecipient(a.Recipient()) || ValidRecipient("age1xyz") {
		t.Fatal("recipient check is wrong")
	}
}

func TestPasswords(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse battery") || CheckPassword(h, "wrong") || CheckPassword("", "") || CheckPassword("$x$", "a") {
		t.Fatal("password check is wrong")
	}
	// The same letters typed in two Unicode forms are one password.
	h, _ = HashPassword("caf\u00e9 caf\u00e9 caf\u00e9")
	if !CheckPassword(h, "cafe\u0301 cafe\u0301 cafe\u0301") {
		t.Fatal("Unicode forms are told apart")
	}
}

func TestTOTP(t *testing.T) {
	// RFC 6238, appendix B, SHA-1, last six digits.
	secret := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		if got := totp(secret, at/30); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
	}
	now := time.Unix(1234567890, 0)
	step, ok := CheckTOTP(secret, "005 924", now, 0)
	if !ok {
		t.Fatal("right code refused")
	}
	if _, ok := CheckTOTP(secret, "005924", now, step); ok {
		t.Fatal("a code worked twice")
	}
	if len(TOTPText(NewTOTPSecret())) != 32 || strings.Contains(TOTPText(secret), "=") {
		t.Fatal("secret text is not what authenticator apps expect")
	}
}
