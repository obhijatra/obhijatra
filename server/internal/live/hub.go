// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Times of a hub, in milliseconds.
const (
	totalsEvery = 1000   // totals and counts change at most once in this time
	hereFor     = 10_000 // someone who asks without a stream counts as here for so long
	lookEvery   = 5_000  // how often to see who is still here
	writingFor  = 6_000  // someone whose page last said so then is still writing
	projectLook = 30_000 // how often to see whether the project is still in use
	hubIdle     = time.Minute
	maxLists    = 200      // pages of lists kept ready
	maxWait     = 3600_000 // how long the timer waits at most; then it looks again
)

// The numbers of changes (contracts/live-v1.md, section 5) grow with the clock, and with every change. Their
// last digits are the mark of this hub: a page that has a number from before the server was started again
// gets everything, also when the clock was set back in between.
const revMarks = 1024

func (h *hub) nextRev(now int64) int64 { return max(h.rev+revMarks, now*revMarks+h.mark) }

// knows reports whether the page that has seen everything up to this number has it from this hub. The caller
// holds pub.
func (h *hub) knows(rev int64) bool { return rev >= h.base && rev <= h.rev && rev%revMarks == h.mark }

// hub is one session in memory, for as long as somebody has to do with it. The database has everything that
// must last; a hub makes sure that many people can watch without each of them asking it.
type hub struct {
	s  *Service
	id string

	loading sync.Mutex // held while it is read for the first time
	loaded  atomic.Bool
	users   int         // guarded by Service.mu, like idle
	idle    *time.Timer // drops the hub when nobody has used it for a while

	// mu lets one change after another in. It guards everything down to the timer; standings, tokens,
	// names and screens change only while pub is held as well, so either is enough for reading them.
	mu           sync.Mutex
	active       atomic.Bool // the project is in use
	deleted      bool        // the session is not there any more
	unsure       bool        // the database may have saved something without being able to say so
	lookedAt     int64
	session      store.LiveSession
	links        []Link
	blocked      Blocked
	interactions []*interaction
	totals       map[string]*Totals
	standings    map[string]*standings
	pointed      map[string]*store.LiveItem // what hosts point at
	readable     map[string]string          // which lists participants can read
	changed      map[string]listRevs
	count        map[string]int64 // items of an interaction
	made         map[string]int64 // with those that were removed
	dirty        map[string]*dirt
	joined       bool // somebody has joined since
	refreshed    int64
	tokens       map[string]string // MAC of the token → participant
	names        map[string]string // participant → name
	came         map[string]int64  // when somebody joined, if the hub was there
	screens      map[string]bool   // MACs of the tokens of screens
	// Whom to tell next time about something that their page cannot know: some, all, or all about their
	// standing in a quiz.
	tellSome          map[string]bool
	tellAll, tellQuiz bool
	timer             *time.Timer
	timerAt           int64

	// pub guards what pages get.
	pub     sync.RWMutex
	meRev   map[string]int64 // when somebody was told last
	allRev  int64
	quizRev int64
	rev     int64
	base    int64
	mark    int64
	// loadedAt is when it was read from the database.
	loadedAt int64
	views    [3]view
	here     map[string]*presence
	lines    map[string]*listening // the streams of pages
	writing  map[string]writer     // by participant

	listing sync.Mutex
	lists   map[string]readyList

	queue    sync.Mutex
	jobs     []*job
	flushing bool
}

// listRevs is when the list of an interaction changed last, for everybody and for hosts.
type listRevs struct{ shown, hosts int64 }

// dirt says what has to be added up again.
type dirt struct {
	parts        map[string]bool // questions of a quiz
	shown, hosts bool            // the list has changed for everybody, or for hosts
	stand, all   bool            // the standings of a quiz, or everything
}

type presence struct {
	streams int
	asked   int64
}

type readyList struct {
	changed int64
	body    []byte
}

// object is a piece of a view and when it changed last.
type object struct {
	rev  int64
	json []byte
}

// view is what one audience sees.
type view struct {
	session, notice, counts object
	things                  map[string]object
	order                   []string
	gone                    map[string]int64
	ready                   map[int64][]byte // answers by what the page has
	wake                    chan struct{}
}

func (s *Service) newHub(session string) *hub {
	h := &hub{s: s, id: session, mark: rand.Int64N(revMarks), totals: map[string]*Totals{}, standings: map[string]*standings{}, pointed: map[string]*store.LiveItem{}, readable: map[string]string{}, changed: map[string]listRevs{},
		count: map[string]int64{}, made: map[string]int64{}, dirty: map[string]*dirt{}, tokens: map[string]string{}, names: map[string]string{}, came: map[string]int64{}, screens: map[string]bool{}, meRev: map[string]int64{}, tellSome: map[string]bool{}, here: map[string]*presence{}, lines: map[string]*listening{}, writing: map[string]writer{}, lists: map[string]readyList{}}
	for i := range h.views {
		h.views[i] = view{things: map[string]object{}, gone: map[string]int64{}, ready: map[int64][]byte{}, wake: make(chan struct{})}
	}
	return h
}

// load reads the session. Afterwards the hub knows better than the database what is new, because every change
// goes through it.
func (h *hub) load(ctx context.Context) error {
	h.loading.Lock()
	defer h.loading.Unlock()
	if h.loaded.Load() {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.loadedAt = h.s.Site.Clock.Ms()
	h.pub.Lock()
	h.base = h.loadedAt*revMarks + h.mark
	h.rev = h.base
	h.pub.Unlock()
	h.unsure = true
	if err := h.refresh(ctx, true); err != nil {
		return err
	}
	h.loaded.Store(true)
	return nil
}

// read takes from the database what the hub keeps of a session. The caller holds h.mu.
func (h *hub) read(ctx context.Context) error {
	var ps []store.LivePerson
	var walls []string
	var as stored
	var now, ever map[string]int64
	if err := h.s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		if as, err = readStored(t, h.id); err != nil {
			return err
		}
		if ps, err = t.LivePeople(h.id); err != nil {
			return err
		}
		if walls, err = t.LiveScreens(h.id); err != nil {
			return err
		}
		now, ever = map[string]int64{}, map[string]int64{}
		for _, i := range as.interactions {
			if listed(i.Kind) {
				if now[i.ID], ever[i.ID], err = t.CountLiveItems(i.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	h.keep(as)
	h.count, h.made = now, ever
	h.pub.Lock()
	defer h.pub.Unlock()
	clear(h.tokens)
	clear(h.names)
	for _, p := range ps {
		h.tokens[p.Token], h.names[p.ID] = p.ID, p.Name
	}
	for _, token := range walls {
		h.screens[token] = true
	}
	h.unsure, h.tellAll = false, true
	return nil
}

// vanish is for a session that is not there any more. The caller holds h.mu.
func (h *hub) vanish() {
	h.s.drop(h)
	if h.timer != nil {
		h.timer.Stop()
	}
	h.deleted = true
	h.active.Store(false)
	h.pub.Lock()
	defer h.pub.Unlock()
	for i := range h.views {
		h.views[i].tell()
	}
}

// stored is a session with its interactions, read from the database.
type stored struct {
	session      store.LiveSession
	links        []Link
	blocked      Blocked
	interactions []*interaction
	active       bool
}

func readStored(t *store.Tx, session string) (out stored, err error) {
	if out.session, err = t.LiveSession(session); err != nil {
		return out, err
	}
	var blocked []string
	if err := errors.Join(json.Unmarshal(out.session.Links, &out.links), json.Unmarshal(out.session.Blocked, &blocked)); err != nil {
		return out, err
	}
	out.blocked = NewBlocked(blocked)
	is, err := t.LiveInteractions(session)
	if err != nil {
		return out, err
	}
	for _, i := range is {
		one, err := read(i)
		if err != nil {
			return out, err
		}
		out.interactions = append(out.interactions, one)
	}
	out.active, err = t.ProjectActive(out.session.Project)
	return out, err
}

// keep puts what was read in use. The caller holds h.mu.
func (h *hub) keep(s stored) {
	h.session, h.links, h.blocked, h.interactions = s.session, s.links, s.blocked, s.interactions
	h.active.Store(s.active)
}

func (h *hub) find(interaction string) *interaction {
	for _, i := range h.interactions {
		if i.ID == interaction {
			return i
		}
	}
	return nil
}

// touch notes that the answers to an interaction have changed.
func (h *hub) touch(interaction, part string, shown, hosts bool) *dirt {
	d := h.dirty[interaction]
	if d == nil {
		d = &dirt{parts: map[string]bool{}}
		h.dirty[interaction] = d
	}
	if part != "" {
		d.parts[part] = true
	}
	d.shown, d.hosts = d.shown || shown, d.hosts || shown || hosts
	return d
}

// refresh adds up what has changed and shows it. With all it does so for everything. The caller holds h.mu.
func (h *hub) refresh(ctx context.Context, all bool) error {
	now := h.s.Site.Clock.Ms()
	rev := h.nextRev(now)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if h.unsure {
		if err := h.read(ctx); err != nil {
			return err
		}
		all = true
	}
	totals, stands, pointed := map[string]*Totals{}, map[string]*standings{}, map[string]*store.LiveItem{}
	if all || len(h.dirty) > 0 || h.lookedAt+projectLook <= now {
		err := h.s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
			active, err := t.ProjectActive(h.session.Project)
			if err != nil {
				return err
			}
			if h.active.Swap(active) != active {
				h.tellAll = true
			}
			h.lookedAt = now
			for _, i := range h.interactions {
				d := h.dirty[i.ID]
				if !all && d == nil || i.State == "draft" {
					continue
				}
				stand := h.standings[i.ID]
				if i.Kind == Quiz && i.kept == nil && (all || d.all || d.stand || stand == nil) {
					if stand, err = h.stand(t, i); err != nil {
						return err
					}
					stands[i.ID] = stand
				}
				var only map[string]bool
				if !all && !d.all {
					only = d.parts
				}
				if totals[i.ID], err = h.totalsOf(t, i, stand, h.totals[i.ID], only); err != nil {
					return err
				}
				if i.step.Item != "" {
					m, err := t.LiveItem(h.id, i.step.Item)
					if err != nil && !errors.Is(err, store.ErrNotFound) {
						return err
					}
					if err == nil && m.State != "gone" {
						pointed[i.ID] = &m
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, i := range h.interactions {
		d := h.dirty[i.ID]
		if !all && d == nil {
			continue
		}
		delete(h.pointed, i.ID)
		if m := pointed[i.ID]; m != nil {
			h.pointed[i.ID] = m
		}
		if totals[i.ID] != nil {
			h.totals[i.ID] = totals[i.ID]
		}
		c := h.changed[i.ID]
		if all || d.shown {
			c.shown = rev
		}
		if all || d.hosts {
			c.hosts = rev
		}
		h.changed[i.ID] = c
		if listed(i.Kind) && h.totals[i.ID] != nil {
			t := *h.totals[i.ID]
			t.Changed = c.hosts
			h.totals[i.ID] = &t
		}
	}
	clear(h.dirty)
	if len(stands) > 0 {
		h.pub.Lock()
		maps.Copy(h.standings, stands)
		h.pub.Unlock()
		h.tellQuiz = true
	}
	h.refreshed = now
	h.publish(now, rev)
	return nil
}

// publish shows everybody what is different now. The caller holds h.mu.
func (h *hub) publish(now, rev int64) {
	for _, i := range h.interactions {
		// A page that has asked in between has an empty list.
		if can := h.open(i, now); can != h.readable[i.ID] {
			h.readable[i.ID] = can
			c := h.changed[i.ID]
			c.shown = rev
			h.changed[i.ID] = c
		}
	}
	var next [3]map[string][]byte
	var order [3][]string
	var session, notice [3][]byte
	for to := range next {
		next[to] = map[string][]byte{}
		for _, i := range h.interactions {
			if out := h.render(i, audience(to), now); out != nil {
				next[to][i.ID] = pack(out)
				order[to] = append(order[to], i.ID)
			}
		}
		session[to] = pack(h.sessionOut(audience(to), now))
		n := Notice{h.session.Notice, h.session.NoticeUntil}
		if n.Until > 0 && n.Until <= now {
			n = Notice{}
		}
		notice[to] = pack(n)
	}
	h.joined = false
	defer h.arm(now)
	h.pub.Lock()
	defer h.pub.Unlock()
	counts := pack(Counts{Joined: int64(len(h.names)) + h.session.Joined, Here: h.present(now), Writing: h.writers(now)})
	told := h.tellAll || h.tellQuiz || len(h.tellSome) > 0
	if h.tellAll {
		h.allRev = rev
	}
	if h.tellQuiz {
		h.quizRev = rev
	}
	for person := range h.tellSome {
		h.meRev[person] = rev
	}
	h.tellAll, h.tellQuiz = false, false
	clear(h.tellSome)
	moved := false
	for to := range h.views {
		v := &h.views[to]
		news := v.session.put(session[to], rev)
		news = v.notice.put(notice[to], rev) || news
		if audience(to) != people {
			news = v.counts.put(counts, rev) || news
		}
		for id, b := range next[to] {
			o := v.things[id]
			if o.put(b, rev) {
				news = true
				v.things[id] = o
			}
			delete(v.gone, id)
		}
		for id := range v.things {
			if _, there := next[to][id]; !there {
				delete(v.things, id)
				v.gone[id], news = rev, true
			}
		}
		v.order = order[to]
		if news || told && audience(to) == people {
			moved = true
			v.tell()
		}
	}
	if moved {
		h.rev = rev
	}
}

// open says which lists of an interaction participants can read now. The caller holds h.mu.
func (h *hub) open(i *interaction, now int64) string {
	out := h.render(i, people, now)
	if out == nil || out.Totals == nil || out.Totals.Few {
		return ""
	}
	can := []string{"all"}
	for _, p := range i.content.Parts {
		if p.Kind == Text && !out.Totals.Parts[p.ID].Few {
			can = append(can, p.ID)
		}
	}
	return strings.Join(can, " ")
}

func (o *object) put(b []byte, rev int64) bool {
	if bytes.Equal(o.json, b) {
		return false
	}
	*o = object{rev, b}
	return true
}

// tell wakes everybody who waits for news. The caller holds pub.
func (v *view) tell() {
	clear(v.ready)
	close(v.wake)
	v.wake = make(chan struct{})
}

func pack(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // our own types
	}
	return b
}

// writer is somebody who is writing an entry.
type writer struct {
	interaction string
	until       int64
}

// writes notes that a participant is writing an entry for an interaction.
func (h *hub) writes(person, interaction string) error {
	now := h.s.Site.Clock.Ms()
	h.pub.Lock()
	defer h.pub.Unlock()
	if _, seen := h.views[people].things[interaction]; !seen {
		return store.ErrNotFound
	}
	h.writing[person] = writer{interaction, now + writingFor}
	if len(h.writing) == 1 {
		h.later()
	}
	return nil
}

// writers counts who is writing for each interaction that takes entries, and forgets those who have stopped. The
// caller holds h.mu and pub.
func (h *hub) writers(now int64) map[string]int64 {
	out := map[string]int64{}
	for person, w := range h.writing {
		if w.until <= now {
			delete(h.writing, person)
			continue
		}
		if i := h.find(w.interaction); i != nil && i.State == "live" && listed(i.Kind) && (i.Kind != Questions || i.content.Asking) {
			out[w.interaction]++
		}
	}
	return out
}

// later sets the timer again. It does not wait for a change that is being saved.
func (h *hub) later() {
	go func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.arm(h.s.Site.Clock.Ms())
	}()
}

// present counts who is here, and forgets those who are not. The caller holds pub.
func (h *hub) present(now int64) (n int64) {
	for id, p := range h.here {
		if p.streams == 0 && p.asked+hereFor < now {
			delete(h.here, id)
			continue
		}
		n++
	}
	return n
}

// since returns what a page gets that has seen everything up to after, without the time and what is about the
// participant alone. It is empty when there is nothing new. after is -1 for a page that has nothing. The
// caller holds pub.
func (h *hub) since(to audience, after int64) []byte {
	v, all := &h.views[to], after < 0
	var b bytes.Buffer
	if all {
		b.WriteString(`,"all":true`)
	}
	one := func(name string, o object) {
		if o.rev > after && o.json != nil {
			fmt.Fprintf(&b, `,%q:%s`, name, o.json)
		}
	}
	one("session", v.session)
	n := 0
	for _, id := range v.order {
		if o := v.things[id]; o.rev > after {
			b.WriteString([]string{`,"interactions":[`, `,`}[min(n, 1)])
			b.Write(o.json)
			n++
		}
	}
	if n > 0 {
		b.WriteByte(']')
	}
	if !all {
		var gone []string
		for id, rev := range v.gone {
			if rev > after {
				gone = append(gone, `"`+id+`"`)
			}
		}
		if len(gone) > 0 {
			slices.Sort(gone)
			fmt.Fprintf(&b, `,"gone":[%s]`, strings.Join(gone, ","))
		}
	}
	one("notice", v.notice)
	one("counts", v.counts)
	return b.Bytes()
}

// ready is since, but does the work once for all who ask for the same.
func (h *hub) ready(to audience, after int64) (body []byte, all bool, rev int64, wake chan struct{}) {
	h.pub.RLock()
	v, from := &h.views[to], after
	if all = !h.knows(after); all {
		from = -1
	}
	rev, wake = h.rev, v.wake
	body, done := v.ready[from]
	h.pub.RUnlock()
	if done {
		return body, all, rev, wake
	}
	h.pub.Lock()
	defer h.pub.Unlock()
	if all = !h.knows(after); all {
		from = -1
	}
	rev, wake = h.rev, v.wake
	if body, done = v.ready[from]; !done {
		body = h.since(to, from)
		if len(v.ready) < 100 {
			v.ready[from] = body
		}
	}
	return body, all, rev, wake
}

// news returns the next thing to send to a page, or nil if there is nothing new. person is empty for screens
// and hosts.
func (h *hub) news(ctx context.Context, to audience, person string, after int64) (body []byte, rev int64, wake chan struct{}, err error) {
	common, all, rev, wake := h.ready(to, after)
	var me []byte
	if to == people {
		if me, err = h.about(ctx, person, after, all); err != nil {
			return nil, 0, wake, err
		}
	}
	if len(common) == 0 && me == nil {
		return nil, rev, wake, nil
	}
	return h.whole(rev, common, me), rev, wake, nil
}

// whole puts an answer together.
func (h *hub) whole(rev int64, common, me []byte) []byte {
	b := fmt.Appendf(make([]byte, 0, len(common)+len(me)+64), `{"rev":%d,"time":%d`, rev, h.s.Site.Clock.Ms())
	b = append(b, common...)
	if me != nil {
		b = append(append(b, `,"me":`...), me...)
	}
	return append(b, '}')
}

// about returns what is new for one participant and what their page cannot know.
func (h *hub) about(ctx context.Context, person string, after int64, all bool) ([]byte, error) {
	h.pub.RLock()
	name, there := h.names[person]
	mine := all || h.meRev[person] > after || h.allRev > after
	quiz := all || h.quizRev > after
	h.pub.RUnlock()
	if !there {
		return nil, errJoin
	}
	if !mine && !quiz {
		return nil, nil
	}
	out := &Me{}
	if mine {
		var err error
		if out, err = h.mine(ctx, person, name); err != nil {
			return nil, err
		}
	}
	h.pub.RLock()
	qs := map[string]MyQuiz{}
	for i, s := range h.standings {
		if q, ok := s.of[person]; ok {
			qs[i] = q
		}
	}
	h.pub.RUnlock()
	out.Quiz = &qs
	return pack(out), nil
}

// arm sets the timer for the next time at which something changes by itself. The caller holds h.mu.
func (h *hub) arm(now int64) {
	at := int64(0)
	next := func(t int64) {
		if t > now && (at == 0 || t < at) {
			at = t
		}
	}
	next(h.session.OpensAt)
	next(h.session.ClosesAt)
	next(h.session.NoticeUntil)
	for _, i := range h.interactions {
		if i.step.Phase == asking {
			next(i.step.EndsAt)
		}
	}
	if len(h.dirty) > 0 || h.joined || h.unsure || h.over() {
		next(max(h.refreshed+totalsEvery, now+1))
	}
	h.pub.RLock()
	if len(h.here) > 0 {
		next(now + lookEvery)
	}
	if len(h.writing) > 0 {
		next(max(h.refreshed+totalsEvery, now+1))
	}
	h.pub.RUnlock()
	if at == 0 || h.timer != nil && h.timerAt > now && h.timerAt <= at {
		return
	}
	at = min(at, now+maxWait)
	h.timerAt = at
	wait := time.Duration(at-now) * time.Millisecond
	if h.timer == nil {
		h.timer = time.AfterFunc(wait, h.tick)
	} else {
		h.timer.Reset(wait)
	}
}

// tick does what is due by now.
func (h *hub) tick() {
	if !h.s.hold(h) {
		return
	}
	defer h.s.release(h)
	h.mu.Lock()
	h.timerAt = 0
	over := h.over()
	if !over {
		h.look(context.Background())
	}
	h.mu.Unlock()
	if !over {
		return
	}
	// The quiz that is on goes to its end now, and not only when Clean comes by.
	if err := h.s.endOver(context.Background(), h.id); err != nil && !errors.Is(err, store.ErrNotFound) {
		h.s.Site.Log.Warn("a live session could not be ended", "session", h.id, "error", err)
		h.mu.Lock()
		h.look(context.Background())
		h.mu.Unlock()
	}
}

// inUse reports whether the project of the session is in use. When it was not, it looks again now and then: a project
// can come back.
func (h *hub) inUse(ctx context.Context) bool {
	if h.active.Load() {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.deleted && h.lookedAt+projectLook <= h.s.Site.Clock.Ms() {
		h.look(ctx)
	}
	return h.active.Load()
}

// look refreshes the hub, and tries again later if the database does not answer. The caller holds h.mu.
func (h *hub) look(ctx context.Context) {
	err := h.refresh(ctx, false)
	switch {
	case errors.Is(err, store.ErrNotFound):
		h.vanish()
	case err != nil:
		h.s.Site.Log.Warn("a live session could not be brought up to date", "session", h.id, "error", err)
		h.refreshed = h.s.Site.Clock.Ms()
		h.arm(h.refreshed)
	}
}

// soon refreshes the hub now, or when a second has passed since the last time. The caller holds h.mu.
func (h *hub) soon(ctx context.Context) {
	now := h.s.Site.Clock.Ms()
	if h.refreshed+totalsEvery <= now || h.refreshed > now {
		h.look(ctx)
		return
	}
	h.arm(now)
}

// arrive notes that a participant has the page open, until leave is called.
func (h *hub) arrive(person string, stream bool) (leave func()) {
	now := h.s.Site.Clock.Ms()
	h.pub.Lock()
	p := h.here[person]
	first := p == nil
	if first {
		p = &presence{}
		h.here[person] = p
	}
	p.asked = now
	if stream {
		p.streams++
	}
	alone := first && len(h.here) == 1
	h.pub.Unlock()
	if alone {
		h.later() // from now on the hub looks now and then who is here
	}
	return func() {
		h.pub.Lock()
		defer h.pub.Unlock()
		if stream {
			p.streams--
			p.asked = h.s.Site.Clock.Ms() - hereFor + 2000 // a page that comes back at once was not away
			h.here[person] = p
		}
	}
}
