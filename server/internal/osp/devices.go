// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Problems with orders to devices.
var (
	ErrCommand = errors.New("command_invalid")
	// ErrRevoked means that the device is cut off. The only order it still hears is to wipe itself.
	ErrRevoked = errors.New("device_revoked")
)

// Commands a device understands.
const (
	commandLock   = "lock"
	commandWipe   = "wipe"
	commandResend = "resend"
)

// What a device that wipes itself does with finished records it has not sent.
const (
	// recordsSend keeps them, sealed so that the device cannot read them, until they are handed in.
	recordsSend = "send"
	// recordsDrop deletes them too. Nobody will ever see them.
	recordsDrop = "drop"
)

// Order is what a person tells a device to do.
type Order struct {
	Type string // lock, wipe or resend
	// Since is for resend: records finished after this time are sent once more.
	Since int64
	// Records is for wipe: send or drop. Empty means send.
	Records string
}

func (o Order) ok() bool {
	switch o.Type {
	case commandLock:
		return o.Since == 0 && o.Records == ""
	case commandWipe:
		return o.Since == 0 && (o.Records == "" || o.Records == recordsSend || o.Records == recordsDrop)
	case commandResend:
		return o.Since >= 0 && o.Since <= 1<<53 && o.Records == ""
	}
	return false
}

// Devices holds the rules for people who look after devices.
type Devices struct{ Site *site.Site }

// Late is what happens to records that a revoked device still sends.
type Late int

const (
	// LateAsBefore leaves an earlier choice as it is. Without one, records are held for a person to
	// look at.
	LateAsBefore Late = iota
	LateHeld
	// LateRefused is for a device in the wrong hands: nothing more is taken from it.
	LateRefused
)

// Revoke cuts a device off for good and says what happens to records it still sends. For a device
// that is revoked already, only that choice changes.
func (d Devices) Revoke(ctx context.Context, s authz.Scope, device string, late Late, from people.Origin) error {
	return d.change(ctx, s, device, func(t *store.Tx, dev store.Device, now int64) error {
		return d.revoke(t, s.Who(), dev, late, s.Project(), now, from)
	})
}

// RevokeOwn lets a person cut off one of their own devices.
func (d Devices) RevokeOwn(ctx context.Context, who authz.Principal, device string, from people.Origin) error {
	return d.Site.DB.Write(ctx, func(t *store.Tx) error {
		dev, err := t.Device(device)
		if err != nil {
			return err
		}
		if who.Account == "" || dev.Account != who.Account {
			return store.ErrNotFound
		}
		return d.revoke(t, who, dev, LateAsBefore, "", d.Site.Clock.Ms(), from)
	})
}

func (d Devices) revoke(t *store.Tx, who authz.Principal, dev store.Device, late Late, project string, now int64, from people.Origin) error {
	refuse := late == LateRefused || late == LateAsBefore && dev.RefuseRecords
	action := "device.revoked"
	if dev.Status == "active" {
		if err := t.RevokeDevice(dev.ID, now); err != nil {
			return err
		}
	} else {
		if refuse == dev.RefuseRecords {
			return nil
		}
		action = "device.late_records"
	}
	if err := t.RefuseRecords(dev.ID, refuse); err != nil {
		return err
	}
	if refuse || late == LateHeld {
		if err := sameChoice(t, who, dev.ID, refuse, now); err != nil {
			return err
		}
	}
	return audit.Append(t, now, who, audit.Event{Action: action, ObjectKind: "account", ObjectID: dev.Account, Project: project, IP: from.IP,
		Details: map[string]any{"device": dev.ID, "unsent": dev.Checkin.Unsent, "refuse_records": refuse}})
}

// sameChoice makes an open order to wipe say the same as the person's new choice about the records of
// a revoked device: a device whose records are refused has no use for them, and one whose records are
// taken must not delete them. The order gets a new ID, since the device may have carried out the old one.
func sameChoice(t *store.Tx, who authz.Principal, device string, refuse bool, now int64) error {
	cs, err := t.PendingCommands(device)
	if err != nil {
		return err
	}
	records := recordsSend
	if refuse {
		records = recordsDrop
	}
	for _, c := range cs {
		if c.Type != commandWipe || CommandRecords(c) == records {
			continue
		}
		c.ID, c.CreatedAt, c.CreatedBy = id.New(), now, who.Account
		c.Payload = json.RawMessage(store.JSON(map[string]any{"records": records}))
		if err := t.ReplaceCommand(c); err != nil {
			return err
		}
	}
	return nil
}

// CommandRecords is what an order to wipe says about records that were not sent: send or drop. It is
// empty for other orders.
func CommandRecords(c store.Command) string {
	var p struct{ Records string }
	_ = json.Unmarshal(c.Payload, &p) // written by Send
	return p.Records
}

// Send gives a device an order. The device hears it at its next contact. An order of the same type
// that it has not reported on is replaced.
func (d Devices) Send(ctx context.Context, s authz.Scope, device string, o Order, from people.Origin) (c store.Command, err error) {
	if !o.ok() {
		return c, ErrCommand
	}
	err = d.change(ctx, s, device, func(t *store.Tx, dev store.Device, now int64) error {
		if dev.Status != "active" && o.Type != commandWipe {
			return ErrRevoked
		}
		payload, details := map[string]any{}, map[string]any{"device": dev.ID, "type": o.Type}
		switch o.Type {
		case commandResend:
			payload["since"] = o.Since
		case commandWipe:
			if payload["records"] = recordsSend; o.Records == recordsDrop || dev.RefuseRecords {
				payload["records"] = recordsDrop
			}
			details["records"], details["unsent"] = payload["records"], dev.Checkin.Unsent
		}
		c = store.Command{ID: id.New(), Device: dev.ID, Type: o.Type, Payload: json.RawMessage(store.JSON(payload)), CreatedAt: now, CreatedBy: s.Who().Account}
		if err := t.ReplaceCommand(c); err != nil {
			return err
		}
		return audit.Append(t, now, s.Who(), audit.Event{Action: "device.command", ObjectKind: "account", ObjectID: dev.Account, Project: s.Project(), IP: from.IP, Details: details})
	})
	return c, err
}

// change runs fn on a device the scope allows, if the person may also manage the device's owner.
func (d Devices) change(ctx context.Context, s authz.Scope, device string, fn func(*store.Tx, store.Device, int64) error) error {
	return d.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := d.Site.Clock.Ms()
		dev, err := t.DeviceIn(s, now, device)
		if err != nil {
			return err
		}
		if err := d.mayManage(t, s, dev.Account); err != nil {
			return err
		}
		return fn(t, dev, now)
	})
}

// mayManage keeps people from cutting off those above them: a helper the server's owner, or a
// supervisor the project's manager. What someone does in other projects does not count, since their
// device serves all of them.
func (d Devices) mayManage(t *store.Tx, s authz.Scope, account string) error {
	if account == s.Who().Account {
		return nil
	}
	if s.Project() == "" {
		return people.Service{Site: d.Site}.MayManage(t, s.Who(), account)
	}
	person, err := t.Account(account)
	if err != nil {
		return err
	}
	gs, err := t.Grants(account, d.Site.Clock.Ms())
	if err != nil {
		return err
	}
	for _, g := range gs {
		if g.Project != "" && g.Project != s.Project() {
			continue
		}
		if err := authz.Covers(s.Who(), g.Gives(), person.Properties); err != nil {
			return err
		}
	}
	return nil
}
