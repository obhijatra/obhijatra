// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestFigures: what a session was, in numbers. They are the same after single answers were deleted.
func TestFigures(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas", Content: Content{Reactions: true}})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true, Replies: "all"}})
		karim, rahima, jahid := r.guest("Karim"), r.guest("Rahima"), r.guest("")
		r.guest("") // only looks on
		karim.send("answer", stars, Value{Step: 4})
		rahima.send("answer", stars, Value{Step: 2})
		rahima.send("clear", stars, nil)
		idea := karim.write(ideas, "A second well")
		question := karim.write(questions, "Who pays?")
		gone := karim.write(questions, "Never mind")
		karim.send("withdraw", gone, struct{}{})
		rahima.send("vote", question, map[string]int{"vote": 1})
		rahima.send("react", idea, map[string]string{"reaction": "heart"})
		jahid.send("vote", question, map[string]int{"vote": 1})
		jahid.send("vote", question, map[string]int{"vote": 0})
		want := store.LiveFigures{Joined: 4, Active: 2, Answers: 1, Entries: 1, Questions: 1, Votes: 1, Reactions: 1}
		if got, err := r.svc.Figures(background, r.session); err != nil || got != want {
			t.Errorf("%v\n got %+v\nwant %+v", err, got, want)
		}
		r.do(Control{Do: "end"})
		r.later(91 * 24 * time.Hour)
		if _, err := r.svc.Clean(background); err != nil {
			t.Error(err)
		}
		if r.host().Session.ClearedAt == 0 {
			t.Error("nothing was deleted")
		}
		if got, err := r.svc.Figures(background, r.session); err != nil || got != want {
			t.Errorf("after deleting: %v\n got %+v\nwant %+v", err, got, want)
		}
	})
}

// TestAPollThatStays: starting the next one closes the others, except those that are to stay open.
func TestAPollThatStays(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		feedback := r.live(Draft{Kind: Survey, Title: "Before you go", Content: Content{Stays: true, Parts: []Part{{Kind: Rating, Title: "How was it?"}}}})
		words := r.live(Draft{Kind: Words, Title: "One word"})
		next := r.add(Draft{Kind: Rating, Title: "Next"})
		r.do(Control{Do: "start", Interaction: next, Alone: true})
		h := r.host()
		if a, b, c := h.of(feedback).State, h.of(words).State, h.of(next).State; a != "live" || b != "closed" || c != "live" || h.Session.Focus != next {
			t.Errorf("%s, %s, %s", a, b, c)
		}
		for kind, content := range map[string]Content{
			Questions: {Stays: true},
			Survey:    {Parts: []Part{{Kind: Rating, Title: "?", Content: Content{Stays: true}}}},
		} {
			if _, err := r.svc.Add(background, r.may, r.session, Draft{Kind: kind, Title: "?", Content: content}, ""); err == nil {
				t.Errorf("%s: a field that does nothing was taken", kind)
			}
		}
	})
}

// TestOrderOnTheScreen: hosts choose while people write which entries the screen shows first, or only those marked.
func TestOrderOnTheScreen(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true}})
		g, wall := r.guest(""), r.screen()
		var ids []string
		for _, text := range []string{"First", "Second", "Third"} {
			ids = append(ids, g.write(poll, text))
			r.later(20 * time.Second)
		}
		r.guest("").send("vote", ids[1], map[string]int{"vote": 1})
		r.later(2 * time.Second)
		revision := r.host().of(poll).Revision
		order := func(sort string) (out string) {
			r.do(Control{Do: "sort", Interaction: poll, To: sort})
			if got := wall.state().of(poll).Content.Sort; got != sort {
				t.Errorf("the screen has %q, not %q", got, sort)
			}
			for _, i := range wall.list(poll, "sort="+sort).Items {
				out += i.Text + " "
			}
			return out
		}
		for sort, want := range map[string]string{"liked": "Second First Third ", "new": "Third Second First ", "old": "First Second Third ", "star": ""} {
			if got := order(sort); got != want {
				t.Errorf("%s: %q, not %q", sort, got, want)
			}
		}
		order("star")
		before := wall.state().of(poll).Totals.Changed
		r.must(r.items("star", ids[0]))
		r.must(r.items("star", ids[2]))
		r.later(2 * time.Second)
		if wall.state().of(poll).Totals.Changed == before || order("star") != "Third First " {
			t.Error("the screen does not show what a host has marked")
		}
		if status, _ := g.call("GET", "/items/"+poll+"?sort=star", nil); status != http.StatusBadRequest {
			t.Errorf("a participant sees what hosts have marked: %d", status)
		}
		r.do(Control{Do: "sort", Interaction: poll, To: "liked"})
		if status, _ := wall.call("GET", "/items/"+poll+"?sort=star", nil); status != http.StatusBadRequest {
			t.Errorf("the screen sees what hosts have marked for themselves: %d", status)
		}
		if got := r.host().of(poll).Revision; got != revision {
			t.Error("leading has changed the wording")
		}
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "sort", Interaction: poll, To: "best"}, ""), "to: choice")
	})
}

// TestWhoIsWriting: hosts and the screen learn how many people are writing, and nobody else.
func TestWhoIsWriting(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Ideas, Title: "Ideas", Content: Content{Entries: 5}})
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		draft := r.add(Draft{Kind: Ideas, Title: "Later"})
		a, b, wall := r.guest(""), r.guest(""), r.screen().listen(-1)
		writes := func(g *guest, poll string, want int) {
			t.Helper()
			if status, out := g.call("POST", "/writing", map[string]string{"interaction": poll}); status != want {
				t.Errorf("%d %s", status, out)
			}
		}
		writes(a, poll, http.StatusNoContent)
		writes(b, poll, http.StatusNoContent)
		r.later(time.Second)
		wall.until("two are writing", func(s State) bool { return s.Counts != nil && s.Counts.Writing[poll] == 2 })
		if n := r.host().Counts.Writing[poll]; n != 2 {
			t.Errorf("hosts see %d", n)
		}
		// Who has sent it has stopped writing, and so has who says nothing any more.
		a.write(poll, "A second well")
		r.later(time.Second)
		wall.until("one is writing", func(s State) bool { return s.Counts.Writing[poll] == 1 })
		r.later(writingFor * time.Millisecond)
		wall.until("nobody is writing", func(s State) bool { return len(s.Counts.Writing) == 0 })
		writes(a, draft, http.StatusNotFound)
		writes(a, stars, http.StatusNoContent)
		r.later(time.Second)
		if n := len(r.host().Counts.Writing); n != 0 {
			t.Errorf("%d polls without texts have writers", n)
		}
		writes(r.screen(), poll, http.StatusForbidden)
	})
}

// TestNamesAreDecidedForAll: where the settings of the server fix how names are treated, no host can choose otherwise for
// a new session, and a session from before keeps what it has.
func TestNamesAreDecidedForAll(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		in, err := settingsOf(r)
		r.must(err)
		in.Names = "asked"
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		r.must(s.SaveSettings(background, func(_ *store.Tx, all site.Settings) (site.Settings, error) {
			all.Name, all.LiveNames, all.LiveNamesFixed = "Office", "off", true
			return all, nil
		}))
		for names, good := range map[string]bool{"off": true, "optional": false, "asked": false, "needed": false} {
			_, err := r.svc.Create(background, r.may, Settings{Name: "Another", Names: names, Language: "en", Theme: "light", KeepDays: 90}, "")
			if bad := new(FieldError); (err == nil) != good || err != nil && (!errors.As(err, &bad) || bad.Field != "names") {
				t.Errorf("a new session with names %q: %v", names, err)
			}
		}
		in.Place = "In the yard"
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		made, err := r.svc.Create(background, r.may, Settings{Name: "Another"}, "")
		if r.must(err); made.Names != "off" || made.MinShown != 5 {
			t.Errorf("a session that says nothing about names has %q and shows results from %d on", made.Names, made.MinShown)
		}
		in.Names = "needed"
		if err := r.svc.Change(background, r.may, r.session, in, ""); err == nil {
			t.Error("a session from before was changed to something else that is not allowed")
		}
		copied, err := r.svc.Copy(background, r.may, r.session, "", "")
		if r.must(err); copied.Names != "off" || copied.MinShown != 5 {
			t.Errorf("a copy has names %q and shows results from %d on", copied.Names, copied.MinShown)
		}
		in.Names, in.MinShown = "asked", 20
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		copied, err = r.svc.Copy(background, r.may, r.session, "", "")
		if r.must(err); copied.Names != "off" || copied.MinShown != 20 {
			t.Errorf("a copy has names %q and shows results from %d on, not from 20", copied.Names, copied.MinShown)
		}
	})
}

// TestCheckOfTheNetwork: the page for trying out a network gets five updates one after the other, and nobody can keep the
// server busy with it.
func TestCheckOfTheNetwork(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		server := httptest.NewServer(r.svc.Handler())
		defer server.Close()
		get := func(path string) *http.Response {
			t.Helper()
			in, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
			r.must(err)
			out, err := http.DefaultClient.Do(in)
			r.must(err)
			return out
		}
		out := get("/live/v1/check")
		if r.must(out.Body.Close()); out.StatusCode != http.StatusNoContent {
			t.Error(out.Status)
		}
		out = get("/live/v1/check/updates")
		defer out.Body.Close()
		var came []time.Time
		for lines := bufio.NewScanner(out.Body); lines.Scan(); {
			if strings.HasPrefix(lines.Text(), "data: ") {
				came = append(came, time.Now())
			}
		}
		if len(came) != signs || came[signs-1].Sub(came[0]) < 3*signEvery {
			t.Errorf("updates at %v", came)
		}
		for range 200 {
			out := get("/live/v1/check")
			if r.must(out.Body.Close()); out.StatusCode == http.StatusTooManyRequests {
				return
			}
		}
		t.Error("one address can ask without end")
	})
}

// TestAPictureAlone: the screen shows a picture alone first, or when a host wants it, until the poll goes on; phones
// hear nothing of it.
func TestAPictureAlone(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		picture, err := r.svc.AddPicture(background, r.may, r.session, strings.NewReader("\x89PNG\r\n\x1a\n and more"), "")
		r.must(err)
		wall, phone := r.screen(), r.guest("")
		large := func(poll string) bool {
			if step := phone.state().of(poll).Step; step != nil && step.Large {
				t.Error("phones are told")
			}
			step := wall.state().of(poll).Step
			return step != nil && step.Large
		}
		step := func(poll, do string, want bool) {
			t.Helper()
			r.do(Control{Do: do, Interaction: poll})
			if large(poll) != want {
				t.Errorf("after %s: %v", do, !want)
			}
		}
		field := r.add(Draft{Kind: Rating, Title: "How is this field?", Picture: picture, Content: Content{PictureFirst: true}})
		step(field, "start", true)
		step(field, "reduce", false)
		step(field, "enlarge", true)
		step(field, "hide", true)
		step(field, "show", false)
		step(field, "lock", false)

		plain := r.add(Draft{Kind: Rating, Title: "And without one?", Content: Content{PictureFirst: true}})
		step(plain, "start", false)
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "enlarge", Interaction: plain}, ""), ErrStep.Error())

		// In a quiz and a survey it is the picture of the question.
		right := []Option{{Text: "Yes", Correct: true}, {Text: "No"}}
		quiz := r.add(Draft{Kind: Quiz, Title: "Plants", Content: Content{Parts: []Part{
			{Title: "Is this rice?", Picture: picture, Content: Content{Options: right}},
			{Title: "Is rice a grass?", Content: Content{Options: right}},
		}}})
		step(quiz, "start", false)
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		step(quiz, "enlarge", true)
		step(quiz, "stop", false)
		step(quiz, "answer", false)
		r.do(Control{Do: "ask", Interaction: quiz, N: 2})
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "enlarge", Interaction: quiz}, ""), ErrStep.Error())

		for kind, content := range map[string]Content{
			Questions: {PictureFirst: true},
			Survey:    {Parts: []Part{{Kind: Rating, Title: "?", Content: Content{PictureFirst: true}}}},
		} {
			if _, err := r.svc.Add(background, r.may, r.session, Draft{Kind: kind, Title: "?", Content: content}, ""); err == nil {
				t.Errorf("%s: a field that does nothing was taken", kind)
			}
		}

		// Whoever ends a quiz in the middle of a question sees the table of the best, not the picture of the quiz.
		for _, end := range []string{"close", "end"} {
			cut := r.add(Draft{Kind: Quiz, Title: "Animals", Picture: picture, Content: Content{Parts: []Part{
				{Title: "Is this a goat?", Picture: picture, Content: Content{Options: right}},
			}}})
			r.do(Control{Do: "start", Interaction: cut})
			r.do(Control{Do: "ask", Interaction: cut, N: 1})
			step(cut, "enlarge", true)
			r.do(Control{Do: end, Interaction: cut})
			if end == "close" {
				r.do(Control{Do: "focus", Interaction: cut})
			}
			if got := wall.state().of(cut); got.Step == nil || got.Step.Large {
				t.Errorf("after %s: %+v", end, got.Step)
			}
		}
	})
}

// TestNearlyEqualWords: a host can count them as one while people write, and what was taken out stays out.
func TestNearlyEqualWords(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		d := Draft{Kind: Words, Title: "What matters here?"}
		cloud := r.live(d)
		for _, word := range []string{"The river", "river", "Café", "cafe", "and"} {
			r.guest("").send("answer", cloud, Value{Words: []string{word}})
		}
		r.later(2 * time.Second)
		seen := func() (out string) {
			for _, w := range r.screen().state().of(cloud).Totals.Words {
				out += fmt.Sprint(w.Text, w.N, " ")
			}
			return out
		}
		if got := seen(); got != "Café1 The river1 and1 cafe1 river1 " {
			t.Errorf("%q", got)
		}
		r.must(r.svc.Word(background, r.may, r.session, cloud, "", "The river", true, ""))
		d.Content.Similar = true
		r.must(r.svc.Edit(background, r.may, r.session, cloud, d, ""))
		r.later(2 * time.Second)
		if got := seen(); got != "Café2 " {
			t.Errorf("%q", got)
		}
		r.must(r.svc.Word(background, r.may, r.session, cloud, "", "river", false, ""))
		r.later(2 * time.Second)
		if got := seen(); got != "Café2 The river2 " {
			t.Errorf("%q", got)
		}

		// A small word is left out, but it may be somebody's answer, so a host can put it back and take it out again.
		if left := r.host().of(cloud).Totals.LeftOut; len(left) != 1 || left[0].Text != "and" || left[0].Blocked {
			t.Errorf("%+v", left)
		}
		for _, out := range []bool{false, true} {
			r.must(r.svc.Word(background, r.may, r.session, cloud, "", "and", out, ""))
			r.later(2 * time.Second)
			if got := seen(); strings.Contains(got, "and1") == out {
				t.Errorf("out %v: %q", out, got)
			}
		}

		// What was taken out does not come back in another spelling when they count one by one again.
		r.must(r.svc.Word(background, r.may, r.session, cloud, "", "The river", true, ""))
		d.Content.Similar = false
		r.must(r.svc.Edit(background, r.may, r.session, cloud, d, ""))
		r.later(2 * time.Second)
		if got := seen(); got != "Café1 cafe1 " {
			t.Errorf("%q", got)
		}
		r.guest("").send("answer", cloud, Value{Words: []string{"to the RIVER"}})
		r.later(2 * time.Second)
		if got := seen(); got != "Café1 cafe1 " {
			t.Errorf("a new spelling: %q", got)
		}
		// A host puts one of them back, and the others stay out. Together they are out again, until a host says otherwise.
		r.must(r.svc.Word(background, r.may, r.session, cloud, "", "river", false, ""))
		r.later(2 * time.Second)
		if got := seen(); got != "Café1 cafe1 river1 " {
			t.Errorf("%q", got)
		}
		d.Content.Similar = true
		r.must(r.svc.Edit(background, r.may, r.session, cloud, d, ""))
		r.later(2 * time.Second)
		if got := seen(); got != "Café2 " {
			t.Errorf("%q", got)
		}
		r.must(r.svc.Word(background, r.may, r.session, cloud, "", "river", false, ""))
		r.later(2 * time.Second)
		if got := seen(); got != "The river3 Café2 " {
			t.Errorf("%q", got)
		}

		// The same in a survey.
		part := Part{ID: id.Random(), Kind: Words, Title: "In one word?", Content: Content{Similar: true}}
		asked := Draft{Kind: Survey, Title: "Before you go", Content: Content{Parts: []Part{part}}}
		survey := r.live(asked)
		for _, word := range []string{"The river", "river"} {
			r.guest("").send("answer", survey, map[string]any{"parts": map[string]any{part.ID: Value{Words: []string{word}}}})
		}
		r.must(r.svc.Word(background, r.may, r.session, survey, part.ID, "river", true, ""))
		asked.Content.Parts[0].Similar = false
		r.must(r.svc.Edit(background, r.may, r.session, survey, asked, ""))
		r.later(2 * time.Second)
		if got := r.host().of(survey).Totals.Parts[part.ID]; len(got.Words) != 0 || len(got.LeftOut) != 2 {
			t.Errorf("%+v", got)
		}

		// Single answers are deleted at last, and so is what was taken out of them.
		r.must(r.svc.Word(background, r.may, r.session, cloud, "", "Café", true, ""))
		r.do(Control{Do: "end"})
		r.later(91 * 24 * time.Hour)
		if _, err := r.svc.Clean(background); err != nil {
			t.Fatal(err)
		}
		var left string
		r.read(func(t *store.Tx) error {
			return t.Row(`SELECT left_out FROM live_interactions WHERE id = ?`, []any{cloud}, &left)
		})
		if left != "{}" {
			t.Errorf("still kept: %s", left)
		}
	})
}

// TestKeyOfNearlyEqualWords: the key of an entry has itself as its key, or what was taken out would come back.
func TestKeyOfNearlyEqualWords(t *testing.T) {
	for word, want := range map[string]string{
		"to the River": "river", "the 'river'": "river", "The (a river)!": "river", "ও এবং নদী": "নদী", "the ঝড়": nearly("ঝড়"),
		"a the": "the", "the ?": "the", "Café": "cafe", "?!": "?!", "it": "it", "A+": "a+",
	} {
		if got := nearly(word); got != want || nearly(got) != got {
			t.Errorf("%q: %q, then %q, want %q", word, got, nearly(got), want)
		}
	}
	// The capital of the second is two signs, its small letter is one.
	for _, word := range []string{"The River!", "J\u030cerk", "ঝড়", "?!"} {
		if got := Key(word); Key(got) != got {
			t.Errorf("%q: %q, then %q", word, got, Key(got))
		}
	}
}

// TestListOfWordsTakenOut: the list of the words that hosts have taken out can be full, and still gets shorter.
func TestListOfWordsTakenOut(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		cloud := r.live(Draft{Kind: Words, Title: "What matters here?"})
		word := func(w string, out bool) error {
			return r.svc.Word(background, r.may, r.session, cloud, "", w, out, "")
		}
		for n := range maxBlocked {
			r.must(word(fmt.Sprint("word ", n), true))
		}
		r.must(word("word 7", true))
		r.fails(word("one more", true), "word: too_many")
		r.must(word("word 7", false))
		r.must(word("one more", true))
	})
}
