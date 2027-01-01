// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"testing"
	"time"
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

func TestUnusedFiles(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	u := newUnused(func() time.Time { return now })
	const free, record = 1000, 50
	add := func(link, sha string, size int64, want bool) {
		t.Helper()
		took, ok := u.take(link, sha, size, free, record)
		if ok != want {
			t.Errorf("%s %s, %d bytes: %v", link, sha, size, ok)
		}
		if ok {
			u.end(link, sha, size, took, true)
		}
	}
	add("a", "1", 150, true)
	add("a", "1", 150, true) // once more, because the answer was lost: it counts once
	add("a", "2", 50, true)
	add("a", "3", 1, false) // a fifth of the disk for one link
	u.used("a", "1")        // a record has it
	u.used("a", "1")
	add("a", "3", 150, true)
	add("b", "1", 200, true)
	add("c", "1", 101, false) // half of it for all
	add("c", "1", 100, true)

	// They are deleted a day after they came the last time, and not before.
	now = now.Add(24 * time.Hour)
	add("a", "4", 1, false)
	add("a", "2", 50, true)
	now = now.Add(time.Hour)
	add("a", "4", 151, false)
	add("a", "4", 150, true)
	add("a", "5", 1, false)
	now = now.Add(25 * time.Hour)
	add("a", "6", 200, true)
	if len(u.files) != 1 || u.order.Len() != 1 || len(u.by) != 2 || u.by[""] != (heap{1, 200}) {
		t.Errorf("%+v", u)
	}

	// A single record always fits, however little room there is.
	u = newUnused(func() time.Time { return now })
	room := func(sha string, size int64) bool {
		took, ok := u.take("a", sha, size, 10, 50)
		if ok {
			u.end("a", sha, size, took, true)
		}
		return ok
	}
	if !room("1", 50) || !room("2", 50) || room("3", 1) {
		t.Error("a small disk")
	}

	// Empty files do not count for nothing.
	u = newUnused(func() time.Time { return now })
	n := 0
	for ; n <= mostOfLink; n++ {
		if took, ok := u.take("a", strconv.Itoa(n), 1, 1<<40, 50); !ok {
			break
		} else {
			u.end("a", strconv.Itoa(n), 1, took, true)
		}
	}
	if _, ok := u.take("b", "1", 1, 1<<40, 50); n != mostOfLink || !ok {
		t.Error(n, ok)
	}
}

// Whatever else is sent under the name of a file, what lies on the disk stays on the account, once.
func TestUnusedFilesStayOnTheCount(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	u := newUnused(func() time.Time { return now })
	take := func(sha string, wantTook, wantOK bool) {
		t.Helper()
		if took, ok := u.take("a", sha, 50, 10, 50); took != wantTook || ok != wantOK {
			t.Errorf("%s: %v, %v", sha, took, ok)
		}
	}
	// Two requests bring the same one at once, and the slow one fails.
	take("1", true, true)
	take("1", true, true)
	u.end("a", "1", 50, true, true)
	u.end("a", "1", 50, true, false)
	take("2", true, true)
	take("3", false, false)
	u.end("a", "2", 50, true, false)
	u.used("a", "1")
	// Or it comes second, and gives its room back.
	take("4", true, true)
	take("4", true, true)
	take("5", false, false)
	u.end("a", "4", 50, true, true)
	u.end("a", "4", 50, true, true)
	take("5", true, true)
	take("6", false, false)
	u.end("a", "5", 50, true, false)
	// Something else under its name, which is refused, changes nothing.
	take("4", false, true)
	u.end("a", "4", 50, false, false)
	take("5", true, true)
	take("6", false, false)
	u.end("a", "5", 50, true, false)
	// A record takes it while it comes once more: then it lies there again for a day, and nobody has used it.
	take("4", false, true)
	u.used("a", "4")
	u.end("a", "4", 50, false, true)
	take("5", true, true)
	take("6", false, false)
}
