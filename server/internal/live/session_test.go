// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestJoining(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Code: "Water-Day 26", Place: "Hall 2"})
		var found Found
		for typed, want := range map[string]int{"water-day26": 200, "WATER-day%2026": 200, "%20water-day26": 200, "water-day27": 404} {
			status, b := r.call("GET", "/live/v1/find/"+typed, nil, nil)
			if status != want {
				t.Errorf("%s: %d %s", typed, status, b)
			}
			if status == 200 {
				r.must(json.Unmarshal(b, &found))
			}
		}
		if found.Session != r.session || found.Place != "Hall 2" || found.State != "open" || found.Passcode || found.Names != "optional" || found.KeepDays != 90 || found.Time != s.Clock.Ms() {
			t.Errorf("%+v", found)
		}

		key := id.Random()
		first, _ := r.enter(entering{Key: key, Name: " Karim   Ali "})
		again, _ := r.enter(entering{Key: key, Name: "Somebody else"})
		if first.token != again.token || *again.state().Me.Name != "Karim Ali" {
			t.Errorf("the same key gives another participant: %s", *again.state().Me.Name)
		}
		if r.guest("").token == first.token || len(first.token) != 43 {
			t.Error("tokens are not as they should be")
		}
		r.later(time.Second)
		if h := r.host(); h.Counts.Joined != 2 {
			t.Errorf("%+v", h.Counts)
		}

		// The database knows neither the token nor the key.
		var found2 int
		r.read(func(t *store.Tx) error {
			return t.Row(`SELECT COUNT(*) FROM live_people WHERE token = ? OR id = ? OR name = 'Somebody else'`, []any{first.token, key}, &found2)
		})
		if found2 != 0 {
			t.Error("the database has what opens the session")
		}

		other := newRoom(t, s, c)
		stranger := &guest{r: other, token: first.token}
		for _, g := range []*guest{stranger, {r: r, token: strings.Repeat("a", 43)}, {r: r, token: "short"}} {
			if status, b := g.call("GET", "/state", nil); status != http.StatusUnauthorized || codeOf(b) != "join_again" {
				t.Errorf("%d %s", status, b)
			}
		}
	})
}

func TestNamesAndPasscodes(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		for names, want := range map[string][3]string{ // without a name, with one, with a blocked one
			"off": {"", "name_refused", "name_refused"}, "optional": {"", "", "name_refused"}, "asked": {"", "", "name_refused"}, "needed": {"name_needed", "", "name_refused"},
		} {
			r := newRoomWith(t, s, c, Settings{Names: names, Blocked: []string{"rat"}})
			for i, name := range []string{"", "Mithu", "King  RAT!"} {
				if _, code := r.enter(entering{Key: id.Random(), Name: name}); code != want[i] {
					t.Errorf("%s, %q: %q, want %q", names, name, code, want[i])
				}
			}
		}
		r := newRoomWith(t, s, c, Settings{Passcode: "open sesame"})
		in := entering{Key: id.Random(), Passcode: "open  sesame "}
		if _, code := r.enter(entering{Key: id.Random()}); code != "passcode_wrong" {
			t.Error(code)
		}
		if _, code := r.enter(in); code != "" {
			t.Error(code)
		}
		for range int(r.svc.wrongPasscodes()) + 5 {
			r.enter(entering{Key: id.Random(), Passcode: "guess"})
		}
		if _, code := r.enter(entering{Key: id.Random(), Passcode: "open sesame"}); code != "passcode_tries" {
			t.Errorf("after many wrong guesses: %q", code)
		}
		if _, code := r.enter(in); code != "" {
			t.Errorf("who is in already: %q", code)
		}
		c.Add(time.Second)
		if _, code := r.enter(entering{Key: id.Random(), Passcode: "open sesame"}); code != "" {
			t.Errorf("a while later: %q", code)
		}
		if l, _ := s.Keys.EncryptSecret("x", []byte("x")); len(l) == 0 {
			t.Fatal("no key")
		}
		r.read(func(tx *store.Tx) error {
			l, err := tx.LiveSession(r.session)
			if strings.Contains(string(l.Passcode), "sesame") {
				t.Error("the passcode is stored as it is")
			}
			return err
		})
	})
}

// TestNobodyIsTraced: what is kept of somebody without a name says neither from where nor with what it was sent,
// and an answer does not say when.
func TestNobodyIsTraced(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Names: "off"})
		os := optionsOf("Yes", "No")
		poll := r.live(Draft{Kind: Choice, Title: "Really?", Content: Content{Options: os}})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true}})
		const browser = "Browser of a certain make"
		status, b := r.call("POST", "/live/v1/s/"+r.session+"/join", entering{Key: id.Random()}, http.Header{"User-Agent": {browser}})
		var in struct{ Token string }
		if r.must(json.Unmarshal(b, &in)); status != http.StatusOK {
			t.Fatalf("%d %s", status, b)
		}
		g, other := &guest{r: r, token: in.Token}, r.guest("")
		g.send("answer", poll, Value{Options: []string{os[0].ID}})
		g.send("vote", other.write(questions, "Who pays?"), say{"vote": 1})
		r.later(time.Second)
		r.read(func(tx *store.Tx) error {
			// With another number of columns this fails. Then see whether the new one leads to a person.
			for table, columns := range map[string]int{"live_people": 7, "live_answers": 9, "live_items": 23, "live_votes": 6, "audit_log": 12} {
				rows := 0
				err := tx.Rows("SELECT * FROM "+table, nil, func(scan func(...any) error) error {
					row, into := make([]any, columns), make([]any, columns)
					for i := range row {
						into[i] = &row[i]
					}
					if err := scan(into...); err != nil {
						return err
					}
					rows++
					for _, v := range row {
						if b, ok := v.([]byte); ok {
							v = string(b)
						}
						text := fmt.Sprint(v)
						if strings.Contains(text, "127.0.0.1") || strings.Contains(text, "::1") || strings.Contains(text, browser) {
							t.Errorf("%s has %q", table, text)
						}
						// Any number so large would be a time in milliseconds.
						if n, ok := v.(int64); ok && n > 1e12 && table != "live_items" && table != "audit_log" {
							t.Errorf("%s has the time %d", table, n)
						}
					}
					return nil
				})
				if err != nil {
					return fmt.Errorf("%s: %w", table, err)
				}
				if rows == 0 {
					t.Errorf("%s is empty", table)
				}
			}
			return nil
		})
	})
}

func TestWhenASessionIsOpen(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		now := s.Clock.Ms()
		r := newRoomWith(t, s, c, Settings{Code: "later", OpensAt: now + 60_000, ClosesAt: now + 3_600_000})
		enter := func() string {
			_, code := r.enter(entering{Key: id.Random()})
			return code
		}
		// "open" by a host means now, so set the time again.
		in, err := settingsOf(r)
		r.must(err)
		in.OpensAt = now + 60_000
		r.must(r.svc.Change(background, r.may, r.session, in, ""))
		if got := enter(); got != "session_soon" {
			t.Error(got)
		}
		c.Add(time.Minute)
		if got := enter(); got != "" {
			t.Error(got)
		}
		g := r.guest("")
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		c.Add(time.Hour)
		if got := enter(); got != "session_ended" {
			t.Error(got)
		}
		r.later(0)
		if state := g.state(); state.Session.State != "ended" || state.of(poll).State != "locked" {
			t.Errorf("%s", pack(state))
		}
		// The code is free again for another session, and still says what became of this one until then.
		var found Found
		_, b := r.call("GET", "/live/v1/find/later", nil, nil)
		if r.must(json.Unmarshal(b, &found)); found.State != "ended" {
			t.Errorf("%s", b)
		}
		if _, err := r.svc.Clean(background); err != nil {
			t.Fatal(err)
		}
		next, err := r.svc.Create(background, r.may, Settings{Name: "Next", Code: "later"}, "")
		r.must(err)
		if status, _ := r.call("GET", "/live/v1/find/later", nil, nil); status != 200 {
			t.Error("a draft hides the session that had the code before")
		}
		r.must(r.svc.Do(background, r.may, next.ID, Control{Do: "open"}, ""))
		_, b = r.call("GET", "/live/v1/find/later", nil, nil)
		if r.must(json.Unmarshal(b, &found)); found.Session != next.ID {
			t.Errorf("%s", b)
		}
		// Opening the old one again gives it another code.
		r.do(Control{Do: "open"})
		if h := r.host(); h.Session.Code == "later" || h.Session.State != "open" {
			t.Errorf("%+v", h.Session)
		}
		r.write(func(tx *store.Tx) error {
			return tx.MustChange(`UPDATE projects SET status = 'archived' WHERE id = ?`, r.project)
		})
		r.serve()
		if status, b := g.call("GET", "/state", nil); status != http.StatusNotFound {
			t.Errorf("an archived project: %d %s", status, b)
		}
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "end"}, ""), "project_archived")
	})
}

func settingsOf(r *room) (out Settings, err error) {
	return out, r.s.DB.Read(background, func(t *store.Tx) error {
		l, err := t.LiveSession(r.session)
		if err == nil {
			out, err = r.svc.SettingsOf(l, true)
		}
		return err
	})
}

func TestAFullSession(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	r.svc.Most = 3
	var in sync.WaitGroup
	codes := make([]string, 10)
	for i := range codes {
		in.Go(func() { _, codes[i] = r.enter(entering{Key: id.Random()}) })
	}
	in.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, append(slices.Repeat([]string{""}, 3), slices.Repeat([]string{"session_full"}, 7)...)) {
		t.Error(codes)
	}
}

// What somebody loses who puts the server back as it was, and whether there is anything to lose at all.
func TestAnswersThatABackupIsFor(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		check := func(when string, since int64, any bool, sessions int) {
			t.Helper()
			r.read(func(tx *store.Tx) error {
				yes, err := tx.AnyAnswers()
				n, err2 := tx.SessionsSince(since)
				if yes != any || n != sessions {
					t.Errorf("%s: %v, %d", when, yes, n)
				}
				return errors.Join(err, err2)
			})
		}
		check("nobody has joined", 0, false, 0)
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		if got := r.guest("").send("answer", stars, Value{Step: 4}); got != "taken" {
			t.Fatal(got)
		}
		check("somebody has answered", 0, true, 1)
		check("it is still open later", s.Clock.Ms()+3_600_000, true, 1)
		r.do(Control{Do: "end"})
		check("it has ended now", s.Clock.Ms(), true, 1)
		check("it ended before", s.Clock.Ms()+1, true, 0)
		c.Add(100 * 24 * time.Hour)
		if n, err := r.svc.Clean(background); err != nil || n == 0 {
			t.Fatal(n, err)
		}
		check("only totals are left", 0, true, 1)
	})
}

func TestAnswers(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		g := r.guest("")
		os, three := optionsOf("Tap", "Well", "River"), optionsOf("A", "B", "C")
		a, b, d := os[0].ID, os[1].ID, os[2].ID
		one := r.live(Draft{Kind: Choice, Title: "Where from?", Content: Content{Options: os}})
		many := r.live(Draft{Kind: Choice, Title: "Where from?", Content: Content{Options: os, Min: 2, Max: 3, Other: true}})
		words := r.live(Draft{Kind: Words, Title: "In one word?", Content: Content{Length: 5, Entries: 2}})
		stars := r.live(Draft{Kind: Rating, Title: "How was it?"})
		rank := r.live(Draft{Kind: Ranking, Title: "What first?", Content: Content{Options: three, Rank: 2}})
		part := []string{id.Random(), id.Random(), id.Random()}
		survey := r.live(Draft{Kind: Survey, Title: "About today", Content: Content{Parts: []Part{
			{ID: part[0], Kind: Rating, Title: "Room", Needed: true}, {ID: part[1], Kind: Text, Title: "What else?", Content: Content{Length: 10}}, {ID: part[2], Kind: Choice, Title: "Again?", Content: Content{Options: three}},
		}}})
		draft := r.add(Draft{Kind: Rating, Title: "Later"})
		step := func(n int) Value { return Value{Step: n} }
		for _, x := range []struct {
			to    string
			value any
			want  string
		}{
			{one, Value{Options: []string{a}}, "taken"}, {one, Value{Options: []string{a, b}}, "value_invalid"}, {one, Value{}, "value_invalid"}, {one, Value{Options: []string{"x"}}, "value_invalid"},
			{one, Value{Options: []string{a}, Other: "Rain"}, "value_invalid"}, {one, say{"options": []string{a}, "colour": "red"}, "value_invalid"},
			{many, Value{Options: []string{a}}, "value_invalid"}, {many, Value{Options: []string{a, a}}, "value_invalid"}, {many, Value{Options: []string{a, b, d}, Other: "Rain"}, "value_invalid"},
			{many, Value{Options: []string{a}, Other: strings.Repeat("ক", 201)}, "too_long"}, {many, Value{Options: []string{d}, Other: " Rain "}, "taken"},
			{words, Value{Words: []string{"water", " ", "road"}}, "taken"}, {words, Value{Words: []string{"waters"}}, "too_long"}, {words, Value{Words: []string{"a", "b", "c"}}, "too_many"}, {words, Value{Words: []string{" "}}, "value_invalid"},
			{stars, step(5), "taken"}, {stars, step(6), "value_invalid"}, {stars, step(0), "value_invalid"},
			{rank, Value{Order: []string{three[1].ID, three[0].ID}}, "taken"}, {rank, Value{Order: []string{three[1].ID, three[1].ID}}, "value_invalid"}, {rank, Value{Order: []string{three[0].ID, three[1].ID, three[2].ID}}, "value_invalid"},
			{survey, Value{Parts: map[string]Value{part[0]: step(3), part[1]: {Text: "Fine\nindeed"}}}, "too_long"}, {survey, Value{Parts: map[string]Value{part[1]: {Text: "Fine"}}}, "value_invalid"},
			{survey, Value{Parts: map[string]Value{part[0]: step(3), part[1]: {Text: "Fine"}}}, "taken"}, {survey, Value{Parts: map[string]Value{part[0]: step(3), one: step(1)}}, "value_invalid"},
			{draft, step(1), "gone"}, {id.Random(), step(1), "gone"},
		} {
			if got := g.send("answer", x.to, x.value); got != x.want {
				t.Errorf("%s to %s: %s, want %s", pack(x.value), x.to, got, x.want)
			}
			c.Add(time.Second)
		}
		r.later(time.Second)
		h := r.host()
		for i, want := range map[string]string{
			one:   fmt.Sprintf(`{"people":1,"votes":{%q:1,%q:0,%q:0}}`, a, b, d),
			many:  fmt.Sprintf(`{"people":1,"votes":{%q:0,%q:0,%q:1},"other":1}`, a, b, d),
			words: `{"people":1,"words":[{"text":"road","n":1},{"text":"water","n":1}]}`,
			stars: `{"people":1,"votes":{"1":0,"2":0,"3":0,"4":0,"5":1},"mean":5}`,
			rank:  fmt.Sprintf(`{"people":1,"points":{%q:2,%q:3,%q:0}}`, three[0].ID, three[1].ID, three[2].ID),
			survey: fmt.Sprintf(`{"people":1,"parts":{%q:{"people":1,"votes":{"1":0,"2":0,"3":1,"4":0,"5":0},"mean":3},%q:{"people":1},%q:{"people":0,"votes":{%q:0,%q:0,%q:0}}}}`,
				part[0], part[1], part[2], three[0].ID, three[1].ID, three[2].ID),
		} {
			totals := *h.of(i).Totals
			totals.Changed = 0 // when somebody wrote, which TestHostsHearOfNewWords looks at
			for id, p := range totals.Parts {
				p.Changed = 0
				totals.Parts[id] = p
			}
			if got := pack(totals); !same(got, []byte(want)) {
				t.Errorf("%s:\n got %s\nwant %s", h.of(i).Kind, got, want)
			}
		}
		if g.send("clear", stars, nil) != "taken" || g.send("clear", one, nil) != "taken" {
			t.Error("an answer cannot be taken back")
		}
		r.later(time.Second)
		if h := r.host(); h.of(stars).Totals.People != 0 {
			t.Errorf("%+v", h.of(stars).Totals)
		}
		if as := *g.state().Me.Answers; len(as) != 4 {
			t.Errorf("%v", as)
		}
	})
}

func same(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func TestLateAnswers(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		g := r.guest("")
		stops := map[string]func(string){
			"lock": func(i string) { r.do(Control{Do: "lock", Interaction: i}) }, "close": func(i string) { r.do(Control{Do: "close", Interaction: i}) },
			"end": func(string) { r.do(Control{Do: "end"}) },
		}
		for _, how := range []string{"lock", "close", "end"} {
			poll := r.live(Draft{Kind: Rating, Title: how})
			c.Add(time.Minute)
			stops[how](poll)
			c.Add(29 * time.Second)
			if got := g.send("answer", poll, Value{Step: 4}); got != "taken" {
				t.Errorf("%s, 29 seconds later: %s", how, got)
			}
			c.Add(2 * time.Second)
			if got := g.send("answer", poll, Value{Step: 5}); got != "late" {
				t.Errorf("%s, 31 seconds later: %s", how, got)
			}
			r.later(time.Second)
			if h := r.host(); h.of(poll).Totals.Votes["4"] != 1 || h.of(poll).Totals.People != 1 {
				t.Errorf("%s: %+v", how, h.of(poll).Totals)
			}
		}
	})
}

// TestNothingIsCountedTwice sends everything again and again, at the same moment, in pieces, and to a server
// that has just started.
func TestNothingIsCountedTwice(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		poll := r.live(Draft{Kind: Rating, Title: "How was it?"})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?", Content: Content{Reactions: true}})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true}})
		host := r.guest("")
		idea, asked := host.write(ideas, "More trees"), host.write(questions, "When is lunch?")
		const crowd = 20
		var all sync.WaitGroup
		for range crowd {
			g := r.guest("")
			key := g.token
			events := []Event{g.event("answer", poll, Value{Step: 3}), g.event("item", ideas, say{"item": id.Random(), "text": "Shade"}), g.event("react", idea, say{"reaction": "heart"}),
				g.event("vote", asked, say{"vote": 1}), g.event("answer", poll, Value{Step: 4})}
			for range 3 {
				all.Go(func() {
					for _, got := range g.post(events...) {
						if got.Result != "taken" && got.Result != "same" && got.Result != "old" {
							t.Errorf("%+v", got)
						}
					}
				})
			}
			if g.token != key {
				t.Fatal("another participant")
			}
			all.Go(func() {
				for _, e := range events {
					if got := g.post(e)[0]; got.Result == "refused" {
						t.Errorf("%+v", got)
					}
				}
			})
			defer func() {
				for _, got := range g.post(events...) {
					if got.Result != "same" && got.Result != "old" {
						t.Errorf("after the server has started again: %+v", got)
					}
				}
			}()
		}
		all.Wait()
		check := func(when string) {
			t.Helper()
			r.later(time.Second)
			h := r.host()
			if got := h.of(poll).Totals; got.People != crowd || got.Votes["4"] != crowd || got.Votes["3"] != 0 {
				t.Errorf("%s: %+v", when, got)
			}
			if got := h.of(ideas).Totals; got.People != crowd+1 || got.Items != crowd+1 {
				t.Errorf("%s: %+v", when, got)
			}
			if got := r.hostList(ideas, "sort=liked").Items[0]; got.Text != "More trees" || got.Reactions["heart"] != crowd {
				t.Errorf("%s: %+v", when, got)
			}
			if got := r.hostList(questions, "").Items[0]; got.Up != crowd {
				t.Errorf("%s: %+v", when, got)
			}
		}
		check("at first")
		r.serve()
		check("after the server has started again")
	})
}

// The vote or the answer with the highest number stays, however they arrive.
func TestVotes(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true, Voting: true, Down: true}})
		texts := r.live(Draft{Kind: Text, Title: "Thoughts?"})
		author, g := r.guest(""), r.guest("")
		asked, thought := author.write(questions, "When is lunch?"), author.write(texts, "Good")
		up, down, none := g.event("vote", asked, say{"vote": 1}), g.event("vote", asked, say{"vote": -1}), g.event("vote", asked, say{"vote": 0})
		for i, e := range []struct {
			event    Event
			want     string
			up, down int64
		}{{down, "taken", 0, 1}, {up, "old", 0, 1}, {down, "same", 0, 1}, {none, "taken", 0, 0}, {down, "old", 0, 0}} {
			if got := g.post(e.event)[0]; got.Result != e.want {
				t.Errorf("%d: %+v", i, got)
			}
			r.later(time.Second)
			if q := r.hostList(questions, "").Items[0]; q.Up != e.up || q.Down != e.down {
				t.Errorf("%d: %+v", i, q)
			}
		}
		for i, x := range []struct {
			who                *guest
			kind, target, want string
			value              any
		}{
			{author, "vote", asked, "value_invalid", say{"vote": 1}}, {g, "vote", asked, "value_invalid", say{"vote": 2}}, {g, "react", asked, "value_invalid", say{"reaction": "heart"}},
			{g, "vote", thought, "value_invalid", say{"vote": 1}}, {g, "react", thought, "not_open", say{"reaction": "heart"}}, {g, "react", thought, "value_invalid", say{"reaction": "bomb"}},
			{g, "vote", id.Random(), "gone", say{"vote": 1}},
		} {
			if got := x.who.send(x.kind, x.target, x.value); got != x.want {
				t.Errorf("%d: %s, want %s", i, got, x.want)
			}
		}
		r.do(Control{Do: "stop_votes", Interaction: questions})
		if got := g.send("vote", asked, say{"vote": 1}); got != "not_open" {
			t.Errorf("voting is closed: %s", got)
		}
		r.do(Control{Do: "take_votes", Interaction: questions})
		r.do(Control{Do: "stop_questions", Interaction: questions})
		if got := g.send("item", questions, say{"item": id.Random(), "text": "And tea?"}); got != "not_open" {
			t.Errorf("asking is closed: %s", got)
		}
		if got := g.send("vote", asked, say{"vote": 1}); got != "taken" {
			t.Error(got)
		}
		r.must(r.items("answered", asked))
		if got := g.send("vote", asked, say{"vote": 0}); got != "not_open" {
			t.Errorf("it was answered: %s", got)
		}
	})
}

func TestQuiz(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{MinShown: 1})
		first, second := optionsOf("20 seconds", "5 seconds"), optionsOf("Before eating", "After eating", "After the toilet")
		first[0].Correct, second[0].Correct, second[2].Correct = true, true, true
		part := []string{id.Random(), id.Random()}
		quiz := r.add(Draft{Kind: Quiz, Title: "Clean hands", Content: Content{Speed: true, Board: "each", Parts: []Part{
			{ID: part[0], Title: "How long?", Content: Content{Options: first}}, {ID: part[1], Title: "When?", Seconds: 10, Content: Content{Options: second}},
		}}})
		karim, sima, late, screen := r.guest("Karim"), r.guest("Sima"), r.guest("Late"), r.screen()
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "ask", Interaction: quiz, N: 1}, ""), "live_step")
		r.do(Control{Do: "start", Interaction: quiz})
		see := func(g *guest) *Interaction { return g.state().of(quiz) }
		for _, g := range []*guest{karim, screen} {
			if q := see(g); q.Step.Phase != "wait" || q.Step.Of != 2 || len(q.Content.Parts) != 0 || strings.Contains(string(pack(g.state())), "How long?") {
				t.Errorf("a question is there before it is asked: %s", pack(q))
			}
		}
		if got := karim.quizzed(quiz, part[0], 0, first[0].ID); got != "not_open" {
			t.Errorf("an answer before the question: %s", got)
		}
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		q := see(karim)
		if q.Step.Phase != "ask" || q.Step.N != 1 || q.Step.EndsAt-q.Step.StartedAt != 20_000 || len(q.Content.Parts) != 1 || q.Content.Parts[0].Max != 1 || strings.Contains(string(pack(q)), "correct") {
			t.Errorf("%s", pack(q))
		}
		c.Add(4 * time.Second)
		if got := karim.quizzed(quiz, part[0], 4000, first[0].ID); got != "taken" {
			t.Error(got)
		}
		if got := karim.quizzed(quiz, part[0], 0, first[1].ID); got != "answered" {
			t.Errorf("a second answer: %s", got)
		}
		if got := karim.send("clear", quiz, nil); got != "value_invalid" {
			t.Errorf("taking the answer back: %s", got)
		}
		c.Add(4 * time.Second)
		if got := sima.quizzed(quiz, part[0], 0, first[0].ID); got != "taken" { // says that it took no time
			t.Error(got)
		}
		if got := sima.quizzed(quiz, part[1], 0, second[0].ID); got != "not_open" {
			t.Errorf("a question that is still to come: %s", got)
		}
		r.later(time.Second)
		if q := see(screen); q.Totals.People != 2 || q.Totals.Votes != nil {
			t.Errorf("while the question is on: %s", pack(q.Totals))
		}
		if q := see(karim); q.Totals != nil {
			t.Errorf("while the question is on: %s", pack(q.Totals))
		}
		if q := r.host().of(quiz); q.Totals.Parts[part[0]].Votes[first[0].ID] != 2 {
			t.Errorf("%s", pack(q.Totals))
		}
		if mine := (*karim.state().Me.Quiz)[quiz]; mine.Points != 0 {
			t.Errorf("the points tell the answer before it is shown: %+v", mine)
		}
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "answer", Interaction: quiz}, ""), "live_step")
		r.later(11 * time.Second) // one second to go is over
		if q := see(karim); q.Step.Phase != "stop" {
			t.Errorf("%+v", q.Step)
		}
		c.Add(3 * time.Second)
		if got := late.quizzed(quiz, part[0], 100, first[0].ID); got != "late" {
			t.Errorf("three seconds after the end: %s", got)
		}
		r.do(Control{Do: "answer", Interaction: quiz})
		q = see(karim)
		if q.Step.Phase != "answer" || !q.Content.Parts[0].Options[0].Correct || q.Totals.Votes[first[0].ID] != 2 {
			t.Errorf("%s", pack(q))
		}
		// 1000 - 500 × 4 ÷ 20 = 900; Sima's page said 0, the server allows 1.5 seconds less than its 8.
		if mine := (*karim.state().Me.Quiz)[quiz]; !reflect.DeepEqual(mine, MyQuiz{Points: 900, Place: 1, Of: 2, Right: 1, N: 1, Last: &MyLast{true, 900}}) {
			t.Errorf("%s", pack(mine))
		}
		if mine := (*sima.state().Me.Quiz)[quiz]; mine.Points != 838 || mine.Place != 2 {
			t.Errorf("%s", pack(mine))
		}
		if mine, there := (*late.state().Me.Quiz)[quiz]; there {
			t.Errorf("who has answered nothing has a place: %+v", mine)
		}
		r.do(Control{Do: "board", Interaction: quiz})
		if q := see(screen); !reflect.DeepEqual(q.Totals.Board, []Place{{1, "Karim", 900}, {2, "Sima", 838}}) {
			t.Errorf("%s", pack(q.Totals))
		}
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "ask", Interaction: quiz, N: 1}, ""), "live_step")
		r.do(Control{Do: "ask", Interaction: quiz, N: 2})
		if got := late.quizzed(quiz, part[0], 100, first[0].ID); got != "late" {
			t.Errorf("an answer to the question before: %s", got)
		}
		if q := see(karim); q.Content.Parts[0].Max != 3 {
			t.Errorf("%s", pack(q.Content))
		}
		if got := karim.quizzed(quiz, part[1], 500, second[0].ID); got != "taken" { // only one of two
			t.Error(got)
		}
		if got := sima.quizzed(quiz, part[1], 0, second[2].ID, second[0].ID); got != "taken" {
			t.Error(got)
		}
		r.do(Control{Do: "stop", Interaction: quiz})
		c.Add(3 * time.Second)
		r.do(Control{Do: "answer", Interaction: quiz})
		r.do(Control{Do: "final", Interaction: quiz})
		r.serve() // nothing of it is only in memory
		if mine := (*sima.state().Me.Quiz)[quiz]; !reflect.DeepEqual(mine, MyQuiz{Points: 1838, Place: 1, Of: 2, Right: 2, N: 2, Last: &MyLast{true, 1000}}) {
			t.Errorf("%s", pack(mine))
		}
		if q := see(karim); q.Step.Phase != "final" || len(q.Content.Parts) != 0 || len(q.Totals.Board) != 2 || q.Totals.Board[0].Name != "Sima" {
			t.Errorf("%s", pack(q))
		}
		r.must(r.svc.Clear(background, r.may, r.session, quiz, ""))
		if q := see(karim); q.Step.Phase != "wait" {
			t.Errorf("%s", pack(q))
		}
		if me := karim.state().Me; len(*me.Quiz) != 0 || len(*me.Answers) != 0 {
			t.Errorf("%s", pack(me))
		}
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
	})
}
