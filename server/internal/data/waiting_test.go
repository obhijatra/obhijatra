// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/id"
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

// bin puts a record in the bin, or takes it out.
func (w *world) bin(id string, in bool) {
	w.t.Helper()
	do := w.svc.Restore
	if in {
		do = w.svc.Delete
	}
	out, err := do(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, []string{id}, data.Origin{})
	if err != nil || out.Changed != 1 {
		w.t.Fatalf("%+v, %v", out, err)
	}
	w.clk.Add(time.Second)
}

func (w *world) review(id string, rev int64, state string) {
	w.t.Helper()
	if err := w.svc.Review(ctx, w.scope(w.manager, authz.SubmissionReview), id, rev, state, "", data.Origin{}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) refuse(id string) {
	w.t.Helper()
	if err := w.svc.Refuse(ctx, w.scope(w.manager, authz.SubmissionReview), id, "", data.Origin{}); err != nil {
		w.t.Fatal(err)
	}
	w.clk.Add(time.Second)
}

// TestRefusedCorrectionOutOfTheBin: taking a correction out of the bin that a person has refused, perhaps only to
// look at it, does not make it count. For that somebody has to accept it.
func TestRefusedCorrectionOutOfTheBin(t *testing.T) {
	each(t, editable, func(w *world) {
		edit := w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined original_missing")
		w.refuse(edit)
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		w.review(one, 1, "approved")
		w.bin(edit, false)
		w.join()
		want(w.t, "the record", say(w.story(one), w.get(one).Review, w.get(one).Conflict), "1=uuid:1 now uuid:1 approved false")
		want(w.t, "the correction", say(w.story(edit), w.get(edit).Review), "1=uuid:2 now uuid:2 original_missing rejected")
		w.accept(edit)
		w.join()
		want(w.t, "accepted after all", say(w.story(one), w.get(one).Review), "1=uuid:1 2=uuid:2 now uuid:2 received")

		// The same when it is out of the bin before its record comes.
		edit = w.send(w.collector, rec("uuid:12", "uuid:11", `{}`), "quarantined original_missing")
		w.refuse(edit)
		w.bin(edit, false)
		one = w.send(w.collector, rec("uuid:11", "", `{}`), "accepted")
		w.join()
		want(w.t, "before its record", w.story(one)+" / "+w.story(edit), "1=uuid:11 now uuid:11 / 1=uuid:12 now uuid:12 original_missing")
	})
}

// TestDeletedCorrectionOutOfTheBin: somebody only deletes a correction that waits, instead of refusing it. Its record
// comes and is approved. Out of the bin again, the correction must not replace approved answers by itself.
func TestDeletedCorrectionOutOfTheBin(t *testing.T) {
	each(t, editable, func(w *world) {
		edit := w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined original_missing")
		w.bin(edit, true)
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		w.review(one, 1, "approved")
		w.bin(edit, false)
		w.join()
		want(w.t, "the record", say(w.story(one), w.get(one).Review, w.get(one).Conflict), "1=uuid:1 now uuid:1 approved false")
		want(w.t, "the correction", w.story(edit), "1=uuid:2 now uuid:2 original_missing")
		w.accept(edit)
		w.join()
		want(w.t, "accepted after all", say(w.story(one), w.get(one).Review), "1=uuid:1 2=uuid:2 now uuid:2 received")
	})
}

// TestFurtherEditOfRefusedCorrection: a further edit from the phone starts the review of the correction again. It
// does not undo that a person has refused it.
func TestFurtherEditOfRefusedCorrection(t *testing.T) {
	each(t, editable, func(w *world) {
		edit := w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined original_missing")
		w.refuse(edit)
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		w.review(one, 1, "approved")
		w.bin(edit, false)
		w.receive(w.collector, w.incoming(w.collector, rec("uuid:3", "uuid:2", `{"name":"C"}`)))
		w.join()
		want(w.t, "the record", say(w.story(one), w.get(one).Review, w.get(one).Conflict), "1=uuid:1 now uuid:1 approved false")
		want(w.t, "the correction", w.story(edit), "1=uuid:2 2=uuid:3 now uuid:3 original_missing")
	})
}

// TestDecidedBeforeUndecided: two corrections wait for the same record, and a person has accepted and approved the
// later one. When the record comes, the one that nobody has looked at must not push it aside.
func TestDecidedBeforeUndecided(t *testing.T) {
	each(t, editable, func(w *world) {
		w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined original_missing")
		chosen := w.send(w.collector, rec("uuid:3", "uuid:1", `{"name":"C"}`), "quarantined original_missing")
		w.accept(chosen)
		w.review(chosen, 1, "approved")
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		want(w.t, "together", say(w.story(one), w.get(one).Review, w.get(one).Conflict), "1=uuid:1 2=uuid:3 3=uuid:2! now uuid:3 approved true")
	})
}

// TestAcceptedCorrectionOutOfTheBin: the correction counted once, was deleted, and its record came and counts by
// itself. When the correction comes back, the visit must not count twice, and nobody has said yet which of the
// two is right.
func TestAcceptedCorrectionOutOfTheBin(t *testing.T) {
	each(t, "", func(w *world) {
		edit := w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"B"}`), "quarantined original_missing")
		w.accept(edit)
		w.bin(edit, true)
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		w.review(one, 1, "approved")
		w.bin(edit, false)
		w.join()
		want(w.t, "together", say(w.story(one), w.get(one).Review, w.get(one).Conflict), "1=uuid:1 2=uuid:2! now uuid:1 approved true")
		want(w.t, "records that count", w.counting(), 1)

		// It came back before its record did, so it is what counts.
		edit = w.send(w.collector, rec("uuid:12", "uuid:11", `{}`), "quarantined original_missing")
		w.accept(edit)
		w.bin(edit, true)
		w.bin(edit, false)
		one = w.send(w.collector, rec("uuid:11", "", `{}`), "accepted")
		want(w.t, "before its record", say(w.story(one), w.get(one).Conflict), "1=uuid:11 2=uuid:12 now uuid:12 false")
	})
}

// TestChosenBeforeTheRecordCame: a person has chosen between corrections that waited together. That still holds when
// their record comes.
func TestChosenBeforeTheRecordCame(t *testing.T) {
	each(t, editable, func(w *world) {
		choose := func(id string, rev, newest int64) {
			w.t.Helper()
			if err := w.svc.Settle(ctx, w.scope(w.manager, authz.SubmissionReview), id, rev, newest, data.Origin{}); err != nil {
				w.t.Fatal(err)
			}
		}
		// waiting sends three corrections; the second and the third both change the first.
		waiting := func(n int) string {
			w.t.Helper()
			i := func(k int) string { return fmt.Sprint("uuid:", 10*n+k) }
			id := w.send(w.collector, rec(i(2), i(1), `{"name":"B"}`), "quarantined original_missing")
			w.send(w.collector, rec(i(3), i(2), `{"name":"C"}`), "quarantined original_missing")
			w.send(w.collector, rec(i(4), i(2), `{"name":"D"}`), "accepted conflict")
			return id
		}
		choose(waiting(0), 3, 3)
		one := w.send(w.collector, rec("uuid:1", "", `{"name":"A"}`), "accepted")
		want(w.t, "the third", say(w.story(one), w.get(one).Conflict), "1=uuid:1 2=uuid:2 3=uuid:3 4=uuid:4 now uuid:4 false")
		want(w.t, "title", w.get(one).Title, "Visit uuid:4")

		choose(waiting(1), 1, 3)
		one = w.send(w.collector, rec("uuid:11", "", `{}`), "accepted")
		want(w.t, "the first", say(w.story(one), w.get(one).Conflict), "1=uuid:11 2=uuid:12 3=uuid:13 4=uuid:14 now uuid:12 false")

		// What came after the choice, for one that was not chosen, still has to be decided.
		choose(waiting(2), 3, 3)
		w.send(w.collector, rec("uuid:25", "uuid:23", `{}`), "accepted conflict")
		one = w.send(w.collector, rec("uuid:21", "", `{}`), "accepted")
		want(w.t, "a later one", say(w.story(one), w.get(one).Conflict), "1=uuid:21 2=uuid:22 3=uuid:23 4=uuid:24 5=uuid:25! now uuid:24 true")

		// Nobody has chosen.
		waiting(3)
		one = w.send(w.collector, rec("uuid:31", "", `{}`), "accepted")
		want(w.t, "not chosen", say(w.story(one), w.get(one).Conflict), "1=uuid:31 2=uuid:32 3=uuid:33 4=uuid:34! now uuid:33 true")
	})
}

// The same for shared lists: only the correction that was chosen adds its rows.
func TestListsOfChoiceBeforeTheRecordCame(t *testing.T) {
	households(t, func(h *household) {
		early := h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "quarantined original_missing")
		h.sends(h.change("uuid:3", "uuid:2", 1, "Selina", id.Random(), id.Random()), "", "quarantined original_missing")
		h.sends(h.change("uuid:4", "uuid:2", 1, "Selina", id.Random()), "", "accepted conflict")
		h.settle(early, 3, 3)
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma"))
		h.is("Salma", 2, "people 1")
		h.dealtWith(sub, true)
	})
}

// A person let the correction count, and its record comes from a phone that was cut off. When somebody accepts it
// too, the list keeps what the correction says, as the record does.
func TestListsOfRecordAcceptedAfterItsCorrection(t *testing.T) {
	households(t, func(h *household) {
		karim, tuli := id.Random(), id.Random()
		h.accept(h.sends(h.change("uuid:3", "uuid:2", 1, "Selina", karim), "", "quarantined original_missing"))
		h.is("Selina", 2, "people 1")
		sub := h.sends(h.change("uuid:1", "", 1, "Salma", karim, tuli), "device_revoked", "quarantined device_revoked")
		want(t, "of the same record", h.sends(h.change("uuid:2", "uuid:1", 1, "Mina", karim), "", "quarantined device_revoked"), sub)
		h.is("Selina", 2, "people 1")
		h.accept(sub)
		h.is("Selina", 2, "people 2")
		h.dealtWith(sub, true)
		rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), sub)
		h.must(err)
		want(t, "counts", say(rec.CurrentInstance, len(rec.Revisions), rec.Conflict), "uuid:3 3 false")
	})
}
