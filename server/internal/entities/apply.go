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
// MaxHeldBack is how many of all its revisions can wait for a person's word, since that lets them go on in one go.
const (
	MaxChanges      = 5000
	maxChangesOfRow = 100
	MaxHeldBack     = 4 * MaxChanges
)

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
	w := s.turns(t)
	if from.Rev > 1 && !from.Waits {
		if err := w.approveOnly(from.Submission, from.Rev); err != nil {
			return nil, err
		}
	}
	most := MaxChanges
	if from.Waits {
		n, err := t.CountHeldBack(from.Submission)
		if err != nil {
			return nil, err
		}
		most = max(0, min(most, MaxHeldBack-n))
	}
	var found report
	if len(changes) > most {
		found.add("too_many_rows", changes[most].List)
		changes = changes[:most]
	}
	for _, c := range changes {
		w.ahead += perChange + rowSize(c.Label, c.Values)
	}
	now := s.Site.Clock.Ms()
	lists := map[string]store.List{}
	many := map[string]int{}
	for _, c := range byRow(changes, func(c xform.EntityChange) string { return c.List + "|" + cleanID(c.ID) }) {
		w.ahead -= perChange + rowSize(c.Label, c.Values)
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
		if err := w.turnTo(l, h.Row); err != nil {
			return nil, err
		}
		if h.Again, err = w.again(h); err != nil {
			return nil, err
		}
		if from.Waits {
			h.State, h.Reason = store.ChangeWaiting, forRecord
			if err := w.note(&h); err != nil {
				return nil, err
			}
			continue
		}
		code, err := w.take(&h, nobody)
		if err != nil {
			return nil, err
		}
		found.add(code, l.Name)
	}
	if err := w.end(); err != nil {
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
	if err := t.LockLists(); err != nil {
		return nil, err
	}
	w := s.turns(t)
	var found report
	for _, rev := range slices.Sorted(slices.Values(revs)) {
		if err := w.approveOnly(submission, rev); err != nil {
			return nil, err
		}
		if err := w.accept(submission, rev, nobody, &found); err != nil {
			return nil, err
		}
	}
	return found, w.end()
}

// AcceptLate is Accept for revisions that came after a correction of one of them which counts already, present.
// What the correction has changed in a list stays as it is.
func (s Service) AcceptLate(t *store.Tx, submission string, revs []int64, present int64) (problems []string, err error) {
	if err := t.LockLists(); err != nil {
		return nil, err
	}
	w := s.turns(t)
	var found report
	for _, rev := range slices.Sorted(slices.Values(revs)) {
		if err := w.accept(submission, rev, overtaken, &found); err != nil {
			return nil, err
		}
	}
	if err := w.approveOnly(submission, present); err != nil {
		return nil, err
	}
	return found, w.end()
}

// accept carries out what one revision has asked for while it was held back.
func (w *turns) accept(submission string, rev int64, by word, found *report) error {
	var all []store.EntityChange
	if !w.full() {
		var err error
		if all, err = w.t.ChangesHeldBack(submission, rev); err != nil {
			return err
		}
	}
	return w.carryOut(submission, all, by, found, func() ([]store.ChangedRow, error) { return w.t.DropHeldBack(submission, rev) })
}

// Moved is for a revision that has become part of another record, with the number as.
func (s Service) Moved(t *store.Tx, from string, rev int64, into string, as int64) error {
	if err := t.LockLists(); err != nil {
		return err
	}
	line, err := s.turns(t).line(revision{into, as})
	if err != nil {
		return err
	}
	return t.MoveChanges(from, rev, into, as, line)
}

// Refuse drops the changes that waited for a person's word about a record, because the record was
// refused. Accept can still carry them out.
func (s Service) Refuse(t *store.Tx, submission string) error {
	return s.drop(t, submission, func() ([]store.ChangedRow, error) { return t.DropRefused(submission) })
}

// Settle is for a person's choice between the revisions of a record. It drops the changes of the lost
// ones. Those of revision rev, which counts now, go on waiting for Accept, also when another revision had
// taken their place before.
func (s Service) Settle(t *store.Tx, submission string, rev int64, lost []int64) error {
	if err := s.drop(t, submission, func() ([]store.ChangedRow, error) { return t.DropLost(submission, lost) }); err != nil {
		return err
	}
	return t.TakeBack(submission, rev)
}

// Reviewed makes the new rows that waited for the approval of a record. Call it in the transaction that
// saves a review, with the new state of the record. A record that is rejected keeps its rows waiting, in
// case it is approved after all. The rows are those of the record as it is now, so where somebody corrected it
// who may not make them, whoever approved it must be able to. The problems are like those of Apply.
func (s Service) Reviewed(t *store.Tx, submission, review string, by authz.Principal) (problems []string, err error) {
	if review != "approved" {
		return nil, nil
	}
	if err := t.LockLists(); err != nil {
		return nil, err
	}
	w := s.turns(t)
	w.approver = by
	all, err := t.ChangesToApprove(submission)
	if err != nil {
		return nil, err
	}
	var found report
	if err := w.carryOut(submission, all, reviewer, &found, func() ([]store.ChangedRow, error) { return t.DropToApprove(submission) }); err != nil {
		return nil, err
	}
	return found, w.end()
}

// Purge drops the changes of a record that still wait, and the answers in all that never reached a list,
// because the record is being deleted for good.
func (s Service) Purge(t *store.Tx, submission string) error {
	if err := s.drop(t, submission, func() ([]store.ChangedRow, error) { return t.DropChanges(submission) }); err != nil {
		return err
	}
	return t.ForgetChanges(submission)
}

// carryOut carries out changes of a record that waited. Beyond the limits, leave drops the rest.
func (w *turns) carryOut(submission string, all []store.EntityChange, by word, found *report, leave func() ([]store.ChangedRow, error)) error {
	w.ahead = 0
	for _, h := range all {
		w.read += perLine + changeSize(h)
		w.ahead += perChange + changeSize(h)
	}
	for _, h := range byRow(all, rowOf) {
		if w.ahead -= perChange + changeSize(h); w.full() {
			break
		}
		l, err := w.anyList(h.List)
		if err != nil {
			return err
		}
		code := "list_unknown"
		if l.deleted {
			h.State, h.Reason = store.ChangeDropped, ""
			err = w.note(&h)
		} else if err = w.turnTo(l.List, h.Row); err == nil {
			code, err = w.take(&h, by)
		}
		if err != nil {
			return err
		}
		found.add(code, l.Name)
	}
	if !w.full() {
		return nil
	}
	rows, err := leave()
	for _, r := range rows {
		l, err := w.anyList(r.List)
		if err != nil {
			return err
		}
		found.add("too_many_rows", l.Name)
		w.settled[submission] = true
	}
	return err
}

func (s Service) drop(t *store.Tx, submission string, which func() ([]store.ChangedRow, error)) error {
	if err := t.LockLists(); err != nil {
		return err
	}
	rows, err := which()
	if err != nil {
		return err
	}
	w := s.turns(t)
	if err := w.dropped(submission, rows); err != nil {
		return err
	}
	return w.end()
}

// approveOnly makes revision rev the only one whose new rows wait for the approval of the record, because
// people approve the record as it is now.
func (w *turns) approveOnly(submission string, rev int64) error {
	rows, err := w.t.DropUnapproved(submission, rev)
	if err != nil {
		return err
	}
	return w.dropped(submission, rows)
}

// dropped lets the changes go on that waited for some of a record which were dropped, in these rows.
func (w *turns) dropped(submission string, rows []store.ChangedRow) error {
	if len(rows) == 0 {
		return nil
	}
	w.written += len(rows) * perLine
	w.settled[submission] = true
	if err := w.finish(); err != nil {
		return err
	}
	w.known = about(store.List{}, "") // what was read before still has the changes waiting
	seen := map[store.ChangedRow]bool{}
	for _, r := range rows {
		if seen[r] || w.full() {
			continue
		}
		seen[r] = true
		l, err := w.anyList(r.List)
		if err != nil {
			return err
		}
		if l.deleted {
			continue
		}
		if err := w.release(l.List, r.Row); err != nil {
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
