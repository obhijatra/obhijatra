// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestStream(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		g, screen := r.guest("Karim"), r.screen()
		phone, wall := g.listen(-1), screen.listen(-1)
		if first := phone.next(); !first.All || first.Session.Name != "Training" || first.Me == nil || first.Counts != nil {
			t.Errorf("%s", pack(first))
		}
		if first := wall.next(); !first.All || first.Counts == nil || first.Me != nil {
			t.Errorf("%s", pack(first))
		}
		// What a host does is there at once.
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		phone.until("the poll", func(s State) bool { return s.of(poll) != nil && s.of(poll).State == "live" })
		wall.until("the poll", func(s State) bool { return s.of(poll) != nil && s.Session.Focus == poll })
		r.do(Control{Do: "notice", Text: "Tea at four", Minutes: 5})
		phone.until("the notice", func(s State) bool { return s.Notice.Text == "Tea at four" && s.Notice.Until > 0 })
		// Answers are there within a second.
		g.send("answer", poll, Value{Step: 3})
		c.Add(time.Second)
		wall.until("the answer", func(s State) bool { return s.of(poll).Totals.People == 1 })
		// The time of the notice runs out by itself.
		c.Add(6 * time.Minute)
		r.later(0)
		phone.until("no notice", func(s State) bool { return s.Notice.Text == "" })
		r.do(Control{Do: "close", Interaction: poll})
		phone.until("the poll is gone", func(s State) bool { return s.of(poll) == nil })

		// A page that comes back gets what it has missed, and nothing else.
		at := phone.have.Rev
		phone.stop()
		second := r.live(Draft{Kind: Rating, Title: "And now?"})
		back := g.listen(at)
		if missed := back.next(); missed.All || len(missed.Interactions) != 1 || missed.of(second) == nil || missed.Notice != nil {
			t.Errorf("%s", pack(missed))
		}
		status, b := g.call("GET", fmt.Sprintf("/changes?after=%d", at), nil)
		if status != http.StatusOK || len(b) == 0 {
			t.Errorf("%d %s", status, b)
		}
		if status, b := g.call("GET", fmt.Sprintf("/changes?after=%d", back.have.Rev), nil); status != http.StatusNoContent {
			t.Errorf("%d %s", status, b)
		}
		// So does one that comes back to a server that has started again, which does not know what it missed.
		c.Add(time.Minute)
		r.serve()
		if all := g.listen(back.have.Rev).next(); !all.All || all.of(second) == nil {
			t.Errorf("%s", pack(all))
		}
		// When the answers are cleared, the page learns that its own is gone.
		g.send("answer", second, Value{Step: 3})
		phone = g.listen(-1)
		phone.next()
		phone.until("the answer", func(s State) bool { return len(*s.Me.Answers) == 2 })
		r.must(r.svc.Clear(background, r.may, r.session, second, ""))
		phone.until("the answer is cleared", func(s State) bool { return len(*s.Me.Answers) == 1 })
		// The end of a session does not end the stream, deleting it does.
		r.do(Control{Do: "end"})
		phone.until("the end", func(s State) bool { return s.Session.State == "ended" })
		r.must(r.svc.Delete(background, r.may, r.session, ""))
		for open := true; open; {
			select {
			case _, open = <-phone.news:
			case <-time.After(testkit.Allowed(5 * time.Second)):
				t.Fatal("the stream goes on")
			}
		}
		if status, _ := g.call("GET", "/state", nil); status != http.StatusUnauthorized && status != http.StatusNotFound {
			t.Error(status)
		}
	})
}

// TestHere counts who has the page open.
func TestHere(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	wall := r.screen().listen(-1)
	streams := []*listener{}
	for range 3 {
		streams = append(streams, r.guest("").listen(-1))
	}
	r.later(time.Second)
	wall.until("three are here", func(s State) bool { return s.Counts != nil && s.Counts.Here == 3 && s.Counts.Joined == 3 })
	streams[0].stop()
	// The server sees that the connection has ended a moment later.
	for range 100 {
		r.later(3 * time.Second)
		if r.host().Counts.Here == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	wall.until("two are here", func(s State) bool { return s.Counts.Here == 2 && s.Counts.Joined == 3 })
	g := r.guest("") // without a stream
	g.call("GET", "/changes?after=0", nil)
	r.later(time.Second)
	wall.until("three are here again", func(s State) bool { return s.Counts.Here == 3 })
	r.later(hereFor*time.Millisecond + time.Second)
	wall.until("one has not asked for a while", func(s State) bool { return s.Counts.Here == 2 })
}

// TestPagesHaveWhatTheServerHas does many things in no order and compares what pages have put together from
// the news with what the server says when it is asked for everything. Some pages listen all the time, some
// lose the connection now and then, some ask every few seconds.
func TestPagesHaveWhatTheServerHas(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		const seed = 26
		dice := rand.New(rand.NewPCG(seed, 12)) //nolint:gosec // a test that does the same every time
		r := newRoomWith(t, s, c, Settings{Blocked: []string{"rat"}, MinShown: 2})
		os := optionsOf("A", "B", "C")
		os[1].Correct = true
		part := id.Random()
		all := []string{
			r.live(Draft{Kind: Choice, Title: "1", Content: Content{Options: os, Other: true}}), r.live(Draft{Kind: Words, Title: "2"}), r.live(Draft{Kind: Rating, Title: "3"}),
			r.live(Draft{Kind: Questions, Title: "4", Content: Content{Asking: true, Voting: true, Moderated: true}}), r.live(Draft{Kind: Ideas, Title: "5", Content: Content{Reactions: true, Entries: 50}}),
			r.live(Draft{Kind: Quiz, Title: "6", Content: Content{Board: "each", Speed: true, Parts: []Part{{ID: part, Title: "?", Seconds: 5, Content: Content{Options: os}}, {Title: "??", Content: Content{Options: optionsWith(os)}}}}}),
		}
		type page struct {
			*guest
			l     *listener // or none, for one that asks
			have  State
			items []string
		}
		pages := []*page{{guest: r.guest("Ruma")}, {guest: r.guest("Jahid")}, {guest: r.guest("")}, {guest: r.screen()}, {guest: r.screen()}}
		poll := func(p *page) {
			if status, b := p.call("GET", fmt.Sprintf("/changes?after=%d", cmp.Or(p.have.Rev, -1)), nil); status == http.StatusOK {
				var news State
				r.must(unpack(b, &news))
				p.have = merged(p.have, news)
			}
		}
		for i, p := range pages {
			if i%2 == 0 {
				p.l = p.listen(-1)
			}
		}
		do := []string{"lock", "unlock", "close", "start", "show", "hide", "reveal", "conceal", "focus", "ask", "stop", "answer", "board", "notice"}
		steps := 300
		if testing.Short() {
			steps = 50
		}
		for range steps {
			c.Add(time.Duration(dice.IntN(2500)) * time.Millisecond)
			i := all[dice.IntN(len(all))]
			p := pages[dice.IntN(3)]
			switch dice.IntN(9) {
			case 0, 1:
				_ = r.svc.Do(background, r.may, r.session, Control{Do: do[dice.IntN(len(do))], Interaction: i, N: 1 + dice.IntN(2), Text: "Tea", Minutes: int64(dice.IntN(2))}, "")
			case 2:
				p.send("answer", all[0], Value{Options: []string{os[dice.IntN(3)].ID}})
			case 3:
				p.send("answer", all[1], Value{Words: []string{[]string{"water", "rat", "road"}[dice.IntN(3)]}})
				p.send("answer", all[2], Value{Step: 1 + dice.IntN(5)})
			case 4:
				p.quizzed(all[5], part, 0, os[dice.IntN(3)].ID)
			case 5:
				item := id.Random()
				if p.send("item", all[3+dice.IntN(2)], say{"item": item, "text": []string{"Why?", "A rat!"}[dice.IntN(2)], "named": true}) == "taken" {
					p.items = append(p.items, item)
				}
			case 6:
				if q := pages[dice.IntN(3)]; len(q.items) > 0 {
					item := q.items[dice.IntN(len(q.items))]
					_ = r.items([]string{"show", "dismiss", "answered", "highlight", "lower", "delete", "unname"}[dice.IntN(7)], item)
					p.send([]string{"vote", "react"}[dice.IntN(2)], item, say{})
				}
			case 7:
				p.send("name", "", say{"name": fmt.Sprint("N", dice.IntN(3))})
			case 8:
				if q := pages[dice.IntN(len(pages))]; q.l == nil {
					poll(q)
				} else if dice.IntN(3) == 0 {
					q.l.stop()
					have := q.l.have
					q.l = q.listen(cmp.Or(have.Rev, -1))
					q.l.have = have
				}
			}
		}
		r.later(2 * time.Second)
		for i, p := range pages {
			want := p.state()
			want.Time, want.All = 0, false
			same := func(have State) bool {
				have.Time, have.All = 0, false
				return tidyState(have) == tidyState(want)
			}
			if p.l == nil {
				poll(p)
				if !same(p.have) {
					t.Errorf("page %d has\n%s\nthe server\n%s", i, tidyState(p.have), tidyState(want))
				}
				continue
			}
			p.l.until(fmt.Sprintf("page %d has what the server has: %s", i, tidyState(want)), same)
		}
		if t.Failed() {
			t.Logf("seed %d", seed)
		}
	})
}

func optionsWith(os []Option) []Option {
	out := optionsOf("X", "Y")
	out[0].Correct = os[1].Correct
	return out
}

// tidyState is a state for comparing. What the participant has sent themselves is not sent back to the page,
// so that is left out.
func tidyState(s State) string {
	s.Rev, s.Time, s.All, s.Gone = 0, 0, false, nil
	s.Interactions = slices.Clone(s.Interactions)
	slices.SortFunc(s.Interactions, func(a, b Interaction) int { return cmp.Compare(a.Position, b.Position) })
	if s.Notice != nil && s.Notice.Text == "" {
		s.Notice = &Notice{}
	}
	if s.Me != nil {
		s.Me = &Me{Quiz: s.Me.Quiz}
	}
	return string(pack(s))
}
