// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package id

import (
	"encoding/base64"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLaterIDsSortLater(t *testing.T) {
	before := NewAt(time.Now().Add(-time.Minute))
	prev := New()
	if before >= prev {
		t.Errorf("%s from a minute ago sorts after %s", before, prev)
	}
	for range 20_000 { // more than fit into one millisecond
		n := New()
		if n <= prev || !Valid(n) || n[14] != '7' || n[19] < '8' || n[19] > 'b' {
			t.Fatalf("%s came after %s", n, prev)
		}
		prev = n
	}
}

func TestIDsWhenTheClockGoesBack(t *testing.T) {
	now := time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC)
	var s sequence
	prev := ""
	for _, at := range []time.Time{now, now, now.Add(time.Millisecond), now.Add(-time.Hour), now.Add(-time.Hour), now.Add(time.Second)} {
		n := v7(s.next(at))
		if n <= prev {
			t.Errorf("%s came after %s", n, prev)
		}
		prev = n
	}
	if want := v7(uint64(now.Add(time.Second).UnixMilli()) << 12); prev[:18] != want[:18] {
		t.Errorf("the time in %s is not that of %s", prev, want)
	}
}

func TestIDsMadeAtOnceDiffer(t *testing.T) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	seen := map[string]bool{}
	for range 8 {
		wg.Go(func() {
			mine := make([]string, 5_000)
			for i := range mine {
				mine[i] = New()
			}
			mu.Lock()
			defer mu.Unlock()
			for _, n := range mine {
				if seen[n] {
					t.Errorf("%s was made twice", n)
				}
				seen[n] = true
			}
		})
	}
	wg.Wait()
}

// A hyphen at the end of a link is left out by programs that find links in plain text, such as those for e-mail.
func TestTokensEndInALetterOrADigit(t *testing.T) {
	for _, n := range []int{6, 16, 24, 32} {
		for range 5_000 {
			token := Token(n)
			if b, err := base64.RawURLEncoding.DecodeString(token); err != nil || len(b) != n {
				t.Fatalf("%q: %d bytes, %v", token, len(b), err)
			}
			if strings.ContainsAny(token[len(token)-1:], "-_") {
				t.Fatalf("a token of %d bytes ends in the wrong sign: %q", n, token)
			}
		}
	}
}
