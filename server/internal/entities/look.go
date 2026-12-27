// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Everybody else waits while the changes of a record are carried out. So whatever is looked at to judge them is
// read once for each row, and all of it is counted here, however small it is.

// maxBytes is how many bytes of rows one record may write, and how many may be read to judge its changes. The
// history keeps the whole row with every change, so without a limit a small record that names a large row many
// times would fill the disk. Small things take their time too, so each counts as some bytes more than it has:
// about as many as could be read or written in the time that it takes.
const (
	maxBytes = 64 << 20

	perQuestion = 1 << 10 // to ask the database for something
	perLine     = 128     // each line of a table that is looked at then, or that is gone through once more
	perNote     = 1 << 10 // to note what became of a change
	perSave     = 6 << 10 // to write a row and its history
	perChange   = 8 << 10 // to carry out a change of ordinary size, all in all
	perRun      = 4 << 20 // to read what a device has done to a row before, where that is much
)

func (w *turns) full() bool { return w.written > maxBytes || w.read > maxBytes }

// room says whether changes that have waited can have their turn now. They leave free what the changes of the
// record itself need that are still to come.
func (w *turns) room() bool { return max(w.written, w.read)+w.ahead+perRun <= maxBytes }

// looked counts a question to the database, with how many lines it had to look at and what they hold.
func (w *turns) looked(lines, bytes int) { w.read += perQuestion + lines*perLine + bytes }

func changeSize(h store.EntityChange) int { return rowSize(h.Label, h.Data) }

// known is what has been read about the row that the changes are for. What is done to the row meanwhile is
// added by save and remember.
type known struct {
	list  store.List
	rowID string
	// stored is the row as it is, without a key if there is none.
	stored *store.Entity
	// versions are those of its history that devices had, by their number.
	versions map[int64]store.EntityVersion
	// asked is what records have asked for in the row, by record; makes are the changes with which devices
	// made it themselves. Both are without what the changes want: that is in content, by ID.
	asked     map[string][]store.EntityChange
	makes     []store.EntityChange
	makesRead bool
	content   map[string]store.EntityChange
	// runs are the changes that devices made to the row and still show, by branch.
	runs map[string][]store.EntityChange
	// touched are the properties that changes from records have changed.
	touched map[string]bool
	// byUpdate says whether the row began with a change to it; see store.Tx.MadeByUpdate.
	byUpdate *bool
	// near says of accounts whether their devices can have the row as it is; see mayChange.
	near map[string]bool
}

func about(l store.List, row string) known {
	return known{list: l, rowID: row, versions: map[int64]store.EntityVersion{}, asked: map[string][]store.EntityChange{},
		content: map[string]store.EntityChange{}, runs: map[string][]store.EntityChange{}, near: map[string]bool{}}
}

// remember brings what was read about the row up to date with what became of a change.
func (w *turns) remember(h store.EntityChange) {
	if h.List != w.list.ID || h.Row != w.rowID {
		return
	}
	if all, read := w.asked[h.Submission]; read {
		w.asked[h.Submission] = with(all, h, func(c store.EntityChange) int64 { return c.Rev })
	}
	if w.makesRead && h.Create && h.Base == 0 {
		w.makes = with(w.makes, h, func(store.EntityChange) int64 { return 0 })
	}
	if _, read := w.content[h.ID]; read {
		w.content[h.ID] = h
	}
	if run, read := w.runs[h.Branch]; read {
		w.runs[h.Branch] = slices.DeleteFunc(with(run, h, func(c store.EntityChange) int64 { return c.Base }), ofEdit)
	}
	if w.touched != nil && h.State == store.ChangeDone {
		for _, p := range h.Touched {
			w.touched[p] = true
		}
	}
}

// with puts a change into others, which are in the order of a number and then of their IDs, in place of what
// they had of it.
func with(all []store.EntityChange, h store.EntityChange, number func(store.EntityChange) int64) []store.EntityChange {
	i, there := slices.BinarySearchFunc(all, h, func(a, b store.EntityChange) int {
		return cmp.Or(cmp.Compare(number(a), number(b)), strings.Compare(a.ID, b.ID))
	})
	if there {
		all[i] = h
		return all
	}
	return slices.Insert(all, i, h)
}

// ofEdit finds changes that an edit asked for in a row which its record had changed before, and that the row
// therefore never got. A device does not show them. One that was passed over because an edit had changed the
// row already is not among them: that one the device does show.
func ofEdit(h store.EntityChange) bool { return h.State == store.ChangePassed && h.Again }

// entity returns the row as it is stored, also a deleted one.
func (w *turns) entity() (e store.Entity, here bool, err error) {
	if w.stored == nil {
		e, err := w.t.EntityByID(w.list.ID, w.rowID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return store.Entity{}, false, err
		}
		w.looked(1, rowSize(e.Label, e.Data))
		w.stored = &e
	}
	e = *w.stored
	e.Data = maps.Clone(e.Data)
	return e, e.Key != "", nil
}

// save writes the row as a change has left it.
func (w *turns) save(row store.Entity, why store.EntityVersion) (int64, error) {
	floor, err := w.floor()
	if err != nil {
		return 0, err
	}
	write := w.next(floor, row, why)
	if write.Was == 0 {
		write.Row.Key, write.Row.List = id.New(), w.list.ID
	}
	if err := w.t.SaveEntity(w.list, write); err != nil {
		return 0, err
	}
	w.written += perSave + rowSize(row.Label, row.Data)
	w.stored, w.saved[write.Row.Key] = &write.Row, true
	return write.Row.Version, nil
}

// version returns a version of the row, or one without a number if this database does not have it.
func (w *turns) version(n int64) (store.EntityVersion, error) {
	if v, read := w.versions[n]; read {
		return v, nil
	}
	v, err := w.t.EntityVersion(w.stored.Key, n)
	w.looked(1, rowSize(v.Label, v.Data))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return v, nil
	case err != nil:
		return v, err
	}
	w.versions[n] = v
	return v, nil
}

// asks lists what a record has asked for in the row, in the order in which it did.
func (w *turns) asks(submission string) ([]store.EntityChange, error) {
	all, read := w.asked[submission]
	if !read {
		var err error
		if all, err = w.t.ChangesAsked(submission, w.list.ID, w.rowID); err != nil {
			return nil, err
		}
		w.looked(len(all), 0)
		w.asked[submission] = all
	}
	return all, nil
}

// whole returns a change with what it wants.
func (w *turns) whole(change string) (store.EntityChange, error) {
	h, read := w.content[change]
	if !read {
		var err error
		if h, err = w.t.EntityChange(change); err != nil {
			return h, err
		}
		w.looked(1, changeSize(h))
		w.content[change] = h
	}
	return h, nil
}

var errFull = errors.New("the limits are reached")

// contents reads at once what whole would read one by one: all that a record has asked for in the row, as far as
// the limits let it.
func (w *turns) contents(submission string) error {
	lines, bytes := 0, 0
	err := w.t.EachChangeAsked(submission, w.list.ID, w.rowID, func(h store.EntityChange) error {
		w.content[h.ID] = h
		if lines, bytes = lines+1, bytes+changeSize(h); w.read+lines*perLine+bytes > maxBytes {
			return errFull
		}
		return nil
	})
	if w.looked(lines, bytes); errors.Is(err, errFull) {
		return nil
	}
	return err
}

// revision is one revision of a record.
type revision struct {
	submission string
	rev        int64
}

// line lists the revisions that one goes back to, the oldest first: that from which the one was made from which
// it was made, and so on. Where that is not known, each was made from the one before.
func (w *turns) line(r revision) ([]int64, error) {
	line, read := w.lines[r]
	if read {
		return line, nil
	}
	all, err := w.t.RevisionOrigins(r.submission)
	if err != nil {
		return nil, err
	}
	w.looked(len(all), 0)
	w.lines[r] = lineOf(all, r.rev)
	return w.lines[r], nil
}

func lineOf(all []store.RevisionOrigin, rev int64) (line []int64) {
	made := map[int64]store.RevisionOrigin{}
	called := map[string]int64{}
	for _, r := range all {
		made[r.Rev] = r
		if _, twice := called[r.Instance]; !twice {
			called[r.Instance] = r.Rev
		}
	}
	if _, known := made[rev]; !known {
		for r := range rev - 1 {
			line = append(line, r+1)
		}
		return line
	}
	for {
		from, here := called[made[rev].Replaces]
		if !here || from >= rev {
			slices.Reverse(line)
			return line
		}
		line, rev = append(line, from), from
	}
}

// again finds out what EntityChange.Again says of a change that has just come.
func (w *turns) again(h store.EntityChange) (bool, error) {
	if h.Rev <= 1 {
		return false, nil
	}
	asks, err := w.asks(h.Submission)
	if err != nil {
		return false, err
	}
	line, err := w.line(revision{h.Submission, h.Rev})
	return slices.ContainsFunc(asks, func(o store.EntityChange) bool {
		_, back := slices.BinarySearch(line, o.Rev)
		return o.Rev < h.Rev && (back || h.Device != "" && o.Device == h.Device)
	}), err
}

// earlier returns what the record of a change had asked for in the row before: in the revision that this one
// was made from, or else in the newest before that. Revisions that do not count are left out.
func (w *turns) earlier(h store.EntityChange) (store.EntityChange, error) {
	asks, err := w.asks(h.Submission)
	if err != nil {
		return store.EntityChange{}, err
	}
	from := h.Rev - 1
	if line, err := w.line(revision{h.Submission, h.Rev}); err != nil {
		return store.EntityChange{}, err
	} else if len(line) > 0 {
		from = line[len(line)-1]
	}
	for _, o := range slices.Backward(asks) {
		if o.Rev <= from && counts(o) {
			return w.whole(o.ID)
		}
	}
	return store.EntityChange{}, nil
}

// counts leaves out what waits for a decision about its revision, and what the revision that was chosen has
// replaced.
func counts(h store.EntityChange) bool { return h.Reason != forRecord && h.Reason != isReplaced }

// maker returns the change with which a device made the row itself, as the device shows it, or an empty one.
// When several records make the same row, it is the one from that device, or else the one that was carried out.
func (w *turns) maker(device string) (best store.EntityChange, err error) {
	makes, err := w.makers()
	if err != nil {
		return best, err
	}
	no := func(b bool) int {
		if b {
			return 0
		}
		return 1
	}
	better := func(a, b store.EntityChange) int {
		return cmp.Or(no(device != "" && a.Device == device)-no(device != "" && b.Device == device), no(!a.Again)-no(!b.Again), no(a.State == store.ChangeDone)-no(b.State == store.ChangeDone))
	}
	for _, h := range makes {
		if !ofEdit(h) && (best.ID == "" || better(h, best) < 0) {
			best = h
		}
	}
	if best.ID == "" {
		return best, nil
	}
	return w.whole(best.ID)
}

func (w *turns) makers() ([]store.EntityChange, error) {
	if !w.makesRead {
		var err error
		if w.makes, err = w.t.ChangesThatMake(w.list.ID, w.rowID); err != nil {
			return nil, err
		}
		w.makesRead = true
		w.looked(len(w.makes), 0)
	}
	return w.makes, nil
}

// madeByPerson reports whether the row is there only because a person carried out a change to it, while the
// record that makes it had not arrived. It may still come.
func (w *turns) madeByPerson() (bool, error) {
	makes, err := w.makers()
	if err != nil || slices.ContainsFunc(makes, func(h store.EntityChange) bool { return h.State == store.ChangeDone }) {
		return false, err
	}
	if w.byUpdate == nil {
		yes, err := w.t.MadeByUpdate(*w.stored)
		if err != nil {
			return false, err
		}
		w.looked(1, 0)
		w.byUpdate = &yes
	}
	return *w.byUpdate, nil
}

// changedByRecords names the properties that changes from records have changed in the row.
func (w *turns) changedByRecords() (map[string]bool, error) {
	if w.touched == nil {
		all, err := w.t.DoneChanged(w.list.ID, w.rowID)
		if err != nil {
			return nil, err
		}
		w.looked(len(all), 0)
		w.touched = map[string]bool{}
		for _, p := range slices.Concat(all...) {
			w.touched[p] = true
		}
	}
	return w.touched, nil
}

// run lists the changes that a device made to the row on top of one version and still shows, in the order in
// which it made them.
func (w *turns) run(branch string) ([]store.EntityChange, error) {
	run, read := w.runs[branch]
	if read || branch == "" {
		return run, nil
	}
	run, err := w.t.BranchChanges(w.list.ID, w.rowID, branch)
	if err != nil {
		return nil, err
	}
	bytes := 0
	for _, h := range run {
		bytes += changeSize(h)
	}
	w.looked(len(run), bytes)
	w.runs[branch] = slices.DeleteFunc(run, ofEdit)
	return w.runs[branch], nil
}
