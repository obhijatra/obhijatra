// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

const (
	maxWorkbook = 32 << 20
	maxFiles    = 1000
	maxNotes    = 2000
	maxName     = 200
)

// Draft is what a designer's browser sends: the names of files it has uploaded, and a few facts.
type Draft struct {
	// Base is when the draft it was made from was last saved; 0 when there was none. It keeps two
	// people from overwriting each other's work.
	Base int64
	// From is the version in use with which a first draft begins. Somebody can publish another one in the
	// same moment. Empty when it does not matter.
	From string
	// XForm, Source and Workbook are the hashes of uploaded files. Source may be empty. So may
	// Workbook: while the XForm stays the same, the form keeps the workbook it was made from.
	XForm      string
	Source     string
	SourceName string
	Workbook   string
	// Unfinished says that Workbook is newer than XForm, because the converter found mistakes in it. Such a
	// draft keeps the last form without mistakes, and is not published.
	Unfinished bool
	Converter  Converter
	Files      []File
	Notes      string
}

// Converter says what made the XForm, and what it warned about.
type Converter struct {
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Warnings []string `json:"warnings"`
}

// File is an attachment of a form: an uploaded file, or a shared list of the project.
type File struct {
	Name string
	SHA  string
	List string
}

// Create adds a form with its first draft. Without a name it gets the form's title.
func (s Service) Create(ctx context.Context, project, name string, d Draft, by By) (store.Form, error) {
	v, files, err := s.prepare(ctx, project, d, by)
	if err != nil {
		return store.Form{}, err
	}
	now := s.Site.Clock.Ms()
	if name = tidyName(name); name == "" {
		name = shorten(v.Title, maxName)
	}
	if utf8.RuneCountInString(name) > maxName {
		return store.Form{}, invalid("name", "name_invalid")
	}
	settings, err := json.Marshal(DefaultSettings())
	if err != nil {
		return store.Form{}, err
	}
	f := store.Form{
		ID: id.New(), Project: project, XMLFormID: v.schema.ID, Name: name, Status: StatusDraft, Access: AccessProject, Settings: settings,
		Encryption: store.FormEncryption{Mode: ModeSealed}, CreatedAt: now, CreatedBy: by.Who.Account, UpdatedAt: now,
	}
	return f, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := active(t, project); err != nil {
			return err
		}
		if err := t.CreateForm(f); err != nil {
			return taken(err)
		}
		if err := s.putDraft(t, f, d, v, files, by); err != nil {
			return err
		}
		return s.log(t, by, f, "form.created", map[string]any{"xml_form_id": f.XMLFormID})
	})
}

// SaveDraft replaces the draft of a form, or starts one.
func (s Service) SaveDraft(ctx context.Context, form string, d Draft, by By) error {
	var project string
	err := s.Site.DB.Read(ctx, func(t *store.Tx) error {
		f, err := t.Form(form)
		if err != nil {
			return err
		}
		project = f.Project
		if err := active(t, project); err != nil {
			return err
		}
		// Whoever began with an older draft hears of that first, and not that a file is missing which somebody
		// has taken out since.
		_, err = isBase(t, f, d)
		return err
	})
	if err != nil {
		return err
	}
	v, files, err := s.prepare(ctx, project, d, by)
	if err != nil {
		return err
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		f, err := hold(t, form)
		if err != nil {
			return err
		}
		if f.XMLFormID != v.schema.ID {
			// Phones and records know a published form by its form ID.
			if f.CurrentVersion != "" {
				return ErrFormIDChanged
			}
			f.XMLFormID, f.UpdatedAt = v.schema.ID, s.Site.Clock.Ms()
			if err := t.UpdateForm(f); err != nil {
				return taken(err)
			}
		}
		if err := s.putDraft(t, f, d, v, files, by); err != nil {
			return err
		}
		return s.log(t, by, f, "form.draft_saved", map[string]any{"version": v.Version})
	})
}

// DiscardDraft removes the draft of a form that has a published version.
func (s Service) DiscardDraft(ctx context.Context, form string, by By) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		f, err := hold(t, form)
		if err != nil {
			return err
		}
		if f.CurrentVersion == "" {
			return ErrNotPublished
		}
		v, err := draftOf(t, form)
		if err != nil {
			return err
		}
		if err := t.DeleteDraft(v.ID); err != nil {
			return err
		}
		return s.log(t, by, f, "form.draft_discarded", map[string]any{"version": v.Version})
	})
}

// hold returns a form for a transaction that is going to change it.
func hold(t *store.Tx, form string) (store.Form, error) {
	f, err := t.HoldForm(form)
	if err != nil {
		return f, err
	}
	return f, active(t, f.Project)
}

// active refuses changes to the forms of an archived project.
func active(t *store.Tx, project string) error {
	ok, err := t.ProjectActive(project)
	if err == nil && !ok {
		err = ErrArchived
	}
	return err
}

func draftOf(t *store.Tx, form string) (store.FormVersion, error) {
	v, err := t.FormDraft(form)
	if errors.Is(err, store.ErrNotFound) {
		return v, ErrNoDraft
	}
	return v, err
}

func taken(err error) error {
	if errors.Is(err, store.ErrConflict) {
		return ErrFormIDTaken
	}
	return err
}

func (s Service) log(t *store.Tx, by By, f store.Form, action string, details map[string]any) error {
	return audit.Append(t, s.Site.Clock.Ms(), by.Who, audit.Event{Action: action, ObjectKind: "form", ObjectID: f.ID, Project: f.Project, IP: by.IP, Details: details})
}

// prepared is a draft whose files have been read and checked.
type prepared struct {
	store.FormVersion
	schema *xform.Schema
}

// prepare checks a draft before the transaction that saves it, because reading a long form takes a
// while and other changes should not have to wait for it.
func (s Service) prepare(ctx context.Context, project string, d Draft, by By) (prepared, []store.FormFile, error) {
	files, err := s.uploads(ctx, project, &d)
	if err != nil {
		return prepared{}, nil, err
	}
	var v prepared
	if err := s.compose(ctx, project, files, by); err != nil {
		return v, nil, err
	}
	if d.XForm, _, err = s.composed(ctx, project, d.XForm, 0, spelling.XML, by); err != nil {
		return v, nil, err
	}
	form, err := s.read(d.XForm, "xform", xform.MaxBytes)
	if err != nil {
		return v, nil, err
	}
	if v.schema, err = xform.Parse(form); err != nil {
		var r *xform.Refusal
		if errors.As(err, &r) {
			p := invalid("xform", r.Code)
			p.Detail = r.Detail
			return v, nil, p
		}
		return v, nil, err
	}
	v.Version, v.Title, v.XFormSHA, v.XFormSize = v.schema.Version, v.schema.Title, d.XForm, int64(len(form))
	v.SourceSHA, v.SourceName, v.Notes, v.Unfinished = d.Source, d.SourceName, d.Notes, d.Unfinished
	if d.Workbook != "" {
		if v.Workbook, err = s.read(d.Workbook, "workbook", maxWorkbook); err != nil {
			return v, nil, err
		}
		if !storableObject(v.Workbook) {
			return v, nil, invalid("workbook", "json_invalid")
		}
	}
	if v.Schema, err = v.schema.Pack(); err != nil {
		return v, nil, err
	}
	v.Converter, err = json.Marshal(d.Converter)
	return v, files, err
}

// uploads checks everything about a draft that does not need the content of its files, tidies it,
// and makes sure that the files stay for another day.
func (s Service) uploads(ctx context.Context, project string, d *Draft) ([]store.FormFile, error) {
	d.SourceName, d.Notes = strings.TrimSpace(d.SourceName), tidyNotes(d.Notes)
	d.Converter.tidy()
	switch {
	case utf8.RuneCountInString(d.Notes) > maxNotes:
		return nil, invalid("notes", "length")
	case d.Source == "":
		d.SourceName = ""
	case !fileName(d.SourceName):
		return nil, invalid("source", "file_name")
	}
	if d.Unfinished && d.Workbook == "" {
		return nil, invalid("workbook", "upload_missing")
	}
	if len(d.Files) > maxFiles {
		return nil, invalid("files", "too_many")
	}
	seen := map[string]bool{}
	d.Files = slices.Clone(d.Files)
	for i, f := range d.Files {
		// The form names its files, and is composed itself.
		f.Name = spelling.Kept(f.Name)
		d.Files[i] = f
		switch {
		case !fileName(f.Name):
			return nil, invalid("files", "file_name")
		case seen[f.Name]:
			return nil, Problem{Code: "invalid", Fields: map[string]string{"files": "file_twice"}, Detail: f.Name}
		case (f.SHA == "") == (f.List == ""):
			return nil, Problem{Code: "invalid", Fields: map[string]string{"files": "file_or_list"}, Detail: f.Name}
		}
		seen[f.Name] = true
	}
	var out []store.FormFile
	err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		use := func(sha, field string) (int64, error) {
			if !blob.ValidHash(sha) {
				return 0, invalid(field, "upload_missing")
			}
			size, err := t.UseFormUpload(project, sha, now)
			if errors.Is(err, store.ErrNotFound) || err == nil && !s.Site.Blobs.Has(sha) {
				return 0, invalid(field, "upload_missing")
			}
			return size, err
		}
		if _, err := use(d.XForm, "xform"); err != nil {
			return err
		}
		if d.Source != "" {
			if _, err := use(d.Source, "source"); err != nil {
				return err
			}
		}
		if d.Workbook != "" {
			if _, err := use(d.Workbook, "workbook"); err != nil {
				return err
			}
		}
		lists, err := t.ProjectListNames(project)
		if err != nil {
			return err
		}
		out = make([]store.FormFile, 0, len(d.Files))
		for _, f := range d.Files {
			a := store.FormFile{Name: f.Name, Type: TypeOf(f.Name), SHA: f.SHA, List: f.List}
			if f.List != "" {
				a.Type = "text/csv"
				if lists[f.List] == "" {
					return Problem{Code: "invalid", Fields: map[string]string{"files": "list_missing"}, Detail: f.Name}
				}
			} else if a.Size, err = use(f.SHA, "files"); err != nil {
				// Which one it is: a person can only add it again when they know that.
				var p Problem
				if errors.As(err, &p) {
					p.Detail = f.Name
					return p
				}
				return err
			}
			out = append(out, a)
		}
		return nil
	})
	return out, err
}

// read returns an uploaded file that has to fit in memory.
func (s Service) read(sha, field string, limit int64) ([]byte, error) {
	f, err := s.Site.Blobs.Open(sha)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, invalid(field, "upload_missing")
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if f.Size() > limit {
		return nil, invalid(field, "too_large")
	}
	b := make([]byte, f.Size())
	_, err = io.ReadFull(f, b)
	return b, err
}

// isBase returns the draft there is, which is empty when there is none, or ErrDraftChanged when d was not made
// from it.
func isBase(t *store.Tx, f store.Form, d Draft) (store.FormVersion, error) {
	old, err := t.FormDraft(f.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return old, err
	}
	if d.Base != old.UpdatedAt { // both are 0 when there is no draft
		return old, ErrDraftChanged
	}
	if old.ID == "" && d.From != "" && d.From != f.CurrentVersion {
		return old, ErrDraftChanged
	}
	return old, nil
}

func (s Service) putDraft(t *store.Tx, f store.Form, d Draft, v prepared, files []store.FormFile, by By) error {
	now := s.Site.Clock.Ms()
	v.Form, v.State = f.ID, "draft"
	old, err := isBase(t, f, d)
	if err != nil {
		return err
	}
	from := old
	if old.ID == "" && f.CurrentVersion != "" {
		if from, err = t.FormVersion(f.CurrentVersion); err != nil {
			return err
		}
	}
	if len(v.Workbook) == 0 && from.XFormSHA == v.XFormSHA {
		if v.Workbook, err = t.FormWorkbook(from.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		v.Unfinished = from.Unfinished
	}
	v.UpdatedBy = by.Who.Account
	if old.ID == "" {
		v.ID, v.CreatedAt, v.CreatedBy, v.UpdatedAt = id.New(), now, by.Who.Account, now
		err = t.CreateDraft(v.FormVersion)
	} else {
		// Always later than before, so that no two saves look the same.
		v.ID, v.UpdatedAt = old.ID, max(now, old.UpdatedAt+1)
		err = t.UpdateDraft(v.FormVersion)
	}
	if err != nil {
		return err
	}
	return t.SetDraftFiles(v.ID, files)
}

func (c *Converter) tidy() {
	c.Name, c.Version = shorten(tidyName(c.Name), 100), shorten(tidyName(c.Version), 100)
	c.Warnings = slices.Clone(c.Warnings[:min(len(c.Warnings), 200)])
	for i, w := range c.Warnings {
		c.Warnings[i] = shorten(tidyNotes(w), 1000)
	}
	if c.Warnings == nil {
		c.Warnings = []string{}
	}
}

func shorten(s string, runes int) string {
	if utf8.RuneCountInString(s) <= runes {
		return s
	}
	return string([]rune(s)[:runes-1]) + "…"
}

func tidyName(n string) string { return strings.Join(strings.Fields(tidyNotes(n)), " ") }

// tidyNotes drops control characters other than line breaks and tabs.
func tidyNotes(n string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, n))
}
