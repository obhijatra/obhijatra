// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"encoding/json"
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// DeviceItem is the pull item "submission" (contracts/osp-v1.md, section 4). When anything in it may have
// changed, store.Tx.RecordChanged has to be called.
type DeviceItem struct {
	// Instance is what their devices know the record by: the one that counts if this person sent it,
	// and otherwise the newest one they sent for it.
	Instance string `json:"instance"`
	Form     string `json:"form"`
	State    string `json:"state"`
	// Note says what to correct while the state is has_issues.
	Note string `json:"note"`
	// Revision is how many revisions the record has here, also those that wait for a person.
	Revision int64 `json:"revision"`
	// MayEdit is false too when someone else has changed the record since: the device does not have
	// what it would be editing.
	MayEdit bool `json:"may_edit"`
	// Lists is ListsWaiting or ListsDone. The caller of ForDevice fills it in.
	Lists string `json:"lists"`
}

// What a DeviceItem says about the changes to shared lists in a record.
const (
	ListsWaiting = "waiting"
	ListsDone    = "done"
)

// ForDevice returns the pull item "submission" for a record of this person: its review state and
// note. ok is false when it is not theirs.
func (s Service) ForDevice(t *store.Tx, who authz.Principal, submission string) (item DeviceItem, ok bool, err error) {
	if who.Account == "" {
		return item, false, nil
	}
	project, err := t.OpenProjectOf(submission)
	if errors.Is(err, store.ErrNotFound) {
		return item, false, nil
	}
	if err != nil {
		return item, false, err
	}
	everything, err := authz.Decide(authz.System, authz.SubmissionRead, project)
	if err != nil {
		return item, false, err
	}
	sub, err := t.Submission(submission, everything)
	if err != nil {
		return item, false, err
	}
	if sub.Account != who.Account || hidden(sub.Submission, sub.DeletedAt != 0) {
		return item, false, nil
	}
	mine, err := t.Revision(sub.ID, sub.Rev)
	if err == nil && mine.Account != who.Account {
		mine, err = t.LatestRevisionBy(sub.ID, who.Account)
	}
	if err != nil {
		return item, false, err
	}
	f, err := t.AnyForm(sub.Form)
	if err != nil {
		return item, false, err
	}
	st, err := formSettings(f)
	if err != nil {
		return item, false, err
	}
	next, err := t.NextRevision(sub.ID)
	if err != nil {
		return item, false, err
	}
	item = DeviceItem{Instance: mine.Instance, Form: sub.Form, State: sub.Review, Revision: next - 1}
	open := !f.Deleted && (f.Status == "open" || f.Status == "closing")
	item.MayEdit = open && sub.DeletedAt == 0 && mine.Instance == sub.CurrentInstance && (st.AllowEditSent || sub.Review == reviewHasIssues)
	if sub.Review == reviewHasIssues {
		if item.Note, err = lastNote(t, sub.ID); err != nil {
			return item, false, err
		}
	}
	return item, true, nil
}

func lastNote(t *store.Tx, submission string) (string, error) {
	es, err := t.SubmissionEvents(submission, eventReviewed, 1)
	if err != nil || len(es) == 0 {
		return "", err
	}
	var d struct{ Note string }
	err = json.Unmarshal(es[0].Data, &d)
	return d.Note, err
}

// hidden reports whether devices no longer hear about a record. One that was refused stays known, so
// that the person learns it was refused.
func hidden(sub store.Submission, deleted bool) bool {
	return deleted && sub.Review != reviewRejected
}

// tellGone makes the devices of a record's owner forget it.
func (s Service) tellGone(t *store.Tx, sub store.Submission) error {
	if sub.Account == "" {
		return nil
	}
	return t.Removed("submission", sub.ID, "", sub.Account)
}
