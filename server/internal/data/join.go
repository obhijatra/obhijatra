// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// An edit can arrive before the record it changes: the first one may still be waiting for a good
// connection to send its videos. Until then the edit is a record of its own, held back as
// "original_missing". When the original comes, both become one.

const sourceDevice = "device"

// ownReasons are those that this package finds itself. It looks at them again after a join.
var ownReasons = []string{ReasonConflict, ReasonMismatch, ReasonUnreadable, ReasonNotAllowed, ReasonInBin, ReasonNoOriginal, ReasonNoFile, ReasonSameInstance}

// join takes in the edits that were waiting for a record. into is the record that instance was just
// stored in.
func (s Service) join(t *store.Tx, form store.Form, instance, into string) error {
	waiting, err := t.WaitingEdits(form.ID, instance)
	if err != nil {
		return err
	}
	for _, id := range waiting {
		if id == into {
			continue // two records that name each other
		}
		if err := s.joinOne(t, form, id); err != nil {
			return err
		}
	}
	return nil
}

// joinOne receives the revisions of a waiting record again, one after the other, as if they came only
// now. Whatever was found out about them when they came still holds.
func (s Service) joinOne(t *store.Tx, form store.Form, id string) error {
	if err := t.LockSubmissions([]string{id}); err != nil {
		return err
	}
	sub, err := anyRecord(t, id, form.Project)
	if err != nil {
		return err
	}
	edits, err := s.storedEdits(t, form, sub)
	if err != nil {
		return err
	}
	if err := errors.Join(t.EmptySubmission(id), t.RemoveChanges(id)); err != nil {
		return err
	}
	into := ""
	for _, in := range edits {
		who, err := sender(t, in, s.Site.Clock.Ms())
		if err != nil {
			return err
		}
		out, err := s.Receive(t, who, in)
		if err != nil {
			return err
		}
		if into = out.Submission; into == "" {
			return fmt.Errorf("edit %s was %s when it joined its record: %s", in.Instance, out.Status, out.Reason)
		}
	}
	if err := t.DissolveSubmission(id, into); err != nil {
		return err
	}
	if err := s.tellGone(t, sub.Submission); err != nil {
		return err
	}
	return audit.Append(t, s.Site.Clock.Ms(), authz.System, audit.Event{Action: "submission.joined", ObjectKind: "submission", ObjectID: id, Project: sub.Project,
		Details: map[string]any{"form": sub.Form, "into": into}})
}

// storedEdits reads all revisions of a record in the form in which they came, oldest first.
func (s Service) storedEdits(t *store.Tx, form store.Form, sub store.SubmissionRow) ([]Incoming, error) {
	rs, err := t.Revisions(sub.ID, 1<<30)
	if err != nil {
		return nil, err
	}
	reasons, err := s.reasons(t, sub.ID)
	if err != nil {
		return nil, err
	}
	var out []Incoming
	for _, r := range slices.Backward(rs) {
		in := Incoming{Form: form, Version: store.FormVersion{ID: r.Version}, Instance: r.Instance, Replaces: r.Replaces, Source: r.Source,
			Account: r.Account, Device: r.Device, Package: r.Package, Quarantine: reasons[r.Rev], CompletedAt: sub.CompletedAt, note: r.Note, stored: true}
		content, err := t.RevisionContent(sub.ID, r.Rev)
		if err != nil {
			return nil, err
		}
		if sub.Mode == modeE2EE {
			in.Content = content
		} else {
			in.XML = content
			if in.Schema, err = s.schema(t, form.ID, r.Version); err != nil {
				return nil, err
			}
			in.Record, err = s.read(in.Schema, content)
			if err != nil || in.Record.Instance != r.Instance || in.Record.Replaces != r.Replaces {
				// It was held back for this. What its manifest said is all there is to say about it.
				in.Record = &xform.Record{Instance: r.Instance, Replaces: r.Replaces, Data: map[string]any{}}
			}
		}
		files, err := t.SubmissionFiles(sub.ID, r.Rev)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			in.Files = append(in.Files, File(f))
		}
		wanted, err := t.WantedFiles(sub.ID, r.Rev)
		if err != nil {
			return nil, err
		}
		for _, f := range wanted {
			in.Earlier = append(in.Earlier, EarlierFile{File: File(f.SubmissionFile), From: f.From})
		}
		out = append(out, in)
	}
	return out, nil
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
		if out[d.Rev] = d.Reason; e.Kind == eventCorrected || slices.Contains(ownReasons, d.Reason) {
			out[d.Rev] = ""
		}
	}
	return out, nil
}

// sender is the person who sent a stored revision, with the rights they have now.
func sender(t *store.Tx, in Incoming, now int64) (authz.Principal, error) {
	a, err := t.Account(in.Account)
	if err != nil {
		return authz.Principal{}, err
	}
	who, err := t.Principal(a, now)
	if in.Source == sourceDevice {
		who.Kind, who.Device = "device", in.Device
	}
	return who, err
}
