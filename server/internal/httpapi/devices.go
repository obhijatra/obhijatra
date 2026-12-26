// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// DeviceOut is a phone or browser connected to someone's account. Times are 0 when there is none.
type DeviceOut struct {
	ID         string `json:"id"`
	Person     string `json:"person"`
	PersonName string `json:"person_name"`
	Platform   string `json:"platform"`
	Model      string `json:"model"`
	OS         string `json:"os"`
	App        string `json:"app"`
	Status     string `json:"status"`
	EnrolledAt int64  `json:"enrolled_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	RevokedAt  int64  `json:"revoked_at"`
	// RefuseRecords says that nothing more is taken from this revoked device. Otherwise records it
	// still sends are held for a person to look at.
	RefuseRecords bool `json:"refuse_records"`
	// Problems says what is worth looking at, as the codes in internal/osp/problems.go. The wording is
	// in strings/devices.*.json.
	Problems []string `json:"problems"`
	// ClockSkew is how far the device's clock is ahead of the server's, in milliseconds.
	ClockSkew int64 `json:"clock_skew"`
	// Report is what the device last said about itself.
	Report DeviceReport `json:"report"`
	// Arriving counts records that were announced but whose files have not all arrived.
	Arriving int64 `json:"arriving"`
	// Refused counts records that were refused for good in the last 30 days. The device keeps them.
	Refused int64 `json:"refused"`
	// ChainGaps counts records the device numbered that never reached the server. ChainBreaks
	// counts numbers used twice or out of line, which can mean that the device was copied.
	ChainGaps   int64           `json:"chain_gaps"`
	ChainBreaks int64           `json:"chain_breaks"`
	Commands    []DeviceCommand `json:"commands"`
}

// DeviceReport is a device's own report. At is 0 when it has never sent one.
type DeviceReport struct {
	At           int64 `json:"at"`
	Unsent       int64 `json:"unsent"`
	OldestUnsent int64 `json:"oldest_unsent"`
	Drafts       int64 `json:"drafts"`
	FreeBytes    int64 `json:"free_bytes"`
}

// DeviceCommand is an order to a device: lock, wipe or resend. Result is empty until the device
// has reported, then done, failed, replaced, cancelled or a word from the app. Records is for wipe:
// send if finished records may still be handed in, drop if they are deleted too.
type DeviceCommand struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Records     string `json:"records"`
	CreatedAt   int64  `json:"created_at"`
	DeliveredAt int64  `json:"delivered_at"`
	FinishedAt  int64  `json:"finished_at"`
	Result      string `json:"result"`
}

// DevicePage is part of a list of devices, newest first. Before is the cursor for the next page;
// empty at the end.
type DevicePage struct {
	Devices []DeviceOut `json:"devices"`
	Before  string      `json:"before"`
}

// CommandIn gives a device an order. Since is for resend: records made after this time are sent again.
// Records is for wipe: send, which counts when it is left out, lets the device hand in finished records
// first, drop deletes them unseen. A device whose records are refused is always told to drop them.
type CommandIn struct {
	Type    string `json:"type"`
	Since   int64  `json:"since,omitempty"`
	Records string `json:"records,omitempty"`
}

const (
	devicePage = 100
	// latestCommands is how many orders are listed with a device.
	latestCommands = 5
)

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		switch {
		case errors.Is(err, osp.ErrCommand):
			return Invalid("type", "choice"), true
		case errors.Is(err, osp.ErrRevoked):
			return Problem{Status: http.StatusConflict, Code: "device_revoked"}, true
		}
		return Problem{}, false
	})
}

func (a *API) deviceRoutes() {
	devices := osp.Devices{Site: a.Site}

	route(a, "GET /api/v1/me/devices", SignedIn(), func(r *Req, _ None) (out []DeviceOut, err error) {
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ds, err := t.DevicesOf(r.Account.ID)
			if err != nil {
				return err
			}
			out, err = a.devicesOut(t, ds)
			return err
		})
		return out, err
	})
	route(a, "DELETE /api/v1/me/devices/{device}", SignedIn(), func(r *Req, _ None) (None, error) {
		return None{}, devices.RevokeOwn(r.Ctx(), r.Who, r.Path("device"), r.Origin)
	})

	// The query can say refuse_records=true, for a device in the wrong hands, or false. Without it
	// records the device still sends are held for a person to look at. Calling the route again changes
	// only this choice.
	revoke := func(r *Req, _ None) (None, error) {
		late, err := lateRecords(r)
		if err != nil {
			return None{}, err
		}
		return None{}, devices.Revoke(r.Ctx(), r.Scope, r.Path("device"), late, r.Origin)
	}
	send := func(r *Req, in CommandIn) (DeviceCommand, error) {
		c, err := devices.Send(r.Ctx(), r.Scope, r.Path("device"), osp.Order{Type: in.Type, Since: in.Since, Records: in.Records}, r.Origin)
		return commandOut(c), err
	}
	one := func(r *Req, _ None) (out DeviceOut, err error) {
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			d, err := t.DeviceIn(r.Scope, a.Site.Clock.Ms(), r.Path("device"))
			if err != nil {
				return err
			}
			ds, err := a.devicesOut(t, []store.Device{d})
			if err == nil {
				out = ds[0]
			}
			return err
		})
		return out, err
	}
	route(a, "GET /api/v1/devices", Site(authz.PeopleManage), a.listDevices)
	route(a, "GET /api/v1/devices/{device}", Site(authz.PeopleManage), one)
	route(a, "DELETE /api/v1/devices/{device}", Site(authz.PeopleManage), revoke)
	// An order can delete what a device holds, so it asks for the password again. A device that is cut
	// off keeps everything, and a stolen one must be stopped at once.
	route(a, "POST /api/v1/devices/{device}/commands", Site(authz.PeopleManage).Confirmed(), send)

	route(a, "GET /api/v1/projects/{project}/devices", Project(authz.TeamRead, InPath), a.listDevices)
	route(a, "GET /api/v1/projects/{project}/devices/{device}", Project(authz.TeamRead, InPath), one)
	route(a, "DELETE /api/v1/projects/{project}/devices/{device}", Project(authz.DevicesManage, InPath), revoke)
	route(a, "POST /api/v1/projects/{project}/devices/{device}/commands", Project(authz.DevicesManage, InPath).Confirmed(), send)
}

func lateRecords(r *Req) (osp.Late, error) {
	switch r.URL.Query().Get("refuse_records") {
	case "":
		return osp.LateAsBefore, nil
	case "true":
		return osp.LateRefused, nil
	case "false":
		return osp.LateHeld, nil
	}
	return 0, Invalid("refuse_records", "choice")
}

// listDevices lists the devices the route's scope covers. The query may narrow them with person,
// status (active or revoked), q (part of a person's name or of a model), attention (true: only devices
// with a problem) and before.
func (a *API) listDevices(r *Req, _ None) (out DevicePage, err error) {
	q := r.URL.Query()
	attention, err := listFlag(r, "attention")
	if err != nil {
		return out, err
	}
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		out.Devices, out.Before = []DeviceOut{}, q.Get("before")
		for len(out.Devices) < devicePage {
			ds, err := t.Devices(r.Scope, a.Site.Clock.Ms(), store.DeviceQuery{Account: q.Get("person"), Status: q.Get("status"), Text: norm.NFC.String(strings.TrimSpace(q.Get("q"))), Before: out.Before, Limit: devicePage})
			if err != nil {
				return err
			}
			page, err := a.devicesOut(t, ds)
			if err != nil {
				return err
			}
			for _, d := range page {
				if !attention || len(d.Problems) > 0 {
					out.Devices = append(out.Devices, d)
				}
			}
			if out.Before = ""; len(ds) < devicePage {
				break
			}
			out.Before = ds[devicePage-1].ID
		}
		return nil
	})
	return out, err
}

func (a *API) devicesOut(t *store.Tx, ds []store.Device) ([]DeviceOut, error) {
	ids := make([]string, len(ds))
	for i, d := range ds {
		ids[i] = d.ID
	}
	arriving, err := t.UnfinishedPackages(ids)
	if err != nil {
		return nil, err
	}
	now := a.Site.Clock.Ms()
	refused, err := t.RefusedPackages(ids, now-osp.RefusedWithin.Milliseconds())
	if err != nil {
		return nil, err
	}
	commands, err := t.LatestCommands(ids, latestCommands)
	if err != nil {
		return nil, err
	}
	policy := a.Site.Settings().Policy
	out := []DeviceOut{}
	for _, d := range ds {
		o := DeviceOut{ID: d.ID, Person: d.Account, PersonName: d.AccountName, Platform: d.Platform, Model: d.Model, OS: d.OS, App: d.App,
			Status: d.Status, EnrolledAt: d.EnrolledAt, LastSeenAt: d.LastSeenAt, RevokedAt: d.RevokedAt, ClockSkew: d.ClockSkew,
			RefuseRecords: d.RefuseRecords, Problems: osp.Problems(d, refused[d.ID], commands[d.ID], policy, a.Site.Host(), now),
			Report: DeviceReport(d.Checkin), Arriving: arriving[d.ID], Refused: refused[d.ID], ChainGaps: d.ChainGaps, ChainBreaks: d.ChainBreaks, Commands: []DeviceCommand{}}
		for _, c := range commands[d.ID] {
			o.Commands = append(o.Commands, commandOut(c))
		}
		out = append(out, o)
	}
	return out, nil
}

func commandOut(c store.Command) DeviceCommand {
	return DeviceCommand{c.ID, c.Type, osp.CommandRecords(c), c.CreatedAt, c.DeliveredAt, c.FinishedAt, c.Result}
}
