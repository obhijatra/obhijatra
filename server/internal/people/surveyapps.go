// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// CleanName puts a name that people choose into the form in which it is kept, or returns ErrName.
func CleanName(n string) (string, error) { return cleanName(n) }

// MayConnectApp reports whether who may connect a phone with another survey app that sends records of one
// project in the name of a person, until a time (0 is never). It asks the same as a device code does. But such
// a phone reaches one project only, and has only the rights that filling in forms needs, so what else the
// person may do does not count.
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
	if who.Account == a.ID {
		return nil
	}
	phone := authz.Principal{}.OnSurveyApp("", project)
	var there []authz.Grant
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
	return covers(who, there, a.Properties)
}
