// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/export"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func (w *records) logged(action string) int {
	w.t.Helper()
	var n int
	err := w.s.DB.Read(context.Background(), func(t *store.Tx) error {
		return t.Row(`SELECT COUNT(*) FROM audit_log WHERE action = ?`, []any{action}, &n)
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

func TestExportOverHTTP(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.limited("Limited Person", "analyst")
		in := ExportIn{Format: "csv", Fields: []string{"name", "visit/age"}, Records: data.RecordSelection{Deleted: "with", Quarantined: "with"}}
		var out ExportOut
		b.ok("POST", w.of("/exports"), in, &out)
		if n := w.logged("submission.exported"); n != 0 {
			w.t.Errorf("%d exports logged before anything was given out", n)
		}
		res, body := b.get(w.of("/exports/"+out.ID), nil)
		if body != "_record,name,age\n"+w.a+",তুলি,41\n" || res.Header.Get("Content-Type") != "text/csv; charset=utf-8" || res.Header.Get("Content-Disposition") != `attachment; filename=`+out.Name {
			w.t.Errorf("file: %v %s", res.Header, body)
		}
		if n := w.logged("submission.exported"); n != 1 {
			w.t.Errorf("%d exports logged", n)
		}
		// What one person asked for is of no use to another, for another form, or later.
		other := w.as("Mina Roy", "data-manager", w.project)
		other.fails("GET", w.of("/exports/"+out.ID), nil, "not_found")
		w.clk.Add(exportWait)
		b.fails("GET", w.of("/exports/"+out.ID), nil, "not_found")
		b.fails("POST", w.of("/exports"), ExportIn{Format: "exe"}, "format:choice")
		in.Records.Where = &data.RecordFilter{Field: "name", Op: "in"}
		for range 100 {
			in.Records.Where.Values = append(in.Records.Where.Values, strings.Repeat("x", 900))
		}
		b.fails("POST", w.of("/exports"), in, "too_large")
	})
}

func TestExportDesk(t *testing.T) {
	d := &exportDesk{running: map[string]int{}}
	ask := func(id, account string, until int64) {
		d.keep(askedExport{id, account, "form", export.Options{Format: id}, until}, 1)
	}
	has := func(id, account string) bool { _, ok := d.find(id, account, "form", 1); return ok }
	ask("first", "karim", 10)
	ask("other", "rina", 10)
	for range exportsPerson {
		ask("more", "karim", 10)
	}
	if has("first", "karim") || !has("other", "rina") || !has("more", "karim") || has("other", "karim") {
		t.Errorf("one person's requests push out only their own: %+v", d.asked)
	}
	for i := range exportsKept + 50 {
		ask("x", string(rune('a'+i)), 10)
	}
	if len(d.asked) != exportsKept {
		t.Errorf("%d requests kept", len(d.asked))
	}
	if !d.begin("karim") || !d.begin("karim") || d.begin("karim") {
		t.Error("one person may have two exports at once")
	}
	if !d.begin("rina") || !d.begin("mina") || d.begin("babu") {
		t.Error("four exports may run at once")
	}
	d.end("karim")
	if !d.begin("babu") {
		t.Error("a finished export makes room")
	}
}

// TestBrokenExport checks that the browser notices when an export breaks off half-way.
func TestBrokenExport(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newRecords(t, s, c)
	good := datatest.File(t, s, "a.jpg", "image/jpeg", strings.Repeat("good", 50_000))
	bad := datatest.File(t, s, "b.jpg", "image/jpeg", "about to be damaged")
	w.send(w.karim, "c", `{"photo":"a.jpg"}`, good, bad)
	path := filepath.Join(s.Config.Data, "files", bad.SHA[:2], bad.SHA[2:4], bad.SHA)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	b := w.as("Mina Roy", "data-manager", w.project)
	var out ExportOut
	b.ok("POST", w.of("/exports"), ExportIn{Format: "media"}, &out)
	res, err := b.c.Get(b.base + w.of("/exports/"+out.ID)) //nolint:noctx // a test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if n, err := io.Copy(io.Discard, res.Body); res.StatusCode != 200 || n == 0 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("status %d, %d bytes, then: %v", res.StatusCode, n, err)
	}
	// Its place is free again, and the server is still well.
	for range exportsAtOncePerson + 1 {
		b.ok("POST", w.of("/exports"), ExportIn{Format: "csv"}, &out)
		if res, body := b.get(w.of("/exports/"+out.ID), nil); res.StatusCode != 200 {
			t.Errorf("%d %s", res.StatusCode, body)
		}
	}
}

func TestSlowExportCanTakeLong(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newRecords(t, s, c)
	b := w.as("Mina Roy", "data-manager", w.project)
	var out ExportOut
	b.ok("POST", w.of("/exports"), ExportIn{Format: "media"}, &out)
	c.Add(exportWait - time.Second)
	res, body := b.get(w.of("/exports/"+out.ID), nil)
	if res.StatusCode != 200 || !strings.HasPrefix(body, "PK") {
		t.Errorf("files: %d %q", res.StatusCode, body)
	}
}

// Whoever loses the right to an export between asking for it and the first of its bytes gets nothing.
func TestAnExportNeedsTheRightUntilItIsGivenOut(t *testing.T) {
	eachRecords(t, func(w *records) {
		mina, _ := testkit.Person(w.t, w.s, "Mina Roy", "", "")
		role := w.holds(mina.ID, "analyst", w.project, authz.AllRows, 0)
		b := w.signIn(mina)
		ask := func(format string) string {
			var out ExportOut
			b.ok("POST", w.of("/exports"), ExportIn{Format: format}, &out)
			return w.of("/exports/" + out.ID)
		}
		var asked []string
		for _, format := range []string{"csv", "xlsx", "json", "ndjson", "geojson", "kml", "spss", "stata", "media"} {
			asked = append(asked, ask(format))
		}
		// Before it is noted in the audit log, which comes before anything is given out.
		answer := make(chan string)
		w.tx(func(t *store.Tx) error {
			go func() { answer <- b.code("GET", asked[0], nil) }()
			until(w.t, "the export waits", func() bool { return waiting() > 0 })
			return t.DeleteGrant(role)
		})
		if got := <-answer; got != "not_found" {
			w.t.Errorf("while it was made: %q", got)
		}
		for _, path := range asked {
			b.fails("GET", path, nil, "not_found")
		}
		if n := w.logged("submission.exported"); n != 0 {
			w.t.Errorf("%d exports logged", n)
		}
		// With fewer records than when they asked, they get those they may see now.
		w.lives(mina.ID, "Rangpur")
		w.holds(mina.ID, "analyst", w.project, byDistrict, 0)
		if _, body := b.get(asked[3], nil); !strings.Contains(body, "Rangpur") || strings.Contains(body, "Dhaka") {
			w.t.Errorf("%s", body)
		}
	})
}

// A long answer stops when its reader loses the right to it.
func TestALongAnswerStopsWithTheRight(t *testing.T) {
	eachRecords(t, func(w *records) {
		w.api.look = 0
		// More than the buffers on the way between the server and this test can hold.
		const size = 64 << 20
		sha, _, err := w.s.Blobs.Put(w.t.Context(), io.LimitReader(zeros{}, size), size)
		if err != nil {
			w.t.Fatal(err)
		}
		record := w.send(w.karim, "film", `{"photo":"film.mp4"}`, data.File{Name: "film.mp4", Type: "video/mp4", Size: size, SHA: sha})
		mina, _ := testkit.Person(w.t, w.s, "Mina Roy", "", "")
		for name, begin := range map[string]func(*browser) string{
			"file": func(*browser) string { return recordAt(record, "/files/film.mp4") },
			"export": func(b *browser) string {
				var out ExportOut
				b.ok("POST", w.of("/exports"), ExportIn{Format: "media"}, &out)
				return w.of("/exports/" + out.ID)
			},
		} {
			for _, stays := range []bool{true, false} {
				role := w.holds(mina.ID, "data-manager", w.project, authz.AllRows, 0)
				b := w.signIn(mina)
				res, err := b.c.Get(b.base + begin(b)) //nolint:noctx // a test
				if err != nil {
					w.t.Fatal(err)
				}
				if _, err := io.CopyN(io.Discard, res.Body, 1000); err != nil || res.StatusCode != 200 {
					w.t.Fatalf("%s: %d %v", name, res.StatusCode, err)
				}
				if !stays {
					w.tx(func(t *store.Tx) error { return t.DeleteGrant(role) })
				}
				n, err := io.Copy(io.Discard, res.Body)
				_ = res.Body.Close()
				if stays && (err != nil || n < size-1000) || !stays && (err == nil || n >= size) {
					w.t.Errorf("%s, keeps the right: %v: %d bytes, then %v", name, stays, n, err)
				}
				if stays {
					w.tx(func(t *store.Tx) error { return t.DeleteGrant(role) })
				}
			}
		}
	})
}

// Whoever has enough exports on their way is told so, also by HEAD: the website asks with it before the browser
// fetches the file, and shows what the answer names.
func TestOneExportTooManyIsNamed(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newRecords(t, s, c)
	const size = 64 << 20 // more than the way to this test can hold
	sha, _, err := s.Blobs.Put(t.Context(), io.LimitReader(zeros{}, size), size)
	if err != nil {
		t.Fatal(err)
	}
	w.send(w.karim, "film", `{"photo":"film.mp4"}`, data.File{Name: "film.mp4", Type: "video/mp4", Size: size, SHA: sha})
	b := w.as("Mina Roy", "data-manager", w.project)
	ask := func() string {
		var out ExportOut
		b.ok("POST", w.of("/exports"), ExportIn{Format: "media"}, &out)
		return w.of("/exports/" + out.ID)
	}
	for range exportsAtOncePerson {
		res, err := b.c.Get(b.base + ask()) //nolint:noctx // a test
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if _, err := io.CopyN(io.Discard, res.Body, 1000); err != nil {
			t.Fatal(err)
		}
	}
	for _, method := range []string{"HEAD", "GET"} {
		b.fails(method, ask(), nil, "too_many_exports")
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// Nobody is signed out for being away while their file is still on its way, however long that takes.
func TestALongRequestKeepsTheSessionOpen(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		testkit.Settings(t, s, func(n *site.Settings) { n.SessionIdleMinutes = 5 })
		b := w.as("Rina Das", authz.RoleOwner, "")
		before := w.read.Load()
		h := b.hold("POST", example{path: "/api/v1/projects/" + p + "/uploads", kind: "text/csv", body: []byte("a long list")})
		w.untilRead(before, 1)
		c.Add(3 * time.Hour)
		if got := h.finish(); got != "" {
			t.Errorf("the upload: %q", got)
		}
		c.Add(4 * time.Minute)
		b.ok("GET", "/api/v1/projects", nil, nil)
		c.Add(6 * time.Minute)
		b.fails("GET", "/api/v1/projects", nil, "sign_in")
	})
}
