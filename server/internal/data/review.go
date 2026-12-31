// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Origin is the address a change came from, for the audit log.
type Origin struct{ IP string }

// RecordBulk says what became of a change to many records. Skipped ones were not there, not visible to
// the person, or not in a state that allows the change.
type RecordBulk struct {
	Changed int      `json:"changed"`
	Skipped []string `json:"skipped"`
}

func checkReview(state, note string) error {
	switch {
	case !slices.Contains([]string{reviewReceived, reviewHasIssues, reviewApproved, reviewRejected}, state):
		return ErrState
	case utf8.RuneCountInString(note) > noteMax:
		return ErrText
	}
	return nil
}

// Review sets the review state of one record. rev must be its present revision: nobody should
// approve answers they have not seen. With has_issues the note goes to the collector's devices, who
// may then correct the record.
func (s Service) Review(ctx context.Context, sc authz.Scope, id string, rev int64, state, note string, from Origin) error {
	note = strings.TrimSpace(note)
	if err := checkReview(state, note); err != nil {
		return err
	}
	return s.one(ctx, sc, authz.SubmissionReview, id, "submission.reviewed", from, func(t *store.Tx, sub store.SubmissionRow, now int64) (map[string]any, error) {
		switch {
		case sub.DeletedAt != 0:
			return nil, store.ErrNotFound
		case sub.Quarantine != "":
			return nil, ErrHeld
		case sub.Rev != rev:
			return nil, ErrNewer
		}
		return map[string]any{"state": state}, s.setReview(t, sc, sub, state, note, now)
	})
}

// ReviewMany sets the review state of up to MaxBulk records of a form.
func (s Service) ReviewMany(ctx context.Context, sc authz.Scope, form string, ids []string, state, note string, from Origin) (RecordBulk, error) {
	note = strings.TrimSpace(note)
	if err := checkReview(state, note); err != nil {
		return RecordBulk{}, err
	}
	return s.bulk(ctx, sc, authz.SubmissionReview, form, ids, "submission.reviewed", map[string]any{"state": state}, from,
		func(t *store.Tx, sub store.SubmissionRow, now int64) (bool, error) {
			if sub.DeletedAt != 0 || sub.Quarantine != "" || sub.Review == state && note == "" {
				return false, nil
			}
			return true, s.setReview(t, sc, sub, state, note, now)
		})
}

func (s Service) setReview(t *store.Tx, sc authz.Scope, sub store.SubmissionRow, state, note string, now int64) error {
	if err := t.SetReview(sub.ID, state, now); err != nil {
		return err
	}
	if err := s.event(t, sub.ID, eventReviewed, sc.Who().Account, map[string]any{"state": state, "was": sub.Review, "note": note, "rev": sub.Rev}, now); err != nil {
		return err
	}
	// Some lists take new rows only from approved records.
	problems, err := s.lists().Reviewed(t, sub.ID, state, sc.Who())
	if err := s.noteLists(t, sub.ID, sc.Who().Account, problems, err, now); err != nil {
		return err
	}
	sub.Review = state
	return t.RecordChanged(sub.ID)
}

// bulk runs one change on several records of a form in one transaction, with one audit entry.
func (s Service) bulk(ctx context.Context, sc authz.Scope, needs authz.Cap, form string, ids []string, action string, details map[string]any, from Origin,
	change func(*store.Tx, store.SubmissionRow, int64) (bool, error)) (RecordBulk, error) {
	if sc.Cap() != needs {
		return RecordBulk{}, authz.ErrDenied
	}
	if len(ids) > MaxBulk {
		return RecordBulk{}, ErrTooMany
	}
	var out RecordBulk
	err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		// Set here, because the transaction may run again after losing a race.
		out = RecordBulk{Skipped: []string{}}
		now := s.Site.Clock.Ms()
		if err := t.LockSubmissions(ids); err != nil {
			return err
		}
		subs, err := t.SubmissionsByID(ids, sc)
		if err != nil {
			return err
		}
		left := map[string]bool{}
		for _, v := range ids {
			left[v] = true
		}
		var changed []string
		for _, sub := range subs {
			if sub.Form != form {
				continue
			}
			ok, err := change(t, sub, now)
			if err != nil {
				return err
			}
			if ok {
				changed = append(changed, sub.ID)
				delete(left, sub.ID)
			}
		}
		for _, v := range ids {
			if left[v] {
				out.Skipped = append(out.Skipped, v)
				delete(left, v)
			}
		}
		if out.Changed = len(changed); out.Changed == 0 {
			return nil
		}
		e := audit.Event{Action: action, ObjectKind: "form", ObjectID: form, Project: sc.Project(), Details: map[string]any{"records": changed}, IP: from.IP}
		if len(changed) == 1 {
			e.ObjectKind, e.ObjectID, e.Details = "submission", changed[0], map[string]any{"form": form}
		}
		for k, v := range details {
			e.Details[k] = v
		}
		return audit.Append(t, now, sc.Who(), e)
	})
	return out, err
}

// one runs a change on one record in a transaction. The record is locked and visible to the person.
func (s Service) one(ctx context.Context, sc authz.Scope, needs authz.Cap, id, action string, from Origin,
	change func(t *store.Tx, sub store.SubmissionRow, now int64) (details map[string]any, err error)) error {
	if sc.Cap() != needs {
		return authz.ErrDenied
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		if err := t.LockSubmissions([]string{id}); err != nil {
			return err
		}
		sub, err := t.Submission(id, sc)
		if err != nil {
			return err
		}
		details, err := change(t, sub, now)
		if err != nil {
			return err
		}
		if details == nil {
			details = map[string]any{}
		}
		details["form"] = sub.Form
		return audit.Append(t, now, sc.Who(), audit.Event{Action: action, ObjectKind: "submission", ObjectID: id, Project: sub.Project, Details: details, IP: from.IP})
	})
}

// Comment adds a remark to a record's history. Only people who can read the record see it.
func (s Service) Comment(ctx context.Context, sc authz.Scope, id, text string, from Origin) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > noteMax {
		return ErrText
	}
	return s.one(ctx, sc, authz.SubmissionReview, id, "submission.commented", from, func(t *store.Tx, sub store.SubmissionRow, now int64) (map[string]any, error) {
		return nil, s.event(t, id, eventComment, sc.Who().Account, map[string]any{"text": text}, now)
	})
}

// Settle ends a conflict by choosing the revision that counts. newest is the newest revision the
// person has seen; if there is a newer one they must look first.
func (s Service) Settle(ctx context.Context, sc authz.Scope, id string, rev, newest int64, from Origin) error {
	return s.one(ctx, sc, authz.SubmissionReview, id, "submission.settled", from, func(t *store.Tx, sub store.SubmissionRow, now int64) (map[string]any, error) {
		if sub.DeletedAt != 0 {
			return nil, store.ErrNotFound
		}
		if !sub.Conflict {
			return nil, ErrNoConflict
		}
		next, err := t.NextRevision(id)
		if err != nil {
			return nil, err
		}
		if next != newest+1 {
			return nil, ErrNewer
		}
		r, err := t.Revision(id, rev)
		if err != nil {
			return nil, err
		}
		all, err := t.Revisions(id, 1<<30)
		if err != nil {
			return nil, err
		}
		// Also the one that counted until now, if the record is held back: its changes to lists still wait.
		chosen := leadingTo(all, rev)
		lost := numbersOf(all, func(r store.SubmissionRevision) bool { return r.Rev != rev && (r.Conflict || !chosen[r.Rev]) })
		if err := t.SettleRevisions(id); err != nil {
			return nil, err
		}
		if err := t.SetConflict(id, false, now); err != nil {
			return nil, err
		}
		details := map[string]any{"rev": rev, "was": sub.Rev}
		if err := s.event(t, id, eventSettled, sc.Who().Account, details, now); err != nil {
			return nil, err
		}
		sub.Conflict = false
		if rev == sub.Rev {
			err = t.RecordChanged(sub.ID)
		} else {
			err = s.useOld(t, sub, r, now)
		}
		if err != nil {
			return nil, err
		}
		if err := s.lists().Settle(t, id, rev, lost); err != nil || sub.Quarantine != "" {
			return details, err
		}
		return details, s.acceptLists(t, sc, id, []int64{rev}, now)
	})
}

// acceptLists carries out what revisions ask of shared lists, now that a person has said that they count.
func (s Service) acceptLists(t *store.Tx, sc authz.Scope, id string, revs []int64, now int64) error {
	problems, err := s.lists().Accept(t, id, revs)
	return s.noteLists(t, id, sc.Who().Account, problems, err, now)
}

// revisions returns the numbers of some revisions of a record, the newest first.
func revisions(t *store.Tx, id string, which func(store.SubmissionRevision) bool) ([]int64, error) {
	all, err := t.Revisions(id, 1<<30)
	return numbersOf(all, which), err
}

func numbersOf(all []store.SubmissionRevision, which func(store.SubmissionRevision) bool) (out []int64) {
	for _, r := range all {
		if which(r) {
			out = append(out, r.Rev)
		}
	}
	return out
}

// useOld makes a revision that was stored earlier the present state.
func (s Service) useOld(t *store.Tx, sub store.SubmissionRow, r store.SubmissionRevision, now int64) error {
	var err error
	if r.Data, err = t.RevisionData(sub.ID, r.Rev); err != nil {
		return err
	}
	files, err := t.SubmissionFiles(sub.ID, r.Rev)
	if err != nil {
		return err
	}
	rec, err := s.reread(t, sub, r)
	if err != nil {
		return err
	}
	have := make([]File, len(files))
	for i, f := range files {
		have[i] = File(f)
	}
	r.CreatedAt = now
	return s.use(t, sub.Submission, r, rec, missing(rec, have))
}

// reread reads the stored XML of a revision again. It returns nil for what the server cannot read.
func (s Service) reread(t *store.Tx, sub store.SubmissionRow, r store.SubmissionRevision) (*xform.Record, error) {
	if r.Mode == modeE2EE || r.Data == nil {
		return nil, nil
	}
	schema, err := s.schema(t, sub.Form, r.Version)
	if err != nil {
		return nil, err
	}
	xml, err := t.RevisionContent(sub.ID, r.Rev)
	if err != nil {
		return nil, err
	}
	return s.read(schema, xml)
}

// Accept lets a record that was held back count: it appears in lists and changes shared lists.
func (s Service) Accept(ctx context.Context, sc authz.Scope, id, note string, from Origin) error {
	return s.decide(ctx, sc, id, note, "submission.accepted", from, func(t *store.Tx, sub store.SubmissionRow, note string, now int64) error {
		if err := t.SetQuarantine(id, "", now); err != nil {
			return err
		}
		if err := s.event(t, id, eventAccepted, sc.Who().Account, map[string]any{"reason": sub.Quarantine, "note": note}, now); err != nil {
			return err
		}
		sub.Quarantine = ""
		if sub.Review == reviewRejected {
			// It was refused before and then taken out of the bin.
			sub.Review = reviewReceived
			if err := t.SetReview(id, sub.Review, now); err != nil {
				return err
			}
		}
		if err := t.RecordChanged(sub.ID); err != nil {
			return err
		}
		// What the record asks of shared lists goes on waiting if a correction of it counts already, until the
		// two are one; see Receive.
		edits, err := counting(t, sub)
		if err != nil {
			return err
		}
		if len(edits) > 0 {
			s.joinAfter(t, edits)
			return nil
		}
		// All that led to the present revision counts, as if the record had never been held back. A
		// revision in conflict still has to be settled, and one that a person has not chosen does not count.
		all, err := t.Revisions(id, 1<<30)
		if err != nil {
			return err
		}
		chosen := leadingTo(all, sub.Rev)
		return s.acceptLists(t, sc, id, numbersOf(all, func(r store.SubmissionRevision) bool { return chosen[r.Rev] }), now)
	})
}

// Refuse puts a record that was held back in the bin, marked as rejected. It stays held back, so
// taking it out of the bin does not make it count.
func (s Service) Refuse(ctx context.Context, sc authz.Scope, id, note string, from Origin) error {
	return s.decide(ctx, sc, id, note, "submission.refused", from, func(t *store.Tx, sub store.SubmissionRow, note string, now int64) error {
		if err := t.SetReview(id, reviewRejected, now); err != nil {
			return err
		}
		if err := t.SetDeleted(id, now, now); err != nil {
			return err
		}
		if err := s.event(t, id, eventRefused, sc.Who().Account, map[string]any{"reason": sub.Quarantine, "note": note}, now); err != nil {
			return err
		}
		if err := s.lists().Refuse(t, id); err != nil {
			return err
		}
		return t.RecordChanged(sub.ID)
	})
}

func (s Service) decide(ctx context.Context, sc authz.Scope, id, note, action string, from Origin, change func(*store.Tx, store.SubmissionRow, string, int64) error) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > noteMax {
		return ErrText
	}
	return s.one(ctx, sc, authz.SubmissionReview, id, action, from, func(t *store.Tx, sub store.SubmissionRow, now int64) (map[string]any, error) {
		if sub.DeletedAt != 0 {
			return nil, store.ErrNotFound
		}
		if sub.Quarantine == "" {
			return nil, ErrNotHeld
		}
		return map[string]any{"reason": sub.Quarantine}, change(t, sub, note, now)
	})
}
