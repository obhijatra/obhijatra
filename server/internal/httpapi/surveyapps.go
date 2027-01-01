// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net/http"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// SurveyAppOut is the access of a phone with another survey app. Times are 0 when there is none. App and Phone
// are what the app says about itself, so they may be wrong.
type SurveyAppOut struct {
	ID         string `json:"id"`
	Person     string `json:"person"`
	PersonName string `json:"person_name"`
	Name       string `json:"name"`
	Username   string `json:"username"`
	App        string `json:"app"`
	Phone      string `json:"phone"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
	ExpiresAt  int64  `json:"expires_at"`
	RevokedAt  int64  `json:"revoked_at"`
}

// SurveyAppPage is part of a project's list, newest first. Before is the cursor for the next page; empty at the
// end.
type SurveyAppPage struct {
	// On says whether the server lets such apps in at all.
	On         bool           `json:"on"`
	SurveyApps []SurveyAppOut `json:"survey_apps"`
	Before     string         `json:"before"`
}

// SurveyAppNew connects a phone for a person of the project's team. ExpiresAt is when its access ends by
// itself, 0 for never.
type SurveyAppNew struct {
	Person    string `json:"person"`
	Name      string `json:"name"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

// SurveyAppMade is shown once: nobody can see the password again. Server, Username and Password are what a
// person types into an app. Setup is the text of a QR code that holds the same for ODK Collect.
type SurveyAppMade struct {
	SurveyApp SurveyAppOut `json:"survey_app"`
	Server    string       `json:"server"`
	Username  string       `json:"username"`
	Password  string       `json:"password"`
	Setup     string       `json:"setup"`
}

const surveyAppPage = 100

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		switch {
		case errors.Is(err, openrosa.ErrOff):
			return Problem{Status: http.StatusConflict, Code: "survey_apps_off"}, true
		case errors.Is(err, openrosa.ErrPast):
			return Invalid("expires_at", "day_over"), true
		}
		return Problem{}, false
	})
}

func (a *API) surveyAppRoutes() {
	const base = "/api/v1/projects/{project}/survey-apps"
	access := openrosa.Access{Site: a.Site}

	// Whoever sees a team's devices sees these too. Nobody sees a password here.
	route(a, "GET "+base, Project(authz.TeamRead, InPath), a.listSurveyApps)
	route(a, "POST "+base, Project(authz.DevicesManage, InPath).Confirmed().NeverKept(), func(r *Req, in SurveyAppNew) (out SurveyAppMade, err error) {
		if _, err := a.person(r, in.Person, r.Project); errors.Is(err, store.ErrNotFound) {
			return out, Invalid("person", "choice")
		} else if err != nil {
			return out, err
		}
		made, password, err := access.Make(r.Ctx(), r.Scope, openrosa.Phone{Account: in.Person, Name: in.Name, ExpiresAt: in.ExpiresAt}, r.Origin)
		if err != nil {
			return out, err
		}
		var project store.Project
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) (err error) {
			project, err = t.Project(r.Project)
			return err
		})
		if err != nil {
			return out, err
		}
		out = SurveyAppMade{SurveyApp: surveyAppOut(made), Server: a.publicURL(r.Request) + openrosa.Path, Username: made.Username, Password: password}
		out.Setup, err = openrosa.Setup(out.Server, out.Username, out.Password, project.Name)
		return out, err
	})
	// A lost phone must be cut off at once, so this does not ask for the password.
	route(a, "DELETE /api/v1/survey-apps/{app}", Project(authz.DevicesManage, surveyAppProject), func(r *Req, _ None) (None, error) {
		return None{}, access.End(r.Ctx(), r.Scope, r.Path("app"), r.Origin)
	})
}

func surveyAppProject(t *store.Tx, r *http.Request) (string, error) {
	s, err := t.SurveyApp(r.PathValue("app"))
	return s.Project, err
}

// listSurveyApps lists part of a project's phones with other survey apps, also those whose access has ended. The
// query may say before.
func (a *API) listSurveyApps(r *Req, _ None) (out SurveyAppPage, err error) {
	out.On, out.SurveyApps = a.Site.Settings().Outside.SurveyApps, []SurveyAppOut{}
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		all, err := t.SurveyApps(r.Scope, r.query("before"), surveyAppPage)
		if err != nil {
			return err
		}
		for _, s := range all {
			out.SurveyApps = append(out.SurveyApps, surveyAppOut(s))
		}
		if len(all) == surveyAppPage {
			out.Before = all[surveyAppPage-1].ID
		}
		return nil
	})
	return out, err
}

func surveyAppOut(s store.SurveyApp) SurveyAppOut {
	return SurveyAppOut{ID: s.ID, Person: s.Account, PersonName: s.AccountName, Name: s.Name, Username: s.Username, App: s.App, Phone: s.Phone,
		CreatedAt: s.CreatedAt, LastUsedAt: s.LastUsedAt, ExpiresAt: s.ExpiresAt, RevokedAt: s.RevokedAt}
}
