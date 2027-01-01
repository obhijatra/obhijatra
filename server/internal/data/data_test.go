// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

var ctx = context.Background()

// lists remembers what records asked of shared lists, first those that waited for a person's word.
type lists struct {
	mu       sync.Mutex
	got      []string
	problems []string
	waiting  []askedOfList
	// fail is what goes wrong when a revision finds its record.
	fail func() error
}

type askedOfList struct {
	submission string
	rev        int64
	row        string
}

func (l *lists) Apply(_ *store.Tx, _ string, changes []xform.EntityChange, from entities.Source) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if from.Submission == "" || from.Rev == 0 {
		return nil, errors.New("no submission")
	}
	if len(changes) == 0 {
		return nil, nil
	}
	for _, c := range changes {
		if from.Waits {
			l.waiting = append(l.waiting, askedOfList{from.Submission, from.Rev, c.ID})
			continue
		}
		l.got = append(l.got, c.ID)
	}
	if from.Waits {
		return nil, nil
	}
	return l.problems, nil
}

func (l *lists) Accept(_ *store.Tx, submission string, revs []int64) ([]string, error) {
	n := len(l.got)
	l.take(func(w askedOfList) bool { return w.submission == submission && slices.Contains(revs, w.rev) }, func(w askedOfList) { l.got = append(l.got, w.row) })
	if len(l.got) == n {
		return nil, nil
	}
	return l.problems, nil
}

func (l *lists) AcceptLate(t *store.Tx, submission string, revs []int64, _ int64) ([]string, error) {
	return l.Accept(t, submission, revs)
}

func (l *lists) Refuse(*store.Tx, string) error { return nil }

func (l *lists) Moved(_ *store.Tx, from string, rev int64, into string, as int64) error {
	if l.fail != nil {
		return l.fail()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, w := range l.waiting {
		if w.submission == from && w.rev == rev {
			l.waiting[i].submission, l.waiting[i].rev = into, as
		}
	}
	slices.SortStableFunc(l.waiting, func(a, b askedOfList) int { return cmp.Compare(a.rev, b.rev) }) // the order for Accept
	return nil
}

func (l *lists) Settle(_ *store.Tx, submission string, _ int64, lost []int64) error {
	l.take(func(w askedOfList) bool { return w.submission == submission && slices.Contains(lost, w.rev) }, func(askedOfList) {})
	return nil
}

func (l *lists) Purge(_ *store.Tx, submission string) error {
	l.take(func(w askedOfList) bool { return w.submission == submission }, func(askedOfList) {})
	return nil
}

func (l *lists) take(which func(askedOfList) bool, each func(askedOfList)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, w := range l.waiting {
		if which(w) {
			each(w)
		}
	}
	l.waiting = slices.DeleteFunc(l.waiting, which)
}

// world is a project with one form, a collector and people with other roles.
type world struct {
	t         *testing.T
	s         *site.Site
	clk       *testkit.Clock
	svc       data.Service
	lists     *lists
	project   string
	form      store.Form
	version   store.FormVersion
	schema    *xform.Schema
	collector authz.Principal
	manager   authz.Principal
}

func newWorld(t *testing.T, s *site.Site, c *testkit.Clock, settings string) *world {
	w := &world{t: t, s: s, clk: c, lists: &lists{}, schema: datatest.Household()}
	w.svc = data.New(s)
	w.svc.Read, w.svc.Lists = datatest.ReadJSON, w.lists
	w.project = testkit.Project(t, s, "Water")
	w.form = datatest.Form(t, s, w.project, "household", settings)
	w.version = datatest.Version(t, s, w.form, w.schema)
	_, w.collector = testkit.Person(t, s, "Karim Ali", "collector", w.project)
	_, w.manager = testkit.Person(t, s, "Mina Roy", "data-manager", w.project)
	return w
}

var rec = datatest.Record

func (w *world) incoming(who authz.Principal, r *xform.Record, files ...data.File) data.Incoming {
	return datatest.Incoming(who, w.form, w.version, w.schema, r, files...)
}

func (w *world) receive(who authz.Principal, in data.Incoming) data.Outcome {
	w.t.Helper()
	return datatest.Receive(w.t, w.svc, who, in)
}

// send receives a record and checks what the receipt says, written "status reason".
func (w *world) send(who authz.Principal, r *xform.Record, want string, files ...data.File) string {
	w.t.Helper()
	return w.sendFrom("device", who, r, want, files...)
}

func (w *world) sendFrom(source string, who authz.Principal, r *xform.Record, want string, files ...data.File) string {
	w.t.Helper()
	in := w.incoming(who, r, files...)
	in.Source = source
	out := w.receive(who, in)
	if got := strings.TrimSpace(out.Status + " " + out.Reason); got != want {
		w.t.Fatalf("%s: %q, want %q", r.Instance, got, want)
	}
	return out.Submission
}

func (w *world) file(name, content string) data.File {
	w.t.Helper()
	return datatest.File(w.t, w.s, name, "image/jpeg", content)
}

func (w *world) scope(who authz.Principal, c authz.Cap) authz.Scope {
	w.t.Helper()
	sc, err := authz.Decide(who, c, w.project)
	if err != nil {
		w.t.Fatal(err)
	}
	return sc
}

func (w *world) get(id string) data.Record {
	w.t.Helper()
	r, err := w.svc.Get(ctx, w.scope(w.manager, authz.SubmissionRead), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

// device returns the pull item of a record as text, or "gone".
func (w *world) device(who authz.Principal, submission string) string {
	w.t.Helper()
	out := "gone"
	err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
		i, ok, err := w.svc.ForDevice(tx, who, submission)
		if err != nil || !ok {
			return err
		}
		out = fmt.Sprintf("%s %s %q rev %d edit %v", i.Instance, i.State, i.Note, i.Revision, i.MayEdit)
		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

// change returns the last change recorded for devices, as "op account", or "".
func (w *world) change(submission string) string {
	w.t.Helper()
	var op, project, account string
	err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
		return tx.Row(`SELECT op, project_id, account_id FROM changes WHERE kind = 'submission' AND object_id = ?`, []any{submission}, &op, &project, &account)
	})
	if errors.Is(err, store.ErrNotFound) {
		return ""
	}
	if err != nil || project != "" || account == "" {
		w.t.Fatalf("change for %q %q: %v", project, account, err)
	}
	return op
}

func (w *world) events(id string) string {
	w.t.Helper()
	var kinds []string
	for _, e := range w.get(id).Events {
		kinds = append(kinds, e.Kind)
	}
	return strings.Join(kinds, " ")
}

// say puts values next to each other with a space between.
func say(values ...any) string { return strings.TrimSuffix(fmt.Sprintln(values...), "\n") }

func want(t *testing.T, what string, got, want any) {
	t.Helper()
	if say(got) != fmt.Sprint(want) {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func fails(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: %v, want %v", what, err, want)
	}
}

func each(t *testing.T, settings string, fn func(*world)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(newWorld(t, s, c, settings)) })
}

func TestReceiveOnce(t *testing.T) {
	each(t, "", func(w *world) {
		photo := w.file("a.jpg", "photo")
		r := rec("uuid:1", "", `{"name":"Rina","visit":{"age":41}}`)
		r.Files = []string{"a.jpg", "b.jpg"}
		r.Entities = []xform.EntityChange{{List: "homes", ID: "h1", Create: true}}
		first := w.sendFrom("openrosa", w.collector, r, "accepted", photo)
		got := w.get(first)
		want(w.t, "title", got.Title, "Visit uuid:1")
		want(w.t, "collector", got.Collector, "Karim Ali")
		want(w.t, "files missing", got.FilesMissing, 1)
		want(w.t, "changes to lists", w.lists.got, []string{"h1"})
		want(w.t, "completed without a time from the device", got.CompletedAt, got.ReceivedAt)
		want(w.t, "the person's other devices hear of it", w.change(first), "put")
		for at, n := range map[int64]int{got.ReceivedAt - 1: 1, got.ReceivedAt: 1, got.ReceivedAt + 1: 0} {
			var since int
			err := w.s.DB.Read(ctx, func(t *store.Tx) (err error) { since, err = t.RecordsSince(at); return err })
			want(w.t, "records that somebody would lose who goes back", fmt.Sprint(since, err), fmt.Sprint(n, nil))
		}

		// The same again, with another file on its way later, and one that no answer names.
		want(w.t, "same record", w.sendFrom("openrosa", w.collector, r, "duplicate", photo), first)
		w.sendFrom("openrosa", w.collector, r, "duplicate", photo, w.file("b.jpg", "second"), w.file("left over.jpg", "x"))
		got = w.get(first)
		want(w.t, "files missing after the second", got.FilesMissing, 0)
		want(w.t, "files", len(got.Files), 3)
		want(w.t, "changes to lists happen once", w.lists.got, []string{"h1"})

		// The same name for something else.
		w.sendFrom("openrosa", w.collector, r, "rejected hash_conflict", w.file("a.jpg", "another photo"))
		other := rec("uuid:1", "", `{"name":"Someone else"}`)
		w.send(w.collector, other, "rejected hash_conflict")
		want(w.t, "answers", string(w.get(first).Revisions[0].ContentSHA) != "" && len(w.get(first).Revisions) == 1, true)

		// A stranger who sends the very same bytes learns nothing and adds nothing. Were that taken for a success,
		// their app would delete the file.
		w.sendFrom("openrosa", w.manager, r, "duplicate", photo)
		w.sendFrom("openrosa", w.manager, r, "rejected hash_conflict", photo, w.file("c.jpg", "third"))
		want(w.t, "files", len(w.get(first).Files), 3)
	})
}

// TestSamePlainContent: a device sends a record whole, so what counts is the record and the set of
// names and contents of its files. How it was sealed, the types and the order do not matter.
func TestSamePlainContent(t *testing.T) {
	each(t, "", func(w *world) {
		one, two := w.file("a.jpg", "one"), w.file("\u099b\u09ac\u09bf.jpg", "two")
		r := rec("uuid:1", "", `{"name":"Rina"}`)
		r.Files = []string{one.Name, two.Name}
		first := w.send(w.collector, r, "accepted", one, two)
		typed := one
		typed.Type = "application/octet-stream"
		want(w.t, "in another order", w.send(w.collector, r, "duplicate", two, typed), first)
		renamed, other := one, w.file(one.Name, "another")
		renamed.Name = "b.jpg"
		w.send(w.collector, r, "rejected hash_conflict", one)
		w.send(w.collector, r, "rejected hash_conflict", one, two, w.file("c.jpg", "three"))
		w.send(w.collector, r, "rejected hash_conflict", renamed, two)
		w.send(w.collector, r, "rejected hash_conflict", other, two)
		want(w.t, "files", len(w.get(first).Files), 2)
	})
}

func TestReceiveRefusesBadNames(t *testing.T) {
	each(t, "", func(w *world) {
		for i, names := range [][]string{{"../../etc/passwd"}, {`a\b`}, {".hidden"}, {""}, {"a\x00"}, {"a.jpg", "A.JPG"}, {strings.Repeat("x", 201)}} {
			r := rec(fmt.Sprintf("uuid:%d", i), "", `{}`)
			var files []data.File
			for _, n := range names {
				files = append(files, w.file(n, "x"))
			}
			w.send(w.collector, r, "rejected cannot_open", files...)
		}
		w.send(w.collector, rec(strings.Repeat("u", 300), "", `{}`), "rejected cannot_open")
	})
}

func TestReceiveNeedsTheFile(t *testing.T) {
	each(t, "", func(w *world) {
		f := w.file("a.jpg", "photo")
		if _, err := w.s.Blobs.DeleteUnused(f.SHA, 0); err != nil {
			w.t.Fatal(err)
		}
		err := w.s.DB.Write(ctx, func(tx *store.Tx) error {
			_, err := w.svc.Receive(tx, w.collector, w.incoming(w.collector, rec("uuid:1", "", `{}`), f))
			return err
		})
		if err == nil {
			w.t.Fatal("a record was stored without its file")
		}
	})
}

func TestReceiveAtTheSameTime(t *testing.T) {
	each(t, "", func(w *world) {
		r := rec("uuid:1", "", `{"name":"Rina"}`)
		var wg sync.WaitGroup
		var mu sync.Mutex
		counts := map[string]int{}
		for range 12 {
			wg.Go(func() {
				var out data.Outcome
				err := w.s.DB.Write(ctx, func(tx *store.Tx) (err error) {
					out, err = w.svc.Receive(tx, w.collector, w.incoming(w.collector, r))
					return err
				})
				if err != nil {
					w.t.Error(err)
				}
				mu.Lock()
				counts[out.Status]++
				mu.Unlock()
			})
		}
		wg.Wait()
		want(w.t, "outcomes", counts, map[string]int{"accepted": 1, "duplicate": 11})
	})
}

func TestQuarantine(t *testing.T) {
	each(t, "", func(w *world) {
		held := func(instance string) string {
			r := rec(instance, "", `{"name":"Rina"}`)
			r.Entities = []xform.EntityChange{{List: "homes", ID: instance}}
			in := w.incoming(w.collector, r)
			in.Quarantine = "no_access"
			out := w.receive(w.collector, in)
			want(w.t, "outcome", out.Status+" "+out.Reason, "quarantined no_access")
			return out.Submission
		}
		a, b := held("uuid:a"), held("uuid:b")
		review := w.scope(w.manager, authz.SubmissionReview)
		list := func(sel data.RecordSelection) string {
			p, err := w.svc.List(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, data.RecordQuery{RecordSelection: sel, Sort: "@title"})
			if err != nil {
				w.t.Fatal(err)
			}
			var out []string
			for _, r := range p.Rows {
				out = append(out, r.CurrentInstance)
			}
			return strings.Join(out, " ")
		}
		want(w.t, "normal list", list(data.RecordSelection{}), "")
		want(w.t, "held back", list(data.RecordSelection{Quarantined: "only"}), "uuid:a uuid:b")
		want(w.t, "lists", len(w.lists.got), 0)
		fails(w.t, "review before accepting", w.svc.Review(ctx, review, a, 1, "approved", "", data.Origin{}), data.ErrHeld)
		if err := w.svc.Accept(ctx, review, a, "He was allowed on that day", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		fails(w.t, "accept twice", w.svc.Accept(ctx, review, a, "", data.Origin{}), data.ErrNotHeld)
		want(w.t, "lists", w.lists.got, []string{"uuid:a"})
		want(w.t, "normal list", list(data.RecordSelection{}), "uuid:a")
		want(w.t, "device", w.change(a), "put")

		if err := w.svc.Refuse(ctx, review, b, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "lists", w.lists.got, []string{"uuid:a"})
		want(w.t, "held back", list(data.RecordSelection{Quarantined: "only"}), "")
		want(w.t, "device learns of the refusal", w.device(w.collector, b), `uuid:b rejected "" rev 1 edit false`)
		// Taking it out of the bin does not make it count.
		if _, err := w.svc.Restore(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, []string{b}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "held back", list(data.RecordSelection{Quarantined: "only"}), "uuid:b")
		if err := w.svc.Accept(ctx, review, b, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "state after all", w.get(b).Review, "received")

		// A record that is not what its manifest says, and one that could not be read.
		in := w.incoming(w.collector, rec("uuid:c", "", `{}`))
		in.Instance = "uuid:d"
		want(w.t, "mismatch", w.receive(w.collector, in).Reason, data.ReasonMismatch)
		in = w.incoming(w.collector, rec("uuid:e", "", `{}`))
		in.Record = nil
		out := w.receive(w.collector, in)
		want(w.t, "unreadable", out.Reason, data.ReasonUnreadable)
		if err := w.svc.Accept(ctx, review, out.Submission, "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
	})
}

func TestEditByCollector(t *testing.T) {
	each(t, "", func(w *world) {
		review := w.scope(w.manager, authz.SubmissionReview)
		sub := w.send(w.collector, rec("uuid:1", "", `{"name":"Rina","visit":{"age":41}}`), "accepted")
		// Not asked for: kept for a person to look at, and the record stays as it is.
		w.send(w.collector, rec("uuid:x", "uuid:1", `{"name":"Changed"}`), "quarantined edit_not_allowed")
		got := w.get(sub)
		want(w.t, "state", say(got.CurrentInstance, got.Rev, got.Conflict), "uuid:1 1 true")
		if err := w.svc.Settle(ctx, review, sub, 1, 2, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}

		if err := w.svc.Review(ctx, review, sub, 1, "has_issues", "Age looks wrong", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		// The correction asked for is one of the record that counts, not of the one put aside. That one is
		// here too, so the number says 2.
		want(w.t, "device", w.device(w.collector, sub), `uuid:1 has_issues "Age looks wrong" rev 2 edit true`)
		want(w.t, "another person's device", w.device(w.manager, sub), "gone")

		e := rec("uuid:2", "uuid:1", `{"name":"Rina","visit":{"age":14}}`)
		want(w.t, "same record", w.send(w.collector, e, "accepted"), sub)
		got = w.get(sub)
		want(w.t, "state", say(got.CurrentInstance, got.RootInstance, got.Rev, got.Review), "uuid:2 uuid:1 3 received")
		want(w.t, "device", w.device(w.collector, sub), `uuid:2 received "" rev 3 edit false`)
		want(w.t, "sent again", w.send(w.collector, e, "duplicate"), sub)
		want(w.t, "events", w.events(sub), "edited reviewed settled conflict received")
		d := got.Revisions[0].Differences
		want(w.t, "differences", fmt.Sprintf("%d %s %s %s %s", len(d), d[0].Path, d[0].At, d[0].From, d[0].To), "1 visit/age visit/age 41 14")

		// Someone who may not see the record cannot attach anything to it.
		_, other := testkit.Person(w.t, w.s, "Other Collector", "collector", w.project)
		stray := w.send(other, rec("uuid:3", "uuid:2", `{"name":"X"}`), "quarantined edit_not_allowed")
		want(w.t, "kept apart", stray != sub && !w.get(sub).Conflict, true)

		// Unknown, and not from a phone that could still send the original: a new record with a flag.
		in := w.incoming(w.collector, rec("uuid:5", "uuid:nowhere", `{}`))
		in.Source = "import"
		n := w.receive(w.collector, in)
		want(w.t, "status", n.Status, data.Accepted)
		want(w.t, "flags", w.get(n.Submission).Flags, []xform.Flag{{Path: "meta/deprecatedID", Code: "replaces_unknown"}})
	})
}

// Whoever opens a record must not wait for answers that nobody could have typed.
func TestHistoryOfVeryLongAnswers(t *testing.T) {
	each(t, `{"allow_edit_sent":true}`, func(w *world) {
		const digits = 1_500_000
		answers := func(digit, letter, income string) string {
			return `{"name":"` + strings.Repeat(letter, 400_000) + `","district":"` + strings.Repeat("ক", 4_999) + letter + `","visit":{"income":"` + income + `"},"member":[{"name":"` + strings.Repeat(digit, digits) + `"}]}`
		}
		sub := w.send(w.collector, rec("uuid:1", "", answers("1", "a", "1"+strings.Repeat("1", digits))), "accepted")
		w.send(w.collector, rec("uuid:2", "uuid:1", answers("2", "b", "1"+strings.Repeat("2", digits))), "accepted")
		began := time.Now()
		r := w.get(sub).Revisions[0]
		if took := time.Since(began); took > testkit.Allowed(time.Second) {
			w.t.Errorf("opening the record took %v", took)
		}
		var got []string
		for _, d := range r.Differences {
			got = append(got, fmt.Sprint(d.Path, " ", utf8.RuneCount(d.From), " ", strings.HasSuffix(string(d.To), `…"`)))
		}
		want(w.t, "differences", strings.Join(got, ", "), "name 5003 true, district 5002 false, visit/income 5003 true, member/name 5003 true")

		for i := range 10 {
			n := fmt.Sprint(i + 3)
			w.send(w.collector, rec("uuid:"+n, "uuid:"+fmt.Sprint(i+2), `{"member":[{"name":"`+n+`"}`+strings.Repeat(`,{"name":"`+n+strings.Repeat("x", 4_000)+`"}`, 250)+`]}`), "accepted")
		}
		size := 0
		for _, r := range w.get(sub).Revisions {
			for _, d := range r.Differences {
				size += len(d.From) + len(d.To)
			}
		}
		if size > 2<<20 || size < 1<<20 {
			w.t.Errorf("the history takes %d bytes", size)
		}
	})
}

// JavaRosa writes 10000000 as 1.0E7 when a record is opened and saved again.
func TestNumbersWrittenAnewAreNoDifference(t *testing.T) {
	each(t, `{"allow_edit_sent":true}`, func(w *world) {
		sub := w.send(w.collector, rec("uuid:1", "", `{"name":"1.0","visit":{"income":"10000000"}}`), "accepted")
		w.send(w.collector, rec("uuid:2", "uuid:1", `{"name":"1.00","visit":{"income":"1.0E7"}}`), "accepted")
		w.send(w.collector, rec("uuid:3", "uuid:2", `{"name":"1.00","visit":{"income":"1.0E8"}}`), "accepted")
		r := w.get(sub).Revisions
		want(w.t, "text", store.JSON(r[1].Differences), `[{"path":"name","at":"name","from":"1.0","to":"1.00"}]`)
		want(w.t, "number", store.JSON(r[0].Differences), `[{"path":"visit/income","at":"visit/income","from":"1.0E7","to":"1.0E8"}]`)
	})
}

func TestEditsThatMeet(t *testing.T) {
	each(t, `{"allow_edit_sent":true}`, func(w *world) {
		review := w.scope(w.manager, authz.SubmissionReview)
		sub := w.send(w.collector, rec("uuid:1", "", `{"name":"One"}`), "accepted")
		want(w.t, "device", w.device(w.collector, sub), `uuid:1 received "" rev 1 edit true`)
		w.send(w.manager, rec("uuid:2", "uuid:1", `{"name":"Two"}`), "accepted")
		want(w.t, "device", w.device(w.collector, sub), `uuid:1 received "" rev 2 edit false`)
		r := rec("uuid:3", "uuid:1", `{"name":"Three"}`)
		r.Entities = []xform.EntityChange{{ID: "late"}}
		w.send(w.collector, r, "accepted conflict")
		got := w.get(sub)
		want(w.t, "state", say(got.CurrentInstance, got.Rev, got.Conflict, got.Revisions[0].Conflict), "uuid:2 2 true true")
		want(w.t, "lists", len(w.lists.got), 0)

		fails(w.t, "settle without having seen the newest", w.svc.Settle(ctx, review, sub, 2, 2, data.Origin{}), data.ErrNewer)
		fails(w.t, "settle on nothing", w.svc.Settle(ctx, review, sub, 9, 3, data.Origin{}), store.ErrNotFound)
		w.lists.problems = []string{"list_unknown"}
		if err := w.svc.Settle(ctx, review, sub, 3, 3, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		got = w.get(sub)
		want(w.t, "state", say(got.CurrentInstance, got.Rev, got.Conflict, got.Revisions[0].Conflict, got.Title), "uuid:3 3 false false Visit uuid:3")
		want(w.t, "lists", w.lists.got, []string{"late"})
		want(w.t, "events", w.events(sub), "list_problems settled conflict edited received")
		fails(w.t, "settle twice", w.svc.Settle(ctx, review, sub, 3, 3, data.Origin{}), data.ErrNoConflict)
		want(w.t, "device", w.device(w.collector, sub), `uuid:3 received "" rev 3 edit true`)

		// In the bin, edits wait too.
		if _, err := w.svc.Delete(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, []string{sub}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		w.send(w.collector, rec("uuid:4", "uuid:3", `{}`), "quarantined record_deleted")
	})
}

func TestEditorWithRowLimit(t *testing.T) {
	each(t, "", func(w *world) {
		_, editor := datatest.Limited(w.t, w.s, "Rangpur Editor", "data-manager", w.project,
			authz.Rows{Kind: "match", Field: "district", Property: "area"}, map[string]string{"area": "Rangpur"})
		near := w.send(w.collector, rec("uuid:1", "", `{"district":"Rangpur"}`), "accepted")
		w.send(w.collector, rec("uuid:2", "", `{"district":"Dhaka"}`), "accepted")
		want(w.t, "own rows", w.send(editor, rec("uuid:3", "uuid:1", `{"district":"Rangpur","name":"x"}`), "accepted"), near)
		w.send(editor, rec("uuid:4", "uuid:2", `{"district":"Rangpur"}`), "quarantined edit_not_allowed")
	})
}

func TestSealedRecordsAreOnlyStored(t *testing.T) {
	each(t, "", func(w *world) {
		in := data.Incoming{Form: w.form, Version: w.version, Instance: "uuid:1", Content: []byte("sealed bytes"), Source: "device", Account: w.collector.Account}
		out := w.receive(w.collector, in)
		want(w.t, "outcome", out.Status, "accepted")
		want(w.t, "again", w.receive(w.collector, in).Status, "duplicate")
		got := w.get(out.Submission)
		want(w.t, "record", say(got.Mode, got.Data == nil, len(got.Revisions)), "e2ee true 1")
		b, sealed, err := w.svc.Original(ctx, w.scope(w.manager, authz.SubmissionRead), out.Submission, 0)
		if err != nil || !sealed || !bytes.Equal(b, in.Content) {
			w.t.Errorf("%q %v %v", b, sealed, err)
		}
		_, err = w.svc.Correct(ctx, w.scope(w.manager, authz.SubmissionEdit), out.Submission, data.Correction{XML: []byte("{}"), Reason: "x"}, data.Origin{})
		fails(w.t, "correct", err, data.ErrSealed)
	})
}

func TestReviewMany(t *testing.T) {
	each(t, "", func(w *world) {
		var ids []string
		for i := range 5 {
			ids = append(ids, w.send(w.collector, rec(fmt.Sprintf("uuid:%d", i), "", `{}`), "accepted"))
		}
		review := w.scope(w.manager, authz.SubmissionReview)
		if _, err := w.svc.Delete(ctx, w.scope(w.manager, authz.SubmissionDelete), w.form.ID, ids[4:], data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		gone := id.New()
		out, err := w.svc.ReviewMany(ctx, review, w.form.ID, append(ids, gone, ids[0]), "approved", "", data.Origin{IP: "192.0.2.1"})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "outcome", out, data.RecordBulk{Changed: 4, Skipped: []string{ids[4], gone}})
		want(w.t, "state", w.get(ids[3]).Review, "approved")
		want(w.t, "device", w.change(ids[3]), "put")
		out, err = w.svc.ReviewMany(ctx, review, w.form.ID, ids[:1], "approved", "", data.Origin{})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "nothing to do", out.Changed, 0)
		_, err = w.svc.ReviewMany(ctx, review, w.form.ID, make([]string, 1001), "approved", "", data.Origin{})
		fails(w.t, "too many", err, data.ErrTooMany)
		_, err = w.svc.ReviewMany(ctx, review, w.form.ID, ids, "good", "", data.Origin{})
		fails(w.t, "state", err, data.ErrState)
		_, err = w.svc.ReviewMany(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, ids, "approved", "", data.Origin{})
		fails(w.t, "wrong scope", err, authz.ErrDenied)
		fails(w.t, "changed since", w.svc.Review(ctx, review, ids[0], 7, "rejected", "", data.Origin{}), data.ErrNewer)

		elsewhere := datatest.Form(w.t, w.s, w.project, "other", "")
		out, err = w.svc.ReviewMany(ctx, review, elsewhere.ID, ids[:1], "rejected", "", data.Origin{})
		if err != nil || out.Changed != 0 {
			w.t.Errorf("through another form: %+v %v", out, err)
		}
		if err := w.svc.Comment(ctx, review, ids[0], "Looks fine", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		fails(w.t, "empty comment", w.svc.Comment(ctx, review, ids[0], " ", data.Origin{}), data.ErrText)
		want(w.t, "events", w.events(ids[0]), "comment reviewed received")
	})
}

func TestCorrect(t *testing.T) {
	each(t, "", func(w *world) {
		r := rec("uuid:1", "", `{"name":"Rina","photo":"a.jpg"}`)
		r.Files = []string{"a.jpg"}
		a := w.file("a.jpg", "photo")
		sub := w.send(w.collector, r, "accepted", a)
		review := w.scope(w.manager, authz.SubmissionReview)
		if err := w.svc.Review(ctx, review, sub, 1, "approved", "", data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		edit := w.scope(w.manager, authz.SubmissionEdit)
		now := rec("uuid:2", "uuid:1", `{"name":"Rina Das","photo":"b.jpg","member":[{"name":"Tuli","age":3}]}`)
		now.Files = []string{"b.jpg"}
		c := data.Correction{XML: datatest.XML(now), Files: []data.File{w.file("b.jpg", "new photo")}, Keep: []string{"a.jpg"}}
		_, err := w.svc.Correct(ctx, edit, sub, c, data.Origin{})
		fails(w.t, "no reason", err, data.ErrReason)
		c.Reason = "Name was misspelt"
		rev, err := w.svc.Correct(ctx, edit, sub, c, data.Origin{IP: "192.0.2.7"})
		if err != nil || rev != 2 {
			w.t.Fatal(rev, err)
		}
		got := w.get(sub)
		want(w.t, "record", say(got.CurrentInstance, got.Rev, got.Review, got.Account == w.collector.Account), "uuid:2 2 received true")
		want(w.t, "file the record no longer uses", say(len(got.Files), got.Files[0].Name), "1 b.jpg")
		want(w.t, "revision", say(got.Revisions[0].Note, got.Revisions[0].AccountName, got.Revisions[0].Base), "Name was misspelt Mina Roy 1")
		var ds []string
		for _, d := range got.Revisions[0].Differences {
			ds = append(ds, fmt.Sprintf("%s:%s>%s", d.At, d.From, d.To))
		}
		want(w.t, "differences", strings.Join(ds, " "), `name:"Rina">"Rina Das" photo:"a.jpg">"b.jpg" member[1]/name:null>"Tuli" member[1]/age:null>3`)
		want(w.t, "events", w.events(sub), "corrected reviewed received")
		want(w.t, "device", w.device(w.collector, sub), `uuid:1 received "" rev 2 edit false`)

		_, err = w.svc.Correct(ctx, edit, sub, c, data.Origin{})
		fails(w.t, "not the newest any more", err, data.ErrNewer)
		c.XML, c.Keep = datatest.XML(rec("uuid:3", "uuid:2", `{}`)), []string{"zzz.jpg"}
		_, err = w.svc.Correct(ctx, edit, sub, c, data.Origin{})
		fails(w.t, "keep a file that is not there", err, data.ErrFile)
		c.Keep, c.Version = nil, "nonsense"
		_, err = w.svc.Correct(ctx, edit, sub, c, data.Origin{})
		fails(w.t, "unknown version", err, data.ErrUnreadable)
		c.Version, c.XML = "", []byte("<not a record")
		_, err = w.svc.Correct(ctx, edit, sub, c, data.Origin{})
		fails(w.t, "unreadable", err, data.ErrUnreadable)
		c.XML = datatest.XML(rec("uuid:2", "uuid:2", `{}`))
		_, err = w.svc.Correct(ctx, edit, sub, c, data.Origin{})
		fails(w.t, "same instance ID", err, data.ErrUnreadable)
		_, err = w.svc.Correct(ctx, review, sub, c, data.Origin{})
		fails(w.t, "wrong scope", err, authz.ErrDenied)

		other := w.send(w.collector, rec("uuid:9", "", `{}`), "accepted")
		c.XML = datatest.XML(rec("uuid:1", "uuid:9", `{}`))
		_, err = w.svc.Correct(ctx, edit, other, c, data.Origin{})
		fails(w.t, "an instance ID that is taken", err, data.ErrNewer)

		_, limited := datatest.Limited(w.t, w.s, "Limited Editor", "data-manager", w.project,
			authz.Rows{Kind: "match", Field: "name", Property: "who"}, map[string]string{"who": "Rina Das"})
		c.XML = datatest.XML(rec("uuid:4", "uuid:2", `{"name":"Somebody"}`))
		_, err = w.svc.Correct(ctx, w.scope(limited, authz.SubmissionEdit), sub, c, data.Origin{})
		fails(w.t, "out of the person's rows", err, data.ErrLeavesRows)
		want(w.t, "and nothing changed", w.get(sub).Rev, 2)
		_, err = w.svc.Correct(ctx, w.scope(limited, authz.SubmissionEdit), other, c, data.Origin{})
		fails(w.t, "a record outside the person's rows", err, store.ErrNotFound)
	})
}

func TestDeleteAndPurge(t *testing.T) {
	each(t, "", func(w *world) {
		shared, single := w.file("s.jpg", "shared"), w.file("t.jpg", "single")
		one := rec("uuid:1", "", `{}`)
		one.Files = []string{"s.jpg", "t.jpg"}
		two := rec("uuid:2", "", `{}`)
		two.Files = []string{"s.jpg"}
		a, b := w.send(w.collector, one, "accepted", shared, single), w.send(w.collector, two, "accepted", shared)
		del := w.scope(w.manager, authz.SubmissionDelete)
		out, err := w.svc.Purge(ctx, del, w.form.ID, []string{a}, data.Origin{})
		if err != nil || out.Changed != 0 {
			w.t.Fatalf("purged a record that was not in the bin: %+v %v", out, err)
		}
		if _, err := w.svc.Delete(ctx, del, w.form.ID, []string{a, b}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "device", w.change(a)+" "+w.device(w.collector, a), "delete gone")
		if _, err := w.svc.Restore(ctx, del, w.form.ID, []string{b}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "device", w.change(b)+" "+w.device(w.collector, b), `put uuid:2 received "" rev 1 edit false`)
		w.clk.Add(25 * time.Hour)
		out, err = w.svc.Purge(ctx, del, w.form.ID, []string{a, b}, data.Origin{})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "outcome", out, data.RecordBulk{Changed: 1, Skipped: []string{b}})
		want(w.t, "files on disk", say(w.s.Blobs.Has(shared.SHA), w.s.Blobs.Has(single.SHA)), "true false")
		_, err = w.svc.Get(ctx, w.scope(w.manager, authz.SubmissionRead), a)
		fails(w.t, "get", err, store.ErrNotFound)
		err = w.s.DB.Read(ctx, func(tx *store.Tx) error {
			for _, table := range []string{"submission_revisions", "submission_files", "submission_events"} {
				var n int
				if err := tx.Row(`SELECT COUNT(*) FROM `+table+` WHERE submission_id = ?`, []any{a}, &n); err != nil {
					return err
				}
				want(w.t, table, n, 0)
			}
			var details string
			err := tx.Row(`SELECT details FROM audit_log WHERE action = 'submission.purged' AND object_id = ?`, []any{a}, &details)
			want(w.t, "audit entry", details, `{"form":"`+w.form.ID+`"}`)
			return err
		})
		if err != nil {
			w.t.Fatal(err)
		}
		// A phone that sends it again does not bring it back.
		w.send(w.collector, one, "duplicate deleted", w.file("s.jpg", "shared"), w.file("t.jpg", "single"))
		// Other answers under that ID were never here, so the phone must not count them as sent.
		w.send(w.collector, rec("uuid:1", "", `{"name":"B"}`), "rejected hash_conflict")
	})
}

// TestPurgeSoonAfterReceive: a file that has just arrived stays for a while, because the same file
// may be on its way in again, and goes later.
func TestPurgeSoonAfterReceive(t *testing.T) {
	each(t, "", func(w *world) {
		photo := w.file("p.jpg", "taken by mistake")
		r := rec("uuid:1", "", `{}`)
		r.Files = []string{"p.jpg"}
		sub := w.send(w.collector, r, "accepted", photo)
		del := w.scope(w.manager, authz.SubmissionDelete)
		if _, err := w.svc.Delete(ctx, del, w.form.ID, []string{sub}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		if out, err := w.svc.Purge(ctx, del, w.form.ID, []string{sub}, data.Origin{}); err != nil || out.Changed != 1 {
			w.t.Fatal(out, err)
		}
		if n, err := w.s.CleanFiles(ctx); n != 0 || err != nil || !w.s.Blobs.Has(photo.SHA) {
			w.t.Error("the file went too soon", n, err)
		}
		w.clk.Add(25 * time.Hour)
		if n, err := w.s.CleanFiles(ctx); n != 1 || err != nil || w.s.Blobs.Has(photo.SHA) {
			w.t.Error("the file is still there", n, err)
		}
	})
}

// TestPurgeMeetsReceive sends records with a file while another record with the same file is being
// purged. Whatever happens first, a stored record must have its file.
func TestPurgeMeetsReceive(t *testing.T) {
	each(t, "", func(w *world) {
		del := w.scope(w.manager, authz.SubmissionDelete)
		for round := range 8 {
			f := w.file("a.jpg", fmt.Sprint("content ", round))
			first := rec(fmt.Sprintf("uuid:first%d", round), "", `{}`)
			first.Files = []string{"a.jpg"}
			sub := w.send(w.collector, first, "accepted", f)
			if _, err := w.svc.Delete(ctx, del, w.form.ID, []string{sub}, data.Origin{}); err != nil {
				w.t.Fatal(err)
			}
			second := rec(fmt.Sprintf("uuid:second%d", round), "", `{}`)
			second.Files = []string{"a.jpg"}
			var stored error
			var wg sync.WaitGroup
			wg.Go(func() {
				if _, err := w.svc.Purge(ctx, del, w.form.ID, []string{sub}, data.Origin{}); err != nil {
					w.t.Error(err)
				}
			})
			wg.Go(func() {
				time.Sleep(time.Duration(round) * time.Millisecond)
				stored = w.s.DB.Write(ctx, func(tx *store.Tx) error {
					_, err := w.svc.Receive(tx, w.collector, w.incoming(w.collector, second, f))
					return err
				})
			})
			wg.Wait()
			if stored == nil && !w.s.Blobs.Has(f.SHA) {
				w.t.Fatal("a stored record lost its file")
			}
		}
	})
}
