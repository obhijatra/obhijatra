// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package recent

import "github.com/obhijatra/obhijatra/server/internal/clock"

// Pace holds back whoever does something too often: a token bucket per key, in memory. A key that holds a
// visitor's address must hold the network (people.Origin.Network), since one IPv6 connection has more
// addresses than anyone can count.
type Pace struct {
	clock   clock.Clock
	buckets *Map[bucket]
}

type bucket struct {
	used float64 // tokens taken and not yet given back
	at   int64
}

// NewPace remembers at most max keys.
func NewPace(c clock.Clock, max int) *Pace { return &Pace{c, New[bucket](max)} }

// Take takes n tokens from key's bucket, which holds burst tokens and gains perHour. If there are not enough
// it takes none and says after how many milliseconds there will be.
func (p *Pace) Take(key string, burst, perHour, n float64) (ok bool, wait int64) {
	now := p.clock.Ms()
	perMs := perHour / 3_600_000
	p.buckets.Change(key, func(b *bucket) {
		b.used = max(0, b.used-float64(max(0, now-b.at))*perMs) // the clock may have been set back
		b.at = now
		if ok = b.used+n <= burst; ok {
			b.used += n
			return
		}
		wait = int64((b.used+n-burst)/perMs) + 1
	})
	return ok, wait
}

// Give gives n tokens back to key's bucket before their time.
func (p *Pace) Give(key string, n float64) {
	p.buckets.Change(key, func(b *bucket) { b.used = max(0, b.used-n) })
}
