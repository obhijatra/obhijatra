// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package recent

import (
	"strconv"
	"testing"
	"time"
)

func TestTheOldestKeyGoesFirst(t *testing.T) {
	m := New[int](3)
	for i := range 3 {
		m.Change(strconv.Itoa(i), func(v *int) { *v = i + 10 })
	}
	m.Change("0", func(v *int) { *v++ }) // used again, so "1" is now the oldest
	m.Change("new", func(v *int) { *v = 99 })
	if m.Len() != 3 || m.Get("0") != 11 || m.Get("1") != 0 || m.Get("2") != 12 || m.Get("new") != 99 {
		t.Fatal(m.Len(), m.Get("0"), m.Get("1"), m.Get("2"), m.Get("new"))
	}
	m.Forget("2")
	m.Forget("never there")
	if m.Len() != 2 || m.Get("2") != 0 {
		t.Fatal("not forgotten")
	}
}

func TestPaceGivesBackWithTime(t *testing.T) {
	now := time.UnixMilli(10_000_000)
	p := NewPace(func() time.Time { return now }, 10)
	take := func(key string, n float64, wantOK bool, wantWait int64) {
		t.Helper()
		if ok, wait := p.Take(key, 3, 60, n); ok != wantOK || wait != wantWait {
			t.Errorf("%s takes %v: %v, %d ms; want %v, %d ms", key, n, ok, wait, wantOK, wantWait)
		}
	}
	take("a", 3, true, 0)
	take("a", 1, false, 60_001) // one token a minute
	take("b", 1, true, 0)       // nobody pays for a neighbour
	now = now.Add(60_001 * time.Millisecond)
	take("a", 1, true, 0)
	take("a", 2, false, 119_999)
	now = now.Add(-time.Hour) // a clock that is set back gives nothing and takes nothing
	take("a", 1, false, 59_999)
	p.Give("a", 2)
	take("a", 2, true, 0)
	p.Give("b", 5) // never more than all of it
	take("b", 4, false, 60_001)
}
