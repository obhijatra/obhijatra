// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"cmp"
	"errors"
	"maps"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Records overtake each other: the one that makes a row may wait for a large video while a later one that
// changes the row is here already. So every change a record asks for is kept, and carried out when its
// turn has come: when the row is here and the change that the device made to it just before has been
// carried out or dropped.

// Reasons why a change waits, or was dropped; the migration that makes entity_changes explains them.
const (
	forRow      = "create"
	forEarlier  = "earlier"
	forApproval = "approval"
	forRecord   = "record"
	isDeleted   = "deleted"
	isThere     = "exists"
	isLarge     = "large"
	isReplaced  = "replaced"
)

// word is on whose word a change is carried out.
type word int

const (
	nobody   word = iota // its turn has come by itself
	reviewer             // the record that makes the row was approved
	person               // somebody decided about this very change
)

// carryOut makes a change to a row, or notes why it has to wait, and then deals with those that waited
// for it. It returns how many bytes of rows that wrote.
func (s Service) carryOut(t *store.Tx, l store.List, h store.EntityChange, by word) (written int, problem string, err error) {
	row, problem, err := s.take(t, l, h, by)
	if err != nil || row.ID == "" {
		return 0, problem, err
	}
	written, err = s.release(t, l, row.ID)
	return written + rowSize(row.Label, row.Data), "", err
}

// release carries out the changes to a row whose turn has come. Call it after a change to the row was
// carried out or dropped, and after the row was made. It returns how many bytes of rows that wrote.
// Changes beyond the limit go on waiting.
func (s Service) release(t *store.Tx, l store.List, row string) (written int, err error) {
	if _, err := t.EntityByID(row); errors.Is(err, store.ErrNotFound) {
		return 0, nil // they all wait for the row itself
	} else if err != nil {
		return 0, err
	}
	for written <= maxWritten {
		h, err := t.NextEntityChange(l.ID, row)
		if errors.Is(err, store.ErrNotFound) {
			break
		}
		if err != nil {
			return written, err
		}
		// One that cannot be made after all goes to a person: the record it came with was dealt with
		// long ago.
		e, _, err := s.take(t, l, h, nobody)
		if err != nil {
			return written, err
		}
		written += rowSize(e.Label, e.Data)
	}
	return written, nil
}

// take makes a change to a row, or finds out why it has to wait, and notes what became of it. The row it
// returns is empty when nothing changed.
func (s Service) take(t *store.Tx, l store.List, h store.EntityChange, by word) (row store.Entity, problem string, err error) {
	if row, problem, err = s.attempt(t, l, &h, by); err != nil {
		return store.Entity{}, "", err
	}
	return row, problem, s.note(t, h)
}

// note stores what became of a change. If that was the last one of its record that waited, the device may
// stop showing the record's changes as its own, so it has to hear of the record.
func (s Service) note(t *store.Tx, h store.EntityChange) error {
	if h.ID == "" {
		h.ID = id.New()
		return t.AddEntityChange(h)
	}
	if err := t.SetEntityChange(h); err != nil || h.State == store.ChangeWaiting {
		return err
	}
	return s.tell(t, h.Submission)
}

func (s Service) tell(t *store.Tx, submission string) error {
	settled, err := s.Settled(t, submission)
	if err != nil || !settled {
		return err
	}
	if err := t.RecordChanged(submission); !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil // the record was deleted for good
}

// attempt makes a change to a row, or says in h why it has to wait.
func (s Service) attempt(t *store.Tx, l store.List, h *store.EntityChange, by word) (row store.Entity, problem string, err error) {
	none := store.Entity{}
	if by != person && (h.Rev > 1 || h.ID != "") {
		// An edit leaves alone what the record has changed before: the row may have moved on since.
		changed, err := t.ChangedByRevision(*h)
		if err != nil {
			return none, "", err
		}
		if changed {
			h.State, h.Reason = store.ChangePassed, ""
			before, err := t.EarlierRevision(*h)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return none, "", err
			}
			if h.Touched = corrected(before, *h); len(h.Touched) > 0 {
				problem = "row_kept"
			}
			return none, problem, nil
		}
	}
	row, err = t.EntityByID(h.Row)
	known := err == nil
	if !known && !errors.Is(err, store.ErrNotFound) {
		return none, "", err
	}
	rules, err := l.Rules()
	if err != nil {
		return none, "", err
	}
	late, early := false, false
	if known && row.DeletedAt == 0 && by != person {
		if h.Update {
			early, err = tooEarly(t, *h)
		} else {
			late, err = t.MadeByUpdate(l.ID, row.ID)
		}
		if err != nil {
			return none, "", err
		}
	}
	// wait keeps the change until its turn has come. ask hands it to a person now, because waiting will
	// not help.
	wait := func(reason string) (store.Entity, string, error) {
		h.State, h.Reason = store.ChangeWaiting, reason
		return none, "", nil
	}
	ask := func(reason, problem string) (store.Entity, string, error) {
		h.State, h.Reason, h.ExpiresAt = store.ChangeWaiting, reason, s.Site.Clock.Ms()
		return none, problem, nil
	}
	var why store.EntityVersion
	switch {
	case known && row.List != l.ID:
		h.State, h.Reason = store.ChangeDropped, ""
		return none, "id_taken", nil
	case known && row.DeletedAt > 0:
		// Never brings the row back. Once a person has, the change can still be made.
		return ask(isDeleted, "row_deleted")
	case early:
		return wait(forEarlier)
	case known && !h.Update && !late && by != person:
		return ask(isThere, "row_exists")
	case known:
		if why, err = mergeInto(t, l, &row, h, late, rules.Conflicts == "review"); err != nil {
			return none, "", err
		}
	case !h.Create && by != person:
		return wait(forRow)
	case h.Label+h.NewLabel == "":
		return ask(forRow, "label_missing")
	default:
		row = store.Entity{ID: h.Row, Label: cmp.Or(h.Label, h.NewLabel), Data: map[string]string{}, Owner: h.Account, CreatedBy: h.Account}
		changed, err := setValues(l, row.Data, kept(l, h.Data))
		if err != nil {
			return none, "", err
		}
		why = reasonOf(*h, "create")
		why.Changed = append([]string{labelField}, changed...)
		if h.Touched = why.Changed; h.Label == "" {
			h.Touched = changed // the device knows nothing of the new label
		}
	}
	switch {
	case rowSize(row.Label, row.Data) > MaxRow:
		return ask(isLarge, "row_too_large")
	case !known && rules.Approval && by == nobody:
		h.ExpiresAt = 0 // approving can take longer than any phone needs to send
		return wait(forApproval)
	}
	if row, err = s.step(t, l, row, why); err != nil {
		return none, "", err
	}
	h.State, h.Reason, h.Version = store.ChangeDone, "", row.Version
	return row, "", nil
}

// tooEarly reports whether a device made another change to the row before this one that is not here yet.
// The first change of a branch was made to a version from the server, or to the row as the device had
// made it. NextEntityChange applies the same rule.
func tooEarly(t *store.Tx, h store.EntityChange) (bool, error) {
	first := max(h.Trunk, 1)
	if h.Branch == "" || h.Base <= first {
		return false, nil
	}
	here, err := t.ChangeBefore(h)
	return !here, err
}

// kept leaves out the values of properties that the list no longer has.
func kept(l store.List, data map[string]string) map[string]string {
	out := make(map[string]string, len(data))
	for p, v := range data {
		if slices.Contains(l.Properties, p) {
			out[p] = v
		}
	}
	return out
}

func reasonOf(h store.EntityChange, action string) store.EntityVersion {
	return store.EntityVersion{Action: action, Source: "record", Submission: h.Submission, Account: h.Account, Device: h.Device, At: h.MadeAt}
}

// mergeInto puts a change into a row that exists. It always makes a new version, even when nothing
// changes: the device has counted this change too, and its next one will say so. late is for a record that
// makes a row which a person has made meanwhile by carrying out a later change.
func mergeInto(t *store.Tx, l store.List, row *store.Entity, h *store.EntityChange, late, keepStored bool) (why store.EntityVersion, err error) {
	v, trunk, err := views(t, *row, *h, late)
	if err != nil {
		return why, err
	}
	v.asked = asked(*h)
	maps.DeleteFunc(v.asked, func(p, _ string) bool { return p != labelField && !slices.Contains(l.Properties, p) })
	values, touched, clashes := merge(v, keepStored)
	h.Touched = touched
	why = reasonOf(*h, "update")
	why.Base, why.Trunk, why.Branch, why.Clashes = h.Base, trunk, h.Branch, clashes
	why.Changed = slices.Sorted(maps.Keys(values))
	if label, ok := values[labelField]; ok {
		row.Label = label
		delete(values, labelField)
	}
	row.Conflict = row.Conflict || len(clashes) > 0 || v.unknown
	_, err = setValues(l, row.Data, values)
	return why, err
}

// views finds out what the device showed when it made a change, and which version it had last had from
// this server. The base version alone does not say: a device that makes several changes offline counts
// them, so its "version 3" may be another than ours.
func views(t *store.Tx, row store.Entity, h store.EntityChange, late bool) (v sides, trunk int64, err error) {
	v = sides{stored: fields(row.Label, row.Data), seen: map[string]string{}, ours: map[string]string{}, later: map[string]bool{}}
	set := func(o store.EntityChange) {
		for _, p := range o.Touched {
			v.later[p] = true
		}
	}
	if !h.Update {
		// Whoever makes a row has seen nothing of it, and all that was changed in it came later.
		if !late {
			return v, 0, nil
		}
		done, err := t.ChangesDone(row.List, row.ID)
		for _, o := range done {
			set(o)
		}
		return v, 0, err
	}
	if trunk = h.Trunk; h.Branch == "" {
		trunk = h.Base // forms from before there were branches: the version is one of ours
	}
	switch {
	case trunk > 0:
		w, err := t.EntityVersion(row.ID, trunk)
		switch {
		case errors.Is(err, store.ErrNotFound):
			v.unknown = true // this database was put back from a backup
		case err != nil:
			return v, 0, err
		default:
			v.seen, v.ours = fields(w.Label, w.Data), fields(w.Label, w.Data)
		}
	case h.Branch != "":
		made, err := t.ChangeThatMakes(row.List, row.ID, h.Device)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return v, 0, err
		}
		if v.seen, trunk = asked(made), made.Version; made.State == store.ChangeDone {
			v.ours = asked(made)
		}
	}
	own, err := t.BranchChanges(row.List, row.ID, h.Branch)
	if err != nil {
		return v, 0, err
	}
	for _, o := range own {
		if o.Base > h.Base {
			if o.State == store.ChangeDone {
				set(o)
			}
			continue
		}
		// The device does not show what an edit does to a row that its record has changed before. And when
		// this change is such an edit, it takes the place of the one in the earlier revision.
		if o.Base == h.Base || o.Again || o.Submission == h.Submission && o.Rev != h.Rev {
			continue
		}
		maps.Copy(v.seen, asked(o))
		if o.State == store.ChangeDone {
			for _, p := range o.Touched {
				v.ours[p] = asked(o)[p]
			}
		}
	}
	return v, trunk, nil
}

// asked is what a change wants, with the label beside the properties. A change without a label leaves the
// label as it is.
func asked(h store.EntityChange) map[string]string {
	out := fields(h.Label, h.Data)
	if h.Label == "" {
		delete(out, labelField)
	}
	return out
}

// fields is a row as one map, with its label beside its properties.
func fields(label string, data map[string]string) map[string]string {
	out := maps.Clone(data)
	if out == nil {
		out = map[string]string{}
	}
	out[labelField] = label
	return out
}
