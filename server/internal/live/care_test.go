// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Slips of hosts that would cost somebody their work.

// TestEndsThatHavePassed: answers are kept for days that count from the end, so nobody can set it to a time that has
// passed. What is there already does no harm.
func TestEndsThatHavePassed(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		r.guest("Karim").send("answer", stars, Value{Step: 4})
		_, err := r.svc.Create(background, r.may, Settings{Name: "x", ClosesAt: s.Clock.Ms()}, "")
		r.fails(err, "closes_at: live_past")
		in, err := settingsOf(r)
		r.must(err)
		in.ClosesAt = s.Clock.Ms() - 365*24*3600_000
		r.fails(r.svc.Change(background, r.may, r.session, in, ""), "closes_at: live_past")
		in.ClosesAt = s.Clock.Ms() + 60_000
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		r.later(time.Hour)
		if _, err := r.svc.Clean(background); err != nil {
			t.Error(err)
		}
		if h := r.host(); h.Session.State != "ended" || h.of(stars).Totals.People != 1 {
			t.Errorf("%s", pack(h))
		}

		// The end is over now, and everything else can still be changed, also the code for the next time.
		other, err := r.svc.Create(background, r.may, Settings{Name: "Other", Code: "taken"}, "")
		r.must(err)
		in.Name, in.Code = "Water day", "taken"
		r.fails(r.svc.Change(background, r.may, r.session, in, ""), "code: live_code_taken")
		in.Code = "water-day"
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		if got, err := settingsOf(r); err != nil || got.Code != "water-day" || got.Name != "Water day" {
			t.Errorf("%v %+v", err, got)
		}
		r.do(Control{Do: "open"})
		if got := r.host().Session; got.Code != "water-day" || got.State != "open" || got.ClosesAt != 0 {
			t.Errorf("%s", pack(got))
		}
		r.fails(r.svc.Do(background, r.may, other.ID, Control{Do: "take_votes"}, ""), "not found")
	})
}

// TestStepsWhileSomebodyWrites: who shows the results or closes the questions does not get in the way of a host who
// changes the wording at the same time, and the wording does not take the step back.
func TestStepsWhileSomebodyWrites(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		stars := r.live(Draft{Kind: Rating, Title: "How was it?", Results: "hidden"})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true}})
		was := map[string]string{stars: r.host().of(stars).Revision, questions: r.host().of(questions).Revision}
		r.do(Control{Do: "show", Interaction: stars})
		r.do(Control{Do: "stop_questions", Interaction: questions})
		r.do(Control{Do: "stop_votes", Interaction: questions})
		r.do(Control{Do: "take_votes", Interaction: questions})
		for one, revision := range was {
			if got := r.host().of(one).Revision; got != revision {
				t.Errorf("another revision, though nobody has changed the wording of %s", one)
			}
		}
		r.must(r.svc.Edit(background, r.may, r.session, stars, Draft{Kind: Rating, Title: "How was the day?", Results: "hidden"}, ""))
		r.must(r.svc.Edit(background, r.may, r.session, questions, Draft{Kind: Questions, Title: "Ask us", Content: Content{Asking: true}}, ""))
		h := r.host()
		if got := h.of(stars); got.Title != "How was the day?" || got.Results != "shown" || got.Revision == was[stars] {
			t.Errorf("%s", pack(got))
		}
		if got := h.of(questions); got.Title != "Ask us" || got.Content.Asking || !got.Content.Voting {
			t.Errorf("%s", pack(got))
		}
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "stop_questions", Interaction: stars}, ""), "live_step")

		// Before it starts, all of it is wording.
		draft := r.add(Draft{Kind: Rating, Title: "And lunch?", Results: "shown"})
		r.must(r.svc.Edit(background, r.may, r.session, draft, Draft{Kind: Rating, Title: "And lunch?", Results: "hidden"}, ""))
		if got := r.host().of(draft); got.Results != "hidden" {
			t.Errorf("%s", pack(got))
		}
	})
}

// TestTextsAndIdeasAreLookedAtFirst: the switch holds back every text that has an owner, not only questions.
func TestTextsAndIdeasAreLookedAtFirst(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		for _, kind := range []string{Text, Ideas} {
			poll := r.live(Draft{Kind: kind, Title: "What is missing?", Content: Content{Moderated: true, ShowNames: true, Entries: 3, Reactions: true}})
			karim, other := r.guest("Karim"), r.guest("")
			mine := id.Random()
			if got := karim.post(karim.event("item", poll, say{"item": mine, "text": "A bench", "named": true}))[0]; got.Result != "taken" || got.State != "waiting" {
				t.Errorf("%+v", got)
			}
			r.later(time.Second)
			if got := other.list(poll, "").Items; len(got) != 0 {
				t.Errorf("%s: nobody has looked at %+v", kind, got)
			}
			if got := other.state().of(poll); !got.Content.Moderated || got.Totals.Items != 0 || got.Totals.Waiting != 0 {
				t.Errorf("%s", pack(got))
			}
			r.must(r.items("show", mine))
			karim.send("name", "", say{"name": "Anything at all"})
			r.later(time.Second)
			if got := other.list(poll, "").Items; len(got) != 1 || got[0].Name != "Karim" {
				t.Errorf("%s: %+v", kind, got)
			}
			if got := karim.post(karim.event("edit", mine, say{"text": "Two benches"}))[0]; got.State != "waiting" {
				t.Errorf("%+v", got)
			}
			r.later(time.Second)
			if got := other.list(poll, "").Items; len(got) != 0 {
				t.Errorf("%s: nobody has looked at %+v", kind, got)
			}
		}
		_, err := r.svc.Add(background, r.may, r.session, Draft{Kind: Survey, Title: "Today", Content: Content{Parts: []Part{{Kind: Text, Title: "What else?", Content: Content{Moderated: true}}}}}, "")
		r.fails(err, "content.parts.0.entries: not_available")
	})
}

// TestAllWordsOfACloud: a hundred words are shown, and the table has them all, also after single answers are deleted.
func TestAllWordsOfACloud(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{KeepDays: 1})
		words := r.live(Draft{Kind: Words, Title: "One word?", Content: Content{Entries: 10}})
		for n := range 24 { // two people for each word
			var mine []string
			for k := range 10 {
				mine = append(mine, fmt.Sprintf("word %d", n/2*10+k))
			}
			if got := r.guest("").send("answer", words, Value{Words: mine}); got != "taken" {
				t.Fatal(got)
			}
		}
		r.later(time.Second)
		for who, got := range map[string]*Interaction{"participants": r.guest("").state().of(words), "hosts": r.host().of(words)} {
			if len(got.Totals.Words) != 100 {
				t.Errorf("%s see %d words", who, len(got.Totals.Words))
			}
		}
		if got := len(r.table("polls")) - 1; got != 120 {
			t.Errorf("%d words in the table", got)
		}
		r.do(Control{Do: "end"})
		c.Add(25 * time.Hour)
		if n, err := r.svc.Clean(background); err != nil || n != 1 {
			t.Errorf("%d %v", n, err)
		}
		if got := len(r.table("polls")) - 1; got != 120 || len(r.host().of(words).Totals.Words) != 100 {
			t.Errorf("%d words in the table later", got)
		}
	})
}

// TestTextsOfAPerson: the table of participants counts what each has written, without giving away who wrote something
// without their name.
func TestTextsOfAPerson(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Replies: "all"}})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 5}})
		karim, nameless := r.guest("Karim"), r.guest("")
		asked := karim.write(questions, "Who pays?")
		karim.send("item", questions, say{"item": id.Random(), "text": "Who really pays?", "named": false})
		nameless.write(ideas, "A bench")
		nameless.write(ideas, "A tree")
		nameless.send("reply", asked, say{"item": id.Random(), "text": "We do", "named": false})
		rows := r.table("people")
		got := []string{}
		for _, row := range rows[1:] {
			got = append(got, fmt.Sprint(row[1:]))
		}
		slices.Sort(got)
		if fmt.Sprintf("%q", got) != `["[ 0 3]" "[Karim 0 1]"]` {
			t.Errorf("%q", rows)
		}
	})
}

// TestTopicsOfQuestions: people and hosts can look at the questions about one topic, each with the writer's topic or
// the one that a host has given it.
func TestTopicsOfQuestions(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		topics := []Label{{ID: id.Random(), Name: "Water"}, {ID: id.Random(), Name: "Road"}}
		ask := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Labels: topics, OwnLabels: true}})
		one, two := r.guest(""), r.guest("")
		if got := one.send("item", ask, say{"item": id.Random(), "text": "Who tests the wells?", "label": topics[0].ID}); got != "taken" {
			t.Error(got)
		}
		c.Add(time.Second)
		late := two.write(ask, "When does it rain?")
		r.later(time.Second)
		water := "sort=old&group=" + topics[0].ID
		if got := texted(two.list(ask, water)); !slices.Equal(got, []string{"Who tests the wells?"}) {
			t.Errorf("%q", got)
		}
		_, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{late}, Do: "label", To: topics[0].ID}, "")
		r.must(err)
		r.later(time.Second)
		both := []string{"Who tests the wells?", "When does it rain?"}
		if got, host := texted(two.list(ask, water)), texted(r.hostList(ask, water)); !slices.Equal(got, both) || !slices.Equal(host, both) {
			t.Errorf("%q, for hosts %q", got, host)
		}
		if got := texted(r.hostList(ask, "group="+topics[1].ID)); len(got) != 0 {
			t.Errorf("%q", got)
		}
		if status, body := two.call("GET", "/items/"+ask+"?group="+id.Random(), nil); status != 400 {
			t.Errorf("a topic that is not there: %d %s", status, body)
		}
	})
}

// TestHowResultsAreShown: the order and the kind of number that a host has chosen reach phones and the screen.
func TestHowResultsAreShown(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	poll := r.live(Draft{Kind: Choice, Title: "Which?", Content: Content{Order: "votes", Figures: "count", Options: []Option{{Text: "A"}, {Text: "B"}}}})
	for _, g := range []*guest{r.guest(""), r.screen()} {
		if got := g.state().of(poll).Content; got.Order != "votes" || got.Figures != "count" {
			t.Errorf("%+v", got)
		}
	}
	for field, bad := range map[string]Content{"order": {Order: "best"}, "figures": {Figures: "stars"}} {
		bad.Options = []Option{{Text: "A"}, {Text: "B"}}
		_, err := r.svc.Add(background, r.may, r.session, Draft{Kind: Choice, Title: "x", Content: bad}, "")
		r.fails(err, "content."+field+": choice")
	}
}
