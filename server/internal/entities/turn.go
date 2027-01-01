// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"sync"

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
// it can keep what it has read about the row: a run of many changes would else be read again for each. Call end
// after the last.
type turns struct {
	Service
	t *store.Tx
	// written and read are how many bytes of rows have been written, and read to judge changes; see maxBytes.
	written, read int
	// ahead is what the changes that are still to come will take of that; see room.
	ahead int
	// may holds which rows somebody's changes may be made to; see rowsOf.
	may map[sender]store.RowAccess
	// approver is who approved the record, for the word of a reviewer.
	approver authz.Principal
	// floor is store.Tx.VersionFloor. lists and lines are what was read of lists and revisions; see anyList
	// and line.
	floor func() (int64, error)
	lists map[string]listState
	lines map[revision][]int64
	// saved are the keys of rows that were written, and settled the records of which a change that waited was
	// dealt with. The devices hear of both in end.
	saved, settled map[string]bool

	known
	// changed is set when something about the row may have made others ready that wait for it.
	changed bool
}

func (s Service) turns(t *store.Tx) *turns {
	return &turns{Service: s, t: t, may: map[sender]store.RowAccess{}, floor: sync.OnceValues(t.VersionFloor), lists: map[string]listState{}, lines: map[revision][]int64{},
		saved: map[string]bool{}, settled: map[string]bool{}, known: about(store.List{}, "")}
}

// end deals with what the last row leaves, and lets the devices know what has changed.
func (w *turns) end() error {
	if err := w.finish(); err != nil {
		return err
	}
	if err := w.t.EntitiesChanged(w.list.Project, slices.Sorted(maps.Keys(w.saved))); err != nil {
		return err
	}
	for _, submission := range slices.Sorted(maps.Keys(w.settled)) {
		if err := w.tell(w.t, submission); err != nil {
			return err
		}
	}
	return nil
}

// listState is a list, which may have been deleted.
type listState struct {
	store.List
	deleted bool
}

func (w *turns) anyList(list string) (listState, error) {
	l, read := w.lists[list]
	if !read {
		var err error
		if l.List, l.deleted, err = w.t.AnyList(list); err != nil {
			return l, err
		}
		w.lists[list] = l
	}
	return l, nil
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

// turnTo begins with a row. Changes to the one before that waited for what was done have their turn now.
func (w *turns) turnTo(l store.List, row string) error {
	if w.list.ID == l.ID && w.rowID == row {
		return nil
	}
	err := w.finish()
	w.known = about(l, row)
	return err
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

// finish carries out the changes whose turn has come through what was done to the row. Those beyond the
// limits go on waiting until the device sends the next one.
func (w *turns) finish() error {
	if !w.changed || !w.room() {
		w.changed = false
		return nil
	}
	w.changed = false
	ready, looked, err := w.t.ReadyChanges(w.list.ID, w.rowID, maxReleased)
	if err != nil {
		return err
	}
	if w.looked(looked, 0); len(ready) == 0 {
		return nil
	}
	if _, here, err := w.entity(); err != nil || !here {
		return err // they all wait for the row itself
	}
	dealt := map[string]bool{}
	for n := 0; len(ready) > 0 && n < maxReleased && w.room(); n++ {
		change := ready[0]
		if ready = ready[1:]; dealt[change] {
			continue
		}
		dealt[change] = true
		h, err := w.whole(change)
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
		w.looked(len(more), 0)
		ready = append(ready, more...)
	}
	w.changed = false
	return nil
}

// take makes a change to the row, or finds out why it has to wait, and notes what became of it.
func (w *turns) take(h *store.EntityChange, by word) (problem string, err error) {
	if problem, err = w.attempt(h, by); err != nil {
		return "", err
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
	w.written += perNote
	if h.ID == "" {
		h.ID = id.New()
		w.remember(*h)
		return w.t.AddEntityChange(*h)
	}
	w.remember(*h)
	if h.State != store.ChangeWaiting {
		w.settled[h.Submission] = true
	}
	return w.t.SetEntityChange(*h)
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

// attempt makes a change to the row, or says in h why it has to wait.
func (w *turns) attempt(h *store.EntityChange, by word) (problem string, err error) {
	l := w.list
	if by != person && (h.Rev > 1 || h.ID != "") {
		if passed, problem, err := w.passOver(h, by); passed || err != nil {
			return problem, err
		}
	}
	row, here, err := w.entity()
	if err != nil {
		return "", err
	}
	rules, err := l.Rules()
	if err != nil {
		return "", err
	}
	late, early := false, false
	if here && row.DeletedAt == 0 {
		if !h.Update {
			late, err = w.madeByPerson()
		} else if by != person {
			early, err = w.tooEarly(*h)
		}
		if err != nil {
			return "", err
		}
	}
	// wait keeps the change until its turn has come. ask hands it to a person now, because waiting will
	// not help.
	wait := func(reason string) (string, error) {
		h.State, h.Reason = store.ChangeWaiting, reason
		return "", nil
	}
	ask := func(reason, problem string) (string, error) {
		h.State, h.Reason, h.ExpiresAt = store.ChangeWaiting, reason, w.Site.Clock.Ms()
		return problem, nil
	}
	var why store.EntityVersion
	maker := *h
	switch {
	case here && row.DeletedAt > 0:
		// Never brings the row back. Once a person has, the change can still be made.
		return ask(isDeleted, "row_deleted")
	case early:
		return wait(forEarlier)
	case here && !h.Update && !late && by != person:
		return ask(isThere, "row_exists")
	case here:
		if by != person {
			if may, err := w.mayChange(row, *h); err != nil {
				return "", err
			} else if !may {
				return ask(isOutside, "row_outside")
			}
		}
		if why, err = w.mergeInto(&row, h, late, rules.Conflicts == "review"); err != nil {
			return "", err
		}
	case !h.Create && by != person:
		return wait(forRow)
	case h.Label+h.NewLabel == "":
		return ask(forRow, "label_missing")
	default:
		owner := ""
		if maker, owner, err = w.makerOf(*h); err != nil {
			return "", err
		}
		row = store.Entity{ID: h.Row, Label: cmp.Or(h.Label, h.NewLabel), Data: map[string]string{}, Owner: owner, CreatedBy: owner}
		changed, err := setValues(l, row.Data, kept(l, h.Data))
		if err != nil {
			return "", err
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
	case !here && rules.Approval && by < reviewer:
		h.ExpiresAt = 0 // approving can take longer than any phone needs to send
		return wait(forApproval)
	}
	if by != person && maker.Device == "" {
		// A correction on the website must not make a row, or move one, where the person may not change it.
		rows, err := w.rowsOf(maker)
		if err != nil {
			return "", err
		}
		if may := rows.Allows(l, row) || by == reviewer && w.editable(w.approver).Allows(l, row); !may {
			return ask(isOutside, "row_outside")
		}
	}
	if h.Version, err = w.save(row, why); err != nil {
		return "", err
	}
	h.State, h.Reason = store.ChangeDone, ""
	maps.DeleteFunc(w.near, func(account string, can bool) bool { return !can || h.Device == "" || h.Account != account })
	return "", nil
}

// passOver leaves a change alone if the record has changed the row before: the row may have moved on since.
func (w *turns) passOver(h *store.EntityChange, by word) (passed bool, problem string, err error) {
	asks, err := w.asks(h.Submission)
	if err != nil {
		return false, "", err
	}
	i := slices.IndexFunc(asks, func(o store.EntityChange) bool {
		switch {
		case o.Rev == h.Rev || o.State == store.ChangePassed || !counts(o):
			return false
		case o.Rev < h.Rev:
			return true // what counts is that it named the row first
		case by == overtaken:
			// The newer revision goes first, also where a person has yet to decide about it. Where it waits for
			// another change, the two take their turn as if they had come in their order.
			return o.State != store.ChangeWaiting || o.Reason != forRow && o.Reason != forEarlier
		}
		return o.State == store.ChangeDone
	})
	if i < 0 {
		return false, "", nil
	}
	accepted := by == nobody && h.Reason == forRecord
	if h.State, h.Reason = store.ChangePassed, ""; asks[i].Rev > h.Rev && !accepted {
		return true, "", nil // the newer values are there, and nobody has chosen this revision instead
	}
	before, err := w.earlier(*h)
	if err != nil {
		return false, "", err
	}
	if h.Touched = corrected(before, *h); len(h.Touched) > 0 {
		problem = "row_kept"
	}
	return true, problem, nil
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
func (w *turns) makerOf(h store.EntityChange) (maker store.EntityChange, owner string, err error) {
	if maker, owner = h, h.Account; h.Rev <= 1 {
		return maker, owner, nil
	}
	asks, err := w.asks(h.Submission)
	if err != nil {
		return maker, owner, err
	}
	same, first := true, true
	for _, o := range slices.Backward(asks) {
		if !o.Create || o.Rev >= h.Rev {
			continue
		}
		if owner = o.Account; !same || w.full() {
			same = false
			continue
		}
		if _, read := w.content[o.ID]; !read && !first {
			if err := w.contents(h.Submission); err != nil {
				return maker, owner, err
			}
		}
		first = false
		before, err := w.whole(o.ID)
		if err != nil {
			return maker, owner, err
		}
		w.read += perLine + changeSize(before)
		if same = len(corrected(before, maker)) == 0; same {
			maker = before
		}
	}
	return maker, owner, nil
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
			var looked, read int
			if can, looked, read, err = w.t.MovedAwayBy(h.Account, w.list, rows, row.Key); err != nil {
				return false, err
			}
			w.looked(looked, read)
		}
		w.near[h.Account] = can
	}
	return can, nil
}

// tooEarly reports whether a device made another change to the row before this one that is not here yet.
// The first change of a branch was made to a version from the server, or to the row as the device had
// made it. ReadyChanges applies the same rule.
func (w *turns) tooEarly(h store.EntityChange) (bool, error) {
	first := max(h.Trunk, 1)
	if h.Branch == "" || h.Base <= first {
		return false, nil
	}
	w.looked(1, 0)
	here, err := w.t.ChangeBefore(h)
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
	v = sides{stored: fields(row.Label, row.Data), seen: map[string]string{}, ours: map[string]string{}, sure: map[string]bool{}, guess: map[string]bool{}, refused: map[string]bool{}, later: map[string]bool{}, aside: map[string]bool{}}
	if !h.Update {
		// Whoever makes a row has seen nothing of it, and all that was changed in it came later.
		if late {
			v.later, err = w.changedByRecords()
		}
		return v, 0, err
	}
	if trunk = h.Trunk; h.Branch == "" {
		trunk = h.Base // forms from before there were branches: the version is one of ours
	}
	switch {
	case trunk > 0:
		had, err := w.version(trunk)
		if err != nil {
			return v, 0, err
		}
		// It is not there if this database was put back from a backup.
		if v.unknown = had.Version == 0; !v.unknown {
			v.seen, v.ours = fields(had.Label, had.Data), fields(had.Label, had.Data)
		}
	case h.Branch != "":
		made, err := w.maker(h.Device)
		if err != nil {
			return v, 0, err
		}
		v.gap = made.ID == ""
		if v.shows(made, false); made.State == store.ChangeDone {
			trunk, v.ours = made.Version, asked(made)
		}
	}
	own, err := w.run(h.Branch)
	if err != nil {
		return v, 0, err
	}
	if h.Rev > 1 {
		line, err := w.line(revision{h.Submission, h.Rev})
		if err != nil {
			return v, 0, err
		}
		var before []store.EntityChange
		for _, o := range own {
			if _, back := slices.BinarySearch(line, o.Rev); back && o.Submission == h.Submission {
				before = append(before, o)
			}
		}
		slices.SortStableFunc(before, func(a, b store.EntityChange) int { return cmp.Compare(a.Rev, b.Rev) })
		w.read += len(before) * perLine
		v.since = firstSaid(h, before)
	}
	next := max(h.Trunk, 1) // the base of the first change that the device made in this run
	for _, o := range own {
		// An edit of a record that has changed the row before does not raise the version, so what another record says
		// of the same version was made after it.
		if o.Base > h.Base || o.Base == h.Base && h.Again && !o.Again && o.Submission != h.Submission {
			if o.State == store.ChangeDone {
				for _, p := range o.Touched {
					v.later[p] = true
				}
			}
			continue
		}
		// The device does not show what an edit does to a row that its record has changed before. And when
		// this change is such an edit, it takes the place of the one in the earlier revision.
		if o.Base == h.Base || o.Again {
			continue
		}
		w.read += perLine + changeSize(o)
		if o.Base > next {
			v.gap, v.sure = true, map[string]bool{}
		}
		next = o.Base + 1
		// The device goes on showing what another revision of the record has said, also when that does not count.
		aside := o.Submission == h.Submission && o.Rev != h.Rev
		if v.shows(o, aside); !aside {
			v.brings(o)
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
