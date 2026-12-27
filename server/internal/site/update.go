// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"context"
	"fmt"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// versionKey holds the version of the program that last used the data, and since when.
const versionKey = "site.version"

type usedVersion struct {
	Version string `json:"version"`
	Since   int64  `json:"since"`
}

// Update is what Config.BeforeUpdate is told.
type Update struct {
	// Site is open as far as making a backup needs it. The tables are still those of the old version.
	Site *Site
	// From is the version that last used the data, or "" if that is not known.
	From string
}

// LastVersion returns the version of the program that last used the data, or "" if that is not known.
func LastVersion(t *store.Tx) (string, error) {
	var v usedVersion
	err := t.Setting(versionKey, &v)
	return v.Version, err
}

// update brings the tables up to date.
func (s *Site) update(ctx context.Context) error {
	var used, change bool
	u := Update{Site: s}
	err := s.DB.Read(ctx, func(t *store.Tx) error {
		done, err := t.Steps()
		if err != nil || len(done) == 0 {
			return err
		}
		used = true
		left, err := t.Pending()
		if err != nil {
			return err
		}
		if err := t.Setting("site.id", &s.ID); err != nil {
			return err
		}
		u.From, err = LastVersion(t)
		change = len(left) > 0 || u.From != Version
		return err
	})
	if err != nil {
		return err
	}
	if used && change && !s.Config.Locked {
		// The version before may still be running, and it does not know the new tables.
		l, err := s.Config.Lock()
		if err != nil {
			return fmt.Errorf("this is another version of Obhijatra than the one that uses the data: %w", err)
		}
		defer l.Close()
	}
	// Without an ID nobody has used it yet: the first start broke off.
	if used && change && s.ID != "" && s.Config.BeforeUpdate != nil {
		if err := s.Config.BeforeUpdate(ctx, u); err != nil {
			return err
		}
	}
	return s.DB.Migrate(ctx)
}

// noteVersion keeps which version of the program has used the data last.
func (s *Site) noteVersion(t *store.Tx, now int64) error {
	from, err := LastVersion(t)
	if err != nil || from == Version {
		return err
	}
	if err := t.PutSetting(versionKey, usedVersion{Version, now}, now); err != nil || from == "" {
		return err
	}
	return audit.Append(t, now, authz.System, audit.Event{Action: "site.updated", ObjectKind: "site", ObjectID: s.ID, Details: map[string]any{"from": from, "to": Version}})
}
