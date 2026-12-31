// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/messages"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// WaitingOut is something that needs the signed-in person, for the overview of the website.
type WaitingOut struct {
	// Kind is "aside" (records held back), "conflicts" (records changed twice), "devices" (with a
	// problem), "list" (rows and changes to decide) or "message" (not received after a day). About the
	// server itself it is "disk_low" (its disk will soon be too full) or "disk_full" (nothing more is
	// taken in from devices, and no uploads or imports), and for its backups "backup_none" (nobody has set
	// them up, although there are records), "backup_failed" (the last one), "backup_old" (there was no good
	// one for long) or "backup_missing" (the server does not have some files any more, or cannot read them).
	// It is "certificate" when browsers will soon refuse the one of the website, or do so already.
	Kind string `json:"kind"`
	// Project is empty for what is about the server itself.
	Project string `json:"project"`
	// ID and Name are those of the form, list or message. The others have neither.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Count is how many there are, for the disk how many bytes are free, for backups when the last good
	// one was made, 0 for never, and for the certificate when it ends.
	Count int64 `json:"count"`
}

func (a *API) waitingRoutes() {
	// One answer for all projects: a person can be in hundreds of them.
	route(a, "GET /api/v1/waiting", SignedIn(), func(r *Req, _ None) (out []WaitingOut, err error) {
		out = append(a.shortOfRoom(r.Who), a.lateCertificate(r.Who)...)
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			late, err := a.backupConcern(t, r.Who)
			if err != nil {
				return err
			}
			out = append(out, late...)
			ps, err := t.Projects(authz.Projects(r.Who))
			if err != nil {
				return err
			}
			for _, p := range ps {
				if p.Status != "active" {
					continue
				}
				add := func(kind, id, name string, n int64) {
					if n > 0 {
						out = append(out, WaitingOut{kind, p.ID, id, name, n})
					}
				}
				if err := a.waitingIn(t, r.Who, p.ID, add); err != nil {
					return err
				}
			}
			return nil
		})
		return out, err
	})
}

// shortOfRoom warns whoever looks after the server from the time when the free part of the disk is down
// to twice what is kept free.
func (a *API) shortOfRoom(who authz.Principal) []WaitingOut {
	free, known := a.Site.FreeSpace()
	if _, err := authz.Decide(who, authz.SiteManage, ""); err != nil || !known || free >= 2*a.Site.Config.KeepFree {
		return []WaitingOut{}
	}
	kind := "disk_low"
	if a.Site.Room() != nil {
		kind = "disk_full"
	}
	return []WaitingOut{{Kind: kind, Count: free}}
}

// lateCertificate warns whoever looks after the server when browsers will soon refuse to open the website.
func (a *API) lateCertificate(who authz.Principal) []WaitingOut {
	if a.Certificate == nil || !authz.Can(who, authz.SiteManage, "") {
		return nil
	}
	c := a.Certificate()
	if !c.Late {
		return nil
	}
	return []WaitingOut{{Kind: "certificate", Count: c.Until}}
}

// backupConcern warns whoever looks after the backups when something is wrong with them.
func (a *API) backupConcern(t *store.Tx, who authz.Principal) ([]WaitingOut, error) {
	if !authz.Can(who, authz.BackupManage, "") {
		return nil, nil
	}
	p, err := backup.ReadPlan(t)
	if err != nil {
		return nil, err
	}
	concern, err := p.Worry(t, a.Site.Clock())
	if concern == "" {
		return nil, err
	}
	w := WaitingOut{Kind: "backup_" + concern}
	if p.State.Good != nil {
		w.Count = p.State.Good.At
	}
	return []WaitingOut{w}, nil
}

func (a *API) waitingIn(t *store.Tx, who authz.Principal, project string, add func(kind, id, name string, n int64)) error {
	now := a.Site.Clock.Ms()
	// may gives the checks for several rights, and nothing when one of them is missing.
	may := func(caps ...authz.Cap) (all []authz.Scope) {
		for _, c := range caps {
			s, err := authz.Decide(who, c, project)
			if err != nil {
				return nil
			}
			all = append(all, s)
		}
		return all
	}
	if s := may(authz.SubmissionRead, authz.SubmissionReview); s != nil {
		forms, err := t.RecordsWaiting(project, s...)
		if err != nil {
			return err
		}
		for _, f := range forms {
			add("aside", f.ID, f.Name, f.Aside)
			add("conflicts", f.ID, f.Name, f.Conflicts)
		}
	}
	if s := may(authz.DevicesManage); s != nil {
		n, err := a.troubledDevices(t, s[0])
		if err != nil {
			return err
		}
		add("devices", "", "", n)
	}
	// Whoever sees only some rows is not told how many there are.
	if s := may(authz.ListRead, authz.ListEdit); s != nil && store.ScopeRows(s[0]).All() && store.ScopeRows(s[1]).All() {
		lists, err := t.ListsWaiting(project, now)
		if err != nil {
			return err
		}
		for _, l := range lists {
			add("list", l.ID, l.Title, l.Count)
		}
	}
	if s := may(authz.MessageSend); s != nil {
		page, err := t.Messages(s[0], "", messages.PageSize, now)
		if err != nil {
			return err
		}
		day := (24 * time.Hour).Milliseconds()
		for _, m := range page {
			// After two weeks it is no news any more.
			if m.CreatedBy == who.Account && m.CreatedAt < now-day && m.CreatedAt > now-14*day {
				add("message", m.ID, titleOf(m), m.People-m.Received)
			}
		}
	}
	return nil
}

// titleOf is what stands for a message without a title: its first line, as far as it fits.
func titleOf(m store.Message) string {
	if m.Title != "" {
		return m.Title
	}
	line, _, _ := strings.Cut(m.Body, "\n")
	const most = 60
	letters := []rune(line)
	if len(letters) <= most {
		return line
	}
	start := string(letters[:most])
	if i := strings.LastIndexByte(start, ' '); i > 0 {
		start = start[:i]
	}
	return start + "…"
}

// troubledDevices counts the active devices with a problem.
func (a *API) troubledDevices(t *store.Tx, may authz.Scope) (n int64, err error) {
	for before := ""; ; {
		ds, err := t.Devices(may, a.Site.Clock.Ms(), store.DeviceQuery{Status: "active", Before: before, Limit: devicePage})
		if err != nil {
			return 0, err
		}
		page, err := a.devicesOut(t, ds)
		if err != nil {
			return 0, err
		}
		for _, d := range page {
			if len(d.Problems) > 0 {
				n++
			}
		}
		if len(ds) < devicePage {
			return n, nil
		}
		before = ds[devicePage-1].ID
	}
}
