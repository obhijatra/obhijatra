// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// BackupsOut is everything about the backups of this server.
type BackupsOut struct {
	Settings BackupSettings `json:"settings"`
	Revision string         `json:"revision"`
	// Lock is null until somebody has chosen what opens the backups. Until then none is made.
	Lock *BackupLock `json:"lock"`
	// MayLock says that the person may choose it: together with a backup it opens everything there is.
	MayLock bool   `json:"may_lock"`
	Folder  string `json:"folder"`
	// SameDisk says that the backups are on the disk with the data, and get lost with it. It is false when the
	// server cannot tell.
	SameDisk bool `json:"same_disk"`
	// Away says that the backups are on a disk of their own which is not connected now. Then nothing is known
	// about the files.
	Away bool `json:"away"`
	// Free is null when the server cannot tell how much room is left for backups.
	Free  *int64       `json:"free"`
	Items []BackupItem `json:"items"`
	// Unreadable says that the folder for backups cannot be read.
	Unreadable bool         `json:"unreadable"`
	Doing      *BackupDoing `json:"doing"`
	// Good is the newest backup that passed its check, also when the file is somewhere else by now.
	Good *BackupMade `json:"good"`
	// Failed is why the last attempt failed: room, away (the disk for backups is not connected), folder, check,
	// large (that disk takes no file of this size), stopped (the server was switched off meanwhile, or somebody
	// stopped the command), other, or "" when it did not.
	Failed   string `json:"failed"`
	FailedAt int64  `json:"failed_at"`
	// Concern is what is wrong altogether: none (never set up), failed, old, missing (files are not in the last
	// good one, because the server does not have them), or "".
	Concern string `json:"concern"`
	// Next is when the next one is made by itself, 0 for never. After a failure that is an hour later.
	Next int64 `json:"next"`
	// NextZone is the zone of the server's clock then, which may be in summer time by that day.
	NextZone string   `json:"next_zone"`
	Clock    ClockOut `json:"clock"`
}

// BackupSettings say when backups are made by themselves.
type BackupSettings struct{ backup.Settings }

// BackupDoing is how far a backup is at the moment.
type BackupDoing struct{ backup.Progress }

// BackupLock is what opens the backups besides the key file of the server.
type BackupLock struct {
	// Kind is "code" for a code that the server has made, or "key" for the organisation's own key.
	Kind        string `json:"kind"`
	Since       int64  `json:"since"`
	Fingerprint string `json:"fingerprint"`
}

// BackupItem is a file in the folder for backups.
type BackupItem struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	MadeAt int64  `json:"made_at"`
	// Kind is scheduled, manual or before-update.
	Kind    string `json:"kind"`
	Version string `json:"version"`
	// Files says that photos and other files are in it too. Before an update only the database is copied.
	Files bool `json:"files"`
	// Opens is what opens it: "present" for the present code or key, "older" for one before it, and "" for
	// only the key file of the server.
	Opens string `json:"opens"`
	// Other says that it is of another server.
	Other bool `json:"other"`
	// Broken says that this is no complete backup.
	Broken bool `json:"broken"`
}

// BackupMade is what the server remembers of a backup.
type BackupMade struct {
	Name  string `json:"name"`
	At    int64  `json:"at"`
	Bytes int64  `json:"bytes"`
	// Tried says that the database was put back once, to see that this works, and not only read.
	Tried   bool  `json:"tried"`
	Records int64 `json:"records"`
	Files   int64 `json:"files"`
	// Missing counts files that are missing or damaged on this server, and so are not in the backup.
	Missing     int64 `json:"missing"`
	AuditBroken bool  `json:"audit_broken"`
	TookMs      int64 `json:"took_ms"`
}

// BackupSettingsIn is what a page saves.
type BackupSettingsIn struct {
	backup.Settings
	Revision string `json:"revision"`
}

// BackupCode is a new code. It is shown once, and locks nothing before BackupCodeKept says that it was kept.
type BackupCode struct {
	Code  string `json:"code"`
	Since int64  `json:"since"`
}

// BackupCodeKept names a code by the time at which it was made.
type BackupCodeKept struct {
	Since int64 `json:"since"`
}

// BackupKeyIn is the organisation's own public key.
type BackupKeyIn struct {
	Key string `json:"key"`
}

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		switch {
		case errors.Is(err, backup.ErrBusy):
			return Problem{Status: http.StatusConflict, Code: "backup_busy"}, true
		case errors.Is(err, backup.ErrRecipient):
			return Invalid("key", "backup_key_invalid"), true
		case errors.Is(err, backup.ErrFolder):
			return Problem{Status: http.StatusConflict, Code: "backup_folder"}, true
		}
		return Problem{}, false
	})
}

func (a *API) backupPlan(r *Req) (p backup.Plan, err error) {
	return p, a.Site.DB.Read(r.Ctx(), func(t *store.Tx) (err error) {
		p, err = backup.ReadPlan(t)
		return err
	})
}

func (a *API) backupsOut(r *Req) (BackupsOut, error) {
	doing := a.Backups.Doing() // first, so that a backup that ends now is in what comes after
	p, err := a.backupPlan(r)
	if err != nil {
		return BackupsOut{}, err
	}
	s, now := a.Site, a.Site.Clock()
	out := BackupsOut{Settings: BackupSettings{p.Settings}, Revision: revisionOf(p.Settings), MayLock: mayLock(r.Who), Folder: a.Backups.Folder(),
		Items: []BackupItem{}, Failed: p.State.Failed, FailedAt: p.State.FailedAt, Concern: p.Concern(now)}
	if doing != nil {
		out.Doing = &BackupDoing{*doing}
	}
	if p.Lock != nil {
		out.Lock = &BackupLock{p.Lock.Kind, p.Lock.Since, p.Lock.Fingerprint()}
	}
	if next := a.Backups.Next(p); !next.IsZero() {
		out.Next, out.NextZone = next.UnixMilli(), next.Format("-07:00")
	}
	out.Clock = a.clockOut() // after Next, so that what is due now is never later than this
	if g := p.State.Good; g != nil {
		out.Good = &BackupMade{Name: g.Name, At: g.At, Bytes: g.Bytes, Tried: g.Tried, Records: g.Contents.Rows["submissions"], Files: g.Contents.Files,
			Missing: g.Contents.Missing + g.Contents.Damaged, AuditBroken: g.AuditBroken, TookMs: g.TookMs}
	}
	if out.Away = a.Backups.Away(p); out.Away {
		return out, nil // what is there now is not the disk
	}
	same, known := disk.Same(out.Folder, s.Config.Data)
	out.SameDisk = same && known
	if free, err := s.Free(out.Folder); err == nil {
		out.Free = &free
	}
	items, err := a.Backups.List()
	if err != nil {
		s.Log.Warn("cannot read the folder for backups", "error", err)
		out.Unreadable = true
	}
	for _, i := range items {
		out.Items = append(out.Items, BackupItem{Name: i.Name, Bytes: i.Bytes, MadeAt: i.Info.MadeAt, Kind: i.Info.Kind, Version: i.Info.Version, Files: i.Info.Files,
			Opens: opens(i.Info, p.Lock), Other: i.Readable && i.Info.Site != s.ID, Broken: !i.Readable})
	}
	return out, nil
}

func opens(i backup.Info, now *backup.Lock) string {
	switch {
	case i.Lock == "":
		return ""
	case now != nil && i.LockedSince == now.Since:
		return "present"
	}
	return "older"
}

// mayLock says whether somebody may choose what opens the backups. That makes a way to read every backup from then
// on, so it is only for who may read everything anyway, and not only until a certain day.
func mayLock(who authz.Principal) bool { return authz.HoldsEverything(authz.Lasting(who, 0)) }

func (a *API) backupRoutes() {
	const base = "/api/v1/backups"
	may := Site(authz.BackupManage)
	asked := func(r *Req) backup.Asked { return backup.Asked{By: r.Who, IP: r.Origin.IP} }
	log := func(t *store.Tx, r *Req, e audit.Event) error {
		e.ObjectKind, e.ObjectID, e.IP = "site", a.Site.ID, r.Origin.IP
		return audit.Append(t, a.Site.Clock.Ms(), r.Who, e)
	}
	// begin starts a backup, because those that are there do not open with the new code or key. It does not
	// matter if one is being made already: the next one comes by itself.
	begin := func(r *Req) { _ = a.Backups.Start(asked(r)) }

	route(a, "GET "+base, may, func(r *Req, _ None) (BackupsOut, error) { return a.backupsOut(r) })
	route(a, "PUT "+base+"/settings", may.Confirmed(), func(r *Req, in BackupSettingsIn) (BackupsOut, error) {
		in.At = strings.TrimSpace(in.At)
		if f, why := in.Check(); f != "" {
			return BackupsOut{}, Invalid(f, why)
		}
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			p, err := backup.ReadPlan(t)
			return revisionOf(p.Settings), err
		})
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			return errors.Join(backup.SaveSettings(t, in.Settings, a.Site.Clock.Ms()), log(t, r, audit.Event{Action: "backup.settings",
				Details: map[string]any{"every": in.Every, "at": in.At, "weekday": in.Weekday, "keep": in.Keep}}))
		})
		if err != nil {
			return BackupsOut{}, err
		}
		return a.backupsOut(r)
	})
	route(a, "POST "+base, may, func(r *Req, _ None) (None, error) {
		return None{}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			p, err := backup.ReadPlan(t)
			if err != nil {
				return err
			}
			if p.Lock == nil {
				return Problem{Status: http.StatusConflict, Code: "backup_no_lock"}
			}
			if err := log(t, r, audit.Event{Action: "backup.asked"}); err != nil {
				return err
			}
			return a.Backups.Start(asked(r))
		})
	})
	route(a, "POST "+base+"/code", may.Confirmed().NeverKept(), func(r *Req, _ None) (out BackupCode, err error) {
		if !mayLock(r.Who) {
			return out, authz.ErrDenied
		}
		now := a.Site.Clock.Ms()
		l, code, err := backup.NewLock(now)
		if err != nil {
			return out, err
		}
		return BackupCode{code, l.Since}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			return errors.Join(backup.SaveNext(t, l, now), log(t, r, audit.Event{Action: "backup.code"}))
		})
	})
	route(a, "POST "+base+"/code/kept", may.Confirmed(), func(r *Req, in BackupCodeKept) (None, error) {
		if !mayLock(r.Who) {
			return None{}, authz.ErrDenied
		}
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			return backup.UseNext(t, in.Since, a.Site.Clock.Ms(), asked(r), a.Site.ID)
		})
		if errors.Is(err, store.ErrNotFound) {
			return None{}, Problem{Status: http.StatusConflict, Code: "backup_code_gone"}
		}
		if err == nil {
			begin(r)
		}
		return None{}, err
	})
	route(a, "POST "+base+"/key", may.Confirmed(), func(r *Req, in BackupKeyIn) (None, error) {
		if !mayLock(r.Who) {
			return None{}, authz.ErrDenied
		}
		now := a.Site.Clock.Ms()
		l, err := backup.LockTo(strings.TrimSpace(in.Key), now)
		if err != nil {
			return None{}, err
		}
		if err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error { return backup.SaveLock(t, l, now, asked(r), a.Site.ID) }); err != nil {
			return None{}, err
		}
		begin(r)
		return None{}, nil
	})
	raw(a, "GET "+base+"/{name}", may, func(r *Req) error {
		f, err := a.Backups.OpenFile(r.Path("name"))
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if r.Method == http.MethodGet {
			err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
				return log(t, r, audit.Event{Action: "backup.downloaded", Details: map[string]any{"name": r.Path("name")}})
			})
			if err != nil {
				return err
			}
		}
		attachment(r.W, r.Path("name"), "application/zip")
		http.ServeContent(r.W, r.Request, "", st.ModTime().Truncate(time.Second), f)
		return nil
	})
	route(a, "DELETE "+base+"/{name}", may.Confirmed(), func(r *Req, _ None) (None, error) {
		name := r.Path("name")
		if !a.Backups.Has(name) {
			return None{}, store.ErrNotFound
		}
		// First the entry: a file that is gone cannot come back when the entry is not saved after all.
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			return log(t, r, audit.Event{Action: "backup.removed", Details: map[string]any{"name": name}})
		})
		if err != nil {
			return None{}, err
		}
		return None{}, a.Backups.Remove(name)
	})
}
