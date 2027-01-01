// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/data"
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
