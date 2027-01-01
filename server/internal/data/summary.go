// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/numeral"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Summary is what charts show about the records of a form.
type Summary struct {
	Total int64
	// Quarantined and Conflicts count records that need a person's decision.
	Quarantined int
	Conflicts   int
	Days        []DayCount
	Reviews     []store.SubmissionTally
	Collectors  []CollectorCount
	Questions   []QuestionSummary
}

// DayCount is how many records belong to one day, written as 2026-12-26.
type DayCount struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}

// CollectorCount is how many records a person has made. Account is empty for records without one.
type CollectorCount struct {
	Account string `json:"account"`
	Name    string `json:"name"`
	Count   int64  `json:"count"`
}

// QuestionSummary sums up the answers to one question. For a question in a repeat every instance
// counts.
type QuestionSummary struct {
	Path string `json:"path"`
	// Kind is choices, numbers, dates or answers (only how many).
	Kind     string `json:"kind"`
	Answered int64  `json:"answered"`
	Empty    int64  `json:"empty"`
	// Choices are in the order of the form, or the most frequent first when the form does not have
	// them. Other counts answers that are not listed.
	Choices []ChoiceCount  `json:"choices"`
	Other   int64          `json:"other"`
	Numbers *NumberSummary `json:"numbers"`
	// First and Last are the earliest and latest date.
	First string `json:"first"`
	Last  string `json:"last"`
}

// ChoiceCount is how often a choice was picked.
type ChoiceCount struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// NumberSummary describes the numbers given as answers.
type NumberSummary struct {
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	// Approximate is set when there were too many different numbers to keep them all; median and
	// bins are then very close, not exact.
	Approximate bool        `json:"approximate"`
	Bins        []NumberBin `json:"bins"`
}

// NumberBin counts the numbers from From up to, but not including, To; the last bin includes To.
type NumberBin struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Count int64   `json:"count"`
}

// SummaryQuery says what to sum up.
type SummaryQuery struct {
	RecordSelection
	// Questions are paths; without any, only the totals are returned.
	Questions []string
	// Zone is where a day begins, for example Asia/Dhaka.
	Zone *time.Location
	// ByCompletion counts days by when a record was finished instead of when it arrived.
	ByCompletion bool
}

const (
	questionsMax  = 100
	collectorsMax = 500
	listedChoices = 100
	quarter       = 15 * time.Minute
)

// Summarise sums up a form's records. Someone who may see totals but not records cannot use
// conditions about answers: with those, totals would tell what single people answered.
func (s Service) Summarise(ctx context.Context, sc authz.Scope, form string, sq SummaryQuery) (Summary, error) {
	out := Summary{Days: []DayCount{}, Reviews: []store.SubmissionTally{}, Collectors: []CollectorCount{}, Questions: []QuestionSummary{}}
	if sc.Cap() != authz.SubmissionSummary {
		return out, authz.ErrDenied
	}
	if len(sq.Questions) > questionsMax {
		return out, BadQuery{"questions", "too_many"}
	}
	scopes := []authz.Scope{sc}
	reader, err := authz.Decide(sc.Who(), authz.SubmissionRead, sc.Project())
	mayRead := err == nil
	if reveals(sq.RecordSelection) {
		if !mayRead {
			return out, authz.ErrDenied
		}
		scopes = append(scopes, reader)
	}
	// Choices that may stand for people are shown only when every record counted here is one the
	// person may read.
	open := mayRead && (len(scopes) > 1 || within(sc, reader))
	var sh *Shape
	var q store.SubmissionQuery
	err = s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		if sh, err = s.Shape(t, form); err != nil {
			return err
		}
		if q, err = sh.Query(form, sq.RecordSelection, scopes...); err != nil {
			return err
		}
		return out.totals(t, q, sq, authz.SeesNames(sc.Who(), sc.Project()))
	})
	if err != nil || len(sq.Questions) == 0 {
		return out, err
	}
	counters := make([]*Counter, 0, len(sq.Questions))
	for _, path := range sq.Questions {
		f, ok := sh.Field(path)
		if !ok || f.Kind != xform.KindValue {
			return out, BadQuery{path, "unknown_field"}
		}
		counters = append(counters, newCounter(sh, f, open))
	}
	err = s.Each(ctx, q, func(rows []store.SubmissionRow) error {
		for _, r := range rows {
			if r.Data == nil {
				continue
			}
			m, err := sh.Answers(r.Version, r.Data)
			if err != nil {
				return err
			}
			for _, c := range counters {
				c.Add(m)
			}
		}
		return nil
	})
	for _, c := range counters {
		out.Questions = append(out.Questions, c.Summary())
	}
	return out, err
}

// within reports whether the rows of one scope are all among those of another.
func within(s, other authz.Scope) bool {
	missing := func(r authz.Rows) bool { return !slices.Contains(other.Rows(), r) }
	return len(other.Rows()) == 0 || len(s.Rows()) > 0 && !slices.ContainsFunc(s.Rows(), missing)
}

// reveals reports whether a selection depends on answers or names.
func reveals(sel RecordSelection) bool {
	var inside func(f RecordFilter) bool
	inside = func(f RecordFilter) bool {
		return f.Field != "" && !strings.HasPrefix(f.Field, "@") || f.Field == "@title" || slices.ContainsFunc(f.All, inside) || slices.ContainsFunc(f.Any, inside)
	}
	return sel.Search != "" || sel.Where != nil && inside(*sel.Where)
}

// totals counts without looking into the answers. sees says whether the names of collectors may be told.
func (out *Summary) totals(t *store.Tx, q store.SubmissionQuery, sq SummaryQuery, sees bool) error {
	var err error
	if out.Reviews, err = t.SubmissionTallies(q, "review"); err != nil {
		return err
	}
	for _, r := range out.Reviews {
		out.Total += r.Count
	}
	by := "received"
	if sq.ByCompletion {
		by = "completed"
	}
	quarters, err := t.SubmissionTallies(q, by)
	if err != nil {
		return err
	}
	if out.Days, err = days(quarters, sq.Zone); err != nil {
		return err
	}
	people, err := t.SubmissionTallies(q, "account")
	if err != nil {
		return err
	}
	people = people[:min(len(people), collectorsMax)]
	names := map[string]string{}
	if sees {
		if names, err = t.AccountNames(people); err != nil {
			return err
		}
	}
	for _, p := range people {
		out.Collectors = append(out.Collectors, CollectorCount{p.Key, names[p.Key], p.Count})
	}
	held := q
	held.Quarantined = store.Only
	if out.Quarantined, err = t.SubmissionCount(held, countMax); err != nil {
		return err
	}
	q.Where = store.Cond{Op: store.OpAll, Subs: []store.Cond{q.Where, {Op: store.OpFilled, Column: "conflict"}}}
	out.Conflicts, err = t.SubmissionCount(q, countMax)
	return err
}

// days adds up quarters of an hour by local day. Every time zone in use differs from UTC by whole
// quarters.
func days(quarters []store.SubmissionTally, zone *time.Location) ([]DayCount, error) {
	if zone == nil {
		zone = time.UTC
	}
	sums := map[string]int64{}
	for _, q := range quarters {
		n, err := strconv.ParseInt(q.Key, 10, 64)
		if err != nil {
			return nil, err
		}
		sums[time.UnixMilli(n*quarter.Milliseconds()).In(zone).Format(time.DateOnly)] += q.Count
	}
	out := make([]DayCount, 0, len(sums))
	for d, n := range sums {
		out = append(out, DayCount{d, n})
	}
	slices.SortFunc(out, func(a, b DayCount) int { return cmp.Compare(a.Day, b.Day) })
	return out, nil
}

// Counter adds up the answers to one question, one record at a time, in a fixed amount of memory.
type Counter struct {
	sum     QuestionSummary
	field   xform.Field
	repeats []string // each relative to the one before
	rest    string
	counts  map[string]int64
	// open means that the choices are not in the form but may be listed all the same.
	open    bool
	numbers *numbers
}

func newCounter(sh *Shape, f xform.Field, open bool) *Counter {
	c := &Counter{field: f, sum: QuestionSummary{Path: f.Path, Kind: "answers", Choices: []ChoiceCount{}}, counts: map[string]int64{}}
	repeats, rest := sh.Repeats(f.Path)
	above := ""
	for _, r := range repeats {
		c.repeats = append(c.repeats, strings.TrimPrefix(r, above))
		above = r + "/"
	}
	c.rest = rest
	switch f.Type {
	case "select", "select1", "rank":
		c.sum.Kind = "choices"
		for _, ch := range f.Choices {
			c.counts[ch.Value] = 0
		}
		// Choices from a list may stand for people.
		c.open = open && f.ChoicesFrom != ""
	case "date", "dateTime":
		c.sum.Kind = "dates"
	case "int", "decimal":
		c.sum.Kind = "numbers"
	case "string", "":
		if f.Calculated {
			c.sum.Kind = "numbers"
		}
	}
	if c.sum.Kind == "numbers" {
		c.numbers = &numbers{seen: map[float64]int64{}}
	}
	return c
}

// CountQuestion starts counting the answers to a value question.
func CountQuestion(sh *Shape, path string) *Counter {
	f, _ := sh.Field(path)
	return newCounter(sh, f, true)
}

// Add counts one record's answers.
func (c *Counter) Add(m map[string]any) { c.walk(m, c.repeats) }

func (c *Counter) walk(m map[string]any, repeats []string) {
	if len(repeats) == 0 {
		c.answer(Walk(m, c.rest))
		return
	}
	for _, i := range Instances(Walk(m, repeats[0])) {
		c.walk(i, repeats[1:])
	}
}

func (c *Counter) answer(v any) {
	if v == nil || v == "" {
		c.sum.Empty++
		return
	}
	c.sum.Answered++
	switch c.sum.Kind {
	case "choices":
		if l, ok := v.([]any); ok {
			for _, x := range l {
				c.pick(x)
			}
			return
		}
		c.pick(v)
	case "numbers":
		if n, ok := number(v); ok {
			c.numbers.add(n)
		} else {
			c.sum.Other++
		}
	case "dates":
		s, ok := v.(string)
		if !ok || !dateText.MatchString(s[:min(len(s), 10)]) {
			c.sum.Other++
			return
		}
		if c.sum.First == "" || s < c.sum.First {
			c.sum.First = s
		}
		if s > c.sum.Last {
			c.sum.Last = s
		}
	}
}

// choicesCounted keeps an attachment with very many choices from filling the memory.
const choicesCounted = 20_000

func (c *Counter) pick(v any) {
	s, _ := v.(string)
	_, known := c.counts[s]
	if known || c.open && len(c.counts) < choicesCounted {
		c.counts[s]++
		return
	}
	c.sum.Other++
}

// Summary returns the result. Call it once.
func (c *Counter) Summary() QuestionSummary {
	out := c.sum
	if c.numbers != nil {
		if out.Numbers = c.numbers.summary(); out.Numbers == nil {
			// A calculation that never gave a number.
			out.Kind, out.Other = "answers", 0
		}
	}
	for _, ch := range c.field.Choices {
		// The same code can stand for several places. The answers do not say which, so it is one bar.
		if n, ok := c.counts[ch.Value]; ok {
			out.Choices = append(out.Choices, ChoiceCount{ch.Value, n})
			delete(c.counts, ch.Value)
		}
	}
	var more []ChoiceCount
	for v, n := range c.counts {
		more = append(more, ChoiceCount{v, n})
	}
	slices.SortFunc(more, func(a, b ChoiceCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Value, b.Value))
	})
	for i, m := range more {
		if i < listedChoices {
			out.Choices = append(out.Choices, m)
		} else {
			out.Other += m.Count
		}
	}
	return out
}

func number(v any) (float64, bool) {
	var s string
	switch x := v.(type) {
	case json.Number:
		s = x.String()
	case string:
		s = x
	default:
		return 0, false
	}
	return numeral.Parse(s)
}

// numbers sums up any amount of numbers in a fixed amount of memory. Up to numbersKept different
// values it is exact; beyond that, neighbours are merged into groups of about equal size.
type numbers struct {
	seen     map[float64]int64
	n        int64
	mean     float64
	min, max float64
	merged   bool
}

const (
	numbersKept = 8192
	binsMax     = 20
)

func (x *numbers) add(v float64) {
	if x.n == 0 || v < x.min {
		x.min = v
	}
	if x.n == 0 || v > x.max {
		x.max = v
	}
	x.n++
	x.mean += (v - x.mean) / float64(x.n)
	x.seen[v]++
	if len(x.seen) > numbersKept {
		x.merge()
	}
}

func (x *numbers) sorted() []float64 {
	vs := make([]float64, 0, len(x.seen))
	for v := range x.seen {
		vs = append(vs, v)
	}
	slices.Sort(vs)
	return vs
}

func (x *numbers) merge() {
	x.merged = true
	size := x.n/(numbersKept/2) + 1
	next := make(map[float64]int64, numbersKept)
	var sum float64
	var count int64
	flush := func() {
		if count > 0 {
			next[sum/float64(count)] += count
			sum, count = 0, 0
		}
	}
	for _, v := range x.sorted() {
		c := x.seen[v]
		if count > 0 && count+c > size {
			flush()
		}
		sum += v * float64(c)
		count += c
	}
	flush()
	x.seen = next
}

func (x *numbers) summary() *NumberSummary {
	if x.n == 0 {
		return nil
	}
	vs := x.sorted()
	out := &NumberSummary{Min: x.min, Max: x.max, Mean: x.mean, Approximate: x.merged, Bins: x.bins(vs)}
	// The middle number, or the mean of the two in the middle.
	low, high := (x.n-1)/2, x.n/2
	var at int64
	for _, v := range vs {
		next := at + x.seen[v]
		if low >= at && low < next {
			out.Median += v / 2
		}
		if high >= at && high < next {
			out.Median += v / 2
		}
		at = next
	}
	return out
}

func (x *numbers) bins(vs []float64) []NumberBin {
	if x.min == x.max {
		return []NumberBin{{x.min, x.max, x.n}}
	}
	width := niceWidth((x.max - x.min) / binsMax)
	from := math.Floor(x.min/width) * width
	n := int(math.Floor((x.max-from)/width)) + 1
	out := make([]NumberBin, n)
	for i := range out {
		out[i].From, out[i].To = tidy(from+float64(i)*width), tidy(from+float64(i+1)*width)
	}
	for _, v := range vs {
		i := int(math.Floor((v - from) / width))
		out[max(0, min(i, n-1))].Count += x.seen[v]
	}
	return out
}

// niceWidth rounds up to 1, 2 or 5 times a power of ten, so that charts have readable steps.
func niceWidth(w float64) float64 {
	p := math.Pow(10, math.Floor(math.Log10(w)))
	for _, m := range []float64{1, 2, 5} {
		if w <= m*p {
			return m * p
		}
	}
	return 10 * p
}

// tidy removes the last digits that floating point adds, such as 0.30000000000000004.
func tidy(v float64) float64 {
	t, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	if err != nil {
		return v
	}
	return t
}

// RecordPoint is a place in a record.
type RecordPoint struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Review string  `json:"review"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
}

// PointsMax is how many points a map gets at once.
const PointsMax = 20_000

// Points returns the places given as answers to one question, in the order the records arrived, and
// whether there are more than PointsMax.
func (s Service) Points(ctx context.Context, sc authz.Scope, form string, sel RecordSelection, question string) ([]RecordPoint, bool, error) {
	out := []RecordPoint{}
	if sc.Cap() != authz.SubmissionRead {
		return out, false, authz.ErrDenied
	}
	var sh *Shape
	var q store.SubmissionQuery
	var c *Counter
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		if sh, err = s.Shape(t, form); err != nil {
			return err
		}
		f, ok := sh.Field(question)
		if !ok || f.Type != "geopoint" {
			return BadQuery{"question", "unknown_field"}
		}
		c = newCounter(sh, f, true)
		sel.Where = and(sel.Where, RecordFilter{Field: question, Op: store.OpFilled})
		q, err = sh.Query(form, sel, sc)
		return err
	})
	if err != nil {
		return out, false, err
	}
	more := false
	err = s.Each(ctx, q, func(rows []store.SubmissionRow) error {
		for _, r := range rows {
			m, err := sh.Answers(r.Version, r.Data)
			if err != nil {
				return err
			}
			c.places(m, c.repeats, func(lat, lon float64) {
				out = append(out, RecordPoint{r.ID, r.Title, r.Review, lat, lon})
			})
			if len(out) > PointsMax {
				out, more = out[:PointsMax], true
				return errEnough
			}
		}
		return nil
	})
	if more {
		err = nil
	}
	return out, more, err
}

var errEnough = errors.New("enough")

func and(have *RecordFilter, more RecordFilter) *RecordFilter {
	if have == nil {
		return &more
	}
	return &RecordFilter{All: []RecordFilter{*have, more}}
}

func (c *Counter) places(m map[string]any, repeats []string, found func(lat, lon float64)) {
	if len(repeats) > 0 {
		for _, i := range Instances(Walk(m, repeats[0])) {
			c.places(i, repeats[1:], found)
		}
		return
	}
	if lat, lon, ok := LatLon(Walk(m, c.rest)); ok {
		found(lat, lon)
	}
}

// LatLon reads a place.
func LatLon(v any) (lat, lon float64, ok bool) {
	p, isPlace := v.(map[string]any)
	if !isPlace {
		return 0, 0, false
	}
	lat, ok = number(p["lat"])
	if !ok || math.Abs(lat) > 90 {
		return 0, 0, false
	}
	lon, ok = number(p["lon"])
	return lat, lon, ok && math.Abs(lon) <= 180
}
