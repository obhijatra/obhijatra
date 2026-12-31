// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// quizOf adds a quiz with questions of two options each, of which the first is right, and starts it.
func (r *room) quizOf(questions int) (quiz string, parts []Part) {
	r.t.Helper()
	for n := range questions {
		parts = append(parts, Part{ID: id.Random(), Title: fmt.Sprint("Question ", n+1), Content: Content{Options: solved("Yes", "No")}})
	}
	return r.live(Draft{Kind: Quiz, Title: "Quiz", Content: Content{Parts: parts}}), parts
}

// inUse archives the project of the session, or takes it back into use.
func (r *room) inUse(yes bool) {
	r.t.Helper()
	status := "archived"
	if yes {
		status = "active"
	}
	r.write(func(t *store.Tx) error {
		_, err := t.Exec(`UPDATE projects SET status = ? WHERE id = ?`, status, r.project)
		return err
	})
}

// TestNoNameNoNumber: whoever leaves their name out of a text is not found in the file through the number beside
// another text of theirs, also when the name has been taken away since.
func TestNoNameNoNumber(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		for _, way := range []string{"a host", "the session", "oneself"} {
			r := newRoom(t, s, c)
			q := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true}})
			karim, always := r.guest("Karim"), r.guest("")
			karim.write(q, "When is lunch?")
			karim.send("item", q, say{"item": id.Random(), "text": "The food is bad", "named": false})
			always.write(q, "Where is the well?")
			always.write(q, "How deep is it?")
			switch way {
			case "a host":
				r.must(r.items("unname", r.one(q, "When is lunch?").ID))
			case "the session":
				in, err := settingsOf(r)
				r.must(err)
				in.Names = "off"
				r.must(r.svc.Change(background, r.may, r.session, in, ""))
			case "oneself":
				if got := karim.send("name", "", say{"name": ""}); got != "taken" {
					t.Fatal(got)
				}
			}
			r.later(time.Second)
			number := map[string]string{}
			for _, row := range r.table("entries")[1:] {
				number[row[5]] = row[6]
			}
			if len(number) != 4 || number["The food is bad"] != "" {
				t.Errorf("%s took the name away: %v", way, number)
			}
			if number["Where is the well?"] == "" || number["Where is the well?"] != number["How deep is it?"] {
				t.Errorf("two texts of somebody who never had a name: %v", number)
			}
		}
	})
}

// TestNamesOfTheTableOfTheBest: after the switch to "without names", nothing in the files leads from the points beside
// which a host has read a name to what the same person says afterwards.
func TestNamesOfTheTableOfTheBest(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		quiz, parts := r.quizOf(1)
		trust := r.live(Draft{Kind: Rating, Title: "Do you trust us?", Content: Content{Steps: 5}})
		karim, always := r.guest("Karim"), r.guest("")
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		karim.quizzed(quiz, parts[0].ID, 1000, parts[0].Content.Options[0].ID)
		always.quizzed(quiz, parts[0].ID, 2000, parts[0].Content.Options[1].ID)
		r.do(Control{Do: "close", Interaction: quiz})
		r.later(3 * time.Second)
		if file := r.table("quiz"); file[1][4] != "Karim" || file[1][3] == "" || file[2][3] == "" {
			t.Fatal(file)
		}
		in, err := settingsOf(r)
		r.must(err)
		in.Names = "off"
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		karim.send("answer", trust, Value{Step: 2})
		always.send("answer", trust, Value{Step: 4})
		// Played without names, so nobody may learn whose answers these are from those in the first quiz.
		second, more := r.quizOf(2)
		for n, p := range more {
			r.do(Control{Do: "ask", Interaction: second, N: n + 1})
			if n == 1 {
				karim.quizzed(second, p.ID, 1000, p.Content.Options[1].ID)
			}
			always.quizzed(second, p.ID, 2000, p.Content.Options[0].ID)
			r.do(Control{Do: "stop", Interaction: second})
			r.do(Control{Do: "answer", Interaction: second})
		}
		r.later(3 * time.Second)

		if file := r.table("quiz"); len(file) != 5 || file[1][3] != "" || file[2][3] == "" {
			t.Error("the number of somebody who had a name:", file)
		}
		var got []string
		for _, row := range r.table("answers")[1:] {
			got = append(got, fmt.Sprintf("%t %q", row[0] != "", row[2:]))
		}
		slices.Sort(got)
		if want := []string{`false ["" "" "" "No"]`, `false ["Yes" "" "" ""]`, `true ["" "2" "" ""]`, `true ["No" "4" "Yes" "Yes"]`}; !slices.Equal(got, want) {
			t.Errorf("answers: %q, want %q", got, want)
		}
		got = nil
		for _, row := range r.table("people")[1:] {
			got = append(got, row[2])
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"1", "4"}) {
			t.Errorf("answers of each: %q", got)
		}
	})
}

// TestTiesStandElsewhereInEachQuiz: those who share a place stand there in an order that says nothing about them in the
// next quiz, and that does not change from one look to the next.
func TestTiesStandElsewhereInEachQuiz(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		var guests []*guest
		for range 12 {
			guests = append(guests, r.guest(""))
		}
		var orders [][]string
		for range 2 {
			quiz, parts := r.quizOf(1)
			r.do(Control{Do: "ask", Interaction: quiz, N: 1})
			for _, g := range guests {
				g.quizzed(quiz, parts[0].ID, 1000, parts[0].Content.Options[1].ID)
			}
			r.do(Control{Do: "close", Interaction: quiz})
			r.later(3 * time.Second)
			for range 2 {
				var order []string
				r.read(func(t *store.Tx) error {
					all, err := t.LiveStandings(quiz, []string{parts[0].ID})
					for _, s := range all {
						order = append(order, s.Person)
					}
					return err
				})
				orders = append(orders, order)
			}
		}
		if len(orders[0]) != 12 || !slices.Equal(orders[0], orders[1]) || !slices.Equal(orders[2], orders[3]) {
			t.Error("the order changes by itself:", orders)
		}
		if slices.Equal(orders[0], orders[2]) {
			t.Error("everybody stands where they stood in the quiz before")
		}
	})
}

// TestHostsHearOfNewWords: a host's page learns that somebody has written something for which it has a list.
func TestHostsHearOfNewWords(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		text, tick := Part{ID: id.Random(), Kind: Text, Title: "Why?"}, Part{ID: id.Random(), Kind: Rating, Title: "How?"}
		survey := r.live(Draft{Kind: Survey, Title: "Survey", Content: Content{Parts: []Part{text, tick}}})
		choice := r.live(Draft{Kind: Choice, Title: "Which?", Content: Content{Options: optionsOf("Tap", "Well"), Other: true}})
		g := r.guest("")
		var was [2]int64
		for _, words := range []string{"Because", "Because of the road"} { // the number of people stays the same
			g.send("answer", survey, Value{Parts: map[string]Value{text.ID: {Text: words}}})
			g.send("answer", choice, Value{Other: words})
			r.later(2 * time.Second)
			h := r.host()
			now := [2]int64{h.of(survey).Totals.Parts[text.ID].Changed, h.of(choice).Totals.Changed}
			if now[0] <= was[0] || now[1] <= was[1] {
				t.Errorf("after %q: %v, before %v", words, now, was)
			}
			was = now
			if got := h.of(survey).Totals.Parts[tick.ID].Changed; got != 0 {
				t.Errorf("a part without a list: %d", got)
			}
		}
		for name, state := range map[string]State{"a participant": g.state(), "the wall": r.screen().state()} {
			if got := state.of(choice).Totals; got == nil || got.Other != 1 || got.Changed != 0 { // nobody else sees the words
				t.Errorf("%s: %s", name, pack(got))
			}
		}
	})
}

// TestAnswersThatWaitToBeSaved: with a busy disk, a host who shows the answer waits for those that came in time.
func TestAnswersThatWaitToBeSaved(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		quiz, parts := r.quizOf(1)
		gs := make([]*guest, 150) // more than are saved together
		for i := range gs {
			gs[i] = r.guest("")
		}
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		r.do(Control{Do: "stop", Interaction: quiz})
		h, release, err := r.svc.hub(background, r.session)
		r.must(err)
		defer release()

		busy, free := make(chan struct{}), make(chan struct{})
		var all sync.WaitGroup
		all.Go(func() {
			_ = s.DB.Write(background, func(*store.Tx) error { close(busy); <-free; return nil })
		})
		<-busy
		for _, g := range gs {
			e := g.event("answer", quiz, Value{Options: []string{parts[0].Content.Options[0].ID}})
			e.Part = parts[0].ID
			person := h.tokens[r.svc.kept(r.session, g.token)]
			all.Go(func() {
				if got, err := h.send(background, &job{person: person, events: []Event{e}}); err != nil || outcome(got[0]) != "taken" {
					t.Errorf("%v %v", got, err)
				}
			})
		}
		shown := make(chan error, 1)
		go func() {
			shown <- r.svc.Do(background, r.may, r.session, Control{Do: "answer", Interaction: quiz}, "")
		}()
		time.Sleep(lateAnswer*time.Millisecond + 300*time.Millisecond) // longer than a host waits for the slowest phone
		close(free)
		all.Wait()
		r.must(<-shown)
		r.later(2 * time.Second)
		if got := r.host().of(quiz); got.Step.Phase != "answer" || got.Totals.People != int64(len(gs)) {
			t.Errorf("%s %s", pack(got.Step), pack(got.Totals))
		}
	})
}

// TestClosedQuizOnTheScreenAgain: the points of a quiz that was closed in the middle of a question stay.
func TestClosedQuizOnTheScreenAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		quiz, parts := r.quizOf(2)
		g := r.guest("Karim")
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		if got := g.quizzed(quiz, parts[0].ID, 1000, parts[0].Content.Options[0].ID); got != "taken" {
			t.Fatal(got)
		}
		r.do(Control{Do: "close", Interaction: quiz})
		r.later(3 * time.Second)
		file := r.table("quiz")
		points := (*g.state().Me.Quiz)[quiz].Points
		if points == 0 || len(file) != 2 {
			t.Fatalf("%d points, %v", points, file)
		}
		r.do(Control{Do: "focus", Interaction: quiz})
		r.later(3 * time.Second)
		if got := g.state(); (*got.Me.Quiz)[quiz].Points != points || got.of(quiz).Step.Phase != "final" {
			t.Errorf("%d points before, now %s, %s", points, pack(got.Me.Quiz), pack(got.of(quiz).Step))
		}
		if now := r.table("quiz"); !slices.Equal(now[1], file[1]) {
			t.Errorf("%v before, now %v", file, now)
		}
	})
}

// TestANameTakenAwayStaysAway: a page that sends the event with the name again does not bring it back.
func TestANameTakenAwayStaysAway(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 5, ShowNames: true}})
		g := r.guest("Karim")
		e := g.event("name", "", say{"name": "Rude word"})
		if got := outcome(g.post(e)[0]); got != "taken" {
			t.Fatal(got)
		}
		r.must(r.items("unname", g.write(ideas, "More trees")))
		if got := outcome(g.post(e)[0]); got != "same" { // its receipt was lost
			t.Error(got)
		}
		if got := *g.state().Me.Name; got != "" {
			t.Errorf("%q is back", got)
		}
		g.write(ideas, "More wells")
		r.later(time.Second)
		if got := r.one(ideas, "More wells").Name; got != "" {
			t.Errorf("%q stands beside the next idea", got)
		}
	})
}

// TestShowAllWithoutTheOneTakenBack: a host shows all that wait, and somebody has taken theirs back a moment ago.
func TestShowAllWithoutTheOneTakenBack(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		q := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Moderated: true}})
		a, b := r.guest(""), r.guest("")
		stays, gone, last := a.write(q, "Where is it?"), b.write(q, "Never mind"), a.write(q, "When is it?")
		seen := r.versions(stays, gone, last)
		b.send("withdraw", gone, say{})
		changed, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{stays, gone, last}, Seen: seen, Do: "show"}, "")
		r.must(err)
		if !slices.Equal(changed, []string{gone}) {
			t.Errorf("%v", changed)
		}
		r.later(time.Second)
		if got := texted(a.list(q, "sort=new")); len(got) != 2 {
			t.Errorf("%v", got)
		}
		_, err = r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{gone}, Seen: seen[1:2], Do: "show"}, "")
		r.fails(err, "not found")
	})
}

// TestAFullSessionTakesNobodysPlaceWhoIsSending: who joined long ago and answers just now keeps their place, and a
// question counts once against the pause between questions, however often it is saved.
func TestAFullSessionTakesNobodysPlaceWhoIsSending(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		r.svc.Most = 2
		q := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true}})
		poll := r.live(Draft{Kind: Rating, Title: "How?"})
		idle, busy := r.guest(""), r.guest("")
		busy.send("answer", poll, Value{Step: 2})
		h, release, err := r.svc.hub(background, r.session)
		r.must(err)
		defer release()
		person := func(g *guest) string { return h.tokens[r.svc.kept(r.session, g.token)] }
		c.Add(5 * time.Minute)

		task := func(g *guest, es ...Event) *job {
			return &job{person: person(g), events: es, at: s.Clock.Ms(), done: make(chan struct{})}
		}
		ask := func(text string) Event { return busy.event("item", q, say{"item": id.Random(), "text": text}) }
		come := &job{join: &joining{kept: "new"}, at: s.Clock.Ms(), done: make(chan struct{})}
		answers := task(idle, idle.event("answer", poll, Value{Step: 1}))
		h.save([]*job{come, answers})
		if answers.err != nil || outcome(answers.results[0]) != "taken" || come.err == nil {
			t.Errorf("%v %+v, the newcomer %v", answers.err, answers.results, come.err)
		}

		// Somebody whose place is gone does not spoil what others send with them.
		lost := person(idle)
		r.write(func(t *store.Tx) error {
			if _, err := t.Exec(`DELETE FROM live_answers WHERE person_id = ?`, lost); err != nil {
				return err
			}
			return t.DeleteLivePerson(lost)
		})
		three, late := task(busy, ask("One?"), ask("Two?"), ask("Three?")), task(idle, idle.event("answer", poll, Value{Step: 3}))
		h.save([]*job{three, late})
		for n := range three.results {
			if got := outcome(three.results[n]); three.err != nil || got != "taken" {
				t.Errorf("question %d: %s %v", n+1, got, three.err)
			}
		}
		if late.err == nil {
			t.Errorf("%+v", late.results)
		}
	})
}

// TestPlannedEndInAQuiz: when the time of a session is over in the middle of a question, the result is there at
// once, and not only when the server tidies up.
func TestPlannedEndInAQuiz(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		quiz, parts := r.quizOf(2)
		g := r.guest("Karim")
		in, err := settingsOf(r)
		r.must(err)
		in.ClosesAt = s.Clock.Ms() + 10_000
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		if got := g.quizzed(quiz, parts[0].ID, 1000, parts[0].Content.Options[0].ID); got != "taken" {
			t.Fatal(got)
		}
		c.Add(11 * time.Second)
		if file := r.table("quiz"); len(file) != 2 || file[1][5] == "0" {
			t.Errorf("the file right after the end: %v", file)
		}
		r.later(3 * time.Second)
		if got := g.state(); got.Session.State != "ended" || got.of(quiz).Step.Phase != "final" || (*got.Me.Quiz)[quiz].Points == 0 {
			t.Errorf("%s %s %s", got.Session.State, pack(got.of(quiz).Step), pack(got.Me.Quiz))
		}
	})
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		// Nobody does anything: the session's own clock.
		r := newRoom(t, s, c)
		quiz, parts := r.quizOf(1)
		g := r.guest("Karim")
		in, err := settingsOf(r)
		r.must(err)
		in.ClosesAt = s.Clock.Ms() + 10_000
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		g.quizzed(quiz, parts[0].ID, 1000, parts[0].Content.Options[0].ID)
		h, release, err := r.svc.hub(background, r.session)
		r.must(err)
		defer release()
		c.Add(10 * time.Second)
		h.tick()
		r.read(func(t *store.Tx) error {
			l, err := t.LiveSession(r.session)
			if err == nil && l.State != "ended" {
				r.t.Errorf("%s", l.State)
			}
			return err
		})
	})
}

// TestAProjectThatComesBack: a session goes on when its project was archived by mistake and is taken back.
func TestAProjectThatComesBack(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Rating, Title: "How?"})
		g := r.guest("")
		status := func() int {
			code, _ := g.call("GET", "/state", nil)
			return code
		}
		r.inUse(false)
		r.later(projectLook*time.Millisecond + time.Second)
		if got := status(); got != http.StatusNotFound {
			t.Errorf("archived: %d", got)
		}
		if _, code := r.enter(entering{Key: id.Random()}); code != "not_found" {
			t.Errorf("joining an archived one: %q", code)
		}
		r.inUse(true)
		c.Add(projectLook*time.Millisecond + time.Second) // and nothing else looks at it
		if got := status(); got != http.StatusOK {
			t.Errorf("back: %d", got)
		}
		if got := g.send("answer", poll, Value{Step: 1}); got != "taken" {
			t.Errorf("an answer: %s", got)
		}
	})
}
