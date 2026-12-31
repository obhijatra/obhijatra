// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"context"
	"errors"
	"fmt"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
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

// Found is what Inspect sees.
type Found struct {
	// Fits is false if a newer version has changed the tables.
	Fits bool `json:"fits"`
	// Empty says that no server has ever used the place.
	Empty bool `json:"empty"`
	// Records is how many records arrived since the time that was asked for.
	Records int `json:"records"`
	// Sessions is how many live sessions had participants since then.
	Sessions int `json:"sessions"`
}

// Inspect looks at the data and changes nothing, not even the tables. It counts what came in since a time.
func Inspect(ctx context.Context, c Config, since int64) (is Found, err error) {
	if step, err := c.Restore(nil); step == "" && err == nil && c.DatabaseURL == "" && missing(c.file()) {
		return Found{Fits: true, Empty: true}, nil
	}
	if err := c.InUse(); err != nil {
		return Found{}, err
	}
	keys, err := crypto.LoadKeys(c.KeyFile)
	if err != nil {
		return Found{}, fmt.Errorf("key file: %w", err)
	}
	db, err := store.Connect(ctx, store.Config{URL: c.DatabaseURL, Connections: c.DatabaseConnections, Path: c.file(), Key: keys.Database(), Log: c.Log})
	if errors.Is(err, store.ErrKey) {
		return Found{}, wrongKeys(c)
	}
	if err != nil {
		return Found{}, err
	}
	defer db.Close()
	err = db.Read(ctx, func(t *store.Tx) error {
		if _, err := t.Pending(); err != nil {
			return err
		}
		is.Fits = true
		done, err := t.Steps()
		is.Empty = len(done) == 0
		if err != nil || is.Empty || since == 0 {
			return err
		}
		if is.Records, err = t.RecordsSince(since); err != nil {
			return err
		}
		is.Sessions, err = t.SessionsSince(since)
		return err
	})
	if errors.Is(err, store.ErrNewer) {
		return Found{}, nil
	}
	return is, err
}

// update brings the tables up to date and gets everything ready. What this version changes is changed at once or
// not at all, so that the version before still works with the data if this one does not. With saveKeys it also
// saves the key file.
func (s *Site) update(ctx context.Context, saveKeys bool) error {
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
	first := used && change && s.ID != ""
	before := "the version before"
	if u.From != "" {
		before += " (" + u.From + ")"
	}
	if first && s.Config.BeforeUpdate != nil {
		if err := s.Config.BeforeUpdate(ctx, u); err != nil {
			return fmt.Errorf("version %s of Obhijatra uses this data for the first time and copies the database before it changes anything, but that failed: %w. "+
				"Nothing was changed, and %s still works with the data. Make room, or name another folder for the copy with --backups. "+
				"Only if you have a backup of your own, do it once without the copy: add --update-without-backup to the command", Version, err, before)
		}
	}
	err = s.DB.Migrate(ctx, func(t *store.Tx) error { return s.prepare(t, saveKeys) })
	if err != nil && first && !errors.Is(err, crypto.ErrWrongKey) {
		return fmt.Errorf("version %s of Obhijatra cannot use this data: %w. Nothing was changed, and %s still works with it", Version, err, before)
	}
	return err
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
