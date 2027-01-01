// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func isBusy(err error) bool {
	var p problem
	return errors.As(err, &p) && p.Code == errBusy.Code
}

func TestPool(t *testing.T) {
	p := &pool{all: 100, link: 60, network: 30, small: 10, by: map[string]int64{}}
	holds := []*hold{}
	grow := func(h *hold, n int64, want bool) {
		t.Helper()
		if err := h.grow(n); (err == nil) != want || err != nil && !isBusy(err) {
			t.Errorf("%s %s takes %d: %v", h.link, h.network, n, err)
		}
	}
	hold := func(link, network string, small bool) *hold {
		h := p.hold(link, network)
		h.small = small
		holds = append(holds, h)
		return h
	}
	one := hold("a", "x", false)
	grow(one, 20, true)
	grow(one, 10, true)
	grow(one, 1, false)                     // one network has enough
	grow(hold("b", "x", false), 1, false)   // also by another link
	grow(hold("a", "y", false), 30, true)   //
	grow(hold("a", "z", false), 1, false)   // one link has enough
	grow(hold("a", "z", true), 5, true)     // but something small still gets through
	grow(hold("b", "z", false), 25, true)   // and so does another link
	grow(hold("c", "v", false), 11, false)  // until all have taken everything
	grow(hold("c", "v", true), 20, true)    //
	grow(hold("link", "v", true), 1, false) //
	for _, h := range holds {
		h.free()
		h.free()
	}
	if p.used != 0 || len(p.by) != 0 {
		t.Errorf("%d %v", p.used, p.by)
	}
}

func TestRoomIsTakenForWhatArrives(t *testing.T) {
	p := newRecordPool()
	room := p.hold("a", "x")
	half := make([]byte, 100<<10)
	from, to := io.Pipe()
	got := make(chan error)
	go func() {
		_, err := io.ReadAll(counted{from, room, 3})
		got <- err
	}()
	if p.used != 0 {
		t.Error(p.used)
	}
	_, _ = to.Write(half)
	_ = to.Close()
	if err := <-got; err != nil || p.used != 3*int64(len(half)) {
		t.Error(err, p.used)
	}
	if _, err := io.ReadAll(counted{bytes.NewReader(make([]byte, 30<<20)), room, 3}); !isBusy(err) {
		t.Error("more than one network may take:", err)
	}
}

// ledger is an account with a clock of its own.
type ledger struct {
	*unused
	t            *testing.T
	time         time.Time
	free, record int64
}

func newLedger(t *testing.T, free, record int64) *ledger {
	l := &ledger{t: t, time: time.UnixMilli(1_800_000_000_000), free: free, record: record}
	l.unused = newUnused(func() time.Time { return l.time })
	return l
}

// add brings a file, if there is room for it and for what its record still brings.
func (l *ledger) add(link, network, sha string, size, rest int64) bool {
	f := unusedFile{link: link, network: network, sha: sha, size: size}
	took, ok := l.take(f, rest, l.free, l.record)
	if ok {
		l.end(f, took, true)
	}
	if took {
		l.free -= size
	}
	return ok
}

func (l *ledger) want(link, network, sha string, size int64, want bool) {
	l.t.Helper()
	if got := l.add(link, network, sha, size, 0); got != want {
		l.t.Errorf("%s from %s, %s, %d bytes: %v", link, network, sha, size, got)
	}
}

// pass is time that goes by. What is a day old by then is deleted from the disk.
func (l *ledger) pass(d time.Duration, deleted int64) {
	l.time = l.time.Add(d)
	l.free += deleted
}

func TestUnusedFiles(t *testing.T) {
	l := newLedger(t, 3000, 20)
	// A network may leave a fifth of what a link may have by all means.
	l.want("a", "v", "1", 100, true)
	l.want("a", "v", "1", 100, true) // once more, because the answer was lost: it counts once
	// And more, but never so much that half of it is gone.
	l.want("a", "v", "2", 150, true)
	l.want("a", "v", "3", 1, false)
	l.want("a", "w", "3", 100, true)
	l.want("a", "w", "4", 1, false)
	l.want("a", "x", "4", 100, true)
	l.want("a", "y", "5", 51, false) // a sixth of the room for one link
	l.want("a", "y", "5", 50, true)
	l.want("a", "z", "6", 1, false)
	// One network has half of what all have, whatever links it uses.
	l.want("b", "v", "1", 250, true)
	l.want("c", "v", "1", 1, false)
	l.want("c", "w", "1", 250, true) // and the others still have room
	l.want("e", "u", "1", 1, false)  // a third of the room for all
	l.used("a", "2")                 // a record has it
	l.used("a", "2")
	l.want("e", "u", "1", 100, true)

	// They are deleted a day after they came the last time, and not before.
	l = newLedger(t, 3000, 20)
	l.want("a", "v", "1", 100, true)
	l.want("a", "v", "2", 150, true)
	l.pass(24*time.Hour, 0)
	l.want("a", "v", "3", 1, false)
	l.want("a", "v", "2", 150, true)
	l.pass(time.Hour, 100)
	l.want("a", "v", "3", 101, false)
	l.want("a", "v", "3", 100, true)
	l.pass(25*time.Hour, 250)
	l.want("a", "v", "4", 250, true)
	if len(l.files) != 1 || l.order.Len() != 1 || len(l.by) != 4 || l.by[""] != (heap{1, 250}) || l.lie != 250 || l.free != 2750 {
		t.Errorf("%+v", l.unused)
	}
}

// However little room there is, one record of the largest size fits for each of two networks.
func TestUnusedFilesOnASmallDisk(t *testing.T) {
	for _, free := range []int64{10, 300, 500, 600, 700, 1000, 1200} {
		for _, links := range []string{"aa", "ab"} {
			l := newLedger(t, free, 50)
			for l.add(links[:1], "v", strconv.Itoa(l.order.Len()), 1, 0) {
			}
			l.want(links[1:], "w", "1", 50, true)
		}
		l := newLedger(t, free, 50)
		l.want("a", "v", "1", 50, true)
		if rest := int64(51); !newLedger(t, free, 50).add("a", "v", "1", 20, rest) {
			t.Error("a record with a little more than it may have never begins")
		}
	}
}

// Many people send records with several files at the same moment, and there is no room for all of them at once. Nobody
// may be left half-way, waiting for the others who wait as well.
func TestACrowdNeverBlocksItself(t *testing.T) {
	type person struct {
		link, network string
		files         []int64
		sent          int
	}
	stuck := 0
	for seed := range uint64(300) {
		for _, tells := range []bool{true, false} {
			r := rand.New(rand.NewPCG(seed, 1))
			l := newLedger(t, 3000, 60)
			crowd := make([]*person, 80)
			for i := range crowd {
				crowd[i] = &person{link: "ab"[r.IntN(2):][:1], network: strconv.Itoa(r.IntN(1 + int(seed%4)))}
				for range 1 + r.IntN(4) {
					crowd[i].files = append(crowd[i].files, 1+r.Int64N(15))
				}
			}
			for idle := 0; len(crowd) > 0 && idle < 2000; idle++ {
				i := r.IntN(len(crowd))
				p, rest := crowd[i], int64(0)
				name := func(n int) string { return fmt.Sprintf("%p %d", p, n) }
				for _, size := range p.files[p.sent+1:] {
					rest += size
				}
				if !tells {
					rest = 0
				}
				if !l.add(p.link, p.network, name(p.sent), p.files[p.sent], rest) {
					continue
				}
				idle = 0
				if p.sent++; p.sent == len(p.files) {
					for n := range p.files {
						l.used(p.link, name(n))
					}
					crowd = slices.Delete(crowd, i, i+1)
				}
			}
			switch {
			case len(crowd) > 0 && tells:
				t.Fatalf("%d: %d people wait for each other", seed, len(crowd))
			case len(crowd) > 0:
				stuck++
			case len(l.by) != 0 || l.lie != 0:
				t.Fatalf("%+v", l.unused)
			}
		}
	}
	if stuck == 0 {
		t.Error("the crowd is too small to show anything")
	}
}

// Empty files do not count for nothing, and one stranger alone takes the room from nobody else.
func TestManySmallUnusedFiles(t *testing.T) {
	l := newLedger(t, 1<<40, 50)
	fill := func(link, network string) (n int) {
		for l.add(link, network, network+strconv.Itoa(n), 1, 0) {
			n++
		}
		return n
	}
	for i, want := range []int{5000, 2000, 2000, 1000, 0} {
		if n := fill("a", strconv.Itoa(i)); n != want {
			t.Error(n, "from network", i)
		}
	}
	for i, want := range []int{5000, 5000, 5000, 5000, 0} {
		if n := fill("b"+strconv.Itoa(i), "0"); n != want {
			t.Error(n, "from one network by another link,", i)
		}
	}
	l.want("c", "1", "1", 1, true)
}

func TestUnusedFilesWhenTheClockIsPutBack(t *testing.T) {
	l := newLedger(t, 1200, 20)
	l.pass(30*24*time.Hour, 0)
	l.want("a", "v", "1", 50, true)
	l.want("a", "v", "2", 50, true)
	l.pass(-30*24*time.Hour, 0)
	l.want("a", "v", "3", 1, false)
	l.pass(25*time.Hour, 100)
	l.want("a", "v", "3", 100, true)
}

// The name of a file is a piece of the address of a request, and that can be long.
func TestUnusedFilesKeepNoRequests(t *testing.T) {
	l := newLedger(t, 1000, 20)
	address := strings.Repeat("x", 1000)
	l.want("a", "v", address[:64], 1, true)
	if f := l.order.Front().Value.(*unusedFile); unsafe.StringData(f.sha) == unsafe.StringData(address) {
		t.Error("the whole address stays in memory")
	}
}

// Whatever else is sent under the name of a file, what lies on the disk stays on the account, once.
func TestUnusedFilesStayOnTheCount(t *testing.T) {
	u := newLedger(t, 10, 100)
	file := func(sha string) unusedFile { return unusedFile{link: "a", network: "v", sha: sha, size: 50} }
	take := func(sha string, wantTook, wantOK bool) {
		t.Helper()
		if took, ok := u.take(file(sha), 0, u.free, u.record); took != wantTook || ok != wantOK {
			t.Errorf("%s: %v, %v", sha, took, ok)
		}
	}
	// Two requests bring the same one at once, and the slow one fails.
	take("1", true, true)
	take("1", true, true)
	u.end(file("1"), true, true)
	u.end(file("1"), true, false)
	take("2", true, true)
	take("3", false, false)
	u.end(file("2"), true, false)
	u.used("a", "1")
	// Or it comes second, and gives its room back.
	take("4", true, true)
	take("4", true, true)
	take("5", false, false)
	u.end(file("4"), true, true)
	u.end(file("4"), true, true)
	take("5", true, true)
	take("6", false, false)
	u.end(file("5"), true, false)
	// Something else under its name, which is refused, changes nothing.
	take("4", false, true)
	u.end(file("4"), false, false)
	take("5", true, true)
	take("6", false, false)
	u.end(file("5"), true, false)
	// A record takes it while it comes once more: then it lies there again for a day, and nobody has used it.
	take("4", false, true)
	u.used("a", "4")
	u.end(file("4"), false, true)
	take("5", true, true)
	take("6", false, false)
}
