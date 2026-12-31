// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"bytes"
	"encoding/csv"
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

func TestDrafts(t *testing.T) {
	two := []Option{{Text: "A"}, {Text: "B"}}
	right := []Option{{Text: "A", Correct: true}, {Text: "B"}}
	same := id.Random()
	for i, x := range []struct {
		d    Draft
		want string // the field and what is wrong with it
	}{
		{Draft{Kind: "dance", Title: "x"}, "content.kind: choice"},
		{Draft{Kind: Rating}, "title: required"},
		{Draft{Kind: Rating, Title: strings.Repeat("ক", 301)}, "title: length"},
		{Draft{Kind: Rating, Title: "a\x00"}, "title: text_invalid"},
		{Draft{Kind: Rating, Title: "x", Results: "maybe"}, "results: choice"},
		{Draft{Kind: Rating, Title: "x", Content: Content{Steps: 11}}, "content.steps: range"},
		{Draft{Kind: Rating, Title: "x", Content: Content{Steps: 7, Look: "faces"}}, "content.steps: range"},
		{Draft{Kind: Rating, Title: "x", Content: Content{Options: two}}, "content.options: not_available"},
		{Draft{Kind: Choice, Title: "x", Content: Content{Options: two[:1]}}, "content.options: options_count"},
		{Draft{Kind: Choice, Title: "x", Content: Content{Options: []Option{{Text: "A"}, {Text: " "}}}}, "content.options.1.text: required"},
		{Draft{Kind: Choice, Title: "x", Content: Content{Options: []Option{{ID: same, Text: "A"}, {ID: same, Text: "B"}}}}, "content.options.1.id: invalid"},
		{Draft{Kind: Choice, Title: "x", Content: Content{Options: two, Max: 3}}, "content.max: range"},
		{Draft{Kind: Choice, Title: "x", Content: Content{Options: two, Max: 3, Other: true}}, ""},
		{Draft{Kind: Choice, Title: "x", Content: Content{Options: two, Min: 2, Max: 1}}, "content.min: range"},
		{Draft{Kind: Ranking, Title: "x", Content: Content{Options: right}}, "content.options.0.correct: not_available"},
		{Draft{Kind: Ranking, Title: "x", Content: Content{Options: two, Rank: 3}}, "content.rank: range"},
		{Draft{Kind: Words, Title: "x", Content: Content{Entries: 11}}, "content.entries: range"},
		{Draft{Kind: Text, Title: "x", Content: Content{Length: 2001}}, "content.length: range"},
		{Draft{Kind: Quiz, Title: "x"}, "content.parts: parts_count"},
		{Draft{Kind: Quiz, Title: "x", Content: Content{Parts: []Part{{Title: "?", Content: Content{Options: two}}}}}, "content.parts.0.options: correct_needed"},
		{Draft{Kind: Quiz, Title: "x", Content: Content{Parts: []Part{{Title: "?", Seconds: 4, Content: Content{Options: right}}}}}, "content.parts.0.seconds: range"},
		{Draft{Kind: Quiz, Title: "x", Content: Content{Parts: []Part{{Title: "?", Content: Content{Options: right}}}}}, ""},
		{Draft{Kind: Survey, Title: "x", Content: Content{Parts: []Part{{Kind: Quiz, Title: "?"}}}}, "content.parts.0.kind: choice"},
		{Draft{Kind: Survey, Title: "x", Content: Content{Parts: []Part{{Kind: Rating, Title: "?"}, {Kind: Choice, Title: "?", Content: Content{Options: right}}}}}, "content.parts.1.options: not_available"},
		{Draft{Kind: Survey, Title: "x", Content: Content{Parts: []Part{{Kind: Rating, Title: "?"}, {Kind: Text, Title: "?"}}}}, ""},
		{Draft{Kind: Ideas, Title: "x", Content: Content{Groups: []Label{{Name: ""}}}}, "content.groups.0.name: required"},
		{Draft{Kind: Questions, Title: "x", Content: Content{Replies: "some"}}, "content.replies: choice"},
	} {
		x.d.Content = clone(x.d.Content)
		got := ""
		if err := x.d.tidy(); err != nil {
			got = err.Error()
		}
		if got != x.want {
			t.Errorf("%d, %s: %q, want %q", i, x.d.Kind, got, x.want)
		}
	}
	d := Draft{Kind: Choice, Title: "  Which   one? ", Content: Content{Options: clone(Content{Options: two}).Options}}
	if err := d.tidy(); err != nil || d.Title != "Which one?" || d.Results != "shown" || d.Content.Max != 1 || d.Content.Figures != "percent" || !id.Valid(d.Content.Options[1].ID) {
		t.Errorf("%v %+v", err, d)
	}
}

func clone(c Content) Content {
	c.Options, c.Parts, c.Groups = slices.Clone(c.Options), slices.Clone(c.Parts), slices.Clone(c.Groups)
	for i := range c.Parts {
		c.Parts[i].Options = slices.Clone(c.Parts[i].Options)
	}
	return c
}

func TestSettings(t *testing.T) {
	for want, s := range map[string]Settings{
		"name: required": {}, "code: live_code": {Name: "x", Code: "-a-"}, "passcode: live_passcode": {Name: "x", Passcode: "123"}, "closes_at: live_times": {Name: "x", OpensAt: 10, ClosesAt: 5},
		"names: choice": {Name: "x", Names: "all"}, "min_shown: range": {Name: "x", MinShown: 51}, "keep_days: range": {Name: "x", KeepDays: 4000}, "language: choice": {Name: "x", Language: "fr"}, "theme: choice": {Name: "x", Theme: "pink"},
		"links.0.url: live_link": {Name: "x", Links: []Link{{"Map", "http://example.org"}}}, "links.0.text: required": {Name: "x", Links: []Link{{"", "https://example.org"}}}, "blocked: live_blocked": {Name: "x", Blocked: []string{"?!"}},
	} {
		if err := s.tidy(); err == nil || err.Error() != want {
			t.Errorf("%v, want %q", err, want)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "https://", "https://a:b@example.org", "//example.org", "data:text/html,x"} {
		s := Settings{Name: "x", Links: []Link{{"Map", bad}}}
		if s.tidy() == nil {
			t.Errorf("%q was taken as a link", bad)
		}
	}
	s := Settings{Name: " Water  day ", Code: "Water Day", Blocked: []string{" rat", "rat", ""}, Names: "off"}
	if err := s.tidy(); err != nil || s.Name != "Water day" || s.Code != "waterday" || len(s.Blocked) != 1 || s.MinShown != 5 || s.KeepDays != 90 {
		t.Errorf("%v %+v", err, s)
	}
}

func TestHosting(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{Code: "today"})
		_, err := r.svc.Create(background, r.may, Settings{Name: "x", Code: "TODAY"}, "")
		r.fails(err, "code: live_code_taken")
		second, err := r.svc.Create(background, r.may, Settings{Name: "x"}, "")
		r.must(err)
		if len(second.Code) != 6 {
			t.Errorf("%q", second.Code)
		}
		r.fails(r.svc.Change(background, r.may, second.ID, Settings{Name: "x", Code: "today"}, ""), "code: live_code_taken")
		r.fails(r.svc.Do(background, r.may, second.ID, Control{Do: "end"}, ""), "live_step")

		picture, err := r.svc.AddPicture(background, r.may, r.session, strings.NewReader("\x89PNG\r\n\x1a\n and more"), "")
		r.must(err)
		_, err = r.svc.AddPicture(background, r.may, r.session, strings.NewReader("<svg xmlns='http://www.w3.org/2000/svg'><script/></svg>"), "")
		r.fails(err, "live_picture_type")
		os := optionsOf("A", "B")
		os[0].Picture = picture
		d := Draft{Kind: Choice, Title: "Which?", Picture: picture, Content: Content{Options: os}}
		_, err = r.svc.Add(background, r.may, second.ID, d, "")
		r.fails(err, "picture: invalid") // it is one of another session
		poll := r.live(d)
		g := r.guest("")
		if status, b := r.call("GET", "/live/v1/pictures/"+picture, nil, nil); status != http.StatusOK || !bytes.HasPrefix(b, []byte("\x89PNG")) {
			t.Errorf("%d %q", status, b)
		}
		g.send("answer", poll, Value{Options: []string{os[0].ID}})
		r.later(time.Second)

		// With answers there, only what leaves them as they are can change.
		d.Content.Options = append(optionsOf("0"), d.Content.Options...)
		d.Content.Options[1].Text = "A, of course"
		r.must(r.svc.Edit(background, r.may, r.session, poll, d, ""))
		if got := g.state().of(poll).Content.Options; len(got) != 3 || got[1].Text != "A, of course" {
			t.Errorf("%+v", got)
		}
		fewer := d
		fewer.Content.Options = d.Content.Options[:2]
		r.fails(r.svc.Edit(background, r.may, r.session, poll, fewer, ""), "live_has_answers")
		marked := d
		marked.Content.Options = slices.Clone(d.Content.Options)
		marked.Content.Options[1].Correct = true
		r.fails(r.svc.Edit(background, r.may, r.session, poll, marked, ""), "live_has_answers")
		r.must(r.svc.Clear(background, r.may, r.session, poll, ""))
		r.must(r.svc.Edit(background, r.may, r.session, poll, fewer, ""))
		r.fails(r.svc.Edit(background, r.may, r.session, poll, Draft{Kind: Rating, Title: "x"}, ""), "kind: choice")

		questions := r.add(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true}})
		_, err = r.svc.Add(background, r.may, r.session, Draft{Kind: Questions, Title: "Questions"}, "")
		r.fails(err, "live_questions_once")
		r.must(r.svc.Order(background, r.may, r.session, []string{questions, poll}, ""))
		if h := r.host(); h.of(questions).Position != 1 || h.of(poll).Position != 2 {
			t.Errorf("%s", pack(h.Interactions))
		}
		r.fails(r.svc.Order(background, r.may, r.session, []string{poll, poll}, ""), "ids: invalid")

		// Starting one alone closes the others, but not the questions.
		r.do(Control{Do: "start", Interaction: questions})
		next := r.add(Draft{Kind: Rating, Title: "Next"})
		r.do(Control{Do: "start", Interaction: next, Alone: true})
		h := r.host()
		if h.of(poll).State != "closed" || h.of(questions).State != "live" || h.of(next).State != "live" || h.Session.Focus != next {
			t.Errorf("%s", pack(h))
		}
		r.do(Control{Do: "focus", Interaction: poll})
		if h := r.host(); h.of(poll).State != "locked" || h.Session.Focus != poll {
			t.Errorf("%s", pack(h))
		}
		r.do(Control{Do: "focus"})
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "sing", Interaction: next}, ""), "do: choice")
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "lock", Interaction: id.Random()}, ""), "not found")

		copied, err := r.svc.Copy(background, r.may, r.session, "Again", "")
		r.must(err)
		r.read(func(tx *store.Tx) error {
			is, err := tx.LiveInteractions(copied.ID)
			if len(is) != 3 || is[1].Picture == picture || is[1].Picture == "" || is[1].State != "draft" || strings.Contains(string(is[1].Content), picture) {
				t.Errorf("%+v", is)
			}
			return err
		})
		if copied.Code == "today" || copied.State != "draft" || copied.Name != "Again" {
			t.Errorf("%+v", copied)
		}

		r.must(r.svc.Remove(background, r.may, r.session, next, ""))
		if r.host().of(next) != nil {
			t.Error("it is still there")
		}
		g.write(questions, "Is it over?")
		r.must(r.svc.Delete(background, r.may, r.session, ""))
		if status, _ := r.call("GET", "/live/v1/pictures/"+picture, nil, nil); status != http.StatusNotFound {
			t.Error(status)
		}
		r.read(func(tx *store.Tx) error {
			for table, want := range map[string]int{"live_people": 0, "live_items": 0, "live_answers": 0, "live_interactions": 3, "live_sessions": 2, "live_pictures": 1, "live_screens": 0} {
				var n int
				if err := tx.Row(`SELECT COUNT(*) FROM `+table, nil, &n); err != nil {
					return err
				}
				if n != want {
					t.Errorf("%s: %d rows, want %d", table, n, want)
				}
			}
			return nil
		})
	})
}

// table reads an export as people get it.
func (r *room) table(what string) [][]string {
	r.t.Helper()
	e, err := r.svc.Export(background, r.may, r.session, what, "csv", "")
	r.must(err)
	var b bytes.Buffer
	r.must(e.Write(&b))
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), "\ufeff"))).ReadAll()
	r.must(err)
	return rows
}

func TestExport(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		os := optionsOf("Tap", "Well")
		os[0].Correct = true
		part := id.Random()
		poll := r.live(Draft{Kind: Choice, Title: "Where from?", Content: Content{Options: os[:2], Other: true}})
		words := r.live(Draft{Kind: Words, Title: "One word?"})
		stars := r.live(Draft{Kind: Rating, Title: "How was it?", Content: Content{Steps: 2}})
		quiz := r.live(Draft{Kind: Quiz, Title: "Quiz", Content: Content{Parts: []Part{{ID: part, Title: "Safe?", Content: Content{Options: os}}}}})
		questions := r.live(Draft{Kind: Questions, Title: "Questions", Content: Content{Asking: true}})
		karim, nameless := r.guest("Karim"), r.guest("")
		karim.send("answer", poll, Value{Options: []string{os[0].ID}})
		nameless.send("answer", poll, Value{Other: "=1+1"})
		nameless.send("answer", stars, Value{Step: 2})
		karim.send("answer", words, Value{Words: []string{"water", "road"}})
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		karim.quizzed(quiz, part, 0, os[0].ID)
		karim.write(questions, "Who pays?")
		karim.send("item", questions, say{"item": id.Random(), "text": "Who really pays?", "named": false})
		nameless.write(questions, "When?")
		c.Add(30 * time.Second)
		r.do(Control{Do: "answer", Interaction: quiz})

		if got := fmt.Sprint(r.table("polls")); got != "[[No. Interaction Kind Question Answer Correct Votes Percent of participants Average Participants]"+
			" [1 Where from? choice  Tap yes 1 50  2] [1 Where from? choice  Well  0 0  2] [1 Where from? choice  (other)  1 50  2]"+
			" [2 One word? words  road  1 100  1] [2 One word? words  water  1 100  1] [3 How was it? rating  1  0 0 2 1] [3 How was it? rating  2  1 100 2 1]"+
			" [4 Quiz quiz Safe? Tap yes 1 100  1] [4 Quiz quiz Safe? Well  0 0  1] [5 Questions questions       2]]" {
			t.Error(got)
		}
		byName := map[string][]string{}
		for _, row := range r.table("answers")[1:] {
			byName[row[1]] = row[2:]
		}
		if got := byName["Karim"]; !slices.Equal(got, []string{"Tap", "water; road", "", "Tap"}) {
			t.Errorf("%q", got)
		}
		if got := byName[""]; got[0] != "'=1+1" && got[0] != "=1+1" || got[2] != "2" {
			t.Errorf("%q", got)
		} else if got[0] == "=1+1" {
			t.Error("a spreadsheet would work out what a participant wrote")
		}
		entries := map[string][]string{}
		for _, row := range r.table("entries")[1:] {
			entries[row[5]] = row
		}
		if got := entries["Who pays?"]; got[6] == "" || got[7] != "Karim" || got[8] == "" {
			t.Errorf("with a name: %q", got)
		}
		if got := entries["Who really pays?"]; got[6] != "" || got[7] != "" || got[8] != "" {
			t.Errorf("the author did not want to be named: %q", got)
		}
		if got := entries["When?"]; got[6] == "" || got[7] != "" || got[8] != "" {
			t.Errorf("without a name: %q", got)
		}
		if got := r.table("quiz"); len(got) != 2 || got[1][2] != "1" || got[1][4] != "Karim" || got[1][5] != "1000" {
			t.Errorf("%q", got)
		}
		if got := r.table("people"); len(got) != 3 {
			t.Errorf("%q", got)
		}
		all := ""
		for _, what := range Exports {
			all += fmt.Sprint(r.table(what))
		}
		r.read(func(tx *store.Tx) error {
			ps, err := tx.LivePeople(r.session)
			for _, p := range ps {
				if strings.Contains(all, p.ID) || strings.Contains(all, p.Token) {
					t.Error("the ID of a participant is in an export")
				}
			}
			return err
		})
		for _, format := range []string{"csv", "xlsx"} {
			e, err := r.svc.Export(background, r.may, r.session, "all", format, "")
			r.must(err)
			var b bytes.Buffer
			if r.must(e.Write(&b)); !bytes.HasPrefix(b.Bytes(), []byte("PK")) {
				t.Errorf("%s: %q is no file with several tables", format, e.Name)
			}
		}
		_, err := r.svc.Export(background, r.may, r.session, "everything", "csv", "")
		r.fails(err, "not found")
		_, err = r.svc.Export(background, r.may, r.session, "polls", "pdf", "")
		r.fails(err, "format: choice")
	})
}

// TestKeeping: after the days a host has chosen only totals are left.
func TestKeeping(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoomWith(t, s, c, Settings{KeepDays: 2, ClosesAt: s.Clock.Ms() + 3_600_000})
		os := optionsOf("Tap", "Well")
		os[0].Correct = true
		part := id.Random()
		poll := r.live(Draft{Kind: Choice, Title: "Where from?", Content: Content{Options: os}})
		words := r.live(Draft{Kind: Words, Title: "One word?"})
		quiz := r.live(Draft{Kind: Quiz, Title: "Quiz", Content: Content{Parts: []Part{{ID: part, Title: "Safe?", Content: Content{Options: os}}}}})
		ideas := r.live(Draft{Kind: Ideas, Title: "Ideas?"})
		r.do(Control{Do: "ask", Interaction: quiz, N: 1})
		var crowd []*guest
		for i, name := range []string{"Karim", "Sima", ""} {
			g := r.guest(name)
			crowd = append(crowd, g)
			g.send("answer", poll, Value{Options: []string{os[i%2].ID}})
			g.send("answer", words, Value{Words: []string{"water", "from " + or(name, "me")}})
			g.quizzed(quiz, part, 0, os[0].ID)
			g.write(ideas, "My idea "+name)
		}
		clean := func(want int) {
			t.Helper()
			if n, err := r.svc.Clean(background); err != nil || n != want {
				t.Errorf("%d sessions, want %d: %v", n, want, err)
			}
		}
		c.Add(30 * time.Second)
		r.do(Control{Do: "answer", Interaction: quiz})
		clean(0)
		r.later(time.Hour)
		clean(1)
		clean(0)
		if h := r.host(); h.Session.State != "ended" || h.of(poll).State != "locked" {
			t.Errorf("%s", pack(h))
		}
		r.must(r.svc.Word(background, r.may, r.session, words, "", "from Karim", true, ""))
		c.Add(47 * time.Hour)
		clean(0)
		before := r.table("polls")
		c.Add(2 * time.Hour)
		clean(1)
		check := func() {
			t.Helper()
			h := r.host()
			if h.Session.ClearedAt == 0 || h.Counts.Joined != 3 || h.of(poll).Totals.Votes[os[0].ID] != 2 || h.of(ideas).Totals.Items != 3 || h.of(quiz).Totals.Parts[part].People != 3 || len(h.of(quiz).Totals.Board) != 0 {
				t.Errorf("%s", pack(h))
			}
			if got := h.of(words).Totals.Words; len(got) != 1 || got[0].Text != "water" {
				t.Errorf("%+v", got)
			}
			if got := r.hostList(ideas, ""); len(got.Items) != 0 {
				t.Errorf("%+v", got)
			}
			if after := r.table("polls"); len(after) != len(before)-2 { // without the two words left that one person wrote
				t.Errorf("%q\n%q", before, after)
			}
			for _, g := range crowd {
				if status, _ := g.call("GET", "/state", nil); status != http.StatusUnauthorized {
					t.Error(status)
				}
			}
		}
		check()
		r.serve()
		check()
		r.read(func(tx *store.Tx) error {
			for _, table := range []string{"live_people", "live_answers", "live_items", "live_votes"} {
				var n int
				if err := tx.Row(`SELECT COUNT(*) FROM `+table, nil, &n); err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("%s still has %d rows", table, n)
				}
			}
			var left string
			err := tx.Row(`SELECT left_out FROM live_interactions WHERE id = ?`, []any{words}, &left)
			if left != "{}" {
				t.Errorf("the words that were taken out are still kept: %s", left)
			}
			return err
		})
		r.fails(r.svc.Do(background, r.may, r.session, Control{Do: "open"}, ""), "live_step")
		r.fails(r.svc.Edit(background, r.may, r.session, poll, Draft{Kind: Choice, Title: "x", Content: Content{Options: os}}, ""), "live_step")
		clean(0)
	})
}
