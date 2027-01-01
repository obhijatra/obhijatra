// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Problems a host can do something about. The text is a code; the website has the wording.
var (
	ErrArchived = errors.New("project_archived")
	ErrFull     = errors.New("live_interactions_full")
	// ErrAnswered is for changes that would make nonsense of answers that are there.
	ErrAnswered = errors.New("live_has_answers")
	// ErrStep is for a step that is not possible from where a session or an interaction is.
	ErrStep     = errors.New("live_step")
	ErrPictures = errors.New("live_pictures_full")
	// ErrShares says that a session has as many links to its results as it can have.
	ErrShares  = errors.New("live_shares_full")
	ErrPicture = errors.New("live_picture_type")
	ErrOneOnly = errors.New("live_questions_once")
)

// Settings are what a host chooses for a session.
type Settings struct {
	Name     string   `json:"name"`
	Place    string   `json:"place"`
	Code     string   `json:"code"`
	Passcode string   `json:"passcode"`
	Names    string   `json:"names"`
	MinShown int64    `json:"min_shown"`
	Language string   `json:"language"`
	Theme    string   `json:"theme"`
	OpensAt  int64    `json:"opens_at"`
	ClosesAt int64    `json:"closes_at"`
	Links    []Link   `json:"links"`
	Blocked  []string `json:"blocked"`
	KeepDays int64    `json:"keep_days"`
}

const (
	maxSessionName = 120
	maxLinks       = 10
	maxBlocked     = 500
	maxNotice      = 300
	maxPictures    = 500
	maxPicture     = 5 << 20
	// few is how many have to answer without names before anybody sees results, unless a host decides otherwise.
	few = 5
)

var goodCode = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,30})[a-z0-9]$`)

// tidy checks settings and fills in what was left out, except the code.
func (s *Settings) tidy() error {
	s.Name, s.Place, s.Passcode, s.Code = line(s.Name), line(s.Place), line(s.Passcode), Code(s.Code)
	s.Names, s.Language, s.Theme = or(s.Names, "optional"), or(s.Language, "en"), or(s.Theme, "light")
	if s.MinShown == 0 {
		s.MinShown = 1
		if s.Names == "off" {
			s.MinShown = few
		}
	}
	if s.KeepDays == 0 {
		s.KeepDays = 90
	}
	if s.Links == nil {
		s.Links = []Link{}
	}
	err := errors.Join(text("name", s.Name, 1, maxSessionName), text("place", s.Place, 0, maxSessionName), oneOf("names", s.Names, "off", "optional", "asked", "needed"),
		number("min_shown", int(s.MinShown), 1, 50), oneOf("language", s.Language, "en", "bn"), oneOf("theme", s.Theme, "light", "dark", "light-hc", "dark-hc"),
		number("keep_days", int(s.KeepDays), 1, 3650))
	switch {
	case s.Code != "" && !goodCode.MatchString(s.Code):
		err = errors.Join(err, wrong("code", "live_code"))
	case s.Passcode != "" && (letters(s.Passcode) < 6 || letters(s.Passcode) > 64 || !plain(s.Passcode)):
		err = errors.Join(err, wrong("passcode", "live_passcode"))
	case s.OpensAt < 0 || s.ClosesAt < 0 || s.ClosesAt > 0 && s.ClosesAt <= s.OpensAt:
		err = errors.Join(err, wrong("closes_at", "live_times"))
	case len(s.Links) > maxLinks:
		err = errors.Join(err, wrong("links", "too_many"))
	}
	for i := range s.Links {
		l := &s.Links[i]
		at := fmt.Sprintf("links.%d.", i)
		l.Text = line(l.Text)
		err = errors.Join(err, text(at+"text", l.Text, 1, 60))
		if u, bad := url.Parse(l.URL); bad != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(l.URL) > 2000 {
			err = errors.Join(err, wrong(at+"url", "live_link"))
		}
	}
	words := []string{}
	for _, w := range s.Blocked {
		if w = line(w); w == "" || slices.Contains(words, w) {
			continue
		}
		if letters(w) > 50 || !plain(w) || len(NewBlocked([]string{w}).keys) == 0 {
			err = errors.Join(err, wrong("blocked", "live_blocked"))
		}
		words = append(words, w)
	}
	if s.Blocked = words; len(words) > maxBlocked {
		err = errors.Join(err, wrong("blocked", "too_many"))
	}
	if err != nil {
		return first(err)
	}
	return nil
}

// SettingsOf returns the settings of a stored session. The passcode is only for those who may run it.
func (s *Service) SettingsOf(l store.LiveSession, withPasscode bool) (Settings, error) {
	out := Settings{Name: l.Name, Place: l.Place, Code: l.Code, Names: l.Names, MinShown: l.MinShown, Language: l.Language, Theme: l.Theme, OpensAt: l.OpensAt, ClosesAt: l.ClosesAt, KeepDays: l.KeepDays}
	err := errors.Join(json.Unmarshal(l.Links, &out.Links), json.Unmarshal(l.Blocked, &out.Blocked))
	if withPasscode && err == nil {
		out.Passcode, err = s.passcode(l)
	}
	return out, err
}

// ahead is how far away the beginning and the end of a session can be: whoever goes beyond has mistyped the year.
const ahead = 10 * 366 * 24 * 60 * 60 * 1000

func (s *Service) apply(in Settings, l *store.LiveSession) (err error) {
	now := s.Site.Clock.Ms()
	for field, at := range map[string]int64{"opens_at": in.OpensAt, "closes_at": in.ClosesAt} {
		if at > now+ahead {
			return wrong(field, "live_far")
		}
	}
	if in.ClosesAt > 0 && in.ClosesAt <= now && in.ClosesAt != l.ClosesAt {
		// The days for which answers are kept count from the end: with last year's date they would all be gone.
		return wrong("closes_at", "live_past")
	}
	if all := s.Site.Settings(); all.LiveNamesFixed && in.Names != all.LiveNames && in.Names != l.Names {
		return wrong("names", "live_names_fixed")
	}
	l.Name, l.Place, l.Names, l.MinShown, l.Language, l.Theme, l.OpensAt, l.ClosesAt, l.KeepDays = in.Name, in.Place, in.Names, in.MinShown, in.Language, in.Theme, in.OpensAt, in.ClosesAt, in.KeepDays
	l.Links, l.Blocked = json.RawMessage(store.JSON(in.Links)), json.RawMessage(store.JSON(in.Blocked))
	if l.Passcode = nil; in.Passcode != "" {
		l.Passcode, err = s.Site.Keys.EncryptSecret("live passcode "+l.ID, []byte(in.Passcode))
	}
	return err
}

// code gives a session the code that a host wants, or a new number.
func code(t *store.Tx, l *store.LiveSession, want string) error {
	if want != "" {
		taken, err := t.LiveCodeTaken(want, l.ID)
		if err == nil && taken {
			err = wrong("code", "live_code_taken")
		}
		l.Code = want
		return err
	}
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(900_000))
		if err != nil {
			return err
		}
		l.Code = fmt.Sprint(100_000 + n.Int64())
		if taken, err := t.LiveCodeTaken(l.Code, l.ID); err != nil || !taken {
			return err
		}
	}
}

// Create makes a session in the project the scope is for.
func (s *Service) Create(ctx context.Context, may authz.Scope, in Settings, ip string) (l store.LiveSession, err error) {
	in.Names = or(in.Names, s.Site.Settings().LiveNames)
	if err := in.tidy(); err != nil {
		return l, err
	}
	l = store.LiveSession{ID: id.New(), Project: may.Project(), State: "draft", CreatedAt: s.Site.Clock.Ms(), CreatedBy: may.Who().Account}
	if err := s.apply(in, &l); err != nil {
		return l, err
	}
	return l, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := active(t, l.Project); err != nil {
			return err
		}
		if err := code(t, &l, in.Code); err != nil {
			return err
		}
		if err := t.CreateLiveSession(l); err != nil {
			return err
		}
		return s.log(t, may.Who(), ip, l, "live.created", nil)
	})
}

func active(t *store.Tx, project string) error {
	ok, err := t.ProjectActive(project)
	if err == nil && !ok {
		err = ErrArchived
	}
	return err
}

func (s *Service) log(t *store.Tx, who authz.Principal, ip string, l store.LiveSession, action string, details map[string]any) error {
	return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: action, ObjectKind: "live", ObjectID: l.ID, Project: l.Project, IP: ip, Details: details})
}

// work is a change by a host in progress. What it changes in memory takes effect once it is saved.
type work struct {
	t   *store.Tx
	h   *hub
	now int64
	stored
	action  string
	details map[string]any
	then    []func()
}

// at returns an interaction to change.
func (w *work) at(interaction string) (*interaction, error) {
	for _, i := range w.interactions {
		if i.ID == interaction {
			return i, nil
		}
	}
	return nil, store.ErrNotFound
}

// again has an interaction added up again once the change is saved.
func (w *work) again(interaction string) {
	w.then = append(w.then, func() { w.h.touch(interaction, "", true, true).all = true })
}

// change lets fn change a session, notes it in the audit log, and shows everybody the outcome at once.
func (s *Service) change(ctx context.Context, may authz.Scope, session, ip string, fn func(*work) error) error {
	return s.changeAs(ctx, may.Who(), session, ip, fn)
}

func (s *Service) changeAs(ctx context.Context, who authz.Principal, session, ip string, fn func(*work) error) error {
	h, release, err := s.hub(ctx, session)
	if err != nil {
		return err
	}
	defer release()
	h.mu.Lock()
	defer h.mu.Unlock()
	var w *work
	var after stored
	through := false
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		through = false
		before, err := readStored(t, session)
		if err != nil {
			return err
		}
		if !before.active && who.Kind != authz.System.Kind {
			return ErrArchived
		}
		w = &work{t: t, h: h, now: s.Site.Clock.Ms(), stored: before}
		if err := fn(w); err != nil {
			return err
		}
		if err := s.log(t, who, ip, before.session, w.action, w.details); err != nil {
			return err
		}
		if through = w.action == "live.deleted"; through {
			return nil
		}
		after, err = readStored(t, session)
		through = err == nil
		return err
	})
	if err != nil {
		if through {
			h.unsure = true
			h.look(context.Background())
		}
		return err
	}
	if w.action == "live.deleted" {
		h.vanish()
		return nil
	}
	h.keep(after)
	for _, then := range w.then {
		then()
	}
	h.look(context.Background())
	return nil
}

// Change saves the settings of a session.
func (s *Service) Change(ctx context.Context, may authz.Scope, session string, in Settings, ip string) error {
	if err := in.tidy(); err != nil {
		return err
	}
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action = "live.changed"
		l := w.session
		if err := s.apply(in, &l); err != nil {
			return err
		}
		if in.Code != l.Code {
			if err := code(w.t, &l, in.Code); err != nil {
				return err
			}
		}
		for _, i := range w.interactions {
			w.again(i.ID) // other words may be blocked now
		}
		if l.Names == "off" && w.session.Names != "off" {
			// From now on the pages say that nobody can find out who answered what.
			w.details = map[string]any{"names": "deleted"}
			if err := w.t.UnnameLivePeople(session); err != nil {
				return err
			}
			w.then = append(w.then, w.h.unname)
		}
		return w.t.PutLiveSession(l)
	})
}

// unname forgets all names. The caller holds h.mu.
func (h *hub) unname() {
	h.pub.Lock()
	defer h.pub.Unlock()
	for person := range h.names {
		h.names[person] = ""
	}
	h.tellAll = true
}

// Delete removes a session with everything in it.
func (s *Service) Delete(ctx context.Context, may authz.Scope, session, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.deleted", map[string]any{"name": w.session.Name}
		return w.t.DeleteLiveSession(session)
	})
}

// Copy makes a new draft with the same interactions and no answers.
func (s *Service) Copy(ctx context.Context, may authz.Scope, session, name, ip string) (l store.LiveSession, err error) {
	return l, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		from, err := readStored(t, session)
		if err != nil {
			return err
		}
		if !from.active {
			return ErrArchived
		}
		in, err := s.SettingsOf(from.session, true)
		if err != nil {
			return err
		}
		in.Name, in.Code, in.OpensAt, in.ClosesAt = or(name, in.Name), "", 0, 0
		if all := s.Site.Settings(); all.LiveNamesFixed && in.Names != all.LiveNames {
			if in.Names = all.LiveNames; in.Names == "off" {
				in.MinShown = max(in.MinShown, few)
			}
		}
		if err := in.tidy(); err != nil {
			return err
		}
		l = store.LiveSession{ID: id.New(), Project: from.session.Project, State: "draft", CreatedAt: s.Site.Clock.Ms(), CreatedBy: may.Who().Account}
		if err := errors.Join(s.apply(in, &l), code(t, &l, "")); err != nil {
			return err
		}
		if err := t.CreateLiveSession(l); err != nil {
			return err
		}
		pictures, err := t.LivePictures(session)
		if err != nil {
			return err
		}
		renamed := map[string]string{}
		for _, p := range pictures {
			was := p.ID
			p.ID, p.Session, p.CreatedAt = id.Random(), l.ID, l.CreatedAt
			renamed[was] = p.ID
			if err := t.CreateLivePicture(p); err != nil {
				return err
			}
		}
		for n, i := range from.interactions {
			i.LiveInteraction = store.LiveInteraction{ID: id.New(), Session: l.ID, Kind: i.Kind, Title: i.Title, Picture: renamed[i.Picture], State: "draft", Shown: i.Shown, Position: int64(n + 1)}
			i.content, i.step, i.leftOut, i.kept = i.content.withPictures(renamed), step{}, nil, nil
			i.pack()
			if err := t.CreateLiveInteraction(i.LiveInteraction); err != nil {
				return err
			}
		}
		return s.log(t, may.Who(), ip, l, "live.copied", map[string]any{"from": session})
	})
}

func (c Content) withPictures(renamed map[string]string) Content {
	c.Options = slices.Clone(c.Options)
	for i := range c.Options {
		c.Options[i].Picture = renamed[c.Options[i].Picture]
	}
	c.Parts = slices.Clone(c.Parts)
	for i := range c.Parts {
		p := &c.Parts[i]
		p.Picture, p.Content = renamed[p.Picture], p.withPictures(renamed)
	}
	return c
}

// Draft is an interaction as a host writes it.
type Draft struct {
	Kind    string  `json:"kind"`
	Title   string  `json:"title"`
	Picture string  `json:"picture"`
	Results string  `json:"results"`
	Content Content `json:"content"`
}

// results is how Draft and Interaction say whether everybody sees them.
func results(shown bool) string {
	if shown {
		return "shown"
	}
	return "hidden"
}

func (d *Draft) tidy() error {
	d.Title, d.Results = line(d.Title), or(d.Results, "shown")
	if err := errors.Join(text("title", d.Title, 1, maxTitle), oneOf("results", d.Results, "shown", "hidden")); err != nil {
		return first(err)
	}
	return within("content", d.Content.tidy(d.Kind))
}

// pictured makes sure that all pictures are from this session.
func (w *work) pictured(d Draft) error {
	want := d.Content.pictures()
	if d.Picture != "" {
		want = append(want, d.Picture)
	}
	if len(want) == 0 {
		return nil
	}
	have, err := w.t.LivePictures(w.session.ID)
	if err != nil {
		return err
	}
	for _, p := range want {
		if !slices.ContainsFunc(have, func(h store.LivePicture) bool { return h.ID == p }) {
			return wrong("picture", "invalid")
		}
	}
	return nil
}

// Add puts a new interaction at the end of a session.
func (s *Service) Add(ctx context.Context, may authz.Scope, session string, d Draft, ip string) (made string, err error) {
	if err := d.tidy(); err != nil {
		return "", err
	}
	made = id.New()
	return made, s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.interaction_added", map[string]any{"interaction": made, "kind": d.Kind}
		if len(w.interactions) >= maxInteractions {
			return ErrFull
		}
		at := int64(0)
		for _, i := range w.interactions {
			if at = max(at, i.Position); i.Kind == Questions && d.Kind == Questions {
				return ErrOneOnly
			}
		}
		if err := w.pictured(d); err != nil {
			return err
		}
		i := &interaction{}
		i.LiveInteraction = store.LiveInteraction{ID: made, Session: session, Kind: d.Kind, Title: d.Title, Picture: d.Picture, State: "draft", Shown: d.Results == "shown", Position: at + 1}
		i.content = d.Content
		i.pack()
		return w.t.CreateLiveInteraction(i.LiveInteraction)
	})
}

// Edit changes the wording or the settings of an interaction.
func (s *Service) Edit(ctx context.Context, may authz.Scope, session, interaction string, d Draft, ip string) error {
	if err := d.tidy(); err != nil {
		return err
	}
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.interaction_changed", map[string]any{"interaction": interaction}
		i, err := w.at(interaction)
		if err != nil {
			return err
		}
		if i.Kind != d.Kind {
			return wrong("kind", "choice")
		}
		if i.kept != nil {
			return ErrStep
		}
		if !sameShape(i.Kind, i.content, d.Content) {
			has, err := w.t.HasLiveAnswers(i.ID)
			if err != nil {
				return err
			}
			if has || len(i.step.Asked) > 0 {
				return ErrAnswered
			}
		}
		if err := w.pictured(d); err != nil {
			return err
		}
		if i.State != "draft" {
			// Hosts change these with a step while the poll runs, not with its wording.
			d.Results, d.Content.Asking, d.Content.Voting, d.Content.Sort = results(i.Shown), i.content.Asking, i.content.Voting, i.content.Sort
		}
		i.Title, i.Picture, i.Shown, i.content = d.Title, d.Picture, d.Results == "shown", d.Content
		if _, ok := i.content.part(i.step.Part); !ok {
			i.step.Part = ""
		}
		i.step.Large = i.step.Large && i.pictured()
		w.again(i.ID)
		return i.put(w.t)
	})
}

// Remove deletes an interaction with its answers.
func (s *Service) Remove(ctx context.Context, may authz.Scope, session, interaction, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.interaction_deleted", map[string]any{"interaction": interaction}
		if err := w.t.DeleteLiveInteraction(session, interaction); err != nil {
			return err
		}
		if w.session.Focus == interaction {
			w.session.Focus = ""
			if err := w.t.PutLiveSession(w.session); err != nil {
				return err
			}
		}
		w.then = append(w.then, func() { w.h.forget(interaction) })
		return nil
	})
}

// forget drops what the hub knows about an interaction that is not there any more.
func (h *hub) forget(interaction string) {
	delete(h.totals, interaction)
	delete(h.pointed, interaction)
	delete(h.changed, interaction)
	delete(h.readable, interaction)
	delete(h.count, interaction)
	delete(h.made, interaction)
	delete(h.dirty, interaction)
	h.pub.Lock()
	defer h.pub.Unlock()
	delete(h.standings, interaction)
	h.tellAll = true
}

// Order puts the interactions of a session in the order of ids, which names each of them once.
func (s *Service) Order(ctx context.Context, may authz.Scope, session string, ids []string, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action = "live.ordered"
		if len(ids) != len(w.interactions) {
			return wrong("ids", "invalid")
		}
		for _, i := range w.interactions {
			at := slices.Index(ids, i.ID)
			if at < 0 {
				return wrong("ids", "invalid")
			}
			i.Position = int64(at + 1)
			if err := i.put(w.t); err != nil {
				return err
			}
		}
		return nil
	})
}

// Clear deletes the answers to an interaction, so that it can start again.
func (s *Service) Clear(ctx context.Context, may authz.Scope, session, interaction, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.cleared", map[string]any{"interaction": interaction}
		i, err := w.at(interaction)
		if err != nil {
			return err
		}
		if err := w.t.ClearLiveAnswers(session, interaction); err != nil {
			return err
		}
		i.step, i.leftOut, i.kept = step{Part: i.step.Part}, nil, nil
		if i.Kind == Quiz && i.State != "draft" {
			i.step.Phase = waiting
		}
		w.again(i.ID)
		w.then = append(w.then, func() {
			w.h.count[i.ID] = 0
			w.h.tellAll = true
		})
		return i.put(w.t)
	})
}

// Control is a step of a host while a session runs.
type Control struct {
	Do          string `json:"do"`
	Interaction string `json:"interaction"`
	Part        string `json:"part"`
	N           int    `json:"n"`
	Alone       bool   `json:"alone"`
	To          string `json:"to"`
	Text        string `json:"text"`
	Minutes     int64  `json:"minutes"`
}

// Do takes a step.
func (s *Service) Do(ctx context.Context, may authz.Scope, session string, c Control, ip string) error {
	if c.Do == "answer" || c.Do == "ask" || c.Do == "final" {
		if err := s.collect(ctx, session, c.Interaction); err != nil {
			return err
		}
	}
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.control", map[string]any{"do": c.Do}
		if c.Interaction != "" {
			w.details["interaction"] = c.Interaction
		}
		if c.N > 0 {
			w.details["n"] = c.N
		}
		return w.control(c)
	})
}

// collect waits until the last answers to a question of a quiz can be here, two seconds at most, and until all that have
// come are saved: the correct options are not to be seen before, and what comes after the next step does not count.
func (s *Service) collect(ctx context.Context, session, interaction string) error {
	h, release, err := s.hub(ctx, session)
	if err != nil {
		return err
	}
	defer release()
	h.mu.Lock()
	wait := int64(0)
	if i := h.find(interaction); i != nil && i.phase(s.Site.Clock.Ms()) == stopped {
		wait = i.step.EndsAt + lateAnswer - s.Site.Clock.Ms()
	}
	h.mu.Unlock()
	if wait > 0 {
		select {
		case <-time.After(time.Duration(min(wait, lateAnswer)) * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	// What is sent is saved in its turn, so everything that came before this is there after it.
	if _, err := h.send(ctx, &job{}); err != nil && ctx.Err() != nil {
		return err
	}
	return nil
}

func (w *work) control(c Control) error {
	l := &w.session
	switch c.Do {
	case "open":
		return w.open()
	case "end":
		if l.State != "open" {
			return ErrStep
		}
		return w.end(w.now)
	case "notice":
		l.Notice, l.NoticeUntil = line(c.Text), 0
		if err := errors.Join(text("text", l.Notice, 0, maxNotice), number("minutes", int(min(c.Minutes, 9999)), 0, 1440)); err != nil {
			return first(err)
		}
		if c.Minutes > 0 && l.Notice != "" {
			l.NoticeUntil = w.now + c.Minutes*60_000
		}
		return w.t.PutLiveSession(*l)
	case "focus":
		if c.Interaction == "" {
			l.Focus = ""
			return w.t.PutLiveSession(*l)
		}
	}
	i, err := w.at(c.Interaction)
	if err != nil {
		return err
	}
	shown := i.State == "live" || i.State == "locked"
	switch c.Do {
	case "start":
		return w.start(i, c.Alone)
	case "lock":
		if i.State != "live" {
			return ErrStep
		}
		i.State, i.StoppedAt = "locked", w.now
	case "unlock":
		if i.State != "locked" || l.State != "open" || i.step.Revealed || i.kept != nil {
			return ErrStep
		}
		i.State, i.StoppedAt = "live", 0
	case "close":
		if !shown {
			return ErrStep
		}
		w.close(i)
		if l.Focus == i.ID {
			l.Focus = ""
			if err := w.t.PutLiveSession(*l); err != nil {
				return err
			}
		}
	case "show", "hide":
		if i.Shown = c.Do == "show"; i.Shown {
			i.step.Large = false
		}
	case "enlarge", "reduce":
		if !shown || !i.pictured() {
			return ErrStep
		}
		i.step.Large = c.Do == "enlarge"
	case "take_questions", "stop_questions", "take_votes", "stop_votes":
		if i.Kind != Questions {
			return ErrStep
		}
		do, what, _ := strings.Cut(c.Do, "_")
		if what == "votes" {
			i.content.Voting = do == "take"
		} else {
			i.content.Asking = do == "take"
		}
	case "sort":
		if !listed(i.Kind) {
			return ErrStep
		}
		if err := oneOf("to", c.To, sorts...); err != nil {
			return err
		}
		i.content.Sort = c.To
		w.again(i.ID)
	case "reveal", "conceal":
		if i.Kind != Choice || len(i.content.correct()) == 0 || !shown {
			return ErrStep
		}
		if i.step.Revealed = c.Do == "reveal"; i.State == "live" {
			i.State, i.StoppedAt = "locked", w.now
		}
		if i.step.Revealed {
			i.step.Large = false
			// Nobody answers with the solution before their eyes, so what arrives from now on is late.
			i.StoppedAt = min(i.StoppedAt, w.now-lateGrace-1)
		}
	case "focus":
		if i.State == "draft" {
			return ErrStep
		}
		if i.State == "closed" {
			i.State = "locked"
			w.again(i.ID)
		}
		l.Focus = i.ID
		if err := w.t.PutLiveSession(*l); err != nil {
			return err
		}
	case "part":
		if _, ok := i.content.part(c.Part); i.Kind != Survey || !ok && c.Part != "" {
			return wrong("part", "invalid")
		}
		i.step.Part, i.step.Large = c.Part, false
	case "ask", "stop", "answer", "board", "final":
		if err := w.quiz(i, c.Do, c.N); err != nil {
			return err
		}
		i.step.Large = false
	default:
		return wrong("do", "choice")
	}
	return i.put(w.t)
}

func (w *work) open() error {
	l := &w.session
	switch {
	case l.ClearedAt > 0:
		return ErrStep
	case l.State == "ended":
		if taken, err := w.t.LiveCodeTaken(l.Code, l.ID); err != nil {
			return err
		} else if taken {
			if err := code(w.t, l, ""); err != nil {
				return err
			}
		}
	case l.State == "open":
		l.OpensAt = 0 // now, not later
	}
	if l.State, l.EndedAt = "open", 0; l.ClosesAt <= w.now {
		l.ClosesAt = 0
	}
	return w.t.PutLiveSession(*l)
}

// end ends the session as of at.
func (w *work) end(at int64) error {
	for _, i := range w.interactions {
		cut := i.Kind == Quiz && (i.step.Phase == asking || i.step.Phase == stopped)
		if i.State != "live" && !cut {
			continue
		}
		if i.State == "live" {
			i.State, i.StoppedAt = "locked", at
		}
		if cut {
			i.cut(at)
			w.again(i.ID)
		}
		if err := i.put(w.t); err != nil {
			return err
		}
	}
	w.session.State, w.session.EndedAt = "ended", at
	return w.t.PutLiveSession(w.session)
}

func (w *work) close(i *interaction) {
	if i.State == "live" {
		i.StoppedAt = w.now
	}
	i.State = "closed"
	if i.Kind == Quiz && (i.step.Phase == asking || i.step.Phase == stopped) {
		i.cut(w.now)
		w.again(i.ID)
	}
}

// cut ends a quiz while a question is on: what people have answered counts, and nobody has to show the answer first.
func (i *interaction) cut(at int64) {
	i.step.Phase, i.step.EndsAt, i.step.Cut, i.step.Large = finished, min(i.step.EndsAt, at), true, false
}

func (w *work) start(i *interaction, alone bool) error {
	if state, _ := sessionState(w.session, w.now); state != "open" && state != "soon" || i.kept != nil {
		return ErrStep
	}
	if alone {
		for _, other := range w.interactions {
			if other.ID != i.ID && other.Kind != Questions && !other.content.Stays && (other.State == "live" || other.State == "locked") {
				w.close(other)
				if err := other.put(w.t); err != nil {
					return err
				}
			}
		}
	}
	if i.Kind == Quiz && i.step.Phase == "" {
		i.step.Phase = waiting
	}
	i.State, i.StoppedAt, i.step.Revealed = "live", 0, false
	i.step.Large = i.content.PictureFirst && i.pictured()
	w.session.Focus = i.ID
	w.again(i.ID)
	return errors.Join(w.t.PutLiveSession(w.session), i.put(w.t))
}

// quiz moves a quiz on.
func (w *work) quiz(i *interaction, do string, n int) error {
	if i.Kind != Quiz || i.State != "live" || i.kept != nil {
		return ErrStep
	}
	st, phase := &i.step, i.phase(w.now)
	switch do {
	case "ask":
		if n < 1 || n > len(i.content.Parts) {
			return wrong("n", "range")
		}
		if phase == asking || slices.Contains(st.Asked, n) {
			return ErrStep
		}
		st.N, st.Phase, st.StartedAt, st.Cut, st.Asked = n, asking, w.now, false, append(slices.Clip(st.Asked), n)
		st.EndsAt = w.now + int64(i.content.Parts[n-1].Seconds)*1000
	case "stop":
		if phase != asking {
			return ErrStep
		}
		st.Phase, st.EndsAt = stopped, w.now
	case "answer":
		if phase != stopped {
			return ErrStep
		}
		st.Phase = answering
	case "board":
		if phase != answering || i.content.Board != "each" && i.content.Board != "end" {
			return ErrStep
		}
		st.Phase = boarding
	case "final":
		if phase == asking || phase == finished {
			return ErrStep
		}
		st.Phase = finished
	}
	w.again(i.ID)
	return nil
}

// ItemsDo is something to do with some items. Seen has the versions of them that the host has read, in the same
// order: what others do not see yet is put up only as it was read.
type ItemsDo struct {
	IDs  []string `json:"ids"`
	Seen []string `json:"seen"`
	Do   string   `json:"do"`
	To   string   `json:"to"`
	Text string   `json:"text"`
}

const maxItemsDo = 200

// Items does the same with some items. It leaves out those that have changed since the host read them, and says
// which; with the others it does it to all or none.
func (s *Service) Items(ctx context.Context, may authz.Scope, session string, in ItemsDo, ip string) (changed []string, err error) {
	if len(in.IDs) == 0 || len(in.IDs) > maxItemsDo || slices.Contains([]string{"edit", "highlight", "unname"}, in.Do) && len(in.IDs) != 1 {
		return nil, wrong("ids", "invalid")
	}
	if len(in.Seen) != 0 && len(in.Seen) != len(in.IDs) {
		return nil, wrong("seen", "invalid")
	}
	return changed, s.change(ctx, may, session, ip, func(w *work) error {
		changed = []string{}
		defer func() {
			w.action, w.details = "live.items", map[string]any{"do": in.Do, "items": len(in.IDs) - len(changed)}
		}()
		for n, item := range in.IDs {
			if !id.Valid(item) {
				return store.ErrNotFound
			}
			m, err := w.t.LiveItem(session, item)
			if err != nil {
				return err
			}
			i, err := w.at(m.Interaction)
			if err != nil {
				return err
			}
			if m.State == "gone" {
				switch {
				case in.Do == "delete":
				case len(in.IDs) == 1:
					return store.ErrNotFound
				default: // somebody has just taken theirs back, and that is no reason to leave the others
					changed = append(changed, item)
				}
				continue
			}
			if (in.Do == "show" || in.Do == "answered") && !isUp(m) && (len(in.Seen) == 0 || in.Seen[n] != version(m)) {
				changed = append(changed, item)
				continue
			}
			if err := w.item(i, m, in); err != nil {
				return err
			}
		}
		return nil
	})
}

// isUp reports whether everybody can see an item.
func isUp(m store.LiveItem) bool { return m.State == "shown" || m.State == "answered" }

func (w *work) item(i *interaction, m store.LiveItem, in ItemsDo) error {
	has := func(ls []Label) bool {
		return in.To == "" || slices.ContainsFunc(ls, func(l Label) bool { return l.ID == in.To })
	}
	was := isUp(m)
	switch in.Do {
	case "show", "dismiss", "answered":
		if in.Do == "answered" && (i.Kind != Questions || m.Parent != "") {
			return wrong("do", "not_available")
		}
		m.State = map[string]string{"show": "shown", "dismiss": "dismissed", "answered": "answered"}[in.Do]
		if m.State != "dismissed" && m.ShownAt == 0 {
			m.ShownAt = w.now
		}
	case "highlight", "lower":
		if m.Parent != "" || in.Do == "highlight" && !was {
			return ErrStep
		}
		i.step.Item = ""
		if in.Do == "highlight" {
			i.step.Item = m.ID
		}
		if err := i.put(w.t); err != nil {
			return err
		}
	case "star", "unstar":
		m.Star = in.Do == "star"
	case "label":
		if m.Label = in.To; !has(i.content.Labels) {
			return wrong("to", "invalid")
		}
	case "group":
		if m.Group = in.To; !has(i.content.Groups) {
			return wrong("to", "invalid")
		}
	case "edit":
		m.Text = lines(in.Text)
		if err := text("text", m.Text, 1, i.content.Length); err != nil {
			return err
		}
		m.Held = w.blocked.In(m.Text)
	case "delete":
		if err := remove(w.t, &m); err != nil {
			return err
		}
		if m.Parent == "" {
			w.then = append(w.then, func() { w.h.count[i.ID]-- })
		}
	case "unname":
		if m.Name == "" {
			// Whether its author has a name is not for a host to find out this way.
			return ErrStep
		}
		if err := w.t.UnnameLivePerson(m.Person); err != nil {
			return err
		}
		m.Name = ""
		w.then = append(w.then, func() { w.h.rename(map[string]string{m.Person: ""}) })
	default:
		return wrong("do", "choice")
	}
	if err := w.t.PutLiveItem(m); err != nil {
		return err
	}
	everybody := was || isUp(m)
	w.then = append(w.then, func() {
		w.h.touch(i.ID, "", everybody && (in.Do != "star" && in.Do != "unstar" || i.content.Sort == starred), true)
		if m.Person != "" {
			w.h.tellSome[m.Person] = true
		}
	})
	return nil
}

// Reply answers an item in writing. Only its author sees a private reply.
func (s *Service) Reply(ctx context.Context, may authz.Scope, session, item, said string, private bool, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action = "live.replied"
		if !id.Valid(item) {
			return store.ErrNotFound
		}
		to, err := w.t.LiveItem(session, item)
		if err != nil {
			return err
		}
		i, err := w.at(to.Interaction)
		if err != nil {
			return err
		}
		w.details = map[string]any{"interaction": i.ID, "private": private}
		if to.State == "gone" || to.Parent != "" || i.Kind != Questions || i.content.Replies == "off" {
			return ErrStep
		}
		said = lines(said)
		if err := text("text", said, 1, i.content.Length); err != nil {
			return err
		}
		m := store.LiveItem{ID: id.New(), Interaction: i.ID, Parent: to.ID, Text: said, State: "shown", Private: private, At: w.now, ShownAt: w.now}
		if _, err := w.t.CreateLiveItem(m); err != nil {
			return err
		}
		w.then = append(w.then, func() {
			w.h.touch(i.ID, "", !private, true)
			w.h.tellSome[to.Person] = true
		})
		return nil
	})
}

// Word takes a word out of a word cloud, or puts it back.
func (s *Service) Word(ctx context.Context, may authz.Scope, session, interaction, part, word string, out bool, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.word", map[string]any{"interaction": interaction, "out": out}
		i, err := w.at(interaction)
		if err != nil {
			return err
		}
		kind, c := i.Kind, i.content
		if part != "" {
			p, _ := i.content.part(part)
			kind, c = p.Kind, p.Content
		}
		k := Key(word)
		if kind != Words || k == "" || letters(k) > 50 || i.kept != nil {
			return wrong("word", "invalid")
		}
		was := i.leftOut[part]
		keys := c.takeOut(was, word, out)
		if len(keys) > maxBlocked && len(keys) > len(was) {
			return wrong("word", "too_many")
		}
		if i.leftOut == nil {
			i.leftOut = map[string][]string{}
		}
		i.leftOut[part] = keys
		w.again(i.ID)
		return i.put(w.t)
	})
}

// screenFor is how long after the end a screen can still show the session.
const screenFor = 24 * 60 * 60 * 1000

// Screen makes what a page for the wall needs to see the session. Its address is /live/screen/#<this>.
func (s *Service) Screen(ctx context.Context, may authz.Scope, session, ip string) (string, error) {
	token := id.Token(32)
	return session + "." + token, s.change(ctx, may, session, ip, func(w *work) error {
		w.action = "live.screen"
		kept := s.kept(session, token)
		w.then = append(w.then, func() {
			w.h.pub.Lock()
			defer w.h.pub.Unlock()
			w.h.screens[kept] = true
		})
		return w.t.CreateLiveScreen(kept, session, w.now)
	})
}

// pictureTypes are those that every browser shows and that cannot run anything.
var pictureTypes = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

// AddPicture stores a picture and returns its ID.
func (s *Service) AddPicture(ctx context.Context, may authz.Scope, session string, body io.Reader, ip string) (string, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	kind := http.DetectContentType(head[:n])
	if !slices.Contains(pictureTypes, kind) {
		return "", ErrPicture
	}
	sha, _, err := s.Site.StoreFile(ctx, io.MultiReader(bytes.NewReader(head[:n]), body), maxPicture)
	if err != nil {
		return "", err
	}
	p := store.LivePicture{ID: id.Random(), Session: session, SHA: sha, Type: kind, CreatedAt: s.Site.Clock.Ms()}
	return p.ID, s.change(ctx, may, session, ip, func(w *work) error {
		w.action = "live.picture_added"
		have, err := w.t.LivePictures(session)
		if err != nil {
			return err
		}
		if len(have) >= maxPictures {
			return ErrPictures
		}
		return w.t.CreateLivePicture(p)
	})
}
