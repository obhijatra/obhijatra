// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// surveyApp gives the collector a phone with another survey app.
func (w *world) surveyApp() store.SurveyApp {
	w.t.Helper()
	a := store.SurveyApp{ID: id.New(), Project: w.project, Account: w.collector.Account, Name: "Tablet 4", Username: "karim-22aa", Secret: []byte("x"), CreatedAt: 1}
	err := w.s.DB.Write(ctx, func(tx *store.Tx) error {
		if err := tx.CreateSurveyApp(a); err != nil {
			return err
		}
		return tx.SurveyAppUsed(a.ID, "Collect/1", "collect:1", 2)
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func TestRecordsOfAnotherSurveyApp(t *testing.T) {
	each(t, editable, func(w *world) {
		phone := w.surveyApp()
		who := w.collector.OnSurveyApp(phone.ID, w.project)
		send := func(instance, replaces, want string, files ...data.File) string {
			w.t.Helper()
			r := rec(instance, replaces, `{"name":"Rina"}`)
			r.Files = []string{"a.jpg", "b.jpg"}
			in := w.incoming(who, r, files...)
			in.Source, in.Device = "openrosa", phone.ID
			out := w.receive(who, in)
			if got := out.Status + " " + out.Reason; got != want {
				w.t.Fatalf("%s: %q, want %q", instance, got, want)
			}
			return out.Submission
		}

		// An edit can overtake its record here too. It waits, takes its files, and joins the record.
		two := send("uuid:2", "uuid:1", "quarantined original_missing", w.file("a.jpg", "a"))
		want(w.t, "the same record", send("uuid:2", "uuid:1", "duplicate ", w.file("b.jpg", "b")), two)
		want(w.t, "files missing", w.get(two).FilesMissing, 0)
		one := send("uuid:1", "", "accepted ")
		want(w.t, "together", w.story(one), "1=uuid:1 2=uuid:2 now uuid:2")
		got := w.get(one)
		want(w.t, "files", say(len(got.Files), got.FilesMissing), "2 0")
		want(w.t, "made with", got.MadeWith, data.RecordDevice{Model: "Tablet 4", App: "Collect/1"})

		// Somebody else sends the same bytes, with a file that is not here. If that were taken for a success,
		// their app would delete the file.
		three := send("uuid:3", "", "accepted ")
		r := rec("uuid:3", "", `{"name":"Rina"}`)
		r.Files = []string{"a.jpg", "b.jpg"}
		w.sendFrom("openrosa", w.manager, r, "rejected hash_conflict", w.file("a.jpg", "a"))
		w.sendFrom("openrosa", w.manager, r, "duplicate")
		want(w.t, "files missing", w.get(three).FilesMissing, 2)
	})
}

// TestEditsFromAnotherSurveyApp: such a phone never has the right to correct records, whatever role its person
// has, also when the edit came before its record.
func TestEditsFromAnotherSurveyApp(t *testing.T) {
	each(t, "", func(w *world) {
		who := w.manager.OnSurveyApp("app", w.project)
		send := func(instance, replaces, want string) string {
			w.t.Helper()
			in := w.incoming(who, rec(instance, replaces, `{"name":"Rina"}`))
			in.Source, in.Device = "openrosa", "app"
			out := w.receive(who, in)
			if got := out.Status + " " + out.Reason; got != want {
				w.t.Fatalf("%s: %q, want %q", instance, got, want)
			}
			return out.Submission
		}
		one := send("uuid:1", "", "accepted ")
		send("uuid:2", "uuid:1", "quarantined edit_not_allowed")
		send("uuid:4", "uuid:3", "quarantined original_missing")
		want(w.t, "came after its edit", w.story(send("uuid:3", "", "accepted ")), "1=uuid:3 2=uuid:4! now uuid:3")
		want(w.t, "with a phone that is not known", w.get(one).MadeWith, data.RecordDevice{})

		// Somebody else's record stays untouched.
		w.send(w.collector, rec("uuid:5", "", `{}`), "accepted")
		send("uuid:6", "uuid:5", "quarantined edit_not_allowed")
	})
}

// TestFilesAfterACorrection: a record comes in several requests, and somebody at the office corrects it in between.
// What arrives after that belongs to the corrected record too, and other programs hear of it.
func TestFilesAfterACorrection(t *testing.T) {
	each(t, editable, func(w *world) {
		hook := w.hook(w.project, "", data.HookKinds...)
		phone := w.surveyApp()
		who := w.collector.OnSurveyApp(phone.ID, w.project)
		r := rec("uuid:1", "", `{"name":"Rina","photo":"a.jpg","visit":{"voice":"b.m4a"}}`)
		r.Files = []string{"a.jpg", "b.m4a", "c.jpg"}
		send := func(status string, files ...data.File) string {
			w.t.Helper()
			in := w.incoming(who, r, files...)
			in.Source, in.Device = "openrosa", phone.ID
			out := w.receive(who, in)
			want(w.t, "status", out.Status, status)
			return out.Submission
		}
		correct := func(instance, replaces string, files []string, c data.Correction) {
			w.t.Helper()
			now := rec(instance, replaces, `{"name":"Rina Das","photo":"a.jpg"}`)
			now.Files = files
			c.XML, c.Reason = datatest.XML(now), "Name was misspelt"
			if _, err := w.svc.Correct(ctx, w.scope(w.manager, authz.SubmissionEdit), sub(w, "uuid:1"), c, data.Origin{}); err != nil {
				w.t.Fatal(err)
			}
		}
		state := func() string {
			w.t.Helper()
			got, names := w.get(sub(w, "uuid:1")), []string{}
			for _, f := range got.Files {
				names = append(names, f.Name)
			}
			return say(got.Rev, got.FilesMissing, strings.Join(names, " "))
		}

		one := send("accepted", w.file("a.jpg", "a"))
		want(w.t, "at first", state(), "1 2 a.jpg")
		// The page of the office was opened before a.jpg had come, so it does not ask to keep it.
		correct("uuid:2", "uuid:1", []string{"a.jpg", "b.m4a"}, data.Correction{})
		want(w.t, "corrected", state(), "2 1 a.jpg")
		want(w.t, "the same record", send("duplicate", w.file("b.m4a", "b"), w.file("c.jpg", "c")), one)
		want(w.t, "with what came later", state(), "2 0 a.jpg b.m4a")
		want(w.t, "nothing new", send("duplicate", w.file("b.m4a", "b")), one)
		want(w.t, "told", w.told(hook), "received 1, changed 2, changed 2")

	})
}

// sub finds the record with this instance.
func sub(w *world, instance string) (id string) {
	w.t.Helper()
	err := w.s.DB.Read(ctx, func(tx *store.Tx) error {
		rs, err := tx.RevisionsByInstance(w.form.ID, instance)
		if err == nil {
			id = rs[0].Submission
		}
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}
