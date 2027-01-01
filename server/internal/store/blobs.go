// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "strings"

// blobRefs lists every column that names a stored file. A new table that refers to stored files must
// be added here, or its files could be taken for left-overs; a test compares this with the tables.
var blobRefs = []struct{ table, column string }{
	{"form_versions", "xform_sha256"},
	{"form_versions", "source_sha256"},
	{"form_files", "sha256"},
	{"submission_files", "sha256"},
	{"package_blobs", "sha256"},
	{"live_pictures", "sha256"},
}

// noBlobRefs is a condition that is true when no form, record or package refers to a file. sha is the
// column with its hash.
func noBlobRefs(sha string) string {
	var b strings.Builder
	for _, r := range blobRefs {
		b.WriteString(" AND NOT EXISTS (SELECT 1 FROM " + r.table + " WHERE " + r.table + "." + r.column + " = " + sha + ")")
	}
	return b.String()
}

// KeepBlob notes that a stored file is in use. The caller must check afterwards, in the same
// transaction, that the file is still there: a file is only deleted inside a transaction, and only
// one of those writes at a time, so one of the two always sees what the other did.
func (t *Tx) KeepBlob(sha string, size, at int64) error {
	_, err := t.Exec(`INSERT INTO blobs (sha256, size, created_at) VALUES (?, ?, ?)
		ON CONFLICT (sha256) DO UPDATE SET size = excluded.size, unused_since = NULL`, sha, size, at)
	return err
}

// NoteBlobs records files that were just stored and that nothing refers to yet. If nothing does so
// within a day, they are removed. For a file that was here already and is not used, the day begins anew.
func (t *Tx) NoteBlobs(sizes map[string]int64, at int64) error {
	for sha, size := range sizes {
		_, err := t.Exec(`INSERT INTO blobs (sha256, size, created_at, unused_since) VALUES (?, ?, ?, ?)
			ON CONFLICT (sha256) DO UPDATE SET unused_since = excluded.unused_since WHERE blobs.unused_since IS NOT NULL`, sha, size, at, at)
		if err != nil {
			return err
		}
	}
	return nil
}

// ReleaseBlob marks a stored file as unused since at, if nothing refers to it, and reports whether
// that is so. Then its content may be deleted before the transaction ends, followed by ForgetBlob.
func (t *Tx) ReleaseBlob(sha string, at int64) (free bool, err error) {
	n, err := t.Exec(`UPDATE blobs SET unused_since = ? WHERE sha256 = ?
		AND NOT EXISTS (SELECT 1 FROM form_uploads u WHERE u.sha256 = blobs.sha256)`+noBlobRefs("blobs.sha256"), at, sha)
	if err != nil || n > 0 {
		return n > 0, err
	}
	_, err = t.Exec(`UPDATE blobs SET unused_since = NULL WHERE sha256 = ? AND unused_since IS NOT NULL`, sha)
	return false, err
}

// UnusedBlobs lists files that were marked as unused before a time.
func (t *Tx) UnusedBlobs(before int64, limit int) ([]string, error) {
	return t.hashes(`SELECT sha256 FROM blobs WHERE unused_since < ? ORDER BY unused_since, sha256 LIMIT ?`, before, limit)
}

// ForgetBlob removes the entry of a file whose content is gone.
func (t *Tx) ForgetBlob(sha string) error {
	_, err := t.Exec(`DELETE FROM blobs WHERE sha256 = ?`, sha)
	return err
}

// BlobsAfter lists files that the database knows, in the order of their hashes.
func (t *Tx) BlobsAfter(sha string, limit int) ([]string, error) {
	return t.hashes(`SELECT sha256 FROM blobs WHERE sha256 > ? ORDER BY sha256 LIMIT ?`, sha, limit)
}

// KnownBlobs returns those of the hashes that the database knows.
func (t *Tx) KnownBlobs(sha []string) ([]string, error) {
	if len(sha) == 0 {
		return nil, nil
	}
	return t.hashes(`SELECT sha256 FROM blobs WHERE sha256 IN (`+In(len(sha))+`)`, Args(sha)...)
}

func (t *Tx) hashes(query string, args ...any) ([]string, error) {
	var out []string
	err := t.Rows(query, args, func(scan func(...any) error) error {
		var sha string
		err := scan(&sha)
		out = append(out, sha)
		return err
	})
	return out, err
}

// BlobBytes is how much room all files that the database knows take, without encryption.
func (t *Tx) BlobBytes() (files, bytes int64, err error) {
	err = t.Row(`SELECT COUNT(*), CAST(COALESCE(SUM(size), 0) AS `+t.kind.translate("{int}")+`) FROM blobs`, nil, &files, &bytes)
	return files, bytes, err
}

// Size is how much room the database takes.
func (t *Tx) Size() (bytes int64, err error) {
	q := `SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`
	if t.kind == Postgres {
		q = `SELECT pg_database_size(current_database())`
	}
	err = t.Row(q, nil, &bytes)
	return bytes, err
}
