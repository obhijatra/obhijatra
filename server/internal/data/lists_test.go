// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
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

// set changes how a list deals with what comes in records.
func (h *household) set(name string, settings store.ListSettings) {
	h.t.Helper()
	list := ""
	h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
		ls, err := t.Lists([]string{h.project.project}, false)
		for _, l := range ls {
			if l.Name == name {
				list = l.ID
			}
		}
		return err
	}))
	h.must(h.lists.ChangeList(ctx, h.scope(h.manager, authz.ListManage), list, name, settings, ""))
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
// that came first and counts already. What the latter has done stays, and a person chooses between them.
func TestListsOfHeldRecordWithTwoCorrections(t *testing.T) {
	eachPolicy(t, func(h *household, _ string) {
		h.accept(h.sends(h.change("uuid:2", "uuid:1", 1, "Selina"), "", "quarantined original_missing"))
		sub := h.sends(h.change("uuid:1", "", 1, "Salma"), "hash_conflict", "quarantined hash_conflict")
		want(h.t, "the other correction", h.sends(h.change("uuid:3", "uuid:1", 1, "Hasan"), "", "quarantined hash_conflict"), sub)
		want(h.t, "the household", h.state(), "Selina 2 conflict false waiting 2")
		h.accept(sub)
		want(h.t, "the household", h.state(), "Selina 2 conflict false waiting 0")
	})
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
