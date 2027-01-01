// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
)

// The kinds of interactions (contracts/live-v1.md, section 3).
const (
	Choice    = "choice"
	Words     = "words"
	Text      = "text"
	Rating    = "rating"
	Ranking   = "ranking"
	Quiz      = "quiz"
	Survey    = "survey"
	Ideas     = "ideas"
	Questions = "questions"
)

// Kinds lists them all. Those in a survey are the first five.
var Kinds = []string{Choice, Words, Text, Rating, Ranking, Quiz, Survey, Ideas, Questions}

var inSurvey = Kinds[:5]

// sorts are the orders in which the screen shows entries. With starred it shows only those that hosts have marked.
var sorts = []string{"new", "old", "liked", starred}

const starred = "star"

// Limits that a page needs to know are in the contract.
const (
	maxTitle        = 300
	maxOptions      = 100
	maxOptionText   = 200
	maxIntro        = 1000
	maxEnd          = 60 // the words at the two ends of a scale
	maxQuizParts    = 100
	maxSurveyParts  = 50
	maxLabels       = 20
	maxInteractions = 200
	maxItems        = 5000
	maxQuestions    = 100 // for one participant
)

// Option is something to choose.
type Option struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Picture string `json:"picture,omitempty"`
	Correct bool   `json:"correct,omitempty"`
}

// Label is a label for questions, or a group of ideas.
type Label struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Content holds the fields of an interaction or a part. Each kind has some of them.
type Content struct {
	Options   []Option `json:"options,omitempty"`
	Min       int      `json:"min,omitempty"`
	Max       int      `json:"max,omitempty"`
	Other     bool     `json:"other,omitempty"`
	Shuffle   bool     `json:"shuffle,omitempty"`
	Order     string   `json:"order,omitempty"`
	Figures   string   `json:"figures,omitempty"`
	Length    int      `json:"length,omitempty"`
	Entries   int      `json:"entries,omitempty"`
	Reactions bool     `json:"reactions,omitempty"`
	ShowNames bool     `json:"show_names,omitempty"`
	Sort      string   `json:"sort,omitempty"`
	Steps     int      `json:"steps,omitempty"`
	Look      string   `json:"look,omitempty"`
	Low       string   `json:"low,omitempty"`
	High      string   `json:"high,omitempty"`
	Rank      int      `json:"rank,omitempty"`
	Speed     bool     `json:"speed,omitempty"`
	Board     string   `json:"board,omitempty"`
	Intro     string   `json:"intro,omitempty"`
	Groups    []Label  `json:"groups,omitempty"`
	Moderated bool     `json:"moderated,omitempty"`
	Down      bool     `json:"down,omitempty"`
	Replies   string   `json:"replies,omitempty"`
	Labels    []Label  `json:"labels,omitempty"`
	OwnLabels bool     `json:"own_labels,omitempty"`
	Asking    bool     `json:"asking,omitempty"`
	Voting    bool     `json:"voting,omitempty"`
	Parts     []Part   `json:"parts,omitempty"`
	// Similar counts words as one also when they differ in more than capitals and punctuation, see Content.key.
	Similar bool `json:"similar,omitempty"`
	// Stays keeps it open when a host starts another one.
	Stays bool `json:"stays,omitempty"`
	// PictureFirst shows its picture alone on the screen when it starts.
	PictureFirst bool `json:"picture_first,omitempty"`
}

// Part is one question of a quiz or a survey. In a quiz it has no kind.
type Part struct {
	ID      string `json:"id"`
	Kind    string `json:"kind,omitempty"`
	Title   string `json:"title"`
	Picture string `json:"picture,omitempty"`
	Needed  bool   `json:"needed,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
	Content
}

// FieldError says which field cannot be saved, and why, as a code. The website has the wording.
type FieldError struct{ Field, Reason string }

func (e *FieldError) Error() string { return e.Field + ": " + e.Reason }

func wrong(field, reason string) error { return &FieldError{field, reason} }

// within puts the fields of err below another one.
func within(field string, err error) error {
	var f *FieldError
	if errors.As(err, &f) {
		return wrong(field+"."+f.Field, f.Reason)
	}
	return err
}

// line brings text of one line into the form in which it is kept.
func line(s string) string { return strings.Join(strings.Fields(spelling.Kept(s)), " ") }

// lines does so for text that may have several.
func lines(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(spelling.Kept(s), "\r\n", "\n"))
}

// plain reports whether s is text without control characters, except line breaks and tabs.
func plain(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' })
}

// text checks a text of from to to letters.
func text(field, s string, from, to int) error {
	n := utf8.RuneCountInString(s)
	switch {
	case n == 0 && from > 0:
		return wrong(field, "required")
	case n < from || n > to:
		return wrong(field, "length")
	case !plain(s):
		return wrong(field, "text_invalid")
	}
	return nil
}

func number(field string, n, from, to int) error {
	if n < from || n > to {
		return wrong(field, "range")
	}
	return nil
}

func oneOf(field, s string, of ...string) error {
	if !slices.Contains(of, s) {
		return wrong(field, "choice")
	}
	return nil
}

// tidy checks the fields of a kind and fills in what was left out. Fields of other kinds are an error, so
// that nobody believes to have set something that does nothing.
func (c *Content) tidy(kind string) error {
	in := *c
	var out Content
	var err error
	switch kind {
	case Choice:
		out = Content{Options: in.Options, Min: max(in.Min, 1), Max: max(in.Max, 1), Other: in.Other, Shuffle: in.Shuffle, Order: or(in.Order, "given"), Figures: or(in.Figures, "percent")}
		all := len(out.Options)
		if out.Other {
			all++
		}
		err = errors.Join(options(out.Options, true), number("max", out.Max, 1, all), number("min", out.Min, 1, out.Max),
			oneOf("order", out.Order, "given", "votes"), oneOf("figures", out.Figures, "percent", "count"))
	case Words:
		out = Content{Length: orN(in.Length, 25), Entries: orN(in.Entries, 3), Similar: in.Similar}
		err = errors.Join(number("length", out.Length, 1, 50), number("entries", out.Entries, 1, 10))
	case Text:
		out = Content{Length: orN(in.Length, 300), Entries: orN(in.Entries, 1), Reactions: in.Reactions, ShowNames: in.ShowNames, Sort: or(in.Sort, "new"), Moderated: in.Moderated}
		err = errors.Join(number("length", out.Length, 1, 2000), number("entries", out.Entries, 1, 20), oneOf("sort", out.Sort, sorts...))
	case Rating:
		out = Content{Steps: orN(in.Steps, 5), Look: or(in.Look, "stars"), Low: line(in.Low), High: line(in.High)}
		err = errors.Join(number("steps", out.Steps, 2, 10), oneOf("look", out.Look, "stars", "faces", "numbers"), text("low", out.Low, 0, maxEnd), text("high", out.High, 0, maxEnd))
		if err == nil && out.Look == "faces" && out.Steps > 5 {
			err = wrong("steps", "range")
		}
	case Ranking:
		out = Content{Options: in.Options, Rank: orN(in.Rank, len(in.Options)), Shuffle: in.Shuffle}
		err = errors.Join(options(out.Options, false), number("rank", out.Rank, 1, len(out.Options)))
	case Quiz:
		out = Content{Parts: in.Parts, Speed: in.Speed, Board: or(in.Board, "end")}
		err = errors.Join(parts(out.Parts, Quiz), oneOf("board", out.Board, "end", "each", "off"))
	case Survey:
		out = Content{Parts: in.Parts, Intro: lines(in.Intro)}
		err = errors.Join(parts(out.Parts, Survey), text("intro", out.Intro, 0, maxIntro))
	case Ideas:
		out = Content{Length: orN(in.Length, 300), Entries: orN(in.Entries, 10), Reactions: in.Reactions, ShowNames: in.ShowNames, Sort: or(in.Sort, "new"), Groups: in.Groups, Moderated: in.Moderated}
		err = errors.Join(number("length", out.Length, 1, 1000), number("entries", out.Entries, 1, 50), oneOf("sort", out.Sort, sorts...), labels("groups", out.Groups, 60))
	case Questions:
		out = Content{Length: orN(in.Length, 300), Moderated: in.Moderated, Down: in.Down, Replies: or(in.Replies, "hosts"), Labels: in.Labels, OwnLabels: in.OwnLabels, Asking: in.Asking, Voting: in.Voting, Sort: or(in.Sort, "liked")}
		err = errors.Join(number("length", out.Length, 1, 1000), oneOf("sort", out.Sort, sorts...), oneOf("replies", out.Replies, "off", "hosts", "all"), labels("labels", out.Labels, 40))
	default:
		return wrong("kind", "choice")
	}
	if err != nil {
		return first(err)
	}
	if kind != Quiz && kind != Questions {
		out.Stays, out.PictureFirst = in.Stays, in.PictureFirst
	}
	if extra := foreign(in, out); extra != "" {
		return wrong(extra, "not_available")
	}
	*c = out
	return nil
}

// first returns one of the errors that errors.Join has put together.
func first(err error) error {
	var f *FieldError
	if errors.As(err, &f) {
		return f
	}
	return err
}

func or(s, otherwise string) string {
	if s == "" {
		return otherwise
	}
	return s
}

func orN(n, otherwise int) int {
	if n == 0 {
		return otherwise
	}
	return n
}

// foreign names a field that in has and out has not.
func foreign(in, out Content) string {
	a, b := fields(in), fields(out)
	for name := range a {
		if _, ok := b[name]; !ok {
			return name
		}
	}
	return ""
}

func fields(v any) (out map[string]json.RawMessage) {
	b, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		panic(err) // it is only text and numbers
	}
	return out
}

func options(os []Option, mayBeCorrect bool) error {
	if len(os) < 2 || len(os) > maxOptions {
		return wrong("options", "options_count")
	}
	seen := map[string]bool{}
	for i := range os {
		o := &os[i]
		field := func(name string) string { return fmt.Sprintf("options.%d.%s", i, name) }
		o.Text = line(o.Text)
		least := 1
		if o.Picture != "" {
			least = 0
		}
		if err := text(field("text"), o.Text, least, maxOptionText); err != nil {
			return err
		}
		if err := ids(field("id"), &o.ID, seen); err != nil {
			return err
		}
		if o.Correct && !mayBeCorrect {
			return wrong(field("correct"), "not_available")
		}
	}
	return nil
}

// ids gives a thing without an ID one, and refuses the same twice.
func ids(field string, it *string, seen map[string]bool) error {
	if *it == "" {
		*it = id.Random()
	}
	if !id.Valid(*it) || seen[*it] {
		return wrong(field, "invalid")
	}
	seen[*it] = true
	return nil
}

func labels(field string, ls []Label, length int) error {
	if len(ls) > maxLabels {
		return wrong(field, "too_many")
	}
	seen := map[string]bool{}
	for i := range ls {
		l := &ls[i]
		at := fmt.Sprintf("%s.%d.", field, i)
		l.Name = line(l.Name)
		if err := text(at+"name", l.Name, 1, length); err != nil {
			return err
		}
		if err := ids(at+"id", &l.ID, seen); err != nil {
			return err
		}
	}
	return nil
}

func parts(ps []Part, of string) error {
	most := maxSurveyParts
	if of == Quiz {
		most = maxQuizParts
	}
	if len(ps) < 1 || len(ps) > most {
		return wrong("parts", "parts_count")
	}
	seen := map[string]bool{}
	for i := range ps {
		if err := ps[i].tidy(of, seen); err != nil {
			return within(fmt.Sprintf("parts.%d", i), err)
		}
	}
	return nil
}

func (p *Part) tidy(of string, seen map[string]bool) error {
	p.Title = line(p.Title)
	if err := errors.Join(text("title", p.Title, 1, maxTitle), ids("id", &p.ID, seen)); err != nil {
		return first(err)
	}
	if of == Survey {
		if !slices.Contains(inSurvey, p.Kind) {
			return wrong("kind", "choice")
		}
		if p.Seconds != 0 {
			return wrong("seconds", "not_available")
		}
		for _, o := range p.Options {
			if o.Correct {
				return wrong("options", "not_available")
			}
		}
		if p.Kind == Text {
			if p.Entries > 1 || p.Reactions || p.ShowNames || p.Moderated {
				return wrong("entries", "not_available")
			}
		}
		if p.Stays {
			return wrong("stays", "not_available")
		}
		if p.PictureFirst {
			return wrong("picture_first", "not_available")
		}
		return p.Content.tidy(p.Kind)
	}
	if p.Kind != "" || p.Needed {
		return wrong("kind", "not_available")
	}
	p.Seconds = orN(p.Seconds, 20)
	c := Content{Options: p.Options}
	if err := errors.Join(number("seconds", p.Seconds, 5, 300), options(c.Options, true)); err != nil {
		return first(err)
	}
	if !slices.ContainsFunc(c.Options, func(o Option) bool { return o.Correct }) {
		return wrong("options", "correct_needed")
	}
	if extra := foreign(p.Content, c); extra != "" {
		return wrong(extra, "not_available")
	}
	p.Content = c
	return nil
}

// many reports whether a question of a quiz has more than one correct option.
func (p Part) many() bool { return len(p.correct()) > 1 }

func (c Content) correct() (out []string) {
	for _, o := range c.Options {
		if o.Correct {
			out = append(out, o.ID)
		}
	}
	return out
}

func (c Content) option(id string) bool {
	return slices.ContainsFunc(c.Options, func(o Option) bool { return o.ID == id })
}

func (c Content) part(id string) (Part, bool) {
	for _, p := range c.Parts {
		if p.ID == id {
			return p, true
		}
	}
	return Part{}, false
}

// pictures lists the pictures in it.
func (c Content) pictures() (out []string) {
	add := func(p string) {
		if p != "" {
			out = append(out, p)
		}
	}
	for _, o := range c.Options {
		add(o.Picture)
	}
	for _, p := range c.Parts {
		add(p.Picture)
		out = append(out, p.pictures()...)
	}
	return out
}

// withoutCorrect hides which options are correct.
func withoutCorrect(os []Option) []Option {
	out := slices.Clone(os)
	for i := range out {
		out[i].Correct = false
	}
	return out
}

// sameShape reports whether answers to was still fit now: the same options and parts of the same kinds with
// the same correct ones. Wording and pictures may differ, and there may be more options and parts.
func sameShape(kind string, was, now Content) bool {
	if kind == Choice && !now.Other && was.Other || kind == Rating && was.Steps != now.Steps {
		return false
	}
	for _, o := range was.Options {
		i := slices.IndexFunc(now.Options, func(n Option) bool { return n.ID == o.ID })
		if i < 0 || now.Options[i].Correct != o.Correct {
			return false
		}
	}
	for _, o := range now.Options {
		if o.Correct && !was.option(o.ID) {
			return false // everybody who has answered would be wrong
		}
	}
	for i, p := range was.Parts {
		// The course of a quiz counts its questions, so they stay where they are.
		if i >= len(now.Parts) || kind == Quiz && now.Parts[i].ID != p.ID {
			return false
		}
		n, ok := now.part(p.ID)
		if !ok || n.Kind != p.Kind || !sameShape(n.Kind, p.Content, n.Content) {
			return false
		}
	}
	return true
}

// strictly reads JSON and refuses fields it does not know.
func strictly(b []byte, into any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return err
	}
	if d.More() {
		return errors.New("more than one value")
	}
	return nil
}
