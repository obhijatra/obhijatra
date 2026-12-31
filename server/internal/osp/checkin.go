// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const (
	maxCheckin = 64 << 10
	// maxReports is far above the number of orders a device can hold.
	maxReports = 100
)

// checkinIn is a device's report. A number that is left out keeps the value reported before.
type checkinIn struct {
	App          string   `json:"app"`
	OS           string   `json:"os"`
	Unsent       *int64   `json:"unsent"`
	OldestUnsent *int64   `json:"oldest_unsent"`
	Drafts       *int64   `json:"drafts"`
	FreeBytes    *int64   `json:"free_bytes"`
	Commands     []report `json:"commands"`
}

// report is what became of an order.
type report struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

var resultText = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// checkin saves what a device says about itself and about orders it was given (contract, section 6).
func (s *Server) checkin(r *request) error {
	var in checkinIn
	if err := r.json(maxCheckin, &in); err != nil {
		return err
	}
	for _, n := range []*int64{in.Unsent, in.OldestUnsent, in.Drafts, in.FreeBytes} {
		if n != nil && (*n < 0 || *n > 1<<53) {
			return badJSON("a number is out of range")
		}
	}
	if len(in.Commands) > maxReports {
		return badJSON("too many commands")
	}
	now := s.Site.Clock.Ms()
	err := s.Site.DB.Write(r.Context(), func(t *store.Tx) error {
		if r.device.RefuseRecords {
			// Nothing more is taken from this device, except that it has wiped itself.
			if wiped, err := reportsWipe(t, r.device.ID, in.Commands); err != nil {
				return err
			} else if !wiped {
				return unauthorised(r.cut)
			}
		}
		if err := saveReport(t, r.device.ID, in, now); err != nil {
			return err
		}
		for _, c := range in.Commands {
			if err := s.finished(t, r, c, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	r.w.WriteHeader(http.StatusNoContent)
	return nil
}

func reportsWipe(t *store.Tx, device string, reports []report) (bool, error) {
	for _, x := range reports {
		c, err := t.Command(device, x.ID)
		if err == nil && c.Type == commandWipe {
			return true, nil
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return false, err
		}
	}
	return false, nil
}

func saveReport(t *store.Tx, device string, in checkinIn, now int64) error {
	d, err := t.Device(device)
	if err != nil {
		return err
	}
	c := d.Checkin
	c.At = now
	for _, f := range []struct {
		to   *int64
		from *int64
	}{{&c.Unsent, in.Unsent}, {&c.OldestUnsent, in.OldestUnsent}, {&c.Drafts, in.Drafts}, {&c.FreeBytes, in.FreeBytes}} {
		if f.from != nil {
			*f.to = *f.from
		}
	}
	return t.CheckIn(device, label(in.App), label(in.OS), c)
}

// finished notes what became of an order. An unknown one, or one reported before, is passed over:
// the device may repeat a check-in whose answer got lost.
func (s *Server) finished(t *store.Tx, r *request, x report, now int64) error {
	result := x.Result
	if !resultText.MatchString(result) {
		result = "failed"
	}
	c, err := t.FinishCommand(r.device.ID, x.ID, result, now)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	err = audit.Append(t, now, r.who, audit.Event{Action: "device.command_" + ended(result), ObjectKind: "account", ObjectID: r.account.ID, IP: r.ip,
		Details: map[string]any{"device": r.device.ID, "type": c.Type, "result": result}})
	if err != nil || c.Type != commandWipe || result != "done" {
		return err
	}
	// All that can be left are finished records, which it still hands in as a revoked device.
	if err := t.RevokeDevice(r.device.ID, now); !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil // someone revoked it before
}

func ended(result string) string {
	if result == "done" {
		return "done"
	}
	return "failed"
}
