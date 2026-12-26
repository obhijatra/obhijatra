// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"sync"

	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// maxBuckets bounds the memory a crowd of made-up addresses can take.
const maxBuckets = 100_000

// limiter is a token bucket per key, in memory.
type limiter struct {
	clock clock.Clock
	mu    sync.Mutex
	m     map[string]*bucket
	swept int64
}

type bucket struct {
	tokens, burst, perSecond float64
	at                       int64
}

func newLimiter(c clock.Clock) *limiter { return &limiter{clock: c, m: map[string]*bucket{}} }

func (b *bucket) refill(now int64) {
	b.tokens = min(b.burst, b.tokens+float64(max(0, now-b.at))/1000*b.perSecond)
	b.at = now
}

// take takes one token from key's bucket, which holds burst tokens and gains perSecond.
func (l *limiter) take(key string, burst, perSecond float64) bool {
	now := l.clock.Ms()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now-l.swept > 60_000 || now < l.swept || len(l.m) >= maxBuckets && now-l.swept > 1000 {
		for k, b := range l.m {
			// A full bucket says nothing that a new one would not.
			if b.refill(now); b.tokens >= b.burst {
				delete(l.m, k)
			}
		}
		l.swept = now
	}
	b := l.m[key]
	if b == nil {
		if len(l.m) >= maxBuckets {
			return false
		}
		b = &bucket{tokens: burst, burst: burst, perSecond: perSecond, at: now}
		l.m[key] = b
	}
	b.refill(now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// giveBack returns a token taken for something that turned out to be fine.
func (l *limiter) giveBack(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.m[key]; b != nil {
		b.tokens = min(b.burst, b.tokens+1)
	}
}

// locks hands out one lock per package and forgets those nobody holds or waits for.
type locks struct {
	mu sync.Mutex
	m  map[store.PackageKey]*packageLock
}

type packageLock struct {
	sync.Mutex
	users int
}

func newLocks() *locks { return &locks{m: map[store.PackageKey]*packageLock{}} }

// lock waits for the lock and returns the function that lets it go.
func (l *locks) lock(name store.PackageKey) (unlock func()) {
	l.mu.Lock()
	n := l.m[name]
	if n == nil {
		n = &packageLock{}
		l.m[name] = n
	}
	n.users++
	l.mu.Unlock()
	n.Lock()
	return func() {
		n.Unlock()
		l.mu.Lock()
		defer l.mu.Unlock()
		if n.users--; n.users == 0 {
			delete(l.m, name)
		}
	}
}
