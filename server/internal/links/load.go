// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	chain "container/list"
	"io"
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
	by    map[string]heap           // by link, and "" for all of them, with those that are still coming
}

type (
	heap       struct{ files, bytes int64 }
	unusedFile struct {
		link, sha string
		size, at  int64
	}
)

const (
	// unusedFor is an hour longer than files stay, because site.CleanFiles looks once an hour.
	unusedFor = 25 * time.Hour
	// Small files fill no disk, but each needs a place in its directory and in this account.
	mostOfLink, mostOfAll = 10_000, 50_000
)

func newUnused(c clock.Clock) *unused {
	return &unused{clock: c, files: map[string]*chain.Element{}, order: chain.New(), by: map[string]heap{}}
}

// take takes room for a file before it comes in, or says no if link or all links together have too many already.
// Whoever asked says with end what became of the file. free is how much room the disk has, and record how much a
// single record may bring.
func (u *unused) take(link, sha string, size, free, record int64) (took, ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for e := u.order.Front(); e != nil && u.clock.Ms()-e.Value.(*unusedFile).at >= unusedFor.Milliseconds(); e = u.order.Front() {
		u.drop(e)
	}
	if u.files[link+sha] != nil {
		return false, true // the same one again, because the answer was lost
	}
	ofLink, ofAll := u.by[link], u.by[""]
	if ofLink.files >= mostOfLink || ofAll.files >= mostOfAll || ofLink.bytes+size > max(free/5, 2*record) || ofAll.bytes+size > max(free/2, 2*record) {
		return false, false
	}
	u.count(link, 1, size)
	return true, true
}

// end keeps the room for a file that lies on the disk now, for as long as it stays there from now on. It gives back
// what take took when the file was not stored, or when another request has brought the same one meanwhile.
func (u *unused) end(link, sha string, size int64, took, stored bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	e := u.files[link+sha]
	if took && (!stored || e != nil) {
		u.count(link, -1, -size)
	}
	switch {
	case !stored:
	case e != nil:
		e.Value.(*unusedFile).at = u.clock.Ms()
		u.order.MoveToBack(e)
	default:
		if !took { // a record has used it while it came once more
			u.count(link, 1, size)
		}
		u.files[link+sha] = u.order.PushBack(&unusedFile{link, sha, size, u.clock.Ms()})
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

func (u *unused) drop(e *chain.Element) {
	f := u.order.Remove(e).(*unusedFile)
	delete(u.files, f.link+f.sha)
	u.count(f.link, -1, -f.size)
}

func (u *unused) count(link string, files, bytes int64) {
	for _, key := range []string{link, ""} {
		now := heap{u.by[key].files + files, u.by[key].bytes + bytes}
		if u.by[key] = now; now.files == 0 {
			delete(u.by, key)
		}
	}
}
