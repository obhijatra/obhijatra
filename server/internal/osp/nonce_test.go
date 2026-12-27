// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

type handClock struct{ at time.Time }

func (h *handClock) now() time.Time { return h.at }

func TestNonces(t *testing.T) {
	h := &handClock{at: time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC)}
	n := newNonces(h.now)
	first := n.fresh()
	other := byte('A')
	if first[12] == other {
		other = 'B'
	}
	changed := first[:12] + string(other) + first[13:]
	if err := n.use(first, "d1", "j1"); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		nonce, device, j string
		want             error
	}{
		"same number again":              {first, "d1", "j1", errUsed},
		"same number, another device":    {first, "d2", "j1", nil},
		"another number":                 {first, "d1", "j2", nil},
		"empty":                          {"", "d1", "j3", errNonce},
		"changed":                        {changed, "d1", "j3", errNonce},
		"device and number run together": {first, "d", "1j1", nil},
	} {
		if err := n.use(c.nonce, c.device, c.j); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	h.at = h.at.Add(nonceLife)
	if err := n.use(first, "d1", "j1"); !errors.Is(err, errUsed) {
		t.Errorf("a number was forgotten while its nonce still works: %v", err)
	}
	if err := n.use(first, "d1", "j9"); err != nil {
		t.Errorf("at the last moment: %v", err)
	}
	h.at = h.at.Add(time.Millisecond)
	if err := n.use(first, "d1", "j10"); !errors.Is(err, errNonce) {
		t.Errorf("after its life: %v", err)
	}
	h.at = h.at.Add(2 * time.Minute)
	n.clean()
	if n.count != 0 || len(n.seen) != 0 {
		t.Errorf("%d numbers are still remembered", n.count)
	}
}

// A new program must refuse the nonces of the one before: it does not know which numbers were used.
func TestNoncesEndWithTheProgram(t *testing.T) {
	h := &handClock{at: time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC)}
	before, after := newNonces(h.now), newNonces(h.now)
	if err := after.use(before.fresh(), "d1", "j1"); !errors.Is(err, errNonce) {
		t.Fatalf("a nonce outlived its program: %v", err)
	}
}

func TestNumbersAreSpentOnce(t *testing.T) {
	n := newNonces(time.Now)
	nonce := n.fresh()
	var wg sync.WaitGroup
	var ok atomic.Int64
	for range 50 {
		wg.Go(func() {
			for i := range 20 {
				if n.use(nonce, "d", fmt.Sprint(i)) == nil {
					ok.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if ok.Load() != 20 {
		t.Fatalf("%d uses of 20 numbers", ok.Load())
	}
}

func TestNonceMemoryIsBounded(t *testing.T) {
	n := newNonces(time.Now)
	n.count = maxSeen
	if err := n.use(n.fresh(), "d", "j"); !errors.Is(err, errFull) {
		t.Fatal(err)
	}
}

func TestLimiter(t *testing.T) {
	h := &handClock{at: time.UnixMilli(1_000_000)}
	l := newLimiter(h.now)
	take := func(n int) (got int) {
		for range n {
			if l.take("a", 5, 2) {
				got++
			}
		}
		return got
	}
	if got := take(10); got != 5 {
		t.Fatalf("burst of %d, want 5", got)
	}
	h.at = h.at.Add(time.Second)
	if got := take(10); got != 2 {
		t.Fatalf("%d after a second, want 2", got)
	}
	l.giveBack("a")
	if got := take(10); got != 1 {
		t.Fatalf("%d after giving one back, want 1", got)
	}
	h.at = h.at.Add(-time.Hour) // the machine's clock was set back
	if got := take(10); got != 0 {
		t.Fatalf("%d after the clock was set back, want 0", got)
	}
	h.at = h.at.Add(time.Hour + 2*time.Minute)
	l.take("b", 5, 2)
	if len(l.m) != 1 {
		t.Fatalf("%d buckets kept, want 1", len(l.m))
	}
}

func TestLocks(t *testing.T) {
	l := newLocks()
	var wg sync.WaitGroup
	n := 0
	for range 100 {
		wg.Go(func() {
			defer l.lock(store.PackageKey{Device: "a", ID: "b"})()
			n++
		})
	}
	wg.Wait()
	if n != 100 || len(l.m) != 0 {
		t.Fatal(n, len(l.m))
	}
}
