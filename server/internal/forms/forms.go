// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package forms holds the rules about forms: drafts, publishing, versions, attachments, and who
// gets which form.
package forms

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Service applies the rules.
type Service struct{ Site *site.Site }

// By is who makes a change, for the audit log. The caller has checked their rights.
type By struct {
	Who authz.Principal
	IP  string
}

// Settings are a form's own settings.
type Settings struct {
	AutoSend      bool `json:"auto_send"`
	KeepSentDays  int  `json:"keep_sent_days"`
	AllowEditSent bool `json:"allow_edit_sent"`
}

// DefaultSettings are those of a new form.
func DefaultSettings() Settings { return Settings{AutoSend: true, KeepSentDays: 30} }

// SettingsOf reads the settings of a form.
func SettingsOf(f store.Form) (Settings, error) {
	s := DefaultSettings()
	return s, json.Unmarshal(f.Settings, &s)
}

// Forms move through these states; draft means never published.
const (
	StatusDraft   = "draft"
	StatusOpen    = "open"
	StatusClosing = "closing"
	StatusClosed  = "closed"
)

// Who may fill in a form.
const (
	AccessProject = "project"
	AccessListed  = "listed"
)

// Who can read the records of a form.
const (
	ModeSealed = "sealed"
	ModeE2EE   = "e2ee"
)

// Version returns a published version with its form and schema, also when the form was deleted since
// (Form.Deleted): its records may still be on their way. Drafts give store.ErrNotFound. The schema is
// shared: do not change it. The version's own Schema and Workbook are left empty, because they can be
// large.
func (s Service) Version(t *store.Tx, version string) (store.Form, store.FormVersion, *xform.Schema, error) {
	v, err := t.FormVersion(version)
	if err == nil && v.State != "published" {
		err = store.ErrNotFound
	}
	if err != nil {
		return store.Form{}, store.FormVersion{}, nil, err
	}
	f, err := t.AnyForm(v.Form)
	if err != nil {
		return store.Form{}, store.FormVersion{}, nil, err
	}
	schema, err := publishedSchema(t, version)
	return f, v, schema, err
}

// publishedSchema returns the schema of a published version, which never changes.
func publishedSchema(t *store.Tx, version string) (*xform.Schema, error) {
	if s := schemas.get(version); s != nil {
		return s, nil
	}
	s, size, err := readSchema(t, version)
	if err == nil {
		schemas.put(version, s, size)
	}
	return s, err
}

func readSchema(t *store.Tx, version string) (*xform.Schema, int, error) {
	b, err := t.FormSchema(version)
	if err != nil {
		return nil, 0, err
	}
	s := new(xform.Schema)
	if err := json.Unmarshal(b, s); err != nil {
		return nil, 0, fmt.Errorf("form version %s: %w", version, err)
	}
	return s, len(b), nil
}

// MayFill reports whether who may send new records of this form: they hold submission.create in its
// project and, for a form with access "listed", are on the list. It does not look at the status.
//
// The list is about people. Whoever answers through a public link was let in by the link, which
// belongs to one form.
func (s Service) MayFill(t *store.Tx, who authz.Principal, f store.Form) (bool, error) {
	if !authz.Can(who, authz.SubmissionCreate, f.Project) {
		return false, nil
	}
	if f.Access != AccessListed || who.Kind == "link" || who.Kind == "system" {
		return true, nil
	}
	return t.OnFormList(f.ID, who.Account)
}

func onPhones(status string) bool { return status == StatusOpen || status == StatusClosing }

// onDevices reports whether this person's devices should hold the form now.
func (s Service) onDevices(t *store.Tx, who authz.Principal, f store.Form) (bool, error) {
	if f.CurrentVersion == "" || !onPhones(f.Status) {
		return false, nil
	}
	if active, err := t.ProjectActive(f.Project); err != nil || !active {
		return false, err
	}
	return s.MayFill(t, who, f)
}

// deviceForm is the pull item "form" (contracts/osp-v1.md, section 4).
type deviceForm struct {
	Project     string               `json:"project"`
	XMLFormID   string               `json:"xml_form_id"`
	Name        string               `json:"name"`
	Titles      map[string]string    `json:"titles"`
	VersionID   string               `json:"version_id"`
	Version     string               `json:"version"`
	State       string               `json:"state"`
	XForm       deviceFile           `json:"xform"`
	Attachments []deviceFile         `json:"attachments"`
	Encryption  store.FormEncryption `json:"encryption"`
	Settings    Settings             `json:"settings"`
}

type deviceFile struct {
	Name string `json:"name,omitempty"`
	SHA  string `json:"sha256,omitempty"`
	Size int64  `json:"size,omitempty"`
	Type string `json:"type,omitempty"`
	List string `json:"list,omitempty"`
}

// ForDevice returns the pull item of a form (contracts/osp-v1.md, section 4), or ok false when this
// person may not have it now.
func (s Service) ForDevice(t *store.Tx, who authz.Principal, form string) (data json.RawMessage, ok bool, err error) {
	f, err := t.Form(form)
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if ok, err := s.onDevices(t, who, f); err != nil || !ok {
		return nil, false, err
	}
	v, err := t.FormVersion(f.CurrentVersion)
	if err != nil {
		return nil, false, err
	}
	schema, err := publishedSchema(t, v.ID)
	if err != nil {
		return nil, false, err
	}
	files, err := t.FormFiles(v.ID)
	if err != nil {
		return nil, false, err
	}
	settings, err := SettingsOf(f)
	if err != nil {
		return nil, false, err
	}
	out := deviceForm{
		Project: f.Project, XMLFormID: f.XMLFormID, Name: f.Name, Titles: map[string]string{schema.DefaultLanguage: v.Title},
		VersionID: v.ID, Version: v.Version, State: f.Status, XForm: deviceFile{SHA: v.XFormSHA, Size: v.XFormSize},
		Attachments: []deviceFile{}, Encryption: s.Encryption(f), Settings: settings,
	}
	for _, a := range files {
		if a.List != "" {
			out.Attachments = append(out.Attachments, deviceFile{Name: a.Name, List: a.List})
		} else {
			out.Attachments = append(out.Attachments, deviceFile{Name: a.Name, SHA: a.SHA, Size: a.Size, Type: a.Type})
		}
	}
	data, err = json.Marshal(out)
	return data, err == nil, err
}

// Encryption says how records of a form are sealed now. Only an end-to-end encrypted form names keys:
// for any other a device takes those of the newest description of the server it holds, so that a form
// that arrives before or after new keys never stands in the way.
func (s Service) Encryption(f store.Form) store.FormEncryption {
	if f.Encryption.Mode == ModeE2EE {
		return store.FormEncryption{Mode: ModeE2EE, Recipients: f.Encryption.Recipients}
	}
	return store.FormEncryption{Mode: ModeSealed}
}

// VisibleTo lists the IDs of every form that ForDevice would return for this person.
func (s Service) VisibleTo(t *store.Tx, who authz.Principal) ([]string, error) {
	projects, all := authz.Projects(who)
	forms, err := t.OpenForms(who.Account, projects, all)
	out := []string{}
	for _, f := range forms {
		if authz.Can(who, authz.SubmissionCreate, f.Project) {
			out = append(out, f.ID)
		}
	}
	return out, err
}

// MayReadFile reports whether a stored file belongs to a form this person's device may have.
func (s Service) MayReadFile(t *store.Tx, who authz.Principal, sha string) (bool, error) {
	forms, err := t.FormsWithFile(sha)
	if err != nil {
		return false, err
	}
	for _, f := range forms {
		if ok, err := s.onDevices(t, who, f); ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

// changed tells devices about a form they may have.
func changed(t *store.Tx, f store.Form) error {
	if f.CurrentVersion == "" {
		return nil
	}
	return t.Changed("form", f.ID, f.Project, "")
}
