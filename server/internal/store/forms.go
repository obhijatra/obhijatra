// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
	"errors"
	"strings"
)

// FormSummary is a form with what a list of forms shows about it.
type FormSummary struct {
	Form
	// Version and PublishedAt describe the current version; empty for a form never published.
	Version     string
	PublishedAt int64
	// Draft is the ID of the unpublished version, if there is one.
	Draft        string
	DraftVersion string
	DraftAt      int64
	Unfinished   bool
	// People counts who is on the list of a form with access "listed".
	People  int64
	Records int64
	LastAt  int64
	// Kept counts every record that is still there, also those put aside or in the bin.
	Kept int64
}

const formCols = `f.id, f.project_id, f.xml_form_id, f.name, f.status, f.access, COALESCE(f.current_version_id, ''), f.settings, f.encryption,
	f.created_at, COALESCE(f.created_by, ''), f.updated_at`

const liveForm = `f.deleted_at IS NULL AND EXISTS (SELECT 1 FROM projects p WHERE p.id = f.project_id AND p.deleted_at IS NULL)`

// scanForm reads formCols and then whatever else the query selects.
func scanForm(scan func(...any) error, more ...any) (Form, error) {
	var f Form
	var settings, encryption string
	err := scan(append([]any{&f.ID, &f.Project, &f.XMLFormID, &f.Name, &f.Status, &f.Access, &f.CurrentVersion, &settings, &encryption,
		&f.CreatedAt, &f.CreatedBy, &f.UpdatedAt}, more...)...)
	if err != nil {
		return f, wrap(err)
	}
	f.Settings = json.RawMessage(settings)
	return f, json.Unmarshal([]byte(encryption), &f.Encryption)
}

// Form returns a form that has not been deleted.
func (t *Tx) Form(id string) (Form, error) {
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT `+formCols+` FROM forms f WHERE f.id = ? AND `+liveForm), id)
	return scanForm(row.Scan)
}

// AnyForm is Form for a form that may have been deleted, alone or with its project. Devices can still
// send records of it.
func (t *Tx) AnyForm(id string) (Form, error) {
	var deleted int
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT `+formCols+`, CASE WHEN `+liveForm+` THEN 0 ELSE 1 END FROM forms f WHERE f.id = ?`), id)
	f, err := scanForm(row.Scan, &deleted)
	f.Deleted = deleted == 1
	return f, err
}

// HoldForm is Form for someone who is going to change it: until the transaction ends nobody else can.
func (t *Tx) HoldForm(id string) (Form, error) {
	if err := t.MustChange(`UPDATE forms SET updated_at = updated_at WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		return Form{}, err
	}
	return t.Form(id)
}

// FormSummaries lists the forms of a project by name.
func (t *Tx) FormSummaries(project string) ([]FormSummary, error) {
	return t.formSummaries(`f.project_id = ?`, project)
}

// FormSummary returns one form with its counts.
func (t *Tx) FormSummary(id string) (FormSummary, error) {
	fs, err := t.formSummaries(`f.id = ?`, id)
	if err == nil && len(fs) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return FormSummary{}, err
	}
	return fs[0], nil
}

// counts says which records s count: neither deleted nor put aside until somebody decides. It is what lists,
// charts and exports show when nobody asks for more, so every page gives the same number.
const counts = `s.deleted_at IS NULL AND s.quarantine IS NULL`

func (t *Tx) formSummaries(where string, arg any) ([]FormSummary, error) {
	out := []FormSummary{}
	err := t.Rows(`SELECT `+formCols+`, COALESCE(v.version, ''), COALESCE(v.published_at, 0), COALESCE(d.id, ''), COALESCE(d.version, ''), COALESCE(d.updated_at, 0), COALESCE(d.unfinished, 0) = 1,
		(SELECT COUNT(*) FROM form_access a WHERE a.form_id = f.id),
		(SELECT COUNT(*) FROM submissions s WHERE s.form_id = f.id AND `+counts+`),
		(SELECT COALESCE(MAX(s.received_at), 0) FROM submissions s WHERE s.form_id = f.id AND `+counts+`),
		(SELECT COUNT(*) FROM submissions s WHERE s.form_id = f.id AND s.quarantine IS NOT NULL)
			+ (SELECT COUNT(*) FROM submissions s WHERE s.form_id = f.id AND s.deleted_at IS NOT NULL AND s.quarantine IS NULL)
		FROM forms f LEFT JOIN form_versions v ON v.id = f.current_version_id LEFT JOIN form_versions d ON d.form_id = f.id AND d.state = 'draft'
		WHERE `+where+` AND `+liveForm+` ORDER BY `+t.kind.Composed("f.name")+`, f.id`, []any{arg}, func(scan func(...any) error) error {
		var s FormSummary
		var err error
		s.Form, err = scanForm(scan, &s.Version, &s.PublishedAt, &s.Draft, &s.DraftVersion, &s.DraftAt, &s.Unfinished, &s.People, &s.Records, &s.LastAt, &s.Kept)
		s.Kept += s.Records
		out = append(out, s)
		return err
	})
	return out, err
}

// CreateForm adds a form. A form ID that is taken in the project gives ErrConflict.
func (t *Tx) CreateForm(f Form) error {
	if err := CheckIDs(f.XMLFormID); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO forms (id, project_id, xml_form_id, name, status, access, settings, encryption, created_at, created_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, ?, ?, ?)`,
		f.ID, f.Project, f.XMLFormID, f.Name, f.Status, f.Access, string(f.Settings), JSON(f.Encryption), f.CreatedAt, null(f.CreatedBy), f.UpdatedAt)
	return err
}

// UpdateForm saves everything about a form that can change. A form ID that is taken in the project
// gives ErrConflict.
func (t *Tx) UpdateForm(f Form) error {
	if err := CheckIDs(f.XMLFormID); err != nil {
		return err
	}
	return t.MustChange(`UPDATE forms SET xml_form_id = ?, name = ?, status = ?, access = ?, current_version_id = ?, settings = `+t.kind.JSONParam()+`,
		encryption = `+t.kind.JSONParam()+`, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		f.XMLFormID, f.Name, f.Status, f.Access, null(f.CurrentVersion), string(f.Settings), JSON(f.Encryption), f.UpdatedAt, f.ID)
}

// DeleteForm marks a form as deleted. Its versions and records stay in the database, but the webhooks that are for
// this form only go.
func (t *Tx) DeleteForm(id string, at int64) error {
	if err := t.dropFormHooks(id); err != nil {
		return err
	}
	return t.MustChange(`UPDATE forms SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, at, at, id)
}

// FormHasRecords reports whether any record of the form was ever received, deleted ones included.
func (t *Tx) FormHasRecords(form string) (bool, error) {
	return t.exists(`SELECT 1 FROM submissions WHERE form_id = ?`, form)
}

// AnyAnswers reports whether anybody has given this server a record, also one held back or deleted, or taken part in
// a live session. It tells nothing else, so it needs no scope.
func (t *Tx) AnyAnswers() (bool, error) {
	any, err := t.exists(`SELECT 1 FROM submissions`)
	if any || err != nil {
		return any, err
	}
	return t.exists(`SELECT 1 FROM live_sessions s WHERE ` + attended)
}

func (t *Tx) exists(query string, args ...any) (bool, error) {
	var n int
	err := t.Row(`SELECT COUNT(*) FROM (`+query+` LIMIT 1) x`, args, &n)
	return n > 0, err
}

// FormPerson is someone on the list of a form.
type FormPerson struct {
	ID   string
	Name string
}

// FormPeople lists who may fill in a form with access "listed", by name.
func (t *Tx) FormPeople(form string) ([]FormPerson, error) {
	out := []FormPerson{}
	err := t.Rows(`SELECT a.id, a.name FROM form_access x JOIN accounts a ON a.id = x.account_id WHERE x.form_id = ? ORDER BY `+t.kind.Composed("a.name")+`, a.id`,
		[]any{form}, func(scan func(...any) error) error {
			var p FormPerson
			err := scan(&p.ID, &p.Name)
			out = append(out, p)
			return err
		})
	return out, err
}

// OnFormList reports whether a person is on the list of a form.
func (t *Tx) OnFormList(form, account string) (bool, error) {
	return t.exists(`SELECT 1 FROM form_access WHERE form_id = ? AND account_id = ?`, form, account)
}

// idChunk keeps statements under the number of parameters every database accepts.
const idChunk = 400

// SetFormPeople replaces the list of a form. people holds no one twice.
func (t *Tx) SetFormPeople(form string, people []string) error {
	if _, err := t.Exec(`DELETE FROM form_access WHERE form_id = ?`, form); err != nil {
		return err
	}
	for len(people) > 0 {
		part := people[:min(idChunk, len(people))]
		people = people[len(part):]
		args := make([]any, 0, 2*len(part))
		for _, p := range part {
			args = append(args, form, p)
		}
		_, err := t.Exec(`INSERT INTO form_access (form_id, account_id) VALUES `+strings.TrimSuffix(strings.Repeat("(?, ?), ", len(part)), ", "), args...)
		if err != nil {
			return err
		}
	}
	return nil
}

// CountTeam returns how many of these people have a role in the project or on the whole site.
func (t *Tx) CountTeam(project string, people []string) (int, error) {
	total := 0
	for len(people) > 0 {
		part := people[:min(idChunk, len(people))]
		people = people[len(part):]
		var n int
		err := t.Row(`SELECT COUNT(DISTINCT account_id) FROM grants WHERE (project_id = ? OR project_id IS NULL) AND account_id IN (`+In(len(part))+`)`,
			append([]any{project}, Args(part)...), &n)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// OpenForm is a form that devices can have now.
type OpenForm struct{ ID, Project string }

// OpenForms lists the published forms that are open or closing and that the person is not kept out
// of by the form's list. projects limits the search unless all is set. The caller still has to check
// the person's rights in each project.
func (t *Tx) OpenForms(account string, projects []string, all bool) ([]OpenForm, error) {
	out := []OpenForm{}
	if !all && len(projects) == 0 {
		return out, nil
	}
	q := `SELECT f.id, f.project_id FROM forms f JOIN projects p ON p.id = f.project_id
		WHERE f.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active' AND f.status IN ('open', 'closing') AND f.current_version_id IS NOT NULL
		AND (f.access = 'project' OR EXISTS (SELECT 1 FROM form_access x WHERE x.form_id = f.id AND x.account_id = ?))`
	args := []any{account}
	if !all {
		q += ` AND f.project_id IN (` + In(len(projects)) + `)`
		args = append(args, Args(projects)...)
	}
	err := t.Rows(q+` ORDER BY f.id`, args, func(scan func(...any) error) error {
		var f OpenForm
		err := scan(&f.ID, &f.Project)
		out = append(out, f)
		return err
	})
	return out, err
}

// ProjectActive reports whether a project exists and is not archived.
func (t *Tx) ProjectActive(project string) (bool, error) {
	return t.exists(`SELECT 1 FROM projects WHERE id = ? AND status = 'active' AND deleted_at IS NULL`, project)
}

// FormsWithFile lists the forms whose current version is or uses a stored file.
func (t *Tx) FormsWithFile(sha string) ([]Form, error) {
	var out []Form
	err := t.Rows(`SELECT `+formCols+` FROM forms f WHERE f.current_version_id IN
		(SELECT id FROM form_versions WHERE xform_sha256 = ? UNION SELECT version_id FROM form_files WHERE sha256 = ?) AND `+liveForm+` ORDER BY f.id`,
		[]any{sha, sha}, func(scan func(...any) error) error {
			f, err := scanForm(scan)
			out = append(out, f)
			return err
		})
	return out, err
}

// Everything about a version except its workbook and schema, which can be large.
const formVersionCols = `v.id, v.form_id, v.version, v.state, v.title, v.xform_sha256, v.xform_size, COALESCE(v.source_sha256, ''), COALESCE(v.source_name, ''),
	v.unfinished = 1, v.converter, v.notes, v.created_at, COALESCE(v.created_by, ''), v.updated_at, COALESCE(v.updated_by, ''), COALESCE(v.published_at, 0), COALESCE(v.published_by, '')`

func (t *Tx) formVersions(where string, args ...any) ([]FormVersion, error) {
	out := []FormVersion{}
	err := t.Rows(`SELECT `+formVersionCols+` FROM form_versions v WHERE `+where, args, func(scan func(...any) error) error {
		var v FormVersion
		var converter string
		err := scan(&v.ID, &v.Form, &v.Version, &v.State, &v.Title, &v.XFormSHA, &v.XFormSize, &v.SourceSHA, &v.SourceName,
			&v.Unfinished, &converter, &v.Notes, &v.CreatedAt, &v.CreatedBy, &v.UpdatedAt, &v.UpdatedBy, &v.PublishedAt, &v.PublishedBy)
		v.Converter = json.RawMessage(converter)
		out = append(out, v)
		return err
	})
	return out, err
}

func (t *Tx) oneFormVersion(where string, args ...any) (FormVersion, error) {
	vs, err := t.formVersions(where, args...)
	if err == nil && len(vs) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return FormVersion{}, err
	}
	return vs[0], nil
}

// FormVersion returns a version, draft or published, without its workbook and schema.
func (t *Tx) FormVersion(id string) (FormVersion, error) { return t.oneFormVersion(`v.id = ?`, id) }

// FormDraft returns the unpublished version of a form, without its workbook and schema.
func (t *Tx) FormDraft(form string) (FormVersion, error) {
	return t.oneFormVersion(`v.form_id = ? AND v.state = 'draft'`, form)
}

// FormVersions lists the published versions of a form, newest first, without workbooks and schemas.
func (t *Tx) FormVersions(form string) ([]FormVersion, error) {
	return t.formVersions(`v.form_id = ? AND v.state = 'published' ORDER BY v.published_at DESC, v.id DESC`, form)
}

// FormPublishers returns the names of the people who published versions of a form, by ID.
func (t *Tx) FormPublishers(form string) (map[string]string, error) {
	out := map[string]string{}
	err := t.Rows(`SELECT DISTINCT a.id, a.name FROM form_versions v JOIN accounts a ON a.id = v.published_by WHERE v.form_id = ? AND v.state = 'published'`,
		[]any{form}, func(scan func(...any) error) error {
			var id, name string
			err := scan(&id, &name)
			out[id] = name
			return err
		})
	return out, err
}

// DraftSaver returns the name of the person who saved a draft last, empty for one who is not known.
func (t *Tx) DraftSaver(draft FormVersion) (string, error) {
	var name string
	err := t.Row(`SELECT name FROM accounts WHERE id = ?`, []any{draft.UpdatedBy}, &name)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return name, err
}

// FormSchema returns the stored schema of a version.
func (t *Tx) FormSchema(version string) (json.RawMessage, error) {
	var s string
	err := t.Row(`SELECT schema FROM form_versions WHERE id = ?`, []any{version}, &s)
	return json.RawMessage(s), err
}

// LastWithFields finds the last published version of a form that had a field at each of these paths. It
// returns the paths by version, the newest version first, and leaves out those that no version had. The
// database looks for them, because reading a schema takes long when it holds a long list of choices.
func (t *Tx) LastWithFields(form string, paths []string) ([]VersionPaths, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	fields, path, wanted := `json_each(v.schema, '$.fields')`, `f.value ->> '$.path'`, `json_each(?)`
	if t.kind == Postgres {
		fields, path, wanted = `jsonb_array_elements(v.schema -> 'fields')`, `f.value ->> 'path'`, `jsonb_array_elements_text(CAST(? AS jsonb))`
	}
	var out []VersionPaths
	found := map[string]bool{}
	err := t.Rows(`SELECT v.id, `+path+` FROM form_versions v, `+fields+` f WHERE v.form_id = ? AND v.state = 'published'
		AND `+path+` IN (SELECT w.value FROM `+wanted+` w) ORDER BY v.published_at DESC, v.id DESC`, []any{form, JSON(paths)}, func(scan func(...any) error) error {
		var id, p string
		if err := scan(&id, &p); err != nil || found[p] {
			return err
		}
		found[p] = true
		if len(out) == 0 || out[len(out)-1].Version != id {
			out = append(out, VersionPaths{Version: id})
		}
		last := &out[len(out)-1]
		last.Paths = append(last.Paths, p)
		return nil
	})
	return out, err
}

// VersionPaths names some fields of a version of a form.
type VersionPaths struct {
	Version string
	Paths   []string
}

// FormWorkbook returns the workbook model of a version as it was saved, to the letter, or ErrNotFound
// if it has none.
func (t *Tx) FormWorkbook(version string) (json.RawMessage, error) {
	var s string
	err := t.Row(`SELECT workbook FROM form_versions WHERE id = ? AND workbook IS NOT NULL`, []any{version}, &s)
	return json.RawMessage(s), err
}

// HasWorkbook reports whether a version has a workbook model.
func (t *Tx) HasWorkbook(version string) (bool, error) {
	return t.exists(`SELECT 1 FROM form_versions WHERE id = ? AND workbook IS NOT NULL`, version)
}

// VersionTaken reports whether a form already has a published version with this text.
func (t *Tx) VersionTaken(form, version string) (bool, error) {
	return t.exists(`SELECT 1 FROM form_versions WHERE form_id = ? AND version = ? AND state = 'published'`, form, version)
}

// CreateDraft adds the draft of a form. A second draft gives ErrConflict.
func (t *Tx) CreateDraft(v FormVersion) error {
	if err := CheckIDs(v.Version); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO form_versions (id, form_id, version, state, title, xform_sha256, xform_size, source_sha256, source_name, workbook, unfinished, schema, converter, notes, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?)`,
		v.ID, v.Form, v.Version, v.Title, v.XFormSHA, v.XFormSize, null(v.SourceSHA), null(v.SourceName), null(string(v.Workbook)), flag(v.Unfinished), string(v.Schema), string(v.Converter), v.Notes, v.CreatedAt, null(v.CreatedBy), v.UpdatedAt, null(v.UpdatedBy))
	return err
}

// UpdateDraft replaces the content of a draft. Published versions cannot be changed: this and every
// other statement on versions and their files works on drafts only.
func (t *Tx) UpdateDraft(v FormVersion) error {
	if err := CheckIDs(v.Version); err != nil {
		return err
	}
	return t.MustChange(`UPDATE form_versions SET version = ?, title = ?, xform_sha256 = ?, xform_size = ?, source_sha256 = ?, source_name = ?, workbook = ?,
		unfinished = ?, schema = `+t.kind.JSONParam()+`, converter = `+t.kind.JSONParam()+`, notes = ?, updated_at = ?, updated_by = ? WHERE id = ? AND state = 'draft'`,
		v.Version, v.Title, v.XFormSHA, v.XFormSize, null(v.SourceSHA), null(v.SourceName), null(string(v.Workbook)), flag(v.Unfinished), string(v.Schema), string(v.Converter), v.Notes, v.UpdatedAt, null(v.UpdatedBy), v.ID)
}

// PublishDraft turns a draft into a published version for good.
func (t *Tx) PublishDraft(id, notes string, at int64, by string) error {
	return t.MustChange(`UPDATE form_versions SET state = 'published', notes = ?, published_at = ?, published_by = ? WHERE id = ? AND state = 'draft'`, notes, at, null(by), id)
}

// DeleteDraft removes a draft and its list of files.
func (t *Tx) DeleteDraft(id string) error {
	if err := t.SetDraftFiles(id, nil); err != nil {
		return err
	}
	return t.MustChange(`DELETE FROM form_versions WHERE id = ? AND state = 'draft'`, id)
}

// FormFiles lists the attachments of a version by name.
func (t *Tx) FormFiles(version string) ([]FormFile, error) {
	out := []FormFile{}
	err := t.Rows(`SELECT name, type, COALESCE(sha256, ''), COALESCE(size, 0), COALESCE(list_id, '') FROM form_files WHERE version_id = ? ORDER BY name`,
		[]any{version}, func(scan func(...any) error) error {
			var f FormFile
			err := scan(&f.Name, &f.Type, &f.SHA, &f.Size, &f.List)
			out = append(out, f)
			return err
		})
	return out, err
}

// PublishedFile returns the file with this fingerprint that a published version of the form has, and of how many
// files that version consists. The form itself counts as one of them and has no name here.
func (t *Tx) PublishedFile(form, sha string) (f FormFile, of int, err error) {
	err = t.Row(`SELECT x.name, x.type, x.size, (SELECT COUNT(*) FROM form_files n WHERE n.version_id = v.id) + 1 FROM form_versions v JOIN (
			SELECT id AS version_id, '' AS name, '' AS type, xform_size AS size FROM form_versions WHERE xform_sha256 = ?
			UNION ALL SELECT version_id, name, type, size FROM form_files WHERE sha256 = ? AND list_id IS NULL
		) x ON x.version_id = v.id
		WHERE v.form_id = ? AND v.state = 'published' ORDER BY v.published_at DESC, v.id DESC, x.name LIMIT 1`, []any{sha, sha, form}, &f.Name, &f.Type, &f.Size, &of)
	f.SHA = sha
	return f, of, err
}

// SetDraftFiles replaces the attachments of a draft.
func (t *Tx) SetDraftFiles(version string, files []FormFile) error {
	// Holds the row, so that the draft cannot be published in the meantime.
	if err := t.MustChange(`UPDATE form_versions SET state = 'draft' WHERE id = ? AND state = 'draft'`, version); err != nil {
		return err
	}
	if _, err := t.Exec(`DELETE FROM form_files WHERE version_id = ?`, version); err != nil {
		return err
	}
	for _, f := range files {
		_, err := t.Exec(`INSERT INTO form_files (version_id, name, type, sha256, size, list_id) VALUES (?, ?, ?, ?, ?, ?)`,
			version, f.Name, f.Type, null(f.SHA), nullInt(f.Size), null(f.List))
		if err != nil {
			return err
		}
	}
	return nil
}

// ProjectListNames returns the names of a project's shared lists by ID.
func (t *Tx) ProjectListNames(project string) (map[string]string, error) {
	out := map[string]string{}
	err := t.Rows(`SELECT id, name FROM lists WHERE project_id = ? AND deleted_at IS NULL`, []any{project}, func(scan func(...any) error) error {
		var id, name string
		err := scan(&id, &name)
		out[id] = name
		return err
	})
	return out, err
}

// AddFormUpload notes that a file was uploaded for the forms of a project, or uploaded again. Check
// afterwards that the file is still there, as for KeepBlob.
func (t *Tx) AddFormUpload(project, sha string, size, at int64, by string) error {
	if err := t.KeepBlob(sha, size, at); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO form_uploads (project_id, sha256, size, used_at, created_by) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (project_id, sha256) DO UPDATE SET used_at = excluded.used_at`, project, sha, size, at, null(by))
	return err
}

// UseFormUpload returns the size of a file uploaded to a project and keeps it from being cleaned up
// for another day. A file that was never uploaded there gives ErrNotFound.
func (t *Tx) UseFormUpload(project, sha string, at int64) (int64, error) {
	var size int64
	err := t.Row(`UPDATE form_uploads SET used_at = ? WHERE project_id = ? AND sha256 = ? RETURNING size`, []any{at, project, sha}, &size)
	return size, err
}

// UnusedFormUploads forgets uploads that were not touched since before and that no form uses, at most
// limit, and returns their hashes. The files themselves are marked as unused; see ReleaseBlob.
func (t *Tx) UnusedFormUploads(before int64, limit int, at int64) ([]string, error) {
	var out []string
	err := t.Rows(`SELECT u.sha256 FROM form_uploads u WHERE u.used_at < ?`+noBlobRefs("u.sha256")+`
		GROUP BY u.sha256 ORDER BY MIN(u.used_at), u.sha256 LIMIT ?`, []any{before, limit}, func(scan func(...any) error) error {
		var sha string
		err := scan(&sha)
		out = append(out, sha)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, sha := range out {
		if _, err := t.Exec(`DELETE FROM form_uploads WHERE sha256 = ? AND used_at < ?`, sha, before); err != nil {
			return nil, err
		}
		if _, err := t.ReleaseBlob(sha, at); err != nil {
			return nil, err
		}
	}
	return out, nil
}
