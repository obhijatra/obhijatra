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
	errNotSaved = errors.New("live events could not be saved")
)

// job is what one request sends.
type job struct {
	join    *joining // or nil
	comes   *store.LivePerson
	person  string
	at      int64
	events  []Event
	asked   map[string]bool // the events for which a question was allowed, however often they are saved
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
	count   map[string]int64 // entries more, or fewer
	made    map[string]int64 // new entries
	names   map[string]string
}

// save saves what some requests have sent, all together. If that does not work, it saves each by itself, so
// that nobody can spoil the answers of others.
func (h *hub) save(jobs []*job) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), saving)
	defer cancel()
	told := 0
	defer func() {
		if p := recover(); p != nil {
			h.s.Site.Log.Error("panic", "session", h.id, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
		}
		for _, j := range jobs[told:] {
			j.err = errNotSaved
			close(j.done)
		}
	}()
	h.admitAll(ctx, jobs)
	err := h.together(ctx, jobs)
	apart := len(jobs) > 1 && err != nil && ctx.Err() == nil && !errors.Is(err, store.ErrBusy) && !errors.Is(err, store.ErrNotFound)
	if apart {
		h.s.Site.Log.Warn("live events are saved one by one", "session", h.id, "error", err)
	}
	for _, j := range jobs {
		if apart {
			err = h.together(ctx, []*job{j})
		}
		j.err = either(j.err, err)
		close(j.done)
		told++
	}
	if len(h.dirty) > 0 || h.joined || h.unsure {
		h.soon(ctx)
	}
}

// admitAll decides who of those who want to come in may.
func (h *hub) admitAll(ctx context.Context, jobs []*job) {
	if h.deleted {
		return
	}
	var come []*job
	seen := map[string]bool{}
	for _, j := range jobs {
		if j.join == nil || h.tokens[j.join.kept] != "" || seen[j.join.kept] {
			continue
		}
		p, err := h.admit(j.join)
		if j.err = err; err == nil {
			seen[p.Token], j.comes = true, &p
			come = append(come, j)
		}
	}
	over := len(h.names) + len(come) - h.s.Most
	if over <= 0 || len(come) == 0 {
		return
	}
	free, err := h.makeRoom(ctx, jobs, over)
	if err != nil {
		h.s.Site.Log.Warn("no places could be freed in a live session", "session", h.id, "error", err)
	}
	for _, j := range come[max(0, len(come)-over+free):] {
		j.comes, j.err = nil, errFull
	}
}

// idleAfter is how long somebody has a place in a full session who has joined and does nothing.
const idleAfter = 60_000

// makeRoom frees places of participants who are not here and have given nothing, also not in what is waiting to be
// saved. Their pages can join again with the same key, if there is room.
func (h *hub) makeRoom(ctx context.Context, jobs []*job, want int) (int, error) {
	now := h.s.Site.Clock.Ms()
	if now < h.loadedAt+idleAfter {
		return 0, nil // the server was started a moment ago, and nobody can be back yet
	}
	h.pub.Lock()
	h.present(now)
	h.pub.Unlock()
	giving := map[string]bool{}
	h.queue.Lock()
	for _, j := range append(slices.Clip(jobs), h.jobs...) {
		giving[j.person] = true
	}
	h.queue.Unlock()
	var gone map[string]bool
	through := false
	if err := h.s.Site.DB.Write(ctx, func(t *store.Tx) error {
		gone, through = map[string]bool{}, false
		idle, err := t.IdleLivePeople(h.id)
		if err != nil {
			return err
		}
		h.pub.RLock()
		defer h.pub.RUnlock()
		for _, person := range idle {
			if len(gone) == want {
				break
			}
			if giving[person] || h.here[person] != nil || h.came[person]+idleAfter > now {
				continue
			}
			if err := t.DeleteLivePerson(person); err != nil {
				return err
			}
			gone[person] = true
		}
		through = true
		return nil
	}); err != nil {
		h.unsure = h.unsure || through
		return 0, err
	}
	h.pub.Lock()
	defer h.pub.Unlock()
	for token, person := range h.tokens {
		if gone[person] {
			delete(h.tokens, token)
			delete(h.names, person)
			delete(h.meRev, person)
			delete(h.came, person)
		}
	}
	return len(gone), nil
}

// together saves what some requests have sent in one transaction, or nothing of it. The caller holds h.mu.
func (h *hub) together(ctx context.Context, jobs []*job) (err error) {
	defer func() {
		if p := recover(); p != nil {
			h.s.Site.Log.Error("panic", "session", h.id, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			err = errNotSaved
		}
	}()
	if h.deleted {
		return store.ErrNotFound
	}
	var come []store.LivePerson
	for _, j := range jobs {
		if j.comes != nil {
			come = append(come, *j.comes)
		}
	}
	var fx effects
	through := false
	if err := h.s.Site.DB.Write(ctx, func(t *store.Tx) error {
		through = false
		fx = effects{count: map[string]int64{}, made: map[string]int64{}, names: map[string]string{}}
		active, err := t.ProjectActive(h.session.Project)
		if err != nil {
			return err
		}
		if h.active.Swap(active) != active {
			h.tellAll = true // open pages have to be told
		}
		for i, p := range come {
			new, err := t.CreateLivePerson(p)
			if err == nil && !new {
				// They came in before, only the database could not say so.
				come[i], err = t.LivePersonWith(p.Session, p.Token)
			}
			if err != nil {
				return err
			}
		}
		for _, j := range jobs {
			if _, there := h.names[j.person]; !there && len(j.events) > 0 {
				j.err = errJoin // somebody else has their place now
				continue
			}
			j.results = make([]Result, len(j.events))
			for i, e := range j.events {
				if j.results[i], err = h.take(t, &fx, j, e); err != nil {
					return err
				}
			}
		}
		through = true
		return nil
	}); err != nil {
		h.unsure = h.unsure || through // it may be there all the same, if only the answer of the database was lost
		return err
	}
	if len(come) > 0 {
		h.pub.Lock()
		for _, p := range come {
			h.tokens[p.Token], h.names[p.ID], h.came[p.ID] = p.ID, p.Name, h.s.Site.Clock.Ms()
		}
		h.pub.Unlock()
	}
	for _, touch := range fx.touched {
		touch()
	}
	for i, n := range fx.count {
		h.count[i] += n
	}
	for i, n := range fx.made {
		h.made[i] += n
	}
	if len(fx.names) > 0 {
		h.rename(fx.names)
	}
	h.joined = h.joined || len(come) > 0
	return nil
}

// rename notes the names that participants have now. The caller holds h.mu.
func (h *hub) rename(names map[string]string) {
	h.pub.Lock()
	for person, name := range names {
		if _, there := h.names[person]; there {
			h.names[person] = name
			h.tellSome[person] = true // which of their entries have it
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
	case errors.Is(err, store.ErrText):
		out.Result, out.Code = "refused", errValue.Error()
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
	if _, known := i.content.part(e.Part); !known || e.Type != "answer" {
		return errValue
	}
	was, err := t.LiveAnswerOf(i.ID, e.Part, j.person)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return err
	case was.Event == e.ID:
		return errSame
	case was.Value != nil:
		return errAnswered
	case !later(e, was.Seq, was.Event): // from before a host has cleared the answers
		return errOld
	}
	n := slices.IndexFunc(i.content.Parts, func(p Part) bool { return p.ID == e.Part }) + 1
	if !slices.Contains(i.step.Asked, n) {
		return errNotOpen
	}
	if n != i.step.N || !i.step.taking() || j.at > h.stopOf(i, j.at)+lateAnswer {
		return errLate
	}
	p := i.content.Parts[n-1]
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
	fx.touched = append(fx.touched, func() { h.touch(i.ID, p.ID, false, false).stand = i.step.Phase == finished || i.State == "closed" })
	return nil
}

// stopOf is when the question of a quiz that is on stops, or has stopped: by itself or by a host, or because the
// quiz or the session was stopped.
func (h *hub) stopOf(i *interaction, now int64) int64 {
	stop := i.step.EndsAt
	if i.State != "live" {
		stop = min(stop, i.StoppedAt)
	}
	if state, since := sessionState(h.session, now); state == "ended" {
		stop = min(stop, since)
	}
	return stop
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
	own, ever, err := t.CountLiveItemsOf(i.ID, j.person)
	if err != nil {
		return "", err
	}
	most := int64(c.Entries)
	if i.Kind == Questions {
		most = maxQuestions
	}
	if own >= most || ever >= most+maxRemoved || h.count[i.ID]+fx.count[i.ID] >= maxItems || h.made[i.ID]+fx.made[i.ID] >= maxMade {
		return "", errMany
	}
	if i.Kind == Questions && !h.mayAsk(j, e, i) {
		return "", errFast
	}
	m := store.LiveItem{ID: v.Item, Interaction: i.ID, Person: j.person, Name: h.named(fx, j.person, v.Named), Text: text, Label: v.Label, At: j.at, Seq: e.Seq, Event: e.ID}
	h.put(&m, i, j.at)
	if ok, err := t.CreateLiveItem(m); err != nil || !ok {
		return "", either(err, errValue) // the ID is that of an item in another session
	}
	fx.count[i.ID]++
	fx.made[i.ID]++
	fx.touched = append(fx.touched, func() { h.touch(i.ID, "", m.State == "shown", true) })
	return m.State, nil
}

// mayAsk takes one of the questions that a participant may ask now. When what they have sent is saved a second time,
// because the first did not work, it takes none again.
func (h *hub) mayAsk(j *job, e Event, i *interaction) bool {
	if j.asked[e.ID] {
		return true
	}
	if !h.s.limits.allow("question|"+i.ID+"|"+j.person, freeQuestions, 1000.0/questionEvery) {
		return false
	}
	if j.asked == nil {
		j.asked = map[string]bool{}
	}
	j.asked[e.ID] = true
	return true
}

func either(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// maxRemoved is how many entries somebody can take back in an interaction before they cannot write any more, and
// maxMade how many an interaction can have had: each leaves something behind (see live_items).
const (
	maxRemoved = 100
	maxMade    = 4 * maxItems
)

// named returns the name that stands beside what somebody writes: theirs, if they want it there.
func (h *hub) named(fx *effects, person string, wants bool) string {
	name, now := fx.names[person]
	if !now {
		name = h.names[person]
	}
	if !wants || h.session.Names == "off" {
		return ""
	}
	return name
}

// put decides whether others see an item at once (contracts/live-v1.md, section 4).
func (h *hub) put(m *store.LiveItem, i *interaction, at int64) {
	m.Held = h.blocked.In(m.Text)
	if m.Held || i.content.Moderated {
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
		if err := remove(t, &m); err != nil {
			return "", err
		}
	} else {
		if m.State == "answered" || m.State == "dismissed" || m.ShownAt > 0 && j.at > m.ShownAt+editTime {
			return "", errNotOpen
		}
		if m.Text, err = wording(v.Text, i.content.Length); err != nil {
			return "", err
		}
		m.Name = h.named(fx, j.person, m.Name != "")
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

// remove empties an item that is not to be there any more, and does away with the replies to it.
func remove(t *store.Tx, m *store.LiveItem) error {
	m.State, m.Name, m.Text, m.Label, m.Group = "gone", "", "", "", ""
	return t.DropLiveReplies(m.ID)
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
	if !h.mayAsk(j, e, i) {
		return "", errFast
	}
	m := store.LiveItem{ID: v.Item, Interaction: i.ID, Parent: to.ID, Person: j.person, Name: h.named(fx, j.person, v.Named), Text: text, At: j.at, Seq: e.Seq, Event: e.ID}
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
	if state, since := sessionState(h.session, j.at); state == "ended" && j.at > since+lateGrace {
		if _, event, err := t.LiveNameOf(j.person); err != nil || event != e.ID {
			return either(err, errLate)
		}
		return errSame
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
		now, event, err := t.LiveNameOf(j.person)
		if errors.Is(err, store.ErrNotFound) {
			return errGone
		}
		if err == nil && event == e.ID {
			fx.names[j.person] = now // a host may have taken it away since
			err = errSame
		}
		return either(err, errOld)
	}
	fx.names[j.person] = name
	var seen []string // where a host has looked at what is up, with the name beside it
	for _, i := range h.interactions {
		if i.content.Moderated {
			seen = append(seen, i.ID)
		}
	}
	return t.NameLiveItems(j.person, name, seen)
}
