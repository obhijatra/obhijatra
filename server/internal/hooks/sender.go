// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"runtime/debug"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const (
	// atOnce is how many messages are on their way at a time, atOnceEach how many of one webhook, and atOnceProject
	// how many of all those of one project: whoever is slow leaves room for the others.
	atOnce        = 16
	atOnceEach    = 2
	atOnceProject = 4
	// hold is how long a message belongs to whoever sends it. That is much longer than a try can take. If the
	// server breaks off in between, nobody knows whether the message arrived, and it is sent again after that.
	hold = 2 * time.Minute
	// idle is how long to sleep at most. Another server process can have left a message too.
	idle = 30 * time.Second
)

// Run sends messages until ctx ends. When it returns, none is on its way any more.
func (s *Service) Run(ctx context.Context) {
	var under sync.WaitGroup
	defer under.Wait()
	done := make(chan struct{}, atOnce)
	free := atOnce
	for {
		wait := idle
		if free > 0 {
			ms, next, err := s.due(ctx, free)
			if err != nil && ctx.Err() == nil {
				s.Site.Log.Error("messages for other programs cannot be read; it will be tried again", "error", err)
			}
			wait = next
			for _, m := range ms {
				free--
				under.Go(func() {
					defer func() { done <- struct{}{} }()
					s.try(ctx, m)
				})
			}
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-done:
			free++
		case <-s.Site.HooksWoken():
		case <-timer.C:
		}
		timer.Stop()
		if ctx.Err() != nil {
			return
		}
	}
}

// due takes up to most messages that can be sent now, and says how long to sleep if there is none.
func (s *Service) due(ctx context.Context, most int) (ms []store.HookMessage, wait time.Duration, err error) {
	now := s.Site.Clock.Ms()
	look := func(t *store.Tx) (err error) {
		ms, wait, err = pick(t, now, most)
		return err
	}
	// Mostly there is nothing to do, and nobody should have to wait for that.
	if err := s.Site.DB.Read(ctx, look); err != nil || len(ms) == 0 {
		return nil, max(wait, time.Second), err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now = s.Site.Clock.Ms()
		if err := look(t); err != nil {
			return err
		}
		for i := range ms {
			ms[i].HeldUntil = now + hold.Milliseconds()
			if err := t.HoldHookMessage(ms[i].ID, ms[i].HeldUntil); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, idle, err
	}
	return ms, max(wait, time.Second), nil
}

// pick chooses the messages that can be sent now. While the other side of a webhook cannot be reached, only one
// of its messages goes at a time, to find out whether it is back.
func pick(t *store.Tx, now int64, most int) (out []store.HookMessage, wait time.Duration, err error) {
	wait = idle
	hooks, err := t.HooksWithWork()
	if err != nil || len(hooks) == 0 {
		return nil, wait, err
	}
	held, err := t.HookMessagesHeld(now)
	if err != nil {
		return nil, wait, err
	}
	sleep := func(until int64) {
		if until > now {
			wait = min(wait, time.Duration(until-now)*time.Millisecond)
		}
	}
	busy := map[string]int{} // the messages of each project that are on their way
	for _, h := range hooks {
		busy[h.Project] += held[h.ID]
	}
	// In any order, so that none has to wait for ever behind those that always have something to say.
	rand.Shuffle(len(hooks), func(i, j int) { hooks[i], hooks[j] = hooks[j], hooks[i] })
	for _, h := range hooks {
		if h.RestUntil > now {
			sleep(h.RestUntil)
			continue
		}
		room := atOnceEach
		if h.Failures > 0 {
			room = 1
		}
		room = min(room-held[h.ID], atOnceProject-busy[h.Project], most-len(out))
		if room <= 0 {
			continue // whatever comes back makes the sender look again
		}
		ms, err := t.HookMessagesDue(h.ID, now, room)
		if err != nil {
			return nil, wait, err
		}
		out = append(out, ms...)
		busy[h.Project] += len(ms)
		if len(ms) < room {
			next, err := t.NextHookMessage(h.ID, now)
			if err != nil {
				return nil, wait, err
			}
			sleep(next)
		}
	}
	return out, wait, nil
}

// try sends a message that due has taken, and notes what became of it.
func (s *Service) try(ctx context.Context, m store.HookMessage) {
	r, err := s.send(ctx, m)
	if ctx.Err() != nil || errors.Is(err, store.ErrNotFound) {
		return // the server stops, and sends it again when it is back; or the webhook was deleted
	}
	if err != nil {
		s.Site.Log.Error("a message for another program could not be made", "hook", m.Hook, "message", m.ID, "error", err)
		r = result{problem: ownMistake}
	}
	if err := s.note(ctx, m, r); err != nil && ctx.Err() == nil {
		s.Site.Log.Error("what became of a message for another program could not be saved; it will be sent again", "hook", m.Hook, "message", m.ID, "error", err)
	}
}

// send makes the body of a message and posts it.
func (s *Service) send(ctx context.Context, m store.HookMessage) (r result, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%v\n%s", p, debug.Stack())
		}
	}()
	l := letter{id: m.ID}
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		h, err := t.Hook(m.Hook)
		if err != nil {
			return err
		}
		if l.to, err = url.Parse(h.URL); err != nil {
			return err
		}
		if err := errors.Join(s.unlock(h.ID, "headers", h.Headers, &l.headers), s.unlock(h.ID, "secrets", h.Secrets, &l.secrets)); err != nil {
			return err
		}
		l.content, err = s.write(t, h, m)
		return err
	})
	if err != nil {
		return result{}, err
	}
	return s.post(ctx, l), nil
}

// note saves what became of a try, unless somebody else has the message by now.
func (s *Service) note(ctx context.Context, m store.HookMessage, r result) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		h, err := t.Hook(m.Hook)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		m, was, now := m, h.Status, s.Site.Clock.Ms()
		after(&h, &m, r, now, rand.Float64())
		if _, _, err := s.Records.HookRecord(t, h.Project, m.Submission); errors.Is(err, store.ErrNotFound) {
			m.Answer = "" // it can repeat what was in the record, which was deleted in the meantime
		} else if err != nil {
			return err
		}
		if saved, err := t.HookMessageTried(m); err != nil || !saved {
			return err
		}
		if err := t.SetHookState(h); err != nil || h.Status == was {
			return err
		}
		s.Site.Log.Warn("a webhook was stopped", "hook", h.ID, "why", h.StoppedWhy)
		return s.log(t, authz.System, h, "hook.stopped", map[string]any{"name": h.Name, "why": h.StoppedWhy}, "")
	})
}

// Test sends a message that is about nothing, also if the webhook is paused, and waits for the answer. It is tried
// once. If it arrives, the webhook need not rest any longer.
func (s *Service) Test(ctx context.Context, may authz.Scope, hook, ip string) (store.HookMessage, error) {
	now := s.Site.Clock.Ms()
	m := store.HookMessage{ID: id.New(), Hook: hook, Kind: KindTest, CreatedAt: now}
	err := s.Site.DB.Read(ctx, func(t *store.Tx) error {
		_, err := Get(t, may, hook)
		return err
	})
	if err != nil {
		return m, err
	}
	r, err := s.send(ctx, m)
	if err != nil {
		return m, err
	}
	return m, s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, now int64) error {
		m.Attempts, m.TriedAt, m.FinishedAt, m.State = 1, now, now, store.MessageFailed
		m.Status, m.Answer, m.Problem, m.Took = int64(r.status), r.answer, r.problem, r.took.Milliseconds()
		if r.ok() {
			m.State, h.Failures, h.RestUntil, h.Refused, h.LastOKAt = store.MessageDone, 0, 0, 0, now
			// What failed before, and waits for its next try, will arrive now.
			if err := errors.Join(t.SetHookState(h), t.WakeHookMessages(h.ID, now)); err != nil {
				return err
			}
		}
		if err := t.AddHookMessage(m); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.tested", map[string]any{"name": h.Name, "status": r.status}, ip)
	})
}
