// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"net/url"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

func escape(s string) string { return url.PathEscape(s) }

// Person is someone with an account.
type Person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Language  string `json:"language"`
	Status    string `json:"status"`
	CanSignIn bool   `json:"can_sign_in"`
	// PasswordEnded is for somebody who had a password until an administrator ended it, and has chosen no other yet.
	PasswordEnded bool              `json:"password_ended"`
	SecondStep    bool              `json:"second_step"`
	Properties    map[string]string `json:"properties"`
	Roles         []PersonRole      `json:"roles"`
	Devices       int               `json:"devices"`
	CreatedAt     int64             `json:"created_at"`
	LastLoginAt   int64             `json:"last_login_at"`
	Revision      string            `json:"revision"`
}

// PersonRole is a role a person holds. Project is empty for the whole site.
type PersonRole struct {
	ID        string     `json:"id"`
	Role      string     `json:"role"`
	Project   string     `json:"project"`
	Rows      authz.Rows `json:"rows"`
	ExpiresAt int64      `json:"expires_at"`
}

// RoleIn gives a role.
type RoleIn struct {
	Role      string     `json:"role"`
	Rows      authz.Rows `json:"rows"`
	ExpiresAt int64      `json:"expires_at,omitempty"`
}

// PersonNew adds a person. Roles are for the whole site here, or for the project when added there.
type PersonNew struct {
	Name       string            `json:"name"`
	Email      string            `json:"email"`
	Language   string            `json:"language"`
	Properties map[string]string `json:"properties"`
	Roles      []RoleIn          `json:"roles"`
}

// PersonIn changes a person who still is as the page saw them.
type PersonIn struct {
	Name       string            `json:"name"`
	Email      string            `json:"email"`
	Language   string            `json:"language"`
	Status     string            `json:"status"`
	Properties map[string]string `json:"properties"`
	Revision   string            `json:"revision"`
}

// LinkOut is a single-use link to choose a password.
type LinkOut struct {
	Kind      string `json:"kind"`
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expires_at"`
}

// LinkIn asks for a link to choose a password.
type LinkIn struct {
	// EndOld ends the old password at once and signs the person out of every browser.
	EndOld bool `json:"end_old,omitempty"`
}

// welcome is the page where somebody chooses a password. The token after it is not sent to any server when the
// link is opened.
const welcome = "/welcome#"

// EnrolIn asks for a code to connect a device.
type EnrolIn struct {
	Hours int `json:"hours"`
}

// EnrolOut is a single-use code to connect a device, as text and as a link for a QR code.
type EnrolOut struct {
	Code      string `json:"code"`
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expires_at"`
}

// RoleOut describes a role.
type RoleOut struct {
	ID          string      `json:"id"`
	Scope       string      `json:"scope"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Can         []authz.Cap `json:"can"`
	Builtin     bool        `json:"builtin"`
	Revision    string      `json:"revision"`
}

// RoleSave creates a role, or changes the one that the page saw at Revision.
type RoleSave struct {
	Scope       string      `json:"scope"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Can         []authz.Cap `json:"can"`
	Revision    string      `json:"revision,omitempty"`
}

// RolesOut lists roles and everything a role can hold.
type RolesOut struct {
	Roles     []RoleOut    `json:"roles"`
	Catalogue []authz.Info `json:"catalogue"`
}

func (a *API) peopleRoutes() {
	route(a, "GET /api/v1/people", Site(authz.PeopleRead), func(r *Req, _ None) ([]Person, error) {
		return a.persons(r, "")
	})
	route(a, "POST /api/v1/people", Site(authz.PeopleManage).Confirmed(), func(r *Req, in PersonNew) (Person, error) {
		return a.addPerson(r, in, "")
	})
	route(a, "GET /api/v1/people/{person}", Site(authz.PeopleRead), func(r *Req, _ None) (Person, error) {
		return a.person(r, r.Path("person"), "")
	})
	route(a, "PUT /api/v1/people/{person}", Site(authz.PeopleManage).Confirmed(), func(r *Req, in PersonIn) (Person, error) {
		if in.Status != "active" && in.Status != "disabled" {
			return Person{}, Invalid("status", "choice")
		}
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			acc, err := t.Account(r.Path("person"))
			return personRevision(acc), err
		})
		err := a.People.Update(r.Ctx(), r.Who, store.Account{ID: r.Path("person"), Name: in.Name, Email: in.Email, Language: a.language(in.Language), Status: in.Status, Properties: in.Properties}, r.Origin)
		if err != nil {
			return Person{}, err
		}
		return a.person(r, r.Path("person"), "")
	})
	route(a, "POST /api/v1/people/{person}/link", Site(authz.PeopleManage).Confirmed(), func(r *Req, in LinkIn) (LinkOut, error) {
		return a.passwordLink(r, in)
	})
	route(a, "POST /api/v1/people/{person}/link/mail", Site(authz.PeopleManage), func(r *Req, in TokenIn) (MailedOut, error) {
		return a.mailLink(r, in)
	})
	route(a, "DELETE /api/v1/people/{person}/second-step", Site(authz.PeopleManage).Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, a.People.StopSecondStep(r.Ctx(), r.Who, r.Path("person"), r.Origin)
	})
	route(a, "POST /api/v1/people/{person}/roles", Site(authz.PeopleManage).Confirmed(), func(r *Req, in RoleIn) (Person, error) {
		return a.giveRole(r, in, "")
	})
	route(a, "DELETE /api/v1/people/{person}/roles/{grant}", Site(authz.PeopleManage), func(r *Req, _ None) (None, error) {
		return None{}, a.takeRole(r, "")
	})
	route(a, "POST /api/v1/people/{person}/enrolment", Site(authz.PeopleManage).Confirmed(), func(r *Req, in EnrolIn) (EnrolOut, error) {
		return a.enrolCode(r, r.Path("person"), "", in)
	})
	route(a, "POST /api/v1/me/enrolment", SignedIn().Confirmed(), func(r *Req, in EnrolIn) (EnrolOut, error) {
		return a.enrolCode(r, r.Account.ID, "", in)
	})

	route(a, "GET /api/v1/projects/{project}/team", Project(authz.TeamRead, InPath), func(r *Req, _ None) ([]Person, error) {
		return a.persons(r, r.Project)
	})
	route(a, "POST /api/v1/projects/{project}/team", Project(authz.TeamManage, InPath).Confirmed(), func(r *Req, in PersonNew) (Person, error) {
		if len(in.Roles) == 0 {
			return Person{}, Invalid("roles", "required")
		}
		return a.addPerson(r, in, r.Project)
	})
	route(a, "POST /api/v1/projects/{project}/team/{person}/roles", Project(authz.TeamManage, InPath).Confirmed(), func(r *Req, in RoleIn) (Person, error) {
		return a.giveRole(r, in, r.Project)
	})
	route(a, "DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}", Project(authz.TeamManage, InPath), func(r *Req, _ None) (None, error) {
		return None{}, a.takeRole(r, r.Project)
	})
	route(a, "POST /api/v1/projects/{project}/team/{person}/link", Project(authz.TeamManage, InPath).Confirmed(), func(r *Req, in LinkIn) (LinkOut, error) {
		if _, err := a.person(r, r.Path("person"), r.Project); err != nil {
			return LinkOut{}, err
		}
		return a.passwordLink(r, in)
	})
	route(a, "POST /api/v1/projects/{project}/team/{person}/link/mail", Project(authz.TeamManage, InPath), func(r *Req, in TokenIn) (MailedOut, error) {
		if _, err := a.person(r, r.Path("person"), r.Project); err != nil {
			return MailedOut{}, err
		}
		return a.mailLink(r, in)
	})
	route(a, "POST /api/v1/projects/{project}/team/{person}/enrolment", Project(authz.DevicesManage, InPath).Confirmed(), func(r *Req, in EnrolIn) (EnrolOut, error) {
		if _, err := a.person(r, r.Path("person"), r.Project); err != nil {
			return EnrolOut{}, err
		}
		return a.enrolCode(r, r.Path("person"), r.Project, in)
	})

	route(a, "GET /api/v1/roles", SignedIn(), func(r *Req, _ None) (out RolesOut, err error) {
		out = RolesOut{Roles: []RoleOut{}, Catalogue: authz.Catalogue}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			rs, err := t.Roles()
			for _, x := range rs {
				out.Roles = append(out.Roles, roleOut(x))
			}
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/roles", Site(authz.RolesManage).Confirmed(), func(r *Req, in RoleSave) (RoleOut, error) {
		s, err := a.People.SaveRole(r.Ctx(), r.Who, store.Role{Scope: in.Scope, Name: in.Name, Description: in.Description, Caps: in.Can}, r.Origin)
		return roleOut(s), err
	})
	route(a, "PUT /api/v1/roles/{role}", Site(authz.RolesManage).Confirmed(), func(r *Req, in RoleSave) (RoleOut, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			role, err := t.Role(r.Path("role"))
			return roleRevision(role), err
		})
		s, err := a.People.SaveRole(r.Ctx(), r.Who, store.Role{ID: r.Path("role"), Scope: in.Scope, Name: in.Name, Description: in.Description, Caps: in.Can}, r.Origin)
		return roleOut(s), err
	})
	route(a, "DELETE /api/v1/roles/{role}", Site(authz.RolesManage), func(r *Req, _ None) (None, error) {
		return None{}, a.People.DeleteRole(r.Ctx(), r.Who, r.Path("role"), r.Origin)
	})
}

func roleOut(r store.Role) RoleOut {
	return RoleOut{r.ID, r.Scope, r.Name, r.Description, r.Caps, r.Builtin, roleRevision(r)}
}

func (a *API) persons(r *Req, project string) (out []Person, err error) {
	out = []Person{}
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		as, err := t.Accounts(project)
		if err != nil {
			return err
		}
		for _, acc := range as {
			p, err := personOut(t, acc, project)
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

func personOut(t *store.Tx, acc store.Account, project string) (Person, error) {
	p := Person{ID: acc.ID, Name: acc.Name, Email: acc.Email, Language: acc.Language, Status: acc.Status, CanSignIn: acc.PasswordHash != "", PasswordEnded: acc.PasswordEndedAt > 0,
		SecondStep: acc.TOTPConfirmed > 0, Properties: acc.Properties, Roles: []PersonRole{}, CreatedAt: acc.CreatedAt, LastLoginAt: acc.LastLoginAt,
		Revision: personRevision(acc)}
	gs, err := t.Grants(acc.ID, 0)
	if err != nil {
		return p, err
	}
	for _, g := range gs {
		if project == "" || g.Project == project {
			p.Roles = append(p.Roles, PersonRole{g.ID, g.Role, g.Project, g.Rows, g.ExpiresAt})
		}
	}
	p.Devices, err = t.ActiveDevices(acc.ID)
	return p, err
}

func (a *API) person(r *Req, person, project string) (p Person, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		acc, err := t.Account(person)
		if err != nil {
			return err
		}
		if p, err = personOut(t, acc, project); err != nil {
			return err
		}
		if project != "" && len(p.Roles) == 0 {
			return store.ErrNotFound
		}
		return nil
	})
	return p, err
}

func gift(in RoleIn, project string) people.RoleGift {
	if in.Rows.Kind == "" {
		in.Rows = authz.AllRows
	}
	return people.RoleGift{Role: in.Role, Project: project, Rows: in.Rows, ExpiresAt: in.ExpiresAt}
}

func (a *API) addPerson(r *Req, in PersonNew, project string) (Person, error) {
	var gifts []people.RoleGift
	for _, x := range in.Roles {
		gifts = append(gifts, gift(x, project))
	}
	acc, err := a.People.Add(r.Ctx(), r.Who, in.Name, in.Email, a.language(in.Language), in.Properties, gifts, r.Origin)
	if err != nil {
		return Person{}, err
	}
	return a.person(r, acc.ID, project)
}

func (a *API) giveRole(r *Req, in RoleIn, project string) (Person, error) {
	if _, err := a.People.Give(r.Ctx(), r.Who, r.Path("person"), gift(in, project), r.Origin); err != nil {
		return Person{}, err
	}
	return a.person(r, r.Path("person"), project)
}

func (a *API) takeRole(r *Req, project string) error {
	err := a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		g, err := t.Grant(r.Path("grant"))
		if err != nil {
			return err
		}
		if g.Project != project || g.Account != r.Path("person") {
			return store.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	return a.People.Take(r.Ctx(), r.Who, r.Path("grant"), r.Origin)
}

func (a *API) passwordLink(r *Req, in LinkIn) (LinkOut, error) {
	token, kind, until, err := a.People.Invite(r.Ctx(), r.Who, r.Path("person"), in.EndOld, r.Origin)
	if err != nil {
		return LinkOut{}, err
	}
	return LinkOut{kind, a.publicURL(r.Request) + welcome + token, until}, nil
}

func (a *API) enrolCode(r *Req, person, project string, in EnrolIn) (EnrolOut, error) {
	if in.Hours == 0 {
		in.Hours = 24
	}
	if in.Hours < 1 || in.Hours > 168 {
		return EnrolOut{}, Invalid("hours", "range")
	}
	code, until, err := a.People.EnrolCode(r.Ctx(), r.Who, person, project, time.Duration(in.Hours)*time.Hour, r.Origin)
	if err != nil {
		return EnrolOut{}, err
	}
	// Read after the code was made: if the key changes in between, that cancels the code.
	keys, err := a.Site.ReadSignKeys(r.Ctx())
	if err != nil {
		return EnrolOut{}, err
	}
	return EnrolOut{code[:5] + "-" + code[5:], a.publicURL(r.Request) + "/collect/#e=" + code + "." + keys.Current.KID(), until}, nil
}

func (a *API) identifyKey(_ *Req, _ string) error {
	return Problem{Status: http.StatusUnauthorized, Code: "sign_in"}
}
