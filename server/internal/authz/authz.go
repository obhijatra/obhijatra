// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package authz

import (
	"errors"
	"maps"
	"slices"

	"golang.org/x/text/unicode/norm"
)

// ErrDenied means the person may not do this.
var ErrDenied = errors.New("not allowed")

// ErrOutlasts means the person would give a right away for longer than they have it themselves.
var ErrOutlasts = errors.New("the role would last longer than the giver's own")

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
	// ExpiresAt is when the role ends, in milliseconds since 1970; 0 means never.
	ExpiresAt int64
}

// Principal is whoever is asking.
type Principal struct {
	// Kind is "account", "device", "apikey", "survey_app", "link" or "system".
	Kind    string
	Account string
	Device  string
	// Via is the ID of the API key, the phone with another survey app or the public link through which
	// somebody asks.
	Via        string
	Name       string
	Properties map[string]string
	Grants     []Grant
	// Only narrows everything to these capabilities (API keys, other survey apps, public links). Nil means no
	// narrowing.
	Only []Cap
	// OnlyProject narrows it to one project.
	OnlyProject string
}

// OnSurveyApp returns the person p as they count on a phone with another survey app: with the present rights
// that filling in forms of one project needs, and no others. app is the ID of that phone's access. The rows
// that a role limits lists to stay as they are.
func (p Principal) OnSurveyApp(app, project string) Principal {
	p.Kind, p.Via, p.OnlyProject = "survey_app", app, project
	p.Only = []Cap{ProjectRead, SubmissionCreate, ListRead}
	return p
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

// MayGrant checks that p may give g to someone with these properties. Nobody can give away more than
// they have: not in another place, not for other records, and not a sensitive capability for longer
// than they hold it.
func MayGrant(p Principal, g Grant, properties map[string]string) error {
	manage := TeamManage
	if g.Project == "" {
		manage = PeopleManage
	}
	if _, err := Decide(p, manage, g.Project); err != nil {
		return err
	}
	same := func(r Rows) bool { return r.Kind == "own" || sameRecords(p, r, properties) }
	for _, c := range g.Caps {
		if !holds(p, c, g, same) {
			return ErrDenied
		}
	}
	lasting := Lasting(p, g.ExpiresAt)
	for _, c := range g.Caps {
		if Sensitive(c) && !holds(lasting, c, g, same) {
			return ErrOutlasts
		}
	}
	return nil
}

// Covers checks that p already holds everything g gives someone with these properties, for as long as g
// lasts, so that acting as them (with a new password link or a device of theirs) would show p nothing
// new, now or later. Two rights are left out on purpose where p can see the project, also when p's own
// role ends first: that the project exists, and sending records as someone, which is in the audit log.
// It looks at roles only. What a phone shows beyond them is added in package people.
func Covers(p Principal, g Grant, properties map[string]string) error {
	// "Their own records" means the other person's, which only an unlimited role covers.
	same := func(r Rows) bool { return sameRecords(p, r, properties) }
	lasting := Lasting(p, g.ExpiresAt)
	sees := Can(p, ProjectRead, g.Project)
	if g.Project == "" {
		sees = siteWide(p, ProjectRead)
	}
	for _, c := range g.Caps {
		if sees && (c == ProjectRead || c == SubmissionCreate) {
			continue
		}
		if !holds(lasting, c, g, same) {
			return ErrDenied
		}
	}
	return nil
}

// Whole reports whether p may do everything on the whole server, and for good, as an owner does. Who may not must not
// decide where links for a password lead or who carries them: whoever gets such a link is the person it is for.
func Whole(p Principal) bool {
	return HoldsEverything(Lasting(p, 0))
}

// holds reports whether p has c wherever g applies, for all of its records or under the same limit.
// same says whether that limit means the same records for both people.
func holds(p Principal, c Cap, g Grant, same func(Rows) bool) bool {
	// A site role can carry project capabilities; p must hold them site-wide too.
	if g.Project == "" && byID[c].Scope == "project" {
		return siteWide(p, c)
	}
	s, err := Decide(p, c, g.Project)
	return err == nil && (len(s.rows) == 0 || slices.Contains(s.rows, g.Rows) && same(g.Rows))
}

// sameRecords reports whether r shows p and someone with these properties the same records. An empty
// property matches nothing, so it is never the same as anything. The database compares composed text as well.
func sameRecords(p Principal, r Rows, properties map[string]string) bool {
	v := norm.NFC.String(p.Properties[r.Property])
	return r.Kind == "match" && v != "" && v == norm.NFC.String(properties[r.Property])
}

// Lasting returns p with only the roles that end no earlier than until (0 is never).
func Lasting(p Principal, until int64) Principal {
	all := p.Grants
	p.Grants = nil
	for _, g := range all {
		if g.ExpiresAt == 0 || until != 0 && g.ExpiresAt >= until {
			p.Grants = append(p.Grants, g)
		}
	}
	return p
}

// Until returns when p loses c on the whole site: 0 for never, or for a capability p does not hold.
func Until(p Principal, c Cap) int64 {
	var last int64
	for _, g := range p.Grants {
		if g.Project != "" || !slices.Contains(g.Caps, c) {
			continue
		}
		if g.ExpiresAt == 0 {
			return 0
		}
		last = max(last, g.ExpiresAt)
	}
	return last
}

// HoldsSensitive reports whether p has any sensitive capability, in any project or on the site.
func HoldsSensitive(p Principal) bool {
	return slices.ContainsFunc(p.Grants, func(g Grant) bool { return slices.ContainsFunc(g.Caps, Sensitive) })
}

// OnlyCollects reports whether these capabilities allow no more than filling in and sending forms.
func OnlyCollects(caps []Cap) bool {
	for _, c := range caps {
		if c != ProjectRead && c != SubmissionCreate {
			return false
		}
	}
	return true
}

// SameRights reports whether two looks at who is asking, at different moments, found the same person with
// the same rights. With a project, only the roles that count there matter: in it, and on the whole site.
func SameRights(a, b Principal, project string) bool {
	here := func(p Principal) []Grant {
		return slices.DeleteFunc(slices.Clone(p.Grants), func(g Grant) bool { return project != "" && g.Project != "" && g.Project != project })
	}
	return a.Kind == b.Kind && a.Account == b.Account && a.Device == b.Device && a.Via == b.Via && a.OnlyProject == b.OnlyProject &&
		(a.Only == nil) == (b.Only == nil) && slices.Equal(a.Only, b.Only) && maps.Equal(a.Properties, b.Properties) &&
		slices.EqualFunc(here(a), here(b), func(x, y Grant) bool {
			return x.Project == y.Project && x.Role == y.Role && x.Rows == y.Rows && x.ExpiresAt == y.ExpiresAt && slices.Equal(x.Caps, y.Caps)
		})
}

// HoldsEverything reports whether p may do everything there is, on the whole site.
func HoldsEverything(p Principal) bool {
	return !slices.ContainsFunc(Every(), func(c Cap) bool { return !siteWide(p, c) })
}

// Everywhere reports whether p has c in every project there is and will be, for all records.
func Everywhere(p Principal, c Cap) bool { return siteWide(p, c) }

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

// SeesNames reports whether p may know what the people of a project are called. Whoever reads a record is told
// who sent it. A program is not: it gets their names only if its key says that it may see the team.
func SeesNames(p Principal, project string) bool {
	return p.Kind != "apikey" || Can(p, TeamRead, project)
}

// WithNeeds adds to caps those that they are useless without, and puts them in the order of the catalogue.
func WithNeeds(caps []Cap) []Cap {
	have := map[Cap]bool{}
	var add func(Cap)
	add = func(c Cap) {
		if have[c] {
			return
		}
		have[c] = true
		for _, n := range byID[c].Needs {
			add(n)
		}
	}
	for _, c := range caps {
		add(c)
	}
	var out []Cap
	for _, i := range Catalogue {
		if have[i.ID] {
			out = append(out, i.ID)
			delete(have, i.ID)
		}
	}
	for c := range have {
		out = append(out, c) // unknown; the caller refuses it
	}
	return out
}
