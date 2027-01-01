// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// An edit can arrive before the record it changes: the first one may still be waiting for a good
// connection to send its videos. Until then the edit is a record of its own, held back as
// "original_missing". When the original comes, both become one. So do they when a person has let the edit
// count meanwhile, or the same visit would count twice.

const (
	sourceDevice   = "device"
	sourceOpenRosa = "openrosa"
	// sourceWeb is a correction by somebody at the office.
	sourceWeb = "web"
	// SourceLink is a record of somebody without an account, who answered by a link.
	SourceLink = "public"
)

// Everybody else waits while the revisions of a record move to another one. So there is a limit to what may
// wait for one record; the rest stays apart, for a person.
const (
	maxWaiting        = 50       // revisions
	maxWaitingSize    = 32 << 20 // bytes of content
	maxWaitingChanges = entities.MaxHeldBack
)

// foundAgain are the reasons that say how an edit fits the record it changes. They are looked at again when
// the two meet. The others are about the edit itself.
var foundAgain = []string{ReasonConflict, ReasonNotAllowed, ReasonInBin, ReasonNoOriginal, ReasonNoFile}

// waitingFor returns the edits that waited for a record that is arriving, as far as they may join it.
// tooMany says that there are more.
func waitingFor(t *store.Tx, in Incoming) (waiting []store.WaitingEdit, tooMany bool, err error) {
	all, err := t.WaitingEdits(in.Form.ID, in.Instance, in.Account, []string{ReasonSameInstance, ReasonTooMany}, maxWaiting+1)
	var revisions, size, changes int64
	for _, w := range all {
		if revisions+w.Revisions > maxWaiting || size+w.Size > maxWaitingSize || changes+w.Changes > maxWaitingChanges {
			tooMany = true
			continue
		}
		waiting, revisions, size, changes = append(waiting, w), revisions+w.Revisions, size+w.Size, changes+w.Changes
	}
	return waiting, tooMany, err
}

// joinAfter takes in edits once the transaction has been saved. Their record is here whatever becomes of them,
// and whoever sent or accepted it may have gone by then.
func (s Service) joinAfter(t *store.Tx, edits []string) {
	if len(edits) == 0 {
		return
	}
	t.After(func(ctx context.Context) {
		if _, err := s.joinAll(store.Unchecked(ctx), edits); err != nil {
			s.Site.Log.Error("an edit could not join its record; it will be tried again", "error", err)
		}
	})
}

// counting lists the edits of a record that count already, so that join will make them part of it.
func counting(t *store.Tx, sub store.SubmissionRow) (edits []string, err error) {
	all, err := t.CountingEdits(sub.ID)
	if err != nil {
		return nil, err
	}
	for _, id := range all {
		first, err := t.Revision(id, 1)
		if err != nil {
			return nil, err
		}
		if of, err := meant(t, sub.Form, first.Replaces, first.Account); err != nil {
			return nil, err
		} else if of == sub.ID {
			edits = append(edits, id)
		}
	}
	return edits, nil
}

// joinAll takes in edits whose record is here now, each in a transaction of its own: one that fails does
// not keep the record or the others from being stored.
func (s Service) joinAll(ctx context.Context, edits []string) (joined int, err error) {
	for _, id := range edits {
		if ctx.Err() != nil {
			break
		}
		done, e := s.tryJoin(ctx, id)
		if e != nil {
			err = errors.Join(err, fmt.Errorf("edit %s: %w", id, e))
		}
		if done {
			joined++
		}
	}
	return joined, err
}

func (s Service) tryJoin(ctx context.Context, id string) (done bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			done, err = false, fmt.Errorf("%v\n%s", p, debug.Stack())
		}
	}()
	err = s.Site.DB.Write(ctx, func(t *store.Tx) (err error) {
		done, err = s.join(t, id)
		return err
	})
	return done && err == nil, err
}

// JoinWaiting takes in the edits that could not join their record when it arrived, or that a person put
// aside at that time. The housekeeping calls it.
func (s Service) JoinWaiting(ctx context.Context) (int, error) {
	var edits []string
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		edits, err = t.EditsToJoin(ReasonNoOriginal)
		return err
	})
	if err != nil {
		return 0, err
	}
	return s.joinAll(ctx, edits)
}

// join makes an edit that has waited part of the record it changes, if they still belong together.
func (s Service) join(t *store.Tx, id string) (bool, error) {
	project, err := t.SubmissionProject(id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil // it has joined already, or was deleted
	}
	if err != nil {
		return false, err
	}
	if err := t.LockSubmissions([]string{id}); err != nil {
		return false, err
	}
	edit, err := anyRecord(t, id, project)
	if err != nil {
		return false, err
	}
	rs, err := t.Revisions(id, 1<<30)
	if err != nil {
		return false, err
	}
	slices.Reverse(rs)
	form, err := t.SubmissionForm(edit.Form)
	if err != nil {
		return false, err
	}
	into, err := s.replaced(t, form, rs[0].Replaces, rs[0].Account)
	if errors.Is(err, store.ErrNotFound) || err == nil && (into.ID == id || edit.DeletedAt != 0) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	now := s.Site.Clock.Ms()
	held := edit.Quarantine != ""
	if held {
		// Refused, or out of the bin again after its record came: it waits until somebody accepts it.
		if stays, err := leftToPerson(t, id, into.ReceivedAt); err != nil || stays {
			return false, err
		}
	}
	who, err := sender(t, project, rs[0], now)
	if err != nil {
		return false, err
	}
	own, editor, err := rights(t, who, into)
	switch {
	case err != nil:
		return false, err
	case !held && (!own || into.Quarantine != "" || into.DeletedAt != 0):
		return false, nil // they do not both count, or not for the same person
	case !own && !editor:
		if edit.Quarantine == ReasonNoOriginal {
			err = t.SetQuarantine(id, ReasonNotAllowed, now)
		}
		return false, err
	}
	if held {
		err = s.takeHeld(t, form, edit, into, rs, editor, now)
	} else {
		err = s.takeCounting(t, edit, into, rs, now)
	}
	if err != nil {
		return false, err
	}
	if err := s.tellGone(t, edit.Submission); err != nil {
		return false, err
	}
	return true, audit.Append(t, now, authz.System, audit.Event{Action: "submission.joined", ObjectKind: "submission", ObjectID: id, Project: project,
		Details: map[string]any{"form": edit.Form, "into": into.ID}})
}

// takeHeld makes the revisions of an edit that was held back the next ones of a record, one after the
// other, as if they came only now. What was found out about them when they came still holds, and so does the
// choice of a person between them.
func (s Service) takeHeld(t *store.Tx, form store.Form, edit, into store.SubmissionRow, rs []store.SubmissionRevision, editor bool, now int64) error {
	st, err := formSettings(form)
	if err != nil {
		return err
	}
	reasons, err := s.reasons(t, edit.ID)
	if err != nil {
		return err
	}
	var count []int64
	var last store.SubmissionRevision
	chosen := leadingTo(rs, edit.Rev)
	for _, r := range rs {
		lost, err := s.foundFiles(t, r, into.ID, now)
		if err != nil {
			return err
		}
		aside := !r.Conflict && !chosen[r.Rev]
		why := objection(reasons[r.Rev], editor, st, into, lost)
		r.Conflict = !aside && (why != "" || r.Replaces != into.CurrentInstance)
		if r, err = s.move(t, r, into.ID, why, now); err != nil {
			return err
		}
		if !r.Conflict && !aside {
			into.CurrentInstance, into.Review = r.Instance, reviewReceived
			count, last = append(count, r.Rev), r
		}
	}
	if err := s.taken(t, edit, into, last, now); err != nil || into.Quarantine != "" || len(count) == 0 {
		return err
	}
	problems, err := s.lists().Accept(t, into.ID, count)
	return s.noteLists(t, into.ID, edit.Account, problems, err, now)
}

// leadingTo returns the number of a revision and those of the revisions it was made from. Any other one that is
// not in conflict was set aside when a person chose this one.
func leadingTo(rs []store.SubmissionRevision, rev int64) map[int64]bool {
	out := map[int64]bool{}
	i := slices.IndexFunc(rs, func(r store.SubmissionRevision) bool { return r.Rev == rev })
	for i >= 0 && !out[rs[i].Rev] {
		out[rs[i].Rev] = true
		from := rs[i].Replaces
		i = slices.IndexFunc(rs, func(r store.SubmissionRevision) bool { return r.Instance == from })
	}
	return out
}

// takeCounting does the same with an edit that somebody has let count. It goes on counting as it is, with
// its review, unless the record has been changed in another way since, or counted while the edit was in the
// bin. Then a person has to choose.
func (s Service) takeCounting(t *store.Tx, edit, into store.SubmissionRow, rs []store.SubmissionRevision, now int64) error {
	came, err := revisions(t, into.ID, func(r store.SubmissionRevision) bool { return !r.Conflict })
	if err != nil {
		return err
	}
	back, err := broughtBack(t, edit.ID, into.ReceivedAt)
	if err != nil {
		return err
	}
	fits := rs[0].Replaces == into.CurrentInstance && !back
	last := store.SubmissionRevision{Rev: into.Rev}
	for _, r := range rs {
		if _, err := s.foundFiles(t, r, into.ID, now); err != nil {
			return err
		}
		present := fits && r.Rev == edit.Rev
		r.Conflict = r.Conflict || !fits
		if r, err = s.move(t, r, into.ID, "", now); err != nil {
			return err
		}
		if present {
			last = r
		}
	}
	if err := s.taken(t, edit, into, last, now); err != nil {
		return err
	}
	// What the record asks of shared lists has waited until now, so that it does not get in the way of
	// what the edit has done already.
	problems, err := s.lists().AcceptLate(t, into.ID, came, last.Rev)
	return s.noteLists(t, into.ID, into.Account, problems, err, now)
}

// leftToPerson reports whether an edit that is held back must not be joined by itself, because of what a person did
// with it. Its review does not tell: it starts again when the collector sends a further edit.
func leftToPerson(t *store.Tx, id string, since int64) (bool, error) {
	es, err := t.SubmissionEvents(id, "", 1<<30)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(es, func(e store.SubmissionEvent) bool { return e.Kind == eventRefused || e.Kind == eventAccepted })
	if i >= 0 && es[i].Kind == eventRefused {
		return true, nil
	}
	return broughtBack(t, id, since)
}

// broughtBack reports whether a record was taken out of the bin since then, and nobody has said after that that
// it counts.
func broughtBack(t *store.Tx, id string, since int64) (bool, error) {
	es, err := t.SubmissionEvents(id, "", 1<<30)
	i := slices.IndexFunc(es, func(e store.SubmissionEvent) bool { return e.Kind == eventRestored || e.Kind == eventAccepted })
	return i >= 0 && es[i].Kind == eventRestored && es[i].At >= since, err
}

// taken finishes a join: all revisions of edit are in the record into. last is the one that counts from now
// on, if it is one of them.
func (s Service) taken(t *store.Tx, edit, into store.SubmissionRow, last store.SubmissionRevision, now int64) error {
	// Whoever was told of the edit as a record of its own must hear that there is none any more.
	if edit.DeletedAt == 0 {
		if err := s.tell(t, edit.ID, HookDeleted, edit.Rev, now); err != nil {
			return err
		}
	}
	if err := t.DissolveSubmission(edit.ID, into.ID); err != nil {
		return err
	}
	clash, err := revisions(t, into.ID, func(r store.SubmissionRevision) bool { return r.Conflict })
	if err != nil {
		return err
	}
	if len(clash) > 0 {
		if err := t.SetConflict(into.ID, true, now); err != nil {
			return err
		}
	}
	if last.Submission != "" {
		if err := s.useOld(t, into, last, now); err != nil {
			return err
		}
		if edit.Quarantine == "" && edit.Review != reviewReceived {
			if err := t.SetReview(into.ID, edit.Review, now); err != nil {
				return err
			}
		}
	}
	return t.RecordChanged(into.ID)
}

// move makes a revision the next one of another record, and notes that in the history. why is the reason
// for a conflict, if there is one besides another edit.
func (s Service) move(t *store.Tx, r store.SubmissionRevision, into, why string, now int64) (store.SubmissionRevision, error) {
	next, err := t.NextRevision(into)
	if err != nil {
		return r, err
	}
	if err := t.MoveRevision(r.Submission, r.Rev, into, next, r.Conflict); err != nil {
		return r, err
	}
	if err := s.lists().Moved(t, r.Submission, r.Rev, into, next); err != nil {
		return r, err
	}
	r.Submission, r.Rev = into, next
	if r.Conflict {
		if why == "" {
			why = ReasonConflict
		}
		return r, s.event(t, into, eventConflict, r.Account, map[string]any{"rev": next, "reason": why}, now)
	}
	return r, s.event(t, into, eventEdited, r.Account, map[string]any{"rev": next, "source": r.Source}, now)
}

// foundFiles gives a revision the files that it names and did not bring, now that the record which should
// have them is here. It reports whether some are still missing.
func (s Service) foundFiles(t *store.Tx, r store.SubmissionRevision, record string, now int64) (lost bool, err error) {
	wanted, err := t.WantedFiles(r.Submission, r.Rev)
	if err != nil {
		return false, err
	}
	files := make([]EarlierFile, len(wanted))
	for i, f := range wanted {
		files[i] = EarlierFile{File: File(f.SubmissionFile), From: f.From}
	}
	found, missing, err := s.earlier(t, record, files, now)
	if err != nil {
		return false, err
	}
	return len(missing) > 0, t.WantedArrived(r.Submission, r.Rev, storeFiles(found))
}

// reasons returns why the carrier wanted a person to look at a revision, by its number.
func (s Service) reasons(t *store.Tx, id string) (map[int64]string, error) {
	es, err := t.SubmissionEvents(id, "", 1<<30)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for _, e := range es {
		if !slices.Contains([]string{eventReceived, eventEdited, eventConflict, eventCorrected}, e.Kind) {
			continue
		}
		var d struct {
			Rev    int64  `json:"rev"`
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return nil, err
		}
		// The newest counts: older ones can be about a record that joined this one before, and its
		// revisions had other numbers.
		if _, known := out[d.Rev]; known {
			continue
		}
		if out[d.Rev] = d.Reason; e.Kind == eventCorrected || slices.Contains(foundAgain, d.Reason) {
			out[d.Rev] = ""
		}
	}
	return out, nil
}

// sender is the person who sent a stored revision, with the rights they have now. Nobody is known for one
// that came through a public link.
func sender(t *store.Tx, project string, r store.SubmissionRevision, now int64) (authz.Principal, error) {
	if r.Account == "" {
		return authz.Principal{}, nil
	}
	a, err := t.Account(r.Account)
	if err != nil {
		return authz.Principal{}, err
	}
	who, err := t.Principal(a, now)
	switch r.Source {
	case sourceDevice:
		who.Kind, who.Device = "device", r.Device
	case sourceOpenRosa:
		who = who.OnSurveyApp(r.Device, project)
	}
	return who, err
}
