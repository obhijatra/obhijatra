// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/export"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Exports are the tables that can be exported. "all" is one file with all of them.
var Exports = []string{"polls", "answers", "entries", "quiz", "people"}

// Export is a file that is ready to be written.
type Export struct {
	Name, Type string
	s          *Service
	format     string
	sheets     []export.Sheet
}

// Write writes the file.
func (e *Export) Write(w io.Writer) error {
	return export.WriteSheets(e.s.Site, w, e.format, e.sheets)
}

// Export makes a file from a session and notes that in the audit log.
//
// Participants get a number that was drawn for this file only, in no order. The time of an entry is only
// there with the name of its author, and an entry that somebody with a name has sent without it has no
// number either: contracts/live-v1.md, section 2.
func (s *Service) Export(ctx context.Context, may authz.Scope, session, what, format, ip string) (*Export, error) {
	if what != "all" && !slices.Contains(Exports, what) {
		return nil, store.ErrNotFound
	}
	if format != "csv" && format != "xlsx" {
		return nil, wrong("format", "choice")
	}
	h, release, err := s.hub(ctx, session)
	if err != nil {
		return nil, err
	}
	defer release()
	h.mu.Lock()
	if h.over() {
		h.mu.Unlock()
		if err := s.endOver(ctx, session); err != nil {
			return nil, err
		}
		h.mu.Lock()
	}
	if len(h.dirty) > 0 {
		h.look(ctx)
	}
	d := dump{totals: map[string]*Totals{}}
	for id, t := range h.totals {
		d.totals[id] = t
	}
	h.mu.Unlock()
	if err := s.Site.DB.Read(ctx, func(t *store.Tx) error { return d.read(t, session) }); err != nil {
		return nil, err
	}
	if err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		return s.log(t, may.Who(), ip, d.session, "live.exported", map[string]any{"what": what, "format": format})
	}); err != nil {
		return nil, err
	}
	all := map[string]func() export.Sheet{"polls": d.polls, "answers": d.sheetAnswers, "entries": d.entries, "quiz": d.quiz, "people": d.sheetPeople}
	e := &Export{s: s, format: format}
	name := d.session.Name
	for _, one := range Exports {
		if what == one || what == "all" {
			sheet := all[one]()
			sheet.Name = one
			e.sheets = append(e.sheets, sheet)
		}
	}
	if what != "all" {
		name += "-" + what
	}
	e.Name, e.Type = export.SheetsFile(name, format, len(e.sheets))
	return e, nil
}

// dump is all there is about a session.
type dump struct {
	stored
	totals  map[string]*Totals
	people  []store.LivePerson
	number  map[string]int // of a participant, for this file
	name    map[string]string
	named   map[string]bool             // has or had one
	answers map[string]map[string]Value // by interaction and part, then participant
	items   map[string][]store.LiveItem
	replies map[string][]store.LiveItem
	stands  map[string][]store.LiveStanding
}

func (d *dump) read(t *store.Tx, session string) (err error) {
	if d.stored, err = readStored(t, session); err != nil {
		return err
	}
	if d.people, err = t.LivePeople(session); err != nil {
		return err
	}
	rand.Shuffle(len(d.people), func(i, j int) { d.people[i], d.people[j] = d.people[j], d.people[i] })
	d.number, d.name, d.named = map[string]int{}, map[string]string{}, map[string]bool{}
	for n, p := range d.people {
		d.number[p.ID], d.name[p.ID], d.named[p.ID] = n+1, p.Name, p.Named
	}
	d.answers, d.items, d.replies, d.stands = map[string]map[string]Value{}, map[string][]store.LiveItem{}, map[string][]store.LiveItem{}, map[string][]store.LiveStanding{}
	for _, i := range d.interactions {
		if listed(i.Kind) {
			ms, err := t.LiveItems(store.LiveItemQuery{Interaction: i.ID, States: []string{"shown", "answered", "waiting", "dismissed"}, Sort: "old", Limit: maxItems})
			if err != nil {
				return err
			}
			d.items[i.ID] = ms
			for from := 0; from < len(ms); from += 200 {
				var ids []string
				for _, m := range ms[from:min(from+200, len(ms))] {
					ids = append(ids, m.ID)
				}
				rs, err := t.LiveReplies(ids)
				if err != nil {
					return err
				}
				for _, r := range rs {
					d.replies[r.Parent] = append(d.replies[r.Parent], r)
				}
			}
			continue
		}
		parts := []string{""}
		if i.Kind == Quiz {
			if d.stands[i.ID], err = t.LiveStandings(i.ID, i.answered()); err != nil {
				return err
			}
			parts = i.asked()
		}
		for _, p := range parts {
			as, err := t.LiveAnswers(i.ID, p)
			if err != nil {
				return err
			}
			vs, err := values(as)
			if err != nil {
				return err
			}
			by := make(map[string]Value, len(as))
			for n, a := range as {
				by[a.Person] = vs[n]
			}
			d.answers[i.ID+"/"+p] = by
		}
	}
	return nil
}

// polls has a line for each possible answer.
func (d *dump) polls() export.Sheet {
	out := export.Sheet{Columns: []string{"No.", "Interaction", "Kind", "Question", "Answer", "Correct", "Votes", "Percent of participants", "Average", "Participants"}}
	for n, i := range d.interactions {
		t := d.totals[i.ID]
		if t == nil {
			t = &Totals{}
		}
		add := func(question, kind string, c Content, t Totals) {
			line := func(answer string, correct bool, votes, average any) {
				mark := ""
				if correct {
					mark = "yes"
				}
				var percent any
				if v, ok := votes.(int64); ok && t.People > 0 {
					percent = twoPlaces(100 * float64(v) / float64(t.People))
				}
				out.Rows = append(out.Rows, []any{n + 1, i.Title, kind, question, answer, mark, votes, percent, average, t.People})
			}
			switch kind {
			case Choice, Quiz:
				for _, o := range c.Options {
					line(optionText(o), o.Correct, t.Votes[o.ID], nil)
				}
				if c.Other {
					line("(other)", false, t.Other, nil)
				}
			case Words:
				for _, w := range t.Words {
					line(w.Text, false, w.N, nil)
				}
			case Rating:
				for s := 1; s <= c.Steps; s++ {
					line(strconv.Itoa(s), false, t.Votes[strconv.Itoa(s)], t.Mean)
				}
			case Ranking:
				for _, o := range c.Options {
					line(optionText(o), false, nil, t.Points[o.ID])
				}
			default:
				line("", false, nil, nil)
			}
		}
		switch i.Kind {
		case Quiz, Survey:
			for _, p := range i.content.Parts {
				add(p.Title, or(p.Kind, Quiz), p.Content, t.Parts[p.ID])
			}
		default:
			add("", i.Kind, i.content, *t)
		}
	}
	return out
}

// optionText names an option that may only have a picture.
func optionText(o Option) string { return or(o.Text, "(picture)") }

// spoken is an answer in words.
func (v Value) spoken(c Content) string {
	name := func(id string) string {
		for _, o := range c.Options {
			if o.ID == id {
				return optionText(o)
			}
		}
		return id
	}
	var out []string
	for _, o := range append(slices.Clone(v.Options), v.Order...) {
		out = append(out, name(o))
	}
	out = append(out, v.Words...)
	for _, s := range []string{v.Other, v.Text} {
		if s != "" {
			out = append(out, s)
		}
	}
	if v.Step > 0 {
		out = append(out, strconv.Itoa(v.Step))
	}
	return strings.Join(out, "; ")
}

// sheetAnswers has a line for each participant and a column for each question.
func (d *dump) sheetAnswers() export.Sheet {
	out := export.Sheet{Columns: []string{"Participant", "Name"}}
	var cells []func(person string) any
	var quiz []string // the ID of the quiz that a column belongs to
	for n, i := range d.interactions {
		add := func(title string, c Content, get func(person string) (Value, bool)) {
			out.Columns = append(out.Columns, strconv.Itoa(n+1)+". "+title)
			of := ""
			if i.Kind == Quiz {
				of = i.ID
			}
			quiz = append(quiz, of)
			cells = append(cells, func(person string) any {
				v, ok := get(person)
				if !ok {
					return nil
				}
				if v.Step > 0 {
					return v.Step
				}
				return v.spoken(c)
			})
		}
		switch {
		case listed(i.Kind):
		case i.Kind == Quiz:
			for _, p := range i.content.Parts {
				by := d.answers[i.ID+"/"+p.ID]
				add(p.Title, p.Content, func(person string) (Value, bool) { v, ok := by[person]; return v, ok })
			}
		case i.Kind == Survey:
			by := d.answers[i.ID+"/"]
			for _, p := range i.content.Parts {
				add(p.Title, p.Content, func(person string) (Value, bool) { v, ok := by[person].Parts[p.ID]; return v, ok })
			}
		default:
			by := d.answers[i.ID+"/"]
			add(i.Title, i.content, func(person string) (Value, bool) { v, ok := by[person]; return v, ok })
		}
	}
	var apart [][]any
	for _, p := range d.people {
		row, some := []any{d.number[p.ID], p.Name}, false
		var alone []any // the answers in one quiz: a line for each, because nothing joins those in two of them
		in := ""
		for n, c := range cells {
			v := c(p.ID)
			if v != nil && quiz[n] != "" && d.nameless(p.ID) {
				if in != quiz[n] {
					in, alone = quiz[n], make([]any, 2+len(cells))
					apart = append(apart, alone)
				}
				alone[2+n] = v
				row = append(row, nil)
				continue
			}
			some = some || v != nil
			row = append(row, v)
		}
		if some {
			out.Rows = append(out.Rows, row)
		}
	}
	// In an order that does not follow from that of the lines before.
	slices.SortFunc(apart, func(a, b []any) int { return strings.Compare(fmt.Sprint(a...), fmt.Sprint(b...)) })
	out.Rows = append(out.Rows, apart...)
	return out
}

// nameless reports whether somebody had a name and has none now. On the table of the best everybody has seen that name
// beside the points, so nothing in a file may join the answers in a quiz with the others of that person.
func (d *dump) nameless(person string) bool { return d.named[person] && d.name[person] == "" }

// known reports whether the file may say which participant wrote m: not when somebody who has a name, or had one until a
// host or they themselves took it away, left it out here. Beside another text a host has seen that name.
func (d *dump) known(m store.LiveItem) bool {
	return m.Person != "" && (m.Name != "" || !d.named[m.Person])
}

// entries has a line for each text that others could see.
func (d *dump) entries() export.Sheet {
	out := export.Sheet{Columns: []string{"No.", "Interaction", "Kind", "Entry", "Reply to", "Text", "Participant", "Name", "Time (UTC)", "State", "Label or group", "Votes for", "Votes against", "Reactions"}}
	entry := 0
	for n, i := range d.interactions {
		label := map[string]string{}
		for _, l := range append(slices.Clone(i.content.Labels), i.content.Groups...) {
			label[l.ID] = l.Name
		}
		add := func(m store.LiveItem, to any) {
			entry++
			var person, name, at any
			switch {
			case m.Person == "":
				name = "(host)"
			case m.Name != "":
				person, name, at = d.number[m.Person], m.Name, time.UnixMilli(m.At).UTC().Format(time.DateTime)
			case d.known(m):
				person = d.number[m.Person]
			}
			reactions := int64(0)
			for _, r := range m.Reactions {
				reactions += r
			}
			out.Rows = append(out.Rows, []any{n + 1, i.Title, i.Kind, entry, to, m.Text, person, name, at, m.State, label[m.Label] + label[m.Group], m.Up, m.Down, reactions})
		}
		items := slices.Clone(d.items[i.ID])
		// Their order would tell when they were written.
		slices.SortFunc(items, func(a, b store.LiveItem) int { return strings.Compare(a.ID, b.ID) })
		for _, m := range items {
			add(m, nil)
			to := entry
			for _, r := range d.replies[m.ID] {
				add(r, to)
			}
		}
	}
	return out
}

// quiz has a line for each participant in each quiz.
func (d *dump) quiz() export.Sheet {
	out := export.Sheet{Columns: []string{"No.", "Quiz", "Place", "Participant", "Name", "Points", "Right answers", "Answers", "Seconds for right answers"}}
	for n, i := range d.interactions {
		all := d.stands[i.ID]
		at := places(all)
		for k, s := range all {
			var number any
			if !d.nameless(s.Person) {
				number = d.number[s.Person]
			}
			out.Rows = append(out.Rows, []any{n + 1, i.Title, at[k], number, d.name[s.Person], s.Points, s.Right, s.Answered, twoPlaces(float64(s.Used) / 1000)})
		}
	}
	return out
}

// sheetPeople has a line for each participant.
func (d *dump) sheetPeople() export.Sheet {
	out := export.Sheet{Columns: []string{"Participant", "Name", "Polls and quiz questions answered", "Texts, ideas and questions"}}
	written := map[string]int{}
	for _, by := range []map[string][]store.LiveItem{d.items, d.replies} {
		for _, ms := range by {
			for _, m := range ms {
				if d.known(m) {
					written[m.Person]++
				}
			}
		}
	}
	for _, p := range d.people {
		n := 0
		for key, by := range d.answers {
			// Those in a quiz have a part.
			if _, ok := by[p.ID]; ok && (strings.HasSuffix(key, "/") || !d.nameless(p.ID)) {
				n++
			}
		}
		out.Rows = append(out.Rows, []any{d.number[p.ID], p.Name, n, written[p.ID]})
	}
	slices.SortFunc(out.Rows, func(a, b []any) int { return a[0].(int) - b[0].(int) }) //nolint:forcetypeassert // made above
	return out
}
