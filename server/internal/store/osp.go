// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// Queries of the sync protocol (contracts/osp-v1.md): changes, packages and their chain. The queries
// about devices themselves are in devices.go.

// Change is the newest change to one object.
type Change struct {
	Kind    string
	Object  string
	Project string
	Account string
	Op      string // put or delete
	Seq     int64
}

// ChangeHead returns the number of the newest change.
func (t *Tx) ChangeHead() (int64, error) {
	var n int64
	err := t.Row(`SELECT COALESCE(MAX(value), 0) FROM counters WHERE name = 'change'`, nil, &n)
	return n, err
}

// NoteStart remembers that the server has started, and the newest change at this time.
func (t *Tx) NoteStart(id string) error {
	n, err := t.Next("server_start")
	if err != nil {
		return err
	}
	seq, err := t.ChangeHead()
	if err != nil {
		return err
	}
	_, err = t.Exec(`INSERT INTO server_starts (id, n, seq) VALUES (?, ?, ?)`, id, n, seq)
	return err
}

// LastChangeOf returns the highest number a change can have had before the start that followed this one, or
// can have now if none did. ErrNotFound means that there was no such start.
func (t *Tx) LastChangeOf(start string) (seq int64, err error) {
	return seq, t.Row(`SELECT COALESCE((SELECT x.seq FROM server_starts x WHERE x.n > s.n ORDER BY x.n LIMIT 1),
		(SELECT value FROM counters WHERE name = 'change'), 0) FROM server_starts s WHERE s.id = ?`, []any{start}, &seq)
}

// Reach is what a person's devices are told about: their own things, and those of these projects.
type Reach struct {
	Account  string
	Projects []string
}

// inProjects is a condition on a column with a project, which may be empty.
func (r Reach) inProjects(project string) (string, []any) {
	if len(r.Projects) == 0 {
		return project + ` = ''`, nil
	}
	return `(` + project + ` = '' OR ` + project + ` IN (` + In(len(r.Projects)) + `))`, Args(r.Projects)
}

// Changes lists changes after a number that concern this person, in order.
func (t *Tx) Changes(r Reach, after int64, limit int) ([]Change, error) {
	cond, args := r.inProjects("project_id")
	args = append(append([]any{after, r.Account}, args...), limit)
	var out []Change
	err := t.Rows(`SELECT kind, object_id, project_id, account_id, op, seq FROM changes WHERE seq > ? AND (account_id = ? OR account_id = '' AND `+cond+`) ORDER BY seq LIMIT ?`, args,
		func(scan func(...any) error) error {
			var c Change
			err := scan(&c.Kind, &c.Object, &c.Project, &c.Account, &c.Op, &c.Seq)
			out = append(out, c)
			return err
		})
	return out, err
}

// ChangedSince reports whether any object of these kinds changed after a number.
func (t *Tx) ChangedSince(after int64, kinds ...string) (bool, error) {
	var n int
	err := t.Row(`SELECT COUNT(*) FROM (SELECT 1 AS x FROM changes WHERE seq > ? AND kind IN (`+In(len(kinds))+`) LIMIT 1) c`,
		append([]any{after}, Args(kinds)...), &n)
	return n > 0, err
}

// MarkChanges remembers which change is the newest now.
func (t *Tx) MarkChanges(at int64) error {
	seq, err := t.ChangeHead()
	if err != nil {
		return err
	}
	_, err = t.Exec(`INSERT INTO change_marks (at, seq) VALUES (?, ?) ON CONFLICT (at) DO NOTHING`, at, seq)
	return err
}

// ForgetRemoved clears notes about objects removed before the given time, and returns the number up
// to which they are gone (0 when nothing is old enough). A device that has not heard of changes up
// to that number must start from the beginning.
func (t *Tx) ForgetRemoved(before int64) (int64, error) {
	var at, seq int64
	err := t.Row(`SELECT at, seq FROM change_marks WHERE at <= ? ORDER BY at DESC LIMIT 1`, []any{before}, &at, &seq)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := t.Exec(`DELETE FROM change_marks WHERE at < ?`, at); err != nil {
		return 0, err
	}
	_, err = t.Exec(`DELETE FROM changes WHERE seq <= ? AND op = 'delete'`, seq)
	return seq, err
}

// DeviceProject is the part of a project that devices see.
type DeviceProject struct {
	ID          string
	Name        string
	Description string
	Colour      string
	// Active is false for an archived or deleted project.
	Active bool
}

// DeviceProjects lists the projects with the given IDs, or all of them, by ID, including archived
// and deleted ones.
func (t *Tx) DeviceProjects(ids []string, all bool) ([]DeviceProject, error) {
	if !all && len(ids) == 0 {
		return nil, nil
	}
	q, args := `SELECT id, name, description, colour, CASE WHEN status = 'active' AND deleted_at IS NULL THEN 1 ELSE 0 END FROM projects`, []any(nil)
	if !all {
		q += ` WHERE id IN (` + In(len(ids)) + `)`
		args = Args(ids)
	}
	var out []DeviceProject
	err := t.Rows(q+` ORDER BY id`, args, func(scan func(...any) error) error {
		var p DeviceProject
		var active int
		err := scan(&p.ID, &p.Name, &p.Description, &p.Colour, &active)
		p.Active = active == 1
		out = append(out, p)
		return err
	})
	return out, err
}

// FormProjects tells which project each form belongs to.
func (t *Tx) FormProjects(ids []string) (map[string]string, error) {
	return t.owners(`SELECT id, project_id FROM forms WHERE id IN `, ids)
}

// ListProjects tells which project each shared list belongs to.
func (t *Tx) ListProjects(ids []string) (map[string]string, error) {
	return t.owners(`SELECT id, project_id FROM lists WHERE id IN `, ids)
}

// RowLists tells which shared list each row belongs to.
func (t *Tx) RowLists(ids []string) (map[string]string, error) {
	return t.owners(`SELECT id, list_id FROM entities WHERE id IN `, ids)
}

func (t *Tx) owners(query string, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	// In parts, so that a long list never meets the database's limit on arguments.
	for len(ids) > 0 {
		part := ids[:min(len(ids), 1000)]
		ids = ids[len(part):]
		err := t.Rows(query+`(`+In(len(part))+`)`, Args(part), func(scan func(...any) error) error {
			var id, owner string
			err := scan(&id, &owner)
			out[id] = owner
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// inOpenProject is a condition on submissions s.
const inOpenProject = `EXISTS (SELECT 1 FROM projects p WHERE p.id = s.project_id AND p.status = 'active' AND p.deleted_at IS NULL)`

// onDevices is a condition on submissions s: records that the devices of the person who sent them know. One
// that was deleted is gone for them, unless it was refused: that they still hear.
const onDevices = `(s.deleted_at IS NULL OR s.review = 'rejected')`

// RecordChanged tells the devices of the person who sent a record that something about it is new. Call it
// whenever anything that devices see of a record may have changed (data.DeviceItem).
func (t *Tx) RecordChanged(submission string) error {
	var account string
	var known bool
	err := t.Row(`SELECT COALESCE(s.account_id, ''), CASE WHEN `+onDevices+` THEN 1 ELSE 0 END FROM submissions s WHERE s.id = ?`, []any{submission}, &account, &known)
	switch {
	case err != nil:
		return err
	case account == "":
		// Without an account the change would go to everyone.
		return nil
	case !known:
		return t.Removed("submission", submission, "", account)
	}
	return t.Changed("submission", submission, "", account)
}

// RecordsChanged is RecordChanged for all records of a form, after a change to the form.
func (t *Tx) RecordsChanged(form string) error {
	const from = ` FROM submissions s WHERE s.form_id = ? AND s.account_id IS NOT NULL AND ` + onDevices
	var n, top int64
	if err := t.Row(`SELECT COUNT(*)`+from, []any{form}, &n); err != nil || n == 0 {
		return err
	}
	err := t.Row(`INSERT INTO counters (name, value) VALUES ('change', ?)
		ON CONFLICT (name) DO UPDATE SET value = counters.value + excluded.value RETURNING value`, []any{n}, &top)
	if err != nil {
		return err
	}
	// All in one statement: a form can have a hundred thousand records.
	_, err = t.Exec(`INSERT INTO changes (kind, object_id, project_id, account_id, op, seq)
		SELECT 'submission', s.id, '', s.account_id, 'put', CAST(? AS BIGINT) + ROW_NUMBER() OVER (ORDER BY s.id)`+from+`
		ON CONFLICT (kind, object_id) DO UPDATE SET project_id = excluded.project_id, account_id = excluded.account_id, op = excluded.op, seq = excluded.seq`,
		top-n, form)
	return err
}

// OwnSubmissions pages through the IDs of a person's own records in open projects, by ID.
func (t *Tx) OwnSubmissions(account, after string, limit int) ([]string, error) {
	var out []string
	err := t.Rows(`SELECT s.id FROM submissions s WHERE s.account_id = ? AND s.id > ? AND `+onDevices+` AND `+inOpenProject+` ORDER BY s.id LIMIT ?`,
		[]any{account, after, limit}, func(scan func(...any) error) error {
			var id string
			err := scan(&id)
			out = append(out, id)
			return err
		})
	return out, err
}

// OpenProjectOf returns the project of a record, unless it is closed. The record's form may have been
// deleted: the person who sent the record still hears what became of it.
func (t *Tx) OpenProjectOf(submission string) (project string, err error) {
	err = t.Row(`SELECT s.project_id FROM submissions s WHERE s.id = ? AND `+inOpenProject, []any{submission}, &project)
	return project, err
}

// DeviceMessage is a message as devices see it.
type DeviceMessage struct {
	ID    string
	Title string
	Body  string
	From  string
	At    int64
}

// DeviceMessages pages through the messages this person may read that were sent after a time, by ID.
// With only set, it returns just that message.
func (t *Tx) DeviceMessages(r Reach, since int64, after, only string, limit int) ([]DeviceMessage, error) {
	cond, args := r.inProjects("COALESCE(m.project_id, '')")
	cond += ` AND ` + messageFor + ` AND m.created_at > ? AND m.id > ?`
	args = append(args, r.Account, since, after)
	if only != "" {
		cond += ` AND m.id = ?`
		args = append(args, only)
	}
	var out []DeviceMessage
	err := t.Rows(`SELECT m.id, m.title, m.body, COALESCE(a.name, ''), m.created_at FROM messages m LEFT JOIN accounts a ON a.id = m.created_by
		WHERE `+cond+` ORDER BY m.id LIMIT ?`, append(args, limit), func(scan func(...any) error) error {
		var m DeviceMessage
		err := scan(&m.ID, &m.Title, &m.Body, &m.From, &m.At)
		out = append(out, m)
		return err
	})
	return out, err
}

// PackageKey names a package. A device chooses the IDs of its packages, so one counts only together with
// the device.
type PackageKey struct{ Device, ID string }

// Package is a signed package from a device, with its receipt once there is one.
type Package struct {
	ID          string
	Device      string
	Account     string
	Form        string
	Instance    string
	Manifest    string
	ManifestSHA string
	State       string // incomplete, complete, rejected
	Receipt     string
	Seq         int64
	Prev        string
	CreatedAt   int64
	UpdatedAt   int64
}

// PackageBlob is one sealed file of a package that has not fully arrived.
type PackageBlob struct {
	SHA     string
	Size    int64
	Have    int64
	Content bool
}

// Package returns a package.
func (t *Tx) Package(k PackageKey) (Package, error) {
	p := Package{ID: k.ID, Device: k.Device}
	err := t.Row(`SELECT account_id, form_id, instance_id, manifest, manifest_sha256, state, COALESCE(receipt, ''), seq, prev, created_at, updated_at
		FROM packages WHERE device_id = ? AND id = ?`, []any{k.Device, k.ID}, &p.Account, &p.Form, &p.Instance, &p.Manifest, &p.ManifestSHA, &p.State, &p.Receipt,
		&p.Seq, &p.Prev, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// CreatePackage saves a package that was announced and takes its place in the device's chain. An ID the
// device has used before gives ErrConflict.
func (t *Tx) CreatePackage(p Package, blobs []PackageBlob) error {
	if err := CheckIDs(p.ID, p.Form, p.Instance); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO packages (id, device_id, account_id, form_id, instance_id, manifest, manifest_sha256, state, seq, prev, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'incomplete', ?, ?, ?, ?)`,
		p.ID, p.Device, p.Account, p.Form, p.Instance, p.Manifest, p.ManifestSHA, p.Seq, p.Prev, p.CreatedAt, p.CreatedAt)
	if err != nil {
		return err
	}
	for _, b := range blobs {
		_, err := t.Exec(`INSERT INTO package_blobs (device_id, package_id, sha256, size, is_content) VALUES (?, ?, ?, ?, ?)`, p.Device, p.ID, b.SHA, b.Size, flag(b.Content))
		if err != nil {
			return err
		}
	}
	return t.link(p)
}

// link places a new package in its device's chain and counts what is missing or does not fit.
func (t *Tx) link(p Package) error {
	var top, gaps, breaks int64
	// The empty change locks the row, so that two packages arriving together are counted one by one.
	err := t.Row(`UPDATE devices SET chain_seq = chain_seq WHERE id = ? RETURNING chain_seq, chain_gaps, chain_breaks`, []any{p.Device}, &top, &gaps, &breaks)
	if err != nil {
		return err
	}
	var same, before, after int64
	err = t.Row(`SELECT COUNT(CASE WHEN seq = ? THEN 1 END),
			COUNT(CASE WHEN seq = ? AND manifest_sha256 <> ? THEN 1 END),
			COUNT(CASE WHEN seq = ? AND prev <> ? THEN 1 END)
		FROM packages WHERE device_id = ? AND seq BETWEEN ? AND ? AND id <> ?`,
		[]any{p.Seq, p.Seq - 1, p.Prev, p.Seq + 1, p.ManifestSHA, p.Device, p.Seq - 1, p.Seq + 1, p.ID}, &same, &before, &after)
	if err != nil {
		return err
	}
	switch {
	case p.Seq > top:
		gaps += p.Seq - top - 1
	case same == 0:
		gaps = max(0, gaps-1)
	}
	if same > 0 || before > 0 || after > 0 || p.Seq == 1 && p.Prev != "" {
		breaks++
	}
	if p.Seq > top {
		return t.MustChange(`UPDATE devices SET chain_seq = ?, chain_hash = ?, chain_gaps = ?, chain_breaks = ? WHERE id = ?`, p.Seq, p.ManifestSHA, gaps, breaks, p.Device)
	}
	return t.MustChange(`UPDATE devices SET chain_gaps = ?, chain_breaks = ? WHERE id = ?`, gaps, breaks, p.Device)
}

// PackageBlobs lists the files of a package that has not fully arrived, content first.
func (t *Tx) PackageBlobs(k PackageKey) ([]PackageBlob, error) {
	var out []PackageBlob
	err := t.Rows(`SELECT sha256, size, have, is_content FROM package_blobs WHERE device_id = ? AND package_id = ? ORDER BY is_content DESC, sha256`, []any{k.Device, k.ID},
		func(scan func(...any) error) error {
			var b PackageBlob
			var content int
			err := scan(&b.SHA, &b.Size, &b.Have, &content)
			b.Content = content == 1
			out = append(out, b)
			return err
		})
	return out, err
}

// BytesHeld is how much has arrived of a package that is not finished, of the one of the same device of which
// most has arrived, and of all that the device has not finished.
func (t *Tx) BytesHeld(k PackageKey) (own, most, all int64, err error) {
	err = t.Row(`SELECT CAST(COALESCE(MAX(CASE WHEN package_id = ? THEN here END), 0) AS BIGINT), CAST(COALESCE(MAX(here), 0) AS BIGINT), CAST(COALESCE(SUM(here), 0) AS BIGINT)
		FROM (SELECT package_id, SUM(have) AS here FROM package_blobs WHERE device_id = ? AND have > 0 GROUP BY package_id) p`,
		[]any{k.ID, k.Device}, &own, &most, &all)
	return own, most, all, err
}

// SetHave notes how much of a file has safely arrived.
func (t *Tx) SetHave(k PackageKey, sha string, have, at int64) error {
	if err := t.MustChange(`UPDATE package_blobs SET have = ? WHERE device_id = ? AND package_id = ? AND sha256 = ?`, have, k.Device, k.ID, sha); err != nil {
		return err
	}
	return t.MustChange(`UPDATE packages SET updated_at = ? WHERE device_id = ? AND id = ? AND state = 'incomplete'`, at, k.Device, k.ID)
}

// FinishPackage saves the receipt of a package, which never changes after that.
func (t *Tx) FinishPackage(k PackageKey, state, receipt string, at int64) error {
	err := t.MustChange(`UPDATE packages SET state = ?, receipt = ?, updated_at = ? WHERE device_id = ? AND id = ? AND state = 'incomplete'`, state, receipt, at, k.Device, k.ID)
	if err != nil {
		return err
	}
	_, err = t.Exec(`DELETE FROM package_blobs WHERE device_id = ? AND package_id = ?`, k.Device, k.ID)
	return err
}

// Arriving counts the packages of which only a part has arrived. since is when the oldest of them began.
func (t *Tx) Arriving() (packages, since int64, err error) {
	err = t.Row(`SELECT COUNT(*), COALESCE(MIN(created_at), 0) FROM packages WHERE state = 'incomplete'`, nil, &packages, &since)
	return packages, since, err
}

// StalePackages lists incomplete packages with partly received files that nothing was added to since
// the given time.
func (t *Tx) StalePackages(before int64, limit int) ([]PackageKey, error) {
	var out []PackageKey
	err := t.Rows(`SELECT device_id, id FROM packages p WHERE state = 'incomplete' AND updated_at < ?
		AND EXISTS (SELECT 1 FROM package_blobs b WHERE b.device_id = p.device_id AND b.package_id = p.id AND b.have > 0) ORDER BY updated_at LIMIT ?`,
		[]any{before, limit}, func(scan func(...any) error) error {
			var k PackageKey
			err := scan(&k.Device, &k.ID)
			out = append(out, k)
			return err
		})
	return out, err
}

// ForgetPartFiles notes that the partly received files of a package are gone. The package itself
// stays: it shows that a record was announced, and the device can still send it.
func (t *Tx) ForgetPartFiles(k PackageKey) error {
	_, err := t.Exec(`UPDATE package_blobs SET have = 0 WHERE device_id = ? AND package_id = ?`, k.Device, k.ID)
	return err
}

// HadRole reports whether a person has, or ever had, a role that opens this project: also one that has
// expired or was taken away, and also when the project was deleted since.
func (t *Tx) HadRole(account, project string) (bool, error) {
	gs, err := t.grants(`g.account_id = ? AND (g.project_id IS NULL OR g.project_id = ?)`, account, project)
	if err != nil {
		return false, err
	}
	for _, g := range gs {
		if slices.Contains(g.Caps, authz.ProjectRead) {
			return true, nil
		}
	}
	var taken []string
	err = t.Rows(`SELECT details FROM audit_log WHERE object_kind = 'account' AND object_id = ? AND action = 'role.taken' AND project_id IN (?, '')`,
		[]any{account, project}, func(scan func(...any) error) error {
			var details string
			err := scan(&details)
			taken = append(taken, details)
			return err
		})
	if err != nil {
		return false, err
	}
	for _, details := range taken {
		var d struct {
			Role string `json:"role"`
		}
		if err := json.Unmarshal([]byte(details), &d); err != nil {
			return false, err
		}
		r, err := t.Role(d.Role)
		if errors.Is(err, ErrNotFound) || err == nil && slices.Contains(r.Caps, authz.ProjectRead) {
			// A role deleted since then may have opened the project.
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
	return false, nil
}
