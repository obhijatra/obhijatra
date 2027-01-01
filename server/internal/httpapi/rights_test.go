// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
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
	b.ok("POST", path, LinkIn{}, &l)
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
		manager.fails("POST", team+"/"+sima.ID+"/link", LinkIn{}, "not_allowed")
		manager.fails("POST", team+"/"+sima.ID+"/enrolment", EnrolIn{}, "not_allowed")
		manager.fails("DELETE", team+"/"+sima.ID+"/roles/"+grant, nil, "not_allowed")
		w.lives(mina.ID, "")
		w.lives(sima.ID, "")
		manager.fails("POST", team+"/"+sima.ID+"/link", LinkIn{}, "not_allowed")
	})
}

// "এলাকায়" can be typed with one sign for its last letter, U+09DF, or with two that look the same.
func TestDetailsAndLimitsAreKeptInOneSpelling(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		const one, two = "\u098f\u09b2\u09be\u0995\u09be\u09df", "\u098f\u09b2\u09be\u0995\u09be\u09af\u09bc"
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		limit := authz.Rows{Kind: "match", Field: two, Property: two}
		in := PersonNew{Name: "Karim Ali", Properties: map[string]string{two: two}, Roles: []RoleIn{{Role: "collector", Rows: limit}}}
		want := map[string]string{one: one}
		var karim Person
		owner.ok("POST", "/api/v1/projects/"+p+"/team", in, &karim)
		if !maps.Equal(karim.Properties, want) {
			t.Errorf("made with %+q", karim.Properties)
		}
		if r := karim.Roles[0].Rows; r.Field != one || r.Property != one {
			t.Errorf("the role is limited by %+q", r)
		}
		var now Person
		owner.ok("PUT", "/api/v1/people/"+karim.ID, PersonIn{Name: karim.Name, Status: "active", Properties: in.Properties}, &now)
		if !maps.Equal(now.Properties, want) {
			t.Errorf("changed to %+q", now.Properties)
		}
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

		// The same for collectors: properties can decide which rows of a shared list their phone gets.
		sima, _ := testkit.Person(t, s, "Sima Sen", "collector", p)
		path = "/api/v1/people/" + sima.ID
		helper.ok("PUT", path, PersonIn{Name: "Sima Roy", Email: sima.Email, Status: "active"}, nil)
		helper.fails("PUT", path, PersonIn{Name: "Sima Roy", Email: "thief@example.org", Status: "active"}, "not_allowed")
		in = PersonIn{Name: "Sima Roy", Email: sima.Email, Status: "active", Properties: map[string]string{"district": "Khulna"}}
		helper.fails("PUT", path, in, "not_allowed")
		owner.ok("PUT", path, in, nil)
		// Before someone has a role, properties mean nothing yet.
		nobody, _ := testkit.Person(t, s, "No Role", "", "")
		in.Name, in.Email = "No Role", nobody.Email
		helper.ok("PUT", "/api/v1/people/"+nobody.ID, in, nil)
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
		admin.ok("POST", "/api/v1/roles", RoleSave{Scope: "project", Name: "Mine", Can: []authz.Cap{authz.FormRead}}, &own)
		admin.ok("POST", team+"/"+kid.ID+"/roles", RoleIn{Role: own.ID}, nil)
		admin.fails("PUT", "/api/v1/roles/"+own.ID, RoleSave{Scope: "project", Name: "Mine", Can: []authz.Cap{authz.SubmissionExport}}, "not_allowed")
		admin.ok("PUT", "/api/v1/roles/"+own.ID, RoleSave{Scope: "project", Name: "Mine", Can: []authz.Cap{authz.FormEdit}}, nil)

		// Nor by signing in as someone whose role stays. Their own device code would be the next step.
		helped, _ := testkit.Person(t, s, "Sima Sen", "collector", p)
		admin.fails("POST", team+"/"+helped.ID+"/link", LinkIn{}, "not_allowed")
		admin.fails("POST", team+"/"+helped.ID+"/enrolment", EnrolIn{}, "not_allowed")
		boss, _ := testkit.Person(t, s, "Per Manent", "data-manager", p)
		admin.fails("POST", "/api/v1/people/"+boss.ID+"/link", LinkIn{}, "not_allowed")
		admin.fails("POST", "/api/v1/people/"+boss.ID+"/enrolment", EnrolIn{}, "not_allowed")
		vera, _ := testkit.Person(t, s, "Vera Sen", "viewer", p) // whose rights are not sensitive
		admin.fails("POST", "/api/v1/people/"+vera.ID+"/link", LinkIn{}, "not_allowed")
		// Removing people still works.
		var b Person
		admin.ok("GET", "/api/v1/people/"+boss.ID, nil, &b)
		admin.ok("DELETE", team+"/"+boss.ID+"/roles/"+b.Roles[0].ID, nil, nil)

		// Someone who may start projects until a certain day does not run them for ever.
		starter, _ := testkit.Person(t, s, "Star Ter", "", "")
		w.holds(starter.ID, "project-creator", "", authz.AllRows, hour)
		b2 := w.signIn(starter)
		var made ProjectOut
		b2.ok("POST", "/api/v1/projects", ProjectNew{Name: "Quick"}, &made)
		b2.ok("GET", "/api/v1/projects/"+made.ID, nil, nil)
		c.Add(59 * time.Minute)
		b2.ok("GET", "/api/v1/projects/"+made.ID, nil, nil)
		c.Add(2 * time.Minute)
		b2.fails("GET", "/api/v1/projects/"+made.ID, nil, "not_found")
	})
}

func TestAnEndedRoleCanBeGivenAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p, other := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		soon := c.Now().Add(5 * time.Minute).UnixMilli()
		w.holds(karim.ID, "analyst", p, authz.AllRows, soon)
		w.holds(karim.ID, "analyst", other, authz.AllRows, soon)
		w.holds(karim.ID, "viewer", p, authz.AllRows, 0)
		path := "/api/v1/projects/" + p + "/team/" + karim.ID + "/roles"
		month := RoleIn{Role: "analyst", ExpiresAt: c.Now().Add(30 * 24 * time.Hour).UnixMilli()}

		// While it runs, giving it once more would quietly change its end.
		owner.fails("POST", path, month, "role_already_given")
		owner.fails("POST", path, RoleIn{Role: "viewer"}, "role_already_given")

		c.Add(5 * time.Minute)
		owner.ok("POST", path, month, nil)
		var got Person
		owner.ok("GET", "/api/v1/people/"+karim.ID, nil, &got)
		ends := map[string]int64{}
		for _, r := range got.Roles {
			ends[r.Role+" "+r.Project] = r.ExpiresAt
		}
		if len(got.Roles) != 3 || ends["analyst "+p] != month.ExpiresAt || ends["analyst "+other] != soon {
			t.Errorf("roles now: %+v", got.Roles)
		}
		if e := string(owner.logged("role.given").Details); !strings.Contains(e, fmt.Sprintf(`"replaces_ended":%d`, soon)) {
			t.Errorf("the audit log says %s", e)
		}
		owner.fails("POST", path, month, "role_already_given")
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
		manager.ok("POST", team+"/enrolment", EnrolIn{}, nil)
		supervisor.ok("POST", team+"/enrolment", EnrolIn{}, nil)
		// People managers make accounts. A phone receives shared lists, which they may not read.
		helper.fails("POST", people+"/enrolment", EnrolIn{}, "not_allowed")
		helper.fails("POST", people+"/link", LinkIn{}, "not_allowed")

		w.holds(karim.ID, "collector", secret, authz.AllRows, 0)
		manager.fails("POST", team+"/link", LinkIn{}, "not_allowed")
		manager.fails("POST", team+"/enrolment", EnrolIn{}, "not_allowed")
		supervisor.fails("POST", team+"/enrolment", EnrolIn{}, "not_allowed")
	})
}

// What a phone shows goes beyond the rights of the person: whoever fills in forms also gets the shared
// lists of those forms, and does not need the right to read lists for that. A password link is no way
// round it: whoever opens it is signed in as the person, and makes a device code for "their own" phone.
func TestLinksAndDeviceCodesNeedTheRightToReadLists(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		viewer, _ := testkit.Person(t, s, "Vera Sen", "viewer", p)
		team := "/api/v1/projects/" + p + "/team/"

		var phones, lists RoleOut
		owner.ok("POST", "/api/v1/roles", RoleSave{Scope: "project", Name: "Phones", Can: []authz.Cap{authz.DevicesManage, authz.TeamManage, authz.FormRead, authz.SubmissionSummary}}, &phones)
		owner.ok("POST", "/api/v1/roles", RoleSave{Scope: "project", Name: "Lists", Can: []authz.Cap{authz.ListRead}}, &lists)
		mina, _ := testkit.Person(t, s, "Mina Roy", phones.ID, p)
		refused := func(b *browser, person string) {
			t.Helper()
			b.fails("POST", person+"/link", LinkIn{}, "not_allowed")
			b.fails("POST", person+"/enrolment", EnrolIn{}, "not_allowed")
		}
		b := w.signIn(mina)
		refused(b, team+karim.ID)
		b.link(team + viewer.ID + "/link")
		b.ok("POST", team+viewer.ID+"/enrolment", EnrolIn{}, nil)

		// Not all rows, and not for as long as the collector's own role.
		soon := c.Now().Add(time.Hour).UnixMilli()
		limited := w.holds(mina.ID, lists.ID, p, byDistrict, 0)
		refused(b, team+karim.ID)
		w.tx(func(tx *store.Tx) error { return tx.DeleteGrant(limited) })
		short := w.holds(mina.ID, lists.ID, p, authz.AllRows, soon)
		refused(b, team+karim.ID)
		w.tx(func(tx *store.Tx) error { return tx.DeleteGrant(short) })
		w.holds(mina.ID, lists.ID, p, authz.AllRows, 0)
		b.link(team + karim.ID + "/link")
		b.ok("POST", team+karim.ID+"/enrolment", EnrolIn{}, nil)

		// Nor with ready-made roles that are limited to some rows, for a collector with the same limit: it
		// is about records, and a phone gets the rows of every district.
		sumon, _ := testkit.Person(t, s, "Sumon Das", "", "")
		w.lives(sumon.ID, "Dhaka")
		w.holds(sumon.ID, "collector", p, byDistrict, 0)
		for _, role := range []string{"project-manager", "supervisor"} {
			local, _ := testkit.Person(t, s, "Local "+role, "", "")
			w.lives(local.ID, "Dhaka")
			limited := w.holds(local.ID, role, p, byDistrict, 0)
			b := w.signIn(local)
			refused(b, team+sumon.ID)
			w.tx(func(tx *store.Tx) error { return tx.DeleteGrant(limited) })
			w.holds(local.ID, role, p, authz.AllRows, 0)
			b.ok("POST", team+sumon.ID+"/enrolment", EnrolIn{}, nil)
		}

		// Someone who manages people and sees the project, but no lists: with a role of their own making,
		// or with two ready-made ones.
		var accounts RoleOut
		owner.ok("POST", "/api/v1/roles", RoleSave{Scope: "site", Name: "Accounts", Can: []authz.Cap{authz.PeopleManage, authz.ProjectRead}}, &accounts)
		both, _ := testkit.Person(t, s, "Front Office", "people-manager", "")
		w.holds(both.ID, "viewer", p, authz.AllRows, 0)
		person := "/api/v1/people/" + karim.ID
		for _, helper := range []*browser{w.as("Help Desk", accounts.ID, ""), w.signIn(both)} {
			refused(helper, person)
			// A new password goes to the address, and properties can decide which rows a phone gets.
			helper.fails("PUT", person, PersonIn{Name: "Karim Ali", Email: "thief@example.org", Status: "active"}, "not_allowed")
			helper.fails("PUT", person, PersonIn{Name: "Karim Ali", Email: karim.Email, Status: "active", Properties: map[string]string{"district": "Khulna"}}, "not_allowed")
		}
	})
}

// opens reports whether a device code still opens somebody's account, without using it up.
func (w *world) opens(code string) bool {
	w.t.Helper()
	undo := errors.New("undo")
	err := w.s.DB.Write(context.Background(), func(t *store.Tx) error {
		if _, err := w.api.People.UseEnrolCode(t, code); err != nil {
			return err
		}
		return undo
	})
	if !errors.Is(err, undo) && !errors.Is(err, people.ErrCodeInvalid) {
		w.t.Fatal(err)
	}
	return errors.Is(err, undo)
}

func (b *browser) deviceCode(path string) string {
	b.t.Helper()
	var out EnrolOut
	b.ok("POST", path+"/enrolment", EnrolIn{Hours: 168}, &out)
	return out.Code
}

// Whoever may not make a link or code any more must not have one that still works either.
func TestCodesEndWithTheRightToMakeThem(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		stranger := w.browser()
		becomes := func(person, grant, role string) {
			t.Helper()
			w.tx(func(tx *store.Tx) error { return tx.DeleteGrant(grant) })
			if role != "" {
				w.holds(person, role, p, authz.AllRows, 0)
			}
		}
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		team := "/api/v1/projects/" + p + "/team/" + karim.ID

		// A project manager who is a collector from now on still sees that the project exists.
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		grant := w.holds(mina.ID, "project-manager", p, authz.AllRows, 0)
		b := w.signIn(mina)
		link, code := b.link(team+"/link"), b.deviceCode(team)
		stranger.ok("POST", "/api/v1/invitation", TokenIn{link}, nil)
		if !w.opens(code) {
			t.Fatal("a new code does not work")
		}
		becomes(mina.ID, grant, "data-manager") // who reads everything, but does not look after people
		stranger.fails("POST", "/api/v1/invitation", TokenIn{link}, "code_invalid")
		stranger.fails("POST", "/api/v1/invitation/accept", AcceptIn{link, goodPassword}, "code_invalid")
		if w.opens(code) {
			t.Error("the device code of a former project manager still works")
		}

		// A supervisor looks after devices, not after passwords.
		super, _ := testkit.Person(t, s, "Super Visor", "supervisor", p)
		if code = w.signIn(super).deviceCode(team); !w.opens(code) {
			t.Error("a supervisor's code does not work")
		}

		// Accounts without a role show nothing yet, but are not for everybody either.
		sima, _ := testkit.Person(t, s, "Sima Sen", "", "")
		help, _ := testkit.Person(t, s, "Help Desk", "", "")
		grant = w.holds(help.ID, "people-manager", "", authz.AllRows, 0)
		b = w.signIn(help)
		link, code = b.link("/api/v1/people/"+sima.ID+"/link"), b.deviceCode("/api/v1/people/"+sima.ID)
		if !w.opens(code) {
			t.Error("a people manager's code for someone without a role does not work")
		}
		becomes(help.ID, grant, "")
		stranger.fails("POST", "/api/v1/invitation", TokenIn{link}, "code_invalid")
		if w.opens(code) {
			t.Error("the device code of a former people manager still works")
		}
	})
}

// The settings can ask people for a second step. A device code from a colleague, or an older one of
// their own, must not be a way round it.
func TestDeviceCodesWaitForTheSecondStep(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		owner := w.signIn(rina)
		w.tx(func(tx *store.Tx) error { return tx.SetTOTP(rina.ID, []byte("not needed here"), 1, nil) })
		mina, _ := testkit.Person(t, s, "Mina Roy", "data-manager", p)
		viewer, _ := testkit.Person(t, s, "Asha Sen", "viewer", p)
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		people := "/api/v1/people/"

		her := w.signIn(mina)
		own := her.deviceCode("/api/v1/me")
		for setting, want := range map[string][3]string{
			"nobody":   {"", "", ""},
			"managers": {"person_needs_second_step", "", ""},
			"everyone": {"person_needs_second_step", "person_needs_second_step", ""},
		} {
			second := func(who string) { testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = who }) }
			second("nobody")
			codes := [3]string{own, owner.deviceCode(people + viewer.ID), owner.deviceCode(people + karim.ID)}
			second(setting)
			for i, code := range codes {
				if w.opens(code) != (want[i] == "") {
					t.Errorf("%s: code %d: %v", setting, i, w.opens(code))
				}
			}
			for i, person := range []string{mina.ID, viewer.ID, karim.ID} {
				if want[i] != "" {
					owner.fails("POST", people+person+"/enrolment", EnrolIn{}, want[i])
				}
			}
			if want[0] != "" { // to herself, it says what she must do
				her.fails("POST", "/api/v1/me/enrolment", EnrolIn{}, "second_step_required")
			}
		}
		w.tx(func(tx *store.Tx) error { return tx.SetTOTP(mina.ID, []byte("not needed here"), 1, nil) })
		owner.ok("POST", people+mina.ID+"/enrolment", EnrolIn{}, nil)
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
		owner.fails("POST", path+"/link", LinkIn{}, "account_disabled")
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

// TestDeletingAFormNeedsEveryRecord: with a form its records go out of everybody's sight, so someone
// who sees only some of them cannot take it away.
func TestDeletingAFormNeedsEveryRecord(t *testing.T) {
	eachRecords(t, func(w *records) {
		limited := w.limited("Mina Roy", "project-manager")
		empty := datatest.Form(w.t, w.s, w.project, "empty", "")
		limited.fails("DELETE", w.of(""), nil, "not_allowed")
		limited.ok("DELETE", "/api/v1/forms/"+empty.ID, nil, nil)
		w.as("Rina Roy", "project-manager", w.project).ok("DELETE", w.of(""), nil, nil)
	})
}

// TestOrdersForPhones: a supervisor locks, wipes and cuts off only the phones of people they cover, as
// long as their own role lasts, and never the phone of someone who may do more than they.
func TestOrdersForPhones(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		water, schools := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		phone := func(name, district, role, project string) (store.Account, string) {
			a, _ := testkit.Person(t, s, name, role, project)
			w.lives(a.ID, district)
			return a, w.addDevice(a.ID, name)
		}
		_, near := phone("Karim", "Dhaka", "collector", water)
		_, far := phone("Nila", "Sylhet", "collector", water)
		both, two := phone("Tuli", "Dhaka", "collector", water)
		w.holds(both.ID, "project-manager", schools, authz.AllRows, 0)
		_, manager := phone("Mina", "Dhaka", "project-manager", water)
		checker, auditor := phone("Abdul", "Dhaka", "collector", water)
		w.holds(checker.ID, "auditor", "", authz.AllRows, 0)
		_, stranger := phone("Rafi", "Dhaka", "collector", schools)
		gone, left := phone("Babu", "Dhaka", "", "")
		w.holds(gone.ID, "collector", water, authz.AllRows, 1) // the role ended long ago

		soon := c.Now().Add(9 * time.Minute).UnixMilli()
		moved, elsewhere := phone("Sima", "Dhaka", "", "")
		w.holds(moved.ID, "collector", water, authz.AllRows, 1)
		w.holds(moved.ID, "collector", schools, authz.AllRows, soon) // by now the phone holds records of that project only
		lead, _ := testkit.Person(t, s, "Lead", "", "")
		w.lives(lead.ID, "Dhaka")
		w.holds(lead.ID, "supervisor", water, byDistrict, 0)
		guest, _ := testkit.Person(t, s, "Guest", "", "")
		w.holds(guest.ID, "supervisor", water, authz.AllRows, soon)
		limited, short := w.signIn(lead), w.signIn(guest)

		try := func(who string, b *browser, device, want string) {
			t.Helper()
			at := "/api/v1/projects/" + water + "/devices/" + device
			for _, kind := range []string{"lock", "resend", "wipe"} {
				if got := b.code("POST", at+"/commands", CommandIn{Type: kind}); got != want {
					t.Errorf("%s, %s: %q, want %q", who, kind, got, want)
				}
			}
			if got := b.code("DELETE", at+"?refuse_records=true", nil); got != want {
				t.Errorf("%s, cutting off: %q, want %q", who, got, want)
			}
		}
		try("limited, own people", limited, near, "")
		try("limited, other district", limited, far, "not_found")
		try("limited, someone who left", limited, left, "")
		for who, b := range map[string]*browser{"limited": limited, "short": short} {
			try(who+", the manager", b, manager, "not_allowed")
			try(who+", someone with a role for the whole site", b, auditor, "not_allowed")
			try(who+", another project", b, stranger, "not_found")
			try(who+", someone who left for another project", b, elsewhere, "not_found")
			var page DevicePage
			b.ok("GET", "/api/v1/projects/"+water+"/devices", nil, &page)
			if slices.ContainsFunc(page.Devices, func(d DeviceOut) bool { return d.ID == elsewhere }) {
				t.Errorf("%s sees the phone of someone who left for another project", who)
			}
		}
		// What somebody does elsewhere does not protect their phone: it works for all of their projects.
		try("short, a manager of another project", short, two, "")
		try("short, other district", short, far, "")
		c.Add(9 * time.Minute)
		try("short, after their role ended", short, far, "not_found")
		try("limited, someone who left the other project too", limited, elsewhere, "")
	})
}
