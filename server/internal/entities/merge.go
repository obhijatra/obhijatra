// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"maps"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// sides are the views of a row that decide what becomes of a change made offline. Each maps
// properties, and "label", to values; a missing value is an empty one.
type sides struct {
	// asked is what the change wants.
	asked map[string]string
	// seen is what the device showed when the change was made: a version from this server with its own
	// changes on top, whatever became of them.
	seen map[string]string
	// ours is what the row would be if nobody else had changed it since: the same version, with those of
	// the device's own changes on top that were carried out.
	ours map[string]string
	// unknown means that this server does not have the version that the device had. Then seen and ours
	// hold only what came from the device's own changes.
	unknown bool
	// gap means that changes which the device made before this one have not arrived, and a person carried
	// out a later one all the same. Then seen is only a guess, but for the properties in sure: the device
	// changed them after the gap.
	gap  bool
	sure map[string]bool
	// guess are the properties for which seen is what an edit says whose record is not here. The device goes on
	// showing what the record says. If a person has refused the edit, the row never got that value, and the
	// property is in refused instead.
	guess, refused map[string]bool
	// since is the base version with which the device first said what this change wants, where that was in a revision of
	// the same record to which this one goes back. What came after that is newer, although this change was made later.
	since map[string]moment
	// aside are the properties that the device showed only as another revision of the same record had them, which does
	// not count. The row never got that value, so a change that wants it has to bring it.
	aside map[string]bool
	// stored is the row as it is now.
	stored map[string]string
	// later are the properties that the same device changed after this change, if that was carried out
	// already.
	later map[string]bool
}

// moment is a base version with which the device said something. again says that this did not raise the version, so what
// another record says of the same version came after it. Otherwise nobody knows which of the two came first.
type moment struct {
	base  int64
	again bool
}

// shows puts a change of the device on top of what it showed. aside says that it is another revision of the same record.
func (s *sides) shows(h store.EntityChange, aside bool) {
	for p, v := range asked(h) {
		if first, said := s.since[p]; said && h.Base >= first.base {
			continue
		}
		if v != s.seen[p] {
			s.aside[p] = aside
		}
		s.seen[p], s.sure[p] = v, true
		s.guess[p] = h.Alone && h.State != store.ChangeDropped
		s.refused[p] = h.Alone && h.State == store.ChangeDropped
	}
}

// brings puts what a change of the device has changed in the row on top of what the row would be.
func (s *sides) brings(h store.EntityChange) {
	if h.State != store.ChangeDone {
		return
	}
	for _, p := range h.Touched {
		if first, said := s.since[p]; said && h.Base >= first.base {
			s.later[p] = s.later[p] || h.Base > first.base || first.again
			continue
		}
		s.ours[p] = asked(h)[p]
	}
}

// firstSaid finds out for what a change wants with which base version the device began to say so in the record. before is
// what the revisions to which it goes back wanted of the row, the oldest first. A revision can name the row more than
// once; it says what all of that says together.
func firstSaid(h store.EntityChange, before []store.EntityChange) map[string]moment {
	since, wants := map[string]moment{}, asked(h)
	for len(before) > 0 {
		rev, named, same := before[0].Rev, map[string]bool{}, map[string]moment{}
		for ; len(before) > 0 && before[0].Rev == rev; before = before[1:] {
			o := before[0]
			for p, want := range wants {
				value, names := o.Data[p] // in one spelling already, and there can be many
				if p == labelField {
					value, names = o.Label, o.Label != ""
				}
				if !names {
					continue
				}
				if named[p] = true; value != want {
					continue
				}
				if _, twice := same[p]; !twice {
					same[p] = moment{o.Base, o.Again}
				}
			}
		}
		for p := range named {
			first, still := same[p]
			if _, said := since[p]; !still {
				delete(since, p)
			} else if !said {
				since[p] = first
			}
		}
	}
	return since
}

// merge works out, property by property, which values change. A property counts as changed by the
// device only if it differs from what the device showed: forms often send back values nobody
// touched. When somebody else changed it too, that is a clash; keepStored says whose value counts then. It is
// none if the row has what the device showed, whoever brought that: nothing gets lost.
// What a device showed is not always known; then every property counts as touched, and whatever is in the
// row already as somebody else's. A property that may have changed in a gap counts as touched too, so that what
// fills the gap later does not undo it; if the change brings the value that the row had before the gap, the
// row stays as others have left it. The same holds where a person has refused an edit and its record is not here.
// Where such an edit counts, any other value than that of the edit is a clash: the device may have sent back what
// it showed.
func merge(s sides, keepStored bool) (values map[string]string, touched []string, clashes []store.Clash) {
	values = map[string]string{}
	for _, p := range slices.Sorted(maps.Keys(s.asked)) {
		want, now := s.asked[p], s.stored[p]
		gap := s.gap && !s.sure[p] || s.refused[p]
		if before, known := s.seen[p]; !gap && !s.aside[p] && want == before && (known || !s.unknown) {
			continue
		}
		touched = append(touched, p)
		if s.later[p] || want == now || gap && !s.unknown && want == s.ours[p] {
			continue
		}
		if s.guess[p] || now != s.ours[p] && (gap || now != s.seen[p]) {
			clashes = append(clashes, store.Clash{Property: p, Stored: now, Arrived: want})
			if keepStored {
				continue
			}
		}
		values[p] = want
	}
	return values, touched, clashes
}
