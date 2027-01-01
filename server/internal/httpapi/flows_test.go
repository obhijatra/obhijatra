// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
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

const goodPassword = "seven brown jackfruits"

func TestSetupAndSignIn(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		b := w.browser()
		var st Status
		b.ok("GET", "/api/v1/status", nil, &st)
		if !st.SetupNeeded {
			t.Fatal("a new server should ask to be set up")
		}
		code, err := w.api.People.SetupCode(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		in := SetupIn{Code: "AAAAAAAAAA", Organisation: "Test Trust", Name: "Rina Das", Email: "Rina@Example.org", Password: goodPassword, Language: "bn"}
		b.fails("POST", "/api/v1/setup", in, "code_invalid")
		in.Code = strings.ToLower(code[:5]) + " " + code[5:]
		for password, want := range map[string]string{
			"four cows":               "password_short",  // one letter too few
			"password12":              "password_common", // what comes to everybody's mind
			"--Qwerty2026":            "password_common",
			"31.12.2026":              "password_common", // a date
			"zzzzzzzzzzzz":            "password_common",
			"Rina Das 1":              "password_common", // the person's own name,
			"1test trust2":            "password_common", // and the organisation's
			strings.Repeat("দশ", 600): "password_common", // no server should have to work on a book
			"পাঁচ গরু":                "password_short",
			"১২৩৪৫৬৭৮৯০":              "password_common",
			"শিরিন আক্তার১২": "password_common",
		} {
			c.Add(time.Minute) // nobody may try this many at once
			in := in
			in.Password = password
			if strings.HasPrefix(password, "শি") {
				in.Name = "শিরিন আক্তার"
			}
			b.fails("POST", "/api/v1/setup", in, "password:"+want)
		}
		in.Password = goodPassword
		var me Me
		b.ok("POST", "/api/v1/setup", in, &me)
		if me.Name != "Rina Das" || me.Email != "rina@example.org" || me.Language != "bn" || me.Site.Name != "Test Trust" || len(me.Can) == 0 {
			t.Fatalf("%+v", me)
		}
		c.Add(time.Hour)
		b2 := w.browser()
		b2.fails("POST", "/api/v1/setup", in, "already_set_up")
		b2.fails("POST", "/api/v1/login", LoginIn{Email: "nobody@example.org", Password: goodPassword}, "login_failed")
		b2.fails("POST", "/api/v1/login", LoginIn{Email: "rina@example.org", Password: "wrong"}, "login_failed")
		b2.ok("POST", "/api/v1/login", LoginIn{Email: " RINA@example.org ", Password: goodPassword}, &me)
		b2.ok("POST", "/api/v1/logout", nil, nil)
		b2.fails("GET", "/api/v1/me", nil, "sign_in")

		// A password does not run out, and one from before may come back (docs/decisions/0016-passwords.md).
		c.Add(3 * 365 * 24 * time.Hour)
		b2.ok("POST", "/api/v1/login", LoginIn{Email: "rina@example.org", Password: goodPassword}, nil)
		b2.ok("POST", "/api/v1/me/password", PasswordIn{Current: goodPassword, Password: "eight green coconuts"}, nil)
		b2.ok("POST", "/api/v1/me/password", PasswordIn{Current: "eight green coconuts", Password: goodPassword}, nil)
	})
}

func TestSessionsEnd(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	b := w.as("Rina Das", authz.RoleOwner, "")
	for range 5 { // 50 minutes at a time, under the hour allowed
		c.Add(50 * time.Minute)
		b.ok("GET", "/api/v1/me", nil, nil)
	}
	c.Add(61 * time.Minute)
	b.fails("GET", "/api/v1/me", nil, "sign_in")

	b.ok("POST", "/api/v1/login", LoginIn{Email: "rina.das@example.org", Password: testkit.Password}, nil)
	for range 15 {
		c.Add(50 * time.Minute)
		if status, _ := b.do("GET", "/api/v1/me", nil); status == 401 {
			return
		}
	}
	t.Fatal("a session outlived its longest life")
}

func TestLockAfterWrongPasswords(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		acc, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				w.browser().do("POST", "/api/v1/login", LoginIn{Email: acc.Email, Password: "wrong"})
			})
		}
		wg.Wait()
		b := w.browser()
		b.fails("POST", "/api/v1/login", LoginIn{Email: acc.Email, Password: testkit.Password}, "login_locked")
		c.Add(16 * time.Minute)
		b.ok("POST", "/api/v1/login", LoginIn{Email: acc.Email, Password: testkit.Password}, nil)
	})
}

func TestSecondStep(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		b := w.as("Rina Das", authz.RoleOwner, "")
		c.Add(11 * time.Minute)
		b.fails("POST", "/api/v1/me/second-step", nil, "confirm_password")
		b.fails("POST", "/api/v1/me/confirm", ConfirmIn{"wrong"}, "password:password_wrong")
		b.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)
		var start SecondStepStart
		b.ok("POST", "/api/v1/me/second-step", nil, &start)
		var secret []byte
		if err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
			a, err := tx.AccountByEmail("rina.das@example.org")
			if err != nil {
				return err
			}
			secret, err = s.Keys.DecryptSecret("accounts|totp_secret|"+a.ID, a.TOTPSecret)
			return err
		}); err != nil || crypto.TOTPText(secret) != start.Secret {
			t.Fatal(err)
		}
		b.fails("POST", "/api/v1/me/second-step/confirm", CodeIn{"000000"}, "second_step_wrong")
		var codes RecoveryCodes
		b.ok("POST", "/api/v1/me/second-step/confirm", CodeIn{crypto.TOTPNow(secret, c.Now())}, &codes)
		if len(codes.Codes) != 10 {
			t.Fatal(codes)
		}
		c.Add(time.Minute)
		b2 := w.browser()
		in := LoginIn{Email: "rina.das@example.org", Password: testkit.Password}
		b2.fails("POST", "/api/v1/login", in, "second_step_needed")
		in.Code = crypto.TOTPNow(secret, c.Now())
		b2.ok("POST", "/api/v1/login", in, nil)
		b2.fails("POST", "/api/v1/login", in, "second_step_wrong") // the same code again
		in.Code = strings.ToLower(codes.Codes[3])
		b2.ok("POST", "/api/v1/login", in, nil)
		b2.fails("POST", "/api/v1/login", in, "second_step_wrong") // a recovery code works once
		in.Password = "wrong"
		b2.fails("POST", "/api/v1/login", in, "login_failed") // never says that the code was right
	})
}

func TestSecondStepCanBeRequired(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	b := w.as("Rina Das", authz.RoleOwner, "")
	p := testkit.Project(t, s, "Water")
	collector := w.as("Karim", "collector", p)
	st := Settings{Settings: s.Settings()}
	st.Name, st.SecondStep = "Test Trust", "managers"
	b.ok("PUT", "/api/v1/settings", st, nil)
	b.fails("GET", "/api/v1/people", nil, "second_step_required")
	var me Me
	b.ok("GET", "/api/v1/me", nil, &me)
	if !me.MustAddSecondStep {
		t.Fatal("the person is not told")
	}
	collector.ok("GET", "/api/v1/projects/"+p, nil, nil)
}

func TestPeopleAndRoles(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p1, p2 := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		helper := w.as("Help Desk", "people-manager", "")
		manager := w.as("Mina Roy", "project-manager", p1)

		// Someone new gets a link, chooses a password and is in.
		var kid Person
		manager.ok("POST", "/api/v1/projects/"+p1+"/team", PersonNew{Name: "Karim Ali", Email: "karim@example.org", Roles: []RoleIn{{Role: "analyst"}}}, &kid)
		if len(kid.Roles) != 1 || kid.CanSignIn {
			t.Fatalf("%+v", kid)
		}
		var link LinkOut
		manager.ok("POST", "/api/v1/projects/"+p1+"/team/"+kid.ID+"/link", LinkIn{}, &link)
		_, token, _ := strings.Cut(link.URL, "#")
		karim := w.browser()
		var inv InvitationOut
		karim.ok("POST", "/api/v1/invitation", TokenIn{token}, &inv)
		if inv.Email != "karim@example.org" || link.Kind != "invite" {
			t.Fatalf("%+v %+v", inv, link)
		}
		karim.fails("POST", "/api/v1/invitation/accept", AcceptIn{token, "short"}, "password:password_short")
		karim.fails("POST", "/api/v1/invitation/accept", AcceptIn{token, "Karim 2026"}, "password:password_common") // from his address
		karim.ok("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, nil)
		w.browser().fails("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, "code_invalid")
		var ps []ProjectOut
		karim.ok("GET", "/api/v1/projects", nil, &ps)
		if len(ps) != 1 || ps[0].ID != p1 {
			t.Fatalf("%+v", ps)
		}
		karim.fails("GET", "/api/v1/projects/"+p2, nil, "not_found")

		var team []Person
		manager.ok("GET", "/api/v1/projects/"+p1+"/team", nil, &team)
		if i := slices.IndexFunc(team, func(p Person) bool { return p.ID == kid.ID }); i < 0 || team[i].LastLoginAt != c.Now().UnixMilli() {
			t.Errorf("the project does not see that Karim has signed in: %+v", team)
		}
		if e := owner.logged("account.created"); e.ObjectID != kid.ID || e.Project != p1 {
			t.Errorf("the log of the project does not show who added Karim: %+v", e)
		}

		// Karim can read data, so someone who cannot must not be able to become Karim.
		helper.fails("POST", "/api/v1/people/"+kid.ID+"/link", LinkIn{}, "not_allowed")
		helper.fails("POST", "/api/v1/people/"+kid.ID+"/enrolment", EnrolIn{}, "not_allowed")
		helper.fails("DELETE", "/api/v1/people/"+kid.ID+"/second-step", nil, "not_allowed")
		// Karim also works elsewhere, which this manager cannot see.
		owner.ok("POST", "/api/v1/projects/"+p2+"/team/"+kid.ID+"/roles", RoleIn{Role: "analyst"}, nil)
		manager.fails("POST", "/api/v1/projects/"+p1+"/team/"+kid.ID+"/link", LinkIn{}, "not_allowed")
		owner.ok("POST", "/api/v1/people/"+kid.ID+"/link", LinkIn{}, &link)
		if link.Kind != "reset" {
			t.Fatal(link.Kind)
		}

		// Nobody reaches above their own rights.
		var people []Person
		owner.ok("GET", "/api/v1/people", nil, &people)
		find := func(name string) Person {
			for _, p := range people {
				if p.Name == name {
					return p
				}
			}
			t.Fatal(name)
			return Person{}
		}
		// A letter that can be typed as one character or as two is kept as one, so that a search finds it.
		var typed Person
		if owner.ok("POST", "/api/v1/people", PersonNew{Name: "ম\u09af\u09bcনা"}, &typed); typed.Name != "ম\u09dfনা" {
			t.Errorf("name %+q", typed.Name)
		}
		rina := find("Rina Das")
		helper.fails("POST", "/api/v1/people/"+rina.ID+"/link", LinkIn{}, "not_allowed")
		helper.fails("PUT", "/api/v1/people/"+rina.ID, PersonIn{Name: "X", Status: "disabled"}, "not_allowed")
		helper.fails("POST", "/api/v1/people/"+kid.ID+"/roles", RoleIn{Role: "administrator"}, "not_allowed")
		helper.fails("POST", "/api/v1/people/"+find("Help Desk").ID+"/roles", RoleIn{Role: "people-manager"}, "own_grant")
		helper.fails("DELETE", "/api/v1/people/"+rina.ID+"/roles/"+rina.Roles[0].ID, nil, "not_allowed")
		manager.fails("POST", "/api/v1/projects/"+p1+"/team/"+kid.ID+"/roles", RoleIn{Role: "administrator"}, "role:role_invalid")
		owner.fails("DELETE", "/api/v1/people/"+rina.ID+"/roles/"+rina.Roles[0].ID, nil, "own_grant")

		// Taking a role away, or switching someone off, works at once.
		karim.ok("GET", "/api/v1/projects/"+p1, nil, nil)
		manager.ok("DELETE", "/api/v1/projects/"+p1+"/team/"+kid.ID+"/roles/"+kid.Roles[0].ID, nil, nil)
		karim.fails("GET", "/api/v1/projects/"+p1, nil, "not_found")
		owner.ok("PUT", "/api/v1/people/"+kid.ID, PersonIn{Name: "Karim Ali", Email: "karim@example.org", Status: "disabled"}, nil)
		karim.fails("GET", "/api/v1/me", nil, "sign_in")
		karim.fails("POST", "/api/v1/login", LoginIn{Email: "karim@example.org", Password: goodPassword}, "login_failed")

		var check AuditCheck
		owner.ok("POST", "/api/v1/audit/check", nil, &check)
		if !check.OK || check.Entries < 10 {
			t.Fatalf("%+v", check)
		}
	})
}

func TestOwnRoles(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		admin := w.as("Ad Min", "administrator", "")
		var r RoleOut
		admin.ok("POST", "/api/v1/roles", RoleSave{Scope: "project", Name: "Checker", Can: []authz.Cap{authz.SubmissionReview}}, &r)
		if len(r.Can) != 4 { // project.read, form.read, submission.read come along
			t.Fatal(r.Can)
		}
		for _, name := range []string{"Checker", "Analyst"} {
			admin.fails("POST", "/api/v1/roles", RoleSave{Scope: "project", Name: name, Can: []authz.Cap{authz.ProjectRead}}, "name:role_name_taken")
		}
		admin.fails("POST", "/api/v1/roles", RoleSave{Scope: "site", Name: "Super", Can: []authz.Cap{authz.SiteManage}}, "not_allowed")
		admin.fails("POST", "/api/v1/roles", RoleSave{Scope: "project", Name: "Odd", Can: []authz.Cap{authz.SiteManage}}, "role:role_invalid")
		admin.fails("PUT", "/api/v1/roles/analyst", RoleSave{Scope: "project", Name: "Analyst", Can: []authz.Cap{authz.ProjectRead}}, "role:role_invalid")
		var kid Person
		owner.ok("POST", "/api/v1/projects/"+p+"/team", PersonNew{Name: "Karim", Roles: []RoleIn{{Role: r.ID}}}, &kid)
		admin.fails("DELETE", "/api/v1/roles/"+r.ID, nil, "role_in_use")
		owner.ok("DELETE", "/api/v1/projects/"+p+"/team/"+kid.ID+"/roles/"+kid.Roles[0].ID, nil, nil)
		admin.ok("DELETE", "/api/v1/roles/"+r.ID, nil, nil)
	})
}

func TestPasswordChangeSignsOthersOut(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	b := w.as("Rina Das", authz.RoleOwner, "")
	b2 := w.browser()
	b2.ok("POST", "/api/v1/login", LoginIn{Email: "rina.das@example.org", Password: testkit.Password}, nil)
	b.fails("POST", "/api/v1/me/password", PasswordIn{"wrong", goodPassword}, "current:password_wrong")
	b.ok("POST", "/api/v1/me/password", PasswordIn{testkit.Password, goodPassword}, nil)
	b.ok("GET", "/api/v1/me", nil, nil)
	b2.fails("GET", "/api/v1/me", nil, "sign_in")
}
