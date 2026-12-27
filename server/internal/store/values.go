// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
)

// JSON returns v as JSON text for a JSON column.
func JSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic("value cannot be stored as JSON: " + err.Error())
	}
	if string(b) == "null" {
		return "[]"
	}
	return string(b)
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

func orEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// Setting reads a site setting into out. A setting that was never saved leaves out unchanged.
func (t *Tx) Setting(key string, out any) error {
	var v string
	switch err := t.Row(`SELECT value FROM settings WHERE key = ?`, []any{key}, &v); err {
	case nil:
		return json.Unmarshal([]byte(v), out)
	case ErrNotFound:
		return nil
	default:
		return err
	}
}

// PutSetting saves a site setting.
func (t *Tx) PutSetting(key string, value any, now int64) error {
	_, err := t.Exec(`INSERT INTO settings (key, value, updated_at) VALUES (?, `+t.kind.JSONParam()+`, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, JSON(value), now)
	return err
}

// SiteKey is one of the server's own key pairs. Secret is encrypted.
type SiteKey struct {
	KID       string
	Purpose   string
	Public    string
	Secret    []byte
	CreatedAt int64
	RetiredAt int64
}

// SiteKeys lists the server's keys for a purpose, newest first. Retired keys are kept: old content
// may still need them.
func (t *Tx) SiteKeys(purpose string) ([]SiteKey, error) {
	var out []SiteKey
	err := t.Rows(`SELECT kid, purpose, public, secret, created_at, COALESCE(retired_at, 0) FROM site_keys WHERE purpose = ? ORDER BY created_at DESC`,
		[]any{purpose}, func(scan func(...any) error) error {
			var k SiteKey
			err := scan(&k.KID, &k.Purpose, &k.Public, &k.Secret, &k.CreatedAt, &k.RetiredAt)
			out = append(out, k)
			return err
		})
	return out, err
}

// ForgetSignKeys removes signing keys that no device counts on any more, except the newest. A device that
// was cut off counts as well: it may still be sending what it had finished.
func (t *Tx) ForgetSignKeys() error {
	_, err := t.Exec(`DELETE FROM site_keys WHERE purpose = 'sign' AND kid NOT IN (SELECT sign_kid FROM devices)
		AND created_at < (SELECT MAX(created_at) FROM site_keys WHERE purpose = 'sign')`)
	return err
}

// DevicesOnOtherKeys counts the active devices for which the server signs with another key than this.
func (t *Tx) DevicesOnOtherKeys(kid string) (n int64, err error) {
	return n, t.Row(`SELECT COUNT(*) FROM devices WHERE status = 'active' AND sign_kid <> ?`, []any{kid}, &n)
}

// GiveUpOtherKeys leaves one signing key and has the server use it for every device.
func (t *Tx) GiveUpOtherKeys(kid string) error {
	if _, err := t.Exec(`UPDATE devices SET sign_kid = ? WHERE sign_kid <> ?`, kid, kid); err != nil {
		return err
	}
	_, err := t.Exec(`DELETE FROM site_keys WHERE purpose = 'sign' AND kid <> ?`, kid)
	return err
}

// CreateSiteKey saves a new key pair.
func (t *Tx) CreateSiteKey(k SiteKey) error {
	_, err := t.Exec(`INSERT INTO site_keys (kid, purpose, public, secret, created_at) VALUES (?, ?, ?, ?, ?)`, k.KID, k.Purpose, k.Public, k.Secret, k.CreatedAt)
	return err
}

// Changed records that devices need to hear about an object. account limits it to one person's
// devices; project to people with rights there; both empty means everyone.
func (t *Tx) Changed(kind, object, project, account string) error {
	return t.change(kind, object, project, account, "put")
}

// Removed records that an object is gone.
func (t *Tx) Removed(kind, object, project, account string) error {
	return t.change(kind, object, project, account, "delete")
}

func (t *Tx) change(kind, object, project, account, op string) error {
	seq, err := t.Next("change")
	if err != nil {
		return err
	}
	_, err = t.Exec(`INSERT INTO changes (kind, object_id, project_id, account_id, op, seq) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (kind, object_id) DO UPDATE SET project_id = excluded.project_id, account_id = excluded.account_id, op = excluded.op, seq = excluded.seq`,
		kind, object, project, account, op, seq)
	return err
}
