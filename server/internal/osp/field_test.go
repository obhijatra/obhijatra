// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// These tests play what happens to phones in the field, against the real services.

const (
	banglaName  = "\u09b0\u09bf\u09a8\u09be \u09a6\u09be\u09b8"
	banglaPhoto = "\u099b\u09ac\u09bf \u09e7.jpg"
)

func snapshot(name string, size int) osptest.File {
	b := make([]byte, size)
	r := rand.New(rand.NewPCG(uint64(size), 1)) //nolint:gosec // a made-up photo
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return osptest.File{Name: name, Type: "image/jpeg", Data: b}
}

// wire is a bad network. It breaks the request with the number in at.
type wire struct {
	how  string
	at   int64
	n    atomic.Int64
	seen sync.Map // the kinds of request that were broken
}

var errWire = errors.New("the connection is gone")

func (w *wire) RoundTrip(r *http.Request) (*http.Response, error) {
	if w.n.Add(1) != w.at {
		return http.DefaultTransport.RoundTrip(r)
	}
	parts := strings.Split(r.URL.Path, "/")
	kind := r.Method + " " + parts[3]
	w.seen.Store(kind, true)
	switch w.how {
	case "never sent":
		return nil, errWire
	case "half sent":
		// The server sees the start of the body and then nothing. Without a body it is the same as above.
		if r.Body != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body[:len(body)/2]), broken{}))
		}
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if w.how == "half received" {
		b, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil {
			return nil, err
		}
		res.Body = io.NopCloser(io.MultiReader(bytes.NewReader(b[:len(b)/2]), broken{}))
		return res, nil
	}
	_ = res.Body.Close()
	return nil, errWire
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, errWire }

// TestEveryStepInterrupted lets a phone connect, fetch, send and report, and breaks each of its
// requests once in every way. The phone simply tries again. In the end the server must hold everything
// exactly once, and the phone what a new one would get.
func TestEveryStepInterrupted(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		o.message("\u09a8\u09cb\u099f\u09bf\u09b6")
		broken := map[string]bool{}
		ways := []string{"never sent", "half sent", "half received", "answer lost"}
		// PostgreSQL takes several times as long. There each request is broken in one of the ways only.
		step := 1
		if strings.HasSuffix(t.Name(), "postgresql") {
			step = len(ways)
		}
		for i, how := range ways {
			for at := int64(1 + i%step); ; at += int64(step) {
				w := &wire{how: how, at: at}
				o.life(w)
				if w.n.Load() < at { // every request was broken once
					break
				}
				w.seen.Range(func(k, _ any) bool { broken[how+" "+fmt.Sprint(k)] = true; return true })
			}
		}
		if step > 1 {
			return
		}
		for _, how := range ways {
			for _, kind := range []string{"GET site", "GET hello", "POST enrol", "GET pull", "GET blobs", "POST packages", "PATCH packages", "POST checkin"} {
				if !broken[how+" "+kind] {
					t.Errorf("%s was never broken: %s", kind, how)
				}
			}
		}
	})
}

// life is everything a new collector does with a phone, on the given wire.
func (o *office) life(w *wire) {
	t := o.t
	t.Helper()
	person, _ := testkit.Person(t, o.s, fmt.Sprint("Karim ", o.count(`SELECT COUNT(*) FROM accounts`)), "collector", o.project)
	// again is what an app does after a fault: the same once more.
	again := func(what string, fn func() error) {
		t.Helper()
		var err error
		for range 3 {
			if err = fn(); err == nil {
				return
			}
		}
		t.Fatalf("%s, %s at request %d: %v", what, w.how, w.at, err)
	}
	c := o.newPhone()
	c.HTTP = &http.Client{Timeout: time.Minute, Transport: w}
	again("looking for the server", func() error { _, err := c.Hello(ctx); return err })
	code := o.code(person.ID)
	again("connecting", func() error { return c.Enrol(ctx, code, o.s.Signer().KID()) })

	var copy osptest.Copy
	again("the first pull", func() error { return c.Sync(ctx, &copy, 3) })
	var logo []byte
	again("a file of the form", func() error {
		b, err := c.Blob(ctx, crypto.Hex([]byte(picture)), int64(len(logo)))
		logo = append(logo, b...)
		return err
	})
	if string(logo) != picture {
		t.Fatalf("the logo is %q", logo)
	}

	small := o.pack(c, answers{Name: "Rina"})
	large := o.pack(c, answers{Name: banglaName, Photo: snapshot(banglaPhoto, 9000)})
	for _, p := range []osptest.Package{small, large} {
		again("sending", func() error {
			r, err := c.Push(ctx, p, 4000)
			if err == nil && r.Status != "accepted" {
				t.Fatalf("%s at request %d: %+v", w.how, w.at, r)
			}
			return err
		})
	}
	scope, err := authz.Decide(o.boss, authz.DevicesManage, o.project)
	o.must(err)
	order, err := (osp.Devices{Site: o.s}).Send(ctx, scope, c.Device, osp.Order{Type: "lock"}, people.Origin{})
	o.must(err)
	again("the second pull", func() error { return c.Sync(ctx, &copy, 3) })
	if copy.Objects["command/"+order.ID] == nil {
		t.Fatal("the order did not arrive")
	}
	again("reporting", func() error {
		return c.CheckIn(ctx, map[string]any{"unsent": 0, "commands": []map[string]string{{"id": order.ID, "result": "done"}}})
	})
	delete(copy.Objects, "command/"+order.ID)
	again("the last pull", func() error { return c.Sync(ctx, &copy, 0) })

	if n := o.count(`SELECT COUNT(*) FROM devices WHERE account_id = ?`, person.ID); n != 1 {
		t.Fatalf("%s at request %d: %d devices instead of 1", w.how, w.at, n)
	}
	if n := o.count(`SELECT COUNT(*) FROM submissions WHERE account_id = ?`, person.ID); n != 2 {
		t.Fatalf("%s at request %d: %d records instead of 2", w.how, w.at, n)
	}
	r := o.find(large.Instance)
	if r.Title != banglaName || r.FilesMissing != 0 || !bytes.Equal(o.file(r, banglaPhoto), snapshot(banglaPhoto, 9000).Data) {
		t.Fatalf("%s at request %d: %+v", w.how, w.at, r)
	}
	o.complete(person, &copy)
}

// TestSamePackageOnTwoConnections: a phone changes from mobile data to Wi-Fi and sends the same
// package on both.
func TestSamePackageOnTwoConnections(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		for _, photo := range []osptest.File{{}, snapshot("1.jpg", 40_000)} {
			c := o.phone(o.karim)
			p := o.pack(c, answers{Name: "Rina", Photo: photo})
			receipts := make([]osptest.Receipt, 4)
			var wg sync.WaitGroup
			for i := range receipts {
				wg.Go(func() {
					for range 200 {
						r, err := c.Push(ctx, p, 9000)
						if err == nil {
							receipts[i] = r
							return
						}
						// The other connection was quicker with a part. The next question tells how far it got.
						if code := osptest.Code(err); code != "wrong_offset" && code != "too_fast" {
							t.Error(err)
							return
						}
						time.Sleep(time.Millisecond)
					}
				})
			}
			wg.Wait()
			for _, r := range receipts {
				if r != receipts[0] || r.Status != "accepted" {
					t.Fatalf("%+v", receipts)
				}
			}
			if n := o.count(`SELECT COUNT(*) FROM submission_revisions WHERE instance_id = ?`, p.Instance); n != 1 {
				t.Fatalf("stored %d times", n)
			}
		}
	})
}

// TestTwoPhonesChangeOneRow: two collectors visit the same village without a connection.
func TestTwoPhonesChangeOneRow(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		a, b := o.phone(o.karim), o.phone(o.mina)
		var atA, atB osptest.Copy
		o.sync(a, &atA)
		o.sync(b, &atB)
		both := func(want map[string]string, version int64, conflict bool) {
			t.Helper()
			e := o.row()
			if e.Version != version || e.Conflict != conflict || e.Data["wells"] != want["wells"] || e.Data["phone"] != want["phone"] {
				t.Fatalf("%+v", e)
			}
			o.sync(a, &atA)
			o.sync(b, &atB)
			key := "entity/" + o.village.Key
			if !bytes.Contains(atA.Objects[key], []byte(`"wells":"`+want["wells"]+`"`)) || !bytes.Equal(atA.Objects[key], atB.Objects[key]) {
				t.Fatalf("%s\n%s", atA.Objects[key], atB.Objects[key])
			}
		}
		// Different questions: both answers count.
		one := o.pack(a, answers{Name: "One", Row: o.village.ID, Base: 1, Wells: "3", Phone: ""})
		two := o.pack(b, answers{Name: "Two", Row: o.village.ID, Base: 1, Wells: "2", Phone: "019"})
		o.push(b, two, "accepted")
		o.push(a, one, "accepted")
		both(map[string]string{"wells": "3", "phone": "019"}, 3, false)

		// The same question: the one that arrives later counts, both are kept, and a person is told.
		one = o.pack(a, answers{Name: "Three", Row: o.village.ID, Base: 3, Wells: "4", Phone: "019"})
		two = o.pack(b, answers{Name: "Four", Row: o.village.ID, Base: 3, Wells: "5", Phone: "019"})
		o.push(b, two, "accepted")
		o.push(a, one, "accepted")
		both(map[string]string{"wells": "4", "phone": "019"}, 5, true)
		var steps []store.EntityVersion
		o.read(func(t *store.Tx) (err error) {
			steps, _, err = o.lists.History(t, o.may(authz.ListRead), o.list.ID, o.village.ID, 0)
			return err
		})
		if len(steps) != 5 || len(steps[0].Clashes) != 1 || steps[0].Clashes[0] != (store.Clash{Property: "wells", Stored: "5", Arrived: "4"}) {
			t.Fatalf("%+v", steps[0])
		}
		// Sending it again changes nothing.
		o.push(a, one, "accepted")
		both(map[string]string{"wells": "4", "phone": "019"}, 5, true)
	})
}

// TestRowsOfOtherAreasStayAway: a list gives each person the rows of their area. A phone neither hears of the
// others, nor gets one by sending a change that would move it into its area.
func TestRowsOfOtherAreasStayAway(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		o.exec(`UPDATE accounts SET properties = `+o.s.DB.Kind().JSONParam()+` WHERE id = ?`, `{"area":"1"}`, o.karim.ID)
		o.must(o.lists.ChangeList(ctx, o.may(authz.ListManage), o.list.ID, "Villages", store.ListSettings{Access: "match", Property: "wells", PersonProperty: "area"}, ""))
		change := func(row string, version int64, data map[string]string) {
			t.Helper()
			_, err := o.lists.ChangeRow(ctx, o.may(authz.ListEdit), o.list.ID, row, entities.RowChange{Version: version, Data: data}, "")
			o.must(err)
		}
		near, err := o.lists.CreateRow(ctx, o.may(authz.ListEdit), o.list.ID, entities.RowNew{Label: "Near", Data: map[string]string{"wells": "1"}}, "")
		o.must(err)
		c := o.phone(o.karim)
		var copy osptest.Copy
		o.sync(c, &copy)
		has(t, &copy, "entity", near.Key)
		// news returns what the next pulls say about rows, and applies them.
		news := func() (items []string) {
			for {
				p, err := c.Pull(ctx, copy.Cursor, 0)
				o.must(err)
				for _, i := range p.Items {
					if i.Kind == "entity" {
						items = append(items, i.Op+" "+i.ID)
					}
				}
				o.must(copy.Apply(p))
				if !p.More {
					return items
				}
			}
		}

		change(o.village.ID, 1, map[string]string{"phone": "017"})
		if got := news(); len(got) > 0 {
			t.Fatalf("the phone hears of a row that it cannot have: %q", got)
		}
		// All the same somebody knows its ID, and which version it has.
		p := o.send(c, answers{Name: "Taker", Row: o.village.ID, Base: 2, Wells: "1", Phone: "017"}, "accepted")
		if got := news(); len(got) > 0 {
			t.Fatalf("the phone hears of it: %q", got)
		}
		if e := o.row(); e.Version != 2 || e.Data["wells"] != "2" {
			t.Fatalf("%+v", e)
		}
		if i := reviews(t, &copy)[p.Instance]; i.Lists != data.ListsWaiting {
			t.Fatal("nobody has decided about the change yet")
		}
		var held []store.EntityChange
		o.read(func(t *store.Tx) (err error) {
			held, _, err = o.lists.Held(t, o.may(authz.ListRead), o.list.ID, "")
			return err
		})
		if len(held) != 1 || held[0].Reason != "outside" {
			t.Fatalf("%+v", held)
		}
		_, err = o.lists.ApplyHeld(ctx, o.may(authz.ListEdit), o.list.ID, held[0].ID, "", "")
		o.must(err)
		if got := news(); !slices.Equal(got, []string{"put " + o.village.Key}) {
			t.Fatalf("a person has let the phone have the row: %q", got)
		}
		if i := reviews(t, &copy)[p.Instance]; i.Lists != data.ListsDone {
			t.Fatal("the change was dealt with")
		}

		// What the phone had, it has to take away.
		change(near.ID, 1, map[string]string{"wells": "2"})
		if got := news(); !slices.Equal(got, []string{"delete " + near.Key}) {
			t.Fatalf("%q", got)
		}
		o.complete(o.karim, &copy)
	})
}

// TestRowsOfSeveralTeams: a row is for a person by name or for the teams that one column names. A change of either,
// and of the rules themselves, reaches the phone, and what is no longer for it leaves it.
func TestRowsOfSeveralTeams(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		o.exec(`UPDATE accounts SET properties = `+o.s.DB.Kind().JSONParam()+` WHERE id = ?`, `{"team":"north"}`, o.karim.ID)
		rules := func(s store.ListSettings) {
			t.Helper()
			o.must(o.lists.ChangeList(ctx, o.may(authz.ListManage), o.list.ID, "Villages", s, ""))
		}
		rules(store.ListSettings{Access: "both", Property: "wells", PersonProperty: "team", Several: true})
		row := func(label, teams, owner string) store.Entity {
			t.Helper()
			e, err := o.lists.CreateRow(ctx, o.may(authz.ListEdit), o.list.ID, entities.RowNew{Label: label, Data: map[string]string{"wells": teams}, Owner: owner}, "")
			o.must(err)
			return e
		}
		ours, mine, theirs := row("Ours", "south north", ""), row("Mine", "", o.karim.ID), row("Theirs", "south northern", "")
		c := o.phone(o.karim)
		var copy osptest.Copy
		// rows returns the labels of the rows that the phone has after a pull.
		rows := func() string {
			t.Helper()
			o.sync(c, &copy)
			var labels []string
			for key, data := range copy.Objects {
				if strings.HasPrefix(key, "entity/") {
					var row struct{ Label string }
					o.must(json.Unmarshal(data, &row))
					labels = append(labels, row.Label)
				}
			}
			slices.Sort(labels)
			return strings.Join(labels, " ")
		}
		expect := func(when, want string) {
			t.Helper()
			if got := rows(); got != want {
				t.Errorf("%s: the phone has %q, want %q", when, got, want)
			}
			o.complete(o.karim, &copy)
		}
		expect("at first", "Mine Ours")
		change := func(e store.Entity, version int64, teams string) {
			t.Helper()
			_, err := o.lists.ChangeRow(ctx, o.may(authz.ListEdit), o.list.ID, e.ID, entities.RowChange{Version: version, Data: map[string]string{"wells": teams}}, "")
			o.must(err)
		}
		change(ours, 1, "south")
		change(theirs, 1, "east north south")
		expect("the teams have changed", "Mine Theirs")
		_, err := o.lists.Assign(ctx, o.may(authz.ListEdit), o.list.ID, []string{mine.ID}, "", "")
		o.must(err)
		_, err = o.lists.Assign(ctx, o.may(authz.ListEdit), o.list.ID, []string{ours.ID}, o.karim.ID, "")
		o.must(err)
		expect("the people have changed", "Ours Theirs")
		rules(store.ListSettings{Access: "both", Property: "wells", PersonProperty: "team"})
		expect("the column holds one value", "Ours")
		rules(store.ListSettings{Access: "match", Property: "wells", PersonProperty: "team", Several: true})
		expect("only the teams count", "Theirs")
	})
}

// TestEditOvertakesItsRecord: the record waits for a good connection because of its photo, and the
// small correction made later is quicker.
func TestEditOvertakesItsRecord(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		o.setForm(forms.StatusOpen, forms.Settings{AutoSend: true, AllowEditSent: true})
		c := o.phone(o.karim)
		photo := snapshot(banglaPhoto, 30_000)
		first := o.pack(c, answers{Name: "Rina", Photo: photo})
		again := photo
		again.From = first.Instance
		second := o.pack(c, answers{Replaces: first.Instance, Name: "Rina Das", Photo: again})
		third := o.pack(c, answers{Replaces: second.Instance, Name: banglaName, Photo: again})

		if rs, err := c.Offer(ctx, true, first); err != nil || rs[0].State != "incomplete" {
			t.Fatal(rs, err)
		}
		// Even the correction of the correction comes first.
		o.push(c, third, "quarantined original_missing")
		o.push(c, second, "quarantined original_missing")
		var copy osptest.Copy
		o.sync(c, &copy)
		if n := len(reviews(t, &copy)); n != 1 {
			t.Fatalf("%d records are waiting; the two corrections belong together", n)
		}
		o.push(c, first, "accepted")

		r := o.find(first.Instance)
		if r.Title != banglaName || r.Rev != 3 || r.Quarantine != "" || r.Conflict || r.FilesMissing != 0 || len(r.Revisions) != 3 || r.CurrentInstance != third.Instance {
			t.Fatalf("%+v", r)
		}
		if !bytes.Equal(o.file(r, banglaPhoto), photo.Data) {
			t.Fatal("the photo of the first revision is not there for the third")
		}
		if n := o.count(`SELECT COUNT(*) FROM submissions`); n != 1 {
			t.Fatalf("%d records", n)
		}
		o.sync(c, &copy)
		if i := reviews(t, &copy); len(i) != 1 || i[third.Instance].Revision != 3 || !i[third.Instance].MayEdit {
			t.Fatalf("%+v", i)
		}
		// Lost answers: everything is sent once more.
		o.push(c, third, "quarantined original_missing")
		o.push(c, second, "quarantined original_missing")
		o.push(c, first, "accepted")
		if r := o.find(first.Instance); r.Rev != 3 {
			t.Fatalf("%+v", r)
		}
		o.complete(o.karim, &copy)
	})
}

// TestEditsThatNeedAPerson covers the corrections that are kept for someone to look at.
func TestEditsThatNeedAPerson(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c, other := o.phone(o.karim), o.phone(o.mina)
		photo := snapshot("1.jpg", 2000)
		first := o.send(c, answers{Name: "Rina", Photo: photo}, "accepted")
		// The form does not let people change what they have sent, except when the office asks for it.
		o.send(c, answers{Replaces: first.Instance, Name: "Rina Das"}, "quarantined edit_not_allowed")
		o.send(other, answers{Replaces: first.Instance, Name: "Mina"}, "quarantined edit_not_allowed")
		r := o.find(first.Instance)
		o.must(o.data.Settle(ctx, o.may(authz.SubmissionReview), r.ID, 1, r.Revisions[0].Rev, data.Origin{}))
		o.must(o.data.Review(ctx, o.may(authz.SubmissionReview), r.ID, 1, "has_issues", "\u09a8\u09be\u09ae \u09a0\u09bf\u0995 \u0995\u09b0\u09c1\u09a8", data.Origin{}))
		var copy osptest.Copy
		o.sync(c, &copy)
		if i := reviews(t, &copy)[first.Instance]; i.State != "has_issues" || !i.MayEdit || i.Note != "\u09a8\u09be\u09ae \u09a0\u09bf\u0995 \u0995\u09b0\u09c1\u09a8" {
			t.Fatalf("%+v", i)
		}
		// A file that the earlier revision never had, and one under another name.
		lost := snapshot("2.jpg", 2000)
		lost.From = first.Instance
		o.send(c, answers{Replaces: first.Instance, Name: "Rina Das", Photo: lost}, "quarantined file_missing")
		again := photo
		again.From = first.Instance
		second := o.send(c, answers{Replaces: first.Instance, Name: "Rina Das", Photo: again}, "accepted")
		if r = o.find(second.Instance); r.Title != "Rina Das" || r.Review != "received" || !bytes.Equal(o.file(r, "1.jpg"), photo.Data) {
			t.Fatalf("%+v", r)
		}
		// A record that is no edit has no earlier revision to take a file from.
		o.send(c, answers{Name: "Rina", Photo: again}, "rejected bad_content")

		// The office corrects the record while the phone is away, and the phone changes the old one.
		o.must(o.data.Review(ctx, o.may(authz.SubmissionReview), r.ID, r.Rev, "has_issues", "x", data.Origin{}))
		o.send(c, answers{Replaces: first.Instance, Name: "From the first"}, "accepted conflict")
		if r = o.find(first.Instance); !r.Conflict || r.Title != "Rina Das" {
			t.Fatalf("%+v", r)
		}
	})
}

// TestFormChangesWhileAPhoneIsAway: a form is closed, gets new versions, is deleted and made anew.
// Every record made with a version of this server is taken in all the same.
func TestFormChangesWhileAPhoneIsAway(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c := o.phone(o.karim)
		var copy osptest.Copy
		o.sync(c, &copy)
		old := o.version.ID
		o.version = o.newVersion("2")
		o.send(c, answers{Name: "Old version", Version: old}, "accepted")
		o.setForm(forms.StatusClosing, forms.Settings{})
		o.send(c, answers{Name: "While closing", Version: old}, "accepted")
		o.sync(c, &copy)
		if b := copy.Objects["form/"+o.form]; !bytes.Contains(b, []byte(`"state":"closing"`)) || !bytes.Contains(b, []byte(o.version.ID)) {
			t.Fatalf("%s", b)
		}
		o.setForm(forms.StatusClosed, forms.Settings{})
		o.send(c, answers{Name: "After closing", Version: old}, "accepted")
		o.sync(c, &copy)
		has(t, &copy, "form")
		has(t, &copy, "list") // nothing uses it any more
		has(t, &copy, "entity")
		o.setForm(forms.StatusOpen, forms.Settings{})
		o.sync(c, &copy)
		has(t, &copy, "form", o.form)
		has(t, &copy, "entity", o.village.Key)

		late := o.pack(c, answers{Name: "\u09a6\u09c7\u09b0\u09bf", Version: old})
		o.must(o.forms.Delete(ctx, o.form, o.by()))
		f, err := o.forms.Create(ctx, o.project, "", o.draft("household", "3"), o.by())
		o.must(err)
		gone := o.form
		v := o.publish(f.ID)
		o.push(c, late, "quarantined form_deleted")
		o.sync(c, &copy)
		has(t, &copy, "form", f.ID)
		// Neither a form of another server nor a draft is a form of this one.
		o.must(o.forms.SaveDraft(ctx, f.ID, o.draft("household", "4"), o.by()))
		var draft store.FormVersion
		o.read(func(t *store.Tx) (err error) { draft, err = t.FormDraft(f.ID); return err })
		o.send(c, answers{Name: "Rina", Version: draft.ID}, "rejected unknown_form")
		o.send(c, answers{Name: "Rina", Version: v.ID}, "rejected unknown_form") // the new form's version under the old form
		o.form, o.version = f.ID, v
		o.send(c, answers{Name: "Rina"}, "accepted")
		if n := o.count(`SELECT COUNT(*) FROM submissions WHERE form_id = ?`, gone); n != 4 {
			t.Fatalf("%d records of the deleted form", n)
		}
		o.sync(c, &copy)
		o.complete(o.karim, &copy)
	})
}

// TestRightsTakenAndGivenBack: a collector is taken off a project and comes back.
func TestRightsTakenAndGivenBack(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c := o.phone(o.karim)
		var copy osptest.Copy
		o.sync(c, &copy)
		before := o.send(c, answers{Name: "Before"}, "accepted")
		away := o.pack(c, answers{Name: "Away", Row: o.village.ID, Base: 1, Wells: "9"})
		svc := people.Service{Site: o.s}
		var gs []store.Grant
		o.read(func(t *store.Tx) (err error) { gs, err = t.Grants(o.karim.ID, 0); return err })
		o.must(svc.Take(ctx, o.boss, gs[0].ID, people.Origin{}))
		o.sync(c, &copy)
		if copy.Resets != 2 || len(copy.Objects) != 3 { // the site, the account and the person's own record
			t.Fatalf("%d resets, %v", copy.Resets, copy.Objects)
		}
		o.push(c, away, "quarantined access_lost")
		if e := o.row(); e.Data["wells"] != "2" {
			t.Fatalf("a held record changed a list: %+v", e)
		}
		_, err := c.Blob(ctx, crypto.Hex([]byte(picture)), 0)
		wantCode(t, err, "not_found")

		_, err = svc.Give(ctx, o.boss, o.karim.ID, people.RoleGift{Role: "collector", Project: o.project, Rows: authz.AllRows}, people.Origin{})
		o.must(err)
		o.sync(c, &copy)
		has(t, &copy, "form", o.form)
		o.send(c, answers{Name: "Back"}, "accepted")
		// The receipt stays what it was. A person takes the record in.
		o.push(c, away, "quarantined access_lost")
		r := o.find(away.Instance)
		o.must(o.data.Accept(ctx, o.may(authz.SubmissionReview), r.ID, "", data.Origin{}))
		if r = o.find(away.Instance); r.Quarantine != "" || o.row().Data["wells"] != "9" {
			t.Fatalf("%+v %+v", r, o.row())
		}
		o.sync(c, &copy)
		if len(reviews(t, &copy)) != 3 || reviews(t, &copy)[before.Instance].Form != o.form {
			t.Fatalf("%+v", reviews(t, &copy))
		}
		o.complete(o.karim, &copy)
	})
}

// TestResetInterrupted: the app is closed in the middle of a complete state, and things change before
// it goes on. That includes rows and lists that the phone was halfway through.
func TestResetInterrupted(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		var rows []string
		for i := range 120 {
			e, err := o.lists.CreateRow(ctx, o.may(authz.ListEdit), o.list.ID, entities.RowNew{Label: fmt.Sprintf("\u0997\u09cd\u09b0\u09be\u09ae %d", i)}, "")
			o.must(err)
			rows = append(rows, e.ID)
		}
		c := o.phone(o.karim)
		o.send(c, answers{Name: "Rina"}, "accepted")
		for stop := range 14 {
			var copy osptest.Copy
			for range stop {
				p, err := c.Pull(ctx, copy.Cursor, 11)
				o.must(err)
				o.must(copy.Apply(p))
			}
			// What the app has stored is all it knows after a restart; the server knows nothing at all.
			o.restart()
			c.Base = o.srv.URL
			switch stop % 4 {
			case 0:
				o.must(o.lists.DeleteRow(ctx, o.may(authz.ListEdit), o.list.ID, rows[stop*7], ""))
				_, err := o.lists.ChangeRow(ctx, o.may(authz.ListEdit), o.list.ID, rows[stop*7+1], entities.RowChange{Version: 1, Data: map[string]string{"wells": "1"}}, "")
				o.must(err)
			case 1:
				o.setForm(forms.StatusClosed, forms.Settings{})
				o.sync(c, &copy)
				has(t, &copy, "entity")
				o.setForm(forms.StatusOpen, forms.Settings{})
			case 2:
				o.write(func(t *store.Tx) error { return restored(t, o.s) }) // as after a restored backup
			}
			resets := copy.Resets
			o.sync(c, &copy)
			if want := resets + 1; stop > 0 && stop%4 == 2 && copy.Resets != want {
				t.Fatalf("stopped after %d pages: %d resets, want %d", stop, copy.Resets, want)
			}
			o.complete(o.karim, &copy)
		}
	})
}

// TestLargeFiles sends a file over a connection that breaks again and again.
func TestLargeFiles(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c := o.phone(o.karim)
		photo := snapshot(strings.Repeat("\u0995", 196)+".mp4", 11<<20+17)
		photo.Type = "video/mp4"
		p := o.pack(c, answers{Name: banglaName, Photo: photo})
		n := int64(0)
		c.HTTP = &http.Client{Timeout: time.Minute, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if n++; n%3 == 0 && r.Method == http.MethodPatch {
				return (&wire{how: "answer lost", at: 1}).RoundTrip(r)
			}
			return http.DefaultTransport.RoundTrip(r)
		})}
		var r osptest.Receipt
		var err error
		for range 10 {
			if r, err = c.Push(ctx, p, 4<<20); err == nil {
				break
			}
		}
		if err != nil || r.Status != "accepted" {
			t.Fatal(r, err)
		}
		if rec := o.find(p.Instance); !bytes.Equal(o.file(rec, photo.Name), photo.Data) {
			t.Fatal("the video is not what was sent")
		}
	})
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestLimitForFiles: the administrator allows only small files. A larger one waits on the phone and
// can still be sent when the limit is raised.
func TestLimitForFiles(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		limit := func(n int64) {
			t.Helper()
			testkit.Settings(t, o.s, func(st *site.Settings) { st.Policy.MaxFileBytes = n })
		}
		limit(1 << 20)
		c := o.phone(o.karim)
		var copy osptest.Copy
		o.sync(c, &copy)
		if b := copy.Objects["site/"+o.s.ID]; !bytes.Contains(b, []byte(`"max_file_bytes":1048576`)) {
			t.Fatalf("%s", b)
		}
		o.send(c, answers{Name: "Just fits", Photo: snapshot("1.jpg", 1<<20)}, "accepted")
		// The app refuses a larger one. The server sees only the sealed file, so it leaves 1 MiB of room.
		o.send(c, answers{Name: "Within the room", Photo: snapshot("2.jpg", 2<<20-10_000)}, "accepted")
		p := o.pack(c, answers{Name: "Too large", Photo: snapshot("3.jpg", 2<<20)})
		_, err := c.Push(ctx, p, 1<<20)
		wantCode(t, err, "too_large")
		if rs, err := c.Offer(ctx, true, p); err != nil || rs[0].State != "incomplete" {
			t.Fatal(rs, err)
		}
		limit(5 << 20)
		o.push(c, p, "accepted")
	})
}

// TestWrongClocks: a phone that lost its battery says 1970, others are years off.
func TestWrongClocks(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		now := o.s.Clock.Ms
		year := (365 * 24 * time.Hour).Milliseconds()
		for name, clock := range map[string]func() int64{
			"1970":           func() int64 { return 5000 },
			"before 1970":    func() int64 { return -5000 },
			"10 years slow":  func() int64 { return now() - 10*year },
			"10 years fast":  func() int64 { return now() + 10*year },
			"an hour fast":   func() int64 { return now() + 3_600_000 },
			"beyond numbers": func() int64 { return 1 << 60 },
		} {
			c := o.newPhone()
			c.Now = clock
			o.must(c.Enrol(ctx, o.code(o.karim.ID), o.s.Signer().KID()))
			var copy osptest.Copy
			o.sync(c, &copy)
			o.must(c.CheckIn(ctx, map[string]any{"unsent": 1}))
			p := o.send(c, answers{Name: name}, "accepted")
			r := o.find(p.Instance)
			// By the server's clock, or unknown and then the time it arrived.
			if at := r.CompletedAt; at > now() || at < now()-60_000 {
				t.Errorf("%s: completed at %d, now it is %d", name, at, now())
			}
			o.sync(c, &copy)
			o.complete(o.karim, &copy)
			o.write(func(t *store.Tx) error { return t.RevokeDevice(c.Device, 1) })
		}
	})
}

// TestLateRecords: a revoked phone and one of a disabled account hand in what was finished before.
func TestLateRecords(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		scope, err := authz.Decide(o.boss, authz.DevicesManage, o.project)
		o.must(err)
		devices := osp.Devices{Site: o.s}
		c, stolen, d := o.phone(o.karim), o.phone(o.karim), o.phone(o.mina)
		inTime, atLast, never, disabled := o.pack(c, answers{Name: "1", Photo: snapshot("1.jpg", 5000)}), o.pack(c, answers{Name: "2"}), o.pack(stolen, answers{Name: "3"}), o.pack(d, answers{Name: "4"})
		if _, err := c.Offer(ctx, true, inTime); err != nil {
			t.Fatal(err)
		}
		o.must(devices.Revoke(ctx, scope, c.Device, osp.LateAsBefore, people.Origin{}))
		o.must(devices.Revoke(ctx, scope, stolen.Device, osp.LateRefused, people.Origin{}))
		o.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE accounts SET status = 'disabled' WHERE id = ?`, o.mina.ID)
		})
		o.push(c, inTime, "quarantined device_revoked")
		o.push(c, atLast, "quarantined device_revoked")
		o.push(d, disabled, "quarantined account_disabled")
		_, err = stolen.Push(ctx, never, 1<<20)
		wantCode(t, err, "device_revoked")
		_, err = c.Pull(ctx, "", 0)
		wantCode(t, err, "device_revoked")
		_, err = d.Pull(ctx, "", 0)
		wantCode(t, err, "account_disabled")
		o.must(c.CheckIn(ctx, map[string]any{"unsent": 0}))

		// The person has connected the same phone again and sends the rest from there.
		back := o.phone(o.karim)
		o.send(back, answers{Name: "Back"}, "accepted")
		r := o.find(inTime.Instance)
		o.must(o.data.Accept(ctx, o.may(authz.SubmissionReview), r.ID, "", data.Origin{}))
		if r = o.find(inTime.Instance); r.Quarantine != "" || len(o.file(r, "1.jpg")) != 5000 {
			t.Fatalf("%+v", r)
		}
		// A stolen phone that is found again: its records may come after all.
		o.must(devices.Revoke(ctx, scope, stolen.Device, osp.LateHeld, people.Origin{}))
		o.push(stolen, never, "quarantined device_revoked")
	})
}

// TestSentAgainAfterConnectingAgain: the server lost its device, or the phone was connected again. The app
// puts a new manifest around what it has sealed already, for records that wait and, when it is told to
// send again, for those it has a receipt for. None may be lost, and none may be there twice.
func TestSentAgainAfterConnectingAgain(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		key, err := crypto.NewSealer()
		o.must(err)
		form, version := o.privateForm(key.Recipient())
		private := func(c *osptest.Client, name string) osptest.Package {
			t.Helper()
			r := o.record(answers{Name: name, Photo: snapshot("1.jpg", 3000), Keys: []string{key.Recipient()}})
			r.Form, r.Version = form, version.ID
			p, err := c.Pack(r)
			o.must(err)
			return p
		}
		again := func(c *osptest.Client, p osptest.Package) osptest.Package {
			t.Helper()
			p.Manifest.Package, p.Device, p.Account, p.IAT = id.New(), c.Device, c.Account, c.Now()
			o.must(c.Number(&p))
			return p
		}

		old := o.phone(o.karim)
		sent := []osptest.Package{o.pack(old, answers{Name: "Sent", Photo: snapshot("1.jpg", 5000)}), private(old, "Sent")}
		waiting := []osptest.Package{o.pack(old, answers{Name: "Waits", Photo: snapshot("1.jpg", 5000)}), private(old, "Waits")}
		for _, p := range sent {
			o.push(old, p, "accepted")
		}
		scope, err := authz.Decide(o.boss, authz.DevicesManage, o.project)
		o.must(err)
		o.must(osp.Devices{Site: o.s}.Revoke(ctx, scope, old.Device, osp.LateAsBefore, people.Origin{}))

		back := o.phone(o.karim)
		for _, p := range sent {
			o.push(back, again(back, p), "duplicate")
		}
		for _, p := range waiting {
			o.push(back, again(back, p), "accepted")
			// The old outbox may hold it as well.
			o.push(old, p, "duplicate")
			o.push(back, again(back, p), "duplicate")
		}
		// The person had to be made again, and has another account now.
		other := o.phone(o.mina)
		for _, p := range append(sent, waiting...) {
			o.push(other, again(other, p), "duplicate")
		}
		if n := o.count(`SELECT COUNT(*) FROM submission_revisions`); n != 4 {
			t.Fatalf("%d records", n)
		}

		// The form had to be made again too. The sealed record goes with the new IDs of the same version.
		lost := o.pack(back, answers{Name: "Unknown form"})
		gone := resign(t, back, lost, func(m *osp.Manifest) { m.Package, m.Form, m.Version = id.New(), id.New(), id.New() })
		o.push(back, gone, "rejected unknown_form")
		o.push(back, gone, "rejected unknown_form") // the same receipt as before
		o.push(back, again(back, lost), "accepted")

		// In the bin, or gone for good: the device hears that it need not keep it.
		r := o.find(sent[0].Instance)
		_, err = o.data.Delete(ctx, o.may(authz.SubmissionDelete), o.form, []string{r.ID}, data.Origin{})
		o.must(err)
		o.push(back, again(back, sent[0]), "duplicate")
		_, err = o.data.Purge(ctx, o.may(authz.SubmissionDelete), o.form, []string{r.ID}, data.Origin{})
		o.must(err)
		o.push(back, again(back, sent[0]), "duplicate deleted")
		o.push(old, sent[0], "accepted") // what it was told once
	})
}

// TestOnlyTheOrganisationCanRead sends end-to-end encrypted records.
func TestOnlyTheOrganisationCanRead(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		key, err := crypto.NewSealer()
		o.must(err)
		o.form, o.version = o.privateForm(key.Recipient())
		c := o.phone(o.karim)
		var copy osptest.Copy
		o.sync(c, &copy)
		if b := copy.Objects["form/"+o.form]; !bytes.Contains(b, []byte(key.Recipient())) || !bytes.Contains(b, []byte(`"mode":"e2ee"`)) {
			t.Fatalf("%s", b)
		}
		keys := []string{key.Recipient()}
		v := answers{Instance: "uuid:" + id.New(), Name: banglaName, Photo: snapshot("1.jpg", 3000), Keys: keys}
		first := o.send(c, v, "accepted")
		o.push(c, first, "accepted")
		// Sealed once more, the same record is other bytes. The server cannot tell, so both are kept.
		o.send(c, v, "quarantined same_instance")
		o.send(c, v, "quarantined same_instance")
		if n := o.count(`SELECT COUNT(*) FROM submission_revisions WHERE instance_id = ?`, v.Instance); n != 3 {
			t.Fatalf("%d copies", n)
		}
		// Sealed to the server by mistake: it could read it, so nobody should think it could not.
		o.send(c, answers{Name: "Oops"}, "quarantined not_encrypted")
		// An edit sends its files again.
		o.setForm(forms.StatusOpen, forms.Settings{AllowEditSent: true})
		edit := o.send(c, answers{Replaces: v.Instance, Name: "Rina", Photo: snapshot("1.jpg", 3000), Keys: keys}, "accepted")
		if r := o.find(edit.Instance); r.Rev != 2 || r.Mode != "e2ee" || len(r.Files) != 1 {
			t.Fatalf("%+v", r)
		}
		missing := o.pack(c, answers{Replaces: "uuid:not here", Name: "Rina", Keys: keys})
		o.push(c, missing, "quarantined original_missing")
		o.sync(c, &copy)
		o.complete(o.karim, &copy)
	})
}

func TestADayInTheField(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c := o.phone(o.karim)
		var copy osptest.Copy
		o.sync(c, &copy)
		has(t, &copy, "project", o.project)
		has(t, &copy, "form", o.form)
		has(t, &copy, "list", o.list.ID)
		has(t, &copy, "entity", o.village.Key)
		p := o.send(c, answers{Name: banglaName, Photo: osptest.File{Name: banglaPhoto, Type: "image/jpeg", Data: []byte(picture)}}, "accepted")
		r := o.find(p.Instance)
		if r.Title != banglaName || r.FilesMissing != 0 || string(o.file(r, banglaPhoto)) != picture {
			t.Fatalf("%+v", r)
		}
		o.sync(c, &copy)
		if i := reviews(t, &copy)[p.Instance]; i.State != "received" || i.Form != o.form {
			t.Fatalf("%+v", i)
		}
		o.complete(o.karim, &copy)
	})
}

// TestErrorsWhileStillSending: the server refuses a part before it has read it, while the phone is
// still busy sending. The answer has to arrive all the same, and not as a broken connection.
func TestErrorsWhileStillSending(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c, stolen := o.phone(o.karim), o.phone(o.karim)
		p, q := o.pack(c, answers{Name: "Rina", Photo: snapshot("1.jpg", 6<<20)}), o.pack(stolen, answers{Name: "Rina", Photo: snapshot("1.jpg", 6<<20)})
		for d, x := range map[*osptest.Client]osptest.Package{c: p, stolen: q} {
			if _, err := d.Offer(ctx, true, x); err != nil {
				t.Fatal(err)
			}
		}
		scope, err := authz.Decide(o.boss, authz.DevicesManage, o.project)
		o.must(err)
		o.must(osp.Devices{Site: o.s}.Revoke(ctx, scope, stolen.Device, osp.LateRefused, people.Origin{}))
		part := make([]byte, 4<<20)
		for range 8 {
			_, err = c.Upload(ctx, p.Package, p.Files[0].SHA, 4<<20, part)
			wantCode(t, err, "wrong_offset")
			_, err = c.Upload(ctx, p.Package, p.Files[0].SHA, 0, make([]byte, 4<<20+1))
			wantCode(t, err, "too_large")
			_, err = c.Upload(ctx, id.New(), p.Files[0].SHA, 0, part)
			wantCode(t, err, "not_found")
			_, err = stolen.Upload(ctx, q.Package, q.Files[0].SHA, 0, part)
			wantCode(t, err, "device_revoked")
			_, err = c.Upload(ctx, p.Package, p.Files[0].SHA, 6<<20, part)
			wantCode(t, err, "wrong_offset")
		}
	})
}

// TestProjectClosedForAWhile: a closed project disappears from phones. What was finished before is
// taken in, and everything comes back with the project.
func TestProjectClosedForAWhile(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		c := o.phone(o.karim)
		o.message("\u09a8\u09cb\u099f\u09bf\u09b6")
		sent := o.send(c, answers{Name: "Rina"}, "accepted")
		var copy osptest.Copy
		o.sync(c, &copy)
		all := len(copy.Objects)
		late := o.pack(c, answers{Name: "Late", Photo: snapshot("1.jpg", 2000)})
		status := func(s string) {
			t.Helper()
			o.write(func(t *store.Tx) error {
				if err := t.MustChange(`UPDATE projects SET status = ? WHERE id = ?`, s, o.project); err != nil {
					return err
				}
				if err := o.forms.ProjectChanged(t, o.project); err != nil {
					return err
				}
				return t.Changed("project", o.project, o.project, "")
			})
			o.sync(c, &copy)
		}
		status("archived")
		if len(copy.Objects) != 2 { // the site and the account
			t.Fatalf("%v", copy.Objects)
		}
		o.push(c, late, "accepted")
		o.sync(c, &copy)
		if len(copy.Objects) != 2 {
			t.Fatalf("%v", copy.Objects)
		}
		status("active")
		if len(copy.Objects) != all+1 || len(reviews(t, &copy)) != 2 || reviews(t, &copy)[sent.Instance].Form != o.form {
			t.Fatalf("%v", copy.Objects)
		}
		o.complete(o.karim, &copy)
	})
}
