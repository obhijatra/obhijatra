// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// SubmissionRow is a record with what lists and pages show next to it.
type SubmissionRow struct {
	Submission
	DeletedAt int64
	// Collector is the name of the person whose record it is; see authz.SeesNames.
	Collector string
	// LinkName is the name of the public link by which it came.
	LinkName string
	// Files counts the files stored with the current revision.
	Files int64
}

// SubmissionRevision is one state of a record's answers. Revisions never change.
type SubmissionRevision struct {
	Submission string
	Rev        int64
	Form       string
	Instance   string
	Replaces   string
	Version    string
	// Mode says whether the server can read it: sealed or e2ee. A form can change to e2ee between two
	// revisions of one record.
	Mode        string
	Content     []byte
	ContentSHA  string
	ContentSize int64
	Data        json.RawMessage
	Flags       json.RawMessage
	Source      string
	Account     string
	AccountName string
	Device      string
	Package     string
	Note        string
	Conflict    bool
	CreatedAt   int64
	// Duplicate is set for a record that came with an instance ID that was here already.
	Duplicate bool
}

// SubmissionFile is a file stored with a revision.
type SubmissionFile struct {
	Name string
	Type string
	Size int64
	SHA  string
}

// WantedFile is a file that a revision names and that is not here. From is the instance ID of the
// earlier revision that should have it.
type WantedFile struct {
	SubmissionFile
	From string
}

// SubmissionEvent is something that happened to a record.
type SubmissionEvent struct {
	ID          string
	Submission  string
	Kind        string
	Account     string
	AccountName string
	Data        json.RawMessage
	At          int64
}

// SubmissionForm returns the form that records belong to, unless it was deleted.
func (t *Tx) SubmissionForm(form string) (Form, error) {
	f := Form{ID: form}
	var settings, encryption string
	err := t.Row(`SELECT f.project_id, f.xml_form_id, f.name, f.status, f.access, COALESCE(f.current_version_id, ''), f.settings, f.encryption,
			f.created_at, COALESCE(f.created_by, ''), f.updated_at
		FROM forms f WHERE f.id = ? AND f.deleted_at IS NULL`, []any{form},
		&f.Project, &f.XMLFormID, &f.Name, &f.Status, &f.Access, &f.CurrentVersion, &settings, &encryption, &f.CreatedAt, &f.CreatedBy, &f.UpdatedAt)
	if err != nil {
		return Form{}, err
	}
	f.Settings = json.RawMessage(settings)
	return f, json.Unmarshal([]byte(encryption), &f.Encryption)
}

// SubmissionVersions lists the published versions of a form, newest first, without their content.
func (t *Tx) SubmissionVersions(form string) ([]FormVersion, error) {
	var out []FormVersion
	err := t.Rows(`SELECT id, version, title, COALESCE(published_at, 0) FROM form_versions
		WHERE form_id = ? AND state = 'published' ORDER BY published_at DESC, id DESC`, []any{form}, func(scan func(...any) error) error {
		v := FormVersion{Form: form, State: "published"}
		err := scan(&v.ID, &v.Version, &v.Title, &v.PublishedAt)
		out = append(out, v)
		return err
	})
	return out, err
}

// SubmissionSchema returns the stored schema of a version of a form.
func (t *Tx) SubmissionSchema(form, version string) (json.RawMessage, error) {
	var s string
	err := t.Row(`SELECT schema FROM form_versions WHERE id = ? AND form_id = ?`, []any{version, form}, &s)
	return json.RawMessage(s), err
}

// SubmissionProject returns the project of a record, unless its form was deleted.
func (t *Tx) SubmissionProject(submission string) (string, error) {
	var p string
	err := t.Row(`SELECT s.project_id FROM submissions s JOIN forms f ON f.id = s.form_id
		WHERE s.id = ? AND f.deleted_at IS NULL`, []any{submission}, &p)
	return p, err
}

const submissionCols = `s.id, s.project_id, s.form_id, s.version_id, s.root_instance, s.current_instance, s.rev,
	COALESCE(s.account_id, ''), COALESCE(s.device_id, ''), COALESCE(s.link_id, ''), s.source, s.title, COALESCE(CAST(s.data AS TEXT), ''),
	s.review, s.mode, COALESCE(s.quarantine, ''), s.conflict, s.files_missing, COALESCE(s.completed_at, 0), s.received_at, s.updated_at,
	COALESCE(s.deleted_at, 0), COALESCE((SELECT a.name FROM accounts a WHERE a.id = s.account_id), ''), COALESCE((SELECT l.name FROM public_links l WHERE l.id = s.link_id), ''),
	(SELECT COUNT(*) FROM submission_files sf WHERE sf.submission_id = s.id AND sf.rev = s.rev)`

func scanSubmission(scan func(...any) error) (SubmissionRow, error) {
	var s SubmissionRow
	var data string
	err := scan(&s.ID, &s.Project, &s.Form, &s.Version, &s.RootInstance, &s.CurrentInstance, &s.Rev,
		&s.Account, &s.Device, &s.Link, &s.Source, &s.Title, &data,
		&s.Review, &s.Mode, &s.Quarantine, &s.Conflict, &s.FilesMissing, &s.CompletedAt, &s.ReceivedAt, &s.UpdatedAt,
		&s.DeletedAt, &s.Collector, &s.LinkName, &s.Files)
	if data != "" {
		s.Data = json.RawMessage(data)
	}
	return s, err
}

// named takes out the name of the collector, unless every scope lets whoever asks know it.
func (s SubmissionRow) named(scopes []authz.Scope) SubmissionRow {
	if !seesNames(scopes) {
		s.Collector = ""
	}
	return s
}

func seesNames(scopes []authz.Scope) bool {
	return !slices.ContainsFunc(scopes, func(sc authz.Scope) bool { return !authz.SeesNames(sc.Who(), sc.Project()) })
}

// CreateSubmission adds a record. Its first revision is added with AddRevision. A record without a
// time of completion gets the time it was received, so that lists by that time leave none out.
func (t *Tx) CreateSubmission(s Submission) error {
	if err := CheckIDs(s.RootInstance, s.CurrentInstance); err != nil {
		return err
	}
	if s.CompletedAt == 0 {
		s.CompletedAt = s.ReceivedAt
	}
	_, err := t.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, account_id, device_id,
			link_id, source, title, data, review, mode, quarantine, conflict, files_missing, completed_at, received_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.Project, s.Form, s.Version, s.RootInstance, s.CurrentInstance, s.Rev, null(s.Account), null(s.Device),
		null(s.Link), s.Source, s.Title, null(string(s.Data)), s.Review, s.Mode, null(s.Quarantine), flag(s.Conflict), s.FilesMissing,
		s.CompletedAt, s.ReceivedAt, s.UpdatedAt)
	return err
}

// LockSubmissions keeps others from changing these records until the transaction ends. On SQLite
// there is only one writer at a time, so nothing is needed.
func (t *Tx) LockSubmissions(ids []string) error {
	if t.kind == SQLite {
		return nil
	}
	return inGroups(ids, func(group []string) error {
		// A fixed order, so that two people locking the same records wait instead of blocking each other.
		return t.Rows(`SELECT id FROM submissions WHERE id IN (`+In(len(group))+`) ORDER BY id FOR UPDATE`, Args(group),
			func(func(...any) error) error { return nil })
	})
}

// LockInstance keeps others from storing the same instance until the transaction ends.
func (t *Tx) LockInstance(form, instance string) error {
	if t.kind == SQLite {
		return nil
	}
	_, err := t.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "submission|"+form+"|"+instance)
	return err
}

// Submission returns a record if every scope allows it, deleted and held-back ones included.
func (t *Tx) Submission(id string, scopes ...authz.Scope) (SubmissionRow, error) {
	rows, err := t.SubmissionsByID([]string{id}, scopes...)
	if err != nil {
		return SubmissionRow{}, err
	}
	if len(rows) == 0 {
		return SubmissionRow{}, ErrNotFound
	}
	return rows[0], nil
}

// SubmissionsByID returns those of the records that every scope allows, in the order of ids.
func (t *Tx) SubmissionsByID(ids []string, scopes ...authz.Scope) ([]SubmissionRow, error) {
	found := make(map[string]SubmissionRow, len(ids))
	err := inGroups(ids, func(group []string) error {
		query, args := t.kind.byID(group, scopes)
		return t.Rows(query, args, func(scan func(...any) error) error {
			s, err := scanSubmission(scan)
			found[s.ID] = s.named(scopes)
			return err
		})
	})
	out := make([]SubmissionRow, 0, len(found))
	for _, id := range ids {
		if s, ok := found[id]; ok {
			out = append(out, s)
			delete(found, id)
		}
	}
	return out, err
}

func (k Kind) byID(ids []string, scopes []authz.Scope) (string, []any) {
	from := "submissions s"
	if k == SQLite {
		// By itself it expects a form or a collector to have fewer records than there are IDs, and looks through all of
		// those. This is the index of the primary key.
		from += " INDEXED BY sqlite_autoindex_submissions_1"
	}
	limit, args := k.visible(scopes)
	return `SELECT ` + submissionCols + ` FROM ` + from + ` WHERE s.id IN (` + In(len(ids)) + `) AND ` + limit, append(Args(ids), args...)
}

// SetCurrent makes a revision the record's present state. The record is sealed for others, or not, as that
// revision is.
func (t *Tx) SetCurrent(s Submission) error {
	return t.MustChange(`UPDATE submissions SET version_id = ?, current_instance = ?, rev = ?, mode = ?, title = ?, data = `+t.kind.JSONParam()+`,
			review = ?, files_missing = ?, updated_at = ? WHERE id = ?`,
		s.Version, s.CurrentInstance, s.Rev, s.Mode, s.Title, null(string(s.Data)), s.Review, s.FilesMissing, s.UpdatedAt, s.ID)
}

// SetReview changes the review state.
func (t *Tx) SetReview(id, state string, at int64) error {
	return t.MustChange(`UPDATE submissions SET review = ?, updated_at = ? WHERE id = ?`, state, at, id)
}

// SetQuarantine changes why a record is held back; an empty reason releases it.
func (t *Tx) SetQuarantine(id, reason string, at int64) error {
	return t.MustChange(`UPDATE submissions SET quarantine = ?, updated_at = ? WHERE id = ?`, null(reason), at, id)
}

// SetConflict notes whether a record has revisions that a person must choose between.
func (t *Tx) SetConflict(id string, conflict bool, at int64) error {
	return t.MustChange(`UPDATE submissions SET conflict = ?, updated_at = ? WHERE id = ?`, flag(conflict), at, id)
}

// SetFilesMissing notes how many files of a revision have not arrived, if it is the current one.
func (t *Tx) SetFilesMissing(id string, rev, n, at int64) error {
	_, err := t.Exec(`UPDATE submissions SET files_missing = ?, updated_at = ? WHERE id = ? AND rev = ?`, n, at, id, rev)
	return err
}

// SetDeleted puts a record in the bin (at is the time) or takes it out (at is 0).
func (t *Tx) SetDeleted(id string, deletedAt, at int64) error {
	return t.MustChange(`UPDATE submissions SET deleted_at = ?, updated_at = ? WHERE id = ?`, nullInt(deletedAt), at, id)
}

// NextRevision returns the number for a new revision of a locked record.
func (t *Tx) NextRevision(id string) (int64, error) {
	var n int64
	err := t.Row(`SELECT COALESCE(MAX(rev), 0) + 1 FROM submission_revisions WHERE submission_id = ?`, []any{id}, &n)
	return n, err
}

// AddRevision stores a revision.
func (t *Tx) AddRevision(r SubmissionRevision) error {
	if err := CheckIDs(r.Instance, r.Replaces); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO submission_revisions (submission_id, rev, form_id, instance_id, replaces, version_id, mode, content, content_sha256, data,
			flags, source, account_id, device_id, package_id, note, conflict, created_at, duplicate)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Submission, r.Rev, r.Form, r.Instance, null(r.Replaces), r.Version, r.Mode, r.Content, r.ContentSHA, null(string(r.Data)),
		string(r.Flags), r.Source, null(r.Account), null(r.Device), null(r.Package), r.Note, flag(r.Conflict), r.CreatedAt, flag(r.Duplicate))
	return err
}

const revisionCols = `r.submission_id, r.rev, r.form_id, r.instance_id, COALESCE(r.replaces, ''), r.version_id, r.mode, r.content_sha256, length(r.content),
	r.flags, r.source, COALESCE(r.account_id, ''), COALESCE((SELECT a.name FROM accounts a WHERE a.id = r.account_id), ''),
	COALESCE(r.device_id, ''), COALESCE(r.package_id, ''), r.note, r.conflict, r.created_at, r.duplicate`

func (t *Tx) revisions(rest string, args ...any) ([]SubmissionRevision, error) {
	out := []SubmissionRevision{}
	err := t.Rows(`SELECT `+revisionCols+` FROM submission_revisions r WHERE `+rest, args, func(scan func(...any) error) error {
		var r SubmissionRevision
		var flags string
		err := scan(&r.Submission, &r.Rev, &r.Form, &r.Instance, &r.Replaces, &r.Version, &r.Mode, &r.ContentSHA, &r.ContentSize,
			&flags, &r.Source, &r.Account, &r.AccountName, &r.Device, &r.Package, &r.Note, &r.Conflict, &r.CreatedAt, &r.Duplicate)
		r.Flags = json.RawMessage(flags)
		out = append(out, r)
		return err
	})
	return out, err
}

func (t *Tx) oneRevision(rest string, args ...any) (SubmissionRevision, error) {
	rs, err := t.revisions(rest, args...)
	if err == nil && len(rs) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return SubmissionRevision{}, err
	}
	return rs[0], nil
}

// Revisions lists a record's revisions, newest first, without content and data.
func (t *Tx) Revisions(submission string, limit int) ([]SubmissionRevision, error) {
	return t.revisions(`r.submission_id = ? ORDER BY r.rev DESC LIMIT ?`, submission, limit)
}

// Revision returns one revision without content and data.
func (t *Tx) Revision(submission string, rev int64) (SubmissionRevision, error) {
	return t.oneRevision(`r.submission_id = ? AND r.rev = ?`, submission, rev)
}

// RevisionsByInstance lists the revisions with this instance ID among the records of a form: the first,
// and then those that came with an ID that was here already.
func (t *Tx) RevisionsByInstance(form, instance string) ([]SubmissionRevision, error) {
	first, err := t.revisions(`r.form_id = ? AND r.instance_id = ? AND r.duplicate = 0`, form, instance)
	if err != nil {
		return nil, err
	}
	others, err := t.revisions(`r.form_id = ? AND r.instance_id = ? AND r.duplicate = 1 ORDER BY r.created_at, r.submission_id`, form, instance)
	return append(first, others...), err
}

// RevisionOf finds the revision with this instance ID in one record.
func (t *Tx) RevisionOf(submission, instance string) (SubmissionRevision, error) {
	return t.oneRevision(`r.submission_id = ? AND r.instance_id = ? ORDER BY r.rev LIMIT 1`, submission, instance)
}

// SameInstance lists other records that came with an instance ID of this one, up to 20.
func (t *Tx) SameInstance(submission string) ([]string, error) {
	const others = `SELECT o.submission_id FROM submission_revisions r
		JOIN submission_revisions o ON o.form_id = r.form_id AND o.instance_id = r.instance_id AND o.submission_id <> r.submission_id
		WHERE r.submission_id = ? AND o.duplicate = `
	var out []string
	// Two halves, because each has an index of its own.
	err := t.Rows(others+`0 UNION `+others+`1 ORDER BY 1 LIMIT 20`, []any{submission, submission}, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// WaitingEdit is a record that began as an edit of a record that was not here.
type WaitingEdit struct {
	ID string
	// Held is false when a person has let it count meanwhile.
	Held      bool
	Revisions int64
	Size      int64 // bytes of content in all revisions
	Changes   int64 // to shared lists, held back with it
}

// WaitingEdits lists records that began as an edit of this instance and have not been deleted, first those
// of this person. Among these, one that a person has let count comes before those nobody has decided about, and
// then age decides. Those that count are listed only if they are this person's, and those held back for one of
// the reasons apart are not.
func (t *Tx) WaitingEdits(form, instance, account string, apart []string, limit int) ([]WaitingEdit, error) {
	var out []WaitingEdit
	err := t.Rows(`SELECT s.id, CASE WHEN s.quarantine IS NULL THEN 0 ELSE 1 END, COUNT(*), SUM(length(a.content)),
			(SELECT COUNT(*) FROM entity_changes h WHERE h.submission_id = s.id AND h.state = 'waiting' AND h.reason = 'record')
		FROM submission_revisions r JOIN submissions s ON s.id = r.submission_id JOIN submission_revisions a ON a.submission_id = s.id
		WHERE r.form_id = ? AND r.replaces = ? AND r.rev = 1 AND s.deleted_at IS NULL
			AND (s.quarantine NOT IN (`+In(len(apart))+`) OR s.quarantine IS NULL AND s.account_id = ?)
		GROUP BY s.id, s.quarantine, s.account_id, s.received_at
		ORDER BY CASE WHEN s.account_id = ? THEN 0 ELSE 1 END, CASE WHEN s.quarantine IS NULL THEN 0 ELSE 1 END, s.received_at, s.id LIMIT ?`,
		append(append([]any{form, instance}, Args(apart)...), account, account, limit), func(scan func(...any) error) error {
			var w WaitingEdit
			err := scan(&w.ID, &w.Held, &w.Revisions, &w.Size, &w.Changes)
			out = append(out, w)
			return err
		})
	return out, err
}

// CountingEdits lists the records that began as an edit of this one and count beside it, because a person let
// them, if both are of the same person.
func (t *Tx) CountingEdits(submission string) ([]string, error) {
	var out []string
	err := t.Rows(`SELECT DISTINCT s.id FROM submission_revisions o JOIN submissions p ON p.id = o.submission_id
		JOIN submission_revisions r ON r.form_id = o.form_id AND r.replaces = o.instance_id AND r.rev = 1
		JOIN submissions s ON s.id = r.submission_id AND s.id <> p.id AND s.account_id = p.account_id
		WHERE o.submission_id = ? AND s.quarantine IS NULL AND s.deleted_at IS NULL ORDER BY s.id`, []any{submission}, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// KeepApart changes the reason of the records that wait for this instance, except for some.
func (t *Tx) KeepApart(form, instance string, except []string, was, reason string, at int64) error {
	_, err := t.Exec(`UPDATE submissions SET quarantine = ?, updated_at = ? WHERE quarantine = ? AND deleted_at IS NULL AND id NOT IN (`+In(len(except))+`)
		AND id IN (SELECT r.submission_id FROM submission_revisions r WHERE r.form_id = ? AND r.replaces = ? AND r.rev = 1)`,
		append(append([]any{reason, at, was}, Args(except)...), form, instance)...)
	return err
}

// EditsToJoin lists records that began as an edit of a record that is here by now: those that count beside a
// record of the same person that counts too, and after them those that are held back for this reason.
func (t *Tx) EditsToJoin(reason string) ([]string, error) {
	var out []string
	err := t.Rows(`SELECT s.id FROM submission_revisions r JOIN submissions s ON s.id = r.submission_id
		JOIN submission_revisions o ON o.form_id = r.form_id AND o.instance_id = r.replaces AND o.submission_id <> r.submission_id
		JOIN submissions p ON p.id = o.submission_id
		WHERE r.replaces IS NOT NULL AND r.rev = 1 AND s.deleted_at IS NULL AND (s.quarantine = ?
			OR s.quarantine IS NULL AND p.quarantine IS NULL AND p.deleted_at IS NULL AND p.account_id = s.account_id)
		GROUP BY s.id, s.quarantine, s.received_at
		ORDER BY CASE WHEN s.quarantine IS NULL THEN 0 ELSE 1 END, s.received_at, s.id`, []any{reason}, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// MoveRevision makes a revision, with its files, the one with the number as of another record. Its content
// is not read for that. The changes it asks of shared lists have to be moved too; see MoveChanges.
func (t *Tx) MoveRevision(from string, rev int64, into string, as int64, conflict bool) error {
	for _, table := range []string{"submission_files", "submission_files_wanted"} {
		if _, err := t.Exec(`UPDATE `+table+` SET submission_id = ?, rev = ? WHERE submission_id = ? AND rev = ?`, into, as, from, rev); err != nil {
			return err
		}
	}
	return t.MustChange(`UPDATE submission_revisions SET submission_id = ?, rev = ?, conflict = ? WHERE submission_id = ? AND rev = ?`, into, as, flag(conflict), from, rev)
}

// DissolveSubmission removes a record without revisions and gives its history to another one.
func (t *Tx) DissolveSubmission(id, into string) error {
	// What happened to it before comes before anything of the same moment.
	if _, err := t.Exec(`UPDATE submission_events SET submission_id = ?, n = n - 1000000 WHERE submission_id = ?`, into, id); err != nil {
		return err
	}
	if err := t.forgetHookAnswers(id); err != nil {
		return err
	}
	return t.MustChange(`DELETE FROM submissions WHERE id = ?`, id)
}

// LatestRevisionBy returns the newest revision of a record that this person made.
func (t *Tx) LatestRevisionBy(submission, account string) (SubmissionRevision, error) {
	return t.oneRevision(`r.submission_id = ? AND r.account_id = ? ORDER BY r.rev DESC LIMIT 1`, submission, account)
}

// RevisionContent returns the original record of a revision: XML, or sealed bytes.
func (t *Tx) RevisionContent(submission string, rev int64) ([]byte, error) {
	var b []byte
	err := t.Row(`SELECT content FROM submission_revisions WHERE submission_id = ? AND rev = ?`, []any{submission, rev}, &b)
	return b, err
}

// RevisionData returns the answers of a revision, or nil when the server cannot read them.
func (t *Tx) RevisionData(submission string, rev int64) (json.RawMessage, error) {
	var s string
	err := t.Row(`SELECT COALESCE(CAST(data AS TEXT), '') FROM submission_revisions WHERE submission_id = ? AND rev = ?`, []any{submission, rev}, &s)
	if err != nil || s == "" {
		return nil, err
	}
	return json.RawMessage(s), nil
}

// SettleRevisions marks all revisions of a record as no longer in conflict.
func (t *Tx) SettleRevisions(submission string) error {
	_, err := t.Exec(`UPDATE submission_revisions SET conflict = 0 WHERE submission_id = ? AND conflict = 1`, submission)
	return err
}

// AddSubmissionFiles stores the names of a revision's files.
func (t *Tx) AddSubmissionFiles(submission string, rev int64, files []SubmissionFile) error {
	for _, f := range files {
		if _, err := t.Exec(`INSERT INTO submission_files (submission_id, rev, name, type, size, sha256) VALUES (?, ?, ?, ?, ?, ?)`,
			submission, rev, f.Name, f.Type, f.Size, f.SHA); err != nil {
			return err
		}
	}
	return nil
}

// AddWantedFiles notes files that a revision names and that are not here.
func (t *Tx) AddWantedFiles(submission string, rev int64, files []WantedFile) error {
	for _, f := range files {
		if _, err := t.Exec(`INSERT INTO submission_files_wanted (submission_id, rev, name, type, size, sha256, from_instance) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			submission, rev, f.Name, f.Type, f.Size, f.SHA, f.From); err != nil {
			return err
		}
	}
	return nil
}

// WantedArrived adds files to a revision that it had only named.
func (t *Tx) WantedArrived(submission string, rev int64, files []SubmissionFile) error {
	for _, f := range files {
		if _, err := t.Exec(`DELETE FROM submission_files_wanted WHERE submission_id = ? AND rev = ? AND name = ?`, submission, rev, f.Name); err != nil {
			return err
		}
	}
	return t.AddSubmissionFiles(submission, rev, files)
}

// WantedFiles lists the files that a revision names and that are not here, by name.
func (t *Tx) WantedFiles(submission string, rev int64) ([]WantedFile, error) {
	var out []WantedFile
	err := t.Rows(`SELECT name, type, size, sha256, from_instance FROM submission_files_wanted WHERE submission_id = ? AND rev = ? ORDER BY name`,
		[]any{submission, rev}, func(scan func(...any) error) error {
			var f WantedFile
			err := scan(&f.Name, &f.Type, &f.Size, &f.SHA, &f.From)
			out = append(out, f)
			return err
		})
	return out, err
}

// SubmissionFiles lists the files of one revision by name.
func (t *Tx) SubmissionFiles(submission string, rev int64) ([]SubmissionFile, error) {
	out := []SubmissionFile{}
	err := t.Rows(`SELECT name, type, size, sha256 FROM submission_files WHERE submission_id = ? AND rev = ? ORDER BY name`, []any{submission, rev},
		func(scan func(...any) error) error {
			var f SubmissionFile
			err := scan(&f.Name, &f.Type, &f.Size, &f.SHA)
			out = append(out, f)
			return err
		})
	return out, err
}

// CurrentFiles lists the files of the current revision of several records, by record.
func (t *Tx) CurrentFiles(ids []string) (map[string][]SubmissionFile, error) {
	out := map[string][]SubmissionFile{}
	err := inGroups(ids, func(group []string) error {
		return t.Rows(`SELECT f.submission_id, f.name, f.type, f.size, f.sha256 FROM submission_files f
			JOIN submissions s ON s.id = f.submission_id AND s.rev = f.rev
			WHERE s.id IN (`+In(len(group))+`) ORDER BY f.submission_id, f.name`, Args(group), func(scan func(...any) error) error {
			var id string
			var f SubmissionFile
			err := scan(&id, &f.Name, &f.Type, &f.Size, &f.SHA)
			out[id] = append(out[id], f)
			return err
		})
	})
	return out, err
}

// AddSubmissionEvent notes something that happened to a locked record.
func (t *Tx) AddSubmissionEvent(e SubmissionEvent) error {
	_, err := t.Exec(`INSERT INTO submission_events (id, submission_id, kind, account_id, data, at, n)
		VALUES (?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, (SELECT COALESCE(MAX(n), 0) + 1 FROM submission_events WHERE submission_id = ?))`,
		e.ID, e.Submission, e.Kind, null(e.Account), string(e.Data), e.At, e.Submission)
	return err
}

// SubmissionEvents lists what happened to a record, newest first. kind may be empty for everything.
func (t *Tx) SubmissionEvents(submission, kind string, limit int) ([]SubmissionEvent, error) {
	where, args := `e.submission_id = ?`, []any{submission}
	if kind != "" {
		where, args = where+` AND e.kind = ?`, append(args, kind)
	}
	out := []SubmissionEvent{}
	err := t.Rows(`SELECT e.id, e.submission_id, e.kind, COALESCE(e.account_id, ''), COALESCE((SELECT a.name FROM accounts a WHERE a.id = e.account_id), ''),
		e.data, e.at FROM submission_events e WHERE `+where+` ORDER BY e.at DESC, e.n DESC LIMIT ?`, append(args, limit), func(scan func(...any) error) error {
		var e SubmissionEvent
		var data string
		err := scan(&e.ID, &e.Submission, &e.Kind, &e.Account, &e.AccountName, &data, &e.At)
		e.Data = json.RawMessage(data)
		out = append(out, e)
		return err
	})
	return out, err
}

// PurgeSubmission removes a record with its revisions, events and file names, and remembers only
// its instance IDs and the hashes of its content. It returns the hashes of the files it had; see ReleaseBlob.
func (t *Tx) PurgeSubmission(form, id string, at int64) ([]string, error) {
	var hashes []string
	err := t.Rows(`SELECT DISTINCT sha256 FROM submission_files WHERE submission_id = ? ORDER BY sha256`, []any{id}, func(scan func(...any) error) error {
		var h string
		err := scan(&h)
		hashes = append(hashes, h)
		return err
	})
	if err != nil {
		return nil, err
	}
	if _, err := t.Exec(`INSERT INTO submission_tombstones (form_id, instance_id, content_sha256, at)
		SELECT DISTINCT form_id, instance_id, content_sha256, CAST(? AS BIGINT) FROM submission_revisions WHERE submission_id = ?
		ON CONFLICT (form_id, instance_id, content_sha256) DO NOTHING`, at, id); err != nil {
		return nil, err
	}
	for _, q := range []string{
		`DELETE FROM submission_files WHERE submission_id = ?`,
		`DELETE FROM submission_files_wanted WHERE submission_id = ?`,
		`DELETE FROM submission_events WHERE submission_id = ?`,
		`DELETE FROM submission_revisions WHERE submission_id = ?`,
		`DELETE FROM link_answers WHERE submission_id = ?`,
	} {
		if _, err := t.Exec(q, id); err != nil {
			return nil, err
		}
	}
	if err := t.forgetHookAnswers(id); err != nil {
		return nil, err
	}
	return hashes, t.MustChange(`DELETE FROM submissions WHERE id = ? AND form_id = ?`, id, form)
}

// SubmissionPurged reports whether a record with this instance ID was deleted for good, and whether it
// had the same content.
func (t *Tx) SubmissionPurged(form, instance, contentSHA string) (purged, same bool, err error) {
	var n, like int
	err = t.Row(`SELECT COUNT(*), COUNT(CASE WHEN content_sha256 = ? THEN 1 END) FROM submission_tombstones WHERE form_id = ? AND instance_id = ?`,
		[]any{contentSHA, form, instance}, &n, &like)
	return n > 0, like > 0, err
}

// inGroups calls fn with parts of ids that are short enough for one IN (...).
func inGroups(ids []string, fn func([]string) error) error {
	for group := range slices.Chunk(ids, 500) {
		if err := fn(group); err != nil {
			return err
		}
	}
	return nil
}
