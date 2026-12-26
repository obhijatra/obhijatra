// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// ActiveDevices counts a person's connected devices.
func (t *Tx) ActiveDevices(account string) (int, error) {
	var n int
	err := t.Row(`SELECT COUNT(*) FROM devices WHERE account_id = ? AND status = 'active'`, []any{account}, &n)
	return n, err
}

// ActiveDeviceIDs lists all connected devices.
func (t *Tx) ActiveDeviceIDs() ([]string, error) {
	var out []string
	err := t.Rows(`SELECT id FROM devices WHERE status = 'active' ORDER BY id`, nil, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// BrowsersElsewhere lists the browsers that were connected while the server had another host than this.
func (t *Tx) BrowsersElsewhere(host string) ([]Device, error) {
	return t.devices(`d.platform = 'web' AND d.host <> '' AND d.host <> ? ORDER BY d.id`, host)
}

// Device is a phone or browser connected to one person's account.
type Device struct {
	ID         string
	Account    string
	Platform   string
	Model      string
	OS         string
	App        string
	RequestKID string
	RequestJWK json.RawMessage
	RecordKID  string
	RecordJWK  json.RawMessage
	Status     string // active or revoked
	EnrolHash  string
	// SignKID is the key the server signs with for this device.
	SignKID string
	// Host is where the server was reached when the device was connected, or empty if that is not known.
	Host       string
	EnrolledAt int64
	LastSeenAt int64
	RevokedAt  int64
	// RefuseRecords is set for a revoked device whose records must not be taken any more.
	RefuseRecords bool
	// Checkin is what the device last said about itself (contracts/osp-v1.md, section 6).
	Checkin   Checkin
	ClockSkew int64
	// ChainSeq is the highest package number seen. ChainGaps counts numbers below it that have not
	// arrived; ChainBreaks counts numbers used twice or not following the one before.
	ChainSeq    int64
	ChainGaps   int64
	ChainBreaks int64
	// AccountName is filled when listing.
	AccountName string
}

// Checkin is a device's report about itself.
type Checkin struct {
	At           int64 `json:"at"`
	Unsent       int64 `json:"unsent"`
	OldestUnsent int64 `json:"oldest_unsent"`
	Drafts       int64 `json:"drafts"`
	FreeBytes    int64 `json:"free_bytes"`
}

const deviceCols = `d.id, d.account_id, d.platform, d.model, d.os, d.app, d.request_kid, d.request_jwk, d.record_kid, d.record_jwk,
	d.status, d.enrol_hash, d.sign_kid, d.host, d.enrolled_at, COALESCE(d.last_seen_at, 0), COALESCE(d.revoked_at, 0), COALESCE(d.checkin, '{}'),
	d.clock_skew, d.chain_seq, d.chain_gaps, d.chain_breaks, d.refuse_records, a.name`

func scanDevice(scan func(...any) error) (Device, error) {
	var d Device
	var request, record, checkin string
	err := scan(&d.ID, &d.Account, &d.Platform, &d.Model, &d.OS, &d.App, &d.RequestKID, &request, &d.RecordKID, &record,
		&d.Status, &d.EnrolHash, &d.SignKID, &d.Host, &d.EnrolledAt, &d.LastSeenAt, &d.RevokedAt, &checkin,
		&d.ClockSkew, &d.ChainSeq, &d.ChainGaps, &d.ChainBreaks, &d.RefuseRecords, &d.AccountName)
	if err != nil {
		return d, wrap(err)
	}
	d.RequestJWK, d.RecordJWK = json.RawMessage(request), json.RawMessage(record)
	return d, json.Unmarshal([]byte(checkin), &d.Checkin)
}

func (t *Tx) devices(rest string, args ...any) ([]Device, error) {
	out := []Device{}
	err := t.Rows(`SELECT `+deviceCols+` FROM devices d JOIN accounts a ON a.id = d.account_id WHERE `+rest, args,
		func(scan func(...any) error) error {
			d, err := scanDevice(scan)
			out = append(out, d)
			return err
		})
	return out, err
}

func (t *Tx) oneDevice(where string, arg any) (Device, error) {
	ds, err := t.devices(where, arg)
	if err != nil {
		return Device{}, err
	}
	if len(ds) == 0 {
		return Device{}, ErrNotFound
	}
	return ds[0], nil
}

// CreateDevice connects a device. A key that another device uses gives ErrConflict.
func (t *Tx) CreateDevice(d Device) error {
	j := t.kind.JSONParam()
	_, err := t.Exec(`INSERT INTO devices (id, account_id, platform, model, os, app, request_kid, request_jwk, record_kid, record_jwk, enrol_hash, sign_kid, host, enrolled_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, `+j+`, ?, `+j+`, ?, ?, ?, ?)`,
		d.ID, d.Account, d.Platform, d.Model, d.OS, d.App, d.RequestKID, string(d.RequestJWK), d.RecordKID, string(d.RecordJWK), d.EnrolHash, d.SignKID, d.Host, d.EnrolledAt)
	return err
}

// Device returns a device by ID.
func (t *Tx) Device(id string) (Device, error) { return t.oneDevice(`d.id = ?`, id) }

// DeviceByKey returns the device whose requests are signed with the given key.
func (t *Tx) DeviceByKey(kid string) (Device, error) { return t.oneDevice(`d.request_kid = ?`, kid) }

// TouchDevice notes when a device was last heard from and how far its clock is off.
func (t *Tx) TouchDevice(id string, at, skew int64) error {
	return t.MustChange(`UPDATE devices SET last_seen_at = ?, clock_skew = ? WHERE id = ?`, at, skew, id)
}

// SetSignKey notes that a device trusts another key of the server from now on.
func (t *Tx) SetSignKey(id, kid string) error {
	return t.MustChange(`UPDATE devices SET sign_kid = ? WHERE id = ?`, kid, id)
}

// CheckIn saves a device's report about itself. An empty app or os leaves the one known before.
func (t *Tx) CheckIn(id, app, os string, c Checkin) error {
	return t.MustChange(`UPDATE devices SET last_seen_at = ?, checkin = `+t.kind.JSONParam()+`,
		app = CASE WHEN CAST(? AS TEXT) = '' THEN app ELSE ? END, os = CASE WHEN CAST(? AS TEXT) = '' THEN os ELSE ? END WHERE id = ?`,
		c.At, JSON(c), app, app, os, os, id)
}

// RevokeDevice cuts a device off for good and drops the commands it has not carried out, except an
// order to wipe itself, which it still hears. It gives ErrNotFound when the device is not active.
func (t *Tx) RevokeDevice(id string, at int64) error {
	if err := t.MustChange(`UPDATE devices SET status = 'revoked', revoked_at = ? WHERE id = ? AND status = 'active'`, at, id); err != nil {
		return err
	}
	_, err := t.Exec(`UPDATE device_commands SET finished_at = ?, result = 'cancelled' WHERE device_id = ? AND type <> 'wipe' AND finished_at IS NULL`, at, id)
	return err
}

// RefuseRecords says whether the records that a revoked device still sends are refused.
func (t *Tx) RefuseRecords(id string, refuse bool) error {
	return t.MustChange(`UPDATE devices SET refuse_records = ? WHERE id = ? AND status = 'revoked'`, flag(refuse), id)
}

// DeviceQuery selects devices for display, newest first.
type DeviceQuery struct {
	Account string
	Status  string
	// Text is part of the person's name or of what the device calls itself.
	Text string
	// Before is the ID of the last device of the page before.
	Before string
	Limit  int
}

func (q DeviceQuery) where() (string, []any) {
	where, args := "1 = 1", []any{}
	add := func(cond string, v any) { where += " AND " + cond; args = append(args, v) }
	if q.Account != "" {
		add("d.account_id = ?", q.Account)
	}
	if q.Status != "" {
		add("d.status = ?", q.Status)
	}
	if q.Text != "" {
		like := "%" + likeEscapes.Replace(q.Text) + "%"
		add(`(lower(a.name) LIKE lower(CAST(? AS TEXT)) ESCAPE '\' OR lower(d.model) LIKE lower(CAST(? AS TEXT)) ESCAPE '\')`, like)
		args = append(args, like)
	}
	if q.Before != "" {
		add("d.id < ?", q.Before)
	}
	return where, args
}

// Devices lists devices the scope allows: every device for a capability on the whole site, those of
// people with a role in the project for a project. A row limit on the project role narrows the
// people: "own" to the person asking, "match" to people with the same property.
//
// A role that has ended by now still counts while the person has no other, so that the project can stop
// the phone of somebody who has left. Once they work elsewhere, the phone holds what is not its concern.
func (t *Tx) Devices(s authz.Scope, now int64, q DeviceQuery) ([]Device, error) {
	if !s.OK() {
		return nil, authz.ErrDenied
	}
	where, args := q.where()
	if p := s.Project(); p != "" {
		where += ` AND EXISTS (SELECT 1 FROM grants g WHERE g.account_id = d.account_id AND g.project_id = ? AND (g.expires_at IS NULL OR g.expires_at > ?
			OR NOT EXISTS (SELECT 1 FROM grants o LEFT JOIN projects p ON p.id = o.project_id
				WHERE o.account_id = d.account_id AND p.deleted_at IS NULL AND (o.expires_at IS NULL OR o.expires_at > ?))))`
		args = append(args, p, now, now)
	}
	if limit, more := t.peopleLimit(s); limit != "" {
		where += " AND " + limit
		args = append(args, more...)
	}
	return t.devices(where+` ORDER BY d.id DESC LIMIT ?`, append(args, q.Limit)...)
}

// peopleLimit turns the row limits of a scope into a condition on accounts a.
func (t *Tx) peopleLimit(s authz.Scope) (string, []any) {
	if len(s.Rows()) == 0 {
		return "", nil
	}
	var conds []string
	var args []any
	for _, r := range s.Rows() {
		switch r.Kind {
		case "own":
			conds = append(conds, "a.id = ?")
			args = append(args, s.Who().Account)
		case "match":
			if v := s.Who().Properties[r.Property]; v != "" {
				text, path := t.kind.JSONText("a.properties", r.Property)
				conds = append(conds, t.kind.Composed(text)+" = ?")
				args = append(args, path, norm.NFC.String(v))
			}
		}
	}
	if len(conds) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(conds, " OR ") + ")", args
}

// WithinLimit reports whether the row limits of a scope cover a person, as they do for the lists of
// devices and messages.
func (t *Tx) WithinLimit(s authz.Scope, account string) (bool, error) {
	if !s.OK() {
		return false, nil
	}
	q, args := `SELECT COUNT(*) FROM accounts a WHERE a.id = ?`, []any{account}
	if limit, more := t.peopleLimit(s); limit != "" {
		q += " AND " + limit
		args = append(args, more...)
	}
	var n int
	err := t.Row(q, args, &n)
	return n > 0, err
}

// DevicesOf lists the devices of one person, newest first, without looking at rights: the caller is
// that person.
func (t *Tx) DevicesOf(account string) ([]Device, error) {
	return t.devices(`d.account_id = ? ORDER BY d.id DESC LIMIT 200`, account)
}

// DeviceIn returns one device if the scope allows it; the same rules as Devices.
func (t *Tx) DeviceIn(s authz.Scope, now int64, id string) (Device, error) {
	d, err := t.Device(id)
	if err != nil {
		return d, err
	}
	ds, err := t.Devices(s, now, DeviceQuery{Account: d.Account, Limit: 1})
	if err == nil && len(ds) == 0 {
		err = ErrNotFound
	}
	return d, err
}

// UnfinishedPackages counts, per device, the packages that were announced but have not fully arrived.
func (t *Tx) UnfinishedPackages(devices []string) (map[string]int64, error) {
	return t.countPackages(devices, `state = 'incomplete'`)
}

// RefusedPackages counts, per device, the packages that were refused for good since a time.
func (t *Tx) RefusedPackages(devices []string, since int64) (map[string]int64, error) {
	return t.countPackages(devices, `state = 'rejected' AND updated_at >= ?`, since)
}

func (t *Tx) countPackages(devices []string, where string, args ...any) (map[string]int64, error) {
	out := map[string]int64{}
	if len(devices) == 0 {
		return out, nil
	}
	err := t.Rows(`SELECT device_id, COUNT(*) FROM packages WHERE device_id IN (`+In(len(devices))+`) AND `+where+` GROUP BY device_id`,
		append(Args(devices), args...), func(scan func(...any) error) error {
			var d string
			var n int64
			err := scan(&d, &n)
			out[d] = n
			return err
		})
	return out, err
}

// Command is an order to a device.
type Command struct {
	ID          string
	Device      string
	Type        string // lock, wipe, resend
	Payload     json.RawMessage
	CreatedAt   int64
	CreatedBy   string
	DeliveredAt int64
	FinishedAt  int64
	Result      string
}

const commandCols = `id, device_id, type, payload, created_at, COALESCE(created_by, ''), COALESCE(delivered_at, 0), COALESCE(finished_at, 0), COALESCE(result, '')`

func (t *Tx) commands(rest string, args ...any) ([]Command, error) {
	out := []Command{}
	err := t.Rows(`SELECT `+commandCols+` FROM device_commands WHERE `+rest, args, func(scan func(...any) error) error {
		var c Command
		var payload string
		err := scan(&c.ID, &c.Device, &c.Type, &payload, &c.CreatedAt, &c.CreatedBy, &c.DeliveredAt, &c.FinishedAt, &c.Result)
		c.Payload = json.RawMessage(payload)
		out = append(out, c)
		return err
	})
	return out, err
}

// ReplaceCommand saves an order for a device, in place of one of the same type that still waits.
func (t *Tx) ReplaceCommand(c Command) error {
	_, err := t.Exec(`UPDATE device_commands SET finished_at = ?, result = 'replaced' WHERE device_id = ? AND type = ? AND finished_at IS NULL`,
		c.CreatedAt, c.Device, c.Type)
	if err != nil {
		return err
	}
	_, err = t.Exec(`INSERT INTO device_commands (id, device_id, type, payload, created_at, created_by) VALUES (?, ?, ?, `+t.kind.JSONParam()+`, ?, ?)`,
		c.ID, c.Device, c.Type, string(c.Payload), c.CreatedAt, null(c.CreatedBy))
	return err
}

// PendingCommands lists the orders a device has not reported on, oldest first.
func (t *Tx) PendingCommands(device string) ([]Command, error) {
	return t.commands(`device_id = ? AND finished_at IS NULL ORDER BY id`, device)
}

// CommandDelivered notes when an order was first handed to its device.
func (t *Tx) CommandDelivered(id string, at int64) error {
	_, err := t.Exec(`UPDATE device_commands SET delivered_at = ? WHERE id = ? AND delivered_at IS NULL`, at, id)
	return err
}

// Command returns an order to a device.
func (t *Tx) Command(device, id string) (Command, error) {
	cs, err := t.commands(`device_id = ? AND id = ?`, device, id)
	if err == nil && len(cs) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Command{}, err
	}
	return cs[0], nil
}

// FinishCommand saves what a device said about an order. ErrNotFound covers an order of another
// device and one that is already finished.
func (t *Tx) FinishCommand(device, id, result string, at int64) (Command, error) {
	n, err := t.Exec(`UPDATE device_commands SET finished_at = ?, delivered_at = COALESCE(delivered_at, ?), result = ?
		WHERE id = ? AND device_id = ? AND finished_at IS NULL`, at, at, result, id, device)
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Command{}, err
	}
	return t.Command(device, id)
}

// LatestCommands returns up to n newest orders for each of the devices, newest first.
func (t *Tx) LatestCommands(devices []string, n int) (map[string][]Command, error) {
	out := map[string][]Command{}
	if len(devices) == 0 {
		return out, nil
	}
	cs, err := t.commands(`id IN (SELECT x.id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY device_id ORDER BY id DESC) AS n
		FROM device_commands WHERE device_id IN (`+In(len(devices))+`)) x WHERE x.n <= ?) ORDER BY id DESC`, append(Args(devices), n)...)
	for _, c := range cs {
		out[c.Device] = append(out[c.Device], c)
	}
	return out, err
}
