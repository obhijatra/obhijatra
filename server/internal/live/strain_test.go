// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// solved makes options of which the first is right.
func solved(texts ...string) []Option {
	out := optionsOf(texts...)
	out[0].Correct = true
	return out
}

// TestNobodySpoilsTheAnswersOfOthers sends what no database takes at the same moment as good answers.
func TestNobodySpoilsTheAnswersOfOthers(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		bad, part := "a\x00b", id.Random()
		os := optionsOf("Tap", "Well")
		choice := r.live(Draft{Kind: Choice, Title: "Which?", Content: Content{Options: os, Other: true}})
		words := r.live(Draft{Kind: Words, Title: "One word?"})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 50, Reactions: true}})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true, Replies: "all", OwnLabels: true, Labels: []Label{{ID: id.Random(), Name: "Water"}}}})
		survey := r.live(Draft{Kind: Survey, Title: "Today", Content: Content{Parts: []Part{{ID: part, Kind: Text, Title: "What else?"}}}})
		quiz := r.live(Draft{Kind: Quiz, Title: "Quiz", Content: Content{Parts: []Part{{ID: part, Title: "Safe?", Content: Content{Options: solved("Yes", "No")}}}}})
		ranking := r.live(Draft{Kind: Ranking, Title: "What first?", Content: Content{Options: optionsOf("A", "B")}})
		writer := r.guest("")
		idea, asked := writer.write(ideas, "More trees"), writer.write(questions, "When is lunch?")
		vandal := r.guest("")
		own, ownReply := vandal.write(ideas, "Mine"), id.Random()
		vandal.send("reply", asked, say{"item": ownReply, "text": "At one"})
		var events []Event
		for _, x := range []struct {
			kind, target string
			value        any
		}{
			{"answer", choice, Value{Other: bad}}, {"answer", choice, Value{Options: []string{bad}}}, {"answer", words, Value{Words: []string{bad}}}, {"answer", ranking, Value{Order: []string{bad}}},
			{"answer", survey, Value{Parts: map[string]Value{part: {Text: bad}}}}, {"answer", survey, Value{Parts: map[string]Value{bad: {Text: "x"}}}}, {"answer", bad, Value{Step: 1}},
			{"item", ideas, say{"item": id.Random(), "text": bad}}, {"item", ideas, say{"item": bad, "text": "x"}}, {"item", questions, say{"item": id.Random(), "text": "x", "label": bad}},
			{"item", bad, say{"item": id.Random(), "text": "x"}}, {"edit", own, say{"text": bad}}, {"edit", bad, say{"text": "x"}}, {"withdraw", bad, say{}},
			{"reply", asked, say{"item": id.Random(), "text": bad}}, {"reply", asked, say{"item": bad, "text": "x"}}, {"reply", bad, say{"item": id.Random(), "text": "x"}}, {"edit", ownReply, say{"text": bad}},
			{"vote", bad, say{"vote": 1}}, {"react", idea, say{"reaction": bad}}, {"react", bad, say{"reaction": "heart"}}, {"name", "", say{"name": bad}}, {bad, "", say{}},
		} {
			events = append(events, vandal.event(x.kind, x.target, x.value))
		}
		e := vandal.event("answer", quiz, Value{Options: []string{os[0].ID}})
		e.Part = bad
		events = append(events, e)
		e = vandal.event("answer", choice, Value{Options: []string{os[0].ID}})
		e.ID = bad
		events = append(events, e)

		var all sync.WaitGroup
		const crowd = 5
		for range crowd {
			g := r.guest("")
			all.Go(func() {
				for range 3 {
					if got := g.send("answer", choice, Value{Options: []string{os[1].ID}}); got != "taken" {
						t.Errorf("a good answer: %s", got)
					}
				}
			})
		}
		for from := 0; from < len(events); from += 5 {
			some := events[from:min(from+5, len(events))]
			all.Go(func() {
				for i, got := range vandal.post(some...) {
					if got.Result != "refused" {
						t.Errorf("%+v: %+v", some[i], got)
					}
				}
			})
		}
		all.Go(func() {
			if _, code := r.enter(entering{Key: id.Random(), Name: bad}); code != "name_refused" {
				t.Errorf("joining with it: %q", code)
			}
		})
		all.Wait()
		r.later(time.Second)
		if got := r.host().of(choice).Totals; got.People != crowd || got.Votes[os[1].ID] != crowd {
			t.Errorf("%+v", got)
		}
		for _, path := range []string{"/live/v1/find/a%00b", "/live/v1/s/a%00b/state", "/live/v1/pictures/a%00b"} {
			if status, b := r.call("GET", path, nil, http.Header{"Authorization": {"Live " + vandal.token}}); status != http.StatusNotFound && status != http.StatusUnauthorized {
				t.Errorf("%s: %d %s", path, status, b)
			}
		}
		if status, b := r.call("POST", "/live/v1/s/"+r.session+"/join", say{"key": bad}, nil); status != http.StatusBadRequest {
			t.Errorf("%d %s", status, b)
		}
	})
}

// TestAFaultInOneSessionIsNotTheEnd: a mistake in the program ends one request, not the program, and nobody waits
// for ever.
func TestAFaultInOneSessionIsNotTheEnd(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoomWith(t, s, c, Settings{Passcode: "open sesame"})
	if _, code := r.enter(entering{Key: id.Random(), Passcode: "open sesame"}); code != "" {
		t.Fatal(code)
	}
	keys := s.Keys
	s.Keys = nil // so that comparing a passcode fails badly
	if _, code := r.enter(entering{Key: id.Random(), Passcode: "open sesame"}); code != "internal" {
		t.Errorf("%q", code)
	}
	s.Keys = keys
	if _, code := r.enter(entering{Key: id.Random(), Passcode: "open sesame"}); code != "" {
		t.Errorf("afterwards: %q", code)
	}
}

// TestPlacesOfThoseWhoOnlyJoined: somebody who opens a session many times cannot keep others out for long.
func TestPlacesOfThoseWhoOnlyJoined(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		r.svc.Most = 4
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		answered := r.guest("Karim")
		answered.send("answer", poll, Value{Step: 3})
		listens := r.guest("Sima")
		phone := listens.listen(-1)
		phone.next()
		empty := []*guest{r.guest(""), r.guest("")}
		if _, code := r.enter(entering{Key: id.Random()}); code != "session_full" {
			t.Errorf("at once: %q", code)
		}
		c.Add(61 * time.Second)
		for range 2 {
			if _, code := r.enter(entering{Key: id.Random()}); code != "" {
				t.Errorf("a minute later: %q", code)
			}
		}
		if _, code := r.enter(entering{Key: id.Random()}); code != "session_full" {
			t.Errorf("with everybody there: %q", code)
		}
		for i, g := range []*guest{answered, listens} {
			if status, b := g.call("GET", "/state", nil); status != http.StatusOK {
				t.Errorf("%d: %d %s", i, status, b)
			}
		}
		for _, g := range empty {
			if status, b := g.call("GET", "/state", nil); codeOf(b) != "join_again" {
				t.Errorf("%d %s", status, b)
			}
		}
		r.later(time.Second)
		if got := r.host().Counts; got.Joined != 4 {
			t.Errorf("%+v", got)
		}
		// After a new start nobody is back yet, so nobody loses the place.
		r.serve()
		if _, code := r.enter(entering{Key: id.Random()}); code != "session_full" {
			t.Errorf("after the server has started again: %q", code)
		}
	})
}

// TestRemovedEntriesCount: writing and taking back again and again comes to an end.
func TestRemovedEntriesCount(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 1}})
	g := r.guest("")
	n := 0
	for ; n < 2*maxRemoved; n++ {
		c.Add(time.Second)
		item := id.Random()
		if got := g.send("item", ideas, say{"item": item, "text": "Trees"}); got != "taken" {
			if got != "too_many" {
				t.Error(got)
			}
			break
		}
		if got := g.send("withdraw", item, say{}); got != "taken" {
			t.Fatal(got)
		}
	}
	if n != maxRemoved+1 {
		t.Errorf("%d entries were taken back", n)
	}
	r.serve()
	if got := g.send("item", ideas, say{"item": id.Random(), "text": "Trees"}); got != "too_many" {
		t.Errorf("after the server has started again: %s", got)
	}
	if got := r.guest("").write(ideas, "Others can go on"); got == "" {
		t.Error("nobody else can write")
	}
}

// TestClockSetBack: the clock of a server can be corrected while a session runs, also by a lot.
func TestClockSetBack(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		texts := r.live(Draft{Kind: Text, Title: "Why?"})
		g, other := r.guest(""), r.guest("")
		g.send("answer", poll, Value{Step: 3})
		g.write(texts, "Because")
		r.later(time.Second)
		before, list := g.state(), g.list(texts, "")

		c.Add(-24 * time.Hour)
		for range 30 {
			if got := other.send("answer", poll, Value{Step: 4}); got != "taken" {
				t.Fatalf("the limits count the time that was taken back: %s", got)
			}
		}
		r.serve()
		if status, b := g.call("GET", fmt.Sprintf("/changes?after=%d", before.Rev), nil); status != http.StatusOK {
			t.Errorf("a page that knew more than the server now does: %d %s", status, b)
		} else {
			var news State
			if r.must(unpack(b, &news)); !news.All || news.of(poll).Totals.People != 2 {
				t.Errorf("%s", b)
			}
		}
		other.write(texts, "Why not")
		r.later(time.Second)
		if got := g.list(texts, fmt.Sprintf("after=%d", list.Changed)); len(got.Items) != 2 {
			t.Errorf("%+v", got)
		}
	})
}

// TestListsThatOpen: a page that has asked for a list too early asks again as soon as there is something to read.
func TestListsThatOpen(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{MinShown: 3})
		part := id.Random()
		texts := r.live(Draft{Kind: Text, Title: "Why?"})
		survey := r.live(Draft{Kind: Survey, Title: "Today", Content: Content{Parts: []Part{{ID: part, Kind: Text, Title: "What else?"}}}})
		var crowd []*guest
		for range 3 {
			g := r.guest("")
			crowd = append(crowd, g)
			g.write(texts, "Because")
			g.send("answer", survey, Value{Parts: map[string]Value{part: {Text: "Fine"}}})
		}
		r.later(time.Second)
		g := crowd[0]
		news := func() int64 {
			i := g.state().of(texts)
			if i == nil || i.Totals == nil {
				return 0
			}
			return i.Totals.Changed
		}
		read := func(when string, want int) {
			t.Helper()
			have := g.list(texts, "")
			if len(have.Items) != want {
				t.Errorf("%s: %d texts, want %d", when, len(have.Items), want)
			}
			if at := news(); want > 0 && at != have.Changed {
				t.Errorf("%s: the state says %d, the list %d", when, at, have.Changed)
			}
		}
		read("at first", 3)
		at := news()
		r.do(Control{Do: "hide", Interaction: texts})
		read("while it is hidden", 0)
		r.do(Control{Do: "show", Interaction: texts})
		if news() <= at {
			t.Error("a page cannot know that the list is back")
		}
		read("after it was shown again", 3)
		at = news()
		r.do(Control{Do: "close", Interaction: texts})
		r.do(Control{Do: "focus", Interaction: texts})
		if news() <= at {
			t.Error("a page cannot know that the list of a poll that was closed is back")
		}
		// The first answers are there before anybody may read them.
		in, err := settingsOf(r)
		r.must(err)
		for _, few := range []int64{5, 2} {
			in.MinShown = few
			r.must(r.svc.Change(background, r.may, r.session, in, ""))
			got, state := g.list(survey, "part="+part), g.state().of(survey).Totals
			if len(got.Items) != map[int64]int{5: 0, 2: 3}[few] || few == 2 && state.Parts[part].Changed != got.Changed {
				t.Errorf("%d are needed: %+v %s", few, got, pack(state))
			}
		}
	})
}

// TestClearedAnswersStayAway: a page that did not hear that its answer arrived sends it again, perhaps after a
// host has cleared everything.
func TestClearedAnswersStayAway(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		os, part := solved("20 seconds", "5 seconds"), id.Random()
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		quiz := r.live(Draft{Kind: Quiz, Title: "Quiz", Content: Content{Parts: []Part{{ID: part, Title: "How long?", Content: Content{Options: os}}}}})
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		g := r.guest("")
		answer, question := g.event("answer", poll, Value{Step: 3}), g.event("answer", quiz, Value{Options: []string{os[0].ID}})
		question.Part = part
		for _, got := range g.post(answer, question) {
			if got.Result != "taken" {
				t.Errorf("%+v", got)
			}
		}
		for _, i := range []string{poll, quiz} {
			r.must(r.svc.Clear(background, r.may, r.session, i, ""))
		}
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		for _, got := range g.post(answer, question) {
			if got.Result != "same" {
				t.Errorf("%+v", got)
			}
		}
		r.later(time.Second)
		if h := r.host(); h.of(poll).Totals.People != 0 || h.of(quiz).Totals.Parts[part].People != 0 {
			t.Errorf("%s", pack(h))
		}
		if got := *g.state().Me.Answers; len(got) != 0 {
			t.Errorf("%+v", got)
		}
		if got := g.send("answer", poll, Value{Step: 4}); got != "taken" {
			t.Error(got)
		}
		if got := g.quizzed(quiz, part, 100, os[0].ID); got != "taken" {
			t.Error(got)
		}
		c.Add(time.Minute)
		r.do(Control{Do: "answer", Interaction: quiz})
		if mine := (*g.state().Me.Quiz)[quiz]; mine.Points != 1000 || mine.Of != 1 {
			t.Errorf("%+v", mine)
		}
		// Nothing of it stands in the way of other wording.
		r.must(r.svc.Clear(background, r.may, r.session, quiz, ""))
		r.must(r.svc.Edit(background, r.may, r.session, quiz, Draft{Kind: Quiz, Title: "Quiz", Content: Content{Parts: []Part{{Title: "Another?", Content: Content{Options: os}}}}}, ""))
	})
}

// TestWhatTheDatabaseKnowsBetter: when the answer of the database is lost, what it has saved is taken as saved.
func TestWhatTheDatabaseKnowsBetter(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		in := entering{Key: id.Random(), Name: "Karim"}
		// As if somebody had come in, and the program had not heard that it was saved.
		person := id.Random()
		r.write(func(tx *store.Tx) error {
			_, err := tx.CreateLivePerson(store.LivePerson{ID: person, Session: r.session, Token: r.svc.kept(r.session, r.svc.token(r.session, in.Key)), Name: "Karim"})
			return err
		})
		g, code := r.enter(in)
		if code != "" {
			t.Fatal(code)
		}
		if got := g.send("answer", poll, Value{Step: 3}); got != "taken" {
			t.Error(got)
		}
		r.read(func(tx *store.Tx) error {
			_, err := tx.LiveAnswerOf(poll, "", person)
			return err
		})
		e := g.event("name", "", say{"name": "Karima"})
		r.write(func(tx *store.Tx) error {
			_, err := tx.NameLivePerson(store.LivePerson{ID: person, Name: "Karima", Seq: e.Seq, Event: e.ID})
			return err
		})
		if got := g.post(e)[0]; got.Result != "same" {
			t.Errorf("%+v", got)
		}
		if got := *g.state().Me.Name; got != "Karima" {
			t.Errorf("%q", got)
		}
	})
}

// TestOnePageOneStream: a page that is back has one connection, although the server has not noticed that the old
// one is dead.
func TestOnePageOneStream(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	g := r.guest("")
	gone := make(chan net.Conn, 10)
	srv := httptest.NewUnstartedServer(r.svc.Handler())
	srv.Config.ConnContext = WithConnection
	srv.Config.ConnState = func(c net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			gone <- c
		}
	}
	srv.Start()
	defer srv.Close()
	listen := func(page string) *http.Response {
		t.Helper()
		q, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/live/v1/s/"+r.session+"/updates?after=-1&page="+page, nil)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("Authorization", "Live "+g.token)
		res, err := (&http.Client{Transport: &http.Transport{}}).Do(q)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatal(res, err)
		}
		return res
	}
	ended := func(res *http.Response, wait time.Duration) bool {
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				if _, err := res.Body.Read(make([]byte, 1000)); err != nil {
					return
				}
			}
		}()
		select {
		case <-done:
			return true
		case <-time.After(wait):
			return false
		}
	}
	page, tab := id.Random(), id.Random()
	first, second := listen(page), listen(tab)
	defer second.Body.Close()
	defer first.Body.Close()
	back := listen(page)
	defer back.Body.Close()
	if !ended(first, testkit.Allowed(5*time.Second)) {
		t.Fatal("the page has two streams")
	}
	select {
	case <-gone:
	case <-time.After(testkit.Allowed(5 * time.Second)):
		t.Error("the old connection still counts")
	}
	if ended(second, 50*time.Millisecond) || ended(back, 50*time.Millisecond) {
		t.Error("another tab or the new stream has ended")
	}
	h, release, err := r.svc.hub(background, r.session)
	r.must(err)
	defer release()
	h.pub.Lock()
	defer h.pub.Unlock()
	if len(h.lines) != 2 {
		t.Errorf("%d streams are known", len(h.lines))
	}
}

// TestMistypedYears: a time in a hundred years is refused, and one that lets a timer run over does no harm.
func TestMistypedYears(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	far := s.Clock.Ms() + 100*365*24*3600_000
	_, err := r.svc.Create(background, r.may, Settings{Name: "x", ClosesAt: far}, "")
	r.fails(err, "closes_at: live_far")
	_, err = r.svc.Create(background, r.may, Settings{Name: "x", OpensAt: far}, "")
	r.fails(err, "opens_at: live_far")
	in, err := settingsOf(r)
	r.must(err)
	in.ClosesAt = s.Clock.Ms() + 9*365*24*3600_000
	r.must(r.svc.Change(background, r.may, r.session, in, ""))
	h, release, err := r.svc.hub(background, r.session)
	r.must(err)
	defer release()
	h.mu.Lock()
	h.session.ClosesAt = 1 << 62 // from a database that somebody has changed
	h.timerAt = 0
	h.arm(s.Clock.Ms())
	if h.timerAt != s.Clock.Ms()+maxWait {
		t.Errorf("the timer waits until %d", h.timerAt)
	}
	h.mu.Unlock()
	r.must(r.svc.Delete(background, r.may, r.session, ""))
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timer.Stop() {
		t.Error("the timer of a session that was deleted goes on")
	}
}

// TestForgettingLooksAgain: a session that was opened again since it was found stays.
func TestForgettingLooksAgain(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoomWith(t, s, c, Settings{KeepDays: 1})
	poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
	r.guest("").send("answer", poll, Value{Step: 3})
	r.fails(r.svc.forget(background, r.session), "live_step")
	r.do(Control{Do: "end"})
	r.fails(r.svc.forget(background, r.session), "live_step")
	if got := r.host(); got.Session.ClearedAt != 0 || got.of(poll).Totals.People != 1 {
		t.Errorf("%s", pack(got))
	}
	c.Add(25 * time.Hour)
	r.must(r.svc.forget(background, r.session))
	r.fails(r.svc.forget(background, r.session), "live_step")
}

// TestAnswersOnTheirWay: a question of a quiz takes what was sent before it stopped, however it stopped.
func TestAnswersOnTheirWay(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		for _, stop := range []Control{{Do: "stop"}, {Do: "lock"}, {Do: "close"}, {Do: "end"}} {
			r := newRoom(t, s, c)
			os := solved("20 seconds", "5 seconds")
			part := []string{id.Random(), id.Random()}
			quiz := r.live(Draft{Kind: Quiz, Title: "Clean hands", Content: Content{Parts: []Part{
				{ID: part[0], Title: "How long?", Seconds: 20, Content: Content{Options: os}}, {ID: part[1], Title: "Again?", Seconds: 20, Content: Content{Options: solved("Yes", "No")}},
			}}})
			early, onTime, late := r.guest("Karim"), r.guest("Sima"), r.guest("Late")
			r.do(Control{Do: "ask", Interaction: quiz, N: 1})
			if got := early.quizzed(quiz, part[0], 100, os[0].ID); got != "taken" {
				t.Error(got)
			}
			c.Add(5 * time.Second)
			stop.Interaction = quiz
			r.do(stop)
			c.Add(1900 * time.Millisecond)
			if got := onTime.quizzed(quiz, part[0], 4900, os[0].ID); got != "taken" {
				t.Errorf("%s: 1.9 seconds later: %s", stop.Do, got)
			}
			c.Add(200 * time.Millisecond)
			if got := late.quizzed(quiz, part[0], 4900, os[0].ID); got != "late" {
				t.Errorf("%s: 2.1 seconds later: %s", stop.Do, got)
			}
			r.later(time.Second)
			if got := r.host().of(quiz).Totals.Parts[part[0]]; got.People != 2 {
				t.Errorf("%s: %+v", stop.Do, got)
			}
			// Whatever became of the quiz, the file has all answers.
			n := 0
			for _, row := range r.table("answers")[1:] {
				if slices.Contains(row, "20 seconds") {
					n++
				}
			}
			if n != 2 {
				t.Errorf("%s: %d answers are in the file", stop.Do, n)
			}
			if stop.Do != "end" {
				continue
			}
			// Nobody can go on after the end, so everything that was answered counts.
			if q := r.host().of(quiz); q.Step.Phase != "final" || len(q.Totals.Board) != 2 {
				t.Errorf("%s", pack(q))
			}
			if mine := (*onTime.state().Me.Quiz)[quiz]; mine.Points != 1000 || mine.Of != 2 {
				t.Errorf("%+v", mine)
			}
			r.do(Control{Do: "open"})
			r.do(Control{Do: "unlock", Interaction: quiz})
			r.do(Control{Do: "ask", Interaction: quiz, N: 2})
			if got := late.quizzed(quiz, part[0], 100, os[0].ID); got != "late" {
				t.Errorf("an answer to the question before: %s", got)
			}
		}
	})
}

// TestTheNextStepWaits: whoever goes on at once with the next question does not cut off what is on its way.
func TestTheNextStepWaits(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	os := solved("20 seconds", "5 seconds")
	part := []string{id.Random(), id.Random()}
	quiz := r.live(Draft{Kind: Quiz, Title: "Clean hands", Content: Content{Parts: []Part{
		{ID: part[0], Title: "How long?", Seconds: 20, Content: Content{Options: os}}, {ID: part[1], Title: "Again?", Seconds: 20, Content: Content{Options: solved("Yes", "No")}},
	}}})
	g := r.guest("")
	for n, do := range []string{"ask", "final"} {
		r.do(Control{Do: "ask", Interaction: quiz, N: n + 1})
		if n == 0 {
			r.do(Control{Do: "stop", Interaction: quiz})
		} else {
			c.Add(20 * time.Second)
		}
		start := time.Now()
		if n == 0 {
			done := make(chan error)
			go func() { done <- r.svc.collect(background, r.session, quiz) }()
			time.Sleep(20 * time.Millisecond)
			if got := g.quizzed(quiz, part[0], 100, os[0].ID); got != "taken" {
				t.Errorf("before %q: %s", do, got)
			}
			r.must(<-done)
		} else {
			r.do(Control{Do: do, Interaction: quiz})
		}
		if took := time.Since(start); took < lateAnswer*time.Millisecond {
			t.Errorf("%q waits for %v", do, took)
		}
		if n == 0 {
			c.Add(3 * time.Second)
		}
	}
}

// TestNoNewRightAnswers: once people have answered, no new option can make all of them wrong.
func TestNoNewRightAnswers(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	os := solved("20 seconds", "5 seconds")
	d := Draft{Kind: Choice, Title: "How long?", Content: Content{Options: os}}
	poll := r.live(d)
	g := r.guest("")
	g.send("answer", poll, Value{Options: []string{os[0].ID}})
	more := optionsOf("A minute")
	d.Content.Options = append(slices.Clone(os), more...)
	r.must(r.svc.Edit(background, r.may, r.session, poll, d, ""))
	d.Content.Options = append(d.Content.Options, Option{ID: id.Random(), Text: "An hour", Correct: true})
	r.fails(r.svc.Edit(background, r.may, r.session, poll, d, ""), "live_has_answers")
}

// TestALostAnswerOfTheDatabase: a change that was saved although the database could not say so is there for
// everybody as soon as it answers again.
func TestALostAnswerOfTheDatabase(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 1}})
		g := r.guest("Karim")
		phone := g.listen(-1)
		phone.next()
		h, release, err := r.svc.hub(background, r.session)
		r.must(err)
		defer release()
		person := h.tokens[r.svc.kept(r.session, g.token)]
		r.write(func(tx *store.Tx) error {
			i, err := tx.LiveInteraction(r.session, poll)
			if err != nil {
				return err
			}
			i.Title = "How good was it?"
			if err := tx.PutLiveInteraction(i); err != nil {
				return err
			}
			if _, err := tx.PutLiveAnswer(store.LiveAnswer{Interaction: poll, Person: person, Value: []byte(`{"step":4}`), Seq: 1, Event: id.Random()}); err != nil {
				return err
			}
			if _, err := tx.CreateLiveItem(store.LiveItem{ID: id.Random(), Interaction: ideas, Person: person, Text: "Trees", State: "shown", At: 1, ShownAt: 1}); err != nil {
				return err
			}
			_, err = tx.CreateLivePerson(store.LivePerson{ID: id.Random(), Session: r.session, Token: r.svc.kept(r.session, r.svc.token(r.session, person)), Name: "Sima"})
			return err
		})
		h.mu.Lock()
		h.unsure = true
		h.look(background)
		if h.count[ideas] != 1 || h.made[ideas] != 1 || h.unsure || len(h.names) != 2 {
			t.Errorf("%+v %+v %v", h.count, h.made, h.names)
		}
		h.mu.Unlock()
		phone.until("everything that was saved", func(s State) bool {
			i := s.of(poll)
			return i.Title == "How good was it?" && i.Totals.People == 1 && s.of(ideas).Totals.Items == 1 && len(*s.Me.Answers) == 1 && len(*s.Me.Items) == 1
		})
		if _, code := r.enter(entering{Key: person}); code != "" {
			t.Error(code)
		}

		// The same for a session that was deleted.
		r.write(func(tx *store.Tx) error { return tx.DeleteLiveSession(r.session) })
		h.mu.Lock()
		h.unsure = true
		h.look(background)
		h.mu.Unlock()
		for open := true; open; {
			select {
			case _, open = <-phone.news:
			case <-time.After(testkit.Allowed(5 * time.Second)):
				t.Fatal("the stream goes on")
			}
		}
	})
}
