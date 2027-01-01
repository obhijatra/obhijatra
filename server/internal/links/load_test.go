// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"errors"
	"io"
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
		if got := u.add(link, sha, size, free, record); got != want {
			t.Errorf("%s %s, %d bytes: %v", link, sha, size, got)
		}
	}
	add("a", "1", 150, true)
	add("a", "1", 150, true) // once more, because the answer was lost: it counts once
	add("a", "2", 50, true)
	add("a", "3", 1, false) // a fifth of the disk for one link
	u.done("a", "1")        // a record has used it
	u.done("a", "1")
	add("a", "3", 150, true)
	add("b", "1", 200, true)
	add("c", "1", 101, false) // half of it for all
	add("c", "1", 100, true)
	now = now.Add(12 * time.Hour) // they are deleted after a day
	add("a", "4", 101, false)
	add("a", "4", 100, true)

	// A single record always fits, however little room there is.
	tiny := newUnused(func() time.Time { return now })
	if !tiny.add("a", "1", 50, 10, 50) || !tiny.add("a", "2", 50, 10, 50) || tiny.add("a", "3", 1, 10, 50) {
		t.Error("a small disk")
	}
}
