// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"encoding/json"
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

// passOn makes a link to results and returns how somebody who has it asks for them.
func (r *room) passOn(days int, polls ...string) (link store.LiveShare, read func() (int, Results, string)) {
	r.t.Helper()
	secret, link, err := r.svc.Share(background, r.may, r.session, NewShare{Polls: polls, Days: days}, "")
	r.must(err)
	session, token, _ := strings.Cut(secret, ".")
	return link, func() (status int, out Results, body string) {
		status, b := r.call("GET", "/live/v1/s/"+session+"/results", nil, http.Header{"Authorization": {"Live " + token}})
		if status == http.StatusOK {
			r.must(json.Unmarshal(b, &out))
		}
		return status, out, string(b)
	}
}

func (o Results) of(poll string) *ResultPoll {
	for n := range o.Polls {
		if o.Polls[n].ID == poll {
			return &o.Polls[n]
		}
	}
	return nil
}

func TestResultsThroughALink(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Names: "asked", MinShown: 2, Passcode: "the river"})
		join := func(name string) *guest {
			g, code := r.enter(entering{Key: id.Random(), Name: name, Passcode: "the river"})
			if code != "" {
				t.Fatal(code)
			}
			return g
		}
		karim, rahima := join("Karim"), join("Rahima")
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		lonely := r.live(Draft{Kind: Rating, Title: "Who came by boat?"})
		choice := r.live(Draft{Kind: Choice, Title: "What first?", Content: Content{Options: []Option{{ID: id.Random(), Text: "Water", Correct: true}, {ID: id.Random(), Text: "Road"}}, Other: true}})
		ask := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true, Replies: "all", Moderated: true}})
		survey := r.live(Draft{Kind: Survey, Title: "Before you go", Content: Content{Parts: []Part{{ID: id.Random(), Kind: Text, Title: "What was missing?"}, {ID: id.Random(), Kind: Words, Title: "In one word?"}}}})
		quiz, parts := r.quizOf(2)
		draft := r.add(Draft{Kind: Rating, Title: "Not asked"})
		missing, word := r.host().of(survey).Content.Parts[0].ID, r.host().of(survey).Content.Parts[1].ID
		for _, g := range []*guest{karim, rahima} {
			g.send("answer", stars, Value{Step: 4})
			g.send("answer", choice, Value{Other: "a bridge of our own"})
			g.send("answer", survey, map[string]any{"parts": map[string]any{missing: map[string]string{"text": "Tea for the drivers"}, word: map[string]any{"words": []string{"foreman"}}}})
		}
		karim.send("answer", lonely, Value{Step: 1})
		shown, refused := karim.write(ask, "Who pays?"), rahima.write(ask, "Are you mad?")
		r.must(r.items("show", shown))
		r.must(r.items("dismiss", refused))
		r.must(r.svc.Reply(background, r.may, r.session, shown, "The council.", false, ""))
		r.must(r.svc.Reply(background, r.may, r.session, shown, "Between us: nobody.", true, ""))
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		for _, g := range []*guest{karim, rahima} {
			g.quizzed(quiz, parts[0].ID, 1000, parts[0].Content.Options[0].ID)
		}

		_, all := r.passOn(7)
		_, some := r.passOn(1, stars, ask)
		status, got, _ := all()
		if status != 200 || len(got.Polls) != 0 || got.Joined != 2 {
			t.Errorf("while people still answer: %d %+v", status, got)
		}
		r.do(Control{Do: "lock", Interaction: stars})
		r.later(time.Second)
		if _, got, _ = all(); len(got.Polls) != 1 || got.of(stars).Totals.People != 2 {
			t.Errorf("one poll is over: %+v", got.Polls)
		}
		r.do(Control{Do: "stop", Interaction: quiz})
		r.do(Control{Do: "answer", Interaction: quiz})
		r.do(Control{Do: "end"})
		r.later(3 * time.Second)

		status, got, body := all()
		if status != 200 || got.Name == "" || got.EndedAt == 0 {
			t.Fatalf("%d %s", status, body)
		}
		if len(got.Polls) != 6 || got.of(draft) != nil {
			t.Errorf("%d polls: %s", len(got.Polls), body)
		}
		for _, secret := range []string{"Karim", "Rahima", "a bridge", "Tea for", "foreman", "Are you mad", "Between us", parts[1].Title, "Not asked", "the river", `"at":17`} {
			if strings.Contains(body, secret) {
				t.Errorf("%q is in the results: %s", secret, body)
			}
		}
		if p := got.of(lonely); !p.Totals.Few || p.Totals.Mean != 0 || p.Totals.Votes != nil {
			t.Errorf("one answer alone: %+v", p.Totals)
		}
		if p := got.of(choice); p.Totals.Other != 2 || p.Content.Options[0].Correct {
			t.Errorf("%+v %+v", p.Totals, p.Content)
		}
		if p := got.of(ask); len(p.Items) != 1 || p.Items[0].Text != "Who pays?" || len(p.Items[0].Replies) != 1 || p.Items[0].Replies[0].Text != "The council." || p.More {
			t.Errorf("%+v", p.Items)
		}
		if p := got.of(survey); p.Totals.Parts[missing].People != 2 || p.Totals.Parts[word].People != 2 {
			t.Errorf("%+v", p.Totals)
		}
		if p := got.of(quiz); len(p.Content.Parts) != 1 || !p.Content.Parts[0].Options[0].Correct || p.Totals.Parts[parts[0].ID].People != 2 || p.Totals.Board != nil {
			t.Errorf("%+v %+v", p.Content.Parts, p.Totals)
		}
		if _, got, _ = some(); len(got.Polls) != 2 || got.of(stars) == nil || got.of(ask) == nil {
			t.Errorf("two chosen polls: %+v", got.Polls)
		}

		// Another server with nothing in memory knows them as well.
		r.serve()
		if status, _, _ = all(); status != 200 {
			t.Error("after a new start:", status)
		}
		r.later(25 * time.Hour)
		if status, _, body = some(); status != 404 {
			t.Errorf("after a day: %d %s", status, body)
		}
		if _, err := r.svc.Clean(background); err != nil {
			t.Error(err)
		}
		var kept int
		r.read(func(t *store.Tx) error { return t.Row(`SELECT COUNT(*) FROM live_shares`, nil, &kept) })
		if kept != 1 {
			t.Errorf("%d links are kept", kept)
		}
	})
}

// A backup does not know which links a host has ended since it was made.
func TestLinksEndWhenABackupIsPutBack(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		r.live(Draft{Kind: Rating, Title: "How was it?"})
		_, read := r.passOn(90)
		if status, _, body := read(); status != 200 {
			t.Fatal(status, body)
		}
		r.must(s.DB.Write(background, (*store.Tx).EndAccess))
		if status, _, body := read(); status != 404 {
			t.Error(status, body)
		}
	})
}

func TestLinksOfAHost(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		for name, in := range map[string]NewShare{"days": {}, "days ": {Days: 91}, "polls": {Days: 1, Polls: []string{id.New()}}, "polls ": {Days: 1, Polls: []string{stars, stars}}} {
			_, _, err := r.svc.Share(background, r.may, r.session, in, "")
			if f, ok := err.(*FieldError); !ok || f.Field != strings.TrimSpace(name) { //nolint:errorlint // never wrapped
				t.Errorf("%+v: %v", in, err)
			}
		}
		first, read := r.passOn(90, stars)
		c.Add(time.Minute)
		second, other := r.passOn(1)
		if first.EndsAt-first.CreatedAt != 90*24*3600_000 {
			t.Errorf("%+v", first)
		}
		have, err := r.svc.Shares(background, r.session)
		if err != nil || len(have) != 2 || have[0].ID != second.ID || !slices.Equal(have[1].Polls, []string{stars}) || len(have[0].Polls) != 0 {
			t.Errorf("%v %+v", err, have)
		}
		var secrets int
		r.read(func(t *store.Tx) error {
			return t.Row(`SELECT COUNT(*) FROM live_shares WHERE LENGTH(token) <> 64`, nil, &secrets)
		})
		if secrets != 0 {
			t.Error("the database has what stands in a link")
		}
		r.must(r.svc.Unshare(background, r.may, r.session, first.ID, ""))
		r.fails(r.svc.Unshare(background, r.may, r.session, first.ID, ""), store.ErrNotFound.Error())
		one, _, _ := read()
		two, _, _ := other()
		if one != 404 || two != 200 {
			t.Errorf("the link that was ended: %d, the other: %d", one, two)
		}
		// Neither the page for the wall nor a participant has such a link, and it opens nothing else.
		if status, b := r.screen().call("GET", "/results", nil); status != 404 {
			t.Errorf("%d %s", status, b)
		}
		secret, _, err := r.svc.Share(background, r.may, r.session, NewShare{Days: 1}, "")
		r.must(err)
		_, token, _ := strings.Cut(secret, ".")
		if status, b := (&guest{r: r, token: token}).call("GET", "/state", nil); status != 401 {
			t.Errorf("%d %s", status, b)
		}
		for n := 2; n < maxShares; n++ {
			r.passOn(1)
		}
		_, _, err = r.svc.Share(background, r.may, r.session, NewShare{Days: 1}, "")
		r.fails(err, "live_shares_full")
		r.must(r.svc.Delete(background, r.may, r.session, ""))
		if status, _, _ := other(); status != 404 {
			t.Errorf("the session is deleted: %d", status)
		}
	})
}

func TestManyTextsThroughALink(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas", Content: Content{Entries: 50}})
		for n := 0; n < 5; n++ {
			g := r.guest("")
			for m := 0; m < 41; m++ {
				g.write(ideas, fmt.Sprintf("Idea %d-%d", n, m))
				c.Add(time.Second)
			}
		}
		_, read := r.passOn(1)
		r.do(Control{Do: "lock", Interaction: ideas})
		for _, more := range []bool{true, false} {
			r.later(time.Second)
			_, got, _ := read()
			p := got.of(ideas)
			texts := map[string]bool{}
			for _, m := range p.Items {
				texts[m.Text] = true
			}
			if want := map[bool]int{true: 200, false: 100}[more]; len(texts) != want || len(p.Items) != want || p.More != more {
				t.Errorf("%d of %d texts, more: %t", len(texts), len(p.Items), p.More)
			}
			if !more {
				break
			}
			have := r.hostList(ideas, "")
			for next := have.Next; len(have.Items) < 105; {
				l := r.hostList(ideas, "cursor="+next)
				have.Items, next = append(have.Items, l.Items...), l.Next
			}
			for _, m := range have.Items[:105] {
				r.must(r.items("delete", m.ID))
			}
		}
	})
}
