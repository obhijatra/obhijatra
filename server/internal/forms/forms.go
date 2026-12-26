// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package forms holds the rules about forms: drafts, publishing, versions, attachments, and who
// gets which form.
package forms

import (
	"encoding/json"
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Service applies the rules.
type Service struct{ Site *site.Site }

var errTodo = errors.New("not built yet")

// Settings are a form's own settings.
type Settings struct {
	AutoSend      bool `json:"auto_send"`
	KeepSentDays  int  `json:"keep_sent_days"`
	AllowEditSent bool `json:"allow_edit_sent"`
}

// Version returns a published version with its form and schema. store.ErrNotFound covers deleted forms.
func (s Service) Version(t *store.Tx, version string) (store.Form, store.FormVersion, *xform.Schema, error) {
	return store.Form{}, store.FormVersion{}, nil, errTodo
}

// MayFill reports whether who may send new records of this form: they hold submission.create in its
// project and, for a form with access "listed", are on the list. It does not look at the status.
func (s Service) MayFill(t *store.Tx, who authz.Principal, f store.Form) (bool, error) {
	return false, errTodo
}

// ForDevice returns the pull item of a form (contracts/osp-v1.md, section 4), or ok false when this
// person may not have it now. draft allows people with form.edit to test a draft version.
func (s Service) ForDevice(t *store.Tx, who authz.Principal, form string) (data json.RawMessage, ok bool, err error) {
	return nil, false, errTodo
}

// VisibleTo lists the IDs of every form that ForDevice would return for this person.
func (s Service) VisibleTo(t *store.Tx, who authz.Principal) ([]string, error) { return nil, errTodo }

// MayReadFile reports whether a stored file belongs to a form this person's device may have.
func (s Service) MayReadFile(t *store.Tx, who authz.Principal, sha string) (bool, error) {
	return false, errTodo
}
