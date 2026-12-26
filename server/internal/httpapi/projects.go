// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// ProjectOut is a project as the signed-in person sees it.
type ProjectOut struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Colour      string `json:"colour"`
	Status      string `json:"status"`
	CreatedAt   int64  `json:"created_at"`
	Forms       int64  `json:"forms"`
	Submissions int64  `json:"submissions"`
	LastAt      int64  `json:"last_at"`
	// Can lists what the person may do in this project.
	Can []authz.Cap `json:"can"`
}

// ProjectIn creates or changes a project.
type ProjectIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Colour      string `json:"colour"`
	Status      string `json:"status,omitempty"`
}

// Colours a project can have; the website knows how to draw each in every theme.
var colours = []string{"teal", "blue", "violet", "rose", "amber", "green", "slate"}

func (in *ProjectIn) check() error {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || len([]rune(in.Name)) > 120 {
		return Invalid("name", "name_invalid")
	}
	if len([]rune(in.Description)) > 2000 {
		return Invalid("description", "length")
	}
	if !slices.Contains(colours, in.Colour) {
		in.Colour = colours[0]
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "archived" {
		return Invalid("status", "choice")
	}
	return nil
}

func (a *API) projectRoutes() {
	route(a, "GET /api/v1/projects", SignedIn(), func(r *Req, _ None) (out []ProjectOut, err error) {
		out = []ProjectOut{}
		ids, all := authz.Projects(r.Who)
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ps, err := t.Projects(ids, all)
			if err == nil {
				err = t.CountProjects(ps)
			}
			for _, p := range ps {
				out = append(out, projectOut(r, p))
			}
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/projects", Site(authz.ProjectsCreate), func(r *Req, in ProjectIn) (ProjectOut, error) {
		if err := in.check(); err != nil {
			return ProjectOut{}, err
		}
		p := store.Project{ID: id.New(), Name: in.Name, Description: in.Description, Colour: in.Colour, CreatedAt: a.Site.Clock.Ms(), CreatedBy: r.Who.Account}
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			if err := t.CreateProject(p); err != nil {
				return err
			}
			if !authz.Can(r.Who, authz.ProjectManage, p.ID) {
				// Whoever starts a project runs it, even if their site role covers no projects.
				g := store.Grant{ID: id.New(), Account: r.Who.Account, Project: p.ID, Role: "project-manager", Rows: authz.AllRows, CreatedAt: p.CreatedAt, CreatedBy: r.Who.Account}
				if err := t.CreateGrant(g); err != nil {
					return err
				}
				if err := t.RightsChanged(r.Who.Account); err != nil {
					return err
				}
				var err error
				if r.Who, err = t.Principal(r.Account, p.CreatedAt); err != nil {
					return err
				}
			}
			if err := t.Changed("project", p.ID, p.ID, ""); err != nil {
				return err
			}
			return audit.Append(t, p.CreatedAt, r.Who, audit.Event{Action: "project.created", ObjectKind: "project", ObjectID: p.ID, Project: p.ID, IP: r.Origin.IP})
		})
		if err != nil {
			return ProjectOut{}, err
		}
		return a.oneProject(r, p.ID)
	})
	route(a, "GET /api/v1/projects/{project}", Project(authz.ProjectRead, InPath), func(r *Req, _ None) (ProjectOut, error) {
		return a.oneProject(r, r.Project)
	})
	route(a, "PUT /api/v1/projects/{project}", Project(authz.ProjectManage, InPath), func(r *Req, in ProjectIn) (ProjectOut, error) {
		if err := in.check(); err != nil {
			return ProjectOut{}, err
		}
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			p, err := t.Project(r.Project)
			if err != nil {
				return err
			}
			p.Name, p.Description, p.Colour, p.Status = in.Name, in.Description, in.Colour, in.Status
			if err := t.UpdateProject(p); err != nil {
				return err
			}
			if err := t.Changed("project", p.ID, p.ID, ""); err != nil {
				return err
			}
			return audit.Append(t, a.Site.Clock.Ms(), r.Who, audit.Event{Action: "project.updated", ObjectKind: "project", ObjectID: p.ID, Project: p.ID, IP: r.Origin.IP, Details: map[string]any{"status": p.Status}})
		})
		if err != nil {
			return ProjectOut{}, err
		}
		return a.oneProject(r, r.Project)
	})
}

func projectOut(r *Req, p store.Project) ProjectOut {
	return ProjectOut{p.ID, p.Name, p.Description, p.Colour, p.Status, p.CreatedAt, p.Forms, p.Submissions, p.LastAt, authz.Caps(r.Who, p.ID)}
}

func (a *API) oneProject(r *Req, project string) (out ProjectOut, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		p, err := t.Project(project)
		if err != nil {
			return err
		}
		ps := []store.Project{p}
		err = t.CountProjects(ps)
		out = projectOut(r, ps[0])
		return err
	})
	return out, err
}
