// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// KeyOut is a key that lets a program ask in the name of a person. Hint is the end of the key, to tell it from
// others; the key itself is never shown again.
type KeyOut struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Hint         string      `json:"hint"`
	Capabilities []authz.Cap `json:"capabilities"`
	// Project is empty for a key that is good for all projects of its owner.
	Project    string `json:"project"`
	CreatedAt  int64  `json:"created_at"`
	ExpiresAt  int64  `json:"expires_at"`
	LastUsedAt int64  `json:"last_used_at"`
}

// KeysOut lists the keys of a person that were not revoked, newest first, with those that have ended.
type KeysOut struct {
	Keys []KeyOut `json:"keys"`
	// Can lists what a key can be made for, whoever makes it.
	Can []authz.Cap `json:"can"`
}

// KeyNew makes a key. Without a project it is good for all of them, which only somebody can ask for who holds
// all that it names in all of them. It ends at ExpiresAt, at most 366 days away.
type KeyNew struct {
	Name         string      `json:"name"`
	Capabilities []authz.Cap `json:"capabilities"`
	Project      string      `json:"project,omitempty"`
	ExpiresAt    int64       `json:"expires_at"`
}

// KeyMade is a new key. Secret is what the program has to send, and is shown only here.
type KeyMade struct {
	Key    KeyOut `json:"key"`
	Secret string `json:"secret"`
}

func (a *API) keyRoutes() {
	route(a, "GET /api/v1/keys", SignedIn(), func(r *Req, _ None) (KeysOut, error) {
		return a.keysOf(r, r.Account.ID)
	})
	route(a, "POST /api/v1/keys", SignedIn().Confirmed().NeverKept(), func(r *Req, in KeyNew) (KeyMade, error) {
		k, secret, err := a.People.MakeKey(r.Ctx(), r.Who, people.KeyNew{Name: in.Name, Caps: in.Capabilities, Project: in.Project, ExpiresAt: in.ExpiresAt}, a.programCaps(), r.Origin)
		return KeyMade{keyOut(k), secret}, err
	})
	route(a, "DELETE /api/v1/keys/{key}", SignedIn(), func(r *Req, _ None) (None, error) {
		key, err := listPath(r, "key")
		if err != nil {
			return None{}, err
		}
		return None{}, a.People.RevokeKey(r.Ctx(), r.Who, key, r.Origin)
	})
	route(a, "GET /api/v1/people/{person}/keys", Site(authz.PeopleManage), func(r *Req, _ None) (KeysOut, error) {
		return a.keysOf(r, r.Path("person"))
	})
}

func (a *API) keysOf(r *Req, person string) (KeysOut, error) {
	out := KeysOut{Keys: []KeyOut{}, Can: a.programCaps()}
	err := a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		if _, err := t.Account(person); err != nil {
			return err
		}
		keys, err := t.APIKeys(person)
		for _, k := range keys {
			out.Keys = append(out.Keys, keyOut(k))
		}
		return err
	})
	return out, err
}

func keyOut(k store.APIKey) KeyOut {
	return KeyOut{k.ID, k.Name, k.Hint, list(k.Caps), k.Project, k.CreatedAt, k.ExpiresAt, k.LastUsedAt}
}

// programCaps lists what the routes for programs ask for, and the right to see the team, with which they tell
// what people are called.
func (a *API) programCaps() []authz.Cap {
	caps := []authz.Cap{authz.TeamRead}
	for _, r := range a.routes {
		if r.access.program != nil && r.access.cap != "" {
			caps = append(caps, r.access.cap)
		}
	}
	return authz.WithNeeds(caps)
}

// byKey reports whether a program asks. Who sends this header is taken for one, whatever is in it, and the
// cookies of the request do not count.
func (r *Req) byKey() bool { return r.Header.Get("Authorization") != "" }

// identifyKey finds out whose key a request has.
func (a *API) identifyKey(r *Req) error {
	if err := a.Site.DB.Read(r.Context(), func(t *store.Tx) error { return a.loadKey(t, r) }); err != nil {
		return err
	}
	a.seen(r)
	return nil
}

func (a *API) loadKey(t *store.Tx, r *Req) (err error) {
	kind, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(kind, "Bearer") {
		return people.ErrKeyInvalid
	}
	r.Key, r.Account, r.Who, err = a.People.KeyOwner(t, strings.TrimSpace(key))
	return err
}

// What one key may ask: as often as a program needs that fetches what has changed, and less than would keep the
// server from others.
const (
	keyBurst     = 100
	keyPerSecond = 10
	keyWait      = 5 // seconds until a program that was too fast should ask again
)

// checkKey is the part of check for programs.
func (a *API) checkKey(r *Req) error {
	if r.access.program == nil {
		return Problem{Status: http.StatusForbidden, Code: "not_for_programs"}
	}
	if !a.limit.allow("key|"+r.Key.ID, keyBurst, keyPerSecond) {
		return Problem{Status: http.StatusTooManyRequests, Code: "too_fast", wait: keyWait}
	}
	return a.Site.DB.Read(r.Context(), func(t *store.Tx) error { return a.decide(t, r) })
}

// keyFits checks that a key is good for the project of a request.
func keyFits(r *Req) error {
	switch {
	case r.Project == "":
		return nil // the route looks at each project itself
	case !authz.Can(r.Who, authz.ProjectRead, r.Project):
		return store.ErrNotFound
	case !people.KeyCounts(r.Who, r.Project):
		return people.ErrKeyInvalid
	}
	return nil
}
