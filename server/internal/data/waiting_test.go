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
)

// accept lets a record that is held back count.
func (w *world) accept(id string) {
	w.t.Helper()
	if err := w.svc.Accept(ctx, w.scope(w.manager, authz.SubmissionReview), id, "", data.Origin{}); err != nil {
		w.t.Fatal(err)
	}
}

// counting is how many records tables, totals and exports show.
func (w *world) counting() (n int) {
	w.t.Helper()
	err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
		return tx.Row(`SELECT COUNT(*) FROM submissions WHERE quarantine IS NULL AND deleted_at IS NULL`, nil, &n)
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

// TestTooManyEditsCameFirst: joining keeps everybody else from writing, so there is a limit to what one
// arriving record takes in. What is beyond it stays a record of its own.
func TestTooManyEditsCameFirst(t *testing.T) {
	each(t, editable, func(w *world) {
		// One after the other they are one record, and together too many.
		long := w.send(w.collector, rec("uuid:2", "uuid:1", `{}`), "quarantined original_missing")
		for i := 3; i <= 52; i++ {
			w.send(w.collector, rec(fmt.Sprint("uuid:", i), fmt.Sprint("uuid:", i-1), `{}`), "quarantined original_missing")
		}
		short := w.send(w.collector, rec("uuid:x", "uuid:1", `{"name":"X"}`), "quarantined original_missing")
		one := w.send(w.collector, rec("uuid:1", "", `{}`), "accepted")
		want(w.t, "the record", w.story(one), "1=uuid:1 2=uuid:x now uuid:x")
		got := w.get(long)
		want(w.t, "the long one", say(got.Quarantine, len(got.Revisions) >= 50, got.CurrentInstance), "too_many_edits true uuid:52")
		w.join()
		want(w.t, "records after joining again", w.records(), 2)
		want(w.t, "gone", w.change(short), "delete")

		// Few that are large are too much as well.
		large := strings.Repeat("x", 12<<20)
		for _, n := range []string{"b", "c", "d"} {
			w.sendSealed(w.collector, "uuid:"+n, "uuid:a", large+n, "quarantined original_missing")
		}
		two := w.get(w.sendSealed(w.collector, "uuid:a", "", "small", "accepted"))
		want(w.t, "large ones", say(len(two.Revisions), w.records()), "3 4")
	})
}

// TestJoiningFails: whatever goes wrong with an edit that waits, the record itself is stored, and the two
// are put together later.
func TestJoiningFails(t *testing.T) {
	for name, fail := range map[string]func() error{
		"error": func() error { return fmt.Errorf("no luck") },
		"panic": func() error { panic("out of memory") },
	} {
		t.Run(name, func(t *testing.T) {
			each(t, editable, func(w *world) {
				w.lists.fail = fail
				waits := w.send(w.collector, rec("uuid:2", "uuid:1", `{}`), "quarantined original_missing")
				one := w.send(w.collector, rec("uuid:1", "", `{}`), "accepted")
				want(w.t, "alone", w.story(one)+" / "+w.story(waits), "1=uuid:1 now uuid:1 / 1=uuid:2 now uuid:2 original_missing")
				if n, err := w.svc.JoinWaiting(ctx); n != 0 || err == nil {
					w.t.Errorf("joined %d, %v", n, err)
				}
				w.lists.fail = nil
				w.join()
				want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2 now uuid:2")
				want(w.t, "records", w.records(), 1)
			})
		})
	}
}

// join does what the housekeeping does.
func (w *world) join() {
	w.t.Helper()
	if _, err := w.svc.JoinWaiting(ctx); err != nil {
		w.t.Fatal(err)
	}
}

// TestUnreadableEditCameFirst: its answers are not empty, they are unknown. A person has to look at it, also
// after its record has come.
func TestUnreadableEditCameFirst(t *testing.T) {
	each(t, editable, func(w *world) {
		in := w.incoming(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`))
		in.XML, in.Record = []byte("not a record"), nil
		want(w.t, "alone", w.receive(w.collector, in).Reason, "unreadable")
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2! now uuid:1")
	})
}

// TestTakenInBeforeItsRecord: a person thought that the first record was lost and let its correction count.
// When the record comes after all, the visit still counts once, with the answers that counted.
func TestTakenInBeforeItsRecord(t *testing.T) {
	each(t, "", func(w *world) {
		review := w.scope(w.manager, authz.SubmissionReview)
		photo := w.file("a.jpg", "photo")
		edit := w.incoming(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`))
		edit.Record.Files = []string{photo.Name}
		edit.Earlier = []data.EarlierFile{{File: photo, From: "uuid:1"}}
		two := w.receive(w.collector, edit).Submission
		w.accept(two)
		if err := w.svc.Review(ctx, review, two, 1, "approved", "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "its photo", w.get(two).FilesMissing, 1)
		original := rec("uuid:1", "", `{"name":"A"}`)
		original.Files = []string{photo.Name}
		one := w.send(w.collector, original, "accepted", photo)
		want(w.t, "one record", say(w.records(), w.counting()), "1 1")
		got := w.get(one)
		want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2 now uuid:2")
		want(w.t, "as it was", say(got.Title, got.Review, got.FilesMissing), "Visit uuid:2 approved 0")
		want(w.t, "device", w.device(w.collector, one), `uuid:2 approved "" rev 2 edit false`)

		// Two of them: one goes on counting, and a person looks at the other.
		a := w.send(w.collector, rec("uuid:12", "uuid:11", `{}`), "quarantined original_missing")
		b := w.send(w.collector, rec("uuid:13", "uuid:11", `{}`), "quarantined original_missing")
		w.accept(a)
		w.clk.Add(1)
		w.accept(b)
		both := w.send(w.collector, rec("uuid:11", "", `{}`), "accepted")
		if s := w.story(both); s != "1=uuid:11 2=uuid:12 3=uuid:13! now uuid:12" && s != "1=uuid:11 2=uuid:13 3=uuid:12! now uuid:13" {
			w.t.Error(s)
		}
		want(w.t, "records that count", w.counting(), 2)
	})
}

// TestTakenInAndNotTheSameRecord: what was taken in stays by itself when the record it names is another
// person's, or does not count itself.
func TestTakenInAndNotTheSameRecord(t *testing.T) {
	each(t, editable, func(w *world) {
		_, neighbour := testkit.Person(t, w.s, "Rina Das", "collector", w.project)
		w.accept(w.send(neighbour, rec("uuid:2", "uuid:1", `{}`), "quarantined original_missing"))
		one := w.send(w.collector, rec("uuid:1", "", `{}`), "accepted")
		w.join()
		want(w.t, "another person's", say(w.story(one), w.counting()), "1=uuid:1 now uuid:1 2")

		w.accept(w.send(w.collector, rec("uuid:12", "uuid:11", `{}`), "quarantined original_missing"))
		in := w.incoming(w.collector, rec("uuid:11", "", `{}`))
		in.Quarantine = "device_revoked"
		held := w.receive(w.collector, in).Submission
		want(w.t, "held back", say(w.story(held), w.counting()), "1=uuid:11 now uuid:11 device_revoked 3")
		// Once it counts too, the two belong together.
		w.accept(held)
		w.join()
		want(w.t, "both taken in", say(w.story(held), w.counting()), "1=uuid:11 2=uuid:12 now uuid:12 3")
	})
}
