// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"sync"

	"github.com/obhijatra/obhijatra/server/internal/clock"
)

// limiter is a token bucket per key, in memory.
type limiter struct {
	clock clock.Clock
	mu    sync.Mutex
	m     map[string]*bucket
	swept int64
}

type bucket struct {
	tokens float64
	at     int64
}

func newLimiter(c clock.Clock) *limiter { return &limiter{clock: c, m: map[string]*bucket{}} }

// allow takes one token from key's bucket, which holds burst tokens and gains perSecond.
func (l *limiter) allow(key string, burst, perSecond float64) bool {
	now := l.clock.Ms()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now-l.swept > 60_000 {
		for k, b := range l.m {
			if now-b.at > 3_600_000 {
				delete(l.m, k)
			}
		}
		l.swept = now
	}
	b := l.m[key]
	if b == nil {
		b = &bucket{tokens: burst, at: now}
		l.m[key] = b
	}
	b.tokens = min(burst, b.tokens+float64(now-b.at)/1000*perSecond)
	b.at = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
