// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Value is what a participant says in an answer: the fields of one kind.
type Value struct {
	Options []string         `json:"options,omitempty"`
	Other   string           `json:"other,omitempty"`
	Words   []string         `json:"words,omitempty"`
	Step    int              `json:"step,omitempty"`
	Order   []string         `json:"order,omitempty"`
	Text    string           `json:"text,omitempty"`
	Parts   map[string]Value `json:"parts,omitempty"`
}

// Codes of answers that cannot be taken (contracts/live-v1.md, section 6).
var (
	errValue   = errors.New("value_invalid")
	errLong    = errors.New("too_long")
	errMany    = errors.New("too_many")
	errNotOpen = errors.New("not_open")
)

// tidy checks an answer against its question and brings it into the form in which it is kept.
func (v Value) tidy(kind string, c Content) (Value, error) {
	var out Value
	switch kind {
	case Choice:
		out.Options, out.Other = v.Options, line(v.Other)
		n := len(out.Options)
		if out.Other != "" {
			if !c.Other || !plain(out.Other) {
				return out, errValue
			}
			if letters(out.Other) > maxOptionText {
				return out, errLong
			}
			n++
		}
		if n < c.Min || n > c.Max || !among(out.Options, c) {
			return out, errValue
		}
	case Words:
		for _, w := range v.Words {
			if w = line(w); w == "" {
				continue
			}
			if !plain(w) {
				return out, errValue
			}
			if letters(w) > c.Length {
				return out, errLong
			}
			out.Words = append(out.Words, w)
		}
		if len(out.Words) > c.Entries {
			return out, errMany
		}
		if len(out.Words) == 0 {
			return out, errValue
		}
	case Rating:
		if out.Step = v.Step; v.Step < 1 || v.Step > c.Steps {
			return out, errValue
		}
	case Ranking:
		if out.Order = v.Order; len(v.Order) < 1 || len(v.Order) > c.Rank || !among(v.Order, c) {
			return out, errValue
		}
	case Text: // of a survey
		if out.Text = lines(v.Text); out.Text == "" || !plain(out.Text) {
			return out, errValue
		}
		if letters(out.Text) > c.Length {
			return out, errLong
		}
	case Survey:
		out.Parts = map[string]Value{}
		for id := range v.Parts {
			if _, ok := c.part(id); !ok {
				return out, errValue
			}
		}
		for _, p := range c.Parts {
			mine, given := v.Parts[p.ID]
			if !given {
				if p.Needed {
					return out, errValue
				}
				continue
			}
			mine, err := mine.tidy(p.Kind, p.Content)
			if err != nil {
				return out, err
			}
			out.Parts[p.ID] = mine
		}
		if len(out.Parts) == 0 {
			return out, errValue
		}
	default:
		return out, errValue
	}
	return out, nil
}

func letters(s string) int { return len([]rune(s)) }

// among reports whether these are options of c, each at most once.
func among(ids []string, c Content) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || !c.option(id) {
			return false
		}
		seen[id] = true
	}
	return true
}

// count adds up the answers to one question.
func count(kind string, c Content, answers []Value, out []string, blocked Blocked) Totals {
	t := Totals{People: int64(len(answers))}
	switch kind {
	case Choice, Quiz:
		t.Votes = zeros(c)
		for _, a := range answers {
			for _, o := range a.Options {
				if _, ok := t.Votes[o]; ok {
					t.Votes[o]++
				}
			}
			if a.Other != "" {
				t.Other++
			}
		}
	case Words:
		entries, taken := make([][]string, len(answers)), map[string]bool{}
		for i, a := range answers {
			entries[i] = a.Words
		}
		for _, k := range out {
			taken[k] = true
		}
		t.Words, t.LeftOut = cloud(entries, taken, blocked)
	case Rating:
		t.Votes = map[string]int64{}
		for s := 1; s <= c.Steps; s++ {
			t.Votes[strconv.Itoa(s)] = 0
		}
		sum := 0
		for _, a := range answers {
			t.Votes[strconv.Itoa(a.Step)]++
			sum += a.Step
		}
		if len(answers) > 0 {
			t.Mean = twoPlaces(float64(sum) / float64(len(answers)))
		}
	case Ranking:
		t.Points = map[string]float64{}
		for _, o := range c.Options {
			t.Points[o.ID] = 0
		}
		sums := map[string]int{}
		for _, a := range answers {
			for place, o := range a.Order {
				sums[o] += len(c.Options) - place
			}
		}
		for o, sum := range sums {
			if _, ok := t.Points[o]; ok {
				t.Points[o] = twoPlaces(float64(sum) / float64(len(answers)))
			}
		}
	}
	return t
}

func zeros(c Content) map[string]int64 {
	out := map[string]int64{}
	for _, o := range c.Options {
		out[o.ID] = 0
	}
	return out
}

func twoPlaces(f float64) float64 { return math.Round(f*100) / 100 }

// values reads stored answers.
func values(as []store.LiveAnswer) ([]Value, error) {
	out := make([]Value, len(as))
	for i, a := range as {
		if err := json.Unmarshal(a.Value, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// totalsOf adds up an interaction from what is stored. For a quiz only names the questions whose answers have
// changed; the others are taken from was. Without only it counts everything.
func (h *hub) totalsOf(t *store.Tx, i *interaction, stand *standings, was *Totals, only map[string]bool) (*Totals, error) {
	if i.kept != nil {
		return i.kept, nil
	}
	switch {
	case listed(i.Kind):
		n, err := t.LiveItemTotals(i.ID)
		return &Totals{People: n.People, Items: n.Shown, Waiting: n.Waiting, Dismissed: n.Dismissed}, err
	case i.Kind == Quiz:
		return quizTotals(t, i, stand, was, only)
	}
	as, err := t.LiveAnswers(i.ID, "")
	if err != nil {
		return nil, err
	}
	vs, err := values(as)
	if err != nil {
		return nil, err
	}
	if i.Kind != Survey {
		out := count(i.Kind, i.content, vs, i.leftOut[""], h.blocked)
		return &out, nil
	}
	out := &Totals{People: int64(len(vs)), Parts: map[string]Totals{}}
	for _, p := range i.content.Parts {
		var mine []Value
		for _, v := range vs {
			if x, ok := v.Parts[p.ID]; ok {
				mine = append(mine, x)
			}
		}
		out.Parts[p.ID] = count(p.Kind, p.Content, mine, i.leftOut[p.ID], h.blocked)
	}
	return out, nil
}

func quizTotals(t *store.Tx, i *interaction, stand *standings, was *Totals, only map[string]bool) (*Totals, error) {
	out := &Totals{Parts: map[string]Totals{}}
	for _, n := range i.step.Asked {
		if n > len(i.content.Parts) {
			continue
		}
		p := i.content.Parts[n-1]
		if was != nil && only != nil && !only[p.ID] {
			if old, ok := was.Parts[p.ID]; ok {
				out.Parts[p.ID] = old
				continue
			}
		}
		as, err := t.LiveAnswers(i.ID, p.ID)
		if err != nil {
			return nil, err
		}
		vs, err := values(as)
		if err != nil {
			return nil, err
		}
		out.Parts[p.ID] = count(Quiz, p.Content, vs, nil, Blocked{})
	}
	if stand != nil {
		out.People, out.Board = int64(len(stand.of)), stand.board
	}
	return out, nil
}

// standings is how everybody does in a quiz, up to the last question whose answer was shown.
type standings struct {
	of    map[string]MyQuiz
	board []Place
}

// stand works out the standings of a quiz. The caller holds h.mu.
func (h *hub) stand(t *store.Tx, i *interaction) (*standings, error) {
	parts := i.answered()
	all, err := t.LiveStandings(i.ID, parts)
	if err != nil {
		return nil, err
	}
	out := &standings{of: make(map[string]MyQuiz, len(all)), board: []Place{}}
	at := places(all)
	last := map[string]store.LiveAnswer{}
	if len(parts) > 0 {
		as, err := t.LiveAnswers(i.ID, parts[len(parts)-1])
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			last[a.Person] = a
		}
	}
	for n, s := range all {
		mine := MyQuiz{Points: s.Points, Place: at[n], Of: len(all), Right: s.Right, N: len(parts)}
		if a, ok := last[s.Person]; ok {
			mine.Last = &MyLast{a.Right, a.Points}
		}
		out.of[s.Person] = mine
		if n < boardHosts {
			out.board = append(out.board, Place{at[n], h.names[s.Person], s.Points})
		}
	}
	return out, nil
}

// mine reads what one participant has done. The caller has not locked anything.
func (h *hub) mine(ctx context.Context, person, name string) (*Me, error) {
	answers, votes, items, replies := map[string]MyAnswer{}, map[string]MyVote{}, []Item{}, []MyReply{}
	err := h.s.Site.DB.Read(ctx, func(t *store.Tx) error {
		as, err := t.LiveAnswersOf(person)
		if err != nil {
			return err
		}
		clear(answers)
		for _, a := range as {
			at := a.Interaction
			if a.Part != "" {
				at += "/" + a.Part
			}
			answers[at] = MyAnswer{a.Seq, a.Value}
		}
		vs, err := t.LiveVotesOf(person)
		if err != nil {
			return err
		}
		clear(votes)
		for _, v := range vs {
			votes[v.Item] = MyVote{v.Vote, v.Reaction}
		}
		items, replies, err = myItems(t, person)
		return err
	})
	return &Me{Name: &name, Answers: &answers, Votes: &votes, Items: &items, Replies: &replies}, err
}

func myItems(t *store.Tx, person string) ([]Item, []MyReply, error) {
	ms, err := t.LiveItemsOf(person)
	if err != nil {
		return nil, nil, err
	}
	out, mine, at, ids := []Item{}, []MyReply{}, map[string]int{}, []string{}
	for _, m := range ms {
		if m.Parent != "" {
			mine = append(mine, MyReply{m.ID, m.Interaction, m.Parent, m.Text, m.Name, m.State, m.At})
			continue
		}
		at[m.ID] = len(out)
		ids = append(ids, m.ID)
		out = append(out, myItem(m))
	}
	rs, err := t.LiveReplies(ids)
	for _, r := range rs {
		if r.State == "shown" && r.Person != person {
			it := &out[at[r.Parent]]
			it.Replies = append(it.Replies, reply(r, people))
		}
	}
	return out, mine, err
}

func myItem(m store.LiveItem) Item {
	out := Item{ID: m.ID, Interaction: m.Interaction, Text: m.Text, Name: m.Name, State: m.State, Label: m.Label, Group: m.Group, At: m.At, Up: m.Up, Down: m.Down, Reactions: m.Reactions}
	if m.ShownAt > 0 {
		out.EditableUntil = m.ShownAt + editTime
	}
	return out
}

// editTime is how long after others could first see it an item can be changed by its author.
const editTime = 5 * 60_000
