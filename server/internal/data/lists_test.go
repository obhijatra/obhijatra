// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func (l *lists) Reviewed(*store.Tx, string, string, authz.Principal) ([]string, error) {
	return nil, nil
}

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
		e, err := h.rowOf(t, "households", h.row)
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

// state is the name in the list, how often the household was changed, whether two people did, and what waits.
func (h *household) state() (state string) {
	h.t.Helper()
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
		e, err := h.rowOf(t, "households", h.row)
		if err != nil {
			return err
		}
		var waiting int64
		err = t.Row(`SELECT COUNT(*) FROM entity_changes WHERE list_id = ? AND entity_id = ? AND state = 'waiting'`, []any{e.List, e.ID}, &waiting)
		state = fmt.Sprintf("%s %d conflict %v waiting %d", e.Data["head_name"], e.Version, e.Conflict, waiting)
		return err
	}))
	return state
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

// corrects does so on the website.
func (h *household) corrects(submission, xml string) {
	h.t.Helper()
	_, err := h.svc.Correct(ctx, h.scope(h.manager, authz.SubmissionEdit), submission, data.Correction{XML: []byte(xml), Reason: "Checked"}, data.Origin{})
	h.must(err)
}

// kept is what a record shows that lists have not taken over, without what the label repeats in households: the
// revision and the two values.
func (h *household) kept(submission string) string {
	h.t.Helper()
	rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), submission)
	h.must(err)
	out := []string{}
	for _, r := range slices.Backward(rec.Revisions) {
		for _, k := range r.Kept {
			if k.Name != "households" || k.Property != "label" {
				out = append(out, fmt.Sprintf("%d %s>%s", r.Rev, k.From, k.To))
			}
		}
	}
	return fmt.Sprint(out)
}

// held is what waits for a person in a list.
func (h *household) held(name string) (list string, held []store.EntityChange) {
	h.t.Helper()
	list = h.listNamed(name)
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) (err error) {
		held, _, err = h.lists.Held(t, h.scope(h.manager, authz.ListRead), list, "")
		return err
	}))
	return list, held
}

// waits checks what waits for a person in a list, and why.
func (h *household) waits(name string, expected ...string) {
	h.t.Helper()
	got := []string{}
	_, held := h.held(name)
	for _, c := range held {
		got = append(got, c.Label+" "+c.Reason)
	}
	want(h.t, "waiting in "+name, got, expected)
}

// carryOut does what waits in a list, from top to bottom.
func (h *household) carryOut(name string) {
	h.t.Helper()
	list, held := h.held(name)
	for _, c := range held {
		_, err := h.lists.ApplyHeld(ctx, h.scope(h.manager, authz.ListEdit), list, c.ID, "", "")
		h.must(err)
	}
}

func (h *household) listNamed(name string) (list string) {
	h.t.Helper()
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
		ls, err := t.Lists([]string{h.project.project}, false)
		for _, l := range ls {
			if l.Name == name {
				list = l.ID
			}
		}
		return err
	}))
	return list
}

// addedByOffice adds a row that belongs to nobody.
func (h *household) addedByOffice(name, head string) string {
	h.t.Helper()
	e, err := h.lists.CreateRow(ctx, h.scope(h.manager, authz.ListEdit), h.listNamed(name), entities.RowNew{Label: head, Data: map[string]string{"head_name": head}}, "")
	h.must(err)
	return e.ID
}

// changedByOffice puts another name into the household, in the list itself.
func (h *household) changedByOffice(head string) {
	h.t.Helper()
	var now store.Entity
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) (err error) {
		now, err = h.rowOf(t, "households", h.row)
		return err
	}))
	_, err := h.lists.ChangeRow(ctx, h.scope(h.manager, authz.ListEdit), h.listNamed("households"), h.row,
		entities.RowChange{Version: now.Version, Label: &head, Data: map[string]string{"head_name": head}}, "")
	h.must(err)
}

// set changes how a list deals with what comes in records.
func (h *household) set(name string, settings store.ListSettings) {
	h.t.Helper()
	h.must(h.lists.ChangeList(ctx, h.scope(h.manager, authz.ListManage), h.listNamed(name), name, settings, ""))
}

// approval has the list of people take new rows only from approved records.
func (h *household) approval() { h.t.Helper(); h.set("people", store.ListSettings{Approval: true}) }

// eachPolicy runs a test with both ways of dealing with two changes to one row.
func eachPolicy(t *testing.T, fn func(h *household, policy string)) {
	for _, policy := range []string{"newest", "review"} {
		t.Run(policy, func(t *testing.T) {
			households(t, func(h *household) {
				h.set("households", store.ListSettings{Conflicts: policy})
				fn(h, policy)
			})
		})
	}
}

// limited is a data manager who sees only some rows.
func (h *household) limited(name string, rows authz.Rows, properties map[string]string) (who authz.Principal) {
	h.t.Helper()
	_, who = testkit.Person(h.t, h.s, name, "", "")
	h.must(h.s.DB.Write(ctx, func(t *store.Tx) error {
		err := t.CreateGrant(store.Grant{ID: id.New(), Account: who.Account, Project: h.project.project, Role: "data-manager", Rows: rows, CreatedAt: 1})
		if err != nil {
			return err
		}
		a, err := t.Account(who.Account)
		if err != nil {
			return err
		}
		a.Properties = properties
		who, err = t.Principal(a, h.s.Clock.Ms())
		return err
	}))
	return who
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

// The same where the revision between them does not name the row: what the website has said of it is not what the
// phone went on from.
func TestListsOfCorrectionThatNamesTheRowAgain(t *testing.T) {
	households(t, func(h *household) {
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma"))
		h.corrects(sub, h.change("uuid:web", "uuid:1", 1, "Hasan"))
		want(t, "without the household", h.sends(h.xml("uuid:2", "uuid:1", `create="" update=""`, "Salma"), "", "accepted conflict"), sub)
		want(t, "with it", h.sends(h.change("uuid:3", "uuid:2", 1, "Hasan"), "", "accepted conflict"), sub)
		h.settle(sub, 4, 4)
		h.is("Salma", 2, "people 0")
		want(t, "kept", h.kept(sub), "[2 Salma>Hasan 4 Salma>Hasan]")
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

// The record does not name the household, and somebody on the website and the phone both add a change to it. The
// phone does not know of the website's, so its next visit does not wait for anything, whichever counts.
func TestVisitAfterCorrectionsOnTheWebsiteAndThePhone(t *testing.T) {
	for _, c := range []struct {
		name, by string
		counts   int64
		want     string
	}{
		{"no branch, the phone's counts", `create="" update="1" baseVersion="1"`, 3, "Mina 3 conflict true waiting 0"},
		{"no branch, the website's counts", `create="" update="1" baseVersion="1"`, 2, "Mina 3 conflict true waiting 0"},
		{"other branch, the phone's counts", `create="" update="1" baseVersion="1" trunkVersion="1" branchId="web"`, 3, "Mina 3 conflict true waiting 0"},
		{"other branch, the website's counts", `create="" update="1" baseVersion="1" trunkVersion="1" branchId="web"`, 2, "Mina 3 conflict true waiting 0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			households(t, func(h *household) {
				sub := h.arrives(h.version, h.xml("uuid:1", "", `create="" update=""`, "Rina"))
				correct := h.xml("uuid:web", "uuid:1", c.by, "Hasan")
				_, err := h.svc.Correct(ctx, h.scope(h.manager, authz.SubmissionEdit), sub, data.Correction{XML: []byte(correct), Reason: "Checked"}, data.Origin{})
				h.must(err)
				want(t, "on the phone", h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "accepted conflict"), sub)
				h.settle(sub, c.counts, 3)
				next := h.arrives(h.version, h.change("uuid:next", "", 2, "Mina"))
				want(t, "the household", h.state(), c.want)
				h.dealtWith(next, true)
			})
		})
	}

	// The record names a wrong household. The phone corrects that twice, each time from the record, because the
	// first correction was put aside. It shows the second one on top of what came from the server.
	for _, order := range []string{"settled before the second correction", "settled after it", "both before the record"} {
		t.Run(order, func(t *testing.T) {
			households(t, func(h *household) {
				right := h.row
				h.row = id.Random()
				h.arrives(h.version, h.xml("uuid:other", "", `create="1" update=""`, "Babu"))
				record := h.change("uuid:1", "", 1, "Babu")
				h.row = right
				first, second := h.change("uuid:2", "uuid:1", 1, "Salma"), strings.ReplaceAll(h.change("uuid:3", "uuid:1", 1, "Salma"), `"b"`, `"c"`)
				var sub string
				if order == "both before the record" {
					h.sends(first, "", "quarantined original_missing")
					h.sends(second, "", "quarantined original_missing")
					sub = h.arrives(h.version, record)
				} else {
					h.must(h.forms.Update(ctx, h.form, forms.Change{Name: "Lists", Status: forms.StatusOpen, Access: forms.AccessProject}, h.designer))
					sub = h.arrives(h.version, record)
					review := func(state string) {
						h.must(h.svc.Review(ctx, h.scope(h.manager, authz.SubmissionReview), sub, 1, state, "Which household?", data.Origin{}))
					}
					review("approved")
					want(t, "put aside", h.sends(first, "", "quarantined edit_not_allowed"), sub)
					if order == "settled before the second correction" {
						h.settle(sub, 1, 2)
					}
					review("has_issues")
					want(t, "once more", h.arrives(h.version, second), sub)
				}
				if order != "settled before the second correction" {
					h.settle(sub, 3, 3)
				}
				h.is("Salma", 2, "people 0")
				h.arrives(h.version, strings.ReplaceAll(h.change("uuid:next", "", 2, "Mina"), `"b"`, `"c"`))
				h.is("Mina", 3, "people 0")
			})
		})
	}
}

// The same when the phone's correction came before the record and counts already, and the two become one record
// only after the correction on the website.
func TestVisitAfterCorrectionThatJoinsACorrectedRecord(t *testing.T) {
	households(t, func(h *household) {
		h.accept(h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "quarantined original_missing"))
		sub := h.sends(h.xml("uuid:1", "", `create="" update=""`, "Rina"), "hash_conflict", "quarantined hash_conflict")
		correct := h.xml("uuid:web", "uuid:1", `create="" update="1" baseVersion="1"`, "Hasan")
		_, err := h.svc.Correct(ctx, h.scope(h.manager, authz.SubmissionEdit), sub, data.Correction{XML: []byte(correct), Reason: "Checked"}, data.Origin{})
		h.must(err)
		h.accept(sub)
		want(h.t, "the household", h.state(), "Selina 2 conflict false waiting 0")
		h.arrives(h.version, h.change("uuid:next", "", 2, "Mina"))
		want(h.t, "after the visit", h.state(), "Mina 3 conflict false waiting 0")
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

// A form says whether its records may make rows or change them. A record that asks for more is stored, and the
// rest of it stays out of the list.
func TestRecordAsksForMoreThanItsForm(t *testing.T) {
	together(t, func(p *project) {
		versions := map[string]string{}
		for _, name := range []string{"entity-new", "entity-change"} {
			p.form = ""
			p.publish(testForm(t, "../../../../conformance/forms/"+name+".xml"))
			versions[name] = p.version
		}
		// sends returns what the history of the record says about lists.
		sends := func(form, row, asks string) string {
			answers := `<name>Mango</name><height>7</height><keep>yes</keep>`
			if form == "entity-change" {
				answers = `<tree>` + row + `</tree><height>9</height>`
			}
			sub := p.arrives(versions[form], fmt.Sprintf(`<data id="%s" version="1">%s<meta><entity dataset="trees" id="%s" %s><label>Mango</label></entity><instanceID>uuid:%s</instanceID></meta></data>`,
				form, answers, row, asks, id.Random()))
			for _, e := range p.get(sub).Events {
				if e.Kind == "list_problems" {
					return strings.ReplaceAll(string(e.Data), " ", "")
				}
			}
			return ""
		}
		stored := func(row string) string {
			var e store.Entity
			err := p.s.DB.Read(ctx, func(t *store.Tx) (err error) {
				e, err = p.rowOf(t, "trees", row)
				return err
			})
			if errors.Is(err, store.ErrNotFound) {
				return "none"
			}
			p.must(err)
			return fmt.Sprint(e.Label, " ", e.Version, " ", e.Data)
		}
		const refused = `{"problems":["not_declared:trees"]}`
		tree, other := id.Random(), id.Random()
		want(t, "no problem", sends("entity-new", tree, `create="1"`), "")
		want(t, "made", stored(tree), "Mango 1 map[height:7 tree_name:Mango]")
		want(t, "update by a form that only makes rows", sends("entity-new", tree, `create="" update="1" baseVersion="1"`), refused)
		want(t, "row", stored(tree), "Mango 1 map[height:7 tree_name:Mango]")
		want(t, "row made by a form that only changes them", sends("entity-change", other, `create="1"`), refused)
		want(t, "row", stored(other), "none")
		// What the form does declare is done.
		want(t, "both", sends("entity-change", tree, `create="1" update="1" baseVersion="1"`), refused)
		want(t, "row", stored(tree), "Mango 2 map[height:9 tree_name:Mango]")
		want(t, "neither", sends("entity-new", other, `create="false"`), "")
		want(t, "row", stored(other), "none")
	})
}

// Whoever sees only some rows of a list cannot reach the others by correcting a record of their own.
func TestCorrectionNamesARowOfOtherPeople(t *testing.T) {
	households(t, func(h *household) {
		limited := h.limited("Rahim Uddin", authz.Rows{Kind: "own"}, nil)
		others := h.row
		var list string
		h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
			e, err := h.rowOf(t, "households", others)
			list = e.List
			return err
		}))
		sees := func() bool {
			err := h.s.DB.Read(ctx, func(t *store.Tx) error {
				_, err := h.lists.Row(t, h.scope(limited, authz.ListRead), list, others)
				return err
			})
			return err == nil
		}
		h.collector = limited
		h.collector.Device = "tablet"
		h.row = id.Random()
		sub := h.arrives(h.version, h.xml("uuid:own", "", `create="1" update=""`, "Rahim"))
		h.row = others
		_, err := h.svc.Correct(ctx, h.scope(limited, authz.SubmissionEdit), sub, data.Correction{XML: []byte(h.change("uuid:corrected", "uuid:own", 1, "Taken")), Reason: "Checked"}, data.Origin{})
		h.must(err)
		h.is("Rina", 1, "people 0")
		want(t, "sees the row", sees(), false)
		want(t, "history", h.events(sub), "list_problems corrected received")
		h.dealtWith(sub, false)

		var held []store.EntityChange
		h.must(h.s.DB.Read(ctx, func(t *store.Tx) (err error) {
			held, _, err = h.lists.Held(t, h.scope(h.manager, authz.ListRead), list, "")
			return err
		}))
		if len(held) != 1 || held[0].Reason != "outside" || held[0].Row != others {
			t.Fatalf("%+v", held)
		}
		_, err = h.lists.ApplyHeld(ctx, h.scope(limited, authz.ListEdit), list, held[0].ID, "", "")
		fails(t, "decided by the same person", err, authz.ErrDenied)
		_, err = h.lists.ApplyHeld(ctx, h.scope(h.manager, authz.ListEdit), list, held[0].ID, "", "")
		h.must(err)
		h.is("Taken", 2, "people 0")
		h.dealtWith(sub, true)
	})
}

// A person let the correction count before its record came. The record then changes nothing that the
// correction has changed, and adds the rows that only the record has. It is the same when a person has to
// let the record count too.
func TestListsOfRecordAfterItsCorrection(t *testing.T) {
	for _, held := range []bool{false, true} {
		t.Run(fmt.Sprint("held back ", held), func(t *testing.T) {
			eachPolicy(t, func(h *household, _ string) {
				t := h.t
				karim, tuli, hasan := id.Random(), id.Random(), id.Random()
				early := h.sends(h.change("uuid:2", "uuid:1", 1, "Selina", karim, tuli), "", "quarantined original_missing")
				h.accept(early)
				h.is("Selina", 2, "people 2")
				record, history := h.change("uuid:1", "", 1, "Salma", karim, hasan), "edited received accepted received"
				var sub string
				if held {
					sub, history = h.sends(record, "hash_conflict", "quarantined hash_conflict"), "edited accepted received accepted received"
					h.is("Selina", 2, "people 2")
					h.dealtWith(sub, false)
					h.accept(sub)
				} else {
					sub = h.arrives(h.version, record)
				}
				h.is("Selina", 2, "people 3")
				h.dealtWith(sub, true)
				want(t, "history", h.events(sub), history)
				rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), sub)
				h.must(err)
				want(t, "counts", rec.CurrentInstance, "uuid:2")
				for _, r := range rec.Revisions {
					want(t, "corrections that the list did not take", len(r.Kept), 0)
				}
				h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
					e, err := h.rowOf(t, "households", h.row)
					h.must(err)
					v, err := t.EntityVersion(e.Key, 2)
					want(h.t, "the row was changed by", v.Submission, sub)
					return err
				}))
				// The phone shows Salma, which the next visit sends back untouched.
				next := h.arrives(h.version, h.change("uuid:next", "", 2, "Salma", id.Random()))
				h.is("Selina", 3, "people 4")
				h.dealtWith(next, true)
			})
		})
	}
}

// A record that is held back can have been corrected twice: by an edit that is held back with it, and by one
// that came first and counts already. What the latter has done stays, and a person chooses between them. Whatever
// they choose, the record says where the list has something else.
func TestListsOfHeldRecordWithTwoCorrections(t *testing.T) {
	for _, website := range []bool{false, true} {
		t.Run(fmt.Sprint("on the website ", website), func(t *testing.T) {
			eachPolicy(t, func(h *household, _ string) {
				for chosen, kept := range map[int64]string{1: "[1 Selina>Salma]", 2: "[2 Selina>Hasan]", 3: "[]"} {
					h.row = id.Random()
					name := func(n int) string { return fmt.Sprintf("uuid:%d of %d", n, chosen) }
					h.arrives(h.version, h.xml(name(0), "", `create="1" update=""`, "Rina"))
					h.accept(h.sends(h.change(name(2), name(1), 1, "Selina"), "", "quarantined original_missing"))
					sub := h.sends(h.change(name(1), "", 1, "Salma"), "hash_conflict", "quarantined hash_conflict")
					if other := h.change(name(3), name(1), 1, "Hasan"); website {
						h.corrects(sub, other)
					} else {
						want(h.t, "the other correction", h.sends(other, "", "quarantined hash_conflict"), sub)
					}
					want(h.t, "the household", h.state(), "Selina 2 conflict false waiting 2")
					h.accept(sub)
					want(h.t, "the household", h.state(), "Selina 2 conflict false waiting 0")
					want(h.t, "before a person has chosen", h.kept(sub), "[2 Selina>Hasan]")
					h.settle(sub, chosen, 3)
					want(h.t, "the household", h.state(), "Selina 2 conflict false waiting 0")
					want(h.t, fmt.Sprint("revision ", chosen, " counts"), h.kept(sub), kept)
					h.dealtWith(sub, true)
				}
			})
		})
	}
}

// The correction that counts was put in the bin and brought back before its record was accepted, so a person has to
// choose. The list has what the correction says, and the record says so if they choose the record.
func TestListsOfRecordWhoseCorrectionWasInTheBin(t *testing.T) {
	for chosen, kept := range map[int64]string{1: "[1 Selina>Salma]", 2: "[]"} {
		t.Run(fmt.Sprint("revision ", chosen, " counts"), func(t *testing.T) {
			eachPolicy(t, func(h *household, _ string) {
				early := h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "quarantined original_missing")
				h.accept(early)
				sub := h.sends(h.change("uuid:1", "", 1, "Salma"), "hash_conflict", "quarantined hash_conflict")
				remove := h.scope(h.manager, authz.SubmissionDelete)
				_, err := h.svc.Delete(ctx, remove, h.form, []string{early}, data.Origin{})
				h.must(err)
				_, err = h.svc.Restore(ctx, remove, h.form, []string{early}, data.Origin{})
				h.must(err)
				h.accept(sub)
				want(h.t, "before a person has chosen", h.kept(sub), "[1 Selina>Salma]")
				h.settle(sub, chosen, 2)
				h.is("Selina", 2, "people 0")
				want(h.t, "kept", h.kept(sub), kept)
			})
		})
	}
}

// The correction that counts already has nothing to do with the household, so the list has it from the record. A
// second correction of the record is an ordinary one: whatever a person chooses, it says what the list did not take.
func TestListsOfTwoCorrectionsOfDifferentRows(t *testing.T) {
	households(t, func(h *household) {
		h.accept(h.sends(h.xml("uuid:2", "uuid:1", `create="" update=""`, "Rina", id.Random()), "", "quarantined original_missing"))
		sub := h.sends(h.change("uuid:1", "", 1, "Salma"), "hash_conflict", "quarantined hash_conflict")
		want(t, "the other correction", h.sends(h.change("uuid:3", "uuid:1", 1, "Hasan"), "", "quarantined hash_conflict"), sub)
		h.accept(sub)
		h.settle(sub, 2, 3)
		h.is("Salma", 2, "people 1")
		want(t, "kept", h.kept(sub), "[2 30> 2 Karim> 2 Karim> 2 Salma>Hasan]")
	})
}

// The same if the record comes while the correction is in the bin, so that both have changed the list. The row is
// marked where both have changed the same. Where the record had left the row as it was, the record says so.
func TestListsOfRecordThatCameWhileItsCorrectionWasInTheBin(t *testing.T) {
	for _, c := range []struct {
		record string
		chosen int64
		row    string
		kept   string
	}{
		{"Salma", 1, "Salma 3 conflict true waiting 0", "[]"},
		{"Salma", 2, "Salma 3 conflict true waiting 0", "[]"},
		{"Rina", 1, "Selina 3 conflict false waiting 0", "[1 Selina>Rina]"},
		{"Rina", 2, "Selina 3 conflict false waiting 0", "[]"},
	} {
		t.Run(fmt.Sprint(c.record, ", revision ", c.chosen, " counts"), func(t *testing.T) {
			households(t, func(h *household) {
				early := h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "quarantined original_missing")
				h.accept(early)
				remove := h.scope(h.manager, authz.SubmissionDelete)
				_, err := h.svc.Delete(ctx, remove, h.form, []string{early}, data.Origin{})
				h.must(err)
				sub := h.arrives(h.version, h.change("uuid:1", "", 1, c.record))
				_, err = h.svc.Restore(ctx, remove, h.form, []string{early}, data.Origin{})
				h.must(err)
				_, err = h.svc.JoinWaiting(ctx)
				h.must(err)
				h.settle(sub, c.chosen, 2)
				want(h.t, "the household", h.state(), c.row)
				want(h.t, "kept", h.kept(sub), c.kept)
			})
		})
	}
}

// A person chooses a revision that does not have a row which another revision has added already.
func TestChosenRevisionDoesNotHaveARow(t *testing.T) {
	households(t, func(h *household) {
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma"))
		h.corrects(sub, h.change("uuid:web", "uuid:1", 1, "Salma", id.Random()))
		want(t, "on the phone", h.sends(h.change("uuid:2", "uuid:1", 1, "Salma"), "", "accepted conflict"), sub)
		h.settle(sub, 2, 3)
		h.is("Salma", 2, "people 1")
		want(t, "with the row", h.kept(sub), "[]")
		want(t, "again", h.sends(h.change("uuid:3", "uuid:1", 1, "Salma"), "", "accepted conflict"), sub)
		h.settle(sub, 3, 4)
		h.is("Salma", 2, "people 1")
		want(t, "without the row", h.kept(sub), "[3 30> 3 Karim> 3 Karim>]")
	})
}

// The correction counts and its change waits for a person or for the approval of the record, and then a person
// chooses another revision. The list takes the change of that one instead.
func TestChosenRevisionTakesTheTurnOfTheOther(t *testing.T) {
	for chosen, name := range map[int64]string{1: "Salma", 2: "Hasan"} {
		t.Run(fmt.Sprint("revision ", chosen, " counts"), func(t *testing.T) {
			households(t, func(h *household) {
				h.approval()
				h.set("households", store.ListSettings{Access: "owner", Conflicts: "newest"})
				h.row = h.addedByOffice("households", "Rina")
				karim := id.Random()
				h.accept(h.sends(h.change("uuid:2", "uuid:1", 1, "Selina", karim), "", "quarantined original_missing"))
				sub := h.sends(h.change("uuid:1", "", 1, "Salma", karim), "hash_conflict", "quarantined hash_conflict")
				want(t, "the other correction", h.sends(h.change("uuid:3", "uuid:1", 1, "Hasan", karim), "", "quarantined hash_conflict"), sub)
				h.accept(sub)
				h.waits("households", "Selina outside")
				h.settle(sub, chosen, 3)
				h.waits("households", name+" outside")
				h.carryOut("households")
				h.is(name, 2, "people 0")
				h.must(h.svc.Review(ctx, h.scope(h.manager, authz.SubmissionReview), sub, chosen, "approved", "", data.Origin{}))
				h.is(name, 2, "people 1")
				h.dealtWith(sub, true)
			})
		})
	}
}

// The phone names the household only in a correction, visits it again, and corrects its record once more. The office
// has corrected the record too, and chooses the last one. What it says of the household gets into the list, although
// the visit showed the same: that came from the correction that does not count.
func TestChosenRevisionBringsWhatAVisitShowedBefore(t *testing.T) {
	for _, c := range []struct {
		name, visit, last, office, next string
		after                           bool
		newest, review                  string
	}{
		{name: "as the correction said", visit: "Selina", last: "Selina", newest: "Selina 3 conflict false"},
		{name: "the visit comes last", visit: "Selina", last: "Selina", after: true, newest: "Selina 3 conflict false"},
		{name: "the visit changed it", visit: "Hasan", last: "Hasan", newest: "Hasan 3 conflict false"},
		{name: "the visit changed it, the last one does not know", visit: "Hasan", last: "Selina", newest: "Hasan 3 conflict false"},
		{name: "the last one changes it", visit: "Selina", last: "Mina", newest: "Mina 3 conflict false"},
		{name: "a newer visit puts it back", visit: "Selina", last: "Selina", next: "Rina", newest: "Rina 4 conflict false"},
		{name: "a newer visit changes it", visit: "Selina", last: "Selina", next: "Hasan", newest: "Hasan 4 conflict false"},
		{name: "a newer visit after another name", visit: "Selina", last: "Mina", next: "Rina", newest: "Rina 4 conflict false"},
		{name: "back to the first name", visit: "Selina", last: "Rina", newest: "Rina 3 conflict false"},
		{name: "back to the first name, and the office", visit: "Selina", last: "Rina", office: "Hasan", newest: "Rina 4 conflict true", review: "Hasan 4 conflict true"},
		{name: "the office changed the row", visit: "Selina", last: "Selina", office: "Hasan", newest: "Selina 4 conflict true", review: "Hasan 4 conflict true"},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachPolicy(t, func(h *household, policy string) {
				nothing := `create="" update=""`
				sub := h.arrives(h.version, h.xml("uuid:1", "", nothing, "Rina"))
				h.corrects(sub, h.xml("uuid:web", "uuid:1", nothing, "Rina"))
				visit := h.change("uuid:next", "", 2, c.visit)
				h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "accepted conflict")
				if !c.after {
					h.arrives(h.version, visit)
				}
				h.sends(h.change("uuid:3", "uuid:2", 3, c.last), "", "accepted conflict")
				if c.office != "" {
					h.changedByOffice(c.office)
				}
				if c.next != "" {
					h.arrives(h.version, h.change("uuid:newer", "", 3, c.next))
				}
				h.settle(sub, 4, 4)
				if c.after {
					h.arrives(h.version, visit)
				}
				end := c.newest
				if policy == "review" && c.review != "" {
					end = c.review
				}
				want(t, "the household", h.state(), end+" waiting 0")
				h.dealtWith(sub, true)
			})
		})
	}
}

// The office puts the first correction aside. The phone hears of it, but goes on showing what it had said as long as a
// visit is on its way, and corrects the record itself once more.
func TestCorrectionMadeFromTheRecordOnceMore(t *testing.T) {
	for _, c := range []struct{ visit, last, office, end string }{
		{"Selina", "Selina", "", "Selina 3 conflict false"},
		{"Hasan", "Selina", "", "Selina 3 conflict false"},
		{"Selina", "Mina", "", "Mina 3 conflict false"},
		{"Selina", "Selina", "Hasan", "Selina 4 conflict true"},
	} {
		t.Run(fmt.Sprint(c.visit, " ", c.last, " ", c.office), func(t *testing.T) {
			households(t, func(h *household) {
				nothing := `create="" update=""`
				sub := h.arrives(h.version, h.xml("uuid:1", "", nothing, "Rina"))
				h.corrects(sub, h.xml("uuid:web", "uuid:1", nothing, "Rina"))
				h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "accepted conflict")
				h.settle(sub, 2, 3)
				h.arrives(h.version, h.change("uuid:next", "", 2, c.visit))
				if c.office != "" {
					h.changedByOffice(c.office)
				}
				h.sends(h.change("uuid:3", "uuid:1", 3, c.last), "", "accepted conflict")
				h.settle(sub, 4, 4)
				want(t, "the household", h.state(), c.end+" waiting 0")
			})
		})
	}
}

// What the chosen correction only repeats is as old as the correction before it. The visits after that are newer, and
// so is what the office has changed in the list since; only what the phone says anew in the last one counts over them.
func TestChosenRevisionRepeatsOrChanges(t *testing.T) {
	for _, c := range []struct{ second, last, end string }{
		{"Selina", "Selina", "Hasan 5 conflict false"},
		{"Mina", "Mina", "Hasan 5 conflict false"},
		{"Selina", "Mina", "Mina 5 conflict true"},
	} {
		t.Run(c.second+" "+c.last, func(t *testing.T) {
			households(t, func(h *household) {
				nothing := `create="" update=""`
				sub := h.arrives(h.version, h.xml("uuid:1", "", nothing, "Rina"))
				h.corrects(sub, h.xml("uuid:web", "uuid:1", nothing, "Rina"))
				h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "accepted conflict")
				h.settle(sub, 2, 3)
				h.arrives(h.version, h.change("uuid:first", "", 2, "Karima"))
				h.sends(h.change("uuid:3", "uuid:2", 3, c.second), "", "accepted conflict")
				h.settle(sub, 2, 4)
				h.arrives(h.version, h.change("uuid:second", "", 3, "Babu"))
				h.changedByOffice("Hasan")
				h.sends(h.change("uuid:4", "uuid:3", 4, c.last), "", "accepted conflict")
				h.settle(sub, 5, 5)
				want(t, "the household", h.state(), c.end+" waiting 0")
			})
		})
	}
}

// The phone corrects a record more than twice before anybody chooses. Each step is what
// a correction (from which one) or a visit (v) says with which version of the row, or a person's choice (s).
func TestLongerLineOfCorrections(t *testing.T) {
	for steps, end := range map[string]string{
		"a r 1 Selina, b a 2 Mina, c b 2 Selina, s 5":                           "Selina 2 conflict false",
		"a r 1 Selina, b a 2 Mina, office Hasan, c b 2 Selina, s 5":             "Selina 3 conflict true",
		"a r 1 Selina, b a 2 Mina, v 2 Selina, c b 3 Selina, s 5":               "Selina 3 conflict false",
		"a r 1 Selina, s 2, v 2 Selina, b r 3 Selina, c b 4 Selina, s 5":        "Selina 3 conflict false",
		"a r 1 Selina, s 2, v 2 Hasan, b r 3 Selina, c b 4 Selina, s 5":         "Selina 3 conflict false",
		"a r 1 Selina, v 2 Selina, b r 3 Selina, v 4 Selina, c b 5 Selina, s 5": "Selina 4 conflict false",
		"a r 1 Selina, s 2, b r 2 Selina, s 2, c r 3 Selina, s 5":               "Selina 2 conflict false",
		"a r 1 Selina, v 2 Hasan, b a 3 Selina, c b 3 Selina, s 5":              "Hasan 3 conflict false",
		"a r 1 Selina, v 2 Hasan, b a 3 Selina, c b 3 Mina, s 4":                "Hasan 3 conflict false",
		"a r 1 Selina, v 2 Hasan, b a 2 Mina, s 2, c r 3 Mina, s 5":             "Mina 3 conflict false",
		"a r 1 Selina, office Hasan, b a 2 Rina, s 4":                           "Rina 3 conflict true",
		"a r 1 Selina, s 2, office Hasan, b a 2 Selina, s 4":                    "Selina 3 conflict true",
		"a r 1 Selina, v 2 Hasan, b a 3 Mina, c b 3 Selina, s 5":                "Selina 3 conflict false",
		"a r 1 Selina, s 2, v 2 Hasan, office Mina, b r 3 Hasan, s 4":           "Mina 4 conflict false",
		"v 1 Hasan, a r 1 Selina, b a 2 Selina, s 4":                            "Selina 3 conflict true",
	} {
		t.Run(steps, func(t *testing.T) {
			households(t, func(h *household) {
				nothing := `create="" update=""`
				says := func(instance, replaces, base, head string) string {
					return h.xml(instance, replaces, fmt.Sprintf(`create="" update="1" baseVersion="%s" trunkVersion="1" branchId="b"`, base), head)
				}
				sub, newest := h.arrives(h.version, h.xml("uuid:r", "", nothing, "Rina")), int64(2)
				h.corrects(sub, h.xml("uuid:web", "uuid:r", nothing, "Rina"))
				for _, step := range strings.Split(steps, ", ") {
					switch f := strings.Fields(step); f[0] {
					case "office":
						h.changedByOffice(f[1])
					case "s":
						h.settle(sub, int64(f[1][0]-'0'), newest)
					case "v":
						h.arrives(h.version, says("uuid:visit"+f[1], "", f[1], f[2]))
					default:
						newest++
						h.sends(says("uuid:"+f[0], "uuid:"+f[1], f[2], f[3]), "", "accepted conflict")
					}
				}
				want(t, "the household", h.state(), end+" waiting 0")
				want(t, "kept", h.kept(sub), "[]")
			})
		})
	}
}

// The first visit changed the household, but waits for its film. What the phone has said since is newer.
func TestVisitComesAfterTheChosenRevision(t *testing.T) {
	eachPolicy(t, func(h *household, _ string) {
		nothing := `create="" update=""`
		sub := h.arrives(h.version, h.xml("uuid:1", "", nothing, "Rina"))
		h.corrects(sub, h.xml("uuid:web", "uuid:1", nothing, "Rina"))
		h.sends(h.change("uuid:2", "uuid:1", 2, "Rina"), "", "accepted conflict")
		h.arrives(h.version, h.change("uuid:second", "", 3, "Rina"))
		h.sends(h.change("uuid:3", "uuid:2", 4, "Rina"), "", "accepted conflict")
		h.settle(sub, 4, 4)
		h.arrives(h.version, h.change("uuid:first", "", 1, "Mina"))
		want(h.t, "the household", h.state(), "Rina 4 conflict false waiting 0")
		h.dealtWith(sub, true)
	})
}

// The correction counts, but a person has to decide in the list about what it changes there. They are not asked
// about what the record says when that comes: the correction has taken its place.
func TestListsOfRecordWhoseCorrectionWaitsForAPerson(t *testing.T) {
	for reason, end := range map[string]string{"outside": "Selina 2 conflict false waiting 0", "exists": "Selina 2 conflict true waiting 0", "deleted": ""} {
		t.Run(reason, func(t *testing.T) {
			households(t, func(h *household) {
				asks := `create="" update="1" baseVersion="1" trunkVersion="1" branchId="b"`
				switch reason {
				case "outside":
					h.set("households", store.ListSettings{Access: "owner", Conflicts: "newest"})
					h.row = h.addedByOffice("households", "Rina")
				case "exists":
					asks = `create="1" update=""`
				case "deleted":
					h.must(h.lists.DeleteRow(ctx, h.scope(h.manager, authz.ListEdit), h.listNamed("households"), h.row, ""))
				}
				h.accept(h.sends(h.xml("uuid:2", "uuid:1", asks, "Selina"), "", "quarantined original_missing"))
				sub := h.arrives(h.version, h.xml("uuid:1", "", asks, "Salma"))
				h.waits("households", "Selina "+reason)
				h.dealtWith(sub, false)
				if end == "" {
					return
				}
				h.carryOut("households")
				want(h.t, "the household", h.state(), end)
				h.dealtWith(sub, true)
			})
		})
	}
}

// The record and its correction wait for an earlier visit, and a person decides about the correction in the list.
// When the visit comes, the record's turn has come if the correction was dropped, and is over if it was carried out.
func TestListsOfRecordWhoseCorrectionWasDecidedAbout(t *testing.T) {
	for _, dropped := range []bool{true, false} {
		t.Run(fmt.Sprint("dropped ", dropped), func(t *testing.T) {
			eachPolicy(t, func(h *household, _ string) {
				h.accept(h.sends(h.change("uuid:2", "uuid:1", 2, "Selina"), "", "quarantined original_missing"))
				sub := h.arrives(h.version, h.change("uuid:1", "", 2, "Salma"))
				h.waits("households", "Selina earlier", "Salma earlier")
				list, held := h.held("households")
				end := "Salma"
				if edit := h.scope(h.manager, authz.ListEdit); dropped {
					h.must(h.lists.DropHeld(ctx, edit, list, held[0].ID, ""))
				} else {
					end = "Selina"
					_, err := h.lists.ApplyHeld(ctx, edit, list, held[0].ID, "", "")
					h.must(err)
				}
				h.waits("households", "Salma earlier")
				h.arrives(h.version, h.change("uuid:first", "", 1, "Babu"))
				h.is(end, 3, "people 0")
				want(h.t, "kept", h.kept(sub), "[]")
				h.dealtWith(sub, true)
			})
		})
	}
}

// The next visit comes when the correction counts already and its record is still on the phone. The phone shows
// what the record says, which nobody here knows. So the visit may undo the correction without meaning to, and
// a person has to look.
func TestVisitBetweenCorrectionAndItsRecord(t *testing.T) {
	households(t, func(h *household) {
		row := func(what string, wanted string, clashes ...store.Clash) {
			t.Helper()
			h.must(h.s.DB.Read(ctx, func(tx *store.Tx) error {
				e, err := h.rowOf(tx, "households", h.row)
				if err != nil {
					return err
				}
				v, err := tx.EntityVersion(e.Key, e.Version)
				want(t, what, fmt.Sprint(e.Label, " ", e.Version, " ", e.Conflict, " ", v.Clashes), wanted+" "+fmt.Sprint(clashes))
				return err
			}))
		}
		h.accept(h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "quarantined original_missing"))
		h.arrives(h.version, h.change("uuid:next", "", 2, "Salma"))
		both := []store.Clash{{Property: "head_name", Stored: "Selina", Arrived: "Salma"}, {Property: "label", Stored: "Selina", Arrived: "Salma"}}
		row("changed row", "Salma 3 true", both...)
		h.arrives(h.version, h.change("uuid:1", "", 1, "Salma"))
		row("changed row, once all is here", "Salma 3 true", both...)

		h.row = id.Random()
		h.accept(h.sends(h.xml("uuid:12", "uuid:11", `create="1" update=""`, "Selina"), "", "quarantined original_missing"))
		visit := func(instance string, base int, head string) {
			h.arrives(h.version, h.xml(instance, "", fmt.Sprintf(`create="" update="1" baseVersion="%d" trunkVersion="" branchId="m"`, base), head))
		}
		visit("uuid:13", 1, "Salma")
		row("new row", "Salma 2 true", both...)
		// Now the phone's own word is known.
		visit("uuid:14", 2, "Mina")
		row("new row, changed again", "Mina 3 true")
	})
}

// A person has refused the correction, so nobody else has changed the row and there is nothing to look at. The
// record goes on being unknown until it arrives, so all that the visit says counts as changed, also what the
// refused correction has said.
func TestVisitAfterRefusedCorrection(t *testing.T) {
	eachPolicy(t, func(h *household, _ string) {
		n := 0
		for _, c := range []struct{ visit, want string }{
			{"Mina", "Mina 3 conflict false waiting 0"},
			{"Selina", "Selina 3 conflict false waiting 0"}, // as the refused correction
			{"Salma", "Salma 3 conflict false waiting 0"},   // as the record
			{"Rina", "Rina 3 conflict false waiting 0"},     // as the list
		} {
			for _, visitFirst := range []bool{false, true} {
				n++
				h.row = id.Random()
				h.arrives(h.version, h.xml(fmt.Sprint("uuid:made ", n), "", `create="1" update=""`, "Rina"))
				record, correction := fmt.Sprint("uuid:record ", n), fmt.Sprint("uuid:correction ", n)
				visit := func() { h.arrives(h.version, h.change(fmt.Sprint("uuid:visit ", n), "", 2, c.visit)) }
				early := h.sends(h.change(correction, record, 1, "Selina"), "", "quarantined original_missing")
				if visitFirst {
					visit()
					want(h.t, "before the refusal", h.state(), "Rina 1 conflict false waiting 2")
				}
				h.refuse(early)
				if !visitFirst {
					visit()
				}
				h.arrives(h.version, h.change(record, "", 1, "Salma"))
				want(h.t, fmt.Sprintf("visit %s, before the refusal: %v", c.visit, visitFirst), h.state(), c.want)
			}
		}
	})
}

// The phone visits a household, makes a record of it, corrects that and visits it again. The first visit comes
// last, because of a video, and the correction before the record, so that a person lets it count. However the
// others come, the list ends as if all had come in their order.
func TestVisitBeforeRecordComesAfterItsCorrection(t *testing.T) {
	eachPolicy(t, func(h *household, _ string) {
		for n, order := range []string{"record last first", "record first last", "last record first", "in order"} {
			h.row = id.Random()
			name := func(what string) string { return fmt.Sprint("uuid:", what, " ", n) }
			h.arrives(h.version, h.xml(name("made"), "", `create="1" update=""`, "Rina"))
			sends := map[string]func(){
				"first":  func() { h.arrives(h.version, h.change(name("first"), "", 1, "Babu")) },
				"record": func() { h.arrives(h.version, h.change(name("record"), "", 2, "Salma")) },
				"last":   func() { h.arrives(h.version, h.change(name("last"), "", 3, "Mina")) },
			}
			correction := h.change(name("correction"), name("record"), 2, "Selina")
			if order == "in order" {
				sends["first"]()
				sends["record"]()
				h.arrives(h.version, correction)
				sends["last"]()
			} else {
				h.accept(h.sends(correction, "", "quarantined original_missing"))
				before, after, _ := strings.Cut(order, "first")
				for _, what := range strings.Fields(before) {
					sends[what]()
				}
				// All wait for the first visit.
				want(h.t, order, h.state(), fmt.Sprint("Rina 1 conflict false waiting ", 1+len(strings.Fields(before))))
				sends["first"]()
				for _, what := range strings.Fields(after) {
					sends[what]()
				}
			}
			want(h.t, order, h.state(), "Mina 4 conflict false waiting 0")
		}
	})
}

// The same where new rows need an approved record: people approve what counts, not what it was before.
func TestApprovalOfRecordAfterItsCorrection(t *testing.T) {
	households(t, func(h *household) {
		h.approval()
		early := h.sends(h.change("uuid:2", "uuid:1", 1, "Selina", id.Random()), "", "quarantined original_missing")
		h.accept(early)
		h.is("Selina", 2, "people 0")
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma", id.Random()))
		h.dealtWith(sub, false)
		h.must(h.svc.Review(ctx, h.scope(h.manager, authz.SubmissionReview), sub, 2, "approved", "", data.Origin{}))
		h.is("Selina", 2, "people 1")
		h.dealtWith(sub, true)
	})
}

// A record that is held back, with its correction, names a new row in both. Whichever counts when a person accepts
// the record, its row waits for the approval.
func TestApprovalOfHeldRecordAndItsCorrections(t *testing.T) {
	for chosen, name := range map[int64]string{1: "Karim", 2: "Karima"} {
		t.Run(name, func(t *testing.T) {
			households(t, func(h *household) {
				h.approval()
				karim := id.Random()
				sub := h.sends(h.change("uuid:1", "", 1, "Salma", karim), "hash_conflict", "quarantined hash_conflict")
				correction := strings.ReplaceAll(h.change("uuid:2", "uuid:1", 1, "Salma", karim), "Karim", "Karima")
				want(t, "correction", h.sends(correction, "", "quarantined hash_conflict"), sub)
				want(t, "aside", h.sends(h.change("uuid:3", "uuid:1", 1, "Hasan"), "", "accepted conflict"), sub)
				h.settle(sub, chosen, 3)
				h.accept(sub)
				h.waits("people", name+" approval")
				h.must(h.svc.Review(ctx, h.scope(h.manager, authz.SubmissionReview), sub, chosen, "approved", "", data.Origin{}))
				h.is("Salma", 2, "people 1")
				h.dealtWith(sub, true)
			})
		})
	}
}

// A data manager who sees the records of one area corrects one, and may not change the list of people, which has
// no area. The new person comes into the list all the same when the record is approved.
func TestApprovalOfRecordCorrectedByLimitedPerson(t *testing.T) {
	households(t, func(h *household) {
		h.approval()
		karim := id.Random()
		sub := h.arrives(h.version, h.change("uuid:1", "", 1, "Salma", karim))
		limited := h.limited("Rahim Uddin", authz.Rows{Kind: "match", Field: "head", Property: "area"}, map[string]string{"area": "Salma"})
		_, err := h.svc.Correct(ctx, h.scope(limited, authz.SubmissionEdit), sub, data.Correction{XML: []byte(strings.ReplaceAll(h.change("uuid:2", "uuid:1", 1, "Salma", karim), "Karim", "Karima")), Reason: "Checked"}, data.Origin{})
		h.must(err)
		h.is("Salma", 2, "people 0")
		want(t, "history", h.events(sub), "corrected received")
		h.dealtWith(sub, false)
		h.must(h.svc.Review(ctx, h.scope(h.manager, authz.SubmissionReview), sub, 2, "approved", "", data.Origin{}))
		h.is("Salma", 2, "people 1")
		h.dealtWith(sub, true)
	})
}
