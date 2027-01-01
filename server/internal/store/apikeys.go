// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// APIKey lets a program ask in the name of a person. The key itself is not stored: Hash is a keyed hash of it,
// and Hint its last characters, by which people tell their keys apart.
type APIKey struct {
	ID      string
	Account string
	Name    string
	Hash    string
	Hint    string
	Caps    []authz.Cap
	// Project is empty for a key that is good for every project of its owner.
	Project    string
	CreatedAt  int64
	ExpiresAt  int64
	LastUsedAt int64
	RevokedAt  int64
}

const apiKeyCols = `k.id, k.account_id, k.name, k.hash, k.hint, k.capabilities, COALESCE(k.project_id, ''), k.created_at,
	COALESCE(k.expires_at, 0), COALESCE(k.last_used_at, 0), COALESCE(k.revoked_at, 0)`

func (t *Tx) apiKeys(rest string, args ...any) ([]APIKey, error) {
	out := []APIKey{}
	err := t.Rows(`SELECT `+apiKeyCols+` FROM api_keys k WHERE `+rest, args, func(scan func(...any) error) error {
		var k APIKey
		var caps string
		if err := scan(&k.ID, &k.Account, &k.Name, &k.Hash, &k.Hint, &caps, &k.Project, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
			return err
		}
		out = append(out, k)
		return json.Unmarshal([]byte(caps), &out[len(out)-1].Caps)
	})
	return out, err
}

func (t *Tx) oneAPIKey(rest string, args ...any) (APIKey, error) {
	ks, err := t.apiKeys(rest, args...)
	if err == nil && len(ks) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return APIKey{}, err
	}
	return ks[0], nil
}

// APIKey returns a key, also one that has ended or was revoked.
func (t *Tx) APIKey(id string) (APIKey, error) { return t.oneAPIKey(`k.id = ?`, id) }

// APIKeyByHash is APIKey for a program that shows the key.
func (t *Tx) APIKeyByHash(hash string) (APIKey, error) { return t.oneAPIKey(`k.hash = ?`, hash) }

// APIKeys lists the keys of a person that were not revoked, newest first. Those that have ended are among
// them: somebody may wonder why a program does not work any more.
func (t *Tx) APIKeys(account string) ([]APIKey, error) {
	return t.apiKeys(`k.account_id = ? AND k.revoked_at IS NULL ORDER BY k.created_at DESC, k.id DESC`, account)
}

// CreateAPIKey adds a key.
func (t *Tx) CreateAPIKey(k APIKey) error {
	_, err := t.Exec(`INSERT INTO api_keys (id, account_id, name, hash, hint, capabilities, project_id, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?)`,
		k.ID, k.Account, k.Name, k.Hash, k.Hint, JSON(k.Caps), null(k.Project), k.CreatedAt, nullInt(k.ExpiresAt))
	return err
}

// RevokeAPIKey ends a key for good. One that was revoked before gives ErrNotFound.
func (t *Tx) RevokeAPIKey(id string, at int64) error {
	return t.MustChange(`UPDATE api_keys SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, at, id)
}

// APIKeyUsed notes when a key was used.
func (t *Tx) APIKeyUsed(id string, at int64) error {
	_, err := t.Exec(`UPDATE api_keys SET last_used_at = ? WHERE id = ?`, at, id)
	return err
}
