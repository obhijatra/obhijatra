// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// A database that is put back from a backup has forgotten what happened since: records that devices have
// a receipt for, changes they were told of, and who has got which numbers. AfterRestore deals with that.
// The operator calls it with a command. If they forget, the first device that comes with a cursor from
// the time that is gone gives the server away.

const (
	// epochKey holds the epochs of this database, oldest first. A new one begins when it is put back from a
	// backup. The first has no name and is not in the list.
	epochKey = "osp.epochs"
	floorKey = "osp.floor"
	// addressKey holds the server's address at its last start.
	addressKey = "osp.address"
)

func epochs(t *store.Tx) ([]string, error) {
	var named []string
	err := t.Setting(epochKey, &named)
	return append([]string{""}, named...), err
}

// newEpoch makes every device ask for everything again at its next contact: the numbers given out since
// the backup are given out a second time. seen is an epoch that the devices know and this database does
// not, or empty.
func newEpoch(t *store.Tx, seen string, now int64) error {
	all, err := epochs(t)
	if err != nil {
		return err
	}
	if !slices.Contains(all, seen) {
		all = append(all, seen)
	}
	return t.PutSetting(epochKey, append(all[1:], id.Random()), now)
}

// Start notes that the server has begun to run. The cursors it gives out name this start. Call it before
// the first device is let in.
func (s *Server) Start(ctx context.Context) error {
	start := id.Token(6)
	err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.NoteStart(start); err != nil {
			return err
		}
		// The operator may have given the server another address with an option. Devices hear of it.
		var told string
		if err := t.Setting(addressKey, &told); err != nil || told == s.Site.Address() {
			return err
		}
		if err := t.PutSetting(addressKey, s.Site.Address(), s.Site.Clock.Ms()); err != nil {
			return err
		}
		return s.Site.Describe(t)
	})
	if err != nil {
		return err
	}
	s.start.Store(&start)
	TellOfOldAddress(ctx, s.Site)
	return nil
}

// errOlder means that the database is older than what a device has seen of it.
var errOlder = errors.New("the database was put back from a backup")

// older reports whether a cursor, which this server has signed, can not have been made with the database
// as it is now: it names an epoch or a start of the server that the database does not know, or more
// changes than there were before the start after that one. Clocks play no part in it.
func (p *puller) older(c cursor, epochs []string) (bool, error) {
	if c.Epoch != epochs[len(epochs)-1] {
		return !slices.Contains(epochs, c.Epoch), nil
	}
	if c.Start == "" {
		return c.Seq > p.head, nil
	}
	last, err := p.t.LastChangeOf(c.Start)
	if errors.Is(err, store.ErrNotFound) {
		return true, nil
	}
	return c.Seq > last, err
}

// foundOlder does what AfterRestore does, once, for the operator who did not. The cursor is the one that
// gave the database away.
func (s *Server) foundOlder(ctx context.Context, c cursor) error {
	var done Restored
	var first bool
	start := id.Token(6)
	err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		all, err := epochs(t)
		first = err == nil && (c.Epoch == all[len(all)-1] || !slices.Contains(all, c.Epoch))
		if !first {
			return err
		}
		if done, err = afterRestore(t, s.Site, c.Epoch, "a device"); err != nil {
			return err
		}
		// The present start is not in the database if that was put back while the server was running.
		return t.NoteStart(start)
	})
	if err == nil && first {
		s.start.Store(&start)
		s.Site.Log.Error("this server's data is older than what a device has already seen, so it was put back from a backup. "+
			"Devices now fetch everything again and send again what they still have. "+
			"Read \"After a backup was put back\" in server/README.md: some things only you can put right", "devices", done.Devices, "on_old_key", done.OnOldKey, "webhooks_stopped", done.Hooks)
	}
	return err
}

// Restored is what the operator is told after the database was put back from a backup.
type Restored struct {
	// Devices counts the active devices.
	Devices int
	// OnOldKey counts those that, when the backup was made, had not heard yet of the server's newest
	// signing key. Some may know only that key by now; trusted finds out which.
	OnOldKey int64
	// Hooks counts the webhooks that are stopped until somebody has looked at them.
	Hooks int64
}

// AfterRestore does what is needed once after the database was put back from a backup:
//   - every device asks for everything again;
//   - it sends once more all it still holds, also what it had a receipt for: that record may be gone here;
//   - the versions of rows in shared lists go on from a number that no device has seen;
//   - codes and links that were not used at the time of the backup are cancelled, since they may have been
//     used later, and everyone has to sign in again;
//   - webhooks stop: one may have been deleted or changed since, or this may be a copy that somebody only tries.
//     What they have to say waits until a person lets them go on;
//   - links to results of live sessions end, since a host may have ended them later.
//
// Who was switched off or lost a role since the backup, and which device was cut off, nobody knows any
// more. The operator has to go through that.
func AfterRestore(t *store.Tx, s *site.Site) (Restored, error) {
	return afterRestore(t, s, "", "the operator")
}

func afterRestore(t *store.Tx, s *site.Site, seen, by string) (out Restored, err error) {
	now := s.Clock.Ms()
	// Devices may have a later description of the server than the backup has.
	if err := errors.Join(newEpoch(t, seen, now), t.RaiseVersionFloor(now), t.EndAccess(), s.Describe(t)); err != nil {
		return out, err
	}
	devices, err := t.ActiveDeviceIDs()
	if err != nil {
		return out, err
	}
	for _, d := range devices {
		c := store.Command{ID: id.New(), Device: d, Type: commandResend, Payload: json.RawMessage(`{"since":0}`), CreatedAt: now}
		if err := t.ReplaceCommand(c); err != nil {
			return out, err
		}
	}
	keys, err := s.SignKeys(t)
	if err != nil {
		return out, err
	}
	out.Devices = len(devices)
	if out.OnOldKey, err = t.DevicesOnOtherKeys(keys.Current.KID()); err != nil {
		return out, err
	}
	if out.Hooks, err = t.StopHooks(store.HookRestored); err != nil {
		return out, err
	}
	return out, audit.Append(t, now, authz.System, audit.Event{Action: "site.restored", ObjectKind: "site", ObjectID: s.ID,
		Details: map[string]any{"devices": out.Devices, "on_old_key": out.OnOldKey, "hooks": out.Hooks, "found_by": by}})
}
