// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

func (l *lists) Reviewed(*store.Tx, string, string) ([]string, error) { return nil, nil }

// What records do to shared lists while people decide about the records, with real forms and lists.

// household is one household of the form lists.xml, as a phone changes it, and the people in it.
type household struct {
	*project
	row, well string
	n         int
}

func households(t *testing.T, fn func(*household)) {
	together(t, func(p *project) {
		p.publish(testForm(t, "lists.xml"))
		p.must(p.forms.Update(ctx, p.form, forms.Change{Name: "Lists", Status: forms.StatusOpen, Access: forms.AccessProject, Settings: forms.Settings{AllowEditSent: true}}, p.designer))
		h := &household{project: p, row: id.Random(), well: id.Random()}
		h.arrives(p.version, h.xml("uuid:made", "", `create="1" update=""`, "Rina"))
		h.is("Rina", 1, "people 0")
		fn(h)
	})
}

// xml is a record about the household. Each of people adds a member with this ID.
func (h *household) xml(instance, replaces, attributes, head string, people ...string) string {
	if replaces != "" {
		replaces = "<deprecatedID>" + replaces + "</deprecatedID>"
	}
	var members strings.Builder
	for _, p := range people {
		fmt.Fprintf(&members, `<member><full_name>Karim</full_name><body><age>30</age></body><meta><entity dataset="people" id="%s" create="1"><label>Karim</label></entity></meta></member>`, p)
	}
	return fmt.Sprintf(`<data id="lists" version="3"><household/><head>%s</head>
<well><meta><entity dataset="wells" id="%s" create=""><label/></entity></meta></well>%s
<meta><entity dataset="households" id="%s" %s><label>%s</label></entity><instanceID>%s</instanceID>%s</meta></data>`, head, h.well, members.String(), h.row, attributes, head, instance, replaces)
}

// change is a record with a change to the household that the phone makes without internet, the base-th
// since it had version 1.
func (h *household) change(instance, replaces string, base int, head string, people ...string) string {
	return h.xml(instance, replaces, fmt.Sprintf(`create="" update="1" baseVersion="%d" trunkVersion="1" branchId="b"`, base), head, people...)
}

// sends receives a record that is held back for this reason, or put aside, and returns its ID.
func (h *household) sends(xml, quarantine, status string) string {
	h.t.Helper()
	in := h.reads(h.version, xml)
	in.Quarantine = quarantine
	out := datatest.Receive(h.t, h.svc, h.collector, in)
	want(h.t, "outcome", out.Status+" "+out.Reason, status)
	return out.Submission
}

func (h *household) is(head string, version int64, people string) {
	h.t.Helper()
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
		e, err := t.EntityByID(h.row)
		if e.Label != head || e.Data["head_name"] != head || e.Version != version || e.Conflict {
			h.t.Errorf("%+v; want %s, version %d", e, head, version)
		}
		if err != nil {
			return err
		}
		var n int64
		err = t.Row(`SELECT COUNT(*) FROM entities e JOIN lists l ON l.id = e.list_id WHERE l.name = 'people'`, nil, &n)
		want(h.t, "rows", fmt.Sprint("people ", n), people)
		return err
	}))
}

func (h *household) dealtWith(submission string, yes bool) {
	h.t.Helper()
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
		got, err := h.lists.Settled(t, submission)
		want(h.t, "dealt with", got, yes)
		return err
	}))
}

// heard returns whether the phone will ask for the state of a record again, and forgets it.
func (h *household) heard(submission string) (yes bool) {
	h.must(h.s.DB.Write(ctx, func(t *store.Tx) error {
		var n int64
		err := t.Row(`SELECT COUNT(*) FROM changes WHERE kind = 'submission' AND object_id = ?`, []any{submission}, &n)
		if err != nil {
			return err
		}
		yes = n > 0
		_, err = t.Exec(`DELETE FROM changes WHERE kind = 'submission'`)
		return err
	}))
	return yes
}

func (h *household) accept(submission string) {
	h.t.Helper()
	h.must(h.svc.Accept(ctx, h.scope(h.manager, authz.SubmissionReview), submission, "", data.Origin{}))
}

func (h *household) refuse(submission string) {
	h.t.Helper()
	h.must(h.svc.Refuse(ctx, h.scope(h.manager, authz.SubmissionReview), submission, "", data.Origin{}))
}

func (h *household) settle(submission string, rev, newest int64) {
	h.t.Helper()
	h.must(h.svc.Settle(ctx, h.scope(h.manager, authz.SubmissionReview), submission, rev, newest, data.Origin{}))
}

func TestListsWaitForHeldRecord(t *testing.T) {
	households(t, func(h *household) {
		karim := id.Random()
		held := h.sends(h.change("uuid:held", "", 1, "Salma", karim), "hash_conflict", "quarantined hash_conflict")
		next := h.arrives(h.version, h.change("uuid:next", "", 2, "Mina"))
		h.is("Rina", 1, "people 0")
		h.dealtWith(held, false)
		h.dealtWith(next, false)
		h.heard(next)
		h.accept(held)
		// The phone hears of both: of the first because of the decision, of the second because the change
		// in it could be carried out now.
		h.is("Mina", 3, "people 1")
		h.dealtWith(held, true)
		h.dealtWith(next, true)
		want(t, "heard", h.heard(next), true)

		held = h.sends(h.change("uuid:held too", "", 3, "Hasan"), "hash_conflict", "quarantined hash_conflict")
		next = h.arrives(h.version, h.change("uuid:after", "", 4, "Tuli"))
		h.heard(next)
		h.refuse(held)
		h.is("Tuli", 4, "people 1")
		h.dealtWith(held, true)
		want(t, "heard", h.heard(next), true)

		// Purged while it waits: what builds on it goes on.
		held = h.sends(h.change("uuid:third", "", 5, "Hasan"), "hash_conflict", "quarantined hash_conflict")
		h.arrives(h.version, h.change("uuid:last", "", 6, "Babu"))
		h.is("Tuli", 4, "people 1")
		remove := h.scope(h.manager, authz.SubmissionDelete)
		for _, do := range []func() (data.RecordBulk, error){
			func() (data.RecordBulk, error) {
				return h.svc.Delete(ctx, remove, h.form, []string{held}, data.Origin{})
			},
			func() (data.RecordBulk, error) {
				return h.svc.Purge(ctx, remove, h.form, []string{held}, data.Origin{})
			},
		} {
			out, err := do()
			h.must(err)
			want(t, "changed", out.Changed, 1)
		}
		h.is("Babu", 5, "people 1")
	})
}

// The record does not fit its manifest, so nothing of it is shown as an answer. Its changes to lists are not
// lost for that.
func TestListsOfUnfitRecord(t *testing.T) {
	households(t, func(h *household) {
		in := h.reads(h.version, h.change("uuid:other", "", 1, "Salma"))
		in.Instance, in.Quarantine = "uuid:signed", "bad_record"
		in.Record.Instance, in.Record.Entities, in.Record.Data = "uuid:signed", nil, map[string]any{}
		out := datatest.Receive(t, h.svc, h.collector, in)
		want(t, "outcome", out.Status+" "+out.Reason, "quarantined bad_record")
		h.is("Rina", 1, "people 0")
		h.dealtWith(out.Submission, false)
		h.accept(out.Submission)
		h.is("Salma", 2, "people 0")
	})
}

func TestListsOfCorrection(t *testing.T) {
	households(t, func(h *household) {
		karim, tuli := id.Random(), id.Random()
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma", karim))
		h.is("Salma", 2, "people 1")
		// The head's name was wrong, and a member was left out.
		h.arrives(h.version, h.change("uuid:2", "uuid:1", 1, "Selina", karim, tuli))
		h.is("Salma", 2, "people 2")
		rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), sub)
		h.must(err)
		var kept []string
		for _, k := range rec.Revisions[0].Kept {
			kept = append(kept, fmt.Sprintf("%s %s %s %s>%s", k.Name, k.Label, k.Property, k.From, k.To))
		}
		want(t, "for the reviewer", kept, "[households Salma head_name Salma>Selina households Salma label Salma>Selina]")
		want(t, "of the first revision", len(rec.Revisions[1].Kept), 0)
		want(t, "history", h.events(sub), "list_problems edited received")

		// A correction on the website is one too.
		corrected := h.change("uuid:3", "uuid:2", 1, "Selina", karim, tuli)
		_, err = h.svc.Correct(ctx, h.scope(h.manager, authz.SubmissionEdit), sub, data.Correction{XML: []byte(corrected), Reason: "Checked"}, data.Origin{})
		h.must(err)
		h.is("Salma", 2, "people 2")
		h.dealtWith(sub, true)
	})
}

// A correction is compared with the revision it was made from, not with one that somebody else made
// meanwhile.
func TestListsOfCorrectionMadeFromEarlierRevision(t *testing.T) {
	households(t, func(h *household) {
		karim := id.Random()
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma"))
		correct := h.change("uuid:web", "uuid:1", 1, "Selina")
		_, err := h.svc.Correct(ctx, h.scope(h.manager, authz.SubmissionEdit), sub, data.Correction{XML: []byte(correct), Reason: "Checked"}, data.Origin{})
		h.must(err)
		want(t, "on the phone", h.sends(h.change("uuid:2", "uuid:1", 1, "Salma", karim), "", "accepted conflict"), sub)
		h.settle(sub, 3, 3)
		h.is("Salma", 2, "people 1")
		rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), sub)
		h.must(err)
		want(t, "kept", fmt.Sprint(len(rec.Revisions[0].Kept), len(rec.Revisions[1].Kept), len(rec.Revisions[2].Kept)), "0 2 0")
	})
}

// Two people correct one record at the same time. The second correction waits until somebody has settled
// which one counts, and its changes to lists wait with it.
func TestListsOfConflict(t *testing.T) {
	households(t, func(h *household) {
		karim, tuli := id.Random(), id.Random()
		sub := h.arrives(h.version, h.xml("uuid:1", "", `create="" update=""`, "Rina"))
		correct := h.xml("uuid:web", "uuid:1", `create="" update=""`, "Rina")
		_, err := h.svc.Correct(ctx, h.scope(h.manager, authz.SubmissionEdit), sub, data.Correction{XML: []byte(correct), Reason: "Checked"}, data.Origin{})
		h.must(err)
		want(t, "second", h.sends(h.change("uuid:2", "uuid:1", 1, "Salma", karim), "", "accepted conflict"), sub)
		want(t, "third", h.sends(h.change("uuid:3", "uuid:1", 1, "Selina", tuli), "", "accepted conflict"), sub)
		next := h.arrives(h.version, h.change("uuid:next", "", 2, "Mina"))
		h.is("Rina", 1, "people 0")
		h.dealtWith(sub, false)
		h.heard(next)
		h.settle(sub, 3, 4)
		h.is("Mina", 3, "people 1")
		h.dealtWith(sub, true)
		want(t, "heard", h.heard(next), true)

		// Whoever keeps what is there drops the changes of the other.
		want(t, "fourth", h.sends(h.change("uuid:4", "uuid:1", 3, "Hasan", id.Random()), "", "accepted conflict"), sub)
		h.dealtWith(sub, false)
		h.settle(sub, 3, 5)
		h.is("Mina", 3, "people 1")
		h.dealtWith(sub, true)
	})
}

// The correction of a record that is held back waits like the record. Accepting it is as if it had never
// been held back.
func TestListsOfCorrectionToHeldRecord(t *testing.T) {
	households(t, func(h *household) {
		karim, tuli := id.Random(), id.Random()
		sub := h.sends(h.change("uuid:1", "", 1, "Salma", karim), "hash_conflict", "quarantined hash_conflict")
		want(t, "correction", h.sends(h.change("uuid:2", "uuid:1", 1, "Selina", karim, tuli), "", "quarantined hash_conflict"), sub)
		// One that a person has to choose against the second, and then does not.
		want(t, "aside", h.sends(h.change("uuid:3", "uuid:1", 1, "Hasan", id.Random()), "", "accepted conflict"), sub)
		h.settle(sub, 2, 3)
		h.is("Rina", 1, "people 0")
		h.dealtWith(sub, false)
		h.accept(sub)
		h.is("Salma", 2, "people 2")
		h.dealtWith(sub, true)
	})
}

// The correction overtakes its record.
func TestListsOfCorrectionBeforeRecord(t *testing.T) {
	households(t, func(h *household) {
		karim, tuli := id.Random(), id.Random()
		early := h.sends(h.change("uuid:2", "uuid:1", 1, "Selina", karim, tuli), "", "quarantined original_missing")
		next := h.arrives(h.version, h.change("uuid:next", "", 2, "Mina"))
		h.is("Rina", 1, "people 0")
		h.dealtWith(early, false)
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma", karim))
		h.is("Mina", 3, "people 2")
		h.dealtWith(sub, true)
		h.dealtWith(next, true)
		rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), sub)
		h.must(err)
		want(t, "corrections that the list did not take", len(rec.Revisions[0].Kept), 2)
		h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
			var n int64
			err := t.Row(`SELECT COUNT(*) FROM entity_changes WHERE submission_id = ?`, []any{early}, &n)
			want(h.t, "left of the record that was joined", n, 0)
			return err
		}))
	})
}
