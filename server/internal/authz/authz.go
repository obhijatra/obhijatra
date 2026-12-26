// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package authz

import (
	"errors"
	"slices"
)

// ErrDenied means the person may not do this.
var ErrDenied = errors.New("not allowed")

// Rows limits a role to some of a project's records.
type Rows struct {
	// Kind is "all", "own" (records the person made) or "match" (Field equals the person's Property).
	Kind     string `json:"kind"`
	Field    string `json:"field,omitempty"`
	Property string `json:"property,omitempty"`
}

// AllRows is no limit.
var AllRows = Rows{Kind: "all"}

// Valid reports whether the limit makes sense.
func (r Rows) Valid() bool {
	switch r.Kind {
	case "all", "own":
		return r.Field == "" && r.Property == ""
	case "match":
		return r.Field != "" && r.Property != ""
	}
	return false
}

// Grant is a role given to a person. Project is empty for the whole site.
type Grant struct {
	Project string
	Role    string
	Caps    []Cap
	Rows    Rows
}

// Principal is whoever is asking.
type Principal struct {
	// Kind is "account", "device", "apikey", "link" or "system".
	Kind       string
	Account    string
	Device     string
	Name       string
	Properties map[string]string
	Grants     []Grant
	// Only narrows everything to these capabilities (API keys, public links). Nil means no narrowing.
	Only []Cap
	// OnlyProject narrows an API key to one project.
	OnlyProject string
}

// System is the server acting for itself, for example a scheduled job.
var System = Principal{Kind: "system", Name: "Obhijatra", Grants: []Grant{{Caps: Every(), Rows: AllRows}}}

// Scope is the outcome of a permission check that said yes. Functions that read or change protected
// rows take one, so they cannot be called without a check. The zero Scope matches nothing.
type Scope struct {
	ok      bool
	cap     Cap
	project string
	who     Principal
	rows    []Rows
}

// Cap returns the capability that was checked.
func (s Scope) Cap() Cap { return s.cap }

// Project returns the project the scope is for; empty means the whole site.
func (s Scope) Project() string { return s.project }

// Who returns the principal that was checked.
func (s Scope) Who() Principal { return s.who }

// OK reports whether the check said yes.
func (s Scope) OK() bool { return s.ok }

// Rows returns the row limits; a record is visible if any one of them allows it. An empty result
// with OK true means every row.
func (s Scope) Rows() []Rows { return s.rows }

// Decide checks one capability in one project (or for the site, with project ""). A site-wide grant
// covers every project; a project grant never covers the site.
func Decide(p Principal, c Cap, project string) (Scope, error) {
	info, known := byID[c]
	if !known || info.Scope == "project" && project == "" {
		return Scope{}, ErrDenied
	}
	if p.Only != nil && !slices.Contains(p.Only, c) {
		return Scope{}, ErrDenied
	}
	if p.OnlyProject != "" && p.OnlyProject != project {
		return Scope{}, ErrDenied
	}
	s := Scope{cap: c, project: project, who: p}
	for _, g := range p.Grants {
		if g.Project != "" && g.Project != project || info.Scope == "site" && g.Project != "" {
			continue
		}
		if !slices.Contains(g.Caps, c) {
			continue
		}
		s.ok = true
		switch {
		case g.Rows.Kind == "all":
			s.rows = nil
			return s, nil
		case g.Rows.Valid():
			s.rows = append(s.rows, g.Rows)
		default:
			// A limit this program does not understand allows nothing.
			s.rows = append(s.rows, Rows{Kind: "none"})
		}
	}
	if !s.ok {
		return Scope{}, ErrDenied
	}
	return s, nil
}

// Can is Decide for callers that need only yes or no.
func Can(p Principal, c Cap, project string) bool {
	_, err := Decide(p, c, project)
	return err == nil
}

// Caps lists what p may do in a project, or on the site with project "".
func Caps(p Principal, project string) []Cap {
	out := []Cap{}
	for _, c := range Catalogue {
		if (c.Scope == "site") == (project == "") && Can(p, c.ID, project) {
			out = append(out, c.ID)
		}
	}
	return out
}

// Projects lists the projects p has any grant in. all is true when a site-wide grant with project
// capabilities covers every project.
func Projects(p Principal) (ids []string, all bool) {
	for _, g := range p.Grants {
		switch {
		case p.OnlyProject != "" && g.Project != "" && g.Project != p.OnlyProject:
		case g.Project == "" && slices.Contains(g.Caps, ProjectRead):
			all = true
		case g.Project != "" && slices.Contains(g.Caps, ProjectRead) && !slices.Contains(ids, g.Project):
			ids = append(ids, g.Project)
		}
	}
	if p.OnlyProject != "" && all {
		return []string{p.OnlyProject}, false
	}
	return ids, all
}

// MayGrant checks that p may give a role with these capabilities and row limit: nobody can give away
// more than they have, in a project or on the site.
func MayGrant(p Principal, project string, caps []Cap, rows Rows) error {
	manage := TeamManage
	if project == "" {
		manage = PeopleManage
	}
	if _, err := Decide(p, manage, project); err != nil {
		return err
	}
	for _, c := range caps {
		// A site role can carry project capabilities; the giver must hold them site-wide too.
		if project == "" && byID[c].Scope == "project" {
			if !siteWide(p, c) {
				return ErrDenied
			}
			continue
		}
		s, err := Decide(p, c, project)
		if err != nil {
			return ErrDenied
		}
		if len(s.rows) > 0 && !slices.Contains(s.rows, rows) {
			return ErrDenied
		}
	}
	return nil
}

// Covers checks that p already holds everything a role gives, so that acting as its holder (with a
// new password link or a device of theirs) would show p nothing new. Sending records as someone is
// left out: that is the point of setting up a device for them, and it is in the audit log.
func Covers(p Principal, project string, caps []Cap, rows Rows) error {
	for _, c := range caps {
		if c == ProjectRead || c == SubmissionCreate {
			continue
		}
		if project == "" {
			if !siteWide(p, c) {
				return ErrDenied
			}
			continue
		}
		s, err := Decide(p, c, project)
		// "Their own records" means the other person's, which only an unlimited role covers.
		if err != nil || len(s.rows) > 0 && (rows.Kind != "match" || !slices.Contains(s.rows, rows)) {
			return ErrDenied
		}
	}
	return nil
}

func siteWide(p Principal, c Cap) bool {
	if p.Only != nil || p.OnlyProject != "" {
		return false
	}
	for _, g := range p.Grants {
		if g.Project == "" && g.Rows.Kind == "all" && slices.Contains(g.Caps, c) {
			return true
		}
	}
	return false
}
