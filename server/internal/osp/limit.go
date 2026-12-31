// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"context"
	"math"
	"sync"
	"time"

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

// The waits between attempts to open a package that took longer than finishTime.
const (
	firstPause   = 30 * time.Minute
	longestPause = day
)

// pauses holds packages back that took too long to open. Each time a package waits twice as long.
type pauses struct {
	clock clock.Clock
	mu    sync.Mutex
	m     map[store.PackageKey]pause
}

type pause struct {
	long  time.Duration
	until int64
}

func newPauses(c clock.Clock) *pauses { return &pauses{clock: c, m: map[store.PackageKey]pause{}} }

// left is how long a package still has to wait.
func (p *pauses) left(pkg store.PackageKey) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Duration(p.m[pkg].until-p.clock.Ms()) * time.Millisecond
}

// longer holds a package back, and forgets those that were not tried for a day after their pause.
func (p *pauses) longer(pkg store.PackageKey) time.Duration {
	now := p.clock.Ms()
	p.mu.Lock()
	defer p.mu.Unlock()
	long := min(max(firstPause, 2*p.m[pkg].long), longestPause)
	p.m[pkg] = pause{long: long, until: now + long.Milliseconds()}
	for k, v := range p.m {
		if v.until < now-day.Milliseconds() {
			delete(p.m, k)
		}
	}
	return long
}

// busyFor asks a device to come back later.
func busyFor(d time.Duration) problem {
	p := errBusy
	p.retryAfter = int(math.Ceil(d.Seconds()))
	return p
}

// locks hands out one lock per package, and one per device, and forgets those nobody holds or waits for.
type locks struct {
	mu sync.Mutex
	m  map[store.PackageKey]*lock
}

type lock struct {
	held  chan struct{}
	users int
}

func newLocks() *locks { return &locks{m: map[store.PackageKey]*lock{}} }

// lock waits for the lock and returns the function that lets it go.
func (l *locks) lock(name store.PackageKey) (unlock func()) {
	unlock, _ = l.lockWhile(context.Background(), name)
	return unlock
}

// lockWhile is lock for as long as ctx has not ended. ok means that the lock is held.
func (l *locks) lockWhile(ctx context.Context, name store.PackageKey) (unlock func(), ok bool) {
	l.mu.Lock()
	n := l.m[name]
	if n == nil {
		n = &lock{held: make(chan struct{}, 1)}
		l.m[name] = n
	}
	n.users++
	l.mu.Unlock()
	leave := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if n.users--; n.users == 0 {
			delete(l.m, name)
		}
	}
	select {
	case n.held <- struct{}{}:
		return func() { <-n.held; leave() }, true
	case <-ctx.Done():
		leave()
		return nil, false
	}
}
