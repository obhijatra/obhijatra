// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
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

// ledger is an account with a clock and a disk of its own.
type ledger struct {
	*unused
	t    *testing.T
	time time.Time
	room
	gone map[string]bool // what had to make way, by link and name
}

func newLedger(t *testing.T, disk, record int64) *ledger {
	l := &ledger{t: t, time: time.UnixMilli(1_800_000_000_000), room: room{disk, record, record}, gone: map[string]bool{}}
	l.unused = newUnused(func() time.Time { return l.time })
	return l
}

// begin makes room for a file, if there is any for it and for what its record still brings. The name of a file begins
// with that of its record and a space; without a space it is the only one.
func (l *ledger) begin(link, network, sha string, size, rest int64) (f unusedFile, took, ok bool) {
	record, _, _ := strings.Cut(sha, " ")
	f = unusedFile{link: link, network: network, record: record, sha: sha, size: size}
	took, ok, gone := l.take(f, rest, l.room)
	for _, old := range gone {
		l.gone[old.link+old.sha] = true
		l.disk += old.size
	}
	return f, took, ok
}

// add brings a file at once.
func (l *ledger) add(link, network, sha string, size, rest int64) bool {
	f, took, ok := l.begin(link, network, sha, size, rest)
	if ok {
		l.end(f, took, true)
	}
	if took {
		l.disk -= size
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
	l.disk += deleted
}

func TestUnusedFiles(t *testing.T) {
	l := newLedger(t, 2000, 20)
	// One link has a quarter of the room, and one network half of that.
	l.want("a", "v", "1", 250, true)
	l.want("a", "v", "1", 250, true) // once more, because the answer was lost: it counts once
	l.want("a", "v", "2", 1, false)
	l.want("a", "w", "2", 250, true)
	l.want("a", "x", "3", 1, false)
	// All have half of it, and one network half of that, whatever links it uses.
	l.want("b", "v", "1", 250, true)
	l.want("c", "v", "1", 1, false)
	l.want("c", "w", "1", 250, true)
	l.want("e", "u", "1", 1, false)
	l.used("a", "1") // a record has it
	l.used("a", "1")
	l.want("e", "u", "1", 250, true)

	// Without need they stay for a day from when they came the last time.
	l = newLedger(t, 2000, 20)
	l.want("a", "v", "1", 100, true)
	l.want("a", "v", "2", 100, true)
	l.pass(24*time.Hour, 0)
	l.want("a", "v", "2", 100, true)
	l.want("a", "v", "3", 50, true)
	if len(l.gone) != 0 || len(l.files) != 3 {
		t.Errorf("%v %v", l.gone, l.files)
	}
	l.pass(time.Hour, 100)
	l.want("a", "v", "4", 100, true)
	l.pass(25*time.Hour, 250)
	l.want("a", "v", "5", 250, true)
	if len(l.gone) != 0 || len(l.files) != 1 || l.order.Len() != 1 || len(l.records) != 1 || len(l.links) != 1 || l.all["v"] != (heap{1, 250}) || l.lie != 250 || l.disk != 1750 {
		t.Errorf("%+v", l.unused)
	}
}

// Where there is no room, what has waited for long makes way, but only that and only where it helps.
func TestUnusedFilesMakeWay(t *testing.T) {
	l := newLedger(t, 2000, 100)
	gone := func(want ...string) {
		t.Helper()
		if got := slices.Sorted(maps.Keys(l.gone)); !slices.Equal(got, want) {
			t.Errorf("%q had to make way, not %q", got, want)
		}
	}
	l.want("b", "v", "0", 10, true)
	l.want("a", "w", "9", 10, true)
	for i := range 5 {
		l.want("a", "v", strconv.Itoa(i), 50, true)
	}
	l.pass(unusedRest-time.Minute, 0)
	l.want("a", "v", "2", 50, true) // this one came again
	l.want("a", "v", "5", 50, false)
	gone()
	l.pass(time.Minute, 0)
	l.want("a", "v", "6", 251, false) // also without all of them there would be no room
	gone()
	l.want("a", "v", "6", 60, true)
	gone("a0", "a1")
	l.want("a", "v", "7", 40, true)
	if !l.add("a", "v", "8", 10, 20) {
		t.Error("no room for a record of which more comes")
	}
	gone("a0", "a1", "a3")
}

// The files of a record stay for as long as something of it comes, and it never pushes out its own.
func TestUnusedFilesStayWithTheirRecord(t *testing.T) {
	l := newLedger(t, 2000, 100)
	l.want("a", "v", "long 1", 100, true)
	l.want("a", "v", "left 1", 100, true)
	l.pass(unusedRest, 0)
	l.want("a", "v", "long 2", 100, true)
	if len(l.gone) != 1 || !l.gone["aleft 1"] {
		t.Error(l.gone)
	}
	l.pass(unusedRest-time.Minute, 0)
	l.want("a", "v", "long 3", 10, true)
	slow, took, _ := l.begin("a", "v", "long 4", 10, 0)
	l.pass(unusedRest, 0)
	l.want("a", "v", "other 1", 50, false) // that one is still on its way
	l.end(slow, took, true)
	l.pass(unusedRest-time.Minute, 0)
	sign := func(network, record string) {
		t.Helper()
		if gone, ok := l.content("a", network, record, 1, l.room); !ok || len(gone) > 0 {
			t.Error(gone, ok)
		}
	}
	sign("v", "long")
	sign("v", "nobody")
	l.pass(unusedRest-time.Minute, 0)
	sign("w", "long") // somebody at another address
	l.want("a", "v", "other 1", 50, false)
	l.pass(time.Minute, 0)
	l.want("a", "v", "other 1", 50, true)
	if len(l.gone) != 2 || !l.gone["along 1"] || len(l.records) != 2 {
		t.Error(l.gone, l.records)
	}
}

// However little room there is, whoever is alone at one address leaves half of it to the others, or enough for a
// record of the largest size, whatever link they use.
func TestUnusedFilesOnASmallDisk(t *testing.T) {
	for _, disk := range []int64{0, 10, 100, 300, 500, 600, 700, 1000, 1200} {
		for _, links := range []string{"aa", "ab"} {
			l := newLedger(t, disk, 50)
			for _, link := range []string{links[:1], "c", "d"} {
				l.record = 300 // these take larger files
				if link == links[1:] {
					l.record = 50
				}
				l.largest = 300
				for l.add(link, "v", strconv.Itoa(l.order.Len()), 1, 0) {
				}
			}
			if l.disk < disk/2 {
				t.Errorf("one address has left only %d of %d", l.disk, disk)
			}
			l.record = 50
			if size := min(50, disk/2); size > 0 {
				l.want(links[1:], "w", "1", size, true)
			}
		}
	}
	if l := newLedger(t, 100, 50); !l.add("a", "v", "1", 20, 31) {
		t.Error("a record with a little more than it may have never begins")
	}
}

// One address has filled its share when the disk fills up with other things, and sends everything again and again so
// that it stays. Others still find room, and when all of it makes way, only as much goes as is needed.
func TestUnusedFilesWhenTheDiskFillsUp(t *testing.T) {
	l := newLedger(t, 4000, 50)
	junk := func(link, network string, n int) {
		for i := range n {
			l.add(link, network, network+strconv.Itoa(i), 10, 0)
		}
	}
	for range 2 {
		junk("a", "v", 50)
		junk("b", "v", 50)
	}
	if l.lie != 1000 {
		t.Fatal(l.lie)
	}
	l.disk = 1000
	for range 3 {
		l.pass(unusedRest-time.Minute, 0)
		junk("a", "v", 50)
		junk("b", "v", 50)
	}
	// The room is 2000 now: 1000 for all and 500 for one link, and the first address counts with half of either.
	l.want("c", "v", "v", 1, false)
	l.want("a", "w", "w1", 250, true)
	l.want("a", "w", "w2", 1, false)
	l.want("c", "x", "x1", 250, true)
	l.want("c", "y", "y1", 1, false)
	l.pass(unusedRest, 0)
	l.want("a", "x", "x2", 250, true)
	if a, b := l.links["a"]["v"].files, l.links["b"]["v"].files; len(l.gone) != 75 || a != 0 || b != 25 || l.gone["aw1"] {
		t.Errorf("%d had to make way: %v", len(l.gone), l.gone)
	}
}

// The disk fills up within minutes, and one address sends at once: it still leaves half of what there is.
func TestUnusedFilesAfterTheDiskFilledUp(t *testing.T) {
	for _, links := range []string{"a", "abc"} {
		l := newLedger(t, 10_000, 50)
		l.want("a", "w", "1", 10, true)
		l.pass(time.Minute, 0)
		l.disk = 1500
		for _, link := range strings.Split(links, "") {
			for i := 0; l.add(link, "v", "junk "+strconv.Itoa(i), 10, 0); i++ {
			}
		}
		if l.disk < 740 || l.disk > 760 {
			t.Errorf("one address left %d of 1500", l.disk)
		}
		l.want("a", "w", "2", 50, true)
	}
}

// One address filled its share while there was much room, and keeps it alive. When the disk is nearly full, what it has
// beyond its share makes way, and only as much as is needed.
func TestUnusedFilesBeyondAShareMakeWay(t *testing.T) {
	l := newLedger(t, 4000, 100)
	for i := range 100 {
		l.want("ab"[i%2:][:1], "v", fmt.Sprint("junk ", i), 10, true)
	}
	alive := func() {
		for _, link := range []string{"a", "b"} {
			l.content(link, "v", "junk", 0, l.room)
		}
	}
	for range 4 {
		l.pass(time.Hour, 0)
		alive()
	}
	l.disk = 50
	for i := range 5 {
		if !l.add("c", "w", fmt.Sprint("long ", i), 20, int64(80-20*i)) {
			t.Error("no room for file", i)
		}
	}
	if len(l.gone) != 5 || l.disk != 0 || !l.gone["ajunk 0"] || !l.gone["bjunk 1"] {
		t.Errorf("%d had to make way: %v, %d free", len(l.gone), l.gone, l.disk)
	}
	if gone, ok := l.content("d", "x", "other", 15, l.room); !ok || len(gone) != 2 {
		t.Errorf("a record without files: %v, %v had to make way", ok, gone)
	}
	// It makes no way for others behind the same address, and what came just now stays.
	l = newLedger(t, 4000, 100)
	for i := range 50 {
		l.want("a", "v", fmt.Sprint("junk ", i), 10, true)
	}
	l.disk = 5
	l.want("b", "w", "1", 10, false)
	l.pass(unusedLeast, 0)
	l.want("b", "v", "1", 10, false)
	if l.want("b", "w", "1", 10, true); len(l.gone) != 1 {
		t.Error(l.gone)
	}
	// A record keeps its own however long it waits.
	l = newLedger(t, 1000, 100)
	for i := range 4 {
		l.want("a", "v", fmt.Sprint("long ", i), 20, true)
	}
	l.disk = 19
	for range 20 {
		l.pass(10*time.Minute, 0)
		l.want("a", "v", "long 4", 20, false)
	}
	l.want("b", "w", "1", 10, true)
	if len(l.gone) != 0 {
		t.Error(l.gone)
	}
	l.want("b", "w", "2", 20, true)
	if len(l.gone) != 1 || !l.gone["along 0"] {
		t.Error(l.gone)
	}
}

// Many people send records with several files at the same moment, and there is no room for all of them at once. Some
// close the page half-way, and strangers at two addresses fill all that a link may have. Everybody else gets
// through, soon where nobody disturbs and otherwise once those files make way.
func TestACrowdNeverBlocksItself(t *testing.T) {
	type person struct {
		name, link, network string
		files               []int64
		next                time.Time
	}
	// run gives how long the last one needed.
	run := func(seed uint64, tells, disturbed bool) time.Duration {
		r := rand.New(rand.NewPCG(seed, 1))
		l := newLedger(t, 2000, 60)
		began, most, used := l.time, l.disk/2+2*l.record, int64(0)
		crowd := make([]*person, 60)
		for i := range crowd {
			p := &person{name: strconv.Itoa(i) + " ", link: "ab"[r.IntN(2):][:1], network: strconv.Itoa(r.IntN(1 + int(seed%4)))}
			for range 1 + r.IntN(4) {
				p.files = append(p.files, 1+r.Int64N(15))
			}
			crowd[i] = p
		}
		has := map[string]bool{}
		for n := 0; len(crowd) > 0; n++ {
			if l.pass(time.Second, 0); l.time.Sub(began) > 24*time.Hour {
				break
			}
			if disturbed && n == 100 {
				for i := range 600 {
					l.add("a", []string{"stranger", "friend"}[i%2], fmt.Sprint("junk ", n, i), 1, 0)
				}
			}
			p := crowd[r.IntN(len(crowd))]
			if l.time.Before(p.next) {
				continue
			}
			file, rest := -1, int64(0)
			for i, size := range p.files {
				if name := p.name + strconv.Itoa(i); has[name] && !l.gone[p.link+name] {
					continue
				}
				if file < 0 {
					file = i
				} else {
					rest += size
				}
			}
			if file >= 0 {
				if !tells {
					rest = 0
				}
				name := p.name + strconv.Itoa(file)
				if has[name] = l.add(p.link, p.network, name, p.files[file], rest); !has[name] {
					p.next = l.time.Add(time.Minute)
				}
				delete(l.gone, p.link+name)
				if l.lie > most {
					t.Fatalf("%d bytes lie on the disk", l.lie)
				}
				if !disturbed || !has[name] || r.IntN(8) > 0 {
					continue
				}
			} else {
				for i, size := range p.files {
					l.used(p.link, p.name+strconv.Itoa(i))
					used += size
				}
			}
			crowd = slices.DeleteFunc(crowd, func(one *person) bool { return one == p })
		}
		if !disturbed && len(crowd) == 0 && (len(l.all) != 0 || len(l.links) != 0 || len(l.records) != 0 || l.lie != 0 || l.disk != 2000-used) {
			t.Errorf("%+v, %d free", l.unused, l.disk)
		}
		return l.time.Sub(began)
	}
	var slowest [3]time.Duration
	for seed := range uint64(300) {
		for i, how := range [][2]bool{{true, false}, {true, true}, {false, false}} {
			slowest[i] = max(slowest[i], run(seed, how[0], how[1]))
		}
	}
	t.Log(slowest)
	// After the first two hours some of those who still send have to wait for the files of one another once more.
	if slowest[0] > time.Hour || slowest[1] > 2*unusedRest+time.Hour {
		t.Error("the last one got through after", slowest[:2])
	}
	if slowest[2] < unusedRest {
		t.Error("the crowd is too small to show anything")
	}
}

// Behind one address a slow line is shared by people who send much more than there is room for at once, for hours.
// Nobody loses a file to somebody else while still sending, though some take longer than files without a record stay.
func TestACrowdOnASlowLine(t *testing.T) {
	type person struct {
		left   []int64 // what each file still has to send
		now    unusedFile
		took   bool
		file   int // the one on its way, or -1
		next   time.Time
		leaves int // closes the page when so many files are here
	}
	const people, files, size = 60, 10, 3000
	const all = people * files * size
	// run gives how long the last one needed, and how much was sent more than once.
	run := func(seed uint64, speed, disk int64, leavers, marks bool) (took time.Duration, twice int64) {
		r := rand.New(rand.NewPCG(seed, 2))
		l := newLedger(t, disk, 100_000)
		began := l.time
		crowd := make([]*person, people)
		for i := range crowd {
			p := &person{file: -1, left: make([]int64, files), leaves: files + 1, next: l.time.Add(time.Duration(r.IntN(600)) * time.Second)}
			for f := range p.left {
				p.left[f] = size
			}
			if leavers && r.IntN(4) == 0 {
				p.leaves = r.IntN(files)
			}
			crowd[i] = p
		}
		const step = 10
		for l.time.Sub(began) < 48*time.Hour {
			l.pass(step*time.Second, 0)
			var busy []*person
			for i, p := range crowd {
				if p == nil {
					continue
				}
				name := func(f int) string {
					if marks {
						return fmt.Sprint(i, " ", f)
					}
					return fmt.Sprint(i, "-", f)
				}
				if p.file < 0 && !l.time.Before(p.next) {
					rest, here := int64(0), 0
					for f := range p.left {
						if l.gone["a"+name(f)] {
							delete(l.gone, "a"+name(f))
							p.left[f], twice = size, twice+size
						}
						if p.left[f] == 0 {
							here++
						} else if p.file < 0 {
							p.file = f
						} else {
							rest += size
						}
					}
					switch {
					case here >= p.leaves:
						crowd[i] = nil
						continue
					case p.file < 0:
						for f := range p.left {
							l.used("a", name(f))
						}
						crowd[i], took = nil, l.time.Sub(began)
						continue
					}
					var ok bool
					if p.now, p.took, ok = l.begin("a", "v", name(p.file), size, rest); !ok {
						p.file, p.next = -1, l.time.Add(time.Duration(60+r.IntN(240))*time.Second)
					}
				}
				if p.file >= 0 {
					busy = append(busy, p)
				}
			}
			if len(busy) == 0 && !slices.ContainsFunc(crowd, func(p *person) bool { return p != nil }) {
				return took, twice
			}
			for _, p := range busy {
				if p.left[p.file] -= speed * step / int64(len(busy)); p.left[p.file] <= 0 {
					l.end(p.now, p.took, true)
					l.disk -= size
					p.left[p.file], p.file, p.next = 0, -1, l.time
				}
			}
		}
		return 48 * time.Hour, twice
	}
	for _, how := range []struct{ speed, disk int64 }{{125, 8_000_000}, {60, 4_000_000}} {
		for _, leavers := range []bool{false, true} {
			least := time.Duration(people*files*size/how.speed) * time.Second
			for seed := range uint64(4) {
				took, twice := run(seed, how.speed, how.disk, leavers, true)
				if took > least*3/2 || twice > all/5 {
					t.Errorf("%+v, leavers %v, seed %d: %v instead of %v, and %d MB twice", how, leavers, seed, took, least, twice/1000)
				}
			}
		}
		if took, twice := run(1, how.speed, how.disk, false, false); twice < all {
			t.Errorf("%+v: without a mark of its record each file lasted as long: %v, and %d MB twice", how, took, twice/1000)
		}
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
	for i, want := range []int{25_000, 25_000, 0} {
		if n := fill("a", strconv.Itoa(i)); n != want {
			t.Error(n, "from network", i)
		}
	}
	for i, want := range []int{25_000, 0} {
		if n := fill("b"+strconv.Itoa(i), "0"); n != want {
			t.Error(n, "from one network by another link,", i)
		}
	}
	l.want("c", "2", "1", 1, true)
}

func TestUnusedFilesWhenTheClockIsPutBack(t *testing.T) {
	l := newLedger(t, 1600, 20)
	l.pass(30*24*time.Hour, 0)
	l.want("a", "v", "1", 200, true)
	l.pass(-30*24*time.Hour, 0)
	l.want("a", "v", "2", 1, false)
	l.pass(25*time.Hour, 200)
	l.want("a", "v", "2", 200, true)
	if len(l.gone) != 0 {
		t.Error(l.gone)
	}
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
	u := newLedger(t, 200, 100)
	file := func(sha string) unusedFile { return unusedFile{link: "a", network: "v", sha: sha, size: 50} }
	take := func(sha string, wantTook, wantOK bool) {
		t.Helper()
		if took, ok, _ := u.take(file(sha), 0, u.room); took != wantTook || ok != wantOK {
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
