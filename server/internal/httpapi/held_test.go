// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Between the start of a request and the change it makes, time passes: the body arrives slowly, or
// other changes come first. Whoever loses their rights in that time must not get their way.

// held is a request of which the server has everything but the end of the body.
type held struct {
	t    *testing.T
	c    net.Conn
	rest string
}

// hold sends a request and waits until the server has checked who sends it.
func (w *world) hold(b *browser, route string, in any) held {
	w.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	before := w.read.Load()
	h := b.hold(method, example{path: path, in: in})
	w.untilRead(before, 1)
	return h
}

func (b *browser) hold(method string, e example) held {
	b.t.Helper()
	kind, body := e.sent(b.t)
	u, err := url.Parse(b.base)
	if err != nil {
		b.t.Fatal(err)
	}
	c, err := net.Dial("tcp", u.Host)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = c.Close() })
	cookie := ""
	for _, x := range b.c.Jar.Cookies(u) {
		cookie = x.String()
	}
	last := len(body) - 1
	_, _ = fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: %s\r\nCookie: %s\r\nX-Obhijatra: 1\r\nX-Obhijatra-Attempt: %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		method, e.path, u.Host, cookie, e.attempt, kind, len(body), body[:last])
	return held{b.t, c, string(body[last:])}
}

// answer sends the rest and returns the whole answer.
func (h held) answer() string {
	h.t.Helper()
	_, _ = io.WriteString(h.c, h.rest)
	_ = h.c.SetReadDeadline(time.Now().Add(10 * time.Second))
	answer, err := io.ReadAll(h.c)
	if err != nil {
		h.t.Fatal(err)
	}
	return string(answer)
}

// finish sends the rest and returns the code of the answer, "" for one that worked.
func (h held) finish() string {
	h.t.Helper()
	answer := h.answer()
	if strings.HasPrefix(answer, "HTTP/1.1 2") {
		return ""
	}
	_, code, ok := strings.Cut(answer, `"code":"`)
	if !ok {
		h.t.Fatalf("%s", answer)
	}
	code, _, _ = strings.Cut(code, `"`)
	return code
}

// until waits for something that will happen soon, also on a very busy machine.
func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Minute); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("waited too long until " + what)
		}
	}
}

// untilRead waits until the server reads the bodies of n more requests than at the time before. It does
// so only after it has checked who sends them.
func (w *world) untilRead(before int32, n int) {
	w.t.Helper()
	until(w.t, "requests are read", func() bool { return w.read.Load() >= before+int32(n) })
}

// waiting returns how many changes wait while another one is being saved.
func waiting() int {
	stacks := make([]byte, 16<<20)
	return strings.Count(string(stacks[:runtime.Stack(stacks, true)]), "store.(*DB).write(") - 1
}

func TestAHeldRequestIsCheckedAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")

		// Someone about to be dismissed makes themselves a second account.
		ad, _ := testkit.Person(t, s, "Ad Min", "administrator", "")
		ghost := w.hold(w.signIn(ad), "POST /api/v1/people", PersonNew{Name: "Ghost", Email: "ghost@example.org", Roles: []RoleIn{{Role: "administrator"}}})
		owner.ok("PUT", "/api/v1/people/"+ad.ID, PersonIn{Name: "Ad Min", Email: ad.Email, Status: "disabled"}, nil)
		if got := ghost.finish(); got != "sign_in" {
			t.Errorf("a person added by someone who was switched off: %q", got)
		}

		// Someone with a stolen session wants to outlive the new password.
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		code := w.hold(w.signIn(mina), "POST /api/v1/me/enrolment", EnrolIn{Hours: 168})
		w.signIn(mina).ok("POST", "/api/v1/me/password", PasswordIn{testkit.Password, goodPassword}, nil)
		if got := code.finish(); got != "sign_in" {
			t.Errorf("a device code from a session that was ended: %q", got)
		}

		// A role that ends in the middle.
		temp, _ := testkit.Person(t, s, "Temp Orary", "", "")
		w.holds(temp.ID, "administrator", "", authz.AllRows, c.Now().Add(time.Minute).UnixMilli())
		change := w.hold(w.signIn(temp), "PUT /api/v1/people/"+karim.ID, PersonIn{Name: "Karim", Email: "thief@example.org", Status: "active"})
		c.Add(5 * time.Minute)
		if got := change.finish(); got != "not_allowed" {
			t.Errorf("a change after the end of the role: %q", got)
		}
	})
}

// The same for every route with a body: see TestEveryChangingRouteHasAnExample for those that are added
// later.
func TestEveryHeldRequestIsCheckedAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		b := w.signIn(rina)
		sent, before := map[string]held{}, w.read.Load()
		for route, e := range w.examples {
			if _, body := e.sent(t); len(body) > 0 {
				c.Add(time.Second) // keeps the speed limit out of the way
				method, _, _ := strings.Cut(route, " ")
				sent[route] = b.hold(method, e)
			}
		}
		w.untilRead(before, len(sent))
		w.tx(func(tx *store.Tx) error { return tx.EndSessions(rina.ID, "") })
		entries := w.entries()
		for route, h := range sent {
			if got := h.finish(); got != "sign_in" {
				t.Errorf("%s: %q", route, got)
			}
		}
		if n := w.entries(); n != entries {
			t.Errorf("%d changes were saved", n-entries)
		}
		// Files that came with a request that was refused do not stay for ever.
		c.Add(25 * time.Hour)
		if _, err := s.CleanFiles(t.Context()); err != nil {
			t.Error(err)
		}
		for _, content := range []string{"a picture", "a new picture"} {
			if s.Blobs.Has(fmt.Sprintf("%x", sha256.Sum256([]byte(content)))) {
				t.Errorf("%s is still there", content)
			}
		}
	})
}

// entries counts the audit log, where every change is.
func (w *world) entries() (n int) {
	w.t.Helper()
	w.tx(func(t *store.Tx) error { return t.Row(`SELECT COUNT(*) FROM audit_log`, nil, &n) })
	return n
}

// late sends examples while other changes are being saved, does something to the sender's rights just
// before it is their turn, and checks what each of them is told.
func (w *everything) late(b *browser, routes []string, want string, change func(*store.Tx) error) {
	w.t.Helper()
	before := w.entries()
	type told struct{ route, code string }
	answers := make(chan told, len(routes))
	w.tx(func(t *store.Tx) error {
		for i, route := range routes {
			method, _, _ := strings.Cut(route, " ")
			go func() { answers <- told{route, b.try(method, w.examples[route])} }()
			if i%20 == 19 || i == len(routes)-1 {
				until(w.t, "changes wait", func() bool { return waiting() > i || len(answers) > 0 })
				w.clk.Add(time.Second) // keeps the speed limit out of the way
			}
		}
		return change(t)
	})
	for range routes {
		if got := <-answers; got.code != want {
			w.t.Errorf("%s: %q, want %q", got.route, got.code, want)
		}
	}
	if n := w.entries(); n != before {
		w.t.Errorf("%d changes were saved", n-before)
	}
}

// Changes are saved one after another. These have passed every check and wait for their turn while the
// person is signed out.
func TestARequestThatWaitsToWriteIsCheckedAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		w.late(w.signIn(rina), w.inOrder(), "sign_in", func(tx *store.Tx) error { return tx.EndSessions(rina.ID, "") })
	})
}

// The person may still do the same, but no longer to every record. What the services were told about
// their rights must not outlive that.
func TestAChangeIsSavedWithTheRightsOfThatMoment(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		w.lives(mina.ID, "Rangpur")
		w.holds(mina.ID, "project-manager", w.project, authz.AllRows, 0)
		var routes []string
		for _, route := range w.inOrder() {
			if w.access(route).project != nil {
				routes = append(routes, route)
			}
		}
		if len(routes) < 40 {
			t.Errorf("only %d routes", len(routes))
		}
		b := w.signIn(mina)
		change := func(role string, rows authz.Rows) func(*store.Tx) error {
			return func(tx *store.Tx) error {
				if err := tx.MustChange(`DELETE FROM grants WHERE account_id = ?`, mina.ID); err != nil {
					return err
				}
				return tx.CreateGrant(store.Grant{ID: id.New(), Account: mina.ID, Project: w.project, Role: role, Rows: rows, CreatedAt: 1})
			}
		}
		w.late(b, routes, "rights_changed", change("project-manager", byDistrict))
		w.tx(change("project-manager", authz.AllRows))
		w.late(b, routes, "not_allowed", change("collector", authz.AllRows))
	})
}
