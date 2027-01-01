// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"errors"
	"io"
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

// add brings a file, if there is room.
func (l *ledger) add(link, network, sha string, size int64) bool {
	f := unusedFile{link: link, network: network, sha: sha, size: size}
	took, ok := l.take(f, l.free, l.record)
	if ok {
		l.end(f, took, true)
	}
	return ok
}

func (l *ledger) want(link, network, sha string, size int64, want bool) {
	l.t.Helper()
	if got := l.add(link, network, sha, size); got != want {
		l.t.Errorf("%s from %s, %s, %d bytes: %v", link, network, sha, size, got)
	}
}

func TestUnusedFiles(t *testing.T) {
	l := newLedger(t, 1000, 20)
	// A network may leave a fifth of what a link may, here two whole records, whatever links it uses.
	l.want("a", "v", "1", 40, true)
	l.want("a", "v", "1", 40, true) // once more, because the answer was lost: it counts once
	l.want("a", "v", "2", 1, false)
	l.want("b", "v", "2", 1, false)
	for i := range 4 {
		l.want("a", strconv.Itoa(i), "x"+strconv.Itoa(i), 40, true)
	}
	l.want("a", "w", "2", 1, false) // a fifth of the disk for one link
	l.want("b", "w", "2", 40, true) // and there is room for the others
	l.used("a", "1")                // a record has it
	l.used("a", "1")
	l.want("a", "v", "3", 40, true)
	for i := range 6 {
		l.want("c", strconv.Itoa(10+i), strconv.Itoa(i), 30, true)
	}
	for i := range 2 {
		l.want("d", strconv.Itoa(20+i), strconv.Itoa(i), 40, true)
	}
	l.want("e", "y", "1", 1, false) // half of it for all
	l.used("c", "0")
	l.want("e", "y", "1", 30, true)

	// They are deleted a day after they came the last time, and not before.
	l.time = l.time.Add(24 * time.Hour)
	l.want("a", "z", "4", 1, false)
	l.want("a", "v", "3", 40, true)
	l.time = l.time.Add(time.Hour)
	l.want("a", "v", "4", 1, false)
	l.want("a", "z", "4", 40, true)
	l.time = l.time.Add(25 * time.Hour)
	l.want("a", "v", "6", 40, true)
	if len(l.files) != 1 || l.order.Len() != 1 || len(l.by) != 3 || l.by[""] != (heap{1, 40}) {
		t.Errorf("%+v", l.unused)
	}

	// Two large records always fit, however little room there is.
	l = newLedger(t, 10, 50)
	l.want("a", "v", "1", 50, true)
	l.want("a", "v", "2", 50, true)
	l.want("a", "v", "3", 1, false)
}

// Empty files do not count for nothing, and one stranger alone takes the room from nobody else.
func TestManySmallUnusedFiles(t *testing.T) {
	l := newLedger(t, 1<<40, 50)
	fill := func(link, network string) (n int) {
		for l.add(link, network, network+strconv.Itoa(n), 1) {
			n++
		}
		return n
	}
	for i := range 5 {
		if n := fill("a", strconv.Itoa(i)); n != mostOfNetwork {
			t.Error(n, "from one network")
		}
	}
	if n := fill("b", "0"); n != 0 {
		t.Error(n, "more by another link")
	}
	if n := fill("a", "5"); n != 0 {
		t.Error(n, "more by a link that has enough")
	}
	l.want("b", "5", "1", 1, true)
}

func TestUnusedFilesWhenTheClockIsPutBack(t *testing.T) {
	l := newLedger(t, 1000, 20)
	l.time = l.time.Add(30 * 24 * time.Hour)
	l.want("a", "v", "1", 20, true)
	l.want("a", "v", "2", 20, true)
	l.time = l.time.Add(-30 * 24 * time.Hour)
	l.want("a", "v", "3", 1, false)
	l.time = l.time.Add(25 * time.Hour)
	l.want("a", "v", "3", 40, true)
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
	u := newLedger(t, 10, 50)
	file := func(sha string) unusedFile { return unusedFile{link: "a", network: "v", sha: sha, size: 50} }
	take := func(sha string, wantTook, wantOK bool) {
		t.Helper()
		if took, ok := u.take(file(sha), u.free, u.record); took != wantTook || ok != wantOK {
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
