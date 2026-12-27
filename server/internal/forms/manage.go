// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Change is what a manager can change about a form without a new version.
type Change struct {
	Name     string
	Status   string
	Access   string
	Settings Settings
}

// Update saves a form's name, status, access and settings.
func (s Service) Update(ctx context.Context, form string, c Change, by By) error {
	name := tidyName(c.Name)
	switch {
	case name == "" || utf8.RuneCountInString(name) > maxName:
		return invalid("name", "name_invalid")
	case c.Access != AccessProject && c.Access != AccessListed:
		return invalid("access", "choice")
	case !slices.Contains([]string{StatusDraft, StatusOpen, StatusClosing, StatusClosed}, c.Status):
		return invalid("status", "choice")
	case c.Settings.KeepSentDays < 0 || c.Settings.KeepSentDays > 3650:
		return invalid("settings.keep_sent_days", "range")
	}
	return s.edit(ctx, form, func(t *store.Tx, f *store.Form) error {
		if (c.Status == StatusDraft) != (f.Status == StatusDraft) {
			if f.Status == StatusDraft {
				return ErrNotPublished
			}
			return invalid("status", "choice")
		}
		if c.Access != f.Access || onPhones(c.Status) != onPhones(f.Status) {
			if err := listsMoved(t, *f); err != nil {
				return err
			}
		}
		had, err := SettingsOf(*f)
		if err != nil {
			return err
		}
		if had.AllowEditSent != c.Settings.AllowEditSent || onPhones(c.Status) != onPhones(f.Status) {
			// Devices know for each record whether it may be edited.
			if err := t.RecordsChanged(f.ID); err != nil {
				return err
			}
		}
		was := f.Status
		f.Name, f.Status, f.Access, f.Settings = name, c.Status, c.Access, []byte(store.JSON(c.Settings))
		details := map[string]any{"status": f.Status, "access": f.Access, "auto_send": c.Settings.AutoSend, "keep_sent_days": c.Settings.KeepSentDays, "allow_edit_sent": c.Settings.AllowEditSent}
		if was != f.Status {
			details["was"] = was
		}
		return s.log(t, by, *f, "form.updated", details)
	})
}

// edit changes a form and tells devices.
func (s Service) edit(ctx context.Context, form string, fn func(*store.Tx, *store.Form) error) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		f, err := hold(t, form)
		if err != nil {
			return err
		}
		if err := fn(t, &f); err != nil {
			return err
		}
		f.UpdatedAt = s.Site.Clock.Ms()
		if err := t.UpdateForm(f); err != nil {
			return err
		}
		return changed(t, f)
	})
}

// maxPeople is more than the largest organisation this server is meant for.
const maxPeople = 10_000

// SetPeople says who may fill in a form: everybody in the team, or with access "listed" only these people.
// Everyone on the list must have a role in the project or on the whole site. A form that is opened to
// everybody keeps the list that it had.
func (s Service) SetPeople(ctx context.Context, form, access string, people []string, by By) error {
	listed := access == AccessListed
	if !listed && access != AccessProject {
		return invalid("access", "choice")
	}
	details := map[string]any{"access": access}
	if listed {
		people = slices.Clone(people)
		slices.Sort(people)
		people = slices.Compact(people)
		if len(people) > maxPeople {
			return invalid("people", "too_many")
		}
		if slices.ContainsFunc(people, func(p string) bool { return !id.Valid(p) }) {
			return invalid("people", "not_in_team")
		}
		details["people"] = len(people)
	}
	return s.edit(ctx, form, func(t *store.Tx, f *store.Form) error {
		f.Access = access
		if listed {
			if err := setList(t, *f, people); err != nil {
				return err
			}
		}
		if err := listsMoved(t, *f); err != nil {
			return err
		}
		return s.log(t, by, *f, "form.people", details)
	})
}

func setList(t *store.Tx, f store.Form, people []string) error {
	n, err := t.CountTeam(f.Project, people)
	if err != nil {
		return err
	}
	if n != len(people) {
		return invalid("people", "not_in_team")
	}
	return t.SetFormPeople(f.ID, people)
}

// SetEncryption chooses who can read new records of a form: this server, or only the holders of the
// organisation's own keys.
func (s Service) SetEncryption(ctx context.Context, form string, e store.FormEncryption, by By) error {
	if err := checkEncryption(&e); err != nil {
		return err
	}
	return s.edit(ctx, form, func(t *store.Tx, f *store.Form) error {
		if f.Encryption.Mode == ModeE2EE && e.Mode != ModeE2EE {
			// People were told that the server cannot read their answers.
			used, err := t.FormHasRecords(f.ID)
			if err != nil {
				return err
			}
			if used {
				return ErrEncryptionFixed
			}
		}
		if e.Mode == ModeE2EE {
			if err := noLists(t, *f); err != nil {
				return err
			}
		}
		was := f.Encryption
		f.Encryption = e
		return s.log(t, by, *f, "form.encryption", map[string]any{"mode": e.Mode, "was": was.Mode, "keys": fingerprints(e.Recipients), "keys_were": fingerprints(was.Recipients)})
	})
}

// noLists refuses a form of which any published version makes or changes rows of shared lists. Phones may
// finish and send what they began with an earlier version for a long time, and nobody would learn of the
// changes in it.
func noLists(t *store.Tx, f store.Form) error {
	versions, err := t.FormVersions(f.ID)
	if err != nil {
		return err
	}
	for _, v := range versions {
		schema, err := publishedSchema(t, v.ID)
		switch {
		case err != nil:
			return err
		case len(schema.Entities) == 0:
		case v.ID == f.CurrentVersion:
			return ErrListsEncrypted
		default:
			return ErrListsEarlier
		}
	}
	return nil
}

// Delete removes a form from the website and from devices. Its records stay in the database, but nobody
// sees them any more. So once there are records, it takes someone who is not limited to certain rows.
func (s Service) Delete(ctx context.Context, form string, by By) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		f, err := hold(t, form)
		if err != nil {
			return err
		}
		may, err := authz.Decide(by.Who, authz.FormDelete, f.Project)
		if err != nil {
			return err
		}
		if len(may.Rows()) > 0 {
			if used, err := t.FormHasRecords(form); err != nil || used {
				return cmp.Or(err, authz.ErrDenied)
			}
		}
		if err := t.DeleteForm(form, s.Site.Clock.Ms()); err != nil {
			return err
		}
		if f.CurrentVersion != "" {
			if err := t.Removed("form", f.ID, f.Project, ""); err != nil {
				return err
			}
			// The records stay on the devices, but nobody can edit them any more.
			if err := t.RecordsChanged(f.ID); err != nil {
				return err
			}
			if err := listsMoved(t, f); err != nil {
				return err
			}
		}
		return s.log(t, by, f, "form.deleted", map[string]any{"xml_form_id": f.XMLFormID})
	})
}

// listsMoved makes devices ask again which lists they may have. People see the rows of a list because
// of the forms they may fill in, so that changes with the form although no row does.
func listsMoved(t *store.Tx, forms ...store.Form) error {
	ids := make([]string, len(forms))
	for i, f := range forms {
		ids[i] = f.ID
	}
	lists, err := t.ListsOfForms(ids)
	if err != nil || len(lists) == 0 {
		return err
	}
	return t.ProjectRightsChanged(forms[0].Project)
}

// ProjectChanged tells devices about every form of a project after it was archived or restored.
func (s Service) ProjectChanged(t *store.Tx, project string) error {
	fs, err := t.FormSummaries(project)
	if err != nil {
		return err
	}
	all := make([]store.Form, len(fs))
	for i, f := range fs {
		all[i] = f.Form
		if err := changed(t, f.Form); err != nil {
			return err
		}
	}
	return listsMoved(t, all...)
}

func checkEncryption(e *store.FormEncryption) error {
	switch e.Mode {
	case ModeSealed:
		if len(e.Recipients) > 0 {
			return invalid("recipients", "not_used")
		}
		if len(e.Holders) > 0 {
			return invalid("holders", "not_used")
		}
		return nil
	case ModeE2EE:
	default:
		return invalid("mode", "choice")
	}
	e.Recipients = slices.Clone(e.Recipients)
	for i, r := range e.Recipients {
		e.Recipients[i] = strings.TrimSpace(r)
	}
	if n := len(e.Recipients); n < 1 || n > 9 {
		return invalid("recipients", "count")
	}
	if len(e.Holders) != 0 && len(e.Holders) != len(e.Recipients) {
		return invalid("holders", "count")
	}
	e.Holders = slices.Clone(e.Holders)
	for i, h := range e.Holders {
		if e.Holders[i] = tidyName(h); e.Holders[i] == "" || utf8.RuneCountInString(e.Holders[i]) > maxName {
			return invalid("holders", "name_invalid")
		}
	}
	return checkRecipients(e.Recipients)
}

func checkRecipients(keys []string) error {
	for i, k := range keys {
		if slices.Contains(keys[:i], k) {
			return invalid("recipients", "twice")
		}
		if !crypto.ValidRecipient(k) {
			return invalid("recipients", "key_invalid")
		}
	}
	return nil
}

// fingerprints names public keys as key holders and apps show them, so that the audit log tells which
// one was exchanged.
func fingerprints(keys []string) []string {
	out := []string{}
	for _, k := range keys {
		out = append(out, crypto.Fingerprint(k))
	}
	return out
}
