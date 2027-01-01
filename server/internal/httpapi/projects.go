// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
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
	// Submissions counts the records of all its forms and LastAt says when the last one came, without what was
	// deleted or put aside. They are null for someone who may not see totals, or only those of some rows.
	Submissions *int64 `json:"submissions"`
	LastAt      *int64 `json:"last_at"`
	// Can lists what the person may do in this project.
	Can      []authz.Cap `json:"can"`
	Revision string      `json:"revision"`
}

// ProjectNew creates a project.
type ProjectNew struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Colour      string `json:"colour"`
}

// ProjectIn changes a project that still is as the page saw it.
type ProjectIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Colour      string `json:"colour"`
	Status      string `json:"status"`
	Revision    string `json:"revision"`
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
	if in.Status != "active" && in.Status != "archived" {
		return Invalid("status", "choice")
	}
	return nil
}

func (a *API) projectRoutes() {
	route(a, "GET /api/v1/projects", SignedIn().ForPrograms(Doc{Area: "projects", ID: "listProjects",
		About: "The projects that the key may see."}), func(r *Req, _ None) (out []ProjectOut, err error) {
		out = []ProjectOut{}
		ids, all := authz.Projects(r.Who)
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ps, err := t.Projects(ids, all)
			if err == nil {
				err = t.CountProjects(ps)
			}
			for _, p := range ps {
				if r.byKey() && !people.KeyCounts(r.Who, p.ID) {
					continue
				}
				out = append(out, projectOut(r, p))
			}
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/projects", Site(authz.ProjectsCreate), func(r *Req, n ProjectNew) (ProjectOut, error) {
		in := ProjectIn{Name: n.Name, Description: n.Description, Colour: n.Colour, Status: "active"}
		if err := in.check(); err != nil {
			return ProjectOut{}, err
		}
		p := store.Project{ID: id.New(), Name: in.Name, Description: in.Description, Colour: in.Colour, CreatedAt: a.Site.Clock.Ms(), CreatedBy: r.Who.Account}
		var who authz.Principal
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			who = r.Who
			if err := t.CreateProject(p); err != nil {
				return err
			}
			if !authz.Can(r.Who, authz.ProjectManage, p.ID) {
				if err := a.People.Starts(t, r.Who, p.ID, r.Origin); err != nil {
					return err
				}
				var err error
				if who, err = t.Principal(r.Account, p.CreatedAt); err != nil {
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
		r.Who = who
		return a.oneProject(r, p.ID)
	})
	route(a, "GET /api/v1/projects/{project}", Project(authz.ProjectRead, InPath).ForPrograms(Doc{Area: "projects", ID: "getProject",
		About: "One project."}), func(r *Req, _ None) (ProjectOut, error) {
		return a.oneProject(r, r.Project)
	})
	route(a, "PUT /api/v1/projects/{project}", Project(authz.ProjectManage, InPath), func(r *Req, in ProjectIn) (ProjectOut, error) {
		if err := in.check(); err != nil {
			return ProjectOut{}, err
		}
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			p, err := t.Project(r.Project)
			return projectRevision(p), err
		})
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			p, err := t.Project(r.Project)
			if err != nil {
				return err
			}
			was := p.Status
			p.Name, p.Description, p.Colour, p.Status = in.Name, in.Description, in.Colour, in.Status
			if err := t.UpdateProject(p); err != nil {
				return err
			}
			if err := t.Changed("project", p.ID, p.ID, ""); err != nil {
				return err
			}
			if p.Status != was {
				if err := (forms.Service{Site: a.Site}).ProjectChanged(t, p.ID); err != nil {
					return err
				}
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
	out := ProjectOut{p.ID, p.Name, p.Description, p.Colour, p.Status, p.CreatedAt, p.Forms, nil, nil, authz.Caps(r.Who, p.ID), projectRevision(p)}
	if allTotals(r.Who, p.ID) {
		out.Submissions, out.LastAt = &p.Submissions, &p.LastAt
	}
	return out
}

// allTotals reports whether someone may know how many records a project has, without a limit to
// certain rows.
func allTotals(who authz.Principal, project string) bool {
	s, err := authz.Decide(who, authz.SubmissionSummary, project)
	return err == nil && len(s.Rows()) == 0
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
