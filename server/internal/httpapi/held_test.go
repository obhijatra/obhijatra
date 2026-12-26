// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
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

func (b *browser) hold(route string, in any) held {
	b.t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		b.t.Fatal(err)
	}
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
	_, _ = fmt.Fprintf(c, "%s HTTP/1.1\r\nHost: %s\r\nCookie: %s\r\nX-Obhijatra: 1\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		route, u.Host, cookie, len(body), body[:1])
	return held{b.t, c, string(body[1:])}
}

// finish sends the rest and returns the code of the answer, "" for one that worked.
func (h held) finish() string {
	h.t.Helper()
	_, _ = io.WriteString(h.c, h.rest)
	_ = h.c.SetReadDeadline(time.Now().Add(10 * time.Second))
	answer, err := io.ReadAll(h.c)
	if err != nil {
		h.t.Fatal(err)
	}
	if strings.HasPrefix(string(answer), "HTTP/1.1 2") {
		return ""
	}
	_, code, ok := strings.Cut(string(answer), `"code":"`)
	if !ok {
		h.t.Fatalf("%s", answer)
	}
	code, _, _ = strings.Cut(code, `"`)
	return code
}

// pass is long enough for a request that was just sent to go as far as it can.
func pass() { time.Sleep(200 * time.Millisecond) }

func TestAHeldRequestIsCheckedAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")

		// Someone about to be dismissed makes themselves a second account.
		ad, _ := testkit.Person(t, s, "Ad Min", "administrator", "")
		ghost := w.signIn(ad).hold("POST /api/v1/people", PersonNew{Name: "Ghost", Email: "ghost@example.org", Roles: []RoleIn{{Role: "administrator"}}})
		pass()
		owner.ok("PUT", "/api/v1/people/"+ad.ID, PersonIn{Name: "Ad Min", Email: ad.Email, Status: "disabled"}, nil)
		if got := ghost.finish(); got != "sign_in" {
			t.Errorf("a person added by someone who was switched off: %q", got)
		}

		// Someone with a stolen session wants to outlive the new password.
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		code := w.signIn(mina).hold("POST /api/v1/me/enrolment", EnrolIn{Hours: 168})
		pass()
		w.signIn(mina).ok("POST", "/api/v1/me/password", PasswordIn{testkit.Password, goodPassword}, nil)
		if got := code.finish(); got != "sign_in" {
			t.Errorf("a device code from a session that was ended: %q", got)
		}

		// A role that ends in the middle.
		temp, _ := testkit.Person(t, s, "Temp Orary", "", "")
		w.holds(temp.ID, "administrator", "", authz.AllRows, c.Now().Add(time.Minute).UnixMilli())
		change := w.signIn(temp).hold("PUT /api/v1/people/"+karim.ID, PersonIn{Name: "Karim", Email: "thief@example.org", Status: "active"})
		pass()
		c.Add(5 * time.Minute)
		if got := change.finish(); got != "not_allowed" {
			t.Errorf("a change after the end of the role: %q", got)
		}
	})
}

// The same for every route with a body, also those that are added later.
func TestEveryHeldRequestIsCheckedAgain(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	b := w.as("Rina Das", authz.RoleOwner, "")
	waiting := map[string]held{}
	w.each(p, func(r routeInfo, method, path string, body any) {
		if body != nil && r.in != reflect.TypeFor[None]() {
			waiting[r.pattern] = b.hold(method+" "+path, body)
		}
	})
	pass()
	w.tx(func(tx *store.Tx) error {
		a, err := tx.AccountByEmail("rina.das@example.org")
		if err != nil {
			return err
		}
		return tx.EndSessions(a.ID, "")
	})
	checked := 0
	for route, h := range waiting {
		switch got := h.finish(); got {
		case "sign_in":
			checked++
		case "not_found": // before the body was read, because the test makes up the IDs in the address
		default:
			t.Errorf("%s: %q", route, got)
		}
	}
	if checked < 10 {
		t.Errorf("only %d routes were checked", checked)
	}
}

// Changes are saved one after another. This one has passed every check and waits for its turn while the
// person is signed out.
func TestARequestThatWaitsToWriteIsCheckedAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		b := w.signIn(rina)
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		grant := w.holds(karim.ID, "auditor", "", authz.AllRows, 0)
		one := "/api/v1/people/" + karim.ID
		settings := s.Settings()
		settings.Name, settings.SecondStep = "Ghost Trust", "nobody"
		changes := map[string]any{
			"POST /api/v1/people":               PersonNew{Name: "Ghost"},
			"PUT " + one:                        PersonIn{Name: "Karim", Status: "active"},
			"POST " + one + "/link":             nil,
			"DELETE " + one + "/second-step":    nil,
			"POST " + one + "/roles":            RoleIn{Role: "people-manager"},
			"DELETE " + one + "/roles/" + grant: nil,
			"POST " + one + "/enrolment":        EnrolIn{},
			"POST /api/v1/me/enrolment":         EnrolIn{},
			"POST /api/v1/roles":                RoleSave{"project", "Mine", "", []authz.Cap{authz.FormRead}},
			"POST /api/v1/projects":             ProjectIn{Name: "Schools"},
			"PUT /api/v1/projects/" + p:         ProjectIn{Name: "Fire"},
			"PUT /api/v1/settings":              settings,
			"PATCH /api/v1/me":                  MeIn{"Someone Else", "en"},
			"POST /api/v1/me/confirm":           ConfirmIn{testkit.Password},
			"POST /api/v1/me/password":          PasswordIn{testkit.Password, goodPassword},
			"POST /api/v1/me/second-step":       nil,
			"DELETE /api/v1/me/second-step":     nil,
			"DELETE /api/v1/me/sessions/others": nil,
		}
		answers := make(chan string, len(changes))
		w.tx(func(tx *store.Tx) error {
			for route, in := range changes {
				method, path, _ := strings.Cut(route, " ")
				go func() { answers <- route + ": " + b.code(method, path, in) }()
			}
			time.Sleep(time.Second) // two passwords have to be checked
			return tx.EndSessions(rina.ID, "")
		})
		for range changes {
			if got := <-answers; !strings.HasSuffix(got, ": sign_in") {
				t.Error(got)
			}
		}
	})
}
