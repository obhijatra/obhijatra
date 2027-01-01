// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// TestADayWithAnotherSurveyApp goes through what somebody does with such an app, from the first list of forms to
// a correction.
func TestADayWithAnotherSurveyApp(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		phone, a := o.connect(o.karim)

		// Fetch the forms.
		forms := a.formList()
		if len(forms) != 1 || forms[0].FormID != "household" || forms[0].Version != "1" || forms[0].Name == "" {
			t.Fatalf("%+v", forms)
		}
		form := a.fetch(forms[0].DownloadURL)
		if forms[0].Hash != "md5:"+md5Of(form) || !strings.Contains(string(form), `id="household"`) {
			t.Errorf("the form is another one than the list says")
		}
		files := a.manifest(forms[0])
		for _, f := range files {
			if f.Hash != "md5:"+md5Of(a.fetch(f.DownloadURL)) {
				t.Errorf("%s is another file than the manifest says", f.Filename)
			}
		}
		if len(files) != 2 || files["logo.png"].Type != "" || files["villages.csv"].Type != "entityList" || files["villages.csv"].IntegrityURL == "" {
			t.Errorf("%+v", files)
		}
		rows := string(a.fetch(files["villages.csv"].DownloadURL))
		if !strings.Contains(rows, o.village.ID) || !strings.Contains(rows, "পূর্ব গ্রাম") {
			t.Errorf("%s", rows)
		}

		// Send a record that makes a village, with two files.
		started := o.s.Clock.Ms()
		made := id.Random()
		ended := time.UnixMilli(started - 60_000).UTC()
		one, doc := record(answers{End: ended.In(time.FixedZone("", 6*3600)).Format("2006-01-02T15:04:05.000-07:00"), Name: "উত্তর গ্রাম",
			Photo: "1690000000001.jpg", Voice: "ছবি কথা.m4a", Wells: "3", New: made})
		photo, voice := sent{name: "1690000000001.jpg", kind: "image/jpeg", content: "a photo"}, sent{name: "ছবি কথা.m4a", kind: "audio/mp4", content: "a voice"}
		a.gives(a.submit(doc, photo, voice), http.StatusCreated, "stored")
		r := o.find(one)
		if r == nil || r.FilesMissing != 0 || o.file(r, photo.name) != "a photo" || o.file(r, voice.name) != "a voice" {
			t.Fatalf("%+v", r)
		}
		if r.Source != "openrosa" || r.Account != o.karim.ID || r.Device != phone.ID || r.MadeWith.Model != "Red phone" || !strings.HasPrefix(r.MadeWith.App, "org.odk.collect") || r.CompletedAt != ended.UnixMilli() {
			t.Errorf("%+v", r)
		}
		var village store.Entity
		o.read(func(t *store.Tx) (err error) { village, err = t.EntityByID(o.list.ID, made); return err })
		if village.Label != "উত্তর গ্রাম" {
			t.Errorf("%+v", village)
		}

		// The manifest has changed with the list, and the new row is there.
		now := a.manifest(forms[0])["villages.csv"]
		rows = string(a.fetch(now.DownloadURL))
		if now.Hash == files["villages.csv"].Hash || now.Hash != "md5:"+md5Of([]byte(rows)) || !strings.Contains(rows, made) {
			t.Errorf("the list did not change: %s", rows)
		}

		// The app missed the answer and sends everything again. Nothing is there twice.
		a.gives(a.submit(doc, photo, voice), http.StatusCreated, "stored")
		// Then somebody corrects the record on the phone, and keeps one photo.
		two, edit := record(answers{Replaces: one, Name: "দক্ষিণ গ্রাম", Photo: photo.name, Wells: "4"})
		a.gives(a.submit(edit, photo), http.StatusCreated, "stored")
		if o.records() != 1 || o.find(two).ID != r.ID || o.find(two).Rev != 2 {
			t.Errorf("%d records, %+v", o.records(), o.find(two))
		}

		// The office sees when the phone was last there and what app it has.
		o.read(func(t *store.Tx) (err error) { phone, err = t.SurveyApp(phone.ID); return err })
		if phone.LastUsedAt < started || phone.Phone != a.device || !strings.HasPrefix(phone.App, "org.odk.collect.android/v2026") {
			t.Errorf("%+v", phone)
		}
		// It had to be asked for its password once.
		if a.wanted != 1 {
			t.Errorf("asked for the password %d times in %d requests", a.wanted, a.asked)
		}
	})
}
