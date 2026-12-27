// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Settings say when backups are made by themselves.
type Settings struct {
	// Every is "day", "week" or "off".
	Every string `json:"every"`
	// At is the time of day by the server's clock, such as 02:00.
	At string `json:"at"`
	// Weekday counts from Sunday, which is 0. It matters only with "week".
	Weekday int `json:"weekday"`
	// Keep is how many of the backups that were made by themselves stay.
	Keep int `json:"keep"`
}

// DefaultSettings are used until somebody changes them. Nothing happens before a code or key is chosen.
func DefaultSettings() Settings { return Settings{Every: "day", At: "02:00", Weekday: 5, Keep: 7} }

const timeOfDay = "15:04"

// Check reports the first thing wrong with the settings, as a field name and a reason.
func (s Settings) Check() (field, reason string) {
	at, err := time.Parse(timeOfDay, s.At)
	switch {
	case s.Every != "day" && s.Every != "week" && s.Every != "off":
		return "every", "choice"
	case err != nil || at.Format(timeOfDay) != s.At:
		return "at", "time_invalid"
	case s.Weekday < 0 || s.Weekday > 6:
		return "weekday", "choice"
	case s.Keep < 2 || s.Keep > 365:
		return "keep", "range"
	}
	return "", ""
}

// slot returns the newest time, not after now, at which a backup was due.
func (s Settings) slot(now time.Time) time.Time {
	at, _ := time.Parse(timeOfDay, s.At)
	day := time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
	for back := range 8 {
		t := time.Date(day.Year(), day.Month(), day.Day()-back, at.Hour(), at.Minute(), 0, 0, now.Location())
		if !t.After(now) && (s.Every == "day" || int(t.Weekday()) == s.Weekday) {
			return t
		}
	}
	return day // cannot be: a week has every weekday
}

// Next returns the first time after now at which one will be due.
func (s Settings) Next(now time.Time) time.Time {
	for ahead := range 9 {
		t := s.slot(time.Date(now.Year(), now.Month(), now.Day()+ahead, 23, 59, 59, 0, now.Location()))
		if t.After(now) {
			return t
		}
	}
	return now
}

// Made is what the server remembers of a backup.
type Made struct {
	Name  string `json:"name"`
	At    int64  `json:"at"`
	Bytes int64  `json:"bytes"`
	// Tried says that all rows were put back once, and not only read, to see that this works.
	Tried    bool     `json:"tried"`
	Contents Contents `json:"contents"`
	// AuditBroken says that the audit log had been changed outside Obhijatra.
	AuditBroken bool  `json:"audit_broken,omitempty"`
	TookMs      int64 `json:"took_ms"`
}

// State is what the server remembers of its backups. The files themselves may be on another disk by now.
type State struct {
	// Good is the newest backup of everything that passed all checks.
	Good *Made `json:"good,omitempty"`
	// Scheduled is when the newest one was made by itself.
	Scheduled int64 `json:"scheduled"`
	// Failed is why the last attempt failed, or "": room, folder, check or other.
	Failed   string `json:"failed,omitempty"`
	FailedAt int64  `json:"failed_at,omitempty"`
}

const (
	settingsKey = "backup.settings"
	lockKey     = "backup.lock"
	nextKey     = "backup.lock.next"
	stateKey    = "backup.state"
)

// Plan is everything about backups that is in the database.
type Plan struct {
	Settings Settings
	State    State
	// Lock is nil until somebody has chosen a code or key.
	Lock *Lock
}

// ReadPlan reads it.
func ReadPlan(t *store.Tx) (p Plan, err error) {
	p.Settings = DefaultSettings()
	return p, errors.Join(t.Setting(settingsKey, &p.Settings), t.Setting(stateKey, &p.State), t.Setting(lockKey, &p.Lock))
}

// SaveSettings saves when backups are made. The caller has checked them.
func SaveSettings(t *store.Tx, s Settings, now int64) error { return t.PutSetting(settingsKey, s, now) }

// SaveLock saves what opens the backups from now on.
func SaveLock(t *store.Tx, l Lock, now int64, who Asked, siteID string) error {
	if err := t.PutSetting(lockKey, l, now); err != nil {
		return err
	}
	return audit.Append(t, now, who.By, audit.Event{Action: "backup.locked", ObjectKind: "site", ObjectID: siteID, IP: who.IP,
		Details: map[string]any{"with": l.Kind, "fingerprint": l.Fingerprint()}})
}

// SaveNext keeps a lock whose code somebody is writing down at the moment. It locks nothing until UseNext: a
// code that got lost with a closed page would leave backups that only the key file opens.
func SaveNext(t *store.Tx, l Lock, now int64) error { return t.PutSetting(nextKey, l, now) }

// UseNext makes the lock that SaveNext kept at a time the one that opens the backups from now on.
func UseNext(t *store.Tx, since, now int64, who Asked, siteID string) error {
	var next Lock
	if err := t.Setting(nextKey, &next); err != nil {
		return err
	}
	if next.Kind == "" || next.Since != since {
		return store.ErrNotFound // somebody has made another one meanwhile, or used this one
	}
	return errors.Join(SaveLock(t, next, now, who, siteID), t.PutSetting(nextKey, Lock{}, now))
}

// Concern says what is wrong with the backups, for whoever looks after them, or "": none (nobody has set them
// up), failed (the last attempt) or old (there has been no good one for long).
func (p Plan) Concern(now time.Time) string {
	if p.Lock == nil {
		return "none"
	}
	if p.State.Failed != "" {
		return "failed"
	}
	// Two may be missed, for example when the computer is switched off at weekends.
	most := map[string]time.Duration{"day": 3 * 24 * time.Hour, "week": 15 * 24 * time.Hour}[p.Settings.Every]
	if most == 0 {
		most = 31 * 24 * time.Hour
	}
	last := p.Lock.Since
	if p.State.Good != nil {
		last = max(last, p.State.Good.At)
	}
	if now.Sub(time.UnixMilli(last)) > most {
		return "old"
	}
	return ""
}

// ErrBusy means that a backup is being made already.
var ErrBusy = errors.New("a backup is being made already")

// ErrRoom means that there is too little room for a backup.
var ErrRoom = errors.New("not enough room for a backup")

// ErrFolder means that nothing can be written into the folder for backups.
var ErrFolder = errors.New("the folder for backups cannot be used")

// ErrCheck means that a backup was not right when it was read again after it had been written.
var ErrCheck = errors.New("the backup did not pass its check and was removed")

// Progress is what a backup is doing at the moment.
type Progress struct {
	Since int64 `json:"since"`
	// Doing is "waiting", "writing" or "checking".
	Doing string `json:"doing"`
	// Done and Total are bytes of files.
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// Asked says who asked for a backup, for the audit log.
type Asked struct {
	By authz.Principal
	IP string
}

// Runner makes backups of a site, one at a time.
type Runner struct {
	Site *site.Site

	asked chan Asked
	mu    sync.Mutex
	doing *Progress
}

// New returns a runner. Nothing happens by itself until Run is called.
func New(s *site.Site) *Runner { return &Runner{Site: s, asked: make(chan Asked, 1)} }

// Run makes the backups that are due and those that Start asks for, until ctx ends.
func (r *Runner) Run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case who := <-r.asked:
			r.do(ctx, Manual, who)
		case <-tick.C:
			due, err := r.due(ctx)
			if err != nil {
				r.Site.Log.Error("cannot find out whether a backup is due", "error", err)
			}
			if due && r.begin() == nil {
				r.do(ctx, Scheduled, Asked{By: authz.System})
			}
		}
	}
}

// retry is how long after a failure the next attempt is made by itself.
const retry = time.Hour

func (r *Runner) due(ctx context.Context) (bool, error) {
	var p Plan
	err := r.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		p, err = ReadPlan(t)
		return err
	})
	now := r.Site.Clock()
	if err != nil || p.Lock == nil || p.Settings.Every == "off" {
		return false, err
	}
	last := p.State.Scheduled
	if last > now.UnixMilli() {
		last = 0 // the clock was wrong then
	}
	if p.State.Failed != "" && p.State.FailedAt <= now.UnixMilli() && now.Sub(time.UnixMilli(p.State.FailedAt)) < retry {
		return false, nil
	}
	return last < p.Settings.slot(now).UnixMilli(), nil
}

// begin takes the only place for a backup in this program.
func (r *Runner) begin() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.doing != nil {
		return ErrBusy
	}
	r.doing = &Progress{Since: r.Site.Clock.Ms(), Doing: "waiting"}
	return nil
}

// Start asks for a backup now. Doing says how it goes on, and the plan how it ended.
func (r *Runner) Start(who Asked) error {
	if err := r.begin(); err != nil {
		return err
	}
	r.asked <- who
	return nil
}

// Doing returns what is being done at the moment, or nil.
func (r *Runner) Doing() *Progress {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.doing == nil {
		return nil
	}
	now := *r.doing
	return &now
}

func (r *Runner) say(change func(*Progress)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.doing != nil {
		change(r.doing)
	}
}

// do makes a backup and notes how that went. begin has been called.
func (r *Runner) do(ctx context.Context, kind string, who Asked) {
	defer func() {
		r.mu.Lock()
		r.doing = nil
		r.mu.Unlock()
	}()
	if _, err := r.Make(ctx, kind, who); err != nil && ctx.Err() == nil {
		r.Site.Log.Error("no backup could be made", "folder", r.Folder(), "error", err)
	}
}

// Folder is where the backups are.
func (r *Runner) Folder() string { return r.Site.Config.BackupFolder() }

// Make makes a complete backup now, checks it, removes the oldest ones and notes in the database how it went.
func (r *Runner) Make(ctx context.Context, kind string, who Asked) (made Made, err error) {
	s := r.Site
	var p Plan
	if err := s.DB.Read(ctx, func(t *store.Tx) (err error) { p, err = ReadPlan(t); return err }); err != nil {
		return made, err
	}
	var clean bool
	made, clean, err = r.make(ctx, kind, true, p.Lock, site.Version)
	if ctx.Err() != nil || errors.Is(err, ErrBusy) {
		return made, err
	}
	noted := s.DB.Write(ctx, func(t *store.Tx) error {
		p, err2 := ReadPlan(t)
		if err2 != nil {
			return err2
		}
		now := s.Clock.Ms()
		if err != nil {
			p.State.Failed, p.State.FailedAt = reason(err), now
			return t.PutSetting(stateKey, p.State, now)
		}
		p.State.Failed, p.State.FailedAt, p.State.Good = "", 0, &made
		if kind == Scheduled {
			p.State.Scheduled = made.At
		}
		if err := t.PutSetting(stateKey, p.State, now); err != nil {
			return err
		}
		return audit.Append(t, now, who.By, audit.Event{Action: "backup.made", ObjectKind: "site", ObjectID: s.ID, IP: who.IP,
			Details: map[string]any{"name": made.Name, "bytes": made.Bytes, "kind": kind}})
	})
	if err != nil || noted != nil {
		return made, errors.Join(err, noted)
	}
	s.Log.Info("made a backup", "file", filepath.Join(r.Folder(), made.Name), "bytes", made.Bytes, "holds", made.Contents.Summary(), "seconds", made.TookMs/1000)
	if bad := made.Contents.Missing + made.Contents.Damaged; bad > 0 {
		s.Log.Error("some stored files are missing or damaged, so they are not in the backup. Older backups are kept: they may still have them", "files", bad, "first", made.Contents.Named[0])
	}
	if clean {
		r.rotate(kind, p.Settings.Keep)
	}
	return made, nil
}

func reason(err error) string {
	switch {
	case errors.Is(err, ErrRoom):
		return "room"
	case errors.Is(err, ErrFolder):
		return "folder"
	case errors.Is(err, ErrCheck):
		return "check"
	}
	return "other"
}

// backupLock is the file in the data folder that keeps two programs from making backups of the same data at
// the same time.
const backupLock = "backup.lock"

func lockBackups(data string) (*os.File, error) {
	l, err := disk.Lock(filepath.Join(data, backupLock))
	switch {
	case errors.Is(err, disk.ErrLocked):
		return nil, ErrBusy
	case errors.Is(err, errors.ErrUnsupported):
		return nil, nil // closing a nil file does nothing worse than return an error
	}
	return l, err
}

// make writes a backup and checks it. clean says that nothing was wrong with the server's files either.
func (r *Runner) make(ctx context.Context, kind string, files bool, lock *Lock, version string) (made Made, clean bool, err error) {
	s, began := r.Site, time.Now()
	l, err := lockBackups(s.Config.Data)
	if err != nil {
		return made, false, err
	}
	defer l.Close()
	folder := s.Config.BackupFolder()
	if err := disk.MkdirAll(folder); err != nil {
		return made, false, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	tail := "." + s.ID[max(0, len(s.ID)-12):] + ".part"
	if old, err := filepath.Glob(filepath.Join(folder, "obhijatra-*"+tail)); err == nil {
		for _, f := range old {
			_ = os.Remove(f) // left by a program that ended while it wrote
		}
	}
	size, total, err := r.room(ctx, folder, files)
	if err != nil {
		return made, false, err
	}
	r.say(func(p *Progress) { p.Doing, p.Total = "writing", total })

	made.At = s.Clock.Ms()
	name := newName(folder, s.Clock(), kind)
	part := filepath.Join(folder, name+tail)
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return made, false, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	defer os.Remove(part)
	defer f.Close()
	src := Source{DB: s.DB, Keys: s.Keys, Files: s.Blobs, Certificates: filepath.Join(s.Config.Data, site.CertsFolder), Lock: lock,
		Progress: func(n int64) { r.say(func(p *Progress) { p.Done = n }) }}
	contents, err := write(ctx, f, src, Info{Site: s.ID, MadeAt: made.At, Version: version, Kind: kind, Files: files})
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return made, false, writing(err)
	}

	r.say(func(p *Progress) { p.Doing, p.Done = "checking", 0 })
	report, tried, err := r.check(ctx, part, size)
	if err != nil {
		return made, false, err
	}
	if !same(contents, report.Contents) {
		return made, false, ErrCheck
	}
	st, err := os.Stat(part)
	if err != nil {
		return made, false, err
	}
	if err := errors.Join(os.Rename(part, filepath.Join(folder, name)), disk.SyncDir(folder)); err != nil {
		return made, false, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	made.Name, made.Bytes, made.Tried, made.Contents, made.AuditBroken = name, st.Size(), tried, contents, report.AuditBroken != ""
	made.TookMs = time.Since(began).Milliseconds()
	if made.AuditBroken {
		s.Log.Error("the audit log was changed outside Obhijatra", "error", report.AuditBroken)
	}
	return made, contents.Missing+contents.Damaged == 0, nil
}

func writing(err error) error {
	if disk.IsFull(err) {
		return fmt.Errorf("%w: %w", ErrRoom, err)
	}
	var file *fs.PathError
	if errors.As(err, &file) {
		return fmt.Errorf("%w: %w", ErrFolder, err)
	}
	return err
}

func same(a, b Contents) bool {
	return store.JSON(a) == store.JSON(b)
}

// room looks whether there is room for a backup. It returns the size of the database and of all files.
func (r *Runner) room(ctx context.Context, folder string, files bool) (database, total int64, err error) {
	s := r.Site
	err = s.DB.Read(ctx, func(t *store.Tx) (err error) {
		if database, err = t.Size(); err == nil && files {
			_, total, err = t.BlobBytes()
		}
		return err
	})
	if err != nil {
		return 0, 0, err
	}
	free, err := s.Free(folder)
	if err != nil {
		return database, total, nil //nolint:nilerr // some disks do not tell; then it shows while writing
	}
	if same, known := disk.Same(folder, s.Config.Data); same || !known {
		free -= s.Config.KeepFree // a backup must not take the room that the server needs
	}
	// The rows are packed to a third or less.
	if need := database/2 + total + total/1000 + 10_000_000; free < need {
		return 0, 0, fmt.Errorf("%w: it needs about %s, and %s can be used on the disk with %s", ErrRoom, Bytes(need), Bytes(max(0, free)), folder)
	}
	return database, total, nil
}

// check reads a backup back. If there is room, it also puts all rows into a new database.
func (r *Runner) check(ctx context.Context, file string, database int64) (rep Report, tried bool, err error) {
	s := r.Site
	b, err := Open(file)
	if err != nil {
		return rep, false, fmt.Errorf("%w: %w", ErrCheck, err)
	}
	defer b.Close()
	if err := b.UnlockWithKeyFile(s.Keys); err != nil {
		return rep, false, fmt.Errorf("%w: %w", ErrCheck, err)
	}
	free, err := s.Free(s.Config.Data)
	if tried = err != nil || free-s.Config.KeepFree >= database*3/2+10_000_000; tried {
		rep, err = r.tryRows(ctx, b)
		if disk.IsFull(err) || errors.Is(err, store.ErrFull) {
			tried = false // somebody else took the room
		}
	}
	if !tried {
		rep.Contents, err = b.all(ctx, target{})
	}
	switch {
	case errors.Is(err, crypto.ErrWrongKey): // of the server, whose key file is another one's
	case err != nil:
		err = fmt.Errorf("%w: %w", ErrCheck, err)
	}
	return rep, tried, err
}

func (r *Runner) tryRows(ctx context.Context, b *File) (Report, error) {
	tmp, clear, err := work(r.Site.Config.Data)
	if err != nil {
		return Report{}, err
	}
	defer clear()
	db, rep, err := b.scratch(ctx, tmp, r.Site.Log)
	if err != nil {
		return rep, err
	}
	return rep, db.Close()
}

// Updating is for site.Config.BeforeUpdate. It copies the database before a new version of the program changes it.
// Files are not in this backup: a new version does not touch them.
func Updating(ctx context.Context, u site.Update) error {
	s := u.Site
	var p Plan
	if err := s.DB.Read(ctx, func(t *store.Tx) (err error) { p, err = ReadPlan(t); return err }); err != nil {
		return err
	}
	r := New(s)
	made, _, err := r.make(ctx, BeforeUpdate, false, p.Lock, u.From)
	if err != nil {
		return err
	}
	s.Log.Info("this version of Obhijatra uses the data for the first time, so the database was copied first",
		"version", site.Version, "before", u.From, "backup", filepath.Join(r.Folder(), made.Name))
	r.rotate(BeforeUpdate, keepUpdates)
	return nil
}

// keepUpdates is how many of the backups that were made before an update stay.
const keepUpdates = 3

var fileName = regexp.MustCompile(`^obhijatra-\d{4}-\d{2}-\d{2}-\d{4}(-before-update)?(-\d{1,4})?\.zip$`)

// newName returns a name that says when and why, and that is free.
func newName(folder string, now time.Time, kind string) string {
	name := "obhijatra-" + now.Format("2006-01-02-1504")
	if kind == BeforeUpdate {
		name += "-before-update"
	}
	for n := 1; ; n++ {
		full := name + ".zip"
		if n > 1 {
			full = fmt.Sprintf("%s-%d.zip", name, n)
		}
		if _, err := os.Lstat(filepath.Join(folder, full)); errors.Is(err, fs.ErrNotExist) || n > 9998 {
			return full
		}
	}
}

// Item is a backup in the folder.
type Item struct {
	Name  string
	Bytes int64
	Info  Info
	// Readable is false for a file with the name of a backup that is none.
	Readable bool
}

// List returns the backups in the folder, newest first.
func (r *Runner) List() ([]Item, error) {
	entries, err := os.ReadDir(r.Folder())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	var out []Item
	for _, e := range entries {
		if !fileName.MatchString(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		st, err := e.Info()
		if err != nil {
			continue // it was removed since
		}
		i := Item{Name: e.Name(), Bytes: st.Size(), Info: Info{MadeAt: st.ModTime().UnixMilli()}}
		if b, err := Open(filepath.Join(r.Folder(), e.Name())); err == nil {
			i.Info, i.Readable = b.Info, true
			_ = b.Close()
		}
		out = append(out, i)
	}
	slices.SortStableFunc(out, func(a, b Item) int { return int(b.Info.MadeAt - a.Info.MadeAt) })
	return out, nil
}

// rotate removes the oldest of the backups that this server made for a reason, except the newest ones.
func (r *Runner) rotate(kind string, keep int) {
	if kind == Manual {
		return
	}
	list, err := r.List()
	if err != nil {
		r.Site.Log.Error("cannot look for old backups", "error", err)
		return
	}
	n := 0
	for _, i := range list {
		if !i.Readable || i.Info.Site != r.Site.ID || i.Info.Kind != kind {
			continue
		}
		if n++; n <= keep {
			continue
		}
		if err := os.Remove(filepath.Join(r.Folder(), i.Name)); err != nil {
			r.Site.Log.Error("cannot remove an old backup", "file", i.Name, "error", err)
		}
	}
}

// OpenFile opens a backup in the folder by its name, for downloading.
func (r *Runner) OpenFile(name string) (*os.File, error) {
	if !fileName.MatchString(name) {
		return nil, store.ErrNotFound
	}
	f, err := os.Open(filepath.Join(r.Folder(), name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, store.ErrNotFound
	}
	return f, err
}

// Remove deletes a backup in the folder.
func (r *Runner) Remove(name string) error {
	if !fileName.MatchString(name) {
		return store.ErrNotFound
	}
	err := os.Remove(filepath.Join(r.Folder(), name))
	if errors.Is(err, fs.ErrNotExist) {
		return store.ErrNotFound
	}
	return err
}
