// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestModeration follows a question that nobody may see before a host has looked at it.
func TestModeration(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Blocked: []string{"rat"}})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Moderated: true, Asking: true, Voting: true, Replies: "all"}})
		karim, sima, screen := r.guest("Karim"), r.guest("Sima"), r.screen()
		secret := "Why is the boss late?"
		asked := karim.write(questions, secret)
		unseen := func(when string) {
			t.Helper()
			r.later(time.Second)
			for name, g := range map[string]*guest{"another participant": sima, "the screen": screen} {
				state, list := pack(g.state()), pack(g.list(questions, ""))
				if strings.Contains(string(state)+string(list), "boss") || strings.Contains(string(state)+string(list), asked) {
					t.Errorf("%s, %s: %s %s", when, name, state, list)
				}
				if got := g.state().of(questions).Totals; got.Items != 0 || got.Waiting != 0 || got.Dismissed != 0 {
					t.Errorf("%s, %s: the numbers tell that there is one: %+v", when, name, got)
				}
			}
			if got := sima.send("vote", asked, say{"vote": 1}); got != "gone" {
				t.Errorf("%s: a vote for it: %s", when, got)
			}
			if got := sima.send("reply", asked, say{"item": id.Random(), "text": "I know"}); got != "gone" {
				t.Errorf("%s: a reply to it: %s", when, got)
			}
		}
		mine := func() Item { return (*karim.state().Me.Items)[0] }
		unseen("at first")
		if m := mine(); m.State != "waiting" || m.Text != secret || m.Name != "Karim" {
			t.Errorf("%+v", m)
		}
		if h := r.host().of(questions).Totals; h.Waiting != 1 || h.Items != 0 {
			t.Errorf("%+v", h)
		}
		if got := texted(r.hostList(questions, "state=waiting")); !slices.Equal(got, []string{secret}) {
			t.Error(got)
		}
		r.fails(r.items("highlight", asked), "live_step")
		r.must(r.items("dismiss", asked))
		unseen("after it was dismissed")
		if m := mine(); m.State != "dismissed" {
			t.Errorf("%+v", m)
		}
		if got := texted(r.hostList(questions, "state=dismissed")); !slices.Equal(got, []string{secret}) {
			t.Error(got)
		}
		r.must(r.items("show", asked))
		r.must(r.items("highlight", asked))
		r.later(time.Second)
		if got := sima.list(questions, "").Items; len(got) != 1 || got[0].Text != secret || got[0].Name != "Karim" || got[0].State != "shown" {
			t.Errorf("%+v", got)
		}
		if step := screen.state().of(questions).Step; step == nil || step.Item == nil || step.Item.Text != secret {
			t.Errorf("%+v", step)
		}
		if got := sima.send("edit", asked, say{"text": "Mine now"}); got != "value_invalid" {
			t.Errorf("somebody else changes it: %s", got)
		}
		// A change goes through the same.
		secret = "Is the boss a rat?"
		if got := karim.send("edit", asked, say{"text": secret}); got != "taken" {
			t.Error(got)
		}
		unseen("after a change")
		if step := screen.state().of(questions).Step; step != nil && step.Item != nil {
			t.Errorf("it is still up on the wall: %+v", step.Item)
		}
		if got := r.hostList(questions, "state=waiting").Items; len(got) != 1 || !got[0].Held {
			t.Errorf("%+v", got)
		}
		r.must(r.items("show", asked))
		c.Add(6 * time.Minute)
		if got := karim.send("edit", asked, say{"text": "Never mind"}); got != "not_open" {
			t.Errorf("a change after 5 minutes: %s", got)
		}

		// Replies wait as well.
		reply := id.Random()
		e := sima.event("reply", asked, say{"item": reply, "text": "Ask him"})
		if got := sima.post(e)[0]; got.Result != "taken" || got.State != "waiting" {
			t.Errorf("%+v", got)
		}
		r.later(time.Second)
		if got := karim.list(questions, "").Items[0].Replies; len(got) != 0 {
			t.Errorf("%+v", got)
		}
		if got := r.hostList(questions, "state=waiting").Items; len(got) != 1 || len(got[0].Replies) != 0 && got[0].Replies[0].State != "waiting" {
			t.Errorf("a reply that waits is not in the list of what waits: %+v", got)
		}
		r.must(r.items("show", reply))
		r.must(r.svc.Reply(background, r.may, r.session, asked, "I will ask him.", false, ""))
		r.must(r.svc.Reply(background, r.may, r.session, asked, "Please come to me.", true, ""))
		if got := karim.list(questions, "").Items[0].Replies; len(got) != 2 || got[0].Text != "Ask him" || got[0].From != "participant" || got[1].From != "host" {
			t.Errorf("%+v", got)
		}
		if got := mine().Replies; len(got) != 3 || !got[2].Private {
			t.Errorf("%+v", got)
		}
		if strings.Contains(string(pack(sima.state()))+string(pack(sima.list(questions, ""))), "Please come") {
			t.Error("a private reply is there for others")
		}

		r.must(r.items("unname", asked))
		if got := sima.list(questions, "").Items[0]; got.Name != "" {
			t.Errorf("%+v", got)
		}
		if got := *karim.state().Me.Name; got != "" {
			t.Errorf("%q", got)
		}
		if got := karim.send("withdraw", asked, say{}); got != "taken" {
			t.Error(got)
		}
		r.later(time.Second)
		if got := sima.list(questions, "").Items; len(got) != 0 {
			t.Errorf("%+v", got)
		}
		r.fails(r.items("show", asked), "not found")
	})
}

// TestBlockedWords: they are held back wherever people write, also without moderation.
func TestBlockedWords(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Blocked: []string{"rat", "চোর"}, MinShown: 1})
		part := id.Random()
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?"})
		words := r.live(Draft{Kind: Words, Title: "In one word?"})
		own := r.live(Draft{Kind: Choice, Title: "Which?", Content: Content{Options: optionsOf("A", "B"), Other: true}})
		survey := r.live(Draft{Kind: Survey, Title: "Today", Content: Content{Parts: []Part{{ID: part, Kind: Text, Title: "What else?"}}}})
		g, other, screen := r.guest(""), r.guest(""), r.screen()
		for to, value := range map[string]any{
			words: Value{Words: []string{"RAT", "cat"}}, own: Value{Other: "a rat"}, survey: Value{Parts: map[string]Value{part: {Text: "সে একটা চোর।"}}},
		} {
			if got := g.send("answer", to, value); got != "taken" {
				t.Error(got)
			}
		}
		other.send("answer", survey, Value{Parts: map[string]Value{part: {Text: "All good"}}})
		other.send("answer", words, Value{Words: []string{"smell"}})
		if got := g.post(g.event("item", ideas, say{"item": id.Random(), "text": "Buy a Rat."}))[0]; got.State != "waiting" {
			t.Errorf("%+v", got)
		}
		g.write(ideas, "Buy a cat")
		r.must(r.svc.Word(background, r.may, r.session, words, "", " Smell", true, ""))
		r.later(time.Second)
		for name, p := range map[string]*guest{"participant": r.guest(""), "screen": screen} {
			state := p.state()
			seen := string(pack(state)) + string(pack(p.list(ideas, ""))) + string(pack(p.list(survey, "part="+part))) + string(pack(p.list(own, "")))
			for _, bad := range []string{"rat", "RAT", "Rat", "চোর", "smell", "left_out", "waiting"} {
				if strings.Contains(seen, `"`+bad) || strings.Contains(seen, bad+`"`) || strings.Contains(seen, " "+bad) {
					t.Errorf("%s sees %q in %s", name, bad, seen)
				}
			}
			if got := state.of(words).Totals.Words; len(got) != 1 || got[0].Text != "cat" {
				t.Errorf("%+v", got)
			}
			if got := texted(p.list(survey, "part="+part)); !slices.Equal(got, []string{"All good"}) {
				t.Errorf("%v", got)
			}
		}
		h := r.host()
		if got := h.of(words).Totals.LeftOut; len(got) != 2 {
			t.Errorf("%+v", got)
		}
		if got := r.hostList(survey, "part="+part).Items; len(got) != 2 || !got[0].Held && !got[1].Held {
			t.Errorf("%+v", got)
		}
		if got := r.hostList(own, "").Items; len(got) != 1 || !got[0].Held {
			t.Errorf("%+v", got)
		}
		r.must(r.svc.Word(background, r.may, r.session, words, "", "smell", false, ""))
		if got := other.state().of(words).Totals.Words; len(got) != 2 {
			t.Errorf("%+v", got)
		}
		// Words that are blocked later count for what is there already.
		in, err := settingsOf(r)
		r.must(err)
		in.Blocked = append(in.Blocked, "cat")
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		if got := other.state().of(words).Totals.Words; len(got) != 1 || got[0].Text != "smell" {
			t.Errorf("%+v", got)
		}
	})
}

// TestWhoSeesResults: only hosts see results that are hidden, or those of a few people.
func TestWhoSeesResults(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Names: "off"}) // so 5 have to answer
		os := optionsOf("Yes", "No")
		os[0].Correct = true
		poll := r.live(Draft{Kind: Choice, Title: "Really?", Content: Content{Options: os}})
		texts := r.live(Draft{Kind: Text, Title: "Why?", Content: Content{ShowNames: true}})
		hidden := r.live(Draft{Kind: Rating, Title: "How sure?", Results: "hidden"})
		draft := r.add(Draft{Kind: Rating, Title: "Unfinished business"})
		var crowd []*guest
		for i := range 5 {
			g := r.guest("")
			crowd = append(crowd, g)
			g.send("answer", poll, Value{Options: []string{os[i%2].ID}})
			g.send("answer", hidden, Value{Step: 2})
			g.write(texts, fmt.Sprintf("Because %d", i))
			r.later(time.Second)
			for name, p := range map[string]*guest{"participant": g, "screen": r.screen()} {
				state := p.state()
				if strings.Contains(string(pack(state)), "Unfinished") || strings.Contains(string(pack(state)), "correct") || strings.Contains(string(pack(state)), "revision") {
					t.Errorf("%s", pack(state))
				}
				got, list := state.of(poll).Totals, p.list(texts, "")
				if i < 4 && (!got.Few || got.Votes != nil || got.People != int64(i+1) || len(list.Items) > 0) {
					t.Errorf("%d answers, %s: %s %s", i+1, name, pack(got), pack(list))
				}
				if i == 4 && (got.Few || got.Votes[os[0].ID] != 3 || len(list.Items) != 5 || list.Items[0].Name != "") {
					t.Errorf("%d answers, %s: %s %s", i+1, name, pack(got), pack(list))
				}
				switch other := state.of(hidden); {
				case name == "participant" && other.Totals != nil, name == "screen" && (other.Totals.People != int64(i+1) || other.Totals.Votes != nil || other.Totals.Mean != 0):
					t.Errorf("%s: %s", name, pack(other))
				}
			}
			if h := r.host(); h.of(poll).Totals.People != int64(i+1) || h.of(hidden).Totals.Mean != 2 || h.of(draft) == nil || !h.of(poll).Content.Options[0].Correct {
				t.Errorf("%s", pack(h))
			}
		}
		g := crowd[0]
		r.do(Control{Do: "hide", Interaction: texts})
		if got := g.list(texts, ""); len(got.Items) != 0 {
			t.Errorf("%+v", got)
		}
		r.do(Control{Do: "reveal", Interaction: poll})
		if got := g.state().of(poll); !got.Content.Options[0].Correct || got.State != "locked" || !got.Step.Revealed {
			t.Errorf("%s", pack(got))
		}
		r.do(Control{Do: "conceal", Interaction: poll})
		if got := g.state().of(poll); got.Content.Options[0].Correct {
			t.Errorf("%s", pack(got))
		}
		r.do(Control{Do: "close", Interaction: poll})
		if got := g.state().of(poll); got != nil {
			t.Errorf("%s", pack(got))
		}
		if status, b := g.call("GET", "/items/"+draft, nil); status != http.StatusNotFound {
			t.Errorf("%d %s", status, b)
		}
		if status, b := g.call("GET", "/items/"+texts+"?state=waiting", nil); status != http.StatusBadRequest {
			t.Errorf("%d %s", status, b)
		}
	})
}

func TestLists(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		groups := []Label{{ID: id.Random(), Name: "Water"}, {ID: id.Random(), Name: "Road"}}
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 50, Reactions: true, Groups: groups}})
		writer, fan := r.guest(""), r.guest("")
		var ids []string
		for i := range 60 {
			if i == 50 {
				writer = r.guest("")
			}
			ids = append(ids, writer.write(ideas, fmt.Sprintf("Idea %02d", i)))
			c.Add(time.Second)
		}
		for _, n := range []int{7, 3} {
			if got := fan.send("react", ids[n], say{"reaction": "clap"}); got != "taken" {
				t.Error(got)
			}
		}
		if got := writer.send("item", ideas, say{"item": ids[0], "text": "Mine"}); got != "value_invalid" {
			t.Errorf("the ID of somebody else's: %s", got)
		}
		r.must(r.items("group", ids[3], ids[4]))
		_, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: []string{ids[3], ids[4]}, Do: "group", To: groups[0].ID}, "")
		r.must(err)
		r.must(r.items("star", ids[9]))
		r.later(time.Second)
		first := fan.list(ideas, "sort=old")
		second := fan.list(ideas, "sort=old&cursor="+first.Next)
		if all := append(texted(first), texted(second)...); len(first.Items) != 50 || len(all) != 60 || second.Next != "" || !slices.IsSorted(all) {
			t.Errorf("%d and %d: %v", len(first.Items), len(second.Items), all)
		}
		if got := texted(fan.list(ideas, "")); got[0] != "Idea 59" {
			t.Errorf("newest first: %v", got[:3])
		}
		if got := texted(fan.list(ideas, "sort=liked")); !slices.Contains(got[:2], "Idea 07") || !slices.Contains(got[:2], "Idea 03") {
			t.Errorf("liked most: %v", got[:3])
		}
		if got := texted(fan.list(ideas, "sort=old&group="+groups[0].ID)); !slices.Equal(got, []string{"Idea 03", "Idea 04"}) {
			t.Errorf("a group: %v", got)
		}
		if got := texted(r.hostList(ideas, "star=1")); !slices.Equal(got, []string{"Idea 09"}) {
			t.Errorf("with a star: %v", got)
		}
		if status, b := fan.call("GET", fmt.Sprintf("/items/%s?after=%d", ideas, first.Changed), nil); status != http.StatusNoContent {
			t.Errorf("nothing new: %d %s", status, b)
		}
		fan.write(ideas, "One more")
		r.later(time.Second)
		if got := fan.list(ideas, fmt.Sprintf("after=%d", first.Changed)); got.Changed <= first.Changed || got.Items[0].Text != "One more" {
			t.Errorf("%+v", got.Items[0])
		}
		if h := fan.state().of(ideas); h.Totals.Items != 61 || h.Totals.People != 3 || h.Totals.Changed <= first.Changed {
			t.Errorf("%+v", h.Totals)
		}
	})
}

// TestLimits: nobody can send more than a person would.
func TestLimits(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true}})
	ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Entries: 2, Length: 5}})
	g := r.guest("")
	ask := func() string { return g.send("item", questions, say{"item": id.Random(), "text": "And?"}) }
	for i, want := range []string{"taken", "taken", "taken", "too_fast"} {
		if got := ask(); got != want {
			t.Errorf("question %d: %s", i+1, got)
		}
	}
	c.Add(questionEvery * time.Millisecond)
	if got := ask(); got != "taken" {
		t.Error(got)
	}
	for i, x := range []struct {
		text, want string
	}{{"12345", "taken"}, {"123456", "too_long"}, {" \n ", "value_invalid"}, {"a\x00b", "value_invalid"}, {"এক দুই", "too_long"}, {"দুই", "taken"}, {"3", "too_many"}} {
		if got := g.send("item", ideas, say{"item": id.Random(), "text": x.text}); got != x.want {
			t.Errorf("%d: %s, want %s", i, got, x.want)
		}
	}
	for name, x := range map[string]struct {
		in   any
		want string
	}{
		"nothing": {say{"events": []Event{}}, "range"}, "too many": {say{"events": make([]Event, 51)}, "range"}, "another field": {say{"events": []Event{}, "admin": true}, "json_invalid"},
		"too large": {say{"events": []Event{{ID: strings.Repeat("x", 70_000)}}}, "too_large"},
	} {
		if _, b := g.call("POST", "/events", x.in); codeOf(b) != x.want {
			t.Errorf("%s: %s", name, b)
		}
	}
	for _, e := range []Event{{ID: "x", Seq: 1, Type: "name"}, {ID: id.Random(), Seq: 0, Type: "name"}, {ID: id.Random(), Seq: 1, Type: "sing"}, {ID: id.Random(), Seq: 1 << 60, Type: "name"}} {
		if got := g.post(e)[0]; got.Code != "value_invalid" {
			t.Errorf("%+v: %+v", e, got)
		}
	}
	if status, _ := r.screen().call("POST", "/events", say{"events": []Event{g.event("name", "", say{"name": "X"})}}); status != http.StatusForbidden {
		t.Errorf("a screen sends something: %d", status)
	}
	if status, _ := r.call("POST", "/live/v1/s/"+r.session+"/join", entering{Key: id.Random()}, http.Header{"Sec-Fetch-Site": {"cross-site"}}); status != http.StatusForbidden {
		t.Errorf("another website sends something: %d", status)
	}
	// A full hall behind one address asks again and again whether its session has begun; nobody tries out codes
	// for long.
	finds := func(code string, n int) (last int) {
		for range n {
			last, _ = r.call("GET", "/live/v1/find/"+code, nil, nil)
		}
		return last
	}
	if got := finds(r.host().Session.Code, 5000); got != http.StatusOK {
		t.Errorf("5,000 looks at one session: %d", got)
	}
	if got := finds("no-such-code", 400); got != http.StatusNotFound {
		t.Errorf("400 wrong codes: %d", got)
	}
	if got := finds("no-such-code", 200); got != http.StatusTooManyRequests {
		t.Errorf("600 wrong codes: %d", got)
	}
	many := 0
	for range 200 {
		status, _ := g.call("GET", "/state", nil)
		if status == http.StatusTooManyRequests {
			many++
		}
	}
	if many < 130 {
		t.Errorf("only %d of 200 requests at once were too many", many)
	}
}
