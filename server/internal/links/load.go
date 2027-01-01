// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"io"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/recent"
)

// This file bounds what strangers can make the server hold: in memory for a moment, and on the disk for a day.

// pool bounds how much memory strangers take at one moment: in all, by one link and from one network. So nobody
// can stop the links of others with a few slow connections.
type pool struct {
	all, link, network int64
	// small is how much more there is for small requests, so that a record without much in it still gets
	// through when large ones have taken everything.
	small int64

	mu   sync.Mutex
	used int64
	by   map[string]int64
}

const (
	// A request costs this much before any of its body has arrived.
	loadRequest = 64 << 10
	smallBody   = 256 << 10
	// A file goes to the disk as it comes.
	loadFile = 512 << 10
)

func newRecordPool() *pool {
	return &pool{all: 192 << 20, link: 96 << 20, network: 64 << 20, small: 16 << 20, by: map[string]int64{}}
}

// newFilePool is apart, so that files which come in slowly never take the room for records.
func newFilePool() *pool {
	return &pool{all: 128 << 20, link: 64 << 20, network: 16 << 20, by: map[string]int64{}}
}

// hold is what one request takes. Its owner frees it.
type hold struct {
	p             *pool
	link, network string
	small         bool
	n             int64
}

func (p *pool) hold(link, network string) *hold {
	return &hold{p: p, link: "l" + link, network: "n" + network}
}

// grow makes room for n more bytes, or gives errBusy.
func (h *hold) grow(n int64) error {
	p, more := h.p, int64(0)
	if h.small {
		more = p.small
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used+n > p.all+more || p.by[h.link]+n > p.link+more || p.by[h.network]+n > p.network+more {
		return errBusy
	}
	p.used += n
	p.by[h.link] += n
	p.by[h.network] += n
	h.n += n
	return nil
}

func (h *hold) free() {
	p := h.p
	p.mu.Lock()
	defer p.mu.Unlock()
	p.used -= h.n
	for _, key := range []string{h.link, h.network} {
		if p.by[key] -= h.n; p.by[key] <= 0 {
			delete(p.by, key)
		}
	}
	h.n = 0
}

// counted takes room for what arrives, and not for what somebody only says will come.
type counted struct {
	r    io.Reader
	room *hold
	each int64 // how many bytes of memory one byte of the body takes
}

func (c counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if full := c.room.grow(c.each * int64(n)); full != nil {
		return 0, full
	}
	return n, err
}

// unused counts the files that came and that no record has used yet. Each stays for a day (site.CleanFiles), so
// without a bound strangers could fill the disk with files and never send a record.
type unused struct {
	pace *recent.Pace
	size *recent.Map[int64] // of each such file, by its link and fingerprint
}

func newUnused(c clock.Clock) *unused {
	return &unused{recent.NewPace(c, 20_000), recent.New[int64](50_000)}
}

const unusedFor = 24 * time.Hour

// add counts a file before it is taken in, unless link or all links together have too many already. free is how
// much room the disk has, and record how much a single record may bring.
func (u *unused) add(link, sha string, size, free, record int64) bool {
	if u.size.Get(link+sha) > 0 {
		return true // the same one again, because the answer was lost
	}
	ofLink, ofAll := float64(max(free/5, 2*record)), float64(max(free/2, 2*record))
	if ok, _ := u.pace.Take(link, ofLink, ofLink/unusedFor.Hours(), float64(size)); !ok {
		return false
	}
	if ok, _ := u.pace.Take("", ofAll, ofAll/unusedFor.Hours(), float64(size)); !ok {
		u.pace.Give(link, float64(size))
		return false
	}
	u.size.Change(link+sha, func(n *int64) { *n = size })
	return true
}

// done takes a file off the count: a record has used it, or it was not stored.
func (u *unused) done(link, sha string) {
	size := u.size.Get(link + sha)
	u.size.Forget(link + sha)
	u.pace.Give(link, float64(size))
	u.pace.Give("", float64(size))
}
