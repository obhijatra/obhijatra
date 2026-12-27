// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Event is something a participant did (contracts/live-v1.md, section 6).
type Event struct {
	ID     string          `json:"id"`
	Seq    int64           `json:"seq"`
	Type   string          `json:"type"`
	Target string          `json:"target"`
	Part   string          `json:"part"`
	Value  json.RawMessage `json:"value"`
	Used   int64           `json:"used"`
}

// Result says what became of an event. State is that of an item after it.
type Result struct {
	ID     string `json:"id"`
	Result string `json:"result"`
	Code   string `json:"code,omitempty"`
	State  string `json:"state,omitempty"`
}

const (
	maxEvents = 50
	maxBatch  = 500
	// gather is how long events are collected before they are saved together: people answer at the same
	// moment, and saving once for all is far less work than once for each.
	gather = 20 * time.Millisecond
	// saving is how long that may take.
	saving = 30 * time.Second
	// A participant may ask freeQuestions questions at once, then one every questionEvery.
	freeQuestions = 3
	questionEvery = 10_000
)

var (
	errOld      = errors.New("old")
	errSame     = errors.New("same")
	errLate     = errors.New("late")
	errAnswered = errors.New("answered")
	errFast     = errors.New("too_fast")
	errName     = errors.New("name_refused")
	errGone     = errors.New("gone")
)

// job is what one request sends.
type job struct {
	join    *joining // or nil
	person  string
	at      int64
	events  []Event
	results []Result
	err     error
	done    chan struct{}
}

// send saves what a participant sends and returns when that is certain.
func (h *hub) send(ctx context.Context, j *job) ([]Result, error) {
	j.at, j.done = h.s.Site.Clock.Ms(), make(chan struct{})
	h.queue.Lock()
	h.jobs = append(h.jobs, j)
	start := !h.flushing
	h.flushing = true
	h.queue.Unlock()
	if start {
		held := h.s.hold(h)
		go func() {
			if held {
				defer h.s.release(h)
			}
			h.flush()
		}()
	}
	select {
	case <-j.done:
		return j.results, j.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// flush saves what is waiting until nothing is.
func (h *hub) flush() {
	time.Sleep(gather)
	for {
		h.queue.Lock()
		n, events := 0, 0
		for n < len(h.jobs) && (n == 0 || events+len(h.jobs[n].events) < maxBatch) {
			events += 1 + len(h.jobs[n].events)
			n++
		}
		jobs := h.jobs[:n:n]
		h.jobs = h.jobs[n:]
		if n == 0 {
			h.flushing = false
			h.jobs = nil
		}
		h.queue.Unlock()
		if n == 0 {
			return
		}
		h.save(jobs)
	}
}

// effects is what a batch changes in memory, once it is saved.
type effects struct {
	touched []func()
	count   map[string]int64
	names   map[string]string
}

func (h *hub) save(jobs []*job) {
	h.mu.Lock()
	defer h.mu.Unlock()
	replied := false
	answer := func() {
		if !replied {
			replied = true
			for _, j := range jobs {
				close(j.done)
			}
		}
	}
	defer func() {
		if p := recover(); p != nil && !replied {
			h.s.Site.Log.Error("panic", "session", h.id, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			for _, j := range jobs {
				j.err = errors.New("live events could not be saved")
			}
		}
		answer()
	}()
	if h.deleted {
		for _, j := range jobs {
			j.err = store.ErrNotFound
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), saving)
	defer cancel()
	come := map[string]store.LivePerson{}
	for _, j := range jobs {
		if j.join == nil || h.tokens[j.join.kept] != "" || come[j.join.kept].ID != "" {
			continue
		}
		p, err := h.admit(j.join)
		if err == nil && len(h.names)+len(come) >= h.s.Most {
			err = errFull
		}
		if j.err = err; err == nil {
			come[p.Token] = p
		}
	}
	var fx effects
	err := h.s.Site.DB.Write(ctx, func(t *store.Tx) error {
		fx = effects{count: map[string]int64{}, names: map[string]string{}}
		active, err := t.ProjectActive(h.session.Project)
		if err != nil {
			return err
		}
		h.active.Store(active)
		for _, p := range come {
			if _, err := t.CreateLivePerson(p); err != nil {
				return err
			}
		}
		for _, j := range jobs {
			j.results = make([]Result, len(j.events))
			for i, e := range j.events {
				if j.results[i], err = h.take(t, &fx, j, e); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		for _, j := range jobs {
			j.err = either(j.err, err)
		}
		return
	}
	if len(come) > 0 {
		h.pub.Lock()
		for _, p := range come {
			h.tokens[p.Token], h.names[p.ID] = p.ID, p.Name
		}
		h.pub.Unlock()
	}
	for _, touch := range fx.touched {
		touch()
	}
	for i, n := range fx.count {
		h.count[i] += n
	}
	if len(fx.names) > 0 {
		h.rename(fx.names)
	}
	h.joined = h.joined || len(come) > 0
	answer()
	if len(h.dirty) > 0 || h.joined {
		h.soon(ctx)
	}
}

// rename notes the names that participants have now. The caller holds h.mu.
func (h *hub) rename(names map[string]string) {
	h.pub.Lock()
	for person, name := range names {
		if _, there := h.names[person]; there {
			h.names[person] = name
		}
	}
	h.pub.Unlock()
	for _, i := range h.interactions {
		switch {
		case i.Kind == Quiz:
			h.touch(i.ID, "", false, false).stand = true
		case listed(i.Kind):
			h.touch(i.ID, "", true, true)
		}
	}
}

// take saves one event, if it may be, and says what became of it. An error is one of the database.
func (h *hub) take(t *store.Tx, fx *effects, j *job, e Event) (Result, error) {
	state, err := h.apply(t, fx, j, e)
	out := Result{ID: e.ID, Result: "taken", State: state}
	switch {
	case err == nil:
	case errors.Is(err, errOld), errors.Is(err, errSame), errors.Is(err, errLate):
		out.Result = err.Error()
	case errors.Is(err, errValue), errors.Is(err, errLong), errors.Is(err, errMany), errors.Is(err, errNotOpen), errors.Is(err, errAnswered),
		errors.Is(err, errFast), errors.Is(err, errName), errors.Is(err, errGone):
		out.Result, out.Code = "refused", err.Error()
	default:
		return out, err
	}
	return out, nil
}

func (h *hub) apply(t *store.Tx, fx *effects, j *job, e Event) (state string, err error) {
	if !id.Valid(e.ID) || e.Seq < 1 || e.Seq > 1<<53 {
		return "", errValue
	}
	if !h.active.Load() {
		return "", errNotOpen
	}
	switch e.Type {
	case "answer", "clear":
		i := h.find(e.Target)
		if i == nil || i.State == "draft" {
			return "", errGone
		}
		if i.Kind == Quiz {
			return "", h.quizAnswer(t, fx, j, e, i)
		}
		return "", h.answer(t, fx, j, e, i)
	case "item":
		return h.newItem(t, fx, j, e)
	case "edit", "withdraw":
		return h.ownItem(t, fx, j, e)
	case "vote", "react":
		return "", h.vote(t, fx, j, e)
	case "reply":
		return h.replyTo(t, fx, j, e)
	case "name":
		return "", h.name(t, fx, j, e)
	}
	return "", errValue
}

// takes says whether an interaction takes something that arrives at this time.
func (h *hub) takes(i *interaction, at int64) error {
	state, since := sessionState(h.session, at)
	if state == "draft" || state == "soon" || i.State == "draft" {
		return errNotOpen
	}
	stop := int64(0)
	if state == "ended" {
		stop = since
	}
	if i.State != "live" && (stop == 0 || i.StoppedAt < stop) {
		stop = i.StoppedAt
	}
	if (state == "ended" || i.State != "live") && at > stop+lateGrace {
		return errLate
	}
	return nil
}

func (h *hub) answer(t *store.Tx, fx *effects, j *job, e Event, i *interaction) error {
	if listed(i.Kind) || e.Part != "" {
		return errValue
	}
	a := store.LiveAnswer{Interaction: i.ID, Person: j.person, Seq: e.Seq, Event: e.ID}
	was, err := t.LiveAnswerOf(i.ID, "", j.person)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return err
	case was.Event == e.ID:
		return errSame
	case !later(e, was.Seq, was.Event):
		return errOld
	}
	if err := h.takes(i, j.at); err != nil {
		return err
	}
	if e.Type == "answer" {
		var v Value
		if strictly(e.Value, &v) != nil {
			return errValue
		}
		if v, err = v.tidy(i.Kind, i.content); err != nil {
			return err
		}
		a.Value = json.RawMessage(store.JSON(v))
	}
	if _, err := t.PutLiveAnswer(a); err != nil {
		return err
	}
	texts := i.Kind == Survey && slices.ContainsFunc(i.content.Parts, func(p Part) bool { return p.Kind == Text })
	fx.touched = append(fx.touched, func() { h.touch(i.ID, "", texts, true) })
	return nil
}

// later reports whether an event replaces one with this number and ID.
func later(e Event, seq int64, event string) bool {
	return e.Seq > seq || e.Seq == seq && e.ID > event
}

func (h *hub) quizAnswer(t *store.Tx, fx *effects, j *job, e Event, i *interaction) error {
	was, err := t.LiveAnswerOf(i.ID, e.Part, j.person)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return err
	case was.Event == e.ID:
		return errSame
	default:
		return errAnswered
	}
	p, on := i.part()
	if _, known := i.content.part(e.Part); !known || e.Type != "answer" {
		return errValue
	}
	if !on || p.ID != e.Part {
		if n := slices.IndexFunc(i.content.Parts, func(p Part) bool { return p.ID == e.Part }); !slices.Contains(i.step.Asked, n+1) {
			return errNotOpen
		}
		return errLate
	}
	if i.step.Phase != asking && i.step.Phase != stopped || j.at > i.step.EndsAt+lateAnswer {
		return errLate
	}
	if state, _ := sessionState(h.session, j.at); state != "open" || i.State != "live" {
		return errLate
	}
	var v Value
	if strictly(e.Value, &v) != nil {
		return errValue
	}
	most := 1
	if p.many() {
		most = len(p.Options)
	}
	if v, err = v.tidy(Choice, Content{Options: p.Options, Min: 1, Max: most}); err != nil {
		return err
	}
	allowed := int64(p.Seconds) * 1000
	a := store.LiveAnswer{Interaction: i.ID, Part: p.ID, Person: j.person, Value: json.RawMessage(store.JSON(v)), Seq: e.Seq, Event: e.ID,
		Used: timeUsed(e.Used, j.at-i.step.StartedAt, allowed), Right: right(p.correct(), v.Options)}
	if a.Right {
		a.Points = points(i.content.Speed, a.Used, allowed)
	}
	if _, err := t.PutLiveAnswer(a); err != nil {
		return err
	}
	fx.touched = append(fx.touched, func() { h.touch(i.ID, p.ID, false, false) })
	return nil
}

// said is the value of an event about an item.
type said struct {
	Item     string `json:"item"`
	Text     string `json:"text"`
	Label    string `json:"label"`
	Named    bool   `json:"named"`
	Vote     int64  `json:"vote"`
	Reaction string `json:"reaction"`
	Name     string `json:"name"`
}

func (e Event) said() (v said, err error) {
	if len(e.Value) == 0 {
		return v, nil
	}
	if strictly(e.Value, &v) != nil {
		return v, errValue
	}
	return v, nil
}

// wording checks the text of an item.
func wording(s string, most int) (string, error) {
	s = lines(s)
	switch {
	case s == "" || !plain(s):
		return s, errValue
	case letters(s) > most:
		return s, errLong
	}
	return s, nil
}

func (h *hub) newItem(t *store.Tx, fx *effects, j *job, e Event) (string, error) {
	i := h.find(e.Target)
	if i == nil || i.State == "draft" {
		return "", errGone
	}
	v, err := e.said()
	if err != nil {
		return "", err
	}
	if !listed(i.Kind) || !id.Valid(v.Item) {
		return "", errValue
	}
	if was, err := t.LiveItem(h.id, v.Item); err == nil {
		if was.Person != j.person || was.Interaction != i.ID {
			return "", errValue
		}
		return was.State, errSame
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	if err := h.takes(i, j.at); err != nil {
		return "", err
	}
	c := i.content
	if i.Kind == Questions && !c.Asking {
		return "", errNotOpen
	}
	text, err := wording(v.Text, c.Length)
	if err != nil {
		return "", err
	}
	if v.Label != "" && (!c.OwnLabels || !slices.ContainsFunc(c.Labels, func(l Label) bool { return l.ID == v.Label })) {
		return "", errValue
	}
	own, _, err := t.CountLiveItems(i.ID, j.person)
	if err != nil {
		return "", err
	}
	most := int64(c.Entries)
	if i.Kind == Questions {
		most = maxQuestions
	}
	if own >= most || h.count[i.ID]+fx.count[i.ID] >= maxItems {
		return "", errMany
	}
	if i.Kind == Questions && !h.s.limits.allow("question|"+i.ID+"|"+j.person, freeQuestions, 1000.0/questionEvery) {
		return "", errFast
	}
	m := store.LiveItem{ID: v.Item, Interaction: i.ID, Person: j.person, Text: text, Label: v.Label, Named: h.named(fx, j.person, v.Named), At: j.at, Seq: e.Seq, Event: e.ID}
	h.put(&m, i, j.at)
	if ok, err := t.CreateLiveItem(m); err != nil || !ok {
		return "", either(err, errValue) // the ID is that of an item in another session
	}
	fx.count[i.ID]++
	fx.touched = append(fx.touched, func() { h.touch(i.ID, "", m.State == "shown", true) })
	return m.State, nil
}

func either(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// named reports whether an item shows the name of its author.
func (h *hub) named(fx *effects, person string, wants bool) bool {
	name, now := fx.names[person]
	if !now {
		name = h.names[person]
	}
	return name != "" && (wants || h.session.Names == "needed")
}

// put decides whether others see an item at once (contracts/live-v1.md, section 4).
func (h *hub) put(m *store.LiveItem, i *interaction, at int64) {
	m.Held = h.blocked.In(m.Text)
	if m.Held || i.Kind == Questions && i.content.Moderated {
		m.State, m.ShownAt = "waiting", 0
		return
	}
	m.State = "shown"
	if m.ShownAt == 0 {
		m.ShownAt = at
	}
}

// itemFor finds an item or a reply that an event is about, and its interaction.
func (h *hub) itemFor(t *store.Tx, target string) (store.LiveItem, *interaction, error) {
	if !id.Valid(target) {
		return store.LiveItem{}, nil, errValue
	}
	m, err := t.LiveItem(h.id, target)
	if errors.Is(err, store.ErrNotFound) {
		return m, nil, errGone
	}
	if err != nil {
		return m, nil, err
	}
	i := h.find(m.Interaction)
	if i == nil || i.State == "draft" {
		return m, nil, errGone
	}
	return m, i, nil
}

func (h *hub) ownItem(t *store.Tx, fx *effects, j *job, e Event) (string, error) {
	v, err := e.said()
	if err != nil {
		return "", err
	}
	m, i, err := h.itemFor(t, e.Target)
	if err != nil {
		return "", err
	}
	switch {
	case m.Person != j.person:
		return "", errValue
	case m.Event == e.ID:
		return m.State, errSame
	case !later(e, m.Seq, m.Event):
		return m.State, errOld
	case m.State == "gone":
		return m.State, errGone
	}
	if err := h.takes(i, j.at); err != nil {
		return "", err
	}
	was := m.State
	m.Seq, m.Event = e.Seq, e.ID
	if e.Type == "withdraw" {
		m.State, m.Text, m.Label, m.Group = "gone", "", "", ""
	} else {
		if m.State == "answered" || m.State == "dismissed" || m.ShownAt > 0 && j.at > m.ShownAt+editTime {
			return "", errNotOpen
		}
		if m.Text, err = wording(v.Text, i.content.Length); err != nil {
			return "", err
		}
		h.put(&m, i, j.at)
	}
	if err := t.PutLiveItem(m); err != nil {
		return "", err
	}
	if m.State == "gone" && m.Parent == "" {
		fx.count[i.ID]--
	}
	fx.touched = append(fx.touched, func() { h.touch(i.ID, "", was != "waiting" || m.State == "shown", true) })
	return m.State, nil
}

func (h *hub) vote(t *store.Tx, fx *effects, j *job, e Event) error {
	v, err := e.said()
	if err != nil {
		return err
	}
	m, i, err := h.itemFor(t, e.Target)
	if err != nil {
		return err
	}
	vote := store.LiveVote{Item: m.ID, Person: j.person, Seq: e.Seq, Event: e.ID}
	switch {
	case m.Person == j.person || m.Parent != "":
		return errValue
	case e.Type == "vote":
		if i.Kind != Questions || v.Vote < -1 || v.Vote > 1 || v.Vote < 0 && !i.content.Down {
			return errValue
		}
		vote.Vote = v.Vote
	default:
		if i.Kind == Questions || v.Reaction != "" && !slices.Contains(store.LiveReactions, v.Reaction) {
			return errValue
		}
		vote.Reaction = v.Reaction
	}
	was, err := t.LiveVoteOf(m.ID, j.person)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return err
	case was.Event == e.ID:
		return errSame
	case !later(e, was.Seq, was.Event):
		return errOld
	}
	if m.State != "shown" && m.State != "answered" {
		return errGone
	}
	if err := h.takes(i, j.at); err != nil {
		return err
	}
	if i.Kind == Questions && !i.content.Voting || i.Kind != Questions && !i.content.Reactions || m.State == "answered" {
		return errNotOpen
	}
	if _, err := t.PutLiveVote(vote); err != nil {
		return err
	}
	fx.touched = append(fx.touched, func() { h.touch(i.ID, "", true, true) })
	return nil
}

// maxReplies is how many replies one participant can write in an interaction.
const maxReplies = 100

func (h *hub) replyTo(t *store.Tx, fx *effects, j *job, e Event) (string, error) {
	v, err := e.said()
	if err != nil {
		return "", err
	}
	if !id.Valid(v.Item) {
		return "", errValue
	}
	if was, err := t.LiveItem(h.id, v.Item); err == nil {
		if was.Person != j.person || was.Parent != e.Target {
			return "", errValue
		}
		return was.State, errSame
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	to, i, err := h.itemFor(t, e.Target)
	if err != nil {
		return "", err
	}
	if i.Kind != Questions || to.Parent != "" {
		return "", errValue
	}
	if to.State != "shown" && to.State != "answered" {
		return "", errGone
	}
	if err := h.takes(i, j.at); err != nil {
		return "", err
	}
	if i.content.Replies != "all" {
		return "", errNotOpen
	}
	text, err := wording(v.Text, i.content.Length)
	if err != nil {
		return "", err
	}
	n, err := t.CountLiveReplies(i.ID, j.person)
	if err != nil {
		return "", err
	}
	if n >= maxReplies {
		return "", errMany
	}
	if !h.s.limits.allow("question|"+i.ID+"|"+j.person, freeQuestions, 1000.0/questionEvery) {
		return "", errFast
	}
	m := store.LiveItem{ID: v.Item, Interaction: i.ID, Parent: to.ID, Person: j.person, Text: text, Named: h.named(fx, j.person, v.Named), At: j.at, Seq: e.Seq, Event: e.ID}
	h.put(&m, i, j.at)
	if ok, err := t.CreateLiveItem(m); err != nil || !ok {
		return "", either(err, errValue)
	}
	fx.touched = append(fx.touched, func() { h.touch(i.ID, "", m.State == "shown", true) })
	return m.State, nil
}

// maxName is how long a name may be.
const maxName = 60

// naming checks a name that a participant gives.
func (h *hub) naming(name string) (string, error) {
	name = line(name)
	switch {
	case h.session.Names == "off" && name != "", name == "" && h.session.Names == "needed", !plain(name), letters(name) > maxName, h.blocked.In(name):
		return name, errName
	}
	return name, nil
}

func (h *hub) name(t *store.Tx, fx *effects, j *job, e Event) error {
	v, err := e.said()
	if err != nil {
		return err
	}
	name, err := h.naming(v.Name)
	if err != nil {
		return err
	}
	p := store.LivePerson{ID: j.person, Name: name, Seq: e.Seq, Event: e.ID}
	ok, err := t.NameLivePerson(p)
	if err != nil {
		return err
	}
	if !ok {
		event, err := t.LivePersonEvent(j.person)
		if errors.Is(err, store.ErrNotFound) {
			return errGone
		}
		if err == nil && event == e.ID {
			err = errSame
		}
		return either(err, errOld)
	}
	fx.names[j.person] = name
	return nil
}
