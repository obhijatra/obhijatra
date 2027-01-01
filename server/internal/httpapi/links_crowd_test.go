// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/links"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Limits by network address are for one link, and as wide as the office has set them: a school or a mobile network
// has one address for everybody.
func TestASchoolBehindOneAddress(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		large := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 310 }).URL)
		small := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 1 }).URL)

		// Somebody there tries addresses that do not exist.
		junk := &visitor{t: t, base: large.base}
		for range 300 {
			junk.token = id.Token(16)
			if got := junk.opens(); got != "link_unknown" {
				t.Fatal(got)
			}
		}
		for i := range 1240 {
			if got := large.opens(); got != "" {
				t.Fatalf("visitor %d: %s", i, got)
			}
		}
		if got := large.opens(); got != "too_fast" {
			t.Errorf("four times as often as it may answer is enough: %q", got)
		}

		// Who may send only one record may still look more often. A file counts as a part of the form.
		for i := range 40 {
			if got := small.opens(); got != "" {
				t.Fatalf("visitor %d: %s", i, got)
			}
		}
		if got := small.opens(); got != "too_fast" {
			t.Error(got)
		}
		form := "files/" + small.open.Form.XForm.SHA256
		for i := range 80 {
			path := []string{form, "lists/villages.csv"}[i%2]
			if _, _, p := small.do("GET", path, "", nil, nil); p.Code != "" {
				t.Fatalf("file %d: %s", i, p.Code)
			}
		}
		if _, _, p := small.do("GET", form, "", nil, nil); p.Code != "too_fast" {
			t.Error(p.Code)
		}
		if got := small.send(small.fill("Asha")); got != "accepted" {
			t.Error("whoever has the form can still answer:", got)
		}
	})
}

// slow sends the head of a request and one byte of its body, and then nothing more.
func (v *visitor) slow(method, path, kind string, size int) net.Conn {
	v.t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(v.base, "http://"))
	if err != nil {
		v.t.Fatal(err)
	}
	v.t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "%s /public/v1/%s HTTP/1.1\r\nHost: %s\r\nAuthorization: Link %s\r\nObhijatra-Pass: %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nX-Forwarded-For: %s\r\nX-Forwarded-Proto: https\r\n\r\n{",
		method, path, strings.TrimPrefix(v.base, "http://"), v.token, v.open.Pass, kind, size, v.from)
	if err != nil {
		v.t.Fatal(err)
	}
	return conn
}

func TestSlowStrangersHoldUpNobody(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		mean := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 10_000 }).URL)
		v := w.visitor(w.make(nil).URL)
		w.api.TrustProxy = true
		mean.from, v.from = "192.0.2.1", "203.0.113.9"
		mean.mustOpen()
		v.mustOpen()
		began := w.read.Load()
		for i := range 20 {
			mean.from = fmt.Sprintf("192.0.2.%d", i%4)
			mean.slow("POST", "records", "application/json", 9<<20)
		}
		for i := range 150 {
			mean.from = fmt.Sprintf("192.0.2.%d", i%6)
			mean.slow("PUT", "files/"+hashOf([]byte{byte(i)}), "application/octet-stream", 100_000)
		}
		for end := time.Now().Add(20 * time.Second); w.read.Load()-began < 140; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(w.read.Load()-began, "requests have begun")
			}
		}
		if _, _, p := v.do("GET", "lists/villages.csv", "", nil, nil); p.Code != "" {
			t.Error("a list:", p.Code)
		}
		if got := v.send(v.fill("Asha", v.sendFile("front.jpg", "a photograph"))); got != "accepted" {
			t.Error(got)
		}
		// Their own link has less, but not for something small.
		mean.from = "198.51.100.1"
		if got := mean.send(mean.fill("Badal")); got != "accepted" {
			t.Error(got)
		}
	})
}

// Files that no record can follow are not taken in. What has arrived already is still found.
func TestFilesThatNoRecordCanUse(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		v := w.visitor(w.make(func(st *links.LinkSettings) { st.MaxRecords = 1 }).URL)
		v.mustOpen()
		a := v.fill("Asha", v.sendFile("front.jpg", "a photograph"))
		if got := v.send(a); got != "accepted" {
			t.Fatal(got)
		}
		check := func(v *visitor, a answers, code string) {
			t.Helper()
			c.Add(21 * time.Hour) // the receipts are too old by now
			again := photo{name: "front.jpg", sealed: v.seal([]byte("another"))}
			if got := v.put(&again); got != code {
				t.Errorf("a file: %q, not %q", got, code)
			}
			a.Files = []string{""}
			if got := v.send(a); got != "duplicate" {
				t.Errorf("the record that is here: %q", got)
			}
			a.Instance = "uuid:" + id.New()
			if got := v.send(v.pack(a.Instance, visitXML(a.Instance, "Other", "", "front.jpg", "1"), again)); got != code {
				t.Errorf("another record: %q, not %q", got, code)
			}
		}
		check(v, a, "link_full")

		w.office = w.signIn(w.rina)
		l := w.make(func(st *links.LinkSettings) { st.Mode, st.List = "person", w.villages })
		w.office.ok("POST", "/api/v1/links/"+l.ID+"/people", nil, nil)
		var ps PublicLinkPeople
		w.office.ok("GET", "/api/v1/links/"+l.ID+"/people", nil, &ps)
		v = w.visitor(ps.People[0].URL)
		v.mustOpen()
		a = v.fill("Asha", v.sendFile("front.jpg", "a photograph"))
		if got := v.send(a); got != "accepted" {
			t.Fatal(got)
		}
		if _, _, p := v.do("GET", "lists/villages.csv", "", nil, nil); p.Code != "already_answered" {
			t.Errorf("%+v", p)
		}
		check(v, a, "already_answered")
	})
}

// The disk has only so much room for files whose record never comes.
func TestUnusedFilesAreBounded(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newLinkWorld(t, s, c)
	v := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 10_000 }).URL)
	v.mustOpen()
	record := v.open.Limits.Record
	s.Config.KeepFree, s.Free = 1, func(string) (int64, error) { return 4 * record, nil }
	file := photo{name: "front.jpg", sealed: make([]byte, 18<<20)}
	put := func(i int) string {
		file.plain = append([]byte{byte(i)}, make([]byte, 19<<20)...)
		file.sealed = v.seal(file.plain)
		return v.put(&file)
	}
	instance := "uuid:" + id.New()
	xml := strings.Replace(visitXML(instance, "Karim", "", "", "1"), `id="visit"`, `id="`+v.open.Form.ID+`"`, 1)
	if got := v.send(v.pack(instance, xml)); got != "accepted" {
		t.Fatal(got)
	}
	n, first := 0, []photo{}
	// A file that could come in, but not with the others of its record, is not begun. A wrong number is no number.
	begin := func(rest, want, wait string) {
		t.Helper()
		sealed := v.seal([]byte("the first of many"))
		head := map[string]string{"Obhijatra-Pass": v.open.Pass, "Obhijatra-Rest": rest}
		res, _, p := v.do("PUT", "files/"+hashOf(sealed), "application/octet-stream", sealed, head)
		if p.Code != want || res.Header.Get("Retry-After") != wait {
			t.Errorf("with %q to come: %q %v", rest, p.Code, res.Header)
		}
	}
	begin("-1", "record_invalid", "")
	begin("1e3", "record_invalid", "")
	begin(strconv.FormatInt(record-1000, 10), "", "")
	for code := ""; code == ""; n++ {
		if n == 2 {
			begin(strconv.FormatInt(record-(30<<20), 10), "disk_full", "60")
			begin(strconv.FormatInt(record-(60<<20), 10), "", "")
		}
		if n > 20 {
			t.Fatal("no end")
		}
		if code = put(n); code != "" {
			if code != "disk_full" {
				t.Fatal(code)
			}
			continue
		}
		if n < 4 {
			first = append(first, file)
		}
		// None of this takes the file off the count: something else under its name, and a record that is here already,
		// with this file or also with one that never came.
		name, pass := "files/"+hashOf(file.sealed), map[string]string{"Obhijatra-Pass": v.open.Pass}
		if _, _, p := v.do("PUT", name, "application/octet-stream", []byte{1}, pass); p.Code != "record_invalid" {
			t.Fatal(p)
		}
		again := v.pack(instance, xml, file)
		for _, files := range [][]string{again.Files, {again.Files[0], "none"}} {
			again.Files = files
			if got := v.send(again); got != "duplicate" {
				t.Fatal(got)
			}
		}
	}
	if n-1 != int(record/(19<<20)) {
		t.Error(n-1, "files came without a record")
	}
	w.api.TrustProxy = true
	v.from = "192.0.2.77"
	if got := put(40); got != "" {
		t.Error("somebody else:", got)
	}
	v.from = ""
	if got := v.send(v.fill("Asha")); got != "accepted" {
		t.Error("a record without files:", got)
	}
	hours := func(n int) {
		t.Helper()
		for range n {
			c.Add(time.Hour)
			if _, err := s.CleanFiles(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		v.mustOpen()
	}
	lie := func(want ...bool) {
		t.Helper()
		for i, file := range first {
			if s.Blobs.Has(hashOf(file.plain)) != want[i] {
				t.Errorf("file %d is on the disk: %v", i, !want[i])
			}
		}
	}
	// Those that nobody has sent again for two hours make way, but only for what needs the room.
	hours(1)
	if got := v.put(&first[0]); got != "" {
		t.Error("once more:", got)
	}
	if got := put(50); got != "disk_full" {
		t.Error("after an hour:", got)
	}
	hours(1)
	lie(true, true, true, true)
	if got := put(50); got != "" {
		t.Error("after two hours:", got)
	}
	lie(true, false, true, true)
	// Who comes too late with the record hears which file is missing, and sends it again.
	instance = "uuid:" + id.New()
	late := strings.Replace(visitXML(instance, "Karim", first[1].name, "", "1"), `id="visit"`, `id="`+v.open.Form.ID+`"`, 1)
	if got := v.send(v.pack(instance, late, first[1])); got != "files_missing" {
		t.Error("a record whose file is gone:", got)
	}
	if got := v.put(&first[1]); got != "" {
		t.Error("the missing file:", got)
	}
	if got := v.send(v.pack(instance, late, first[1])); got != "accepted" {
		t.Error("the record with it:", got)
	}
	// What a record has stays, and the rest goes after a day at the latest.
	hours(26)
	lie(false, true, false, false)
}

// When the disk is nearly full, files make way whose records have not come for two hours, before links take in nothing
// more. What somebody is still busy with stays.
func TestUnusedFilesMakeWayOnAFullDisk(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		v := w.visitor(w.make(nil).URL)
		v.mustOpen()
		put := func(record, text, want string) photo {
			t.Helper()
			p := photo{name: "front.jpg", plain: []byte(text), sealed: v.seal([]byte(text))}
			_, out, problem := v.do("PUT", "files/"+hashOf(p.sealed), "application/octet-stream", p.sealed, map[string]string{"Obhijatra-Pass": v.open.Pass, "Obhijatra-Record": record})
			if problem.Code != want {
				t.Errorf("%.20s: %q, not %q", text, problem.Code, want)
			}
			var got struct{ Receipt string }
			_ = json.Unmarshal(out, &got)
			p.receipt = got.Receipt
			return p
		}
		put("somebody", "no mark of a record", "record_invalid")
		busy, late := "uuid:"+id.New(), "uuid:"+id.New()
		left, first, whole := put("", "left behind", ""), put(busy, strings.Repeat("the first", 50_000), ""), put(late, "the whole", "")
		c.Add(90 * time.Minute)
		second := put(busy, "the second", "")
		c.Add(90 * time.Minute)
		v.mustOpen()

		const keep = 1 << 30
		gone, free := photo{}, int64(2*keep-1) // the disk is nearly full until this one is gone
		s.Config.KeepFree, s.Free = keep, func(string) (int64, error) {
			if gone.name != "" && !s.Blobs.Has(hashOf(gone.plain)) {
				return 3 * keep, nil
			}
			return free, nil
		}
		there := func(want ...bool) {
			t.Helper()
			for i, p := range []photo{left, first, whole} {
				if s.Blobs.Has(hashOf(p.plain)) != want[i] {
					t.Errorf("%.20s is on the disk: %v", p.plain, !want[i])
				}
			}
		}
		// Its record comes at last, and that is what keeps its file.
		gone = left
		xml := strings.Replace(visitXML(late, "Karim", "front.jpg", "", "1"), `id="visit"`, `id="`+v.open.Form.ID+`"`, 1)
		if got := v.send(v.pack(late, xml, whole)); got != "accepted" {
			t.Error("a record whose file has waited:", got)
		}
		there(false, true, true)
		gone = photo{}
		if got := v.send(v.fill("Asha")); got != "disk_full" {
			t.Error("nothing more can make way:", got)
		}
		there(false, true, true)
		free++
		if got := v.put(&second); got != "" {
			t.Error("the same file once more, because its answer was lost:", got)
		}
		put("", "another", "disk_full")
		gone = first
		free--
		put("", "another", "disk_full")
		c.Add(30 * time.Minute)
		put("", "another", "")
		there(false, false, true)
		// It is the disk that says whether there is room now. Copies free nothing, so the next one has to go as well.
		for range 5 {
			put("", "a copy", "")
		}
		large := put("", "after the copies", "")
		c.Add(3 * time.Hour)
		gone, free = large, 2*keep-1
		if got := v.send(v.fill("Asha")); got != "accepted" {
			t.Error("several files had to make way one after the other:", got)
		}
		last := put("", "the last one", "")
		c.Add(3 * time.Hour)
		gone = photo{}
		if got := v.send(v.fill("Asha")); got != "disk_full" || s.Blobs.Has(hashOf(last.plain)) {
			t.Error("a file made way, and there is still no room:", got)
		}
	})
}

// What a record has taken counts no more, so a busy link goes on for as long as the disk has room.
func TestUsedFilesAreNotBounded(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newLinkWorld(t, s, c)
	v := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 10_000 }).URL)
	v.mustOpen()
	record := v.open.Limits.Record
	s.Config.KeepFree, s.Free = 1, func(string) (int64, error) { return 2 * record, nil }
	for i := range int(2*record/(19<<20)) + 3 {
		file := photo{name: "front.jpg", plain: append([]byte{byte(i)}, make([]byte, 19<<20)...)}
		file.sealed = v.seal(file.plain)
		if code := v.put(&file); code != "" {
			t.Fatal(i, code)
		}
		instance := "uuid:" + id.New()
		xml := strings.Replace(visitXML(instance, "Karim", "front.jpg", "", "1"), `id="visit"`, `id="`+v.open.Form.ID+`"`, 1)
		if got := v.send(v.pack(instance, xml, file)); got != "accepted" {
			t.Fatal(i, got)
		}
	}
}

// A link to a form that was deleted opens nothing, and nobody can end it any more. So it does not keep the list of its
// people here.
func TestListOfADeletedForm(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		var guests ListOut
		w.office.ok("POST", "/api/v1/projects/"+w.project+"/lists", ListNew{Name: "guests", Title: "Guests", Settings: store.ListSettings{Access: "owner", Conflicts: "newest"}}, &guests)
		w.make(func(st *links.LinkSettings) { st.Mode, st.List = "person", guests.ID })
		w.office.fails("DELETE", "/api/v1/lists/"+guests.ID, nil, "list_has_links")
		w.office.ok("DELETE", "/api/v1/forms/"+w.form, nil, nil)
		w.office.ok("DELETE", "/api/v1/lists/"+guests.ID, nil, nil)
	})
}

// Whoever began with an earlier version of a form still gets its pictures, and nothing stays in a browser that may
// keep nothing.
func TestFilesOfAnEarlierVersion(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		v := w.visitor(w.make(func(st *links.LinkSettings) { st.KeepDrafts = false }).URL)
		v.mustOpen()
		before := v.open.Form
		at := "/api/v1/forms/" + w.form
		files := []FormFileIn{{Name: "villages.csv", List: w.villages}}
		var d FormDraftOut
		w.office.ok("PUT", at+"/draft", FormDraftIn{XForm: w.office.formFile(w.project, visitForm("2")), Files: files}, &d)
		if _, _, p := v.do("GET", "files/"+hashOf([]byte(visitForm("2"))), "", nil, nil); p.Code != "not_found" {
			t.Errorf("a draft is nobody's business: %+v", p)
		}
		w.office.ok("POST", at+"/publish", PublishIn{Base: d.Draft.Version.SavedAt, AcceptWarnings: true}, nil)
		begun := v.fill("Asha")
		v.mustOpen()
		if v.open.Form.VersionID == before.VersionID {
			t.Fatal("no new version")
		}
		for sha, want := range map[string]string{before.XForm.SHA256: visitForm("1"), v.open.Form.XForm.SHA256: visitForm("2")} {
			res, body, _ := v.do("GET", "files/"+sha, "", nil, nil)
			if string(body) != want || res.Header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/xml") {
				t.Errorf("%v %.80s", res.Header, body)
			}
		}
		if got := v.send(begun); got != "accepted" {
			t.Error(got)
		}
	})
}

// What was right when a link was made can become wrong by itself. It must not keep the office from changing the rest.
func TestChangingALinkAfterANewVersion(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		var guests ListOut
		w.office.ok("POST", "/api/v1/projects/"+w.project+"/lists", ListNew{Name: "guests", Title: "Guests", Properties: []string{"age", "born"}, Settings: store.ListSettings{Access: "owner", Conflicts: "newest"}}, &guests)
		w.office.ok("POST", "/api/v1/lists/"+guests.ID+"/rows", ListRowNew{ID: rowID("Asha"), Label: "আশা ১", Data: map[string]string{"age": " ৪৫ ", "born": "১৯৮১-০২-০৩"}}, nil)
		form := func(version, more string) string {
			return `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa"><h:head><h:title>Guests</h:title><model>
<instance><data id="guests" version="` + version + `"><name/><age/>` + more + `<meta><instanceID/></meta></data></instance>
<bind nodeset="/data/name" type="string"/><bind nodeset="/data/age" type="int"/>` + strings.Replace(more, "<born/>", `<bind nodeset="/data/born" type="date"/>`, 1) + `
<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/></model></h:head>
<h:body><input ref="/data/name"><label>Name</label></input><input ref="/data/age"><label>Age</label></input>` + strings.Replace(more, "<born/>", `<input ref="/data/born"><label>Born</label></input>`, 1) + `</h:body></h:html>`
		}
		w.form = w.publish("Guests", form("1", "<born/>"))
		l := w.make(func(st *links.LinkSettings) {
			st.Mode, st.List, st.Prefill = "person", guests.ID, map[string]string{"name": "label", "age": "age", "born": "born"}
		})
		w.office.ok("POST", "/api/v1/links/"+l.ID+"/people", nil, nil)
		var ps PublicLinkPeople
		w.office.ok("GET", "/api/v1/links/"+l.ID+"/people", nil, &ps)
		v := w.visitor(ps.People[0].URL)
		v.mustOpen()
		// A list holds what people have typed, and a record holds numbers and dates in one way only.
		if want := map[string]string{"name": "আশা ১", "age": "45", "born": "1981-02-03"}; !maps.Equal(v.open.Prefill, want) {
			t.Errorf("%q", v.open.Prefill)
		}

		at := "/api/v1/forms/" + w.form
		var d FormDraftOut
		w.office.ok("PUT", at+"/draft", FormDraftIn{XForm: w.office.formFile(w.project, form("2", ""))}, &d)
		w.office.ok("POST", at+"/publish", PublishIn{Base: d.Draft.Version.SavedAt, AcceptWarnings: true}, nil)
		w.change(l, func(st *links.LinkSettings) { st.Thanks = "Thank you" })
		v.mustOpen()
		st := l.Settings
		st.Prefill = map[string]string{"name": "label", "born": "age"}
		w.office.fails("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "x", Settings: st}, "prefill:question_unknown")
		st.Prefill = map[string]string{"name": "label"}
		w.office.ok("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "x", Settings: st}, nil)
	})
}
