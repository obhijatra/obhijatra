// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// again sends a request as one try of an attempt, and returns the status and the answer.
func (b *browser) again(attempt, route, kind, body string) (int, string) {
	b.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	r, err := http.NewRequestWithContext(b.t.Context(), method, b.base+path, strings.NewReader(body))
	if err != nil {
		b.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", kind)
	r.Header.Set("X-Obhijatra-Attempt", attempt)
	status, out, _ := b.send(r)
	return status, out
}

const asJSON = "application/json"

// unnamed are the routes that take no notice of an attempt, because it does no harm to ask them again.
var unnamed = []string{
	"POST /api/v1/logout",
	"POST /api/v1/projects/{project}/uploads", // the same content is the same file
	"GET /api/v1/lists/{list}/export",         // changes nothing; its example is there for the audit log
	"GET /api/v1/audit/export",                // the same
	"POST /api/v1/backups/code",               // makes another one, and the one that nobody saw counts for nothing
	// Makes another one. Nobody saw the password of the first, so nobody can use it, and the list shows it.
	"POST /api/v1/projects/{project}/survey-apps",
	"POST /api/v1/keys",                     // the same; it stands in the list, where it can be ended
	"POST /api/v1/projects/{project}/hooks", // the same
	"POST /api/v1/hooks/{hook}/secret",      // makes another one; those before sign for a day, also the one that nobody saw
	"GET /api/v1/backups/{name}",            // hands out the file once more, and the audit log says so
}

// The answer to the first try was lost on the way, so the page asks again. That holds for every route,
// except where the thing is gone after the first time, and with it the way to who may do this.
func TestAskingAgainChangesNothingAndGetsTheLostAnswer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		b := w.signIn(rina)
		for _, r := range w.api.routes {
			e, has := w.examples[r.pattern]
			method, _, _ := strings.Cut(r.pattern, " ")
			if !has || e.code != "" || method == http.MethodDelete || slices.Contains(unnamed, r.pattern) {
				continue
			}
			c.Add(1e9) // keeps the speed limit out of the way
			kind, body := e.sent(t)
			if method == http.MethodPut {
				body = b.opened(e.path, body)
			}
			attempt := id.New()
			status, first := b.again(attempt, method+" "+e.path, kind, string(body))
			if got := codeOf(status, []byte(first)); got != "" {
				t.Errorf("%s: %q", r.pattern, got)
			}
			before := w.content()
			// The browser divides the parts of a form in another way each time.
			if _, about, _ := mime.ParseMediaType(kind); about["boundary"] != "" {
				other := strings.NewReplacer(about["boundary"], "--another--"+id.New())
				kind, body = other.Replace(kind), []byte(other.Replace(string(body)))
			}
			again, second := b.again(attempt, method+" "+e.path, kind, string(body))
			if again != status || second != first {
				t.Errorf("%s: first %d %s, then %d %s", r.pattern, status, first, again, second)
			}
			if w.content() != before {
				t.Errorf("%s: the second try changed something", r.pattern)
			}
			if r.pattern == "POST /api/v1/me/password" {
				w.tx(func(t *store.Tx) error { return t.SetPassword(rina.ID, rina.PasswordHash) })
			}
		}
	})
}

func TestAnAttemptIsOneThingOfOnePerson(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		rina, mina := w.as("Rina Roy", "supervisor", project), w.as("Mina Das", "supervisor", project)
		route, attempt := "POST /api/v1/projects/"+project+"/messages", id.New()
		one, other := `{"to":"everyone","body":"No work tomorrow."}`, `{"to":"everyone","body":"Work tomorrow."}`
		messages := func(want int) {
			t.Helper()
			var page MessagePage
			rina.ok("GET", strings.TrimPrefix(route, "POST "), nil, &page)
			if len(page.Messages) != want {
				t.Errorf("%d messages, not %d", len(page.Messages), want)
			}
		}

		// What was refused is not done, so it can be done under the same name.
		if status, out := rina.again(attempt, route, asJSON, `{"to":"everyone","body":""}`); status != http.StatusUnprocessableEntity {
			t.Errorf("%d %s", status, out)
		}
		// Of several tries at the same moment one is carried out.
		var tries sync.WaitGroup
		for range 5 {
			tries.Go(func() {
				status, out := rina.again(attempt, route, asJSON, one)
				if status != http.StatusOK && !strings.Contains(out, "arrived_before") {
					t.Errorf("%d %s", status, out)
				}
			})
		}
		tries.Wait()
		messages(1)
		// Somebody who changed the words after the first try has to know that it arrived.
		if status, out := rina.again(attempt, route, asJSON, other); status != http.StatusConflict || !strings.Contains(out, "arrived_before") {
			t.Errorf("%d %s", status, out)
		}
		messages(1)
		// Names are made at random, but nobody gets an answer that was meant for a colleague.
		if status, out := mina.again(attempt, route, asJSON, one); status != http.StatusOK || !strings.Contains(out, "Mina Das") {
			t.Errorf("%d %s", status, out)
		}
		messages(2)
		if status, out := rina.again("tomorrow", route, asJSON, one); status != http.StatusBadRequest {
			t.Errorf("%d %s", status, out)
		}
		// Answers can hold links that let somebody in.
		w.tx(func(tx *store.Tx) error {
			return tx.Rows(`SELECT answer FROM attempts`, nil, func(scan func(...any) error) error {
				var answer []byte
				err := scan(&answer)
				if len(answer) == 0 || bytes.Contains(answer, []byte("tomorrow")) {
					t.Errorf("an answer lies in the database as %q", answer)
				}
				return err
			})
		})
	})
}

// An import without a column of IDs makes a new row for every line, whatever is in the list.
func TestAnImportThatIsTriedAgainDoesNotDoubleTheList(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "households", Title: "Households"}, &l)
		route, attempt := "POST /api/v1/lists/"+l.ID+"/import?format=csv", id.New()
		file := "label\nRahima\nKarim\nSalma\n"
		if status, out := b.again(attempt, route+"&dry_run=1", "text/csv", file); status != http.StatusOK || !strings.Contains(out, `"applied":false`) {
			t.Fatalf("%d %s", status, out)
		}
		_, first := b.again(attempt, route, "text/csv", file)
		status, second := b.again(attempt, route, "text/csv", file)
		if status != http.StatusOK || second != first || !strings.Contains(second, `"created":3`) {
			t.Errorf("first %s, then %d %s", first, status, second)
		}
		if b.ok("GET", "/api/v1/lists/"+l.ID, nil, &l); *l.Rows != 3 {
			t.Errorf("%d rows", *l.Rows)
		}

		// The first try broke off in the middle, or is still at work: there is no answer to give.
		w.tx(func(t *store.Tx) error {
			_, err := t.Exec(`UPDATE attempts SET answer = NULL`)
			return err
		})
		if status, out := b.again(attempt, route, "text/csv", file); status != http.StatusConflict || !strings.Contains(out, "arrived_before") {
			t.Errorf("%d %s", status, out)
		}
		if b.ok("GET", "/api/v1/lists/"+l.ID, nil, &l); *l.Rows != 3 {
			t.Errorf("%d rows", *l.Rows)
		}
	})
}

// The second try would find nothing left to do, or say that somebody has changed the rows since.
func TestAnImportThatChangedRowsGetsItsLostAnswer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "households", Title: "Households", Properties: []string{"village"}}, &l)
		at := "/api/v1/lists/" + l.ID
		var row ListRow
		b.ok("POST", at+"/rows", ListRowNew{Label: "Rahima"}, &row)
		again := func(query, file, want string) {
			t.Helper()
			attempt := id.New()
			_, first := b.again(attempt, "POST "+at+"/import?format=csv"+query, "text/csv", file)
			status, second := b.again(attempt, "POST "+at+"/import?format=csv"+query, "text/csv", file)
			if status != http.StatusOK || second != first || !strings.Contains(second, want) {
				t.Errorf("first %s, then %d %s", first, status, second)
			}
		}
		again("&key=label", "label,village\nRahima,Boali\nKarim,Haldia\n", `"created":1,"updated":1`)
		again("", "__id,__version,label,village\n"+row.ID+",2,Rahima,Haldia\n", `"created":0,"updated":1`)
	})
}

// The connection broke while the first try was at work, and the second one is on its way before that is done.
func TestATryThatOverlapsTheFirstGetsItsAnswer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "households", Title: "Households"}, &l)
		file := example{path: "/api/v1/lists/" + l.ID + "/import?format=csv&key=label", kind: "text/csv", body: []byte("label\nRahima\n"), attempt: id.New()}
		before := w.read.Load()
		second := b.hold(http.MethodPost, file)
		w.untilRead(before, 1)
		status, first := b.again(file.attempt, "POST "+file.path, file.kind, string(file.body))
		if out := second.answer(); status != http.StatusOK || !strings.Contains(first, `"created":1`) || !strings.Contains(out, first) {
			t.Errorf("first %d %s, then %s", status, first, out)
		}
	})
}

// An answer can hold what somebody may no longer see.
func TestALostAnswerIsNotForSomebodyWhoIsSignedOut(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		b := w.signIn(rina)
		project := example{path: "/api/v1/projects", in: ProjectNew{Name: "Mine"}, attempt: id.New()}
		_, body := project.sent(t)
		if status, out := b.again(project.attempt, "POST "+project.path, asJSON, string(body)); status != http.StatusOK {
			t.Fatalf("%d %s", status, out)
		}
		before := w.read.Load()
		second := b.hold(http.MethodPost, project)
		w.untilRead(before, 1)
		w.tx(func(t *store.Tx) error { return t.EndSessions(rina.ID, "") })
		if got := second.finish(); got != "sign_in" {
			t.Errorf("%q", got)
		}
	})
}

// A form comes in pieces of any size, and the text between its parts is another one each time.
func TestTheSameFormHasTheSameFingerprint(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	of := func(boundary, content string, piece int) string {
		r := w.request(http.MethodPost, "/x", "")
		r.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
		f := w.api.fingerprint(&Req{Request: r})
		body := []byte("--" + boundary + "\r\n\r\n" + content + "\r\n--" + boundary + "--\r\n")
		for part := range slices.Chunk(body, piece) {
			_, _ = f.Write(part)
		}
		return f.String()
	}
	want := of("----abcabd", "ab abc abcab", 1000)
	for _, boundary := range []string{"----abcabd", "x", "----WebKitFormBoundary7MA4YWxkTrZu0gW"} {
		for piece := 1; piece < 60; piece++ {
			if of(boundary, "ab abc abcab", piece) != want {
				t.Errorf("%q in pieces of %d is another request", boundary, piece)
			}
		}
	}
	if of("----abcabd", "ab abc abcac", 7) == want {
		t.Error("another content is the same request")
	}
}

// Whoever only looks at records does not wait until a long change is saved.
func TestWhatOnlyReadsDoesNotWaitForAChange(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newRecords(t, s, c)
		b := w.signIn(rina)
		w.tx(func(*store.Tx) error {
			for what, in := range map[string]any{
				"query":   RecordQueryIn{},
				"summary": RecordSummaryIn{TimeZone: "UTC"},
			} {
				_, body := example{in: in}.sent(t)
				r := w.request(http.MethodPost, w.of("/submissions/"+what), string(body))
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				r = r.WithContext(ctx)
				r.Header.Set("Content-Type", asJSON)
				r.Header.Set("X-Obhijatra-Attempt", id.New())
				res, err := b.c.Do(r)
				if err != nil {
					t.Errorf("%s: %v", what, err)
				} else if _ = res.Body.Close(); res.StatusCode != http.StatusOK {
					t.Errorf("%s: %d", what, res.StatusCode)
				}
				cancel()
			}
			return nil
		})
	})
}
