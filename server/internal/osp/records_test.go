// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// TestWhatPhonesKnowOfTheirRecords: the person's other phone hears of a record as soon as it is here, and
// both hear again whenever anything in the item changes. Neither has to start again for that.
func TestWhatPhonesKnowOfTheirRecords(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		review := o.may(authz.SubmissionReview)
		a, b, hers := o.phone(o.karim), o.phone(o.karim), o.phone(o.mina)
		var atA, atB, atHers osptest.Copy
		phones := map[*osptest.Client]*osptest.Copy{a: &atA, b: &atB, hers: &atHers}
		// both looks at one record on both phones of its person.
		both := func(why, id, want string) {
			t.Helper()
			for c, copy := range phones {
				p, err := c.Pull(ctx, copy.Cursor, 0)
				o.must(err)
				o.must(copy.Apply(p))
				if p.More || copy.Resets != 1 {
					t.Fatalf("%s: started again", why)
				}
				raw, known := copy.Objects["submission/"+id]
				if c == hers {
					if known {
						t.Fatalf("%s: somebody else has the record", why)
					}
					continue
				}
				got := "gone"
				if known {
					var i data.DeviceItem
					o.must(json.Unmarshal(raw, &i))
					got = fmt.Sprintf("%s rev %d edit %v lists %s %s", i.State, i.Revision, i.MayEdit, i.Lists, i.Instance[len(i.Instance)-4:])
				}
				if got != want {
					t.Fatalf("%s: %q, want %q", why, got, want)
				}
			}
		}
		for c, copy := range phones {
			o.sync(c, copy)
		}
		end := func(p osptest.Package) string { return p.Instance[len(p.Instance)-4:] }
		one := o.send(a, answers{Name: "Rina"}, "accepted")
		id := o.find(one.Instance).ID
		both("received", id, "received rev 1 edit false lists done "+end(one))
		o.setForm(forms.StatusOpen, forms.Settings{AllowEditSent: true})
		both("sent records may be edited", id, "received rev 1 edit true lists done "+end(one))
		o.setForm(forms.StatusClosing, forms.Settings{AllowEditSent: true})
		both("closing", id, "received rev 1 edit true lists done "+end(one))
		o.setForm(forms.StatusOpen, forms.Settings{})
		both("no longer", id, "received rev 1 edit false lists done "+end(one))
		o.must(o.data.Review(ctx, review, id, 1, "has_issues", "x", data.Origin{}))
		both("asked to correct it", id, "has_issues rev 1 edit true lists done "+end(one))
		// A correction that has to wait: the earlier one still counts, and the number shows that it is here.
		lost := snapshot("2.jpg", 2000)
		lost.From = one.Instance
		o.send(a, answers{Replaces: one.Instance, Name: "Rina Das", Photo: lost, Row: o.village.ID, Base: 1, Wells: "7"}, "quarantined file_missing")
		both("put aside", id, "has_issues rev 2 edit true lists waiting "+end(one))
		o.must(o.data.Settle(ctx, review, id, 1, 2, data.Origin{}))
		both("settled", id, "has_issues rev 2 edit true lists done "+end(one))
		two := o.send(a, answers{Replaces: one.Instance, Name: "Rina Das"}, "accepted")
		both("corrected", id, "received rev 3 edit false lists done "+end(two))

		// A record that is held back, with a change to a list in it.
		o.exec(`UPDATE grants SET expires_at = 1 WHERE account_id = ?`, o.karim.ID)
		held := o.send(a, answers{Name: "Late", Row: o.village.ID, Base: 1, Wells: "9"}, "quarantined access_lost")
		again := o.send(a, answers{Name: "Late as well", Row: o.village.ID, Base: 1, Wells: "8"}, "quarantined access_lost")
		o.exec(`UPDATE grants SET expires_at = NULL WHERE account_id = ?`, o.karim.ID)
		id = o.find(held.Instance).ID
		both("held back", id, "received rev 1 edit false lists waiting "+end(held))
		o.must(o.data.Accept(ctx, review, id, "", data.Origin{}))
		both("let in", id, "received rev 1 edit false lists done "+end(held))
		id = o.find(again.Instance).ID
		o.must(o.data.Refuse(ctx, review, id, "", data.Origin{}))
		both("refused", id, "rejected rev 1 edit false lists done "+end(again))

		// Taken out of sight and brought back.
		id = o.find(one.Instance).ID
		_, err := o.data.Delete(ctx, o.may(authz.SubmissionDelete), o.form, []string{id}, data.Origin{})
		o.must(err)
		both("in the bin", id, "gone")
		_, err = o.data.Restore(ctx, o.may(authz.SubmissionDelete), o.form, []string{id}, data.Origin{})
		o.must(err)
		both("brought back", id, "received rev 3 edit false lists done "+end(two))
		o.setForm(forms.StatusOpen, forms.Settings{AllowEditSent: true})
		both("may be edited", id, "received rev 3 edit true lists done "+end(two))
		o.must(o.forms.Delete(ctx, o.form, o.by()))
		// Its list is not needed any more either, so everything is sent once more.
		o.sync(a, &atA)
		o.sync(b, &atB)
		if i, ok := reviews(t, &atA)[two.Instance]; !ok || i.MayEdit {
			t.Fatalf("without its form: %+v", i)
		}

		// What changed piece by piece is what a new phone gets at once, also the record that was refused.
		o.complete(o.karim, &atA)
		o.complete(o.karim, &atB)
	})
}

// TestListsThatWait: the lists of a record say so to the device, whoever decides about them.
func TestListsThatWait(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		w.push(c, w.pack(c, w.record("Rina")), "accepted")
		sub := w.recordOf(w.person.ID)
		var o osptest.Copy
		for title, want := range map[string]string{"waits": data.ListsWaiting, "": data.ListsDone} {
			w.write(func(t *store.Tx) error {
				if err := t.MustChange(`UPDATE submissions SET title = ? WHERE id = ?`, title, sub); err != nil {
					return err
				}
				return t.RecordChanged(sub)
			})
			w.sync(c, &o)
			var i data.DeviceItem
			if err := json.Unmarshal(o.Objects["submission/"+sub], &i); err != nil || i.Lists != want {
				t.Fatalf("%+v %v", i, err)
			}
		}
	})
}
