// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"errors"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// CleanName puts a name that people choose into the form in which it is kept, or returns ErrName.
func CleanName(n string) (string, error) { return cleanName(n) }

// MayConnectApp reports whether who may connect a phone with another survey app that sends records of one
// project in the name of a person, until a time (0 is never). It asks the same as a device code does. But such
// a phone reaches one project only, and has only the rights that filling in forms needs, so what else the
// person may do does not count. For somebody who may not fill in forms it would show none, and not say why.
func (s Service) MayConnectApp(t *store.Tx, who authz.Principal, account, project string, until int64) error {
	a, gs, err := s.rights(t, account)
	if err != nil {
		return err
	}
	if a.Status != "active" {
		return ErrDisabled
	}
	if s.NeedsSecondStep(a, gs) && !onlyCollects(gs) {
		return ErrSecondStep
	}
	if !authz.Can(who, authz.DevicesManage, project) {
		return authz.ErrDenied
	}
	there := onSurveyApp(gs, project, until)
	if who.Account != a.ID {
		err = covers(who, there, a.Properties)
	}
	if err == nil && !slices.ContainsFunc(there, func(g authz.Grant) bool { return slices.Contains(g.Caps, authz.SubmissionCreate) }) {
		return ErrNotCollecting
	}
	if errors.Is(err, authz.ErrDenied) && covers(who, onSurveyApp(gs, project, s.Site.Clock.Ms()+1), a.Properties) == nil {
		return authz.ErrOutlasts
	}
	return err
}

// onSurveyApp returns what is left of somebody's roles on such a phone.
func onSurveyApp(gs []authz.Grant, project string, until int64) (there []authz.Grant) {
	phone := authz.Principal{}.OnSurveyApp("", project)
	for _, g := range gs {
		if g.Project != "" && g.Project != project {
			continue
		}
		g.Project = project
		g.Caps = slices.DeleteFunc(slices.Clone(g.Caps), func(c authz.Cap) bool { return !slices.Contains(phone.Only, c) })
		if until != 0 && (g.ExpiresAt == 0 || g.ExpiresAt > until) {
			g.ExpiresAt = until
		}
		there = append(there, g)
	}
	return there
}
