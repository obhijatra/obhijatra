// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	chain "container/list"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/clock"
)

// This file bounds what strangers can make the server hold: in memory for a moment, and on the disk for a day.

// pool bounds how much memory strangers take at one moment: in all, by one link and from one network, whatever links
// it uses. So a few slow connections hold up only people behind the same address.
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

// unused is the account of the files that came and that no record has used yet. They lie on the disk for a day
// (site.CleanFiles), so without a bound strangers could fill it with files and never send a record.
type unused struct {
	clock clock.Clock
	mu    sync.Mutex
	files map[string]*chain.Element // by link and fingerprint
	order *chain.List               // the one that goes next at the front
	by    map[string]heap           // for each of unusedFile.keys, with those that are still coming
	lie   int64                     // bytes of those that are on the disk
	last  int64                     // what the clock said
	// room is how much the disk would have without these files, and since when that is known. It is not lowered for
	// a day, or it would shrink under the feet of those who have begun (see take).
	room, since int64
}

type (
	heap struct{ files, bytes int64 }
	// unusedFile is one of them, or one that is coming. The network is the one that sent it first.
	unusedFile struct {
		link, network, sha string
		size, at           int64
	}
)

const (
	// unusedFor is an hour longer than files stay, because site.CleanFiles looks once an hour.
	unusedFor = 25 * time.Hour
	// Small files fill no disk, but each needs a place in its directory and in this account.
	mostOfAll, mostOfLink, shareOfNetwork = 50_000, 10_000, 2_000
)

func newUnused(c clock.Clock) *unused {
	return &unused{clock: c, files: map[string]*chain.Element{}, order: chain.New(), by: map[string]heap{}}
}

// take takes room for a file before it comes in, or says no if there are too many already. Whoever asked says with
// end what became of the file. free is how much room the disk has, and record how much a single record may bring.
//
// All such files together may have a third of the room that the disk would have without them, and those of one link
// half of that. One network gets no more than half of either, so one stranger alone cannot take it from everybody
// else; and when half of what a link may have is gone, a network gets only a fifth of it.
//
// rest is how much the same record still brings after this file. Room for the first is given only where the others
// would fit as well. So of many who send at the same moment, the one who got room last can always finish, and then
// gives all of it back. Otherwise everybody could have sent half and wait for the others.
func (u *unused) take(f unusedFile, rest, free, record int64) (took, ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	for e := u.order.Front(); e != nil && now-e.Value.(*unusedFile).at >= unusedFor.Milliseconds(); e = u.order.Front() {
		u.drop(e)
	}
	if u.files[f.link+f.sha] != nil {
		return false, true // the same one again, because the answer was lost
	}
	if room := free + u.lie; room > u.room || now-u.since >= unusedFor.Milliseconds() {
		u.room, u.since = room, now
	}
	all, link := heap{mostOfAll, max(u.room/3, 2*record)}, heap{mostOfLink, max(u.room/6, 2*record)}
	share := heap{shareOfNetwork, max(u.room/30, record)}
	comes := max(f.size, min(f.size+rest, record))
	fits := func(key string, most heap) bool {
		has := u.by[key]
		return has.files < most.files && has.bytes+comes <= most.bytes
	}
	k := f.keys()
	if !fits(k.all, all) || !fits(k.link, link) || !fits(k.network, all.half()) || !fits(k.link, link.half()) && !fits(k.here, share) {
		return false, false
	}
	u.count(f, 1)
	return true, true
}

func (h heap) half() heap { return heap{h.files / 2, h.bytes / 2} }

// end keeps the room for a file that lies on the disk now, for as long as it stays there from now on. It gives back
// what take took when the file was not stored, or when another request has brought the same one meanwhile.
func (u *unused) end(f unusedFile, took, stored bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	e := u.files[f.link+f.sha]
	if took && (!stored || e != nil) {
		u.count(f, -1)
	}
	switch {
	case !stored:
	case e != nil:
		e.Value.(*unusedFile).at = u.now()
		u.order.MoveToBack(e)
	default:
		if !took { // a record has used it while it came once more
			u.count(f, 1)
		}
		f.at = u.now()
		f.sha = strings.Clone(f.sha) // or the whole address of the request would stay in memory with it
		u.files[f.link+f.sha] = u.order.PushBack(&f)
		u.lie += f.size
	}
}

// used takes a file off the account, because a record has it now.
func (u *unused) used(link, sha string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if e := u.files[link+sha]; e != nil {
		u.drop(e)
	}
}

// now is the time. When somebody has put the clock back, no file counts for longer than one that came just now.
func (u *unused) now() int64 {
	now := u.clock.Ms()
	for e := u.order.Back(); now < u.last && e != nil && e.Value.(*unusedFile).at > now; e = e.Prev() {
		e.Value.(*unusedFile).at = now
	}
	u.last, u.since = now, min(u.since, now)
	return now
}

func (u *unused) drop(e *chain.Element) {
	f := u.order.Remove(e).(*unusedFile)
	delete(u.files, f.link+f.sha)
	u.lie -= f.size
	u.count(*f, -1)
}

// places are where a file counts: in all, for its link, for its network, and for its network by this link.
type places struct{ all, link, network, here string }

func (f unusedFile) keys() places {
	return places{"", "l" + f.link, "n" + f.network, "h" + f.link + "|" + f.network}
}

func (u *unused) count(f unusedFile, sign int64) {
	k := f.keys()
	for _, key := range []string{k.all, k.link, k.network, k.here} {
		now := heap{u.by[key].files + sign, u.by[key].bytes + sign*f.size}
		if u.by[key] = now; now.files == 0 {
			delete(u.by, key)
		}
	}
}
