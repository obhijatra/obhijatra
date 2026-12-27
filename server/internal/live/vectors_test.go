// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"cmp"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// vectors is contracts/vectors/live.json, which the apps are tested with too.
type vectors struct {
	Points []struct {
		Why                           string
		Speed                         bool
		Allowed, Measured, Said, Used int64
		Points                        int64
	}
	Places []struct {
		Why    string
		In     []struct{ Points, Used int64 }
		Places []int
	}
	Totals []struct {
		Why, Kind    string
		Content      Content
		Answers      []Value
		Out, Blocked []string
		Totals       json.RawMessage
	}
	Words []struct {
		A, B string
		Same bool
	}
	Blocked []struct {
		Words []string
		Text  string
		In    bool
	}
	Events struct {
		Options []string
		Events  map[string]Event
		Orders  []struct {
			Order, Results []string
			Answer         *Value
		}
	}
}

func readVectors(t *testing.T) (v vectors) {
	t.Helper()
	b, err := os.ReadFile("../../../contracts/vectors/live.json")
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Points) < 10 || len(v.Places) == 0 || len(v.Totals) < 8 || len(v.Words) < 10 || len(v.Blocked) < 5 || len(v.Events.Orders) < 5 {
		t.Fatal("there are vectors missing")
	}
	return v
}

func TestVectorsOfQuizzes(t *testing.T) {
	v := readVectors(t)
	for _, p := range v.Points {
		used := timeUsed(p.Said, p.Measured, p.Allowed)
		if got := points(p.Speed, used, p.Allowed); used != p.Used || got != p.Points {
			t.Errorf("%s: %d ms and %d points, want %d and %d", p.Why, used, got, p.Used, p.Points)
		}
	}
	for _, p := range v.Places {
		var all []store.LiveStanding
		for i, one := range p.In {
			all = append(all, store.LiveStanding{Person: string(rune('a' + i)), Points: one.Points, Used: one.Used})
		}
		slices.SortStableFunc(all, func(a, b store.LiveStanding) int {
			return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(a.Used, b.Used))
		})
		got := make([]int, len(all))
		for i, at := range places(all) {
			got[all[i].Person[0]-'a'] = at
		}
		if !slices.Equal(got, p.Places) {
			t.Errorf("%s: %v, want %v", p.Why, got, p.Places)
		}
	}
}

func TestVectorsOfTotals(t *testing.T) {
	for _, c := range readVectors(t).Totals {
		var out []string
		for _, w := range c.Out {
			out = append(out, Key(w))
		}
		var got, want any
		b, _ := json.Marshal(count(c.Kind, c.Content, tidied(c.Answers), out, NewBlocked(c.Blocked)))
		if json.Unmarshal(b, &got) != nil || json.Unmarshal(c.Totals, &want) != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %s\nwant %s", c.Why, b, c.Totals)
		}
	}
}

// tidied brings words into the form in which answers are kept.
func tidied(vs []Value) []Value {
	for _, v := range vs {
		for i := range v.Words {
			v.Words[i] = line(v.Words[i])
		}
	}
	return vs
}

func TestVectorsOfWords(t *testing.T) {
	v := readVectors(t)
	for _, w := range v.Words {
		if a, b := Key(w.A), Key(w.B); (a == b) != w.Same {
			t.Errorf("%q and %q: %q and %q", w.A, w.B, a, b)
		}
	}
	for _, b := range v.Blocked {
		if got := NewBlocked(b.Words).In(b.Text); got != b.In {
			t.Errorf("%v in %q: %v", b.Words, b.Text, got)
		}
	}
}

func TestVectorsOfEvents(t *testing.T) {
	v := readVectors(t).Events
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		r := newRoom(t, s, c)
		var os []Option
		for _, o := range v.Options {
			os = append(os, Option{ID: o, Text: "Option " + o})
		}
		poll := r.live(Draft{Kind: Choice, Title: "Which?", Content: Content{Options: os}})
		for _, o := range v.Orders {
			g := r.guest("")
			for i, name := range o.Order {
				e := v.Events[name]
				e.Target = poll
				if got := g.post(e)[0]; got.Result != o.Results[i] {
					t.Errorf("%v: %s is %+v, want %s", o.Order, name, got, o.Results[i])
				}
			}
			mine, there := (*g.state().Me.Answers)[poll]
			if there != (o.Answer != nil) {
				t.Fatalf("%v: %+v", o.Order, mine)
			}
			if there {
				var got Value
				if err := json.Unmarshal(mine.Value, &got); err != nil || !reflect.DeepEqual(got, *o.Answer) {
					t.Errorf("%v: %s", o.Order, mine.Value)
				}
			}
		}
	})
}
