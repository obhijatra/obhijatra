// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// SurveyApp is the access of one phone with another survey app: for one person, in one project
// (contracts/openrosa-v1.md, section 1).
type SurveyApp struct {
	ID       string
	Project  string
	Account  string
	Name     string
	Username string
	// Secret is what the password is checked against, encrypted.
	Secret []byte
	// App and Phone are what the app last said about itself. Anybody can write anything there.
	App        string
	Phone      string
	CreatedAt  int64
	CreatedBy  string
	ExpiresAt  int64
	LastUsedAt int64
	RevokedAt  int64
	// AccountName is filled when reading.
	AccountName string
}

// Ended reports whether the access is over: somebody ended it, or its time is up.
func (s SurveyApp) Ended(now int64) bool {
	return s.RevokedAt != 0 || s.ExpiresAt != 0 && s.ExpiresAt <= now
}

const surveyAppCols = `s.id, s.project_id, s.account_id, s.name, s.username, s.secret, s.app, s.phone, s.created_at, COALESCE(s.created_by, ''),
	s.expires_at, s.last_used_at, s.revoked_at, a.name`

func (t *Tx) surveyApps(rest string, args ...any) ([]SurveyApp, error) {
	out := []SurveyApp{}
	err := t.Rows(`SELECT `+surveyAppCols+` FROM survey_apps s JOIN accounts a ON a.id = s.account_id WHERE `+rest, args,
		func(scan func(...any) error) error {
			var s SurveyApp
			err := scan(&s.ID, &s.Project, &s.Account, &s.Name, &s.Username, &s.Secret, &s.App, &s.Phone, &s.CreatedAt, &s.CreatedBy,
				&s.ExpiresAt, &s.LastUsedAt, &s.RevokedAt, &s.AccountName)
			out = append(out, s)
			return err
		})
	return out, err
}

func (t *Tx) oneSurveyApp(where string, arg string) (SurveyApp, error) {
	all, err := t.surveyApps(where, arg)
	if err == nil && len(all) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return SurveyApp{}, err
	}
	return all[0], nil
}

// CreateSurveyApp saves a new access. A user name that is taken gives ErrConflict.
func (t *Tx) CreateSurveyApp(s SurveyApp) error {
	_, err := t.Exec(`INSERT INTO survey_apps (id, project_id, account_id, name, username, secret, created_at, created_by, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.Project, s.Account, s.Name, s.Username, s.Secret, s.CreatedAt, null(s.CreatedBy), s.ExpiresAt)
	return err
}

// SurveyApp returns an access by its ID, without looking at anyone's rights.
func (t *Tx) SurveyApp(id string) (SurveyApp, error) { return t.oneSurveyApp(`s.id = ?`, id) }

// SurveyAppByUser returns the access with a user name, also one that has ended.
func (t *Tx) SurveyAppByUser(username string) (SurveyApp, error) {
	return t.oneSurveyApp(`s.username = ?`, username)
}

// SurveyApps lists part of a project's accesses, newest first, also those that have ended. The row limits of
// the scope narrow it to the people whose devices it shows too. before is the ID of the last one of the page
// before.
func (t *Tx) SurveyApps(s authz.Scope, before string, limit int) ([]SurveyApp, error) {
	if !s.OK() || s.Project() == "" {
		return nil, authz.ErrDenied
	}
	where, args := `s.project_id = ?`, []any{s.Project()}
	if before != "" {
		where, args = where+` AND s.id < ?`, append(args, before)
	}
	if only, more := t.peopleLimit(s); only != "" {
		where, args = where+` AND `+only, append(args, more...)
	}
	return t.surveyApps(where+` ORDER BY s.id DESC LIMIT ?`, append(args, limit)...)
}

// SurveyAppUsed notes that a phone was heard from, and what its app says about itself. Something that the app
// did not say this time stays as it was.
func (t *Tx) SurveyAppUsed(id, app, phone string, at int64) error {
	return t.MustChange(`UPDATE survey_apps SET last_used_at = ?, app = CASE WHEN CAST(? AS TEXT) = '' THEN app ELSE ? END,
		phone = CASE WHEN CAST(? AS TEXT) = '' THEN phone ELSE ? END WHERE id = ?`, at, app, app, phone, phone, id)
}

// EndSurveyApp ends an access for good. It gives ErrNotFound when somebody has ended it before.
func (t *Tx) EndSurveyApp(id string, at int64) error {
	return t.MustChange(`UPDATE survey_apps SET revoked_at = ? WHERE id = ? AND revoked_at = 0`, at, id)
}

// PublishedVersion finds a published version by what a record says about itself: the form's own ID and the name
// of the version. A form that was deleted is not found.
func (t *Tx) PublishedVersion(project, xmlFormID, version string) (id string, err error) {
	err = t.Row(`SELECT v.id FROM form_versions v JOIN forms f ON f.id = v.form_id
		WHERE f.project_id = ? AND f.xml_form_id = ? AND f.deleted_at IS NULL AND v.version = ? AND v.state = 'published'`,
		[]any{project, xmlFormID, version}, &id)
	return id, err
}
