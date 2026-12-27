// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// sendSealed sends a record that only the organisation's own key can open.
func (w *world) sendSealed(who authz.Principal, instance, replaces, content, want string, files ...data.File) string {
	w.t.Helper()
	in := w.incoming(who, rec(instance, replaces, `{}`), files...)
	in.XML, in.Record, in.Schema, in.Content = nil, nil, nil, []byte(content)
	out := w.receive(who, in)
	if got := strings.TrimSpace(out.Status + " " + out.Reason); got != want {
		w.t.Fatalf("%s: %q, want %q", instance, got, want)
	}
	return out.Submission
}

// original says what the server hands out for a revision; 0 is the present one.
func (w *world) original(id string, rev int64) string {
	w.t.Helper()
	b, sealed, err := w.svc.Original(ctx, w.scope(w.manager, authz.SubmissionRead), id, rev)
	if err != nil {
		w.t.Fatal(err)
	}
	if sealed {
		return "sealed " + string(b)
	}
	r, err := w.svc.Read(w.schema, b)
	if err != nil {
		w.t.Fatal(err)
	}
	return "readable " + r.Instance
}

// shown is a record as lists show it.
func (w *world) shown(id string) string {
	w.t.Helper()
	r := w.get(id)
	// PostgreSQL writes JSON with spaces.
	return say(r.Mode, r.Title, strings.ReplaceAll(string(r.Data), ": ", ":"), r.FilesMissing)
}

// TestEncryptedEditOfReadableRecord: a form can change to end-to-end encryption while its records are
// being corrected. Whether a record can be read is a matter of the revision that counts.
func TestEncryptedEditOfReadableRecord(t *testing.T) {
	each(t, editable, func(w *world) {
		review := w.scope(w.manager, authz.SubmissionReview)
		photo := w.file("a.jpg", "photo")
		first := rec("uuid:1", "", `{"name":"Rina"}`)
		first.Files = []string{photo.Name, "b.jpg"}
		one := w.sendFrom("openrosa", w.collector, first, "accepted", photo)
		want(w.t, "before", w.shown(one), `sealed Visit uuid:1 {"name":"Rina"} 1`)

		w.sendSealed(w.collector, "uuid:2", "uuid:1", "secret", "accepted")
		want(w.t, "after the encrypted edit", w.shown(one), "e2ee   0")
		want(w.t, "what is handed out", w.original(one, 0), "sealed secret")
		want(w.t, "the first is still readable", w.original(one, 1), "readable uuid:1")
		_, err := w.svc.Correct(ctx, w.scope(w.manager, authz.SubmissionEdit), one, data.Correction{XML: []byte("{}"), Reason: "x"}, data.Origin{})
		fails(w.t, "a correction on the website", err, data.ErrSealed)

		// Somebody corrected the first one too. The person who looks at both chooses the readable one.
		w.send(w.collector, rec("uuid:3", "uuid:1", `{"name":"Asha"}`), "accepted conflict")
		if err := w.svc.Settle(ctx, review, one, 3, 3, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "a readable one counts", w.shown(one), `sealed Visit uuid:3 {"name":"Asha"} 0`)
		want(w.t, "what is handed out", w.original(one, 0), "readable uuid:3")
		want(w.t, "the encrypted one", w.original(one, 2), "sealed secret")
		w.sendSealed(w.collector, "uuid:4", "uuid:2", "another secret", "accepted conflict")
		if err := w.svc.Settle(ctx, review, one, 1, 4, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "back to the first", w.shown(one), `sealed Visit uuid:1 {"name":"Rina"} 1`)
	})
}

// TestEncryptedEditCameFirst is the same with an edit that arrives before its record.
func TestEncryptedEditCameFirst(t *testing.T) {
	each(t, editable, func(w *world) {
		waits := w.sendSealed(w.collector, "uuid:2", "uuid:1", "secret", "quarantined original_missing")
		want(w.t, "alone", w.shown(waits), "e2ee   0")
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"Rina"}`), "accepted")
		want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2 now uuid:2")
		want(w.t, "the edit counts", w.shown(one), "e2ee   0")
		want(w.t, "what is handed out", w.original(one, 0)+", "+w.original(one, 1), "sealed secret, readable uuid:1")

		// The other way round: the phone with the readable edit had not heard of the change.
		w.send(w.collector, rec("uuid:12", "uuid:11", `{"name":"Asha"}`), "quarantined original_missing")
		two := w.sendSealed(w.collector, "uuid:11", "", "first secret", "accepted")
		want(w.t, "a readable edit", w.shown(two), `sealed Visit uuid:12 {"name":"Asha"} 0`)
		want(w.t, "what is handed out", w.original(two, 0)+", "+w.original(two, 1), "readable uuid:12, sealed first secret")
	})
}

// TestComparingByRevision: whether two records with one ID can be compared depends on the revision that
// has the ID, not on what became of its record later.
func TestComparingByRevision(t *testing.T) {
	each(t, editable, func(w *world) {
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"Rina"}`), "accepted")
		w.sendSealed(w.collector, "uuid:2", "uuid:1", "secret", "accepted")
		w.send(w.collector, rec("uuid:1", "", `{"name":"Asha"}`), "rejected hash_conflict")
		want(w.t, "same again", w.send(w.collector, rec("uuid:1", "", `{"name":"Rina"}`), "duplicate"), one)
		w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"Asha"}`), "quarantined same_instance")
	})
}

// TestNoCorrectionOnceTheFormIsEncrypted: what is promised to be hidden from the server does not reach
// it through a correction on the website either, whatever could be read before the change.
func TestNoCorrectionOnceTheFormIsEncrypted(t *testing.T) {
	each(t, editable, func(w *world) {
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"Rina"}`), "accepted")
		may := w.scope(w.manager, authz.SubmissionEdit)
		if err := w.svc.CanCorrect(ctx, may, one); err != nil {
			w.t.Fatal(err)
		}
		w.form.Encryption.Mode = "e2ee"
		if err := w.s.DB.Write(ctx, func(tx *store.Tx) error { return tx.UpdateForm(w.form) }); err != nil {
			w.t.Fatal(err)
		}
		fails(w.t, "before anything is uploaded", w.svc.CanCorrect(ctx, may, one), data.ErrSealed)
		_, err := w.svc.Correct(ctx, may, one, data.Correction{XML: datatest.XML(rec("uuid:2", "uuid:1", `{"name":"Asha"}`)), Reason: "x"}, data.Origin{})
		fails(w.t, "a correction on the website", err, data.ErrSealed)
		want(w.t, "as it was", w.shown(one), `sealed Visit uuid:1 {"name":"Rina"} 0`)
	})
}
