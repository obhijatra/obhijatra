// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// What a webhook can tell another program about a record (contracts/webhooks-v1.md, section 1).
const (
	HookReceived = "record.received"
	HookChanged  = "record.changed"
	HookReviewed = "record.reviewed"
	HookDeleted  = "record.deleted"
	HookRestored = "record.restored"
)

// HookKinds are all of them.
var HookKinds = []string{HookReceived, HookChanged, HookReviewed, HookDeleted, HookRestored}

// MaxHookWaiting is how many messages of one webhook are kept until the other side takes them.
const MaxHookWaiting = 10_000

// told says what an entry in the history of a record means to other programs. The rest does not change what they
// see of it: a comment, a correction that does not count yet, or a record that was held back and refused.
var told = map[string]string{
	eventReceived:  HookReceived,
	eventAccepted:  HookReceived,
	eventEdited:    HookChanged,
	eventCorrected: HookChanged,
	eventSettled:   HookChanged,
	eventReviewed:  HookReviewed,
	eventDeleted:   HookDeleted,
	eventRestored:  HookRestored,
}

// tell leaves a message for each webhook that wants to hear of this, in the transaction in which it happened: so
// there is no message about something that was not saved, and none is lost when the server stops. Nobody is told
// of a record that is held back. rev is the revision that it is about, 0 for the present one.
func (s Service) tell(t *store.Tx, submission, what string, rev, now int64) error {
	if what == "" {
		return nil
	}
	hooks, err := t.HooksAbout(submission)
	if err != nil {
		return err
	}
	queued := false
	for _, h := range hooks {
		if !slices.Contains(h.Events, what) {
			continue
		}
		if h.Waiting >= MaxHookWaiting {
			err = t.HookMissed(h.Hook)
		} else {
			queued = true
			if rev == 0 {
				rev = h.Rev
			}
			err = t.AddHookMessage(store.HookMessage{ID: id.New(), Hook: h.Hook, Kind: what, Submission: submission, Form: h.Form, Rev: rev, State: store.MessageWaiting, RunAt: now, CreatedAt: now})
		}
		if err != nil {
			return err
		}
	}
	if queued {
		t.After(func(context.Context) { s.Site.WakeHooks() })
	}
	return nil
}

// HookRecord returns a record for a message about it, or ErrNotFound if nobody can see it on the website any more.
func (s Service) HookRecord(t *store.Tx, project, submission string) (store.SubmissionRow, store.Form, error) {
	row, err := anyRecord(t, submission, project)
	if err != nil {
		return row, store.Form{}, err
	}
	f, err := t.SubmissionForm(row.Form) // not a deleted one
	return row, f, err
}

// Only returns answers without the questions that were not chosen. A group or a repeat stands for all that is in it.
func (sh *Shape) Only(version string, answers json.RawMessage, chosen []string) (json.RawMessage, error) {
	m, err := Decode(answers)
	if err != nil {
		return nil, err
	}
	sh.keep(version, "", m, chosen)
	return json.RawMessage(store.JSON(m)), nil
}

func (sh *Shape) keep(version, at string, m map[string]any, chosen []string) {
	for k, v := range m {
		path := k
		if at != "" {
			path = at + "/" + k
		}
		f, known := sh.FieldIn(version, path)
		if known && slices.ContainsFunc(chosen, func(p string) bool { return f.Path == p || strings.HasPrefix(f.Path, p+"/") }) {
			continue
		}
		if !known || f.Kind == xform.KindValue || !slices.ContainsFunc(chosen, func(p string) bool { return strings.HasPrefix(p, path+"/") }) {
			delete(m, k)
			continue
		}
		if f.Kind == xform.KindRepeat {
			for _, i := range Instances(v) {
				sh.keep(version, path, i, chosen)
			}
			continue
		}
		if below, ok := v.(map[string]any); ok {
			sh.keep(version, path, below, chosen)
		}
	}
}
