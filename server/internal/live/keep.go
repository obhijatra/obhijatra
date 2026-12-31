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
// been kept for as long as the host chose. Only totals stay then. It also forgets links to results that have ended. Run it
// now and then.
func (s *Service) Clean(ctx context.Context) (done int, err error) {
	var end, forget []string
	var shares bool
	if err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		now := s.Site.Clock.Ms()
		if end, err = t.LiveSessionsToEnd(now); err != nil {
			return err
		}
		if forget, err = t.LiveSessionsToClear(now); err != nil {
			return err
		}
		shares, err = t.LiveSharesOver(now)
		return err
	}); err != nil {
		return 0, err
	}
	if shares {
		err = s.Site.DB.Write(ctx, func(t *store.Tx) error { return t.DeleteLiveSharesOver(s.Site.Clock.Ms()) })
	}
	for _, session := range end {
		err = errors.Join(err, s.endOver(ctx, session))
	}
	for _, session := range forget {
		err = errors.Join(err, s.forget(ctx, session))
	}
	return len(end) + len(forget), err
}

// endOver ends a session whose time is over, if nobody has done it yet.
func (s *Service) endOver(ctx context.Context, session string) error {
	err := s.changeAs(ctx, authz.System, session, "", func(w *work) error {
		w.action = "live.ended"
		if w.session.State != "open" || w.session.ClosesAt == 0 || w.session.ClosesAt > w.now {
			return ErrStep
		}
		return w.end(w.session.ClosesAt)
	})
	if errors.Is(err, ErrStep) {
		return nil
	}
	return err
}

// over reports whether the time of the session is over and it has not been ended yet. The caller holds h.mu.
func (h *hub) over() bool {
	l := h.session
	return l.State == "open" && l.ClosesAt > 0 && l.ClosesAt <= h.s.Site.Clock.Ms()
}

// forget leaves only the totals of a session whose time is over.
func (s *Service) forget(ctx context.Context, session string) error {
	return s.changeAs(ctx, authz.System, session, "", func(w *work) error {
		w.action = "live.forgotten"
		// A host may have opened it again since it was found, or chosen to keep it for longer.
		if l := w.session; l.State != "ended" || l.ClearedAt > 0 || l.EndedAt+l.KeepDays*24*3600_000 > w.now {
			return ErrStep
		}
		return w.forget()
	})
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
		i.step.Item, i.leftOut = "", nil // the words that were taken out are somebody's too
		if err := i.put(w.t); err != nil {
			return err
		}
		w.again(i.ID)
	}
	figures, err := w.t.LiveFigures(w.session.ID)
	if err != nil {
		return err
	}
	if err := w.t.ForgetLivePeople(w.session.ID); err != nil {
		return err
	}
	w.session.Figures = pack(figures)
	w.session.ClearedAt, w.session.Joined = w.now, int64(len(w.h.names))
	w.then = append(w.then, func() {
		w.h.pub.Lock()
		defer w.h.pub.Unlock()
		clear(w.h.tokens)
		clear(w.h.names)
		clear(w.h.came)
		clear(w.h.standings)
		clear(w.h.count)
		clear(w.h.made)
		w.h.tellAll = true
	})
	return w.t.PutLiveSession(w.session)
}

func (t *Totals) lone() {
	one := func(w Word) bool { return w.N < 2 }
	t.Words, t.LeftOut = slices.DeleteFunc(slices.Clone(t.Words), one), slices.DeleteFunc(slices.Clone(t.LeftOut), one)
}
