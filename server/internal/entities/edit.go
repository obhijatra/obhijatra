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
// may have moved on since, so the list keeps what it has; whoever reviews the edit can correct it there.
type RecordKept struct {
	Revision int64 `json:"-"`
	// List is the ID of the list and Name its name. Label is what the record called the row, empty if it did
	// not say: whoever may read the record may not always read the list.
	List  string `json:"list"`
	Name  string `json:"name"`
	Row   string `json:"row"`
	Label string `json:"label"`
	// Property is "label" for the label. From is what the revision before had said, and To what this one says.
	Property string `json:"property"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// PassedOver lists what edits of a record would have changed in rows that the record had changed before,
// in the order of the revisions.
func (s Service) PassedOver(t *store.Tx, submission string) ([]RecordKept, error) {
	const most, shown = 2000, 300
	changes, err := t.ChangesPassed(submission, most)
	if err != nil {
		return nil, err
	}
	var out []RecordKept
	w := s.turns(t)
	for _, c := range changes {
		if len(c.Touched) == 0 {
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
			if len(out) == shown {
				return out, nil
			}
			out = append(out, RecordKept{c.Rev, c.List, c.ListName, c.Row, cmp.Or(before.Label, c.Label), p, from[p], to[p]})
		}
	}
	return out, nil
}

// corrected names the properties, and "label", for which a revision of a record asks for another value than
// the one before.
func corrected(before, after store.EntityChange) []string {
	from, to := asked(before), asked(after)
	if after.Label == "" {
		delete(from, labelField) // it leaves the label as it is
	}
	all := maps.Clone(from)
	maps.Copy(all, to)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(all)), func(p string) bool { return from[p] == to[p] })
}
