// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"cmp"
	"errors"
	"maps"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Records overtake each other: the one that makes a row may wait for a large video while a later one that
// changes the row is here already. So every change a record asks for is kept, and carried out when its
// turn has come: when the row is here and the change that the device made to it just before has been
// dealt with.

// Reasons why a change waits, or was dropped; the migration that makes entity_changes explains them.
const (
	forRow      = "create"
	forEarlier  = "earlier"
	forApproval = "approval"
	forRecord   = "record"
	isDeleted   = "deleted"
	isThere     = "exists"
	isLarge     = "large"
	isOutside   = "outside"
	isReplaced  = "replaced"
)

// word is on whose word a change is carried out.
type word int

const (
	nobody    word = iota // its turn has come by itself
	overtaken             // the same, but a newer revision of the record counts already
	reviewer              // the record that makes the row was approved
	person                // somebody decided about this very change
)

// maxReleased is how many changes that waited are carried out in one go.
const maxReleased = 500

// turns carries out changes in one transaction. It is given those to one row one after the other, so that
// it can keep what it has read about the row: a run of many changes would else be read again for each.
type turns struct {
	Service
	t *store.Tx
	// written is how many bytes of rows have been written, and read how many were read for changes that then
	// had to wait, or from the history.
	written, read int
	// may holds which rows somebody's changes may be made to; see rowsOf.
	may map[sender]store.RowAccess
	// approver is who approved the record, for the word of a reviewer.
	approver authz.Principal

	list store.List
	row  string
	// changed is set when something about the row may have made others ready that wait for it.
	changed bool
	// runs are the changes that devices made to the row, by branch, and made those with which they made
	// the row, by device.
	runs map[string][]store.EntityChange
	made map[string]store.EntityChange
	// near says of accounts whether their devices can have the row as it is; see mayChange.
	near map[string]bool
	// had is the last version of the row that was read from its history.
	had store.EntityVersion
}

func (w *turns) full() bool { return w.written > maxBytes || w.read > maxBytes }

func (s Service) turns(t *store.Tx) *turns {
	return &turns{Service: s, t: t, may: map[sender]store.RowAccess{}}
}

// byRow brings what concerns one row together, in the place where the first of it was.
func byRow[T any](all []T, row func(T) string) []T {
	first := map[string]int{}
	for i, x := range all {
		if _, known := first[row(x)]; !known {
			first[row(x)] = i
		}
	}
	return slices.SortedStableFunc(slices.Values(all), func(a, b T) int { return cmp.Compare(first[row(a)], first[row(b)]) })
}

func rowOf(h store.EntityChange) string { return h.List + "|" + h.Row }

// turnTo ends what was going on with another row.
func (w *turns) turnTo(l store.List, row string) error {
	if w.list.ID == l.ID && w.row == row {
		return nil
	}
	err := w.finish()
	w.list, w.row, w.near, w.had = l, row, map[string]bool{}, store.EntityVersion{}
	w.runs, w.made = map[string][]store.EntityChange{}, map[string]store.EntityChange{}
	return err
}

// carryOut makes a change to a row, or notes why it has to wait. Those that waited for it have their turn
// in finish.
func (w *turns) carryOut(l store.List, h store.EntityChange, by word) (problem string, err error) {
	if err := w.turnTo(l, h.Row); err != nil {
		return "", err
	}
	return w.take(&h, by)
}

// release carries out the changes to a row whose turn has come. Call it after the row was made, or after
// a change to it was dropped.
func (w *turns) release(l store.List, row string) error {
	if err := w.turnTo(l, row); err != nil {
		return err
	}
	w.changed = true
	return w.finish()
}

// finish carries out the changes whose turn has come through what was done to the row. Call it after the
// last change. Those beyond the limits go on waiting until the device sends the next one.
func (w *turns) finish() error {
	if !w.changed {
		return nil
	}
	w.changed = false
	if _, err := w.t.EntityByID(w.list.ID, w.row); errors.Is(err, store.ErrNotFound) {
		return nil // they all wait for the row itself
	} else if err != nil {
		return err
	}
	ready, err := w.t.ReadyChanges(w.list.ID, w.row, maxReleased)
	if err != nil {
		return err
	}
	dealt := map[string]bool{}
	for n := 0; len(ready) > 0 && n < maxReleased && !w.full(); n++ {
		change := ready[0]
		if ready = ready[1:]; dealt[change] {
			continue
		}
		dealt[change] = true
		h, err := w.t.EntityChange(change)
		if err != nil {
			return err
		}
		// One that cannot be made after all goes to a person: the record it came with was dealt with
		// long ago.
		if _, err := w.take(&h, nobody); err != nil {
			return err
		}
		if h.State == store.ChangeWaiting || h.Again || h.Branch == "" {
			continue
		}
		more, err := w.t.ChangesOnTop(h)
		if err != nil {
			return err
		}
		ready = append(ready, more...)
	}
	w.changed = false
	return nil
}

// take makes a change to the row, or finds out why it has to wait, and notes what became of it.
func (w *turns) take(h *store.EntityChange, by word) (problem string, err error) {
	row, problem, err := w.attempt(h, by)
	if err != nil {
		return "", err
	}
	if size := rowSize(row.Label, row.Data); h.State == store.ChangeDone {
		w.written += size
	} else {
		w.read += size
	}
	switch {
	case h.State == store.ChangeDone:
		w.changed = true
	case h.State == store.ChangePassed && !h.Again:
		w.changed = true // what the device did on top of it waits for it
	case h.Reason == forEarlier:
		w.changed = true // the ones before it may be here, but were too many for one go
	}
	return problem, w.note(h)
}

// note stores what became of a change. If that was the last one of its record that waited, the device may
// stop showing the record's changes as its own, so it has to hear of the record.
func (w *turns) note(h *store.EntityChange) error {
	isNew := h.ID == ""
	if isNew {
		h.ID = id.New()
	}
	w.remember(*h)
	if isNew {
		return w.t.AddEntityChange(*h)
	}
	if err := w.t.SetEntityChange(*h); err != nil || h.State == store.ChangeWaiting {
		return err
	}
	return w.tell(w.t, h.Submission)
}

// remember brings what was read about the row up to date.
func (w *turns) remember(h store.EntityChange) {
	if h.List != w.list.ID || h.Row != w.row {
		return
	}
	if h.Create {
		clear(w.made)
	}
	run, read := w.runs[h.Branch]
	if !read || h.Branch == "" {
		return
	}
	i, known := slices.BinarySearchFunc(run, h, func(a, b store.EntityChange) int {
		return cmp.Or(cmp.Compare(a.Base, b.Base), cmp.Compare(a.ID, b.ID))
	})
	if known {
		run = slices.Delete(run, i, i+1)
	}
	if h.State != store.ChangePassed || !h.Again {
		run = slices.Insert(run, i, h)
	}
	w.runs[h.Branch] = run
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

// attempt makes a change to the row, or says in h why it has to wait. row is what it has read or made.
func (w *turns) attempt(h *store.EntityChange, by word) (row store.Entity, problem string, err error) {
	t, l, none := w.t, w.list, store.Entity{}
	if by != person && (h.Rev > 1 || h.ID != "") {
		// An edit leaves alone what the record has changed before: the row may have moved on since.
		changed, err := t.ChangedByRevision(*h)
		if err != nil {
			return none, "", err
		}
		if changed {
			h.State, h.Reason = store.ChangePassed, ""
			if by == overtaken {
				return none, "", nil // the newer values are there
			}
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
	row, err = t.EntityByID(l.ID, h.Row)
	known := err == nil
	if !known && !errors.Is(err, store.ErrNotFound) {
		return none, "", err
	}
	rules, err := l.Rules()
	if err != nil {
		return none, "", err
	}
	late, early := false, false
	if known && row.DeletedAt == 0 {
		if !h.Update {
			late, err = t.MadeByUpdate(l.ID, row.ID)
		} else if by != person {
			early, err = tooEarly(t, *h)
		}
		if err != nil {
			return none, "", err
		}
	}
	// wait keeps the change until its turn has come. ask hands it to a person now, because waiting will
	// not help.
	wait := func(reason string) (store.Entity, string, error) {
		h.State, h.Reason = store.ChangeWaiting, reason
		return row, "", nil
	}
	ask := func(reason, problem string) (store.Entity, string, error) {
		h.State, h.Reason, h.ExpiresAt = store.ChangeWaiting, reason, w.Site.Clock.Ms()
		return row, problem, nil
	}
	var why store.EntityVersion
	maker := *h
	switch {
	case known && row.DeletedAt > 0:
		// Never brings the row back. Once a person has, the change can still be made.
		return ask(isDeleted, "row_deleted")
	case early:
		return wait(forEarlier)
	case known && !h.Update && !late && by != person:
		return ask(isThere, "row_exists")
	case known:
		if by != person {
			if may, err := w.mayChange(row, *h); err != nil {
				return none, "", err
			} else if !may {
				return ask(isOutside, "row_outside")
			}
		}
		if why, err = w.mergeInto(&row, h, late, rules.Conflicts == "review"); err != nil {
			return none, "", err
		}
	case !h.Create && by != person:
		return wait(forRow)
	case h.Label+h.NewLabel == "":
		return ask(forRow, "label_missing")
	default:
		owner := ""
		if maker, owner, err = makerOf(t, *h); err != nil {
			return none, "", err
		}
		row = store.Entity{ID: h.Row, Label: cmp.Or(h.Label, h.NewLabel), Data: map[string]string{}, Owner: owner, CreatedBy: owner}
		changed, err := setValues(l, row.Data, kept(l, h.Data))
		if err != nil {
			return none, "", err
		}
		why = reasonOf(maker, "create")
		why.Changed = append([]string{labelField}, changed...)
		// Also those that it empties: the record that makes the row may still come. A new label is not
		// among them, since the device knows nothing of it.
		h.Touched = slices.Sorted(maps.Keys(wanted(l, *h)))
	}
	switch {
	case rowSize(row.Label, row.Data) > MaxRow:
		return ask(isLarge, "row_too_large")
	case !known && rules.Approval && by < reviewer:
		h.ExpiresAt = 0 // approving can take longer than any phone needs to send
		return wait(forApproval)
	}
	if by != person && maker.Device == "" {
		// A correction on the website must not make a row, or move one, where the person may not change it.
		rows, err := w.rowsOf(maker)
		if err != nil {
			return none, "", err
		}
		if may := rows.Allows(l, row) || by == reviewer && w.editable(w.approver).Allows(l, row); !may {
			return ask(isOutside, "row_outside")
		}
	}
	if row, err = w.step(t, l, row, why); err != nil {
		return none, "", err
	}
	h.State, h.Reason, h.Version = store.ChangeDone, "", row.Version
	maps.DeleteFunc(w.near, func(account string, can bool) bool { return !can || h.Device == "" || h.Account != account })
	return row, "", nil
}

// sender is on whose rights a change is made: those of the person who sent it, from a device or on the
// website.
type sender struct {
	list, account string
	device        bool
}

// rowsOf says which rows of the list a change may be made to without asking a person. From a device these
// are the rows that the list gives to devices of whoever sent it. Whether a form of theirs still uses the
// list does not matter, since records also come after a form was closed or a role has ended. A correction
// made on the website needs the right to change the list.
func (w *turns) rowsOf(h store.EntityChange) (store.RowAccess, error) {
	by := sender{h.List, h.Account, h.Device != ""}
	if rows, known := w.may[by]; known {
		return rows, nil
	}
	a, err := w.t.Account(h.Account)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.RowAccess{}, err
	}
	who, err := w.t.Principal(a, w.Site.Clock.Ms())
	if err != nil {
		return store.RowAccess{}, err
	}
	if by.device {
		w.may[by], err = rowsGiven(who, w.list)
		return w.may[by], err
	}
	w.may[by] = w.editable(who)
	return w.may[by], nil
}

// editable says which rows of the list somebody may change by hand.
func (w *turns) editable(who authz.Principal) (none store.RowAccess) {
	if edit, err := authz.Decide(who, authz.ListEdit, w.list.Project); err == nil {
		return store.ScopeRows(edit)
	}
	return none
}

// makerOf says on whose rights a record makes a new row, and whose row it is. An edit that names the row as the
// revision before did has not changed anything in it. And whoever corrects a row does not take it away from the
// person who registered it, whose phone may get it only as its owner.
func makerOf(t *store.Tx, h store.EntityChange) (maker store.EntityChange, owner string, err error) {
	if maker, owner = h, h.Account; h.Rev <= 1 {
		return maker, owner, nil
	}
	before, err := t.MadeBefore(h)
	same := true
	for _, b := range before {
		if same = same && len(corrected(b, maker)) == 0; same {
			maker = b
		}
		owner = b.Account
	}
	return maker, owner, err
}

// mayChange reports whether a change may be made to a row that is here without asking a person. A device
// goes on showing a row that its own changes have moved out of the person's sight, until it hears that
// they were carried out; the changes that it makes until then count too.
func (w *turns) mayChange(row store.Entity, h store.EntityChange) (bool, error) {
	rows, err := w.rowsOf(h)
	if err != nil || h.Device == "" {
		return rows.Allows(w.list, row), err
	}
	can, known := w.near[h.Account]
	if !known {
		if can = rows.Allows(w.list, row); !can {
			var read int
			if can, read, err = w.t.MovedAwayBy(h.Account, rows, row.Key); err != nil {
				return false, err
			}
			w.read += read
		}
		w.near[h.Account] = can
	}
	return can, nil
}

// tooEarly reports whether a device made another change to the row before this one that is not here yet.
// The first change of a branch was made to a version from the server, or to the row as the device had
// made it. ReadyChanges applies the same rule.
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

// wanted is what a change asks for of what the list still has.
func wanted(l store.List, h store.EntityChange) map[string]string {
	h.Data = kept(l, h.Data)
	return asked(h)
}

func reasonOf(h store.EntityChange, action string) store.EntityVersion {
	return store.EntityVersion{Action: action, Source: "record", Submission: h.Submission, Account: h.Account, Device: h.Device, At: h.MadeAt}
}

// mergeInto puts a change into a row that exists. It always makes a new version, even when nothing
// changes: the device has counted this change too, and its next one will say so. late is for a record that
// makes a row which a person has made meanwhile by carrying out a later change.
func (w *turns) mergeInto(row *store.Entity, h *store.EntityChange, late, keepStored bool) (why store.EntityVersion, err error) {
	v, trunk, err := w.views(*row, *h, late)
	if err != nil {
		return why, err
	}
	v.asked = wanted(w.list, *h)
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
	_, err = setValues(w.list, row.Data, values)
	return why, err
}

// views finds out what the device showed when it made a change, and which version it had last had from
// this server. The base version alone does not say: a device that makes several changes offline counts
// them, so its "version 3" may be another than ours.
func (w *turns) views(row store.Entity, h store.EntityChange, late bool) (v sides, trunk int64, err error) {
	v = sides{stored: fields(row.Label, row.Data), seen: map[string]string{}, ours: map[string]string{}, sure: map[string]bool{}, guess: map[string]bool{}, later: map[string]bool{}}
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
		done, err := w.t.ChangesDone(row.List, row.ID)
		for _, o := range done {
			w.read += rowSize(o.Label, o.Data)
			set(o)
		}
		return v, 0, err
	}
	if trunk = h.Trunk; h.Branch == "" {
		trunk = h.Base // forms from before there were branches: the version is one of ours
	}
	switch {
	case trunk > 0:
		if w.had.Version != trunk {
			if w.had, err = w.t.EntityVersion(row.Key, trunk); err != nil && !errors.Is(err, store.ErrNotFound) {
				return v, 0, err
			}
			w.read += rowSize(w.had.Label, w.had.Data)
		}
		// It is not there if this database was put back from a backup.
		if v.unknown = w.had.Version == 0; !v.unknown {
			v.seen, v.ours = fields(w.had.Label, w.had.Data), fields(w.had.Label, w.had.Data)
		}
	case h.Branch != "":
		made, known := w.made[h.Device]
		if !known {
			if made, err = w.t.ChangeThatMakes(row.List, row.ID, h.Device); err != nil && !errors.Is(err, store.ErrNotFound) {
				return v, 0, err
			}
			w.made[h.Device] = made
		}
		v.gap = made.ID == ""
		if v.seen, trunk = asked(made), made.Version; made.State == store.ChangeDone {
			v.ours = asked(made)
		}
		for p := range v.seen {
			v.guess[p] = made.Alone
		}
	}
	own, known := w.runs[h.Branch]
	if !known {
		if own, err = w.t.BranchChanges(row.List, row.ID, h.Branch); err != nil {
			return v, 0, err
		}
		for _, o := range own {
			w.read += rowSize(o.Label, o.Data)
		}
		w.runs[h.Branch] = own
	}
	next := max(h.Trunk, 1) // the base of the first change that the device made in this run
	for _, o := range own {
		if o.Base > h.Base {
			if o.State == store.ChangeDone {
				set(o)
			}
			continue
		}
		// The device does not show what an edit does to a row that its record has changed before. And when
		// this change is such an edit, it takes the place of the one in the earlier revision.
		if o.Base == h.Base || o.Again {
			continue
		}
		if o.Base > next {
			v.gap, v.sure = true, map[string]bool{}
		}
		if next = o.Base + 1; o.Submission == h.Submission && o.Rev != h.Rev {
			continue
		}
		maps.Copy(v.seen, asked(o))
		for p := range asked(o) {
			v.sure[p], v.guess[p] = true, o.Alone
		}
		if o.State == store.ChangeDone {
			for _, p := range o.Touched {
				v.ours[p] = asked(o)[p]
			}
		}
	}
	if h.Branch != "" && h.Base > next {
		v.gap, v.sure = true, nil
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

// fields is a row as one map to compare with others, with its label beside its properties.
func fields(label string, data map[string]string) map[string]string {
	out := make(map[string]string, len(data)+1)
	for p, v := range data {
		out[p] = composed(v)
	}
	out[labelField] = composed(label)
	return out
}
