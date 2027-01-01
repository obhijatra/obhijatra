// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "encoding/json"

// PublicLink is a link by which people without an account fill in a form (contracts/public-v1.md).
type PublicLink struct {
	ID      string
	Project string
	Form    string
	Name    string
	// Hash is the keyed hash of the token, and Token the token itself, encrypted. Both are empty for links for
	// single persons: there each LinkPerson has its own.
	Hash          string
	Token         []byte
	Settings      json.RawMessage
	Status        string // active, paused or revoked
	Records       int64
	LastRecordAt  int64
	CreatedAt     int64
	CreatedBy     string
	UpdatedAt     int64
	RevokedAt     int64
	CreatedByName string
	// People and Answered are filled only by PublicLinks and CountedPublicLink.
	People, Answered int64
}

const (
	linkCols = `l.id, l.project_id, l.form_id, l.name, COALESCE(l.hash, ''), l.token, l.settings, l.status, l.records, l.last_record_at,
	l.created_at, COALESCE(l.created_by, ''), l.updated_at, l.revoked_at, COALESCE(a.name, '')`
	// With 50,000 persons this takes longer than everything else that a visitor asks for, so it is only for the office.
	linkCounts = `(SELECT COUNT(*) FROM link_people p WHERE p.link_id = l.id), (SELECT COUNT(*) FROM link_people p WHERE p.link_id = l.id AND p.answered_at > 0)`
	linkNone   = `0, 0`
)

func (t *Tx) publicLinks(counts, rest string, args ...any) ([]PublicLink, error) {
	out := []PublicLink{}
	err := t.Rows(`SELECT `+linkCols+`, `+counts+` FROM public_links l LEFT JOIN accounts a ON a.id = l.created_by WHERE `+rest, args, func(scan func(...any) error) error {
		var l PublicLink
		var settings string
		err := scan(&l.ID, &l.Project, &l.Form, &l.Name, &l.Hash, &l.Token, &settings, &l.Status, &l.Records, &l.LastRecordAt,
			&l.CreatedAt, &l.CreatedBy, &l.UpdatedAt, &l.RevokedAt, &l.CreatedByName, &l.People, &l.Answered)
		l.Settings = json.RawMessage(settings)
		out = append(out, l)
		return err
	})
	return out, err
}

func (t *Tx) onePublicLink(counts, rest string, args ...any) (PublicLink, error) {
	ls, err := t.publicLinks(counts, rest, args...)
	if err != nil {
		return PublicLink{}, err
	}
	if len(ls) == 0 {
		return PublicLink{}, ErrNotFound
	}
	return ls[0], nil
}

// PublicLink returns a link by its ID.
func (t *Tx) PublicLink(id string) (PublicLink, error) {
	return t.onePublicLink(linkNone, `l.id = ?`, id)
}

// CountedPublicLink returns a link by its ID and how many persons it has.
func (t *Tx) CountedPublicLink(id string) (PublicLink, error) {
	return t.onePublicLink(linkCounts, `l.id = ?`, id)
}

// PublicLinkByHash returns the link whose token has this hash.
func (t *Tx) PublicLinkByHash(hash string) (PublicLink, error) {
	return t.onePublicLink(linkNone, `l.hash = ?`, hash)
}

// PublicLinks lists the links of a form, newest first.
func (t *Tx) PublicLinks(form string) ([]PublicLink, error) {
	return t.publicLinks(linkCounts, `l.form_id = ? ORDER BY l.id DESC`, form)
}

// ListHasLinks says whether a link that was not revoked is for the single persons of this list. One to a form that was
// deleted opens nothing any more.
func (t *Tx) ListHasLinks(l List) (bool, error) {
	text, path := t.kind.JSONText("l.settings", "list")
	return t.exists(`SELECT 1 FROM public_links l JOIN forms f ON f.id = l.form_id
		WHERE l.project_id = ? AND l.status <> 'revoked' AND f.deleted_at IS NULL AND `+text+` = ?`, l.Project, path, l.ID)
}

// LivePublicLinks counts the links of a form that were not revoked.
func (t *Tx) LivePublicLinks(form string) (n int, err error) {
	return n, t.Row(`SELECT COUNT(*) FROM public_links WHERE form_id = ? AND status <> 'revoked'`, []any{form}, &n)
}

// CreatePublicLink saves a new link.
func (t *Tx) CreatePublicLink(l PublicLink) error {
	_, err := t.Exec(`INSERT INTO public_links (id, project_id, form_id, name, hash, token, settings, status, created_at, created_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?, ?)`,
		l.ID, l.Project, l.Form, l.Name, null(l.Hash), l.Token, string(l.Settings), l.Status, l.CreatedAt, null(l.CreatedBy), l.UpdatedAt)
	return err
}

// SavePublicLink saves what a person can change about a link.
func (t *Tx) SavePublicLink(l PublicLink) error {
	return t.MustChange(`UPDATE public_links SET name = ?, settings = `+t.kind.JSONParam()+`, status = ?, updated_at = ?, revoked_at = ? WHERE id = ?`,
		l.Name, string(l.Settings), l.Status, l.UpdatedAt, l.RevokedAt, l.ID)
}

// LockPublicLink makes everyone else who sends a record by this link wait until this transaction ends, so
// that its limits hold.
func (t *Tx) LockPublicLink(id string) error {
	return t.MustChange(`UPDATE public_links SET records = records WHERE id = ?`, id)
}

// CountLinkRecord counts a record that came by a link.
func (t *Tx) CountLinkRecord(id string, at int64) error {
	return t.MustChange(`UPDATE public_links SET records = records + 1, last_record_at = ? WHERE id = ?`, at, id)
}

// LinkPerson is the link of a single person: a row of the shared list for which the link was made.
type LinkPerson struct {
	ID    string
	Link  string
	Row   string // Entity.Key
	Hash  string
	Token []byte
	// Submission is the record that came, empty until then.
	Submission string
	AnsweredAt int64
	CreatedAt  int64
}

const linkPersonCols = `p.id, p.link_id, p.row_key, p.hash, p.token, p.submission_id, p.answered_at, p.created_at`

func scanLinkPerson(scan func(...any) error) (p LinkPerson, err error) {
	return p, scan(&p.ID, &p.Link, &p.Row, &p.Hash, &p.Token, &p.Submission, &p.AnsweredAt, &p.CreatedAt)
}

func (t *Tx) linkPeople(rest string, args ...any) ([]LinkPerson, error) {
	out := []LinkPerson{}
	err := t.Rows(`SELECT `+linkPersonCols+` FROM link_people p WHERE `+rest, args, func(scan func(...any) error) error {
		p, err := scanLinkPerson(scan)
		out = append(out, p)
		return err
	})
	return out, err
}

func (t *Tx) oneLinkPerson(rest string, args ...any) (LinkPerson, error) {
	ps, err := t.linkPeople(rest, args...)
	if err != nil {
		return LinkPerson{}, err
	}
	if len(ps) == 0 {
		return LinkPerson{}, ErrNotFound
	}
	return ps[0], nil
}

// LinkPerson returns the link of a single person by its ID.
func (t *Tx) LinkPerson(id string) (LinkPerson, error) { return t.oneLinkPerson(`p.id = ?`, id) }

// LinkPersonByHash returns the link of a single person whose token has this hash.
func (t *Tx) LinkPersonByHash(hash string) (LinkPerson, error) {
	return t.oneLinkPerson(`p.hash = ?`, hash)
}

// LinkPeople pages through the links of single persons in the order in which they were made. state is
// "answered", "waiting" or empty for all.
func (t *Tx) LinkPeople(link, state, after string, limit int) ([]LinkPerson, error) {
	where := `p.link_id = ? AND p.id > ?`
	switch state {
	case "answered":
		where += ` AND p.answered_at > 0`
	case "waiting":
		where += ` AND p.answered_at = 0`
	}
	return t.linkPeople(where+` ORDER BY p.id LIMIT ?`, link, after, limit)
}

// AddLinkPerson saves the link of a single person. One that the row has already gives ErrConflict.
func (t *Tx) AddLinkPerson(p LinkPerson) error {
	_, err := t.Exec(`INSERT INTO link_people (id, link_id, row_key, hash, token, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		p.ID, p.Link, p.Row, p.Hash, p.Token, p.CreatedAt)
	return err
}

// RowsWithoutLink lists rows of a list, by their keys, that have no link of their own yet, in a fixed order.
func (t *Tx) RowsWithoutLink(link, list string, limit int) (keys []string, err error) {
	return t.hashes(`SELECT e.id FROM entities e WHERE e.list_id = ? AND e.deleted_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM link_people p WHERE p.link_id = ? AND p.row_key = e.id) ORDER BY e.sort, e.id LIMIT ?`, list, link, limit)
}

// CountLinkPeople says how many single persons have a link.
func (t *Tx) CountLinkPeople(link string) (n int, err error) {
	return n, t.Row(`SELECT COUNT(*) FROM link_people WHERE link_id = ?`, []any{link}, &n)
}

// AnswerLinkPerson notes the record that a single person has sent.
func (t *Tx) AnswerLinkPerson(id, submission string, at int64) error {
	if err := t.MustChange(`UPDATE link_people SET submission_id = ?, answered_at = ? WHERE id = ?`, submission, at, id); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO link_answers (submission_id, person_id) VALUES (?, ?)`, submission, id)
	return err
}

// LetAnswerAgain lets a single person send another record.
func (t *Tx) LetAnswerAgain(id string) error {
	return t.MustChange(`UPDATE link_people SET submission_id = '', answered_at = 0 WHERE id = ?`, id)
}

// RenewLinkPerson gives a single person another token; the one before stops working.
func (t *Tx) RenewLinkPerson(id, hash string, token []byte) error {
	return t.MustChange(`UPDATE link_people SET hash = ?, token = ? WHERE id = ?`, hash, token, id)
}

// LinkPersonOf returns the single person who sent a record, or ErrNotFound.
func (t *Tx) LinkPersonOf(submission string) (LinkPerson, error) {
	return t.oneLinkPerson(`p.id = (SELECT person_id FROM link_answers WHERE submission_id = ?)`, submission)
}
