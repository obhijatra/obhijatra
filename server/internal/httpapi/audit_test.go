// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Routes that use another method than GET but change nothing, so they need no entry in the audit log.
var changeNothing = []string{
	"POST /api/v1/invitation",
	"POST /api/v1/audit/check",
}

// Every change by a person goes into the audit log. All tests in this package help to check that:
// audited watches each request that works, and TestMain finds routes that no test has called.
var worked = struct {
	sync.Mutex
	routes []routeInfo
	seen   map[string]bool
}{seen: map[string]bool{}}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (w *world) audited(h http.Handler) http.Handler {
	worked.Lock()
	worked.routes = w.api.routes
	worked.Unlock()
	entries := func() (n int64) {
		err := w.s.DB.Read(context.Background(), func(t *store.Tx) error {
			return t.Row(`SELECT COUNT(*) FROM audit_log`, nil, &n)
		})
		if err != nil {
			w.t.Error(err)
		}
		return n
	}
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			h.ServeHTTP(rw, r)
			return
		}
		before, out := entries(), &statusWriter{rw, http.StatusOK}
		h.ServeHTTP(out, r)
		if out.status >= 300 || slices.Contains(changeNothing, r.Pattern) {
			return
		}
		worked.Lock()
		worked.seen[r.Pattern] = true
		worked.Unlock()
		if entries() == before {
			w.t.Errorf("%s worked and left nothing in the audit log", r.Pattern)
		}
	})
}

func TestMain(m *testing.M) {
	code := m.Run()
	all := true // not a run of a few chosen tests
	for _, name := range []string{"test.run", "test.skip", "test.list"} {
		all = all && flag.Lookup(name).Value.String() == ""
	}
	if code == 0 && all {
		for _, r := range worked.routes {
			if !strings.HasPrefix(r.pattern, "GET ") && !slices.Contains(changeNothing, r.pattern) && !worked.seen[r.pattern] {
				fmt.Printf("%s: no test calls it with success, so nobody knows whether it writes to the audit log\n", r.pattern)
				code = 1
			}
		}
	}
	os.Exit(code)
}

// logged returns the newest entry of an action, or fails the test.
func (b *browser) logged(action string) AuditEntry {
	b.t.Helper()
	var page AuditPage
	b.ok("GET", "/api/v1/audit?action="+action, nil, &page)
	if len(page.Entries) == 0 {
		b.t.Fatalf("no %s in the audit log", action)
	}
	return page.Entries[0]
}

func TestWhatTheAuditLogSays(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")

		st := s.Settings()
		st.Name, st.SecondStep, st.SessionHours, st.Policy.PINMin = "Test Trust", "everyone", 12, 8
		owner.ok("PUT", "/api/v1/settings", st, nil)
		// The owner has no second step, so the setting shuts them out: change it as the server.
		testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = "nobody" })
		var got struct {
			Changed []string `json:"changed"`
			From    map[string]any
			To      map[string]any
		}
		if err := json.Unmarshal(owner.logged("site.settings").Details, &got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Changed, []string{"name", "policy.pin_min", "second_step"}) {
			t.Errorf("changed: %v", got.Changed)
		}
		if got.From["second_step"] != "nobody" || got.To["second_step"] != "everyone" || got.From["policy.pin_min"] != 6.0 || got.To["policy.pin_min"] != 8.0 {
			t.Errorf("from %v to %v", got.From, got.To)
		}

		starter := w.as("Star Ter", "project-creator", "")
		var p ProjectOut
		starter.ok("POST", "/api/v1/projects", ProjectIn{Name: "Water"}, &p)
		if e := owner.logged("role.given"); e.Project != p.ID || e.ActorName != "Star Ter" || !strings.Contains(string(e.Details), "project-manager") {
			t.Errorf("%+v", e)
		}

		// What someone with a stolen session would do.
		thief := w.signInAgain("rina.das@example.org")
		thief.fails("POST", "/api/v1/me/confirm", ConfirmIn{"guess"}, "password:password_wrong")
		if e := owner.logged("session.confirm_failed"); e.IP == "" || e.ActorName != "Rina Das" {
			t.Errorf("%+v", e)
		}
		thief.fails("POST", "/api/v1/me/password", PasswordIn{"guess", goodPassword}, "current:password_wrong")
		var ss []SessionOut
		thief.ok("GET", "/api/v1/me/sessions", nil, &ss)
		for _, x := range ss {
			if !x.Current {
				thief.ok("DELETE", "/api/v1/me/sessions/"+x.ID, nil, nil)
			}
		}
		owner = w.signInAgain("rina.das@example.org")
		if d := string(owner.logged("session.ended").Details); !strings.Contains(d, "one") {
			t.Error(d)
		}
		owner.ok("DELETE", "/api/v1/me/sessions/others", nil, nil)
		if d := string(owner.logged("session.ended").Details); !strings.Contains(d, "others") {
			t.Error(d)
		}
		thief.fails("GET", "/api/v1/me", nil, "sign_in")
		owner.ok("POST", "/api/v1/logout", nil, nil)
		owner = w.signInAgain("rina.das@example.org")
		owner.logged("session.logout")
	})
}

// signInAgain opens another browser for someone whose password is testkit.Password.
func (w *world) signInAgain(email string) *browser {
	w.t.Helper()
	return w.signIn(store.Account{Email: email})
}

// The rest of the changing routes, so that every one of them is seen to work.
func TestLookingAfterPeople(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var me Me
		owner.ok("PATCH", "/api/v1/me", MeIn{"Rina Begum", "bn"}, &me)
		if me.Name != "Rina Begum" || me.Language != "bn" {
			t.Errorf("%+v", me)
		}
		owner.ok("PUT", "/api/v1/projects/"+p, ProjectIn{Name: "Water", Colour: "rose", Status: "archived"}, nil)

		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		kb := w.signIn(karim)
		secondStep := func() {
			t.Helper()
			var start SecondStepStart
			kb.ok("POST", "/api/v1/me/second-step", nil, &start)
			var secret []byte
			w.tx(func(tx *store.Tx) error {
				a, err := tx.Account(karim.ID)
				if err != nil {
					return err
				}
				secret, err = s.Keys.DecryptSecret("accounts|totp_secret|"+a.ID, a.TOTPSecret)
				return err
			})
			kb.ok("POST", "/api/v1/me/second-step/confirm", CodeIn{crypto.TOTPNow(secret, c.Now())}, nil)
			kb.fails("POST", "/api/v1/me/second-step", nil, "conflict")
		}
		secondStep()
		kb.ok("DELETE", "/api/v1/me/second-step", nil, nil)
		secondStep()
		// With a link alone, someone who has a second step is not signed in.
		path := "/api/v1/people/" + karim.ID
		b := w.browser()
		b.fails("POST", "/api/v1/invitation/accept", AcceptIn{owner.link(path + "/link"), goodPassword}, "second_step_needed")
		b.fails("GET", "/api/v1/me", nil, "sign_in")
		b.fails("POST", "/api/v1/login", LoginIn{Email: karim.Email, Password: goodPassword}, "second_step_needed")
		owner.ok("DELETE", path+"/second-step", nil, nil)
		b.ok("POST", "/api/v1/login", LoginIn{Email: karim.Email, Password: goodPassword}, nil)

		var kid Person
		owner.ok("POST", path+"/roles", RoleIn{Role: "auditor"}, &kid)
		owner.ok("DELETE", path+"/roles/"+kid.Roles[0].ID, nil, nil)
	})
}

func TestConfirmBeforeADeviceCode(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		manager := w.as("Mina Roy", "project-manager", p)
		kid, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		boss, _ := testkit.Person(t, s, "Sima Sen", "analyst", p)
		c.Add(11 * time.Minute)
		for _, person := range []string{kid.ID, boss.ID} {
			owner.fails("POST", "/api/v1/people/"+person+"/enrolment", EnrolIn{}, "confirm_password")
			manager.fails("POST", "/api/v1/projects/"+p+"/team/"+person+"/enrolment", EnrolIn{}, "confirm_password")
		}
		manager.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)
		for _, person := range []string{kid.ID, boss.ID} {
			manager.ok("POST", "/api/v1/projects/"+p+"/team/"+person+"/enrolment", EnrolIn{}, nil)
		}
	})
}

// Several administrators save at the same moment. What the log says a setting was must be what the
// entry before says it became.
func TestSettingsInTheAuditLogFollowEachOther(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		owner := newWorld(t, s, c).as("Rina Das", authz.RoleOwner, "")
		testkit.Settings(t, s, func(n *site.Settings) { n.SessionHours = 20 })
		var wg sync.WaitGroup
		for i := range 12 {
			wg.Go(func() {
				n := s.Settings()
				n.SessionHours = 21 + i
				owner.fails("PUT", "/api/v1/settings", n, "")
			})
		}
		wg.Wait()
		var page AuditPage
		owner.ok("GET", "/api/v1/audit?action=site.settings", nil, &page)
		slices.Reverse(page.Entries)
		hours := 20
		for _, e := range page.Entries {
			var d struct{ From, To map[string]int }
			if err := json.Unmarshal(e.Details, &d); err != nil {
				t.Fatal(err)
			}
			if d.From["session_hours"] != hours {
				t.Errorf("from %d, but it was %d", d.From["session_hours"], hours)
			}
			hours = d.To["session_hours"]
		}
		if now := s.Settings().SessionHours; len(page.Entries) != 12 || now != hours {
			t.Errorf("%d entries; in use %d, last saved %d", len(page.Entries), now, hours)
		}
	})
}

func TestWhoMustAddASecondStep(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var everywhere RoleOut
		owner.ok("POST", "/api/v1/roles", RoleSave{"site", "All data", "", []authz.Cap{authz.SubmissionExport}}, &everywhere)
		sima, _ := testkit.Person(t, s, "Sima Sen", "", "")
		w.holds(sima.ID, everywhere.ID, "", authz.AllRows, 0)
		people := map[string]*browser{
			"project manager": w.as("Mina Roy", "project-manager", p), "own role": w.signIn(sima),
			"collector": w.as("Karim Ali", "collector", p), "live host": w.as("Live Host", "live-host", p),
		}
		for setting, must := range map[string][]string{"nobody": nil, "managers": {"project manager", "own role"}, "everyone": {"project manager", "own role", "collector", "live host"}} {
			testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = setting })
			for name, b := range people {
				c.Add(time.Second)
				want := ""
				if slices.Contains(must, name) {
					want = "second_step_required"
				}
				b.fails("GET", "/api/v1/projects", nil, want)
				var me Me
				if b.ok("GET", "/api/v1/me", nil, &me); me.MustAddSecondStep != (want != "") {
					t.Errorf("%s, %s: the person is told %v", setting, name, me.MustAddSecondStep)
				}
			}
		}
	})
}
