// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"context"
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Held lists the changes that a list is waiting with, after the one with ID after. Those that wait for a
// decision about their record are not among them: that decision is made where the record is.
func (s Service) Held(t *store.Tx, may authz.Scope, list, after string) (held []store.EntityChange, more bool, err error) {
	if err := everyRow(may); err != nil {
		return nil, false, err
	}
	l, err := s.List(t, may, list)
	if err != nil {
		return nil, false, err
	}
	const page = 50
	held = []store.EntityChange{}
	size := 0
	err = t.EachHeldEntity(l.ID, after, page+1, func(h store.EntityChange) error {
		if more = more || len(held) == page || size > pageBytes; more {
			return nil
		}
		h.Data = kept(l, h.Data)
		size += rowSize(h.Label, h.Data)
		held = append(held, h)
		return nil
	})
	return held, more, err
}

// ApplyHeld makes a waiting change now, because a person decided so. A change to a row that never
// arrived makes the row. label is what the person called it, for a change that brings no label.
func (s Service) ApplyHeld(ctx context.Context, may authz.Scope, list, held, label, ip string) (out store.Entity, err error) {
	return out, s.decide(ctx, may, list, held, "row.held_applied", ip, func(t *store.Tx, l store.List, h store.EntityChange) error {
		if h.Label == "" {
			_, err := t.EntityByID(l.ID, h.Row)
			if errors.Is(err, store.ErrNotFound) {
				h.NewLabel, err = cleanLabel(label)
			}
			if err != nil {
				return err
			}
		}
		w := s.turns(t)
		if err := w.turnTo(l, h.Row); err != nil {
			return err
		}
		problem, err := w.take(&h, person)
		if err != nil {
			return err
		}
		if problem != "" {
			return Refused{Code: problem}
		}
		if err := w.end(); err != nil {
			return err
		}
		out, err = t.EntityByID(l.ID, h.Row)
		out.Data = shown(l, out.Data)
		return err
	})
}

// DropHeld gives up a waiting change. The record it came from keeps its answers, and what the same device
// changed later no longer waits for it.
func (s Service) DropHeld(ctx context.Context, may authz.Scope, list, held, ip string) error {
	return s.decide(ctx, may, list, held, "row.held_dropped", ip, func(t *store.Tx, l store.List, h store.EntityChange) error {
		h.State = store.ChangeDropped
		w := s.turns(t)
		if err := w.note(&h); err != nil {
			return err
		}
		if err := w.release(l, h.Row); err != nil {
			return err
		}
		return w.end()
	})
}

func (s Service) decide(ctx context.Context, may authz.Scope, list, held, action, ip string, fn func(*store.Tx, store.List, store.EntityChange) error) error {
	if err := everyRow(may); err != nil {
		return err
	}
	return s.edit(ctx, may, list, func(t *store.Tx, l store.List) error {
		h, err := t.HeldEntity(l.ID, held)
		if err != nil {
			return err
		}
		if err := fn(t, l, h); err != nil {
			return err
		}
		return s.logRow(t, may.Who(), l, h.Row, action, ip, map[string]any{"reason": h.Reason, "submission": h.Submission})
	})
}
