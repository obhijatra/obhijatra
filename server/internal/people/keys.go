// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Problems with keys for programs.
var (
	ErrKeyInvalid = errors.New("api_key_invalid")
	ErrKeyCaps    = errors.New("key_rights")
	ErrKeyEnd     = errors.New("key_end")
	ErrKeysFull   = errors.New("too_many_keys")
)

const (
	// KeyPrefix begins every key, so that a key that ends up in the wrong place is recognised as one.
	KeyPrefix = "obk_"
	// KeyLasts is the most a key can last: a year, and a day for whoever renews it on the same date.
	KeyLasts = 366 * day
	// KeysMax is how many keys one person can have at a time.
	KeysMax = 50

	keySecret = 32 // bytes
	keyLength = len(KeyPrefix) + 43
)

// KeyNew is what somebody wants a key for.
type KeyNew struct {
	Name string
	// Caps are what the program may do. What they are useless without comes with them.
	Caps []authz.Cap
	// Project is empty for all projects.
	Project   string
	ExpiresAt int64
}

// MakeKey makes a key for a program and returns it. Nobody can see it again. for programs lists the capabilities
// that a program has any use for. A key gives nothing that its owner does not have, now or later: see KeyOwner.
func (s Service) MakeKey(ctx context.Context, who authz.Principal, in KeyNew, programs []authz.Cap, from Origin) (store.APIKey, string, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return store.APIKey{}, "", err
	}
	if len(in.Caps) == 0 {
		return store.APIKey{}, "", ErrKeyCaps
	}
	// Every program has to find out which projects there are.
	caps := authz.WithNeeds(append([]authz.Cap{authz.ProjectRead}, in.Caps...))
	if slices.ContainsFunc(caps, func(c authz.Cap) bool { return !slices.Contains(programs, c) }) {
		return store.APIKey{}, "", ErrKeyCaps
	}
	now := s.Site.Clock.Ms()
	if in.ExpiresAt <= now || in.ExpiresAt > now+KeyLasts.Milliseconds() {
		return store.APIKey{}, "", ErrKeyEnd
	}
	var secret [keySecret]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return store.APIKey{}, "", err
	}
	key := KeyPrefix + base64.RawURLEncoding.EncodeToString(secret[:])
	k := store.APIKey{ID: id.New(), Account: who.Account, Name: name, Hash: s.hash("api-key", key), Hint: key[len(key)-4:], Caps: caps, Project: in.Project, CreatedAt: now, ExpiresAt: in.ExpiresAt}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := mayMakeKey(t, who, k); err != nil {
			return err
		}
		all, err := t.APIKeys(who.Account)
		if err != nil {
			return err
		}
		if live := slices.DeleteFunc(all, func(k store.APIKey) bool { return k.ExpiresAt <= now }); len(live) >= KeysMax {
			return ErrKeysFull
		}
		if err := t.CreateAPIKey(k); err != nil {
			return err
		}
		return audit.Append(t, now, who, audit.Event{Action: "key.made", ObjectKind: "key", ObjectID: k.ID, Project: k.Project, IP: from.IP,
			Details: map[string]any{"name": k.Name, "capabilities": k.Caps, "expires_at": k.ExpiresAt}})
	})
	return k, key, err
}

// mayMakeKey checks that somebody holds everything that a key names, where it is good.
func mayMakeKey(t *store.Tx, who authz.Principal, k store.APIKey) error {
	holds := func(c authz.Cap) bool { return authz.Everywhere(who, c) }
	if k.Project != "" {
		if !authz.Can(who, authz.ProjectRead, k.Project) {
			return store.ErrNotFound // nor is anybody told that there is such a project
		}
		if _, err := t.Project(k.Project); err != nil {
			return err
		}
		holds = func(c authz.Cap) bool { return authz.Can(who, c, k.Project) }
	}
	for _, c := range append([]authz.Cap{authz.APIKeyCreate}, k.Caps...) {
		if !holds(c) {
			return authz.ErrDenied
		}
	}
	return nil
}

// RevokeKey ends a key for good: one's own, or anybody's for somebody who manages people.
func (s Service) RevokeKey(ctx context.Context, who authz.Principal, key string, from Origin) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		k, err := t.APIKey(key)
		if err != nil {
			return err
		}
		if k.Account != who.Account && !authz.Can(who, authz.PeopleManage, "") {
			return store.ErrNotFound
		}
		return s.revokeKey(t, who, k, from)
	})
}

func (s Service) revokeKey(t *store.Tx, who authz.Principal, k store.APIKey, from Origin) error {
	now := s.Site.Clock.Ms()
	if err := t.RevokeAPIKey(k.ID, now); err != nil {
		return err
	}
	return audit.Append(t, now, who, audit.Event{Action: "key.revoked", ObjectKind: "key", ObjectID: k.ID, Project: k.Project, IP: from.IP,
		Details: map[string]any{"name": k.Name, "account": k.Account}})
}

// KeyOwner says who is asking with a key. The program may do what the key names, as long as its owner may do
// that too: the rights are read anew each time, so nobody has to think of the keys when somebody leaves or
// loses a role.
func (s Service) KeyOwner(t *store.Tx, key string) (store.APIKey, store.Account, authz.Principal, error) {
	none := func(err error) (store.APIKey, store.Account, authz.Principal, error) {
		if err == nil || errors.Is(err, store.ErrNotFound) {
			err = ErrKeyInvalid
		}
		return store.APIKey{}, store.Account{}, authz.Principal{}, err
	}
	if len(key) != keyLength || !strings.HasPrefix(key, KeyPrefix) {
		return none(nil)
	}
	k, err := t.APIKeyByHash(s.hash("api-key", key))
	if err != nil {
		return none(err)
	}
	now := s.Site.Clock.Ms()
	if k.RevokedAt != 0 || k.ExpiresAt <= now {
		return none(nil)
	}
	owner, err := t.Account(k.Account)
	if err != nil || owner.Status != "active" {
		return none(err)
	}
	who, err := t.Principal(owner, now)
	if err != nil {
		return none(err)
	}
	who.Kind, who.Via, who.Only, who.OnlyProject = "apikey", k.ID, k.Caps, k.Project
	if !KeyCounts(who, k.Project) {
		return none(nil)
	}
	return k, owner, who, nil
}

// KeyCounts reports whether whoever has the key behind who may still have keys for a project, or with project ""
// for any. The right to make keys is also the right to have them: without it they are of no use.
func KeyCounts(who authz.Principal, project string) bool {
	who.Only = nil // no key names that right, because no program has any use for it
	if project != "" {
		return authz.Can(who, authz.APIKeyCreate, project)
	}
	return slices.ContainsFunc(who.Grants, func(g authz.Grant) bool { return slices.Contains(g.Caps, authz.APIKeyCreate) })
}
