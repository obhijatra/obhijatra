// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// MaxChanges is how many changes one record may make to rows, and maxChangesOfRow how many to one of them.
const (
	MaxChanges      = 5000
	maxChangesOfRow = 100
)

// maxBytes is how many bytes of rows one record may write, and how many may be read to judge its changes. The
// history keeps the whole row with every change, so without a limit a small record that names a large row many
// times would fill the disk, or keep everybody else waiting.
const maxBytes = 64 << 20

// Apply takes in what a revision of a record asks of the project's lists, in the same transaction that
// stores the revision. A change that cannot be made (unknown list, missing label) is reported in
// problems and never stops the record from being stored.
//
// Each problem is a code and the name of the list, separated by a colon: list_unknown, id_invalid,
// label_missing, label_too_long, property_unknown, text_invalid, not_declared, row_exists, row_deleted,
// row_outside, row_too_large, row_kept, too_many_rows, or too_many_changes. After label_missing, row_exists,
// row_deleted, row_outside and row_too_large a person can still carry the change out; see Held. row_kept
// means that an edit gives a row other values than the record gave it before, which the list does not take
// over; see PassedOver. not_declared means that the record asks for more than its form does, and that this
// part was dropped. A change that waits for another one is no problem. Applying the same revision again does
// nothing and returns the same problems.
//
// It takes the lock that Changed takes, so call it before audit.Append in the same transaction.
func (s Service) Apply(t *store.Tx, project string, changes []xform.EntityChange, from Source) (problems []string, err error) {
	if len(changes) == 0 && from.Rev <= 1 {
		return nil, nil
	}
	if err := t.LockLists(); err != nil {
		return nil, err
	}
	if problems, err := t.EntityRecord(from.Submission, from.Rev); !errors.Is(err, store.ErrNotFound) {
		return problems, err
	}
	if from.Rev > 1 && !from.Waits {
		if err := s.approveOnly(t, from.Submission, from.Rev); err != nil {
			return nil, err
		}
	}
	var found report
	if len(changes) > MaxChanges {
		found.add("too_many_rows", changes[MaxChanges].List)
		changes = changes[:MaxChanges]
	}
	now := s.Site.Clock.Ms()
	lists := map[string]store.List{}
	many := map[string]int{}
	w := s.turns(t)
	for _, c := range byRow(changes, func(c xform.EntityChange) string { return c.List + "|" + cleanID(c.ID) }) {
		if c.Undeclared {
			found.add("not_declared", c.List)
		}
		if !c.Create && !c.Update {
			continue
		}
		l, ok := lists[c.List]
		if !ok {
			if l, _, err = listNamed(t, project, c.List); err != nil {
				return nil, err
			}
			lists[c.List] = l
		}
		if l.ID == "" {
			found.add("list_unknown", c.List)
			continue
		}
		h := store.EntityChange{List: l.ID, Row: cleanID(c.ID), Submission: from.Submission, Rev: from.Rev, Create: c.Create, Update: c.Update,
			Account: from.Account, Device: from.Device, MadeAt: from.At, HeldAt: now, ExpiresAt: now + HoldFor.Milliseconds()}
		if h.Row == "" {
			found.add("id_invalid", l.Name)
			continue
		}
		if c.Update { // who makes a row has seen no version of it
			h.Base, h.Trunk = max(c.Base, 0), max(c.Trunk, 0)
		}
		if isText(c.Branch) && store.CheckIDs(c.Branch) == nil {
			h.Branch = c.Branch
		}
		if w.full() {
			found.add("too_many_rows", l.Name)
			break
		}
		if many[rowOf(h)]++; many[rowOf(h)] > maxChangesOfRow {
			found.add("too_many_changes", l.Name)
			continue
		}
		for _, code := range tidy(l, c, &h) {
			found.add(code, l.Name)
		}
		if h.Rev > 1 {
			if h.Again, err = t.NamedBefore(h); err != nil {
				return nil, err
			}
		}
		if from.Waits {
			h.State, h.Reason = store.ChangeWaiting, forRecord
			if err := w.note(&h); err != nil {
				return nil, err
			}
			continue
		}
		code, err := w.carryOut(l, h, nobody)
		if err != nil {
			return nil, err
		}
		found.add(code, l.Name)
	}
	if err := w.finish(); err != nil {
		return nil, err
	}
	return found, t.SaveEntityRecord(from.Submission, from.Rev, found, now)
}

// report collects problems, each once.
type report []string

func (r *report) add(code, list string) {
	if p := code + ":" + list; code != "" && !slices.Contains(*r, p) {
		*r = append(*r, p)
	}
}

// tidy copies the label and the values that can be stored, in one spelling, and reports the others. The
// answers themselves are safe in the record.
func tidy(l store.List, c xform.EntityChange, h *store.EntityChange) (problems []string) {
	h.Label = composed(strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(c.Label, "\x00", ""), "")))
	if r := []rune(h.Label); len(r) > MaxLabel {
		h.Label = strings.TrimSpace(string(r[:MaxLabel]))
		problems = append(problems, "label_too_long")
	}
	h.Data = map[string]string{}
	for _, p := range slices.Sorted(maps.Keys(c.Values)) {
		switch v := c.Values[p]; {
		case !slices.Contains(l.Properties, p):
			problems = append(problems, "property_unknown")
		case !isText(v):
			problems = append(problems, "text_invalid")
		default:
			h.Data[p] = composed(v)
		}
	}
	return problems
}

// Accept carries out the changes of some revisions of a record that waited for a person's word about the
// record or the revision (Source.Waits), as if they came only now, one revision after the other. Those that
// were dropped because the record was refused are among them. The problems are like those of Apply. Like
// Apply, it and the functions below belong before audit.Append.
func (s Service) Accept(t *store.Tx, submission string, revs []int64) (problems []string, err error) {
	var found report
	for _, rev := range slices.Sorted(slices.Values(revs)) {
		if err := s.approveOnly(t, submission, rev); err != nil {
			return nil, err
		}
		more, err := s.turns(t).carryOutAll(submission, func(h store.EntityChange) bool { return h.Reason == forRecord && h.Rev == rev }, nobody)
		if err != nil {
			return nil, err
		}
		for _, p := range more {
			if !slices.Contains(found, p) {
				found = append(found, p)
			}
		}
	}
	return found, nil
}

// AcceptLate is Accept for a revision that came after a correction of it which counts already, present. What
// the correction has changed in a list, or will change, stays as it is.
func (s Service) AcceptLate(t *store.Tx, submission string, rev, present int64) (problems []string, err error) {
	problems, err = s.turns(t).carryOutAll(submission, func(h store.EntityChange) bool { return h.Reason == forRecord && h.Rev == rev }, overtaken)
	if err != nil {
		return nil, err
	}
	return problems, s.approveOnly(t, submission, present)
}

// Moved is for a revision that has become part of another record, with the number as.
func (s Service) Moved(t *store.Tx, from string, rev int64, into string, as int64) error {
	if err := t.LockLists(); err != nil {
		return err
	}
	return t.MoveChanges(from, rev, into, as)
}

// Refuse drops the changes that waited for a person's word about a record, because the record was
// refused. Accept can still carry them out.
func (s Service) Refuse(t *store.Tx, submission string) error {
	return s.dropAll(t, submission, func(h store.EntityChange) bool { return h.Reason == forRecord }, forRecord)
}

// Settle is for a person's choice between the revisions of a record. It drops the changes of the lost
// ones. Those of revision rev, which counts now, go on waiting for Accept, also when another revision had
// taken their place before.
func (s Service) Settle(t *store.Tx, submission string, rev int64, lost []int64) error {
	if err := s.dropAll(t, submission, func(h store.EntityChange) bool { return h.Reason == forRecord && slices.Contains(lost, h.Rev) }, isReplaced); err != nil {
		return err
	}
	all, err := t.ChangesOf(submission)
	if err != nil {
		return err
	}
	w := s.turns(t)
	for _, h := range all {
		if h.Reason != isReplaced || h.Rev != rev {
			continue
		}
		h.State, h.Reason = store.ChangeWaiting, forRecord
		if err := w.note(&h); err != nil {
			return err
		}
	}
	return nil
}

// approveOnly makes revision rev the only one whose new rows wait for the approval of the record, because
// people approve the record as it is now.
func (s Service) approveOnly(t *store.Tx, submission string, rev int64) error {
	return s.dropAll(t, submission, func(h store.EntityChange) bool { return h.Reason == forApproval && h.Rev != rev }, isReplaced)
}

// Reviewed makes the new rows that waited for the approval of a record. Call it in the transaction that
// saves a review, with the new state of the record. A record that is rejected keeps its rows waiting, in
// case it is approved after all. The rows are those of the record as it is now, so where somebody corrected it
// who may not make them, whoever approved it must be able to. The problems are like those of Apply.
func (s Service) Reviewed(t *store.Tx, submission, review string, by authz.Principal) (problems []string, err error) {
	if review != "approved" {
		return nil, nil
	}
	w := s.turns(t)
	w.approver = by
	return w.carryOutAll(submission, func(h store.EntityChange) bool { return h.Reason == forApproval }, reviewer)
}

// Purge drops the changes of a record that still wait, and the answers in all that never reached a list,
// because the record is being deleted for good.
func (s Service) Purge(t *store.Tx, submission string) error {
	if err := s.dropAll(t, submission, func(h store.EntityChange) bool { return h.State == store.ChangeWaiting }, ""); err != nil {
		return err
	}
	return t.ForgetChanges(submission)
}

func (w *turns) carryOutAll(submission string, pick func(store.EntityChange) bool, by word) (problems []string, err error) {
	t := w.t
	if err := t.LockLists(); err != nil {
		return nil, err
	}
	all, err := t.ChangesOf(submission)
	if err != nil {
		return nil, err
	}
	var found report
	for _, h := range byRow(all, rowOf) {
		if !pick(h) {
			continue
		}
		l, deleted, err := t.AnyList(h.List)
		if err != nil {
			return nil, err
		}
		code := ""
		switch {
		case deleted:
			code = "list_unknown"
		case w.full():
			code = "too_many_rows"
		}
		if code != "" {
			found.add(code, l.Name)
			h.State, h.Reason = store.ChangeDropped, ""
			if err := w.note(&h); err != nil {
				return nil, err
			}
			continue
		}
		if code, err = w.carryOut(l, h, by); err != nil {
			return nil, err
		}
		found.add(code, l.Name)
	}
	return found, w.finish()
}

func (s Service) dropAll(t *store.Tx, submission string, pick func(store.EntityChange) bool, reason string) error {
	if err := t.LockLists(); err != nil {
		return err
	}
	all, err := t.ChangesOf(submission)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(h store.EntityChange) bool { return !pick(h) })
	w := s.turns(t)
	for _, h := range all {
		h.State, h.Reason = store.ChangeDropped, reason
		if err := w.note(&h); err != nil {
			return err
		}
	}
	all = slices.CompactFunc(byRow(all, rowOf), func(a, b store.EntityChange) bool { return rowOf(a) == rowOf(b) })
	for _, h := range all {
		l, deleted, err := t.AnyList(h.List)
		if err != nil {
			return err
		}
		if deleted {
			continue
		}
		if err := w.release(l, h.Row); err != nil {
			return err
		}
	}
	return nil
}

// Settled reports whether every change to a shared list in a record has been dealt with: carried out,
// dropped, or there was none (contracts/osp-v1.md, "Shared lists"). New rows of a record that was
// rejected do not count as waiting, although they would still be made if it were approved after all.
// Whenever the answer changes, the devices hear of the record again: from here when a change of another
// record or a person's decision about the list is the cause, and else from whoever changed the record.
func (s Service) Settled(t *store.Tx, submission string) (bool, error) {
	waiting, err := t.ChangesWait(submission)
	return !waiting, err
}
