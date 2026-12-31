// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/recent"
)

// maxBuckets bounds the memory of the limiter to a few megabytes. Beyond it the bucket that was not
// used for longest is dropped.
const maxBuckets = 20_000

// limiter is a token bucket per key, in memory. Keys that hold a visitor's address must use
// Origin.Network: one IPv6 connection has more addresses than anyone can count.
type limiter struct {
	clock   clock.Clock
	buckets *recent.Map[bucket]
}

type bucket struct {
	used float64 // tokens taken and not yet given back
	at   int64
}

func newLimiter(c clock.Clock) *limiter { return &limiter{c, recent.New[bucket](maxBuckets)} }

// allow takes one token from key's bucket, which holds burst tokens and gains perSecond.
func (l *limiter) allow(key string, burst, perSecond float64) (ok bool) {
	now := l.clock.Ms()
	l.buckets.Change(key, func(b *bucket) {
		b.used = max(0, b.used-float64(max(0, now-b.at))/1000*perSecond) // the clock may have been set back
		b.at = now
		if ok = b.used+1 <= burst; ok {
			b.used++
		}
	})
	return ok
}
