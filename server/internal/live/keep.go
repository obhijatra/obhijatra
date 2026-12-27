// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"errors"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Clean ends sessions whose time is over, and deletes single answers, entries and participants when they have
// been kept for as long as the host chose. Only totals stay then. Run it now and then.
func (s *Service) Clean(ctx context.Context) (done int, err error) {
	var end, forget []string
	if err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		now := s.Site.Clock.Ms()
		if end, err = t.LiveSessionsToEnd(now); err == nil {
			forget, err = t.LiveSessionsToClear(now)
		}
		return err
	}); err != nil {
		return 0, err
	}
	for _, session := range end {
		err = errors.Join(err, s.changeAs(ctx, authz.System, session, "", func(w *work) error {
			w.action = "live.ended"
			if w.session.State != "open" || w.session.ClosesAt == 0 || w.session.ClosesAt > w.now {
				return ErrStep
			}
			return w.end(w.session.ClosesAt)
		}))
	}
	for _, session := range forget {
		err = errors.Join(err, s.changeAs(ctx, authz.System, session, "", func(w *work) error {
			w.action = "live.forgotten"
			return w.forget()
		}))
	}
	return len(end) + len(forget), err
}

// forget keeps the totals of a session and deletes everything else that participants gave.
func (w *work) forget() error {
	for _, i := range w.interactions {
		if i.State == "draft" {
			continue
		}
		var stand *standings
		var err error
		if i.Kind == Quiz {
			if stand, err = w.h.stand(w.t, i); err != nil {
				return err
			}
			stand.board = nil // it has names
		}
		if i.kept, err = w.h.totalsOf(w.t, i, stand, nil, nil); err != nil {
			return err
		}
		// A word that only one participant wrote is an answer, not a total.
		i.kept.lone()
		for id, p := range i.kept.Parts {
			p.lone()
			i.kept.Parts[id] = p
		}
		i.step.Item = ""
		if err := i.put(w.t); err != nil {
			return err
		}
		w.again(i.ID)
	}
	if err := w.t.ForgetLivePeople(w.session.ID); err != nil {
		return err
	}
	w.session.ClearedAt, w.session.Joined = w.now, int64(len(w.h.names))
	w.then = append(w.then, func() {
		w.h.pub.Lock()
		defer w.h.pub.Unlock()
		clear(w.h.tokens)
		clear(w.h.names)
		clear(w.h.standings)
		clear(w.h.count)
		w.h.tellAll = true
	})
	return w.t.PutLiveSession(w.session)
}

func (t *Totals) lone() {
	one := func(w Word) bool { return w.N < 2 }
	t.Words, t.LeftOut = slices.DeleteFunc(slices.Clone(t.Words), one), slices.DeleteFunc(slices.Clone(t.LeftOut), one)
}
