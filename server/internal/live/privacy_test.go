// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// one finds an item by its text in what hosts see.
func (r *room) one(interaction, text string) Item {
	r.t.Helper()
	for _, state := range []string{"", "state=dismissed"} {
		for _, m := range r.hostList(interaction, state).Items {
			if m.Text == text {
				return m
			}
		}
	}
	r.t.Fatalf("%q is not there", text)
	return Item{}
}

// TestNamesBesideEntries: a name stands only where its owner wants it, and only as a host has seen it.
func TestNamesBesideEntries(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Names: "needed"})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Moderated: true, Replies: "all"}})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 5}})
		karim := r.guest("Karim")
		// Also where a name is needed for joining, an entry without it has none, not even for hosts.
		secret := id.Random()
		if got := karim.send("item", questions, say{"item": secret, "text": "Why so late?", "named": false}); got != "taken" {
			t.Fatal(got)
		}
		open := karim.write(questions, "When is lunch?")
		waits := karim.write(questions, "Who pays?")
		idea := karim.write(ideas, "More trees")
		if got := r.one(questions, "Why so late?"); got.Name != "" {
			t.Errorf("%+v", got)
		}
		r.fails(r.items("unname", secret), "live_step")
		r.must(r.items("show", open, secret))

		if got := karim.send("name", "", say{"name": "The boss is a thief"}); got != "taken" {
			t.Fatal(got)
		}
		r.later(time.Second)
		for text, want := range map[string]string{"When is lunch?": "Karim", "Who pays?": "The boss is a thief", "Why so late?": ""} {
			if got := r.one(questions, text); got.Name != want {
				t.Errorf("%s: the name is %q, want %q", text, got.Name, want)
			}
		}
		if got := r.one(ideas, "More trees"); got.Name != "The boss is a thief" {
			t.Errorf("where hosts do not look first: %+v", got)
		}
		for _, m := range *karim.state().Me.Items {
			if want := r.one(m.Interaction, m.Text).Name; m.Name != want {
				t.Errorf("the page of its author says %q beside %q, others see %q", m.Name, m.Text, want)
			}
		}
		r.must(r.items("show", waits))

		// Taking it away is about the person, and about one item at a time.
		_, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{open, idea}, Do: "unname"}, "")
		r.fails(err, "ids: invalid")
		r.must(r.items("unname", open))
		for _, text := range []string{"When is lunch?", "Who pays?"} {
			if got := r.one(questions, text); got.Name != "" {
				t.Errorf("%+v", got)
			}
		}
		if got := *karim.state().Me.Name; got != "" {
			t.Errorf("%q", got)
		}
		// A new name does not go back to what lost the old one.
		if got := karim.send("name", "", say{"name": "Karim"}); got != "taken" {
			t.Fatal(got)
		}
		r.later(time.Second)
		if got := r.one(questions, "When is lunch?"); got.Name != "" {
			t.Errorf("%+v", got)
		}
		if got := fmt.Sprint(r.table("entries")); strings.Contains(got, "thief") {
			t.Error(got)
		}
	})
}

// TestNamesAreDeleted: a host who turns names off deletes those that are there, and after the end nobody gives
// another.
func TestNamesAreDeleted(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 5, ShowNames: true}})
		karim := r.guest("Karim")
		karim.write(ideas, "More trees")
		phone := karim.listen(-1)
		phone.until("the name", func(s State) bool { return s.Me != nil && *s.Me.Name == "Karim" })
		in, err := settingsOf(r)
		r.must(err)
		in.Names = "off"
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		phone.until("no name", func(s State) bool { return *s.Me.Name == "" && len(*s.Me.Items) == 1 && (*s.Me.Items)[0].Name == "" })
		check := func() {
			t.Helper()
			seen := string(pack(r.host())) + string(pack(r.hostList(ideas, ""))) + string(pack(karim.state()))
			for _, what := range Exports {
				seen += fmt.Sprint(r.table(what))
			}
			r.read(func(tx *store.Tx) error {
				ps, err := tx.LivePeople(r.session)
				ms, err2 := tx.LiveItemsOf(ps[0].ID)
				seen += fmt.Sprintf("%+v %+v", ps, ms)
				return cmp.Or(err, err2)
			})
			if strings.Contains(seen, "Karim") {
				t.Errorf("the name is still there: %s", seen)
			}
		}
		check()
		// They stay away when names are allowed again.
		in.Names = "optional"
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		r.serve()
		check()

		e := karim.event("name", "", say{"name": "Karima"})
		if got := outcome(karim.post(e)[0]); got != "taken" {
			t.Error(got)
		}
		r.do(Control{Do: "end"})
		c.Add(29 * time.Second)
		if got := karim.send("name", "", say{"name": "Karim 2"}); got != "taken" {
			t.Errorf("29 seconds after the end: %s", got)
		}
		c.Add(2 * time.Second)
		if got := karim.send("name", "", say{"name": "Karim 3"}); got != "late" {
			t.Errorf("31 seconds after the end: %s", got)
		}
		if got := *karim.state().Me.Name; got != "Karim 2" {
			t.Errorf("%q", got)
		}
	})
}

// TestTextsTellNothingTogether: the texts of a survey are in another order for each question, and it is not
// that of the participants.
func TestTextsTellNothingTogether(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		part := []string{id.Random(), id.Random()}
		survey := r.live(Draft{Kind: Survey, Title: "Today", Content: Content{Parts: []Part{{ID: part[0], Kind: Text, Title: "Good?"}, {ID: part[1], Kind: Text, Title: "Bad?"}}}})
		const n = 12
		for i := range n {
			g := r.guest("")
			if got := g.send("answer", survey, Value{Parts: map[string]Value{part[0]: {Text: fmt.Sprintf("%02d", i)}, part[1]: {Text: fmt.Sprintf("%02d", i)}}}); got != "taken" {
				t.Fatal(got)
			}
		}
		r.later(time.Second)
		var stored []string
		r.read(func(tx *store.Tx) error {
			as, err := tx.LiveAnswers(survey, "")
			vs, err2 := values(as)
			for _, v := range vs {
				stored = append(stored, v.Parts[part[0]].Text)
			}
			return cmp.Or(err, err2)
		})
		one, two := texted(r.hostList(survey, "part="+part[0])), texted(r.hostList(survey, "part="+part[1]))
		// By chance two of these would be equal once in 479 million times.
		if len(one) != n || len(two) != n || slices.Equal(one, two) || slices.Equal(one, stored) || slices.Equal(two, stored) {
			t.Errorf("%v\n%v\n%v", one, two, stored)
		}
		if again := texted(r.hostList(survey, "part="+part[0])); !slices.Equal(one, again) {
			t.Errorf("the order changes: %v", again)
		}
	})
}

// TestOnlyWhatAHostHasRead: a text that changes between looking and showing it does not go up.
func TestOnlyWhatAHostHasRead(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Moderated: true, Replies: "all"}})
		karim, sima := r.guest("Karim"), r.guest("Sima")
		one, two := karim.write(questions, "When is lunch?"), sima.write(questions, "Who pays?")
		read := r.versions(one, two)
		if got := r.one(questions, "When is lunch?").Version; got != read[0] {
			t.Errorf("the list says %q, not %q", got, read[0])
		}
		if got := karim.send("edit", one, say{"text": "The boss is a thief"}); got != "taken" {
			t.Fatal(got)
		}
		for _, do := range []string{"show", "answered"} {
			changed, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{one, two}, Seen: read, Do: do}, "")
			if err != nil || !slices.Equal(changed, []string{one}) {
				t.Errorf("%s: %v %v", do, changed, err)
			}
		}
		r.later(time.Second)
		if got := texted(sima.list(questions, "")); !slices.Equal(got, []string{"Who pays?"}) {
			t.Errorf("%v", got)
		}
		// So does another name.
		read = r.versions(one)
		if got := karim.send("name", "", say{"name": "Thief"}); got != "taken" {
			t.Fatal(got)
		}
		if changed, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{one}, Seen: read, Do: "show"}, ""); err != nil || len(changed) != 1 {
			t.Errorf("%v %v", changed, err)
		}
		if changed, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{one}, Do: "show"}, ""); err != nil || len(changed) != 1 {
			t.Errorf("without a word about what was read: %v %v", changed, err)
		}
		_, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{one, two}, Seen: read, Do: "show"}, "")
		r.fails(err, "seen: invalid")
		r.must(r.items("show", one))
		// Replies are looked at in the same way.
		reply := id.Random()
		if got := sima.send("reply", one, say{"item": reply, "text": "At one", "named": true}); got != "taken" {
			t.Fatal(got)
		}
		seen := r.hostList(questions, "state=waiting").Items[0].Replies[0]
		if seen.Version != r.versions(reply)[0] || seen.Name != "Sima" {
			t.Errorf("%+v", seen)
		}
		if got := sima.send("edit", reply, say{"text": "Never"}); got != "taken" {
			t.Fatal(got)
		}
		if changed, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{reply}, Seen: []string{seen.Version}, Do: "show"}, ""); err != nil || len(changed) != 1 {
			t.Errorf("%v %v", changed, err)
		}
		// Its author sees what became of it, wherever it stands.
		r.must(r.items("dismiss", reply))
		if got := *sima.state().Me.Replies; len(got) != 1 || got[0].ID != reply || got[0].To != one || got[0].Text != "Never" || got[0].State != "dismissed" || got[0].Interaction != questions {
			t.Errorf("%+v", got)
		}
		if got := *karim.state().Me.Items; len(got) != 1 || len(got[0].Replies) != 0 || len(*karim.state().Me.Replies) != 0 {
			t.Errorf("%+v", got)
		}

		// With a question its replies go, and none can be answered to any more.
		if got := karim.send("withdraw", one, say{}); got != "taken" {
			t.Fatal(got)
		}
		r.must(r.items("delete", two))
		r.later(time.Second)
		if h := r.host().of(questions).Totals; h.Waiting != 0 || h.Items != 0 || h.Dismissed != 0 {
			t.Errorf("%+v", h)
		}
		if got := *sima.state().Me.Replies; len(got) != 0 {
			t.Errorf("%+v", got)
		}
		r.read(func(tx *store.Tx) error {
			var n int
			err := tx.Row(`SELECT COUNT(*) FROM live_items WHERE text <> '' OR name <> ''`, nil, &n)
			if n != 0 {
				t.Errorf("%d removed texts or names are still there", n)
			}
			return err
		})
	})
}

// TestScreensGoDark: a day after the end a screen shows nothing any more, also one that is on.
func TestScreensGoDark(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	r.svc.quiet = 10 * time.Millisecond
	screen := r.screen()
	wall := screen.listen(-1)
	wall.next()
	r.do(Control{Do: "end"})
	wall.until("the end", func(s State) bool { return s.Session.State == "ended" })
	c.Add(23 * time.Hour)
	time.Sleep(50 * time.Millisecond)
	if status, b := screen.call("GET", "/state", nil); status != http.StatusOK {
		t.Errorf("%d %s", status, b)
	}
	c.Add(2 * time.Hour)
	for open := true; open; {
		select {
		case _, open = <-wall.news:
		case <-time.After(testkit.Allowed(5 * time.Second)):
			t.Fatal("the screen is still on")
		}
	}
	if status, b := screen.call("GET", "/state", nil); status != http.StatusUnauthorized {
		t.Errorf("%d %s", status, b)
	}
}

// TestSolutionsAreNotForAnswers: once the right answer can be seen, an answer comes too late.
func TestSolutionsAreNotForAnswers(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		os := optionsOf("20 seconds", "5 seconds")
		os[0].Correct = true
		poll := r.live(Draft{Kind: Choice, Title: "How long?", Content: Content{Options: os}})
		g, late := r.guest(""), r.guest("")
		g.send("answer", poll, Value{Options: []string{os[1].ID}})
		r.do(Control{Do: "lock", Interaction: poll})
		c.Add(10 * time.Second)
		r.do(Control{Do: "reveal", Interaction: poll})
		for _, who := range []*guest{g, late} {
			if got := who.send("answer", poll, Value{Options: []string{os[0].ID}}); got != "late" {
				t.Errorf("after the solution was shown: %s", got)
			}
		}
		r.do(Control{Do: "conceal", Interaction: poll})
		if got := late.send("answer", poll, Value{Options: []string{os[0].ID}}); got != "late" {
			t.Errorf("after it was hidden again: %s", got)
		}
		if got := r.host().of(poll).Totals; got.People != 1 || got.Votes[os[0].ID] != 0 {
			t.Errorf("%+v", got)
		}
	})
}
