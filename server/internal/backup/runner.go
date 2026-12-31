// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/id"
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
	// LockedSince is when the code or key that opens it was chosen, 0 for only the key file.
	LockedSince int64  `json:"locked_since,omitempty"`
	disk        string // where the disk begins that it is on, or ""
}

// State is what the server remembers of its backups. The files themselves may be on another disk by now.
type State struct {
	// Good is the newest backup of everything that passed all checks.
	Good *Made `json:"good,omitempty"`
	// Scheduled is when the newest one was made by itself.
	Scheduled int64 `json:"scheduled"`
	// Failed is why the last attempt failed, or "": room, away, folder, large, check, stopped or other.
	Failed   string `json:"failed,omitempty"`
	FailedAt int64  `json:"failed_at,omitempty"`
	// Disks holds, for each folder that a good backup came into, where its disk began. See Away.
	Disks map[string]string `json:"disks,omitempty"`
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

// covered says that there is a good backup that the present code or key opens.
func (p Plan) covered() bool {
	return p.Lock != nil && p.State.Good != nil && p.State.Good.LockedSince == p.Lock.Since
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
	since := func(at int64) int64 {
		if at > now.Add(24*time.Hour).UnixMilli() {
			return 0 // the clock was wrong then, and nobody knows when it was
		}
		return at
	}
	last := since(p.Lock.Since)
	if p.covered() {
		last = max(last, since(p.State.Good.At))
	} else {
		most = 25 * time.Hour // the first one with a new code is made at once
	}
	if now.Sub(time.UnixMilli(last)) > most {
		return "old"
	}
	if g := p.State.Good; g != nil && !g.Contents.whole() {
		return "missing"
	}
	return ""
}

// Worry is Concern, except that on a new server other things come first than the backups.
func (p Plan) Worry(t *store.Tx, now time.Time) (string, error) {
	why := p.Concern(now)
	if why == "none" {
		if any, err := t.AnySubmission(); err != nil || !any {
			return "", err
		}
	}
	return why, nil
}

// ErrBusy means that a backup is being made already.
var ErrBusy = errors.New("a backup is being made already")

// ErrRoom means that there is too little room for a backup.
var ErrRoom = errors.New("not enough room for a backup")

// ErrFolder means that nothing can be written into the folder for backups.
var ErrFolder = errors.New("the folder for backups cannot be used")

// ErrAway means that the backups have been on a disk of their own, and that it is not connected.
var ErrAway = errors.New("the disk for backups is not connected")

// ErrLarge means that the disk for backups takes no file as large as a backup.
var ErrLarge = errors.New("the disk for backups takes no file as large as this")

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

	asked  chan Asked
	mu     sync.Mutex
	doing  *Progress
	lock   *hold // while doing is set
	failed int64 // when the last attempt failed, also if that could not be saved
}

// New returns a runner. Nothing happens by itself until Run is called.
func New(s *site.Site) *Runner { return &Runner{Site: s, asked: make(chan Asked, 1)} }

// Run makes the backups that are due and those that Start asks for, until ctx ends.
func (r *Runner) Run(ctx context.Context) {
	if err := r.brokenOff(ctx); err != nil && ctx.Err() == nil {
		r.Site.Log.Error("cannot find out whether the last backup broke off", "error", err)
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case who := <-r.asked:
			r.do(ctx, Manual, who)
		case <-tick.C:
			r.look(ctx)
		}
	}
}

// look makes a backup if one is due.
func (r *Runner) look(ctx context.Context) {
	due, err := r.due(ctx)
	if err != nil {
		if ctx.Err() == nil {
			r.Site.Log.Error("cannot find out whether a backup is due", "error", err)
		}
		return
	}
	if !due {
		return
	}
	switch err := r.begin(); {
	case err == nil:
		r.do(ctx, Scheduled, Asked{By: authz.System})
	case !errors.Is(err, ErrBusy):
		// Nobody is there to read an answer, so it has to be found on the website.
		r.Site.Log.Error("no backup could be made", "error", err)
		if err := r.failure(ctx, err); err != nil && ctx.Err() == nil {
			r.Site.Log.Error("cannot remember that no backup could be made", "error", err)
		}
	}
}

// failure notes that a backup could not even begin.
func (r *Runner) failure(ctx context.Context, why error) error {
	at := r.Site.Clock.Ms()
	err := r.note(ctx, func(state *State, now int64) { at = now; state.Failed, state.FailedAt = reason(why), now }, nil)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed = at
	return err
}

// retry is how long after a failure the next attempt is made by itself.
const retry = time.Hour

func (r *Runner) plan(ctx context.Context) (p Plan, err error) {
	return p, r.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		p, err = ReadPlan(t)
		return err
	})
}

func (r *Runner) due(ctx context.Context) (bool, error) {
	_ = r.brokenOff(ctx) // what is wrong here is also in the way of the next backup, which tells
	p, err := r.plan(ctx)
	if err != nil {
		return false, err
	}
	next := r.Next(p)
	return !next.IsZero() && !next.After(r.Site.Clock()), nil
}

// Next returns when the next backup is made by itself: now if one is due, and the zero time for never.
func (r *Runner) Next(p Plan) time.Time {
	now := r.Site.Clock()
	next := now
	switch {
	case p.Lock == nil:
		return time.Time{}
	case !p.covered():
		// At once: whoever has the present code can open nothing yet.
	case p.Settings.Every == "off":
		return time.Time{}
	default:
		last := int64(0)
		for _, at := range []int64{p.State.Scheduled, p.State.Good.At} {
			if at <= now.UnixMilli() { // else the clock was wrong then
				last = max(last, at)
			}
		}
		if last >= p.Settings.slot(now).UnixMilli() {
			next = p.Settings.Next(now)
		}
	}
	r.mu.Lock()
	failed := r.failed
	r.mu.Unlock()
	if p.State.Failed != "" {
		failed = max(failed, p.State.FailedAt)
	}
	if at := time.UnixMilli(failed); !at.After(now) && next.Before(at.Add(retry)) {
		next = at.Add(retry).In(now.Location())
	}
	return next
}

// brokenOff notes that a backup which had begun never ended, unless another program is still making it.
func (r *Runner) brokenOff(ctx context.Context) error {
	if st, err := os.Stat(filepath.Join(r.Site.Config.Data, backupLock)); err != nil || st.Size() == 0 {
		return nil //nolint:nilerr // none was ever made here
	}
	l, err := lockBackups(r.Site.Config.Data)
	if err != nil {
		if errors.Is(err, ErrBusy) {
			return nil
		}
		return err
	}
	defer l.Close()
	began := l.began()
	if began == 0 {
		return nil
	}
	err = r.note(ctx, func(state *State, now int64) { state.Failed, state.FailedAt = "stopped", min(began, now) }, nil)
	if err != nil {
		return err
	}
	return l.end()
}

// begin takes the only place for a backup, in this program and beside others that use the same data.
func (r *Runner) begin() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.doing != nil {
		return ErrBusy
	}
	l, err := lockBackups(r.Site.Config.Data)
	if err != nil {
		return err
	}
	r.lock = l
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
		_ = r.lock.Close()
		r.doing, r.lock = nil, nil
		r.mu.Unlock()
	}()
	if _, err := r.once(ctx, r.lock, kind, who); err != nil && ctx.Err() == nil {
		r.Site.Log.Error("no backup could be made", "folder", r.Folder(), "error", err)
	}
}

// Folder is where the backups are.
func (r *Runner) Folder() string { return r.Site.Config.BackupFolder() }

// Make makes a complete backup now, checks it, removes the oldest ones and notes in the database how it went.
func (r *Runner) Make(ctx context.Context, kind string, who Asked) (Made, error) {
	l, err := lockBackups(r.Site.Config.Data)
	if err != nil {
		return Made{}, err
	}
	defer l.Close()
	return r.once(ctx, l, kind, who)
}

// once does what Make does. The caller holds the lock.
func (r *Runner) once(ctx context.Context, l *hold, kind string, who Asked) (made Made, err error) {
	s := r.Site
	p, err := r.plan(ctx)
	if err != nil {
		return made, err
	}
	if err := l.begin(s.Clock.Ms()); err != nil {
		s.Log.Warn("cannot note that a backup begins", "error", err) // no reason to do without one
	}
	var clean bool
	made, clean, err = r.make(ctx, kind, true, p, site.Version)
	// More may be there than should be: somebody wants fewer since, or they were kept because files were missing.
	// The last good one stays also if the clock was wrong when it was made: there is no other yet.
	if errors.Is(err, ErrRoom) && p.State.Good != nil && p.State.Good.Contents.whole() && r.rotate(Scheduled, p.Settings.Keep, p.State.Good.Name) > 0 {
		made, clean, err = r.make(ctx, kind, true, p, site.Version)
	}
	if ctx.Err() != nil {
		return made, cmp.Or(err, ctx.Err())
	}
	_ = l.end()
	ended := s.Clock.Ms()
	noted := r.note(ctx, func(state *State, now int64) {
		ended = now
		if err != nil {
			state.Failed, state.FailedAt = reason(err), now
			return
		}
		state.Failed, state.FailedAt, state.Good = "", 0, &made
		if kind == Scheduled {
			state.Scheduled = made.At
		}
		switch made.disk {
		case "":
		case disk.Begins(s.Config.Data):
			// It goes where the data goes, also onto a computer whose disks are divided differently.
			delete(state.Disks, r.Folder())
		default:
			if state.Disks == nil {
				state.Disks = map[string]string{}
			}
			state.Disks[r.Folder()] = made.disk
		}
	}, func(t *store.Tx, now int64) error {
		if err != nil {
			return nil
		}
		return audit.Append(t, now, who.By, audit.Event{Action: "backup.made", ObjectKind: "site", ObjectID: s.ID, IP: who.IP,
			Details: map[string]any{"name": made.Name, "bytes": made.Bytes, "kind": kind}})
	})
	r.mu.Lock()
	r.failed = 0
	if err != nil || noted != nil {
		r.failed = ended
	}
	r.mu.Unlock()
	if err != nil {
		return made, errors.Join(err, noted)
	}
	s.Log.Info("made a backup", "file", filepath.Join(r.Folder(), made.Name), "bytes", made.Bytes, "holds", made.Contents.Summary(), "seconds", made.TookMs/1000)
	if !made.Contents.whole() {
		s.Log.Error("some stored files are missing or damaged, so they are not in the backup. Older backups are kept: they may still have them",
			"files", made.Contents.Missing+made.Contents.Damaged, "first", made.Contents.Named[0])
	}
	if clean {
		r.rotate(kind, p.Settings.Keep, made.Name)
	}
	if noted != nil {
		return made, fmt.Errorf("the backup %s was made, but the server cannot remember it: %w", made.Name, noted)
	}
	return made, nil
}

// note changes what the server remembers of its backups, and does what is in more with it.
func (r *Runner) note(ctx context.Context, change func(state *State, now int64), more func(t *store.Tx, now int64) error) error {
	return r.Site.DB.Write(ctx, func(t *store.Tx) error {
		p, err := ReadPlan(t)
		if err != nil {
			return err
		}
		now := r.Site.Clock.Ms()
		change(&p.State, now)
		if err := t.PutSetting(stateKey, p.State, now); err != nil || more == nil {
			return err
		}
		return more(t, now)
	})
}

func reason(err error) string {
	switch {
	case errors.Is(err, ErrRoom):
		return "room"
	case errors.Is(err, ErrAway):
		return "away"
	case errors.Is(err, ErrLarge):
		return "large"
	case errors.Is(err, ErrFolder):
		return "folder"
	case errors.Is(err, ErrCheck):
		return "check"
	}
	return "other"
}

// backupLock is the file in the data folder that keeps two programs from making backups of the same data at
// the same time. While one is made, its time is in it.
const backupLock = "backup.lock"

// hold is that lock while this program has it.
type hold struct {
	f *os.File // nil where the disk knows no locks
}

func lockBackups(data string) (*hold, error) {
	f, err := disk.Lock(filepath.Join(data, backupLock))
	switch {
	case errors.Is(err, disk.ErrLocked):
		return nil, ErrBusy
	case errors.Is(err, errors.ErrUnsupported):
		return &hold{}, nil
	case err != nil:
		return nil, err
	}
	return &hold{f}, nil
}

func (h *hold) Close() error {
	if h.f == nil {
		return nil
	}
	return h.f.Close()
}

// begin notes when a backup begins. If the program is stopped before end is called, the next one finds that.
func (h *hold) begin(now int64) error {
	if h.f == nil {
		return nil
	}
	_, err := h.f.WriteAt([]byte(strconv.FormatInt(now, 10)), 0)
	return errors.Join(err, h.f.Sync()) // it is for a power cut above all
}

func (h *hold) end() error {
	if h.f == nil {
		return nil
	}
	return errors.Join(h.f.Truncate(0), h.f.Sync())
}

// began returns when a backup began that never ended, or 0.
func (h *hold) began() int64 {
	if h.f == nil {
		return 0
	}
	text, _ := io.ReadAll(io.NewSectionReader(h.f, 0, 20))
	at, _ := strconv.ParseInt(string(text), 10, 64)
	return at
}

// placeFile holds the mark of this data folder. Two servers with the same data, such as one that was put back on a
// second computer, may use one folder for backups, and neither may remove those of the other.
const placeFile = "backup-mark"

// NewPlace is for data that was copied from another place in another way than with a backup: the copy has the mark
// of the first one, which may still be in use.
func NewPlace(c site.Config) error {
	if err := os.Remove(filepath.Join(c.Data, placeFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Moved is for data that was put back: whatever disks there were for the backups before, here may be others.
func Moved(t *store.Tx, now int64) error {
	p, err := ReadPlan(t)
	if err != nil || p.State.Disks == nil {
		return err
	}
	p.State.Disks = nil
	return t.PutSetting(stateKey, p.State, now)
}

// place returns that mark, and makes it when it is needed for the first time.
func (r *Runner) place() (string, error) {
	file := filepath.Join(r.Site.Config.Data, placeFile)
	b, err := os.ReadFile(file)
	if err == nil && id.Valid(string(b)) {
		return string(b), nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	mark := id.Random()
	return mark, disk.WriteFile(file, []byte(mark), 0o600)
}

// Away reports whether the last backup in this folder went to a disk that is not connected now. What is at the place
// of the folder then belongs to the disk that the other one was mounted on, or there is no such drive. A new, empty
// disk in the place of the old one is as good.
func (r *Runner) Away(p Plan) bool {
	was := p.State.Disks[r.Folder()]
	if was == "" {
		return false
	}
	now := disk.Begins(r.Folder())
	return now == "" || !disk.Within(now, was)
}

// make writes a backup and checks it. clean says that nothing was wrong with the server's files either. The caller
// holds the lock.
func (r *Runner) make(ctx context.Context, kind string, files bool, p Plan, version string) (made Made, clean bool, err error) {
	s, began, now := r.Site, time.Now(), r.Site.Clock()
	folder := s.Config.BackupFolder()
	if r.Away(p) {
		return made, false, fmt.Errorf("%w: %s was on another disk than the one that is there now. Connect that disk again, or another one in its place, which may be empty. If backups should be on this disk from now on, name another folder with --backups", ErrAway, folder)
	}
	if err := disk.MkdirAll(folder); err != nil {
		return made, false, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	mark, err := r.place()
	if err != nil {
		return made, false, err
	}
	tail := "." + mark[len(mark)-12:] + ".part"
	for _, name := range named(folder, "obhijatra-", tail) {
		_ = os.Remove(filepath.Join(folder, name)) // left by a program that ended while it wrote
	}
	size, total, err := r.room(ctx, folder, files)
	if err != nil {
		return made, false, err
	}
	r.say(func(p *Progress) { p.Doing, p.Total = "writing", total })

	made.At = now.UnixMilli()
	name := newName(folder, now, kind)
	part := filepath.Join(folder, name+tail)
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return made, false, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	defer os.Remove(part)
	defer f.Close()
	disk.Uncached(f)
	src := Source{DB: s.DB, Keys: s.Keys, Files: s.Blobs, Certificates: filepath.Join(s.Config.Data, site.CertsFolder), Lock: p.Lock, Log: s.Log,
		Progress: func(n int64) { r.say(func(p *Progress) { p.Done = n }) }}
	contents, err := write(ctx, r.within(f, folder), src, Info{Site: s.ID, Place: mark, MadeAt: made.At, Version: version, Kind: kind, Files: files})
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return made, false, writing(err, part)
	}

	r.say(func(p *Progress) { p.Doing, p.Done = "checking", 0 })
	report, tried, err := r.check(ctx, part, size, p.Lock)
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
	if name, err = putInPlace(part, folder, now, kind); err != nil {
		return made, false, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	made.Name, made.Bytes, made.Tried, made.Contents, made.AuditBroken = name, st.Size(), tried, contents, report.AuditBroken != ""
	made.TookMs, made.disk = time.Since(began).Milliseconds(), disk.Begins(folder)
	if p.Lock != nil {
		made.LockedSince = p.Lock.Since
	}
	if made.AuditBroken {
		s.Log.Error("the audit log was changed or damaged outside Obhijatra", "error", report.AuditBroken)
	}
	return made, contents.whole(), nil
}

// writing says what an error means that ended the writing of a file.
func writing(err error, file string) error {
	var of *fs.PathError
	switch {
	case disk.IsFull(err):
		return fmt.Errorf("%w: %w", ErrRoom, err)
	case disk.IsTooLarge(err):
		return fmt.Errorf("%w: %w", ErrLarge, err)
	case errors.As(err, &of) && of.Path == file:
		return fmt.Errorf("%w: %w", ErrFolder, err)
	}
	return err
}

// putInPlace gives a finished backup its name. Another server may have taken the first choice meanwhile: two
// that use one folder make their backups at the same time of day.
func putInPlace(part, folder string, now time.Time, kind string) (name string, err error) {
	for range 100 {
		name = newName(folder, now, kind)
		file := filepath.Join(folder, name)
		var f *os.File
		if f, err = os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return "", err
		}
		if err = errors.Join(f.Close(), os.Rename(part, file)); err != nil {
			_ = os.Remove(file)
			return "", err
		}
		return name, disk.SyncDir(folder)
	}
	return "", err
}

func same(a, b Contents) bool {
	return store.JSON(a) == store.JSON(b)
}

// roomy ends a backup before it takes the room that the server needs for its work.
type roomy struct {
	io.Writer
	left  func() error
	since int64 // what was written since the last look
}

func (w *roomy) Write(b []byte) (int, error) {
	if w.since += int64(len(b)); w.since > 32<<20 {
		w.since = 0
		if err := w.left(); err != nil {
			return 0, err
		}
	}
	return w.Writer.Write(b)
}

func (r *Runner) within(f *os.File, folder string) io.Writer {
	return &roomy{Writer: f, left: func() error {
		if free, err := r.free(folder); err == nil && free < 0 {
			return fmt.Errorf("%w on the disk with %s", ErrRoom, folder)
		}
		return nil
	}}
}

// free is how many bytes a backup may still take.
func (r *Runner) free(folder string) (int64, error) {
	s := r.Site
	free, err := s.Free(folder)
	if same, known := disk.Same(folder, s.Config.Data); same || !known {
		free -= s.Config.KeepFree // a backup must not take the room that the server needs
	}
	return free, err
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
	free, err := r.free(folder)
	if err != nil {
		return database, total, nil //nolint:nilerr // some disks do not tell; then it shows while writing
	}
	// Rows are packed, to a third as a rule. Those with answers that are encrypted already do not get any
	// smaller, and then it shows while writing.
	if need := database/3 + total + total/1000 + 10_000_000; free < need {
		return 0, 0, fmt.Errorf("%w: it needs about %s, and %s can be used on the disk with %s", ErrRoom, Bytes(need), Bytes(max(0, free)), folder)
	}
	return database, total, nil
}

// check reads a backup back. If there is room, it also puts all rows into a new database.
func (r *Runner) check(ctx context.Context, file string, database int64, lock *Lock) (rep Report, tried bool, err error) {
	s := r.Site
	b, err := Open(file)
	if err != nil {
		return rep, false, fmt.Errorf("%w: %w", ErrCheck, err)
	}
	defer b.Close()
	disk.Uncached(b.f)
	if lock != nil && lock.Secret != nil {
		// Nobody here knows the code. But this is what it opens.
		secret, err := b.small(codeName)
		if err == nil && !bytes.Equal(secret, lock.Secret) {
			err = errors.New("the code would not open it")
		}
		if err != nil {
			return rep, false, fmt.Errorf("%w: %w", ErrCheck, err)
		}
	}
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
	r := New(s)
	l, err := lockBackups(s.Config.Data)
	if err != nil {
		return err
	}
	defer l.Close()
	p, err := r.plan(ctx)
	if err != nil {
		return err
	}
	made, _, err := r.make(ctx, BeforeUpdate, false, p, u.From)
	if err != nil {
		return err
	}
	s.Log.Info("this version of Obhijatra uses the data for the first time, so the database was copied first",
		"version", site.Version, "before", u.From, "backup", filepath.Join(r.Folder(), made.Name))
	r.rotate(BeforeUpdate, keepUpdates, made.Name)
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
	slices.SortStableFunc(out, func(a, b Item) int { return cmp.Compare(b.Info.MadeAt, a.Info.MadeAt) })
	return out, nil
}

// rotate removes the oldest of the backups that this server made for a reason, except the newest ones, and returns
// how many. just is the one that was made just now: it stays whatever the clock says.
func (r *Runner) rotate(kind string, keep int, just string) (removed int) {
	if kind == Manual {
		return 0
	}
	list, err := r.List()
	mark, err2 := r.place()
	if err := errors.Join(err, err2); err != nil {
		r.Site.Log.Error("cannot look for old backups", "error", err)
		return 0
	}
	now := r.Site.Clock.Ms()
	// How new it is. One of a time that has not come yet was made when the clock was wrong, at a time that
	// nobody knows, so it goes first.
	rank := func(i Item) int {
		switch {
		case i.Name == just:
			return 0
		case i.Info.MadeAt <= now:
			return 1
		}
		return 2
	}
	list = slices.DeleteFunc(list, func(i Item) bool {
		return !i.Readable || i.Info.Site != r.Site.ID || i.Info.Place != mark || i.Info.Kind != kind
	})
	slices.SortStableFunc(list, func(a, b Item) int { return cmp.Compare(rank(a), rank(b)) })
	for _, i := range list[min(keep, len(list)):] {
		if err := os.Remove(filepath.Join(r.Folder(), i.Name)); err != nil {
			r.Site.Log.Error("cannot remove an old backup", "file", i.Name, "error", err)
			continue
		}
		removed++
	}
	return removed
}

// named returns the names in a folder that begin and end with something.
func named(folder, begin, end string) (names []string) {
	list, _ := os.ReadDir(folder)
	for _, e := range list {
		if strings.HasPrefix(e.Name(), begin) && strings.HasSuffix(e.Name(), end) {
			names = append(names, e.Name())
		}
	}
	return names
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

// Has reports whether a backup of this name is in the folder.
func (r *Runner) Has(name string) bool {
	if !fileName.MatchString(name) {
		return false
	}
	st, err := os.Lstat(filepath.Join(r.Folder(), name))
	return err == nil && st.Mode().IsRegular()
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
