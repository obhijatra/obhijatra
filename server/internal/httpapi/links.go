// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net/http"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/links"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// PublicLinkOut is a link by which people without an account fill in a form (contracts/public-v1.md).
type PublicLinkOut struct {
	ID       string             `json:"id"`
	Project  string             `json:"project"`
	Form     string             `json:"form"`
	Name     string             `json:"name"`
	Settings links.LinkSettings `json:"settings"`
	Status   string             `json:"status"`
	// Blocked says why an active link takes nothing: "form", "project" or "lists". Otherwise it is empty.
	Blocked string `json:"blocked"`
	// URL is what to hand out. It is empty for links for single persons, who have one each.
	URL           string `json:"url"`
	Records       int64  `json:"records"`
	LastRecordAt  int64  `json:"last_record_at"`
	People        int64  `json:"people"`
	Answered      int64  `json:"answered"`
	CreatedAt     int64  `json:"created_at"`
	CreatedByName string `json:"created_by_name"`
	RevokedAt     int64  `json:"revoked_at"`
	Revision      string `json:"revision"`
}

// PublicLinkNew makes a link.
type PublicLinkNew struct {
	Name     string             `json:"name"`
	Settings links.LinkSettings `json:"settings"`
}

// PublicLinkIn changes a link that still is as the page saw it.
type PublicLinkIn struct {
	Name     string             `json:"name"`
	Settings links.LinkSettings `json:"settings"`
	Revision string             `json:"revision"`
}

// PublicLinkStatusIn pauses a link (paused), lets it go on (active) or ends it for good (revoked).
type PublicLinkStatusIn struct {
	Status string `json:"status"`
}

// PublicLinkPerson is one of the persons who have a link of their own. Row and Label are what the shared list
// calls them; both are empty if their row is gone.
type PublicLinkPerson struct {
	ID         string `json:"id"`
	Row        string `json:"row"`
	Label      string `json:"label"`
	URL        string `json:"url"`
	Submission string `json:"submission"`
	AnsweredAt int64  `json:"answered_at"`
}

// PublicLinkPeople is a page of them. Next is given as "after" to get the page that follows; it is empty on the
// last page.
type PublicLinkPeople struct {
	People []PublicLinkPerson `json:"people"`
	Next   string             `json:"next"`
}

// PublicLinkPeopleMade says how many links were made. If there are more to come, the page asks again.
type PublicLinkPeopleMade struct {
	Made int  `json:"made"`
	More bool `json:"more"`
}

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		var f links.FieldError
		if errors.As(err, &f) {
			return Invalid(f.Field, f.Reason), true
		}
		for _, e := range []error{links.ErrRevoked, links.ErrTooMany, links.ErrAnswered, links.ErrNoPeople} {
			if errors.Is(err, e) {
				return Problem{Status: http.StatusConflict, Code: e.Error()}, true
			}
		}
		return Problem{}, false
	})
}

// ofLink finds the project of the {link} in the address.
func ofLink(t *store.Tx, r *http.Request) (string, error) {
	link := r.PathValue("link")
	if !id.Valid(link) {
		return "", store.ErrNotFound
	}
	l, err := t.PublicLink(link)
	return l.Project, err
}

func linkRevision(name string, s links.LinkSettings) string { return revisionOf(name, s) }

func (a *API) publicLinkOut(r *Req, l links.Link) (PublicLinkOut, error) {
	url, err := a.Links.Address(a.publicURL(r.Request), l.PublicLink)
	return PublicLinkOut{ID: l.ID, Project: l.Project, Form: l.Form, Name: l.Name, Settings: l.Settings, Status: l.Status, Blocked: l.Blocked, URL: url,
		Records: l.Records, LastRecordAt: l.LastRecordAt, People: l.People, Answered: l.Answered, CreatedAt: l.CreatedAt, CreatedByName: l.CreatedByName,
		RevokedAt: l.RevokedAt, Revision: linkRevision(l.Name, l.Settings)}, err
}

func (a *API) onePublicLink(r *Req, link string) (out PublicLinkOut, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		l, err := a.Links.Read(t, r.Scope, link)
		if err != nil {
			return err
		}
		out, err = a.publicLinkOut(r, l)
		return err
	})
	return out, err
}

func (a *API) linkRoutes() {
	may := Project(authz.LinksManage, ofLink)
	route(a, "GET /api/v1/forms/{form}/links", Project(authz.LinksManage, ofForm), func(r *Req, _ None) (out []PublicLinkOut, err error) {
		out = []PublicLinkOut{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ls, err := a.Links.OfForm(t, r.Scope, r.Path("form"))
			if err != nil {
				return err
			}
			for _, l := range ls {
				one, err := a.publicLinkOut(r, l)
				if err != nil {
					return err
				}
				out = append(out, one)
			}
			return nil
		})
		return out, err
	})
	route(a, "POST /api/v1/forms/{form}/links", Project(authz.LinksManage, ofForm), func(r *Req, in PublicLinkNew) (PublicLinkOut, error) {
		link, err := a.Links.Create(r.Ctx(), r.Scope, r.Path("form"), in.Name, in.Settings, r.Origin.IP)
		if err != nil {
			return PublicLinkOut{}, err
		}
		return a.onePublicLink(r, link)
	})
	route(a, "GET /api/v1/links/{link}", may, func(r *Req, _ None) (PublicLinkOut, error) {
		return a.onePublicLink(r, r.Path("link"))
	})
	route(a, "PUT /api/v1/links/{link}", may, func(r *Req, in PublicLinkIn) (PublicLinkOut, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			l, err := a.Links.Read(t, r.Scope, r.Path("link"))
			return linkRevision(l.Name, l.Settings), err
		})
		if err := a.Links.Change(r.Ctx(), r.Scope, r.Path("link"), in.Name, in.Settings, r.Origin.IP); err != nil {
			return PublicLinkOut{}, err
		}
		return a.onePublicLink(r, r.Path("link"))
	})
	route(a, "POST /api/v1/links/{link}/status", may, func(r *Req, in PublicLinkStatusIn) (PublicLinkOut, error) {
		if err := a.Links.SetStatus(r.Ctx(), r.Scope, r.Path("link"), in.Status, r.Origin.IP); err != nil {
			return PublicLinkOut{}, err
		}
		return a.onePublicLink(r, r.Path("link"))
	})

	const people = "/api/v1/links/{link}/people"
	// state (answered or waiting), after.
	route(a, "GET "+people, may, func(r *Req, _ None) (out PublicLinkPeople, err error) {
		const page = 100
		out.People = []PublicLinkPerson{}
		q := r.URL.Query()
		if state := q.Get("state"); state != "" && state != "answered" && state != "waiting" {
			return out, Invalid("state", "choice")
		}
		if after := q.Get("after"); after != "" && !id.Valid(after) {
			return out, Invalid("after", "cursor")
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ps, err := a.Links.People(t, r.Scope, a.publicURL(r.Request), r.Path("link"), q.Get("state"), q.Get("after"), page)
			for _, p := range ps {
				out.People = append(out.People, PublicLinkPerson{p.ID, p.Entity.ID, p.Entity.Label, p.Address, p.Submission, p.AnsweredAt})
			}
			if len(ps) == page {
				out.Next = ps[page-1].ID
			}
			return err
		})
		return out, err
	})
	route(a, "POST "+people, may, func(r *Req, _ None) (PublicLinkPeopleMade, error) {
		made, more, err := a.Links.AddPeople(r.Ctx(), r.Scope, r.Path("link"), r.Origin.IP)
		return PublicLinkPeopleMade{made, more}, err
	})
	raw(a, "GET "+people+"/file", may, func(r *Req) error {
		l, err := a.onePublicLink(r, r.Path("link"))
		if err != nil {
			return err
		}
		if l.Settings.Mode != links.ModePerson {
			return links.ErrNoPeople
		}
		attachment(r.W, l.Name+".csv", "text/csv; charset=utf-8")
		return a.Links.WritePeople(r.Ctx(), r.Scope, a.publicURL(r.Request), l.ID, r.Origin.IP, r.W)
	})
	route(a, "POST "+people+"/{person}/again", may, func(r *Req, _ None) (None, error) {
		return None{}, a.Links.AnswerAgain(r.Ctx(), r.Scope, r.Path("link"), r.Path("person"), r.Origin.IP)
	})
	route(a, "POST "+people+"/{person}/renew", may, func(r *Req, _ None) (None, error) {
		return None{}, a.Links.Renew(r.Ctx(), r.Scope, r.Path("link"), r.Path("person"), r.Origin.IP)
	})
}
