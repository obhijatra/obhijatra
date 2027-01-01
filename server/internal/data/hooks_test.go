// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// hook adds a webhook; form may be empty.
func (w *world) hook(project, form string, events ...string) string {
	w.t.Helper()
	h := store.Hook{ID: id.New(), Project: project, Form: form, Name: "Office", URL: "https://example.org", Events: events, Settings: json.RawMessage(`{}`),
		Headers: []byte("x"), Secrets: []byte("x"), Status: store.HookActive, CreatedAt: 1, UpdatedAt: 1}
	if err := w.s.DB.Write(ctx, func(tx *store.Tx) error { return tx.CreateHook(h) }); err != nil {
		w.t.Fatal(err)
	}
	return h.ID
}

// told lists what a webhook has to say, the oldest first, and checks that it knows how much that is.
func (w *world) told(hook string) string {
	w.t.Helper()
	var out []string
	err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
		ms, err := tx.HookMessages(hook, "", "", 1000)
		if err != nil {
			return err
		}
		for _, m := range ms {
			out = append([]string{fmt.Sprintf("%s %d", strings.TrimPrefix(m.Kind, "record."), m.Rev)}, out...)
		}
		h, err := tx.Hook(hook)
		if err == nil && h.Waiting != int64(len(ms)) {
			err = fmt.Errorf("%d messages wait, it says %d", len(ms), h.Waiting)
		}
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.Join(out, ", ")
}

func TestWhatWebhooksAreTold(t *testing.T) {
	each(t, editable, func(w *world) {
		other := datatest.Form(w.t, w.s, w.project, "other", "")
		all := w.hook(w.project, "", data.HookKinds...)
		this := w.hook(w.project, w.form.ID, data.HookReceived, data.HookDeleted)
		silent := []string{
			w.hook(w.project, other.ID, data.HookKinds...),
			w.hook(testkit.Project(w.t, w.s, "Neighbour"), "", data.HookKinds...),
		}
		ok := func(_ any, err error) {
			w.t.Helper()
			if err != nil {
				w.t.Fatal(err)
			}
		}
		review, edit, remove := w.scope(w.manager, authz.SubmissionReview), w.scope(w.manager, authz.SubmissionEdit), w.scope(w.manager, authz.SubmissionDelete)
		from := data.Origin{}

		one := w.send(w.collector, rec("uuid:1", "", `{"name":"Rina"}`), "accepted")
		want(w.t, "a record", w.told(all), "received 1")
		select {
		case <-w.s.HooksWoken():
		default:
			w.t.Error("the sender was not woken")
		}
		w.send(w.collector, rec("uuid:1", "", `{"name":"Rina"}`), "duplicate")
		ok(nil, w.svc.Comment(ctx, review, one, "Ask again", from))
		want(w.t, "nothing new", w.told(all), "received 1")

		w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"Asha"}`), "accepted")
		ok(w.svc.Correct(ctx, edit, one, data.Correction{XML: datatest.XML(rec("uuid:3", "uuid:2", `{"name":"Mita"}`)), Reason: "A slip"}, from))
		ok(nil, w.svc.Review(ctx, review, one, 3, "approved", "", from))
		w.send(w.collector, rec("uuid:4", "uuid:1", `{"name":"Lina"}`), "accepted conflict")
		want(w.t, "changes, and one that does not count yet", w.told(all), "received 1, changed 2, changed 3, reviewed 3")
		ok(nil, w.svc.Settle(ctx, review, one, 4, 4, from))
		ok(w.svc.Delete(ctx, remove, w.form.ID, []string{one}, from))
		ok(w.svc.Restore(ctx, remove, w.form.ID, []string{one}, from))
		ok(w.svc.ReviewMany(ctx, review, w.form.ID, []string{one}, "approved", "", from))
		ok(w.svc.Delete(ctx, remove, w.form.ID, []string{one}, from))
		ok(w.svc.Purge(ctx, remove, w.form.ID, []string{one}, from))
		// The review goes back to its first state when answers change, and then the bulk review counts.
		want(w.t, "all", w.told(all), "received 1, changed 2, changed 3, reviewed 3, changed 4, deleted 4, restored 4, reviewed 4, deleted 4")
		want(w.t, "only what it asked for", w.told(this), "received 1, deleted 4, deleted 4")
		for _, h := range silent {
			want(w.t, "another form or project", w.told(h), "")
		}
	})
}

func TestWebhooksAndRecordsThatAreHeldBack(t *testing.T) {
	each(t, editable, func(w *world) {
		h := w.hook(w.project, "", data.HookKinds...)
		review, remove := w.scope(w.manager, authz.SubmissionReview), w.scope(w.manager, authz.SubmissionDelete)
		held := func(instance string) string {
			in := w.incoming(w.collector, rec(instance, "", `{}`))
			in.Quarantine = "device_revoked"
			return w.receive(w.collector, in).Submission
		}
		yes, no := held("uuid:1"), held("uuid:2")
		if err := w.svc.Refuse(ctx, review, no, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		if _, err := w.svc.Purge(ctx, remove, w.form.ID, []string{no}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "held back", w.told(h), "")
		if err := w.svc.Accept(ctx, review, yes, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "accepted by a person", w.told(h), "received 1")
	})
}

// A correction can come before its record. Programs hear of the record when it is there, and of each thing once.
func TestWebhooksAndCorrectionsThatCameFirst(t *testing.T) {
	each(t, editable, func(w *world) {
		h := w.hook(w.project, "", data.HookKinds...)
		edit := w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined original_missing")
		want(w.t, "alone", w.told(h), "")
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		want(w.t, "together", w.told(h), "received 1, changed 2")

		// Somebody has accepted the correction as a record of its own: then that one is no longer there.
		edit = w.send(w.collector, rec("uuid:12", "uuid:11", `{"name":"B"}`), "quarantined original_missing")
		if err := w.svc.Accept(ctx, w.scope(w.manager, authz.SubmissionReview), edit, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		two := w.send(w.collector, rec("uuid:11", "", `{"name":"A"}`), "accepted")
		if one == two || edit == two {
			w.t.Fatal("not as planned")
		}
		want(w.t, "a record of its own", w.told(h), "received 1, changed 2, received 1, received 1, changed 2, deleted 1")
		err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
			ms, err := tx.HookMessages(h, "", "", 1)
			if err == nil && (ms[0].Submission != edit || ms[0].Form != w.form.ID) {
				err = fmt.Errorf("the wrong one was deleted: %+v", ms[0])
			}
			if _, _, gone := w.svc.HookRecord(tx, w.project, edit); !errors.Is(gone, store.ErrNotFound) {
				err = errors.Join(err, fmt.Errorf("the correction: %w", gone))
			}
			return err
		})
		if err != nil {
			w.t.Error(err)
		}
	})
}

func TestWebhooksKeepOnlySoManyMessages(t *testing.T) {
	each(t, "", func(w *world) {
		h := w.hook(w.project, "", data.HookKinds...)
		waiting := func(n int) {
			w.t.Helper()
			if err := w.s.DB.Write(ctx, func(tx *store.Tx) error {
				return tx.MustChange(`UPDATE hooks SET waiting = ? WHERE id = ?`, n, h)
			}); err != nil {
				w.t.Fatal(err)
			}
		}
		waiting(data.MaxHookWaiting - 1)
		for i := range 4 {
			w.send(w.collector, rec(fmt.Sprint("uuid:", i), "", `{}`), "accepted")
		}
		err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
			ms, err := tx.HookMessages(h, "", "", 10)
			k, err2 := tx.Hook(h)
			want(w.t, "kept, waiting, missed", say(len(ms), k.Waiting, k.Missed), "1 10000 3")
			return errors.Join(err, err2)
		})
		if err != nil {
			w.t.Error(err)
		}
	})
}

// What a message may hold: nothing of a record of another project, of one that is gone, or of a deleted form.
func TestTheRecordOfAMessage(t *testing.T) {
	each(t, "", func(w *world) {
		h := w.hook(w.project, "", data.HookKinds...)
		own := w.hook(w.project, w.form.ID, data.HookKinds...)
		one, two := w.send(w.collector, rec("uuid:1", "", `{}`), "accepted"), w.send(w.collector, rec("uuid:2", "", `{}`), "accepted")
		look := func(project, id string, want error) {
			w.t.Helper()
			err := w.s.DB.Read(ctx, func(tx *store.Tx) error { _, _, err := w.svc.HookRecord(tx, project, id); return err })
			fails(w.t, id, err, want)
		}
		answer := func(text string) {
			w.t.Helper()
			if err := w.s.DB.Write(ctx, func(tx *store.Tx) error {
				_, err := tx.Exec(`UPDATE hook_messages SET answer = ?`, text)
				return err
			}); err != nil {
				w.t.Fatal(err)
			}
		}
		answers := func() (n int) {
			w.t.Helper()
			if err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
				return tx.Row(`SELECT COUNT(*) FROM hook_messages WHERE answer <> ''`, nil, &n)
			}); err != nil {
				w.t.Fatal(err)
			}
			return n
		}
		look(w.project, one, nil)
		look("another", one, store.ErrNotFound)
		answer("You said: Rina")
		if _, err := w.svc.Delete(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, []string{one}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		look(w.project, one, nil)
		want(w.t, "in the bin", answers(), 4)
		if _, err := w.svc.Purge(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, []string{one}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		look(w.project, one, store.ErrNotFound)
		look(w.project, two, nil)
		want(w.t, "what others answered, once the record is gone", answers(), 2)

		if err := w.s.DB.Write(ctx, func(tx *store.Tx) error { return tx.DeleteForm(w.form.ID, 5) }); err != nil {
			w.t.Fatal(err)
		}
		look(w.project, two, store.ErrNotFound)
		want(w.t, "once the form is gone", answers(), 0)
		want(w.t, "its messages stay", w.told(h), "received 1, received 1, deleted 1")
		err := w.s.DB.Read(ctx, func(tx *store.Tx) error { _, err := tx.Hook(own); return err })
		fails(w.t, "the webhook of the form", err, store.ErrNotFound)
	})
}
