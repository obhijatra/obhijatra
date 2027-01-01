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
	clock   clock.Clock
	mu      sync.Mutex
	files   map[string]*chain.Element // by link and fingerprint
	order   *chain.List               // the one that came first at the front
	records map[string]begun          // those that the files belong to
	all     shelf                     // these two also count the files that are still coming
	links   map[string]shelf
	lie     int64 // bytes of those that are on the disk
	last    int64 // what the clock said
	// had is how much room there was at most since then. What others take meanwhile does not count for a while, or
	// the bounds would shrink under the feet of those who have begun.
	had, since int64
}

type (
	heap struct{ files, bytes int64 }
	// shelf is how much came from each network.
	shelf map[string]heap
	// begun is a record of which files are here or coming, and when the last one began or came.
	begun struct{ files, coming, at int64 }
	// unusedFile is one of them, or one that is coming. The network is the one that sent it first.
	unusedFile struct {
		link, network, record, sha string
		stored                     string // the fingerprint under which it lies on the disk
		size, at                   int64
	}
	// room is how much more of the disk strangers may take, less than nothing if it is too full, and how much a single
	// record may bring: by this link, and by any.
	room struct{ disk, record, largest int64 }
)

const (
	// unusedFor is an hour longer than files stay, because site.CleanFiles looks once an hour.
	unusedFor = 25 * time.Hour
	// unusedRest is how long they stay at least after the last sign of their record.
	unusedRest = 2 * time.Hour
	// unusedLeast is how long every file stays, as somebody else may just be storing the same one.
	unusedLeast = 10 * time.Minute
	// Small files fill no disk, but each needs a place in its directory and in this account.
	mostOfAll, mostOfLink = 100_000, 50_000
)

func newUnused(c clock.Clock) *unused {
	return &unused{clock: c, files: map[string]*chain.Element{}, order: chain.New(), records: map[string]begun{}, all: shelf{}, links: map[string]shelf{}}
}

// take takes room for a file before it comes in, or says no if there is none. Whoever asked says with end what
// became of the file, and deletes those that had to make way.
//
// All such files together may have half of the room that they could take, and those of one link half of that. One
// network gets no more than half of either, and never more than half of the room that is there now. It may have more
// by now, because the disk has filled up since; but then it counts with half, and the rest makes way. So what comes
// from one address never keeps those at another address from sending.
//
// rest is how much the same record still brings after this file. Room for the first is given only where the others
// would fit as well. So of many who send at the same moment the one who got room last can go on to the end, and then
// gives all of it back. Otherwise everybody could have sent half and wait for the others. Some never come back, and
// some never meant to send a record: when there is no room, their files make way after a while. A record never pushes
// out files of its own, which it would only have to bring again.
func (u *unused) take(f unusedFile, rest int64, r room) (took, ok bool, gone []unusedFile) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	for e := u.order.Front(); e != nil && now-e.Value.(*unusedFile).at >= unusedFor.Milliseconds(); e = u.order.Front() {
		u.drop(e)
	}
	if u.files[f.link+f.sha] != nil { // the same one again, because the answer was lost: it takes the place of the first
		if gone, ok = u.fit(f, 0, r, false); ok {
			u.sign(f, 0, 1)
		}
		return false, ok, gone
	}
	if gone, ok = u.fit(f, max(f.size, min(f.size+rest, r.record)), r, true); ok {
		u.count(f, 1)
		u.sign(f, 1, 1)
	}
	return ok, ok, gone
}

// content makes room on the disk for a record itself. It takes no part in what its files may have.
func (u *unused) content(link, network, instance string, size int64, r room) (gone []unusedFile, ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f := unusedFile{link: link, network: network, record: instance}
	u.sign(f, 0, 1)
	u.sign(f, 0, -1)
	return u.fit(f, size, r, false)
}

// fit takes files off the account until so many bytes more have room, on the disk and if shares is set also in what
// their network and link may have. If that cannot be reached, all of them stay.
func (u *unused) fit(f unusedFile, comes int64, r room, shares bool) (gone []unusedFile, ok bool) {
	now, disk := u.now(), max(r.disk+u.lie, 0)
	if disk > u.had || now < u.since || now-u.since >= unusedRest.Milliseconds() {
		u.had, u.since = disk, now
	}
	all := u.all.seen(f.network, comes, heap{mostOfAll, min(max(u.had/2, 2*r.largest), disk)})
	link := u.links[f.link].seen(f.network, comes, heap{mostOfLink, min(max(u.had/4, 2*r.record), disk)})
	var old []*chain.Element
	for e := u.order.Front(); r.disk < comes || shares && (all.full() || link.full()); e = e.Next() {
		if e == nil || now-e.Value.(*unusedFile).at < unusedLeast.Milliseconds() {
			return nil, false
		}
		one := e.Value.(*unusedFile)
		same := one.link == f.link
		helps := r.disk < comes || shares && (all.helps(one) || same && link.helps(one))
		if !helps || one.owner() == f.owner() || !u.waits(one, now) && !all.over(one) {
			continue
		}
		old = append(old, e)
		r.disk += one.size
		all.without(one)
		if same {
			link.without(one)
		}
	}
	for _, e := range old {
		gone = append(gone, *u.drop(e))
	}
	return gone, true
}

// seen is a shelf as one network sees it that wants to bring so many bytes: what it has there itself, and what all
// the others have, of whom none counts with more than half of the most.
type seen struct {
	shelf        shelf
	network      string
	comes        int64
	most         heap
	mine, others heap
	less         shelf // what the others would have to give up
}

func (s shelf) seen(network string, comes int64, most heap) *seen {
	v := &seen{shelf: s, network: network, comes: comes, most: most, mine: s[network], less: shelf{}}
	for name, has := range s {
		if name != network {
			v.others = v.others.plus(has.atMost(most.half()), 1)
		}
	}
	return v
}

func (v *seen) fits(has, most heap) bool {
	return has.files < most.files && has.bytes+v.comes <= most.bytes
}

func (v *seen) alone() bool { return v.fits(v.mine, v.most.half()) }

func (v *seen) together() bool { return v.fits(v.mine.plus(v.others, 1), v.most) }

func (v *seen) full() bool { return !v.alone() || !v.together() }

func (v *seen) helps(f *unusedFile) bool {
	return !v.together() || !v.alone() && f.network == v.network
}

// over reports whether somebody else has more than their share.
func (v *seen) over(f *unusedFile) bool {
	has, half := v.shelf[f.network].plus(v.less[f.network], -1), v.most.half()
	return f.network != v.network && (has.files > half.files || has.bytes > half.bytes)
}

func (v *seen) without(f *unusedFile) {
	one := heap{1, f.size}
	if f.network == v.network {
		v.mine = v.mine.plus(one, -1)
		return
	}
	before := v.shelf[f.network].plus(v.less[f.network], -1)
	v.less[f.network] = v.less[f.network].plus(one, 1)
	half := v.most.half()
	v.others = v.others.plus(before.atMost(half), -1).plus(before.plus(one, -1).atMost(half), 1)
}

func (h heap) half() heap { return heap{h.files / 2, h.bytes / 2} }

func (h heap) atMost(m heap) heap { return heap{min(h.files, m.files), min(h.bytes, m.bytes)} }

func (h heap) plus(m heap, sign int64) heap {
	return heap{h.files + sign*m.files, h.bytes + sign*m.bytes}
}

// end keeps the room for a file that lies on the disk now, for as long as it stays there from now on. It gives back
// what take took when the file was not stored, or when another request has brought the same one meanwhile.
func (u *unused) end(f unusedFile, took, stored bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	e := u.files[f.link+f.sha]
	if took && (!stored || e != nil) {
		u.count(f, -1)
		u.sign(f, -1, 0)
	}
	f.at = u.now()
	switch {
	case !stored:
	case e != nil:
		e.Value.(*unusedFile).at = f.at
		u.order.MoveToBack(e)
	default:
		if !took { // a record has used it while it came once more
			u.count(f, 1)
			u.sign(f, 1, 0)
		}
		// Or the whole request would stay in memory with them.
		f.sha, f.record = strings.Clone(f.sha), strings.Clone(f.record)
		u.files[f.link+f.sha] = u.order.PushBack(&f)
		u.lie += f.size
	}
	u.sign(f, 0, -1)
}

// back puts a file on the account again that had to make way and could not be deleted.
func (u *unused) back(f unusedFile) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.files[f.link+f.sha] == nil {
		u.count(f, 1)
		u.sign(f, 1, 0)
		u.files[f.link+f.sha] = u.order.PushFront(&f)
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

// waits reports whether nothing of a file's record has come for so long that the file may make way.
func (u *unused) waits(f *unusedFile, now int64) bool {
	r := u.records[f.owner()]
	return r.coming == 0 && now-max(r.at, f.at) >= unusedRest.Milliseconds()
}

// now is the time. When somebody has put the clock back, no file counts for longer than one that came just now.
func (u *unused) now() int64 {
	now := u.clock.Ms()
	if now < u.last {
		for e := u.order.Back(); e != nil && e.Value.(*unusedFile).at > now; e = e.Prev() {
			e.Value.(*unusedFile).at = now
		}
		for key, r := range u.records {
			r.at = min(r.at, now)
			u.records[key] = r
		}
	}
	u.last = now
	return now
}

func (u *unused) drop(e *chain.Element) *unusedFile {
	f := u.order.Remove(e).(*unusedFile)
	delete(u.files, f.link+f.sha)
	u.lie -= f.size
	u.count(*f, -1)
	u.sign(*f, -1, 0)
	return f
}

// owner names the record, which somebody at another address cannot keep alive.
func (f unusedFile) owner() string { return f.link + "|" + f.network + "|" + f.record }

// sign counts the files of a record and those on their way. Each that sets out or arrives is a sign of it.
func (u *unused) sign(f unusedFile, files, coming int64) {
	key := f.owner()
	r := u.records[key]
	r.files += files
	if r.coming += coming; coming != 0 {
		r.at = u.now()
	}
	if u.records[key] = r; r.files == 0 && r.coming == 0 {
		delete(u.records, key)
	}
}

func (u *unused) count(f unusedFile, sign int64) {
	if u.links[f.link] == nil {
		u.links[f.link] = shelf{}
	}
	for _, s := range []shelf{u.all, u.links[f.link]} {
		if s[f.network] = s[f.network].plus(heap{1, f.size}, sign); s[f.network].files == 0 {
			delete(s, f.network)
		}
	}
	if len(u.links[f.link]) == 0 {
		delete(u.links, f.link)
	}
}
