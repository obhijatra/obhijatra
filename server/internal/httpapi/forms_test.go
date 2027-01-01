// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func (b *browser) stream(method, path string, body io.Reader) *http.Response {
	b.t.Helper()
	r, err := http.NewRequestWithContext(context.Background(), method, b.base+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func (b *browser) formFile(project, content string) string {
	b.t.Helper()
	res := b.stream("POST", "/api/v1/projects/"+project+"/uploads", strings.NewReader(content))
	var out UploadOut
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 200 || out.Size != int64(len(content)) || out.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(content))) {
		b.t.Fatalf("%d %+v %v", res.StatusCode, out, err)
	}
	return out.SHA256
}

// household is a realistic form with every type of question.
func household(t *testing.T, version string) string {
	t.Helper()
	b, err := os.ReadFile("../xform/testdata/household.xml")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(b), `version="2026122601"`, `version="`+version+`"`, 1)
}

func small(version, kind string) string {
	return `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"><h:head><h:title>পাতা</h:title><model><instance><data id="a/b" version="` + version + `"><n/></data></instance><bind nodeset="/data/n" type="` + kind + `"/></model></h:head><h:body><input ref="/data/n"><label>N</label></input></h:body></h:html>`
}

func TestFormLife(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		b := w.as("Rina Das", "form-designer", p)
		workbook := `{"sheets": [{"name": "survey"}]}`
		draft := FormDraftIn{XForm: b.formFile(p, household(t, "1")), Source: b.formFile(p, "the sheet"), SourceName: "ঘর.xlsx", Workbook: b.formFile(p, workbook), Converter: forms.Converter{Name: "converter", Version: "1"}}
		var f FormOut
		b.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Name: "Household visit", Draft: draft}, &f)
		at := "/api/v1/forms/" + f.ID
		if f.Status != "draft" || f.Draft == nil || f.Draft.Version != "1" || f.VersionID != "" || !f.Settings.AutoSend || f.Encryption.Mode != "sealed" || f.Project != p {
			t.Fatalf("%+v", f)
		}
		var d FormDraftOut
		b.ok("GET", at+"/draft", nil, &d)
		if d.Draft.Schema.ID != f.XMLFormID || len(d.Draft.Schema.Fields) < 20 || !d.Draft.HasWorkbook || d.Draft.Version.Converter.Name != "converter" || len(d.Missing) == 0 || len(d.Blocks) != 1 {
			t.Fatalf("%+v", d)
		}
		status, body := b.do("POST", at+"/publish", PublishIn{Base: d.Draft.Version.SavedAt, AcceptWarnings: true})
		var problem Problem
		if err := json.Unmarshal(body, &problem); err != nil || status != 422 || problem.Code != "files_missing" || len(problem.Fields) != len(d.Missing) {
			t.Errorf("%d %s", status, body)
		}

		draft.Base = d.Draft.Version.SavedAt
		draft.Workbook = ""
		for i, m := range d.Missing {
			draft.Files = append(draft.Files, FormFileIn{Name: m.Name, SHA256: b.formFile(p, strings.Repeat("x", i+1))})
		}
		b.ok("PUT", at+"/draft", draft, &d)
		b.fails("PUT", at+"/draft", draft, "draft_changed")
		if len(d.Blocks) != 0 || len(d.Missing) != 0 || !d.Draft.HasWorkbook || d.Unfinished || d.SavedBy.Name != "Rina Das" || d.SavedBy.ID == "" {
			t.Fatalf("%+v", d)
		}
		// Built on the screen, and at the moment with a mistake.
		half := draft
		half.Base, half.Workbook, half.Unfinished = d.Draft.Version.SavedAt, b.formFile(p, `{"sheets": []}`), true
		b.ok("PUT", at+"/draft", half, &d)
		b.ok("GET", at, nil, &f)
		if !d.Unfinished || len(d.Blocks) != 1 || d.Blocks[0] != "draft_unfinished" || !f.Draft.Unfinished {
			t.Fatalf("%+v", d)
		}
		b.fails("POST", at+"/publish", PublishIn{Base: d.Draft.Version.SavedAt, AcceptWarnings: true}, "draft_unfinished")
		draft.Base, draft.Workbook = d.Draft.Version.SavedAt, b.formFile(p, workbook)
		b.ok("PUT", at+"/draft", draft, &d)
		b.ok("POST", at+"/publish", PublishIn{Base: d.Draft.Version.SavedAt, Notes: "first", AcceptWarnings: true}, &f)
		if f.Status != "open" || f.Version != "1" || f.VersionID == "" || f.Draft != nil {
			t.Fatalf("%+v", f)
		}
		b.fails("GET", at+"/draft", nil, "no_draft")
		var list []FormOut
		b.ok("GET", "/api/v1/projects/"+p+"/forms", nil, &list)
		if len(list) != 1 || list[0].ID != f.ID || list[0].Records == nil || *list[0].Records != 0 {
			t.Errorf("%+v", list)
		}
		var vs []FormVersionOut
		b.ok("GET", at+"/versions", nil, &vs)
		if len(vs) != 1 || vs[0].PublishedBy != "Rina Das" || vs[0].Notes != "first" || vs[0].State != "published" {
			t.Errorf("%+v", vs)
		}
		var v FormVersionDetail
		b.ok("GET", at+"/versions/"+f.VersionID, nil, &v)
		if v.Schema.Version != "1" || len(v.Files) != len(draft.Files) || !v.HasWorkbook || v.Version.PublishedBy != "Rina Das" {
			t.Errorf("%+v", v)
		}

		// Downloads
		get := func(path, want, kind, name string) {
			t.Helper()
			res := b.stream("GET", at+"/versions/"+f.VersionID+path, nil)
			got, err := io.ReadAll(res.Body)
			disposition, params, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
			if err != nil || res.StatusCode != 200 || path != "/workbook" && string(got) != want {
				t.Errorf("%s: %d %.80q %v", path, res.StatusCode, got, err)
			}
			if disposition != "attachment" || params["filename"] != name || res.Header.Get("Content-Type") != kind || res.Header.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: %v", path, res.Header)
			}
		}
		get("/xform", household(t, "1"), "application/octet-stream", f.XMLFormID+"-1.xml")
		get("/source", "the sheet", "application/octet-stream", "ঘর.xlsx")
		get("/workbook", workbook, "application/json", f.XMLFormID+".json")
		get("/files/"+escape(v.Files[0].Name), strings.Repeat("x", int(v.Files[0].Size)), v.Files[0].Type, v.Files[0].Name)
		b.fails("GET", at+"/versions/"+f.VersionID+"/files/none.csv", nil, "not_found")

		in := FormIn{Name: "Visit", Status: "closing", Access: "listed", Settings: FormSettings{KeepSentDays: 3}}
		b.ok("PUT", at, in, &f)
		if f.Name != "Visit" || f.Status != "closing" || f.Access != "listed" || f.Settings != in.Settings {
			t.Errorf("%+v", f)
		}
		in.Status = "draft"
		b.fails("PUT", at, in, "status:choice")
	})
}

func TestFormPeopleAndKeys(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		b := w.as("Rina Das", "project-manager", p)
		asha, _ := testkit.Person(t, s, "Asha Roy", "collector", p)
		var f FormOut
		b.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: b.formFile(p, small("1", "int"))}}, &f)
		at := "/api/v1/forms/" + f.ID
		if f.Name != "পাতা" {
			t.Error(f.Name)
		}
		var people FormPeopleOut
		b.ok("GET", at+"/people", nil, &people)
		if people.People == nil || len(people.People) != 0 {
			t.Errorf("%+v", people)
		}
		b.ok("PUT", at+"/people", FormPeopleIn{Access: "listed", People: []string{asha.ID}}, &people)
		if people.Access != "listed" || len(people.People) != 1 || people.People[0].Name != "Asha Roy" {
			t.Errorf("%+v", people)
		}
		b.fails("PUT", at+"/people", FormPeopleIn{Access: "listed", People: []string{id.New()}}, "people:not_in_team")

		key, err := crypto.NewSealer()
		if err != nil {
			t.Fatal(err)
		}
		e := FormEncryptionIn{Mode: "e2ee", Recipients: []string{key.Recipient()}, Holders: []string{"Asha Roy"}}
		b.ok("PUT", at+"/encryption", e, &f)
		if f.Encryption.Mode != "e2ee" || len(f.Encryption.Recipients) != 1 || len(f.Encryption.Holders) != 1 {
			t.Errorf("%+v", f.Encryption)
		}
		b.fails("PUT", at+"/encryption", FormEncryptionIn{Mode: "e2ee"}, "recipients:count")
		c.Add(11 * time.Minute)
		b.fails("PUT", at+"/encryption", e, "confirm_password")
		b.fails("DELETE", at, nil, "confirm_password")
		b.ok("POST", "/api/v1/me/confirm", ConfirmIn{Password: testkit.Password}, nil)
		b.ok("DELETE", at, nil, nil)
		b.fails("GET", at, nil, "not_found")
		b.fails("GET", at+"/versions", nil, "not_found")
	})
}

func TestDangerousPublication(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		b := w.as("Rina Das", "form-designer", p)
		var f FormOut
		b.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: b.formFile(p, small("1", "int"))}}, &f)
		at := "/api/v1/forms/" + f.ID
		b.ok("POST", at+"/publish", PublishIn{Base: f.Draft.SavedAt}, &f)
		res := b.stream("GET", at+"/versions/"+f.VersionID+"/xform", nil)
		if _, params, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition")); params["filename"] != "a_b-1.xml" {
			t.Error(res.Header)
		}
		b.fails("GET", at+"/versions/"+f.VersionID+"/source", nil, "not_found")
		b.fails("GET", at+"/versions/"+f.VersionID+"/workbook", nil, "not_found")
		var d FormDraftOut
		b.ok("PUT", at+"/draft", FormDraftIn{XForm: b.formFile(p, small("2", "date"))}, &d)
		if len(d.Changes) != 1 || d.Changes[0].Level != "danger" {
			t.Errorf("%+v", d.Changes)
		}
		publish := PublishIn{Base: d.Draft.Version.SavedAt, AcceptWarnings: true}
		b.fails("POST", at+"/publish", publish, "dangers_unconfirmed")
		publish.AcceptDangers = true
		b.ok("POST", at+"/publish", publish, &f)
		b.ok("PUT", at+"/draft", FormDraftIn{XForm: b.formFile(p, small("3", "date"))}, &d)
		for _, path := range []string{"/draft", "/versions", "/versions/" + f.VersionID, "/people"} {
			if status, body := b.do("GET", at+path, nil); status != 200 || bytes.Contains(body, []byte("null")) {
				t.Errorf("a list in %s is null: %d %s", path, status, body)
			}
		}
		b.ok("DELETE", at+"/draft", nil, nil)
		b.fails("DELETE", at+"/draft", nil, "no_draft")
		b.fails("PUT", at+"/draft", FormDraftIn{XForm: b.formFile(p, "<a>")}, "xform:not_xml")
		b.fails("PUT", at+"/draft", FormDraftIn{XForm: b.formFile(p, small("2", "date")), Notes: strings.Repeat("a", 1<<20)}, "too_large")
	})
}

// TestFormRights tries every form route with each role of the project.
func TestFormRights(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p, other := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var f, foreign FormOut
		csv := owner.formFile(p, "a,b")
		owner.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: owner.formFile(p, small("1", "int")), Files: []FormFileIn{{Name: "a.csv", SHA256: csv}}}}, &f)
		owner.ok("POST", "/api/v1/forms/"+f.ID+"/publish", PublishIn{Base: f.Draft.SavedAt}, &f)
		owner.ok("PUT", "/api/v1/forms/"+f.ID+"/draft", FormDraftIn{XForm: owner.formFile(p, small("2", "int"))}, nil)
		owner.ok("GET", "/api/v1/forms/"+f.ID, nil, &f)
		owner.ok("POST", "/api/v1/projects/"+other+"/forms", FormNew{Draft: FormDraftIn{XForm: owner.formFile(other, small("1", "int"))}}, &foreign)

		at, version, draft := "/api/v1/forms/"+f.ID, "/versions/"+f.VersionID, "/versions/"+f.Draft.ID
		read, edit, publish, remove := "read", "edit", "publish", "remove"
		routes := []struct{ method, path, needs string }{
			{"GET", "/api/v1/projects/" + p + "/forms", read},
			{"POST", "/api/v1/projects/" + p + "/forms", edit},
			{"POST", "/api/v1/projects/" + p + "/uploads", edit},
			{"GET", at, read},
			{"PUT", at, publish},
			{"DELETE", at, remove},
			{"GET", at + "/people", publish},
			{"PUT", at + "/people", publish},
			{"PUT", at + "/encryption", publish},
			{"GET", at + "/draft", edit},
			{"PUT", at + "/draft", edit},
			{"DELETE", at + "/draft", edit},
			{"POST", at + "/publish", publish},
			{"GET", at + "/versions", read},
			{"GET", at + version, read},
			{"GET", at + version + "/xform", read},
			{"GET", at + version + "/source", read},
			{"GET", at + version + "/workbook", read},
			{"GET", at + version + "/files/a.csv", read},
			{"GET", at + "/links", "links"},
			{"POST", at + "/links", "links"},
		}
		known := 0
		for _, r := range w.api.routes {
			if strings.Contains(r.pattern, "/forms") && !aboutRecords(r.pattern) || strings.HasSuffix(r.pattern, "/uploads") {
				known++
			}
		}
		if known != len(routes) {
			t.Errorf("%d routes about forms, %d tried here", known, len(routes))
		}
		rights := map[string]string{ // what each role may do; nobody else may do anything
			"form-designer": "read edit publish", "data-manager": "read", "supervisor": "read", "analyst": "read", "viewer": "read", "collector": "", "": "none",
		}
		for role, may := range rights {
			project := p
			if role == "" {
				project = ""
			}
			b := w.as("Someone "+role, role, project)
			for _, r := range routes {
				c.Add(time.Second)
				var body any
				if r.method != "GET" && r.method != "DELETE" {
					body = map[string]any{"nonsense": 1} // allowed people get no further than this
				}
				if r.method == "DELETE" && strings.Contains(may, r.needs) {
					continue // tried elsewhere
				}
				status, out := b.do(r.method, r.path, body)
				switch refused := status == http.StatusForbidden; {
				case role == "" && status != http.StatusNotFound:
					t.Errorf("a stranger: %s %s: %d %s", r.method, r.path, status, out)
				case role != "" && refused == strings.Contains(may, r.needs):
					t.Errorf("%s: %s %s: %d %s", role, r.method, r.path, status, out)
				}
			}
			// A draft's files are for those who may edit; to others the draft does not exist.
			want := http.StatusOK
			switch {
			case role == "collector":
				want = http.StatusForbidden
			case !strings.Contains(may, edit):
				want = http.StatusNotFound
			}
			if status, out := b.do("GET", at+draft+"/xform", nil); status != want {
				t.Errorf("%s: draft: %d %s", role, status, out)
			}
			// A version of another form, in a project this person cannot see.
			for _, path := range []string{"", "/xform", "/files/a.csv"} {
				if status, _ := b.do("GET", at+"/versions/"+foreign.Draft.ID+path, nil); status != 404 && status != 403 {
					t.Errorf("%s: a foreign version: %d", role, status)
				}
			}
		}

		// Files and versions cannot be reached through another form or project either.
		b := w.as("Two Projects", "form-designer", p)
		b.fails("PUT", at+"/draft", FormDraftIn{Base: f.Draft.SavedAt, XForm: owner.formFile(other, small("9", "int"))}, "xform:upload_missing")
		owner.fails("GET", "/api/v1/forms/"+foreign.ID+version, nil, "not_found")
		owner.fails("GET", "/api/v1/forms/"+foreign.ID+version+"/xform", nil, "not_found")
		for hostile, code := range map[string]string{"%00": "text_invalid", "..%2f..%2fetc": "not_found", "x": "not_found"} {
			owner.fails("GET", "/api/v1/forms/"+hostile, nil, code)
			owner.fails("GET", at+"/versions/"+hostile, nil, code)
			owner.fails("GET", at+"/versions/"+hostile+"/xform", nil, code)
			owner.fails("GET", at+version+"/files/"+hostile, nil, code)
		}
	})
}

func TestUploads(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	b := w.as("Rina Das", "form-designer", p)
	at := "/api/v1/projects/" + p + "/uploads"
	big := b.formFile(p, strings.Repeat("0123456789abcdef", 200_000)) // more than a JSON body may have
	if !s.Blobs.Has(big) {
		t.Error("the file is not there")
	}
	if res := b.stream("POST", at, bytes.NewReader(nil)); res.StatusCode != 422 {
		t.Error("an empty file:", res.StatusCode)
	}
	// The server says no before it has read anything.
	r, err := http.NewRequestWithContext(context.Background(), "POST", b.base+at, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Expect", "100-continue")
	r.ContentLength = site.MaxFile + 1
	res, err := (&http.Client{Jar: b.c.Jar, Transport: &http.Transport{ExpectContinueTimeout: 10 * time.Second}}).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Error("a huge file:", res.StatusCode)
	}

	w.maxFile(1 << 20)
	b.formFile(p, strings.Repeat("a", 1<<20))
	over := strings.Repeat("b", 1<<20+1)
	for name, body := range map[string]io.Reader{"announced": strings.NewReader(over), "without a length": io.MultiReader(strings.NewReader(over))} {
		if res := b.stream("POST", at, body); res.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("a file over the administrator's limit, %s: %d", name, res.StatusCode)
		}
	}
}

// TestListAttachment checks that a shared list cannot be read through the form that uses it.
func TestListAttachment(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	b := w.as("Rina Das", "form-designer", p)
	list := id.New()
	err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
		_, err := tx.Exec(`INSERT INTO lists (id, project_id, name, title, properties, settings, created_at) VALUES (?, ?, 'villages', 'L', '[]', '{}', 1)`, list, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var f FormOut
	b.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: b.formFile(p, small("1", "int")), Files: []FormFileIn{{Name: "villages.csv", List: list}}}}, &f)
	b.fails("GET", "/api/v1/forms/"+f.ID+"/versions/"+f.Draft.ID+"/files/villages.csv", nil, "file_is_list")
}

func TestArchivedProject(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	b := w.as("Rina Das", "project-manager", p)
	file := b.formFile(p, small("1", "int"))
	var f FormOut
	b.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: file}}, &f)
	b.ok("POST", "/api/v1/forms/"+f.ID+"/publish", PublishIn{Base: f.Draft.SavedAt}, &f)
	heard := func() (n int64) {
		if err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
			return tx.Row(`SELECT seq FROM changes WHERE kind = 'form' AND object_id = ?`, []any{f.ID}, &n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := heard()
	b.ok("PUT", "/api/v1/projects/"+p, ProjectIn{Name: "Wells", Colour: "teal", Status: "active"}, nil)
	if heard() != before {
		t.Error("another name for the project reads as a change to its forms")
	}
	b.ok("PUT", "/api/v1/projects/"+p, ProjectIn{Name: "Wells", Colour: "teal", Status: "archived"}, nil)
	if heard() == before {
		t.Error("devices do not hear that the forms are gone")
	}
	b.fails("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: file}}, "project_archived")
	b.fails("PUT", "/api/v1/forms/"+f.ID, FormIn{Name: "Wells", Status: "closed", Access: "project"}, "project_archived")
	b.ok("GET", "/api/v1/forms/"+f.ID, nil, &f)
	before = heard()
	b.ok("PUT", "/api/v1/projects/"+p, ProjectIn{Name: "Wells", Colour: "teal", Status: "active"}, nil)
	if heard() == before {
		t.Error("devices do not hear that the forms are back")
	}
	b.ok("PUT", "/api/v1/forms/"+f.ID, FormIn{Name: "Wells", Status: "closed", Access: "project"}, &f)
}
