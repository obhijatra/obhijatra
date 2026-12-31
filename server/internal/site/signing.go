// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// maxSignKeys is how many keys the server may sign with at the same time. GET /osp/v1/hello names them
// all and stays under 1 KB.
const maxSignKeys = 8

// ErrManyKeys means that devices still count on too many older keys for another change.
var ErrManyKeys = fmt.Errorf("devices still count on %d signing keys", maxSignKeys)

// SignKeys are the keys the server signs with: the newest, and older ones that some device still counts
// on (contracts/osp-v1.md, "The site item, and changing keys or address").
type SignKeys struct {
	// Current is the newest. New codes and new devices get it from the start.
	Current *crypto.Signer
	all     []*crypto.Signer // newest first
	// described is when what Descriptor says last changed.
	described int64
}

// For returns the newest of these keys, by their IDs. After a key was given up as stolen that is the
// current one, which a device learns when it is connected again.
func (k SignKeys) For(kids ...string) *crypto.Signer {
	for _, s := range k.all {
		if slices.Contains(kids, s.KID()) {
			return s
		}
	}
	return k.Current
}

// Fingerprints names every key, newest first.
func (k SignKeys) Fingerprints() []string {
	out := make([]string, len(k.all))
	for i, s := range k.all {
		out[i] = s.KID()
	}
	return out
}

// SignKeys reads which keys the server signs with. It is asked anew each time, since the operator
// changes the key with a command of its own while the server runs. Only a new key costs more than a
// short query.
func (s *Site) SignKeys(t *store.Tx) (k SignKeys, err error) {
	rows, err := t.SiteKeys("sign")
	if err := errors.Join(err, t.Setting(describedKey, &k.described)); err != nil {
		return k, err
	}
	if len(rows) == 0 {
		return k, errors.New("the server has no key to sign with")
	}
	s.signing.Lock()
	defer s.signing.Unlock()
	for _, r := range rows {
		signer := s.signers[r.KID]
		if signer == nil {
			secret, err := s.Keys.DecryptSecret("site_keys|secret|"+r.KID, r.Secret)
			if err != nil {
				return k, err
			}
			if signer, err = crypto.ParseSigner(secret); err != nil {
				return k, err
			}
			s.signers[r.KID] = signer
		}
		k.all = append(k.all, signer)
	}
	k.Current = k.all[0]
	if s.newest == nil || rows[0].CreatedAt > s.newestAt {
		s.newest, s.newestAt = k.Current, rows[0].CreatedAt
	}
	return k, nil
}

// ReadSignKeys is SignKeys outside a transaction.
func (s *Site) ReadSignKeys(ctx context.Context) (k SignKeys, err error) {
	return k, s.DB.Read(ctx, func(t *store.Tx) error {
		k, err = s.SignKeys(t)
		return err
	})
}

// Signer is the newest signing key as it was last read. What is meant for devices or links asks
// SignKeys instead: the key may have been changed since.
func (s *Site) Signer() *crypto.Signer {
	s.signing.Lock()
	defer s.signing.Unlock()
	return s.newest
}

// loadSigner reads the signing keys, or makes the first.
func (s *Site) loadSigner(t *store.Tx, now int64) error {
	keys, err := t.SiteKeys("sign")
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		if err := s.addSigner(t, now); err != nil {
			return err
		}
	}
	k, err := s.SignKeys(t)
	if err == nil && k.described == 0 {
		return s.Describe(t)
	}
	return err
}

func (s *Site) addSigner(t *store.Tx, now int64) error {
	n, err := crypto.NewSigner()
	if err != nil {
		return err
	}
	return s.saveKey(t, "sign", n.KID(), store.JSON(n.JWK()), n.Secret(), now)
}

// KeyChange is what a change of the signing key means for people.
type KeyChange struct {
	// Old and New are fingerprints.
	Old, New string
	// Devices counts the active devices that do not have the new key yet.
	Devices int64
	// Codes are the people whose unused code for connecting a device was cancelled: the link holds the
	// old fingerprint.
	Codes []string
}

// ChangeSigningKey gives the server a new key to sign with. Each device goes on getting messages signed
// with the key it knows until it has heard of the new one, however long that takes. With stolen, the
// older keys are given up at once: whoever has one could otherwise go on passing for this server. Every
// device must then be connected again with a new code. Devices are not cut off for that, so what they
// had finished is still taken as before.
func (s *Site) ChangeSigningKey(ctx context.Context, stolen bool) (out KeyChange, err error) {
	return out, s.DB.Write(ctx, func(t *store.Tx) error {
		out = KeyChange{}
		if err := t.ForgetSignKeys(); err != nil {
			return err
		}
		old, err := t.SiteKeys("sign")
		if err != nil {
			return err
		}
		if len(old) >= maxSignKeys && !stolen {
			return ErrManyKeys
		}
		// The newest counts, also when the clock was put back since the last change.
		now := s.Clock.Ms()
		if err := s.addSigner(t, max(now, old[0].CreatedAt+1)); err != nil {
			return err
		}
		keys, err := s.SignKeys(t)
		if err != nil {
			return err
		}
		out.Old, out.New = old[0].KID, keys.Current.KID()
		if out.Devices, err = t.DevicesOnOtherKeys(out.New); err != nil {
			return err
		}
		if stolen {
			if err := t.GiveUpOtherKeys(out.New); err != nil {
				return err
			}
		}
		if out.Codes, err = t.CancelEnrolCodes(now); err != nil {
			return err
		}
		if err := s.Describe(t); err != nil {
			return err
		}
		return audit.Append(t, now, authz.System, audit.Event{Action: "site.signing_key", ObjectKind: "site", ObjectID: s.ID,
			Details: map[string]any{"from": out.Old, "to": out.New, "stolen": stolen, "devices": out.Devices, "codes": len(out.Codes)}})
	})
}

// OpensKeys checks that a key file belongs to a database: with it the server's own secrets there can be
// read. Otherwise the error is crypto.ErrWrongKey.
func OpensKeys(t *store.Tx, keys *crypto.Keys) error {
	for _, purpose := range []string{"seal", "sign"} {
		list, err := t.SiteKeys(purpose)
		if err != nil {
			return err
		}
		for _, k := range list {
			if _, err := keys.DecryptSecret("site_keys|secret|"+k.KID, k.Secret); err != nil {
				return err
			}
		}
	}
	return nil
}
