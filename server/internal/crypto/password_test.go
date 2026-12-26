// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPasswords(t *testing.T) {
	ctx := t.Context()
	hash := func(p string) string {
		h, err := HashPassword(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	check := func(h, p string) bool {
		ok, err := CheckPassword(ctx, h, p)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	h := hash("correct horse battery")
	if !check(h, "correct horse battery") || check(h, "wrong") || check("", "") || check("$x$", "a") {
		t.Fatal("password check is wrong")
	}
	// The same letters typed in two Unicode forms are one password.
	if !check(hash("caf\u00e9 caf\u00e9 caf\u00e9"), "cafe\u0301 cafe\u0301 cafe\u0301") {
		t.Fatal("Unicode forms are told apart")
	}
}

func TestNeedsRehash(t *testing.T) {
	h, err := HashPassword(t.Context(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	for hash, want := range map[string]bool{
		h: false,
		strings.Replace(h, "m=19456", "m=8192", 1):  true,
		strings.Replace(h, "t=2", "t=1", 1):         true,
		strings.Replace(h, "m=19456", "m=65536", 1): false, // never weaker than it was
	} {
		if NeedsRehash(hash) != want {
			t.Errorf("%s: %v", hash, !want)
		}
	}
}

func TestTheLineForPasswordsIsShort(t *testing.T) {
	// Take both places, as two slow checks would.
	hashing <- struct{}{}
	hashing <- struct{}{}
	free := func() { <-hashing }
	ctx, leave := context.WithCancel(t.Context())
	answers := make(chan error, maxWaiting)
	for range maxWaiting {
		go func() {
			_, err := CheckPassword(ctx, "", "x")
			answers <- err
		}()
	}
	for waiting.Load() < maxWaiting {
		time.Sleep(time.Millisecond)
	}
	soon, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	if _, err := CheckPassword(soon, "", "x"); !errors.Is(err, ErrBusy) {
		t.Errorf("one more: %v", err)
	}
	if _, err := HashPassword(soon, "x"); !errors.Is(err, ErrBusy) {
		t.Errorf("a new hash: %v", err)
	}
	// Whoever leaves gives up their place.
	leave()
	for range maxWaiting {
		if err := <-answers; !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}
	if n := waiting.Load(); n != 0 {
		t.Errorf("%d still waiting", n)
	}
	free()
	free()
	if _, err := CheckPassword(t.Context(), "", "x"); err != nil {
		t.Error(err)
	}
}
