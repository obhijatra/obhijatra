// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

const editable = `{"allow_edit_sent":true}`

// story is a record in one line: its revisions with their instances, oldest first, "!" for one that
// waits for a person, and the one that counts.
func (w *world) story(id string) string {
	w.t.Helper()
	r := w.get(id)
	var out []string
	for i := range r.Revisions {
		v := r.Revisions[len(r.Revisions)-1-i]
		s := fmt.Sprint(v.Rev, "=", v.Instance)
		if v.Conflict {
			s += "!"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ") + " now " + r.CurrentInstance + strings.TrimSuffix(" "+r.Quarantine, " ")
}

func (w *world) records() (n int) {
	w.t.Helper()
	if err := w.s.DB.Read(ctx, func(tx *store.Tx) error { return tx.Row(`SELECT COUNT(*) FROM submissions`, nil, &n) }); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func TestEditsThatCameFirst(t *testing.T) {
	each(t, editable, func(w *world) {
		change := func(r *xform.Record, row string) *xform.Record {
			r.Entities = []xform.EntityChange{{List: "homes", ID: row}}
			return r
		}
		// The newest first, then the one before it, and the record itself last.
		three := w.send(w.collector, change(rec("uuid:3", "uuid:2", `{"name":"C"}`), "c"), "quarantined original_missing")
		want(w.t, "alone", w.story(three), "1=uuid:3 now uuid:3 original_missing")
		want(w.t, "device", w.device(w.collector, three), `uuid:3 received "" rev 1 edit true`)
		two := w.send(w.collector, change(rec("uuid:2", "uuid:1", `{"name":"B"}`), "b"), "quarantined original_missing")
		want(w.t, "two edits together", w.story(two), "1=uuid:2 2=uuid:3 now uuid:3 original_missing")
		want(w.t, "the device forgets the first", w.change(three), "delete")
		want(w.t, "changes to lists", len(w.lists.got), 0)
		one := w.send(w.collector, change(rec("uuid:1", "", `{"name":"A"}`), "a"), "accepted")
		want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2 3=uuid:3 now uuid:3")
		want(w.t, "changes to lists, in the order they were made", w.lists.got, "[a b c]")
		want(w.t, "records", w.records(), 1)
		want(w.t, "device", w.device(w.collector, one), `uuid:3 received "" rev 3 edit true`)
		// Any of them again.
		w.send(w.collector, change(rec("uuid:3", "uuid:2", `{"name":"C"}`), "c"), "duplicate")
		w.send(w.collector, rec("uuid:3", "uuid:2", `{"name":"D"}`), "rejected hash_conflict")

		// Two edits of the same record: one of them has to wait for a person.
		w.send(w.collector, rec("uuid:12", "uuid:10", `{"name":"B"}`), "quarantined original_missing")
		w.send(w.collector, rec("uuid:11", "uuid:10", `{"name":"C"}`), "quarantined original_missing")
		both := w.story(w.send(w.collector, rec("uuid:10", "", `{"name":"A"}`), "accepted"))
		if both != "1=uuid:10 2=uuid:12 3=uuid:11! now uuid:12" && both != "1=uuid:10 2=uuid:11 3=uuid:12! now uuid:11" {
			w.t.Errorf("two edits of one record: %s", both)
		}

		// Records that name each other, or themselves, do not go round for ever.
		w.send(w.collector, rec("uuid:20", "uuid:21", `{}`), "quarantined original_missing")
		w.send(w.collector, rec("uuid:21", "uuid:20", `{}`), "quarantined original_missing")
		w.send(w.collector, rec("uuid:22", "uuid:22", `{}`), "quarantined original_missing")
	})
}

func TestWhatStillHoldsAfterJoining(t *testing.T) {
	each(t, editable, func(w *world) {
		review := w.scope(w.manager, authz.SubmissionReview)
		// Someone else's edit stays apart, now for another reason.
		_, neighbour := testkit.Person(t, w.s, "Rina Das", "collector", w.project)
		w.send(neighbour, rec("uuid:x", "uuid:1", `{}`), "quarantined original_missing")
		// What the sync part found out about the sender still holds.
		in := w.incoming(w.collector, rec("uuid:2", "uuid:1", `{}`))
		in.Quarantine = "device_revoked"
		late := w.receive(w.collector, in)
		want(w.t, "late", late.Reason, "device_revoked")
		// One that a person has thrown away stays away.
		gone := w.send(w.collector, rec("uuid:3", "uuid:1", `{}`), "quarantined original_missing")
		if err := w.svc.Refuse(ctx, review, gone, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		// An edit names a photo of the record, and one that never was.
		photo := w.file("a.jpg", "photo")
		with := func(instance string, f data.File) data.Incoming {
			in := w.incoming(w.collector, rec(instance, "uuid:1", `{}`))
			in.Record.Files = []string{f.Name}
			in.Earlier = []data.EarlierFile{{File: f, From: "uuid:1"}}
			return in
		}
		want(w.t, "names a photo", w.receive(w.collector, with("uuid:4", photo)).Reason, "original_missing")
		want(w.t, "names another", w.receive(w.collector, with("uuid:5", w.file("b.jpg", "x"))).Reason, "original_missing")

		original := rec("uuid:1", "", `{}`)
		original.Files = []string{photo.Name}
		one := w.send(w.collector, original, "accepted", photo)
		got := w.get(one)
		waits, files := map[string]bool{}, map[string]int{}
		var other string
		err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
			rs, err := tx.RevisionsByInstance(w.form.ID, "uuid:x")
			if err != nil {
				return err
			}
			other = rs[0].Submission
			for _, r := range got.Revisions {
				fs, err := tx.SubmissionFiles(one, r.Rev)
				if err != nil {
					return err
				}
				waits[r.Instance], files[r.Instance] = r.Conflict, len(fs)
			}
			return nil
		})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "wait for a person", waits, map[string]bool{"uuid:1": false, "uuid:2": true, "uuid:4": false, "uuid:5": true})
		want(w.t, "files", files, map[string]int{"uuid:1": 1, "uuid:2": 0, "uuid:4": 1, "uuid:5": 0})
		want(w.t, "counts", got.CurrentInstance, "uuid:4")
		want(w.t, "someone else's", w.get(other).Quarantine, "edit_not_allowed")
		want(w.t, "records: the original, someone else's and the one in the bin", w.records(), 3)
		want(w.t, "thrown away", w.device(w.collector, gone), `uuid:3 rejected "" rev 1 edit false`)

		// In the bin the record can still be the original of an edit, which waits there.
		if _, err := w.svc.Delete(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, []string{one}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		w.send(w.collector, rec("uuid:6", "uuid:4", `{}`), "quarantined record_deleted")
	})
}

// TestSealedForTheOrganisation: the server cannot read these records, so it cannot compare them.
func TestSealedForTheOrganisation(t *testing.T) {
	each(t, editable, func(w *world) {
		send := func(instance, replaces, content, want string) string {
			w.t.Helper()
			in := w.incoming(w.collector, rec(instance, replaces, `{}`))
			in.XML, in.Record, in.Content = nil, nil, []byte(content)
			out := w.receive(w.collector, in)
			if got := strings.TrimSpace(out.Status + " " + out.Reason); got != want {
				w.t.Fatalf("%s: %q, want %q", instance, got, want)
			}
			return out.Submission
		}
		edit := send("uuid:2", "uuid:1", "sealed edit", "quarantined original_missing")
		one := send("uuid:1", "", "sealed", "accepted")
		want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2 now uuid:2")
		send("uuid:1", "", "sealed", "duplicate")
		again := send("uuid:1", "", "sealed again", "quarantined same_instance")
		if again == one || again == edit {
			w.t.Error("the second record is not kept apart")
		}
		send("uuid:1", "", "sealed again", "duplicate")
		want(w.t, "the two are shown together", fmt.Sprint(w.get(one).SameInstance, w.get(again).SameInstance), fmt.Sprintf("[%s] [%s]", again, one))
		// A readable one can no more be compared with them than they with each other.
		plain := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "quarantined same_instance")
		want(w.t, "all three", len(w.get(plain).SameInstance), 2)
		// The two readable ones can be, and one person has only one record with this ID.
		w.send(w.collector, rec("uuid:1", "", `{"name":"B"}`), "rejected hash_conflict")
		w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "duplicate")
	})
}

// TestTwoPeopleWithOneInstance: records of two people with one instance ID, for example because a phone
// was copied to another one. Both are kept.
func TestTwoPeopleWithOneInstance(t *testing.T) {
	each(t, editable, func(w *world) {
		_, neighbour := testkit.Person(t, w.s, "Rina Das", "collector", w.project)
		photo := func(content string) data.File { return w.file("a.jpg", content) }
		shows := func(r *xform.Record) *xform.Record { r.Files = []string{"a.jpg"}; return r }
		one := w.send(w.collector, shows(rec("uuid:1", "", `{"name":"A"}`)), "accepted", photo("one"))
		// The answers are the same and the photo is not: still two records.
		two := w.send(neighbour, shows(rec("uuid:1", "", `{"name":"A"}`)), "quarantined same_instance", photo("two"))
		w.send(neighbour, shows(rec("uuid:1", "", `{"name":"A"}`)), "duplicate", photo("two"))
		w.send(neighbour, shows(rec("uuid:1", "", `{"name":"A"}`)), "duplicate", photo("one"))
		w.send(neighbour, shows(rec("uuid:1", "", `{"name":"B"}`)), "rejected hash_conflict", photo("two"))
		w.send(w.collector, shows(rec("uuid:1", "", `{"name":"B"}`)), "rejected hash_conflict", photo("one"))
		want(w.t, "records", w.records(), 2)
		want(w.t, "shown together", fmt.Sprint(w.get(one).SameInstance, w.get(two).SameInstance), fmt.Sprintf("[%s] [%s]", two, one))
		want(w.t, "devices", w.device(w.collector, one)+" / "+w.device(neighbour, two), `uuid:1 received "" rev 1 edit true / uuid:1 received "" rev 1 edit true`)

		// Each person's edit belongs to their own record, with the photo of that record.
		edit := func(who authz.Principal, instance, content, want string) string {
			w.t.Helper()
			in := w.incoming(who, shows(rec(instance, "uuid:1", `{"name":"C"}`)))
			in.Earlier = []data.EarlierFile{{File: photo(content), From: "uuid:1"}}
			out := w.receive(who, in)
			if got := strings.TrimSpace(out.Status + " " + out.Reason); got != want {
				w.t.Fatalf("%s: %q, want %q", instance, got, want)
			}
			return out.Submission
		}
		want(w.t, "edit of the second", edit(neighbour, "uuid:2", "two", "quarantined same_instance"), two)
		want(w.t, "edit of the first", edit(w.collector, "uuid:3", "one", "accepted"), one)
		// A person looks at both and lets the second one count too.
		if err := w.svc.Accept(ctx, w.scope(w.manager, authz.SubmissionReview), two, "another family", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "both count", w.story(one)+" / "+w.story(two), "1=uuid:1 2=uuid:3 now uuid:3 / 1=uuid:1 2=uuid:2 now uuid:2")
	})
}

// TestJoiningOneOfTwo: an edit that waits for its record can itself have an instance ID that is here
// twice. When the record arrives nothing may stand in its way.
func TestJoiningOneOfTwo(t *testing.T) {
	each(t, editable, func(w *world) {
		_, neighbour := testkit.Person(t, w.s, "Rina Das", "collector", w.project)
		w.send(w.collector, rec("uuid:2", "", `{"name":"A"}`), "accepted")
		waits := w.send(neighbour, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined same_instance")
		w.send(neighbour, rec("uuid:1", "", `{"name":"C"}`), "accepted")
		n := 0
		err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
			rs, err := tx.RevisionsByInstance(w.form.ID, "uuid:2")
			n = len(rs)
			return err
		})
		if err != nil || n != 2 {
			w.t.Fatalf("%d records with this ID, %v (%s)", n, err, waits)
		}
	})
}
