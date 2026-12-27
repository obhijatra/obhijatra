// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"cmp"
	"maps"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// RecordKept is a value that an edit of a record corrects in a row which the record had changed before. The row
// may have moved on since, so the list keeps what it has; whoever reviews the edit can correct it there. It is the
// same with a value in the revision that counts, where the list has the one of a revision that does not.
type RecordKept struct {
	Revision int64 `json:"-"`
	// List is the ID of the list and Name its name. Label is what the record called the row, empty if it did
	// not say: whoever may read the record may not always read the list.
	List  string `json:"list"`
	Name  string `json:"name"`
	Row   string `json:"row"`
	Label string `json:"label"`
	// Property is "label" for the label. From is what the revision before had said, or the one that does not
	// count, and To what this one says.
	Property string `json:"property"`
	From     string `json:"from"`
	To       string `json:"to"`
}

const (
	mostKept  = 2000 // changes that are looked at
	shownKept = 300
)

// PassedOver lists what a record says and lists have not taken over. For revision rev, which counts, these are the
// differences from what lists have of a revision that does not lead to it, whoever let that count before. And for
// each revision they are what it would have changed in rows that the record had changed before.
func (s Service) PassedOver(t *store.Tx, submission string, rev int64) ([]RecordKept, error) {
	out, compared, err := keptOfLost(t, submission, rev)
	if err != nil {
		return nil, err
	}
	changes, err := t.ChangesPassed(submission, mostKept)
	if err != nil {
		return nil, err
	}
	w := s.turns(t)
	for _, c := range changes {
		if len(c.Touched) == 0 || c.Rev == rev && compared[store.ChangedRow{List: c.List, Row: c.Row}] {
			continue
		}
		if err := w.turnTo(store.List{ID: c.List}, c.Row); err != nil {
			return nil, err
		}
		before, err := w.earlier(c.EntityChange)
		if err != nil {
			return nil, err
		}
		from, to := asked(before), asked(c.EntityChange)
		for _, p := range c.Touched {
			if len(out) >= shownKept {
				return out, nil
			}
			out = append(out, RecordKept{c.Rev, c.List, c.ListName, c.Row, cmp.Or(before.Label, c.Label), p, from[p], to[p]})
		}
	}
	return out, nil
}

// keptOfLost compares revision rev of a record with what lists have of those that it does not go back to. compared
// has the rows for which there is something of these.
func keptOfLost(t *store.Tx, submission string, rev int64) (out []RecordKept, compared map[store.ChangedRow]bool, err error) {
	all, err := t.RevisionOrigins(submission)
	if err != nil {
		return nil, nil, err
	}
	line := lineOf(all, rev)
	var lost []int64
	for _, r := range all {
		if _, back := slices.BinarySearch(line, r.Rev); !back && r.Rev != rev {
			lost = append(lost, r.Rev)
		}
	}
	if len(lost) == 0 {
		return nil, nil, nil
	}
	changes, err := t.ChangesOfLost(submission, rev, lost, mostKept)
	whole := len(changes) < mostKept
	compared = map[store.ChangedRow]bool{}
	for len(changes) > 0 && len(out) < shownKept {
		row := store.ChangedRow{List: changes[0].List, Row: changes[0].Row}
		n := slices.IndexFunc(changes, func(c store.ChangeInList) bool { return c.List != row.List || c.Row != row.Row })
		if n < 0 {
			if !whole {
				break // the rest of this row was not read
			}
			n = len(changes)
		}
		compared[row] = true
		out = append(out, keptInRow(changes[:n], rev)...)
		changes = changes[n:]
	}
	return out, compared, err
}

// keptInRow does so for one row. The changes are those that ChangesOfLost finds there.
func keptInRow(changes []store.ChangeInList, rev int64) (out []RecordKept) {
	has, says := map[string]string{}, map[string]string{}
	names := false
	for _, c := range changes {
		wants := asked(c.EntityChange)
		if c.Rev == rev {
			if c.State == store.ChangeWaiting {
				return nil // it may still be carried out
			}
			names = true
			maps.Copy(says, wants)
		}
		if c.State != store.ChangeDone {
			continue
		}
		for p, v := range wants {
			if _, known := has[p]; !known || slices.Contains(c.Touched, p) {
				has[p] = v
			}
		}
	}
	label := cmp.Or(has[labelField], says[labelField])
	if _, called := says[labelField]; names && !called {
		delete(has, labelField) // it leaves the label as it is
	}
	for _, p := range differing(has, says) {
		out = append(out, RecordKept{rev, changes[0].List, changes[0].ListName, changes[0].Row, label, p, has[p], says[p]})
	}
	return out
}

// corrected names the properties, and "label", for which a revision of a record asks for another value than
// the one before.
func corrected(before, after store.EntityChange) []string {
	from, to := asked(before), asked(after)
	if after.Label == "" {
		delete(from, labelField) // it leaves the label as it is
	}
	return differing(from, to)
}

func differing(from, to map[string]string) []string {
	all := maps.Clone(from)
	maps.Copy(all, to)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(all)), func(p string) bool { return from[p] == to[p] })
}
