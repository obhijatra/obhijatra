// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func photo(name, content string) sent { return sent{name: name, kind: "image/jpeg", content: content} }

// TestARecordInSeveralRequests: the app divides a large record. Only the last request makes it complete.
func TestARecordInSeveralRequests(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		instance, doc := record(answers{Name: "Rina", Photo: "a.jpg", Voice: "b.m4a"})
		large := strings.Repeat("0123456789abcdef", 6<<16) // more than half of what one request should hold
		files := []sent{photo("a.jpg", "a"+large), {name: "b.m4a", kind: "audio/mp4", content: "b" + large}}

		// The line breaks after the first request, and the app begins anew.
		a.gives(a.post(theRecord(doc), files[0], sent{field: "*isIncomplete*", content: "yes"}), http.StatusCreated, "stored")
		if r := o.find(instance); r.FilesMissing != 1 || !slices.Equal(r.Missing, []string{"b.m4a"}) {
			t.Errorf("%+v", r)
		}
		asked := a.asked
		a.gives(a.submit(doc, files...), http.StatusCreated, "stored")
		if got := a.asked - asked; got != 3 {
			t.Errorf("%d requests, want a question and two parts", got)
		}
		r := o.find(instance)
		if o.records() != 1 || r.FilesMissing != 0 || r.Rev != 1 || o.file(r, "a.jpg") != files[0].content || o.file(r, "b.m4a") != files[1].content {
			t.Errorf("%d records, %+v", o.records(), r)
		}
		if loose := o.unused(); len(loose) != 0 {
			t.Errorf("files that belong to nothing: %q", loose)
		}
	})
}

// TestPartsInAnyOrder: the files may come first, and there may be fields that mean nothing here.
func TestPartsInAnyOrder(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		instance, doc := record(answers{Name: "Rina", Photo: "a.jpg", Voice: "b.m4a"})
		a.gives(a.post(sent{field: "deviceID", content: "x"}, photo("a.jpg", "a"), theRecord(doc), sent{field: "odd", content: strings.Repeat("x", 60_000)},
			sent{name: "b.m4a", field: "another name", content: "b"}), http.StatusCreated, "stored")
		if r := o.find(instance); r.FilesMissing != 0 || o.file(r, "a.jpg") != "a" || o.file(r, "b.m4a") != "b" {
			t.Errorf("%+v", r)
		}
		// The record alone, and under no name of a file.
		instance, doc = record(answers{Name: "Mina"})
		a.gives(a.post(sent{field: "xml_submission_file", content: doc}), http.StatusCreated, "stored")
		if o.find(instance) == nil {
			t.Error("the record is not there")
		}
	})
}

// TestNamesOfFiles: apps and phones do not agree on how the name of a file is written.
func TestNamesOfFiles(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		for given, named := range map[string]string{
			"IMG_1.JPG":                      "img_1.jpg",
			"\u09ab\u09df\u09b8\u09be.jpg":   "\u09ab\u09af\u09bc\u09b8\u09be.jpg", // one letter as one sign, and as two
			"e\u0301.jpg":                    "\u00e9.jpg",
			`/data/user/0/app/files/new.jpg`: "new.jpg",
		} {
			for _, recordFirst := range []bool{true, false} {
				instance, doc := record(answers{Name: "Rina", Photo: named})
				parts := []sent{theRecord(doc), photo(given, "a")}
				if !recordFirst {
					slices.Reverse(parts)
				}
				a.gives(a.post(parts...), http.StatusCreated, "stored")
				if r := o.find(instance); r.FilesMissing != 0 || len(r.Files) != 1 {
					t.Errorf("%q for %q: %+v", given, named, r)
				}
			}
		}
		// Nobody guesses which of two files is meant.
		_, doc := record(answers{Name: "Rina", Photo: "b.jpg", Voice: "B.jpg"})
		a.gives(a.post(theRecord(doc), photo("B.JPG", "which one?")), http.StatusBadRequest, "fits two answers")
		a.gives(a.post(photo("B.JPG", "which one?"), theRecord(doc)), http.StatusBadRequest, "fits two answers")
	})
}

// TestFilesLeftOver: an app sends everything that lies with a record, also the photo of a question that went out of
// use. The record arrives, and so does the file, whatever request brings it.
func TestFilesLeftOver(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		_, b := o.connect(o.mina)
		for _, parts := range [][]string{{"record", "old.jpg"}, {"old.jpg", "record"}} {
			instance, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
			var first []sent
			for _, p := range parts {
				if first = append(first, photo(p, "left over")); p == "record" {
					first[len(first)-1] = theRecord(doc)
				}
			}
			a.gives(a.post(first...), http.StatusCreated, "stored")
			a.gives(a.post(theRecord(doc), photo("a.jpg", "a"), photo("older.jpg", "left over too")), http.StatusCreated, "stored")
			a.gives(a.post(theRecord(doc), photo("a.jpg", "a"), photo("old.jpg", "left over")), http.StatusCreated, "stored") // once more
			a.gives(a.post(theRecord(doc), photo("old.jpg", "another photo")), http.StatusConflict, "is here already")
			b.gives(b.post(theRecord(doc), photo("new.jpg", "from somebody else")), http.StatusConflict, "is here already")
			r := o.find(instance)
			if r.FilesMissing != 0 || len(r.Missing) != 0 || !slices.Equal(r.Extra, []string{"old.jpg", "older.jpg"}) || o.file(r, "old.jpg") != "left over" || o.file(r, "a.jpg") != "a" {
				t.Errorf("%+v", r)
			}
		}
		if loose := o.unused(); len(loose) != 2 {
			t.Errorf("files that belong to nothing, apart from those of refused requests: %q", loose)
		}
		// Nobody fills the disk that way: a record has 500 files at most, in however many requests they come.
		_, doc := record(answers{Name: "Rina"})
		for i := range 3 {
			many := []sent{theRecord(doc)}
			for n := range 200 {
				many = append(many, photo(fmt.Sprintf("%d-%d.jpg", i, n), "x"))
			}
			if r := a.post(many...); i < 2 {
				a.gives(r, http.StatusCreated, "stored")
			} else {
				a.gives(r, http.StatusRequestEntityTooLarge, "more files")
			}
		}
	})
}

// TestRefusedRecords: nothing of a refused record stays, and the app is told why in words.
func TestRefusedRecords(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		_, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
		_, two := record(answers{Name: "Rina", Photo: "a.jpg", Voice: "b.m4a"})
		_, strange := record(answers{Name: "Rina", Version: "7"})
		other := testkit.Project(t, o.s, "Schools")
		o.plain(other, "school")
		noID := `<data id="household" version="1"><name>Rina</name></data>`
		deep := `<data id="household" version="1">` + strings.Repeat("<a>", 100_000) + `</data>`
		many := make([]sent, 0, 501)
		for i := range 500 {
			many = append(many, sent{field: fmt.Sprint("field", i), content: "x"})
		}
		for name, x := range map[string]struct {
			parts  []sent
			status int
			words  string
		}{
			"the same file twice":          {[]sent{theRecord(doc), photo("a.jpg", "a"), photo("a.jpg", "b")}, 400, "not a record"},
			"a file without a name":        {[]sent{theRecord(two), photo("a.jpg", "a"), {field: "b.m4a", kind: "audio/mp4", content: "b"}}, 400, "not a record"},
			"a file with a hidden name":    {[]sent{photo("..", "a"), theRecord(doc)}, 400, ""},
			"no record":                    {[]sent{photo("a.jpg", "a")}, 400, "not a record"},
			"nothing":                      {nil, 400, ""},
			"two records":                  {[]sent{theRecord(doc), theRecord(two)}, 400, "not a record"},
			"500 parts":                    {append(many, theRecord(doc)), 400, "not a record"},
			"a field without end":          {[]sent{{field: "x", content: strings.Repeat("x", 100_000)}, theRecord(doc)}, 400, "not a record"},
			"lines without end":            {[]sent{{field: strings.Repeat("x", 100_000), content: "x"}, theRecord(doc)}, 400, "not a record"},
			"a form that does not exist":   {[]sent{theRecord(strings.Replace(doc, "household", "nothing", 1))}, 404, "no form with this form ID"},
			"a version that does not":      {[]sent{theRecord(strange)}, 404, "no form with this form ID"},
			"the form of another project":  {[]sent{theRecord(strings.Replace(doc, "household", "school", 1))}, 404, "no form with this form ID"},
			"no ID":                        {[]sent{theRecord(noID)}, 422, "no ID that the server can use"},
			"no XML":                       {[]sent{theRecord("Rina")}, 422, "cannot read"},
			"no content":                   {[]sent{theRecord("")}, 422, "cannot read"},
			"another document":             {[]sent{theRecord(`<html><body/></html>`)}, 422, "cannot read"},
			"half a record":                {[]sent{theRecord(doc[:len(doc)-20])}, 422, "cannot read"},
			"a document type":              {[]sent{theRecord(`<!DOCTYPE data [<!ENTITY a "b">]>` + doc)}, 422, "cannot read"},
			"a bomb":                       {[]sent{theRecord(bomb)}, 422, "cannot read"},
			"a file of the server":         {[]sent{theRecord(`<!DOCTYPE data [<!ENTITY a SYSTEM "file:///etc/passwd">]><data id="household" version="1"><name>&a;</name></data>`)}, 422, "cannot read"},
			"too deep":                     {[]sent{theRecord(deep)}, 422, "cannot read"},
			"larger than a record may be":  {[]sent{theRecord(strings.Repeat(" ", 20<<20+1))}, 413, "larger than this server accepts"},
			"an ID longer than any may be": {[]sent{theRecord(strings.Replace(doc, "uuid:", "uuid:"+strings.Repeat("x", 5000), 1))}, 422, "no ID that the server can use"},
		} {
			r := a.post(x.parts...)
			if said := a.says(r); r.status != x.status || !strings.Contains(said, x.words) {
				t.Errorf("%s: %d %s", name, r.status, said)
			}
		}
		kind, body := multiple(theRecord(doc), photo("a.jpg", "a"))
		for name, x := range map[string]struct {
			kind   string
			body   []byte
			status int
		}{
			"no form":                 {"text/xml", []byte(doc), 400},
			"no kind":                 {"", body, 400},
			"no boundary":             {"multipart/form-data", body, 400},
			"a boundary without end":  {"multipart/form-data; boundary=" + strings.Repeat("x", 2000), body, 400},
			"the end is missing":      {kind, body[:len(body)-80], 400},
			"only the record arrived": {kind, body[:bytes.Index(body, []byte("a.jpg\""))], 400},
			"nothing arrived":         {kind, []byte{}, 400},
		} {
			if r := a.do("POST", a.base+"/submission", x.kind, x.body); r.status != x.status {
				t.Errorf("%s: %d %s", name, r.status, a.says(r))
			}
		}
		if o.records() != 0 {
			t.Errorf("%d records", o.records())
		}
		// After all that the same phone sends its record.
		a.gives(a.submit(doc, photo("a.jpg", "a")), http.StatusCreated, "stored")
	})
}

// bomb grows to gigabytes in a reader that believes it.
var bomb = func() string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE data [<!ENTITY a0 "ha">`)
	for i := range 30 {
		fmt.Fprintf(&b, `<!ENTITY a%d "&a%d;&a%d;">`, i+1, i, i)
	}
	b.WriteString(`]><data id="household" version="1"><name>&a30;</name></data>`)
	return b.String()
}()

func TestSameIDOtherAnswers(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		_, b := o.connect(o.mina)
		instance, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
		_, other := record(answers{Instance: instance, Name: "Mina", Photo: "a.jpg"})
		a.gives(a.post(theRecord(doc), photo("a.jpg", "a")), http.StatusCreated, "stored")
		a.gives(a.post(theRecord(other)), http.StatusConflict, "is here already")
		a.gives(a.post(theRecord(doc), photo("a.jpg", "another photo")), http.StatusConflict, "is here already")
		b.gives(b.post(theRecord(doc), photo("a.jpg", "another photo")), http.StatusConflict, "is here already")
		r := o.find(instance)
		if o.records() != 1 || r.Rev != 1 || o.file(r, "a.jpg") != "a" || r.Account != o.karim.ID {
			t.Errorf("%d records, %+v", o.records(), r)
		}
	})
}

// TestAClosedForm takes what belongs to a record that is here, and nothing new.
func TestAClosedForm(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		_, b := o.connect(o.mina)
		instance, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
		a.gives(a.post(theRecord(doc)), http.StatusCreated, "stored")
		o.setForm(forms.StatusClosing)
		_, late := record(answers{Name: "Late"})
		a.gives(a.post(theRecord(late)), http.StatusCreated, "stored")
		o.setForm(forms.StatusClosed)
		_, later := record(answers{Name: "Later"})
		a.gives(a.post(theRecord(later)), http.StatusForbidden, "does not take records any more")
		_, edit := record(answers{Replaces: instance, Name: "Edited", Photo: "a.jpg"})
		a.gives(a.post(theRecord(edit)), http.StatusForbidden, "does not take records any more")
		b.gives(b.post(theRecord(doc), photo("a.jpg", "a")), http.StatusForbidden, "does not take records any more")
		a.gives(a.post(theRecord(doc), photo("a.jpg", "a")), http.StatusCreated, "stored")
		if r := o.find(instance); o.records() != 2 || r.FilesMissing != 0 || r.Rev != 1 {
			t.Errorf("%d records, %+v", o.records(), r)
		}
	})
}

// TestEndToEndEncryptedForms: what such an app sends was never sealed, so it must not look as if it had been. Once a
// form is encrypted nobody gets it any more, and what phones still have from before waits for a person.
func TestEndToEndEncryptedForms(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		form, _ := o.plain(o.project, "private")
		send := func() (string, reply) {
			instance := "uuid:" + id.Random()
			return instance, a.post(theRecord(`<data id="private" version="1"><name>Rina</name><meta><instanceID>` + instance + `</instanceID></meta></data>`))
		}
		before, r := send()
		a.gives(r, http.StatusCreated, "The record is stored.")
		o.seal(form)
		if slices.ContainsFunc(a.formList(), func(f listed) bool { return f.FormID == "private" }) {
			t.Error("the form is still offered")
		}
		after, r := send()
		a.gives(r, http.StatusCreated, "has to look at it")
		if one, two := o.findIn(form, before), o.findIn(form, after); one.Quarantine != "" || two.Quarantine != "not_encrypted" || two.Mode != "sealed" {
			t.Errorf("%q, %q %s", one.Quarantine, two.Quarantine, two.Mode)
		}
	})
}

// TestAnEditBeforeItsRecord: it waits, takes its files, and joins the record when that comes.
func TestAnEditBeforeItsRecord(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		first, doc := record(answers{Name: "Rina"})
		second, edit := record(answers{Name: "Rina Das", Replaces: first, Photo: "a.jpg"})
		a.gives(a.post(theRecord(edit)), http.StatusCreated, "has to look at it")
		a.gives(a.post(theRecord(edit), photo("a.jpg", "a")), http.StatusCreated, "stored")
		if r := o.find(second); r.Quarantine != "original_missing" || r.FilesMissing != 0 {
			t.Errorf("%+v", r)
		}
		a.gives(a.post(theRecord(doc)), http.StatusCreated, "stored")
		r := o.find(second)
		if o.records() != 1 || r.Quarantine != "" || r.RootInstance != first || r.CurrentInstance != second || o.file(r, "a.jpg") != "a" {
			t.Errorf("%d records, %+v", o.records(), r)
		}
	})
}

// slowly sends a record whose file stays on the way until somebody writes the rest to the pipe.
func (a *app) slowly(doc, file string) (rest *io.PipeWriter, answer func() (reply, error)) {
	a.t.Helper()
	if r := a.do("HEAD", a.base+"/submission", "", nil); r.status != http.StatusNoContent {
		a.t.Fatalf("%d", r.status)
	}
	kind, body := multiple(theRecord(doc), photo(file, "begins"))
	cut := bytes.LastIndex(body, []byte("begins")) + 3
	in, out := io.Pipe()
	type said struct {
		reply
		err error
	}
	done := make(chan said, 1)
	go func() {
		r, err := a.request("POST", a.base+"/submission", kind, in)
		_ = in.CloseWithError(errors.New("the server has answered"))
		done <- said{r, err}
	}()
	if _, err := out.Write(body[:cut]); err != nil {
		a.t.Fatal(err)
	}
	return out, func() (reply, error) {
		_, _ = out.Write(body[cut:])
		_ = out.Close()
		s := <-done
		return s.reply, s.err
	}
}

// TestChangesDuringAnUpload: a large file takes a quarter of an hour. What was allowed when it began may not be
// any more when it ends.
func TestChangesDuringAnUpload(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		boss := o.owner()
		for name, x := range map[string]struct {
			meanwhile func(phone store.SurveyApp)
			undo      func()
			status    int
			words     string
		}{
			"nothing happens": {func(store.SurveyApp) {}, func() {}, 201, "stored"},
			"the access is ended": {func(p store.SurveyApp) {
				o.must(openrosa.Access{Site: o.s}.End(ctx, o.may(authz.DevicesManage), p.ID, people.Origin{}))
			}, func() {}, 401, "has ended"},
			"the person is switched off": {func(store.SurveyApp) { o.switched(boss, "disabled") }, func() { o.switched(boss, "active") }, 401, "has ended"},
			"the person loses the role": {func(store.SurveyApp) { o.exec(`UPDATE grants SET expires_at = 1 WHERE account_id = ?`, o.karim.ID) },
				func() { o.exec(`UPDATE grants SET expires_at = NULL WHERE account_id = ?`, o.karim.ID) }, 403, "may not send"},
			"the form is closed":       {func(store.SurveyApp) { o.setForm(forms.StatusClosed) }, func() { o.setForm(forms.StatusOpen) }, 403, "any more"},
			"such apps are not let in": {func(store.SurveyApp) { o.letIn(false) }, func() { o.letIn(true) }, 404, "does not let"},
			"somebody else has the form": {func(store.SurveyApp) {
				o.must(o.forms.SetPeople(ctx, o.form, forms.AccessListed, []string{o.mina.ID}, o.by()))
			}, func() { o.must(o.forms.SetPeople(ctx, o.form, forms.AccessProject, nil, o.by())) }, 403, "may not send"},
		} {
			phone, a := o.connect(o.karim)
			instance, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
			_, answer := a.slowly(doc, "a.jpg")
			x.meanwhile(phone)
			r, err := answer()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if said := a.says(r); r.status != x.status || !strings.Contains(said, x.words) {
				t.Errorf("%s: %d %s", name, r.status, said)
			}
			x.undo()
			if got := o.find(instance) != nil; got != (x.status == 201) {
				t.Errorf("%s: the record is there: %v", name, got)
			}
		}
	})
}

func (o *office) switched(who authz.Principal, status string) {
	o.t.Helper()
	o.must(people.Service{Site: o.s}.Update(ctx, who, store.Account{ID: o.karim.ID, Name: o.karim.Name, Email: o.karim.Email, Language: "en", Status: status}, people.Origin{}))
}

// TestTheSameRecordTwiceAtOnce: an app that lost its connection tries again while the server still works on the
// first try.
func TestTheSameRecordTwiceAtOnce(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		instance, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
		a.formList()
		var all sync.WaitGroup
		for range 4 {
			again := *a // each with counters of its own
			all.Go(func() {
				if r := again.post(theRecord(doc), photo("a.jpg", "a")); r.status != http.StatusCreated {
					t.Errorf("%d %s", r.status, r.body)
				}
			})
		}
		all.Wait()
		if r := o.find(instance); o.records() != 1 || r.Rev != 1 || r.FilesMissing != 0 {
			t.Errorf("%d records, %+v", o.records(), r)
		}
	})
}

// TestTooManyAtOnce: one phone cannot take up the places of all others.
func TestTooManyAtOnce(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	_, b := o.connect(o.mina)
	_, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
	var answers []func() (reply, error)
	for range 4 {
		one := *a
		_, answer := one.slowly(doc, "a.jpg")
		answers = append(answers, answer)
	}
	until(t, "four records are on their way", func() bool { return o.apps.Sending() == 4 })
	r := a.post(theRecord(doc))
	if a.gives(r, http.StatusServiceUnavailable, "busy"); r.header.Get("Retry-After") == "" {
		t.Errorf("%v", r.header)
	}
	b.gives(b.post(theRecord(doc)), http.StatusCreated, "stored")
	for i, answer := range answers {
		if r, err := answer(); err != nil || r.status != http.StatusConflict { // the other person's was first
			t.Errorf("%d: %d %v", i, r.status, err)
		}
	}
	if got := o.apps.Sending(); got != 0 {
		t.Errorf("%d places stay taken", got)
	}
	a.gives(a.post(theRecord(strings.Replace(doc, "uuid:", "uuid:2-", 1))), http.StatusCreated, "stored")
}

// TestLargeRecords: one with many answers is taken, but a phone has only one of them on its way at a time.
func TestLargeRecords(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	_, b := o.connect(o.mina)
	large := strings.Repeat("many words ", 2<<20/11)
	instance, doc := record(answers{Name: "Rina", Wells: large, Photo: "a.jpg"})
	one := *a
	_, answer := one.slowly(doc, "a.jpg")
	until(t, "the large record is there", func() bool { return o.apps.Large() == 1 })
	_, second := record(answers{Name: "Rina", Wells: large})
	_, small := record(answers{Name: "Rina"})
	a.gives(a.post(theRecord(second)), http.StatusServiceUnavailable, "busy")
	a.gives(a.post(theRecord(small)), http.StatusCreated, "stored")
	b.gives(b.post(theRecord(second)), http.StatusCreated, "stored")
	if r, err := answer(); err != nil || r.status != http.StatusCreated {
		t.Errorf("%d %v", r.status, err)
	}
	if r := o.find(instance); r == nil || !strings.Contains(string(r.Data), "many words many words") {
		t.Error("the large record is not there")
	}
	if got := o.apps.Large(); got != 0 {
		t.Errorf("%d places stay taken", got)
	}
}

// TestNoRoom: the record stays on the phone until somebody has made room, and the server does not read it.
func TestNoRoom(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	_, doc := record(answers{Name: "Rina"})
	s.Config.KeepFree = 1 << 62
	r := a.post(theRecord(doc))
	a.gives(r, http.StatusServiceUnavailable, "no room left")
	if r.header.Get("Retry-After") == "" {
		t.Errorf("%v", r.header)
	}
	a.formList()
	s.Config.KeepFree = 0
	c.Add(time.Minute)
	a.gives(a.post(theRecord(doc)), http.StatusCreated, "stored")
}

// endless never ends.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

// TestTooLarge: a file, a request and a header that go on for ever.
func TestTooLarge(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	testkit.Settings(t, s, func(n *site.Settings) { n.Policy.MaxFileBytes = 1 << 20 })
	_, a := o.connect(o.karim)
	_, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
	a.gives(a.post(theRecord(doc), photo("a.jpg", strings.Repeat("x", 1<<20+1))), http.StatusRequestEntityTooLarge, "larger than this server accepts")
	a.gives(a.post(theRecord(doc), photo("a.jpg", strings.Repeat("x", 1<<20))), http.StatusCreated, "stored")

	kind, body := multiple(theRecord(doc), photo("a.jpg", "a"))
	behind, beforeFile := bytes.Clone(body), body[:bytes.LastIndex(body, []byte("a"))+1]
	for name, x := range map[string]struct {
		body io.Reader
	}{
		"a file":              {io.MultiReader(bytes.NewReader(beforeFile), endless{})},
		"after the last part": {io.MultiReader(bytes.NewReader(behind), endless{})},
		"no part at all":      {endless{}},
		"lines before a part": {io.MultiReader(bytes.NewReader(body[:bytes.Index(body, []byte("Content-Type"))]), endless{})},
	} {
		// The server answers while the app still sends, and then hangs up. So the app may see either.
		one := *a
		limited, cancel := context.WithTimeout(ctx, testkit.Allowed(30*time.Second))
		r, err := one.request("POST", a.base+"/submission", kind, whileAlive{limited, x.body})
		if err == nil && r.status != http.StatusRequestEntityTooLarge && r.status != http.StatusBadRequest {
			t.Errorf("%s: %d", name, r.status)
		}
		if limited.Err() != nil {
			t.Errorf("%s: the server reads for ever", name)
		}
		cancel()
	}
	// Announced as larger than all that the server takes: it does not even begin.
	r, err := http.NewRequestWithContext(ctx, "POST", a.base+"/submission", io.LimitReader(endless{}, 1<<40))
	o.must(err)
	r.ContentLength = 1 << 40
	r.Header.Set("Expect", "100-continue")
	r.Header.Set("Content-Type", kind)
	a.authorise(r)
	res, err := (&http.Client{Transport: &http.Transport{ExpectContinueTimeout: time.Minute, DisableKeepAlives: true}}).Do(r)
	o.must(err)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("%d", res.StatusCode)
	}
	if got := o.records(); got != 1 {
		t.Errorf("%d records", got)
	}
	if got := o.apps.Sending(); got != 0 {
		t.Errorf("%d places stay taken", got)
	}
}

type whileAlive struct {
	ctx context.Context
	r   io.Reader
}

func (w whileAlive) Read(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.r.Read(p)
}

// TestTheLineBreaks: a phone leaves the network in the middle of a file. Nothing stays taken, and the record
// comes whole the next time.
func TestTheLineBreaks(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	a.formList()
	instance, doc := record(answers{Name: "Rina", Photo: "a.jpg"})
	kind, body := multiple(theRecord(doc), photo("a.jpg", strings.Repeat("x", 100_000)))
	var d net.Dialer
	line, err := d.DialContext(ctx, "tcp", strings.TrimPrefix(o.srv.URL, "http://"))
	o.must(err)
	r, err := http.NewRequestWithContext(ctx, "POST", a.base+"/submission", bytes.NewReader(body))
	o.must(err)
	r.Header.Set("Content-Type", kind)
	a.authorise(r)
	var all bytes.Buffer
	o.must(r.Write(&all))
	_, err = line.Write(all.Bytes()[:all.Len()-50_000])
	o.must(err)
	until(t, "the record is on its way", func() bool { return o.apps.Sending() == 1 })
	o.must(line.Close())
	until(t, "the place is free again", func() bool { return o.apps.Sending() == 0 })
	if o.find(instance) != nil {
		t.Error("half a record was stored")
	}
	a.gives(a.submit(doc, photo("a.jpg", "a")), http.StatusCreated, "stored")
}

// TestInTwoLanguages: nobody knows which language whoever holds the phone reads.
func TestInTwoLanguages(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	testkit.Settings(t, s, func(n *site.Settings) { n.Languages = []string{"bn", "en"} })
	_, a := o.connect(o.karim)
	_, doc := record(answers{Name: "Rina"})
	r := a.post(theRecord(doc))
	a.gives(r, http.StatusCreated, "রেকর্ডটি জমা হয়েছে। The record is stored.")
	if !strings.Contains(string(r.body), `nature="submit_success"`) {
		t.Errorf("%s", r.body)
	}
	r = a.post()
	if a.gives(r, http.StatusBadRequest, "This is not a record"); !strings.Contains(string(r.body), `nature="submit_error"`) {
		t.Errorf("%s", r.body)
	}
}
