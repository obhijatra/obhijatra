// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Check is what a designer should see before publishing.
type Check struct {
	Draft       store.FormVersion
	SavedBy     string // the name of the person who saved it last
	Files       []store.FormFile
	Schema      *xform.Schema
	HasWorkbook bool
	// Changes are the differences from the current version, and from earlier ones for names that come
	// back; none for a form never published.
	Changes  []xform.Change
	Missing  []NeededFile
	Warnings []DraftWarning
	// Blocks are the reasons why this draft cannot be published as it is: draft_unfinished, version_needed,
	// version_taken, lists_unfit, lists_encrypted, files_missing.
	Blocks []string

	// lists are what the form writes to; unfit says why some of them cannot be used, by name.
	lists []listUse
	unfit map[string]string
	// own are the files that the form reads from lists it writes to itself. They need not be attached:
	// before the form is published for the first time, there may be no such list.
	own map[string]string
}

// listUse is a shared list that a form writes to, with the properties it fills in.
type listUse struct {
	name       string
	properties []string
}

// listsOf returns the lists a form writes to, in the order of the form.
func listsOf(s *xform.Schema) []listUse {
	var out []listUse
	for _, r := range s.Entities {
		i := slices.IndexFunc(out, func(l listUse) bool { return l.name == r.List })
		if i < 0 {
			i, out = len(out), append(out, listUse{name: r.List})
		}
		for _, p := range slices.Sorted(maps.Keys(r.SaveTo)) {
			if !slices.Contains(out[i].properties, p) {
				out[i].properties = append(out[i].properties, p)
			}
		}
	}
	return out
}

// NeededFile is an attachment the form asks for and the draft does not have.
type NeededFile struct {
	Name string `json:"name"`
	// List is the ID of a shared list of this project whose name fits; empty if there is none.
	List string `json:"list,omitempty"`
}

// DraftWarning is something about the form that a person should know before publishing. About names what
// it concerns, for example a list.
type DraftWarning struct {
	// Code is odk_encryption, list_other_name (a file name stands for one shared list and is the name of another), list_new (publishing makes a list with this name), or a reason why a
	// list cannot be used, from the entities package.
	Code  string `json:"code"`
	About string `json:"about,omitempty"`
}

// comparison is what the draft of a form changes. It takes long to find out if the form holds a long
// list of choices, and holds for as long as the draft and the current version are the same.
type comparison struct {
	draft   store.FormVersion
	current string
	schema  *xform.Schema
	changes []xform.Change
}

// compare compares the draft of a form with the current version. A name that this version does not have
// is compared with the last version that had it: the answers given then are still there, and go by the
// same path.
func compare(t *store.Tx, f store.Form) (comparison, error) {
	out := comparison{current: f.CurrentVersion, changes: []xform.Change{}}
	var err error
	if out.draft, err = draftOf(t, f.ID); err != nil {
		return out, err
	}
	if out.schema, _, err = readSchema(t, out.draft.ID); err != nil || f.CurrentVersion == "" {
		return out, err
	}
	current, err := publishedSchema(t, f.CurrentVersion)
	if err != nil {
		return out, err
	}
	out.changes = xform.Compare(current, out.schema)
	earlier, err := t.LastWithFields(f.ID, xform.Added(current, out.schema))
	if err != nil {
		return out, err
	}
	for _, v := range earlier {
		// Not kept in the cache, where it would push out versions that records need.
		old, _, err := readSchema(t, v.Version)
		if err != nil {
			return out, err
		}
		out.changes = append(out.changes, xform.CompareAt(old, out.schema, v.Paths)...)
	}
	return out, nil
}

// Check compares the draft of a form with its published versions and finds what is missing.
func (s Service) Check(t *store.Tx, f store.Form) (Check, error) {
	d, err := compare(t, f)
	if err != nil {
		return Check{}, err
	}
	return check(t, f, d)
}

func check(t *store.Tx, f store.Form, d comparison) (Check, error) {
	c := Check{Draft: d.draft, Schema: d.schema, Changes: d.changes, Missing: []NeededFile{}, Warnings: []DraftWarning{}, Blocks: []string{}}
	var err error
	if c.Files, err = t.FormFiles(c.Draft.ID); err != nil {
		return c, err
	}
	if c.HasWorkbook, err = t.HasWorkbook(c.Draft.ID); err != nil {
		return c, err
	}
	if c.SavedBy, err = t.DraftSaver(c.Draft); err != nil {
		return c, err
	}
	if c.Draft.Unfinished {
		c.Blocks = append(c.Blocks, ErrUnfinished.Code)
	}
	lists, err := t.ProjectListNames(f.Project)
	if err != nil {
		return c, err
	}
	c.lists, c.unfit, c.own = listsOf(c.Schema), map[string]string{}, map[string]string{}
	c.missing(lists)
	c.warn(lists)
	for _, l := range c.lists {
		var r entities.Refused
		if err := entities.CheckList(t, f.Project, l.name, l.properties); errors.As(err, &r) {
			c.unfit[l.name] = r.Code
			c.Warnings = append(c.Warnings, DraftWarning{Code: r.Code, About: l.name})
		} else if err != nil {
			return c, err
		}
	}
	if c.Draft.Version == "" {
		c.Blocks = append(c.Blocks, "version_needed")
	} else if used, err := t.VersionTaken(f.ID, c.Draft.Version); err != nil {
		return c, err
	} else if used {
		c.Blocks = append(c.Blocks, "version_taken")
	}
	if len(c.unfit) > 0 {
		c.Blocks = append(c.Blocks, "lists_unfit")
	}
	if len(c.lists) > 0 && f.Encryption.Mode == ModeE2EE {
		c.Blocks = append(c.Blocks, ErrListsEncrypted.Code)
	}
	if len(c.Missing) > 0 {
		c.Blocks = append(c.Blocks, "files_missing")
	}
	return c, nil
}

func (c *Check) missing(lists map[string]string) {
	have := map[string]bool{}
	for _, f := range c.Files {
		// A list that was deleted after it was chosen is as good as no file.
		have[f.Name] = f.List == "" || lists[f.List] != ""
	}
	for _, name := range c.Schema.Files {
		if have[name] {
			continue
		}
		if i := slices.IndexFunc(c.lists, func(l listUse) bool { return l.name+".csv" == name }); i >= 0 {
			c.own[name] = c.lists[i].name
			continue
		}
		m := NeededFile{Name: name}
		for id, l := range lists {
			if l+".csv" == name {
				m.List = id
			}
		}
		c.Missing = append(c.Missing, m)
	}
	for _, f := range c.Files {
		if !have[f.Name] && !slices.Contains(c.Schema.Files, f.Name) {
			c.Missing = append(c.Missing, NeededFile{Name: f.Name})
		}
	}
}

func (c *Check) warn(lists map[string]string) {
	if c.Schema.EncryptionKey != "" {
		// Records are sealed the way this server is set up, not with the key in the form. Nobody may
		// be left thinking otherwise.
		c.Warnings = append(c.Warnings, DraftWarning{Code: "odk_encryption"})
	}
	known := slices.Collect(maps.Values(lists))
	for _, f := range c.Files {
		name, _ := strings.CutSuffix(f.Name, ".csv")
		if l := lists[f.List]; l != "" && l != name && slices.Contains(known, name) {
			c.Warnings = append(c.Warnings, DraftWarning{Code: "list_other_name", About: f.Name})
		}
	}
	for _, l := range c.lists {
		if !slices.Contains(known, l.name) {
			c.Warnings = append(c.Warnings, DraftWarning{Code: "list_new", About: l.name})
		}
	}
}

// level returns the most serious level among the changes and warnings.
func (c *Check) level() string {
	level := xform.Safe
	if len(c.Warnings) > 0 {
		level = xform.Warn
	}
	for _, x := range c.Changes {
		if x.Level == xform.Danger {
			return xform.Danger
		}
		if x.Level == xform.Warn {
			level = xform.Warn
		}
	}
	return level
}

// Publication is a designer's decision to publish.
type Publication struct {
	// Draft is when the draft that the designer checked was saved. A later draft is not published.
	Draft int64
	Notes string
	// AcceptWarnings and AcceptDangers say that the person has read and accepted them. Accepting
	// dangers is recorded in the audit log.
	AcceptWarnings bool
	AcceptDangers  bool
}

// compared compares the draft of a form in a transaction of its own. That there is no form or no draft is
// left for the change to say: it first looks whether the same request was carried out already.
func (s Service) compared(ctx context.Context, form string) (out comparison, err error) {
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		f, err := t.Form(form)
		if err != nil {
			return err
		}
		out, err = compare(t, f)
		return err
	})
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, ErrNoDraft) {
		err = nil
	}
	return out, err
}

// Publish makes the draft the current version of the form. A form published for the first time opens.
func (s Service) Publish(ctx context.Context, form string, p Publication, by By) (store.FormVersion, error) {
	var out store.FormVersion
	p.Notes = tidyNotes(p.Notes)
	if utf8.RuneCountInString(p.Notes) > maxNotes {
		return out, invalid("notes", "length")
	}
	// Nobody else can save anything during a change, so the slow part comes before it.
	compared, err := s.compared(ctx, form)
	if err != nil {
		return out, err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		f, err := hold(t, form)
		if err != nil {
			return err
		}
		draft, err := draftOf(t, form)
		if err != nil {
			return err
		}
		same := draft.ID == compared.draft.ID && draft.UpdatedAt == compared.draft.UpdatedAt && f.CurrentVersion == compared.current
		if !same || draft.UpdatedAt != p.Draft {
			return ErrDraftChanged
		}
		c, err := check(t, f, compared)
		if err != nil {
			return err
		}
		if err := c.refuse(p); err != nil {
			return err
		}
		if p.Notes == "" {
			p.Notes = c.Draft.Notes
		}
		if err := s.makeLists(t, f, c, by); err != nil {
			return err
		}
		read, err := t.ListsOfForms([]string{f.ID})
		if err != nil {
			return err
		}
		now := s.Site.Clock.Ms()
		if err := t.PublishDraft(c.Draft.ID, p.Notes, now, by.Who.Account); err != nil {
			return err
		}
		f.CurrentVersion, f.UpdatedAt = c.Draft.ID, now
		if f.Status == StatusDraft {
			f.Status = StatusOpen
		}
		if err := t.UpdateForm(f); err != nil {
			return err
		}
		if err := changed(t, f); err != nil {
			return err
		}
		if reads, err := t.ListsOfForms([]string{f.ID}); err != nil {
			return err
		} else if !slices.Equal(slices.Sorted(slices.Values(read)), slices.Sorted(slices.Values(reads))) {
			if err := t.ProjectRightsChanged(f.Project); err != nil {
				return err
			}
		}
		details := map[string]any{"version": c.Draft.Version, "version_id": c.Draft.ID, "xform": c.Draft.XFormSHA}
		if d := c.dangers(); len(d) > 0 {
			details["accepted_dangers"] = d
		}
		if err := s.log(t, by, f, "form.published", details); err != nil {
			return err
		}
		out, err = t.FormVersion(c.Draft.ID)
		return err
	})
	return out, err
}

// makeLists sees to it that the lists the form writes to exist, and attaches those it also reads.
func (s Service) makeLists(t *store.Tx, f store.Form, c Check, by By) error {
	for _, l := range c.lists {
		made, err := entities.Service{Site: s.Site}.EnsureList(t, by.Who, f.Project, l.name, l.properties, by.IP)
		if err != nil {
			return err
		}
		for file, name := range c.own {
			if name == l.name {
				c.Files = append(c.Files, store.FormFile{Name: file, Type: "text/csv", List: made.ID})
			}
		}
	}
	if len(c.own) == 0 {
		return nil
	}
	return t.SetDraftFiles(c.Draft.ID, c.Files)
}

func (c *Check) refuse(p Publication) error {
	for _, b := range c.Blocks {
		switch b {
		case ErrUnfinished.Code:
			return ErrUnfinished
		case "lists_unfit":
			return Problem{Code: b, Fields: c.unfit}
		case ErrListsEncrypted.Code:
			return ErrListsEncrypted
		case "files_missing":
			names := map[string]string{}
			for _, m := range c.Missing {
				names[m.Name] = "missing"
			}
			return Problem{Code: b, Fields: names}
		default:
			return invalid("version", b)
		}
	}
	switch c.level() {
	case xform.Danger:
		if !p.AcceptDangers {
			return ErrDangers
		}
	case xform.Warn:
		if !p.AcceptWarnings {
			return ErrWarnings
		}
	}
	return nil
}

// dangers names the dangerous changes for the audit log, at most fifty of them.
func (c *Check) dangers() []string {
	var out []string
	for _, x := range c.Changes {
		if x.Level != xform.Danger {
			continue
		}
		if len(out) == 50 {
			return append(out, "…")
		}
		out = append(out, x.Path+": "+x.From+" → "+x.To)
	}
	return out
}
