// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// audience is who a view of a session is for.
type audience int

const (
	people audience = iota
	screens
	hosts
)

// State is what a page shows of a session, or what of it has changed (contracts/live-v1.md, section 5).
type State struct {
	Rev          int64         `json:"rev"`
	Time         int64         `json:"time"`
	All          bool          `json:"all,omitempty"`
	Session      *Session      `json:"session,omitempty"`
	Interactions []Interaction `json:"interactions,omitempty"`
	Gone         []string      `json:"gone,omitempty"`
	Notice       *Notice       `json:"notice,omitempty"`
	Counts       *Counts       `json:"counts,omitempty"`
	Me           *Me           `json:"me,omitempty"`
}

// Session is what everybody in it may know.
type Session struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Place    string `json:"place"`
	State    string `json:"state"`
	Code     string `json:"code"`
	Passcode bool   `json:"passcode"`
	Names    string `json:"names"`
	MinShown int64  `json:"min_shown"`
	Language string `json:"language"`
	Theme    string `json:"theme"`
	Focus    string `json:"focus"`
	Links    []Link `json:"links"`
	OpensAt  int64  `json:"opens_at"`
	ClosesAt int64  `json:"closes_at"`
	EndedAt  int64  `json:"ended_at"`
	KeepDays int64  `json:"keep_days"`
	// ClearedAt is when single answers were deleted, so that only totals are left.
	ClearedAt int64 `json:"cleared_at"`
	// Spelled is site.Site.Spelled.
	Spelled bool `json:"spelled"`
}

// Link is an entry in the menu of the participants.
type Link struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// Interaction is a poll or whatever else a session has.
type Interaction struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Picture  string  `json:"picture,omitempty"`
	State    string  `json:"state"`
	Results  string  `json:"results"`
	Position int64   `json:"position"`
	Content  Content `json:"content"`
	Step     *Step   `json:"step,omitempty"`
	Totals   *Totals `json:"totals,omitempty"`
	// Revision is for hosts: it is another one as soon as the wording or the settings are.
	Revision string `json:"revision,omitempty"`
}

// Step is where an interaction is.
type Step struct {
	N         int    `json:"n,omitempty"`
	Of        int    `json:"of,omitempty"`
	Phase     string `json:"phase,omitempty"`
	StartedAt int64  `json:"started_at,omitempty"`
	EndsAt    int64  `json:"ends_at,omitempty"`
	Asked     []int  `json:"asked,omitempty"`
	Revealed  bool   `json:"revealed,omitempty"`
	Part      string `json:"part,omitempty"`
	Large     bool   `json:"large,omitempty"`
	Item      *Item  `json:"item,omitempty"`
}

// Totals are the results of an interaction or a part.
type Totals struct {
	People    int64              `json:"people"`
	Few       bool               `json:"few,omitempty"`
	Votes     map[string]int64   `json:"votes,omitempty"`
	Other     int64              `json:"other,omitempty"`
	Words     []Word             `json:"words,omitempty"`
	LeftOut   []Word             `json:"left_out,omitempty"`
	Mean      float64            `json:"mean,omitempty"`
	Points    map[string]float64 `json:"points,omitempty"`
	Items     int64              `json:"items,omitempty"`
	Waiting   int64              `json:"waiting,omitempty"`
	Dismissed int64              `json:"dismissed,omitempty"`
	Changed   int64              `json:"changed,omitempty"`
	Board     []Place            `json:"board,omitempty"`
	Parts     map[string]Totals  `json:"parts,omitempty"`
}

// Place is a line of the leader board.
type Place struct {
	Place  int    `json:"place"`
	Name   string `json:"name"`
	Points int64  `json:"points"`
}

// Notice is a line that a host shows to everybody.
type Notice struct {
	Text  string `json:"text"`
	Until int64  `json:"until"`
}

// Counts says how many participants there are, how many of them have the page open, and how many are writing a text
// for an interaction at the moment.
type Counts struct {
	Joined  int64            `json:"joined"`
	Here    int64            `json:"here"`
	Writing map[string]int64 `json:"writing,omitempty"`
}

// Item is an entry that others can see. What only hosts, or only its author, get to know is empty otherwise.
type Item struct {
	ID          string           `json:"id,omitempty"`
	Interaction string           `json:"interaction,omitempty"`
	Text        string           `json:"text"`
	Name        string           `json:"name,omitempty"`
	At          int64            `json:"at,omitempty"`
	State       string           `json:"state,omitempty"`
	Label       string           `json:"label,omitempty"`
	Group       string           `json:"group,omitempty"`
	Up          int64            `json:"up,omitempty"`
	Down        int64            `json:"down,omitempty"`
	Reactions   map[string]int64 `json:"reactions,omitempty"`
	Star        bool             `json:"star,omitempty"`
	Held        bool             `json:"held,omitempty"`
	// Version is for hosts: another text or name has another one.
	Version string `json:"version,omitempty"`
	// EditableUntil is 0 while nobody else can see it.
	EditableUntil int64   `json:"editable_until,omitempty"`
	Replies       []Reply `json:"replies,omitempty"`
}

// Reply is a reply to an item. From is host or participant.
type Reply struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	Name    string `json:"name,omitempty"`
	Text    string `json:"text"`
	At      int64  `json:"at"`
	State   string `json:"state,omitempty"`
	Private bool   `json:"private,omitempty"`
	Held    bool   `json:"held,omitempty"`
	Version string `json:"version,omitempty"`
}

// List is a page of items.
type List struct {
	Changed int64  `json:"changed"`
	Items   []Item `json:"items"`
	Next    string `json:"next,omitempty"`
}

// Me is what the server knows about one participant. A field that is missing has not changed.
type Me struct {
	Name    *string              `json:"name,omitempty"`
	Answers *map[string]MyAnswer `json:"answers,omitempty"`
	Votes   *map[string]MyVote   `json:"votes,omitempty"`
	Items   *[]Item              `json:"items,omitempty"`
	// Replies are those that the participant has written to questions, their own or others'.
	Replies *[]MyReply         `json:"replies,omitempty"`
	Quiz    *map[string]MyQuiz `json:"quiz,omitempty"`
}

// MyReply is a reply that a participant has written. To is the question.
type MyReply struct {
	ID          string `json:"id"`
	Interaction string `json:"interaction"`
	To          string `json:"to"`
	Text        string `json:"text"`
	Name        string `json:"name,omitempty"`
	State       string `json:"state"`
	At          int64  `json:"at"`
}

// MyAnswer is what a participant has answered.
type MyAnswer struct {
	Seq   int64           `json:"seq"`
	Value json.RawMessage `json:"value"`
}

// MyVote is what a participant thinks of an item.
type MyVote struct {
	Vote     int64  `json:"vote,omitempty"`
	Reaction string `json:"reaction,omitempty"`
}

// MyQuiz is how a participant does in a quiz. N counts the questions whose answer was shown.
type MyQuiz struct {
	Points int64   `json:"points"`
	Place  int     `json:"place"`
	Of     int     `json:"of"`
	Right  int64   `json:"right"`
	N      int     `json:"n"`
	Last   *MyLast `json:"last,omitempty"`
}

// MyLast is how a participant did in the last question whose answer was shown.
type MyLast struct {
	Right  bool  `json:"right"`
	Points int64 `json:"points"`
}

// step is what is kept of Step.
type step struct {
	N         int    `json:"n,omitempty"`
	Phase     string `json:"phase,omitempty"`
	StartedAt int64  `json:"started_at,omitempty"`
	EndsAt    int64  `json:"ends_at,omitempty"`
	Asked     []int  `json:"asked,omitempty"`
	Revealed  bool   `json:"revealed,omitempty"`
	Part      string `json:"part,omitempty"`
	Item      string `json:"item,omitempty"`
	// Large shows the picture alone on the screen.
	Large bool `json:"large,omitempty"`
	// Cut is set when the session ended while a question of a quiz was on: what is on its way still counts.
	Cut bool `json:"cut,omitempty"`
}

// taking reports whether the question of a quiz that is on can still get answers: nobody has seen the right
// options.
func (s step) taking() bool { return s.Phase == asking || s.Phase == stopped || s.Cut }

// The phases of a quiz.
const (
	waiting   = "wait"
	asking    = "ask"
	stopped   = "stop"
	answering = "answer"
	boarding  = "board"
	finished  = "final"
)

// interaction is a stored interaction, read.
type interaction struct {
	store.LiveInteraction
	content Content
	step    step
	// leftOut holds the words that hosts have taken out, for each part ("" without parts).
	leftOut map[string][]string
	kept    *Totals
}

func read(i store.LiveInteraction) (*interaction, error) {
	out := &interaction{LiveInteraction: i}
	if err := json.Unmarshal(i.Content, &out.content); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(i.Step, &out.step); err != nil {
		return nil, err
	}
	if i.Kept != nil {
		if err := json.Unmarshal(i.Kept, &out.kept); err != nil {
			return nil, err
		}
	}
	return out, json.Unmarshal(i.LeftOut, &out.leftOut)
}

// put saves an interaction after a change.
func (i *interaction) put(t *store.Tx) error {
	i.pack()
	return t.PutLiveInteraction(i.LiveInteraction)
}

func (i *interaction) pack() {
	i.Content, i.Step, i.Kept = json.RawMessage(store.JSON(i.content)), json.RawMessage(store.JSON(i.step)), nil
	if i.leftOut == nil {
		i.leftOut = map[string][]string{}
	}
	i.LeftOut = json.RawMessage(store.JSON(i.leftOut))
	if i.kept != nil {
		i.Kept = json.RawMessage(store.JSON(i.kept))
	}
}

// phase is where a quiz is now: the time for a question runs out by itself.
func (i *interaction) phase(now int64) string {
	if i.step.Phase == asking && now >= i.step.EndsAt {
		return stopped
	}
	return i.step.Phase
}

// part returns the question of a quiz that is on, if any.
func (i *interaction) part() (Part, bool) {
	if n := i.step.N; i.Kind == Quiz && n >= 1 && n <= len(i.content.Parts) && i.step.Phase != waiting && i.step.Phase != finished {
		return i.content.Parts[n-1], true
	}
	return Part{}, false
}

// pictured reports whether what the screen shows of it has a picture.
func (i *interaction) pictured() bool {
	on, picture := false, i.Picture
	var p Part
	if i.Kind == Quiz {
		p, on = i.part()
		on = on && i.step.Phase != boarding
	} else if i.step.Part != "" {
		p, on = i.content.part(i.step.Part)
	}
	if on {
		picture = p.Picture
	}
	return picture != ""
}

func (i *interaction) revision() string {
	c := i.content
	c.Asking, c.Voting, c.Sort = false, false, "" // like Shown, they change with a step
	sum := sha256.Sum256(pack([]any{i.Title, i.Picture, c}))
	return hex.EncodeToString(sum[:8])
}

// Revision is what Interaction.Revision says of a stored interaction.
func Revision(i store.LiveInteraction) (string, error) {
	r, err := read(i)
	if err != nil {
		return "", err
	}
	return r.revision(), nil
}

// StateOf returns the state of a session now, and since when it has ended.
func StateOf(s store.LiveSession, now int64) (state string, since int64) { return sessionState(s, now) }

// asked lists the IDs of the questions of a quiz that people could answer.
func (i *interaction) asked() (out []string) {
	for _, n := range i.step.Asked {
		if n <= len(i.content.Parts) {
			out = append(out, i.content.Parts[n-1].ID)
		}
	}
	return out
}

// answered lists the IDs of the questions of a quiz that count: those whose answers were shown.
func (i *interaction) answered() []string {
	out := i.asked()
	if n := i.step.N; (i.step.Phase == asking || i.step.Phase == stopped) && n > 0 && n <= len(i.content.Parts) {
		out = slices.DeleteFunc(out, func(id string) bool { return id == i.content.Parts[n-1].ID })
	}
	return out
}

// listed reports whether the answers of a kind are items.
func listed(kind string) bool { return kind == Text || kind == Ideas || kind == Questions }

// sessionState is the state of a session now, and since when it takes nothing any more.
func sessionState(s store.LiveSession, now int64) (state string, since int64) {
	switch {
	case s.State == "ended":
		return "ended", s.EndedAt
	case s.State == "draft":
		return "draft", 0
	case s.ClosesAt > 0 && now >= s.ClosesAt:
		return "ended", s.ClosesAt
	case now < s.OpensAt:
		return "soon", 0
	}
	return "open", 0
}

// render returns an interaction as an audience sees it, or nil if it does not. The caller holds h.mu.
func (h *hub) render(i *interaction, to audience, now int64) *Interaction {
	session, _ := sessionState(h.session, now)
	state := i.State
	if state == "live" && session == "ended" {
		state = "locked"
	}
	if to != hosts && (state == "draft" || state == "closed" || session == "draft" || session == "soon") {
		return nil
	}
	out := &Interaction{ID: i.ID, Kind: i.Kind, Title: i.Title, Picture: i.Picture, State: state, Results: results(i.Shown), Position: i.Position, Content: i.content}
	s := Step{Revealed: i.step.Revealed}
	if to != people {
		s.Part, s.Large = i.step.Part, i.step.Large
	}
	if m := h.pointed[i.ID]; m != nil && (to == hosts || m.State == "shown" || m.State == "answered") {
		it := h.item(i, *m, to)
		s.Item = &it
	}
	phase := i.phase(now)
	if i.Kind == Quiz && i.State != "draft" {
		s.N, s.Of, s.Phase = i.step.N, len(i.content.Parts), phase
		if phase == asking || phase == stopped {
			s.StartedAt, s.EndsAt = i.step.StartedAt, i.step.EndsAt
		}
		if to == hosts {
			s.Asked = i.step.Asked
		}
	}
	if s.N != 0 || s.Phase != "" || s.Revealed || s.Part != "" || s.Large || s.Item != nil {
		out.Step = &s
	}
	if to == hosts {
		out.Revision = i.revision()
	} else {
		out.Content = public(i, phase)
	}
	out.Totals = h.show(i, to, phase)
	return out
}

// public is the content as participants and screens get it.
func public(i *interaction, phase string) Content {
	c := i.content
	switch i.Kind {
	case Choice:
		if !i.step.Revealed {
			c.Options = withoutCorrect(c.Options)
		}
	case Quiz:
		p, on := i.part()
		c.Parts = nil
		if on {
			p.Max = 1
			if p.many() {
				p.Max = len(p.Options)
			}
			if phase != answering && phase != boarding {
				p.Options = withoutCorrect(p.Options)
			}
			c.Parts = []Part{p}
		}
	}
	return c
}

// written adds for hosts when somebody last wrote something for which a page has a list of its own: a text in a survey,
// or an answer in their own words.
func (i *interaction) written(t Totals, changed int64) *Totals {
	lists := func(kind string, c Content) bool { return kind == Text || kind == Choice && c.Other }
	if lists(i.Kind, i.content) {
		t.Changed = changed
	}
	if i.Kind == Survey && t.Parts != nil {
		t.Parts = maps.Clone(t.Parts)
		for id, p := range t.Parts {
			if part, _ := i.content.part(id); lists(part.Kind, part.Content) {
				p.Changed = changed
				t.Parts[id] = p
			}
		}
	}
	return &t
}

// show returns the totals that an audience may see now.
func (h *hub) show(i *interaction, to audience, phase string) *Totals {
	all := h.totals[i.ID]
	if all == nil {
		return nil
	}
	t := all.few()
	if to == hosts {
		return i.written(t, h.changed[i.ID].hosts)
	}
	shown := i.Shown
	if i.Kind == Quiz {
		p, on := i.part()
		t = Totals{Board: all.Board}
		if on {
			t.People, t.Votes = all.Parts[p.ID].People, all.Parts[p.ID].Votes
		}
		if phase != boarding && phase != finished || i.content.Board == "off" {
			t.Board = nil
		} else {
			t.Board = t.Board[:min(len(t.Board), boardShown)]
		}
		shown = phase == answering || phase == boarding || phase == finished
	}
	switch {
	case !shown && to == people:
		return nil
	case !shown:
		return &Totals{People: t.People}
	case i.Kind != Questions && t.People < h.session.MinShown:
		return &Totals{People: t.People, Few: t.People > 0 || i.Kind != Quiz, Board: t.Board}
	}
	t.Waiting, t.Dismissed, t.LeftOut, t.Changed = 0, 0, nil, h.changed[i.ID].shown
	if !listed(i.Kind) {
		t.Changed = 0
	}
	if t.Parts != nil {
		t.Parts = maps.Clone(t.Parts)
		for id, p := range t.Parts {
			p.LeftOut = nil
			if part, _ := i.content.part(id); part.Kind == Text {
				p.Changed = h.changed[i.ID].shown
			}
			if p.People < h.session.MinShown {
				p = Totals{People: p.People, Few: true}
			}
			t.Parts[id] = p
		}
	}
	return &t
}

// shownWords is how many words of a cloud are shown. The table for hosts and what is kept have them all.
const shownWords = 100

// few returns totals with no more words than are shown.
func (t Totals) few() Totals {
	t.Words, t.LeftOut = t.Words[:min(len(t.Words), shownWords)], t.LeftOut[:min(len(t.LeftOut), shownWords)]
	if len(t.Parts) > 0 {
		t.Parts = maps.Clone(t.Parts)
		for id, p := range t.Parts {
			t.Parts[id] = p.few()
		}
	}
	return t
}

// boardShown is how many places participants and screens see; hosts see boardHosts.
const (
	boardShown = 5
	boardHosts = 50
)

// item returns a stored item as an audience sees it, without its replies.
func (h *hub) item(i *interaction, m store.LiveItem, to audience) Item {
	out := Item{ID: m.ID, Text: m.Text, At: m.ShownAt, State: m.State, Label: m.Label, Group: m.Group, Up: m.Up, Down: m.Down, Reactions: m.Reactions}
	if to == hosts || i.Kind == Questions || i.content.ShowNames {
		out.Name = m.Name
	}
	if to == hosts {
		out.At, out.Star, out.Held, out.Version = m.At, m.Star, m.Held, version(m)
	}
	return out
}

func reply(m store.LiveItem, to audience) Reply {
	out := Reply{ID: m.ID, From: "participant", Name: m.Name, Text: m.Text, At: m.At, Private: m.Private}
	if m.Person == "" {
		out.From = "host"
	}
	if to == hosts {
		out.State, out.Held, out.Version = m.State, m.Held, version(m)
	}
	return out
}

// version stands for what others would read of an item. A host who shows it says which one they have seen.
func version(m store.LiveItem) string {
	sum := sha256.Sum256([]byte(m.Name + "\x00" + m.Text))
	return hex.EncodeToString(sum[:16])
}

// sessionOut is the session as an audience sees it.
func (h *hub) sessionOut(to audience, now int64) Session {
	s := h.session
	state, since := sessionState(s, now)
	out := Session{ID: s.ID, Name: s.Name, Place: s.Place, State: state, Code: s.Code, Passcode: len(s.Passcode) > 0, Names: s.Names, MinShown: s.MinShown, Language: s.Language,
		Theme: s.Theme, Links: h.links, OpensAt: s.OpensAt, ClosesAt: s.ClosesAt, EndedAt: since, KeepDays: s.KeepDays, ClearedAt: s.ClearedAt, Spelled: h.s.Site.Spelled}
	if n := slices.IndexFunc(h.interactions, func(i *interaction) bool { return i.ID == s.Focus }); n >= 0 {
		if i := h.interactions[n]; to == hosts || i.State == "live" || i.State == "locked" {
			out.Focus = s.Focus
		}
	}
	return out
}
