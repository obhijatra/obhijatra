// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"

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
			if !has || e.code != "" || r.in == nil || method == http.MethodDelete || r.pattern == "POST /api/v1/logout" {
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
			if r.pattern == "POST /api/v1/me/password" {
				w.tx(func(t *store.Tx) error { return t.SetPassword(rina.ID, rina.PasswordHash) })
			}
			before := w.content()
			again, second := b.again(attempt, method+" "+e.path, kind, string(body))
			if again != status || second != first {
				t.Errorf("%s: first %d %s, then %d %s", r.pattern, status, first, again, second)
			}
			if w.content() != before {
				t.Errorf("%s: the second try changed something", r.pattern)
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
