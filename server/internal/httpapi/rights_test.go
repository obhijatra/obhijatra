// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var byDistrict = authz.Rows{Kind: "match", Field: "district", Property: "district"}

// lives gives someone a district.
func (w *world) lives(person, district string) {
	w.t.Helper()
	w.tx(func(t *store.Tx) error {
		a, err := t.Account(person)
		if err != nil {
			return err
		}
		a.Properties = map[string]string{"district": district}
		return t.UpdateAccount(a)
	})
}

// holds gives someone a role without asking anybody.
func (w *world) holds(person, role, project string, rows authz.Rows, until int64) string {
	w.t.Helper()
	g := store.Grant{ID: id.New(), Account: person, Project: project, Role: role, Rows: rows, ExpiresAt: until, CreatedAt: w.s.Clock.Ms()}
	w.tx(func(t *store.Tx) error { return t.CreateGrant(g) })
	return g.ID
}

func (w *world) tx(fn func(*store.Tx) error) {
	w.t.Helper()
	if err := w.s.DB.Write(context.Background(), fn); err != nil {
		w.t.Fatal(err)
	}
}

// signIn opens a browser for someone made by testkit.Person.
func (w *world) signIn(a store.Account) *browser {
	w.t.Helper()
	b := w.browser()
	b.ok("POST", "/api/v1/login", LoginIn{Email: a.Email, Password: testkit.Password}, nil)
	return b
}

// link makes a password link and returns its token.
func (b *browser) link(path string) string {
	b.t.Helper()
	var l LinkOut
	b.ok("POST", path, nil, &l)
	_, token, _ := strings.Cut(l.URL, "#")
	return token
}

func TestRowLimitsAreComparedWithValues(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		w.lives(mina.ID, "Dhaka")
		w.holds(mina.ID, "project-manager", p, byDistrict, 0)
		manager := w.signIn(mina)
		team := "/api/v1/projects/" + p + "/team"
		analyst := []RoleIn{{Role: "analyst", Rows: byDistrict}}

		for _, district := range []string{"Sylhet", ""} {
			puppet := PersonNew{Name: "Puppet", Email: "puppet@example.org", Properties: map[string]string{"district": district}, Roles: analyst}
			manager.fails("POST", team, puppet, "not_allowed")
		}
		var kid Person
		manager.ok("POST", team, PersonNew{Name: "Karim Ali", Email: "karim@example.org", Properties: map[string]string{"district": "Dhaka"}, Roles: analyst}, &kid)
		manager.link(team + "/" + kid.ID + "/link")

		// Someone with the same rule but another district.
		sima, _ := testkit.Person(t, s, "Sima Sen", "", "")
		w.lives(sima.ID, "Sylhet")
		grant := w.holds(sima.ID, "analyst", p, byDistrict, 0)
		manager.fails("POST", team+"/"+sima.ID+"/link", nil, "not_allowed")
		manager.fails("POST", team+"/"+sima.ID+"/enrolment", EnrolIn{}, "not_allowed")
		manager.fails("DELETE", team+"/"+sima.ID+"/roles/"+grant, nil, "not_allowed")
		w.lives(mina.ID, "")
		w.lives(sima.ID, "")
		manager.fails("POST", team+"/"+sima.ID+"/link", nil, "not_allowed")
	})
}

func TestPropertiesAndAddressNeedTheSameRights(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		helper := w.as("Help Desk", "people-manager", "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		w.lives(karim.ID, "Dhaka")
		w.holds(karim.ID, "analyst", p, byDistrict, 0)
		in := PersonIn{Name: "Karim Ali", Email: karim.Email, Status: "active", Properties: map[string]string{"district": "Sylhet"}}
		path := "/api/v1/people/" + karim.ID
		helper.fails("PUT", path, in, "not_allowed")
		in.Properties = map[string]string{"district": "Dhaka"}
		in.Email = "thief@example.org"
		helper.fails("PUT", path, in, "not_allowed")
		in.Email, in.Name = karim.Email, "Karim Uddin"
		helper.ok("PUT", path, in, nil)
		in.Properties["district"], in.Properties["team"] = "Sylhet", "3"
		owner.ok("PUT", path, in, nil)
		var log AuditPage
		owner.ok("GET", "/api/v1/audit?action=account.updated", nil, &log)
		details := strings.ReplaceAll(string(log.Entries[0].Details), " ", "")
		if !strings.Contains(details, `["district","team"]`) || strings.Contains(details, "Sylhet") {
			t.Errorf("the log should name the changed properties without their values: %s", details)
		}

		// Looking after collectors is what people managers are for.
		sima, _ := testkit.Person(t, s, "Sima Sen", "collector", p)
		helper.ok("PUT", "/api/v1/people/"+sima.ID, PersonIn{Name: "Sima Sen", Email: sima.Email, Status: "active", Properties: map[string]string{"district": "Khulna"}}, nil)
		helper.fails("PUT", "/api/v1/people/"+sima.ID, PersonIn{Name: "Sima Sen", Email: "thief@example.org", Status: "active", Properties: map[string]string{"district": "Khulna"}}, "not_allowed")
	})
}

func TestLinksEndWhenTheirMakerMayNoLongerMakeThem(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		helper := w.as("Help Desk", "people-manager", "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		stranger := w.browser()
		path := "/api/v1/people/" + karim.ID + "/link"

		token := helper.link(path)
		stranger.ok("POST", "/api/v1/invitation", TokenIn{token}, nil)
		owner.ok("POST", "/api/v1/projects/"+p+"/team/"+karim.ID+"/roles", RoleIn{Role: "data-manager"}, nil)
		stranger.fails("POST", "/api/v1/invitation", TokenIn{token}, "code_invalid")
		stranger.fails("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, "code_invalid")

		// The maker is gone: so are their links.
		sima, _ := testkit.Person(t, s, "Sima Sen", "", "")
		token = helper.link("/api/v1/people/" + sima.ID + "/link")
		w.tx(func(tx *store.Tx) error {
			a, err := tx.AccountByEmail("help.desk@example.org")
			if err != nil {
				return err
			}
			a.Status = "disabled"
			return tx.UpdateAccount(a)
		})
		stranger.fails("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, "code_invalid")

		// A link made by someone who does hold the rights still works.
		c.Add(time.Minute)
		stranger.ok("POST", "/api/v1/invitation/accept", AcceptIn{owner.link(path), goodPassword}, nil)
	})
}

func TestTemporaryRolesStayTemporary(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		hour := c.Now().Add(time.Hour).UnixMilli()
		temp, _ := testkit.Person(t, s, "Temp Orary", "", "")
		w.holds(temp.ID, "administrator", "", authz.AllRows, hour)
		admin := w.signIn(temp)
		second := PersonNew{Name: "Second Self", Email: "second@example.org", Roles: []RoleIn{{Role: "administrator"}}}
		admin.fails("POST", "/api/v1/people", second, "expires_at:after_yours")
		second.Roles[0].ExpiresAt = hour + 1
		admin.fails("POST", "/api/v1/people", second, "expires_at:after_yours")
		second.Roles[0].ExpiresAt = hour
		admin.ok("POST", "/api/v1/people", second, nil)

		// Ordinary collectors may stay.
		team := "/api/v1/projects/" + p + "/team"
		var kid Person
		admin.ok("POST", team, PersonNew{Name: "Karim", Roles: []RoleIn{{Role: "collector"}}}, &kid)

		// Nor by way of a role that someone already holds.
		var own RoleOut
		admin.ok("POST", "/api/v1/roles", RoleSave{"project", "Mine", "", []authz.Cap{authz.FormRead}}, &own)
		admin.ok("POST", team+"/"+kid.ID+"/roles", RoleIn{Role: own.ID}, nil)
		admin.fails("PUT", "/api/v1/roles/"+own.ID, RoleSave{"project", "Mine", "", []authz.Cap{authz.SubmissionExport}}, "not_allowed")
		admin.ok("PUT", "/api/v1/roles/"+own.ID, RoleSave{"project", "Mine", "", []authz.Cap{authz.FormEdit}}, nil)

		// Nor by signing in as someone whose role stays.
		boss, _ := testkit.Person(t, s, "Per Manent", "data-manager", p)
		admin.fails("POST", "/api/v1/people/"+boss.ID+"/link", nil, "not_allowed")
		admin.fails("POST", "/api/v1/people/"+boss.ID+"/enrolment", EnrolIn{}, "not_allowed")
		vera, _ := testkit.Person(t, s, "Vera Sen", "viewer", p) // whose rights are not sensitive
		admin.fails("POST", "/api/v1/people/"+vera.ID+"/link", nil, "not_allowed")
		// Removing people still works.
		var b Person
		admin.ok("GET", "/api/v1/people/"+boss.ID, nil, &b)
		admin.ok("DELETE", team+"/"+boss.ID+"/roles/"+b.Roles[0].ID, nil, nil)

		// Someone who may start projects until a certain day does not run them for ever.
		starter, _ := testkit.Person(t, s, "Star Ter", "", "")
		w.holds(starter.ID, "project-creator", "", authz.AllRows, hour)
		b2 := w.signIn(starter)
		var made ProjectOut
		b2.ok("POST", "/api/v1/projects", ProjectIn{Name: "Quick"}, &made)
		b2.ok("GET", "/api/v1/projects/"+made.ID, nil, nil)
		c.Add(59 * time.Minute)
		b2.ok("GET", "/api/v1/projects/"+made.ID, nil, nil)
		c.Add(2 * time.Minute)
		b2.fails("GET", "/api/v1/projects/"+made.ID, nil, "not_found")
	})
}

func TestSharedCollectors(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p, secret := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Secret shelter survey")
		manager := w.as("Mina Roy", "project-manager", p)
		helper := w.as("Help Desk", "people-manager", "")
		supervisor := w.as("Super Visor", "supervisor", p)
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		team := "/api/v1/projects/" + p + "/team/" + karim.ID
		people := "/api/v1/people/" + karim.ID

		// In one project, the people who look after it may do both.
		manager.link(team + "/link")
		supervisor.ok("POST", team+"/enrolment", EnrolIn{}, nil)
		// People managers set up phones, not passwords.
		helper.ok("POST", people+"/enrolment", EnrolIn{}, nil)
		helper.fails("POST", people+"/link", nil, "not_allowed")

		w.holds(karim.ID, "collector", secret, authz.AllRows, 0)
		manager.fails("POST", team+"/link", nil, "not_allowed")
		manager.fails("POST", team+"/enrolment", EnrolIn{}, "not_allowed")
		helper.ok("POST", people+"/enrolment", EnrolIn{}, nil)
		w.holds(karim.ID, "viewer", p, authz.AllRows, 0)
		helper.fails("POST", people+"/enrolment", EnrolIn{}, "not_allowed")
	})
}

func TestTheLastOwnerIsOneWhoStays(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Das", "", "")
		grant := w.holds(rina.ID, authz.RoleOwner, "", authz.AllRows, 0)
		deputy, _ := testkit.Person(t, s, "Dep Uty", "", "")
		w.holds(deputy.ID, authz.RoleOwner, "", authz.AllRows, c.Now().Add(time.Hour).UnixMilli())
		b := w.signIn(deputy)
		b.fails("DELETE", "/api/v1/people/"+rina.ID+"/roles/"+grant, nil, "last_owner")
		off := PersonIn{Name: "Rina Das", Email: rina.Email, Status: "disabled"}
		b.fails("PUT", "/api/v1/people/"+rina.ID, off, "last_owner")

		// Someone without an address cannot sign in, so they do not count either.
		other := w.as("Other Owner", authz.RoleOwner, "")
		other.ok("PUT", "/api/v1/people/"+rina.ID, PersonIn{Name: "Rina Das", Status: "active"}, nil)
		var o Me
		other.ok("GET", "/api/v1/me", nil, &o)
		b.fails("PUT", "/api/v1/people/"+o.ID, PersonIn{Name: "Other Owner", Email: o.Email, Status: "disabled"}, "last_owner")
	})
}

func TestSetupIsOnlyForAnEmptyServer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		// A server with people but, through some accident, no owner.
		testkit.Person(t, s, "Karim Ali", "", "")
		var st Status
		b := w.browser()
		b.ok("GET", "/api/v1/status", nil, &st)
		if st.SetupNeeded {
			t.Error("a server with people in it offers set-up")
		}
		code, err := w.api.People.SetupCode(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		b.fails("POST", "/api/v1/setup", SetupIn{Code: code, Organisation: "Thieves", Name: "Mal", Email: "mal@example.org", Password: goodPassword}, "already_set_up")
	})
}

func TestCodesEndWithThePasswordOrThePerson(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		open := func() (n int) {
			t.Helper()
			err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
				return tx.Row(`SELECT COUNT(*) FROM one_time_codes WHERE used_at IS NULL`, nil, &n)
			})
			if err != nil {
				t.Fatal(err)
			}
			return n
		}

		// A code made in a stolen session must not outlive the password change that ends the session.
		owner.ok("POST", "/api/v1/me/enrolment", EnrolIn{Hours: 168}, nil)
		owner.ok("POST", "/api/v1/me/password", PasswordIn{testkit.Password, goodPassword}, nil)
		if n := open(); n != 0 {
			t.Errorf("%d codes survive a new password", n)
		}

		path := "/api/v1/people/" + karim.ID
		on := PersonIn{Name: "Karim Ali", Email: karim.Email, Status: "active"}
		off := on
		off.Status = "disabled"
		owner.ok("POST", path+"/enrolment", EnrolIn{}, nil)
		token := owner.link(path + "/link")
		owner.ok("PUT", path, off, nil)
		if n := open(); n != 0 {
			t.Errorf("%d codes survive switching the person off", n)
		}
		w.browser().fails("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, "code_invalid")
		owner.fails("POST", path+"/link", nil, "account_disabled")
		owner.fails("POST", path+"/enrolment", EnrolIn{}, "account_disabled")
		owner.ok("PUT", path, on, nil)
		w.browser().fails("POST", "/api/v1/login", LoginIn{Email: karim.Email, Password: goodPassword}, "login_failed")

		// Choosing a password with a link ends the other codes too.
		owner.ok("POST", path+"/enrolment", EnrolIn{}, nil)
		w.browser().ok("POST", "/api/v1/invitation/accept", AcceptIn{owner.link(path + "/link"), goodPassword}, nil)
		if n := open(); n != 0 {
			t.Errorf("%d codes survive a password chosen with a link", n)
		}
	})
}
