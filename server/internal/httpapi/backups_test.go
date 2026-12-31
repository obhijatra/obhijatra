// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/ops"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

const backups = "/api/v1/backups"

// works lets the server make backups until the test ends.
func (w *world) works() {
	ctx, stop := context.WithCancel(w.t.Context())
	done := make(chan struct{})
	go func() { defer close(done); w.api.Backups.Run(ctx) }()
	w.t.Cleanup(func() { stop(); <-done })
}

func (b *browser) backups() (out BackupsOut) {
	b.t.Helper()
	b.ok("GET", backups, nil, &out)
	return out
}

// idle waits until no backup is being made.
func (b *browser) idle(clk *testkit.Clock) (out BackupsOut) {
	b.t.Helper()
	until(b.t, "the backup is done", func() bool {
		clk.Add(time.Second) // keeps the speed limit out of the way
		out = b.backups()
		return out.Doing == nil
	})
	return out
}

func waitsForServer(b *browser) (kinds []string) {
	b.t.Helper()
	var out []WaitingOut
	b.ok("GET", "/api/v1/waiting", nil, &out)
	for _, x := range out {
		if x.Project == "" {
			kinds = append(kinds, x.Kind)
		}
	}
	return kinds
}

func TestBackupsOnTheWebsite(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		w.works()
		owner := w.as("Own Er", authz.RoleOwner, "")

		// Before anybody has set them up.
		out := owner.backups()
		if out.Lock != nil || !out.MayLock || out.Concern != "none" || out.Next != 0 || len(out.Items) != 0 || out.Good != nil || out.Folder != s.Config.BackupFolder() || out.Clock.Time != "06:00" {
			t.Errorf("at first: %+v", out)
		}
		if got := waitsForServer(owner); len(got) != 0 {
			t.Errorf("there is nothing yet that a backup could save, and the overview says %q", got)
		}
		owner.fails("POST", backups, nil, "backup_no_lock")

		// A code locks nothing until somebody has kept it.
		var first, code BackupCode
		owner.ok("POST", backups+"/code", nil, &first)
		if owner.backups().Lock != nil {
			t.Error("the code counts before anybody has kept it")
		}
		c.Add(time.Second)
		owner.ok("POST", backups+"/code", nil, &code)
		owner.fails("POST", backups+"/code/kept", BackupCodeKept{first.Since}, "backup_code_gone")
		owner.ok("POST", backups+"/code/kept", BackupCodeKept{code.Since}, nil)
		owner.fails("POST", backups+"/code/kept", BackupCodeKept{code.Since}, "backup_code_gone")

		// The first backup is made at once.
		out = owner.idle(c)
		if out.Concern != "" || out.Lock == nil || out.Lock.Kind != "code" || out.Lock.Since != code.Since || len(out.Items) != 1 || out.Good == nil || !out.Good.Tried {
			t.Fatalf("after the first: %+v", out)
		}
		if i := out.Items[0]; i.Opens != "present" || i.Kind != backup.Manual || !i.Files || i.Broken || i.Other || i.Version != site.Version || i.Name != out.Good.Name || i.Bytes != out.Good.Bytes {
			t.Errorf("%+v", i)
		}
		if got := waitsForServer(owner); len(got) != 0 {
			t.Errorf("the overview says %q", got)
		}
		// The next one, by the clock of the server.
		if next := time.UnixMilli(out.Next).UTC().Format("2 15:04"); next != "27 02:00" {
			t.Errorf("the next one comes at %s", next)
		}

		// What is downloaded opens with the code.
		at := backups + "/" + out.Items[0].Name
		res := owner.stream("GET", at, nil)
		got, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Disposition") != "attachment; filename="+out.Items[0].Name || int64(len(got)) != out.Items[0].Bytes {
			t.Fatal(res.StatusCode, res.Header, len(got), err)
		}
		if _, err := zip.NewReader(bytes.NewReader(got), int64(len(got))); err != nil {
			t.Error(err)
		}
		file := filepath.Join(t.TempDir(), "x.zip")
		if err := os.WriteFile(file, got, 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := backup.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		if err := b.UnlockWithCode(first.Code); err == nil {
			t.Error("the code that nobody kept opens it")
		}
		if err := b.UnlockWithCode(code.Code); err != nil {
			t.Error(err)
		}
		owner.logged("backup.downloaded")

		// With a new code the old backup still opens with the old one.
		c.Add(11 * time.Minute)
		owner.fails("POST", backups+"/code", nil, "confirm_password")
		owner.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)
		key, err := age.GenerateHybridIdentity()
		if err != nil {
			t.Fatal(err)
		}
		owner.fails("POST", backups+"/key", BackupKeyIn{"age1xyz"}, "key:backup_key_invalid")
		owner.ok("POST", backups+"/key", BackupKeyIn{" " + key.Recipient().String() + "\n"}, nil)
		out = owner.idle(c)
		if out.Lock.Kind != "key" || out.Lock.Fingerprint == "" || len(out.Items) != 2 || out.Items[0].Opens != "present" || out.Items[1].Opens != "older" {
			t.Errorf("with a key: %+v", out)
		}

		// Settings, which nobody may overwrite unseen.
		n := BackupSettingsIn{backup.Settings{Every: "week", At: "22:30", Weekday: 4, Keep: 3}, out.Revision}
		var saved BackupsOut
		owner.ok("PUT", backups+"/settings", n, &saved)
		if saved.Settings.Settings != n.Settings || saved.Revision == out.Revision || time.UnixMilli(saved.Next).UTC().Format("Monday 15:04") != "Thursday 22:30" {
			t.Errorf("saved as %+v", saved)
		}
		if status, body := owner.do("PUT", backups+"/settings", n); status != 409 {
			t.Errorf("an old page saves over newer settings: %d %s", status, body)
		}
		n.Revision, n.At = saved.Revision, "25:00"
		owner.fails("PUT", backups+"/settings", n, "at:time_invalid")
		n.At, n.Every = "02:00", "off"
		owner.ok("PUT", backups+"/settings", n, &saved)
		if saved.Next != 0 {
			t.Error("there is a next one although they are off")
		}

		owner.ok("DELETE", at, nil, nil)
		owner.fails("DELETE", at, nil, "not_found")
		owner.fails("GET", at, nil, "not_found")
		owner.fails("GET", backups+"/keys.json", nil, "not_found")
		if out := owner.backups(); len(out.Items) != 1 {
			t.Errorf("%+v", out.Items)
		}

		// Long without a backup.
		c.Add(40 * 24 * time.Hour)
		owner.ok("POST", "/api/v1/login", LoginIn{Email: "own.er@example.org", Password: testkit.Password}, nil)
		if got := waitsForServer(owner); !slices.Equal(got, []string{"backup_old"}) {
			t.Errorf("the overview says %q", got)
		}
	})
}

// A backup that did not work is on the page and on the overview.
func TestABackupThatFailed(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	w.works()
	owner := w.as("Own Er", authz.RoleOwner, "")
	s.Free = func(string) (int64, error) { return 5_000, nil }
	var code BackupCode
	owner.ok("POST", backups+"/code", nil, &code)
	owner.ok("POST", backups+"/code/kept", BackupCodeKept{code.Since}, nil)
	out := owner.idle(c)
	if out.Concern != "failed" || out.Failed != "room" || out.FailedAt == 0 || out.Good != nil || *out.Free != 5_000 {
		t.Errorf("%+v", out)
	}
	if out.Next != out.FailedAt+time.Hour.Milliseconds() {
		t.Errorf("it is tried again at %s", time.UnixMilli(out.Next).UTC())
	}
	if got := waitsForServer(owner); !slices.Contains(got, "backup_failed") {
		t.Errorf("the overview says %q", got)
	}
	// Then it is due, and stays so while nobody makes it.
	c.Add(3 * time.Hour)
	owner = w.as("Other Owner", authz.RoleOwner, "")
	if out := owner.backups(); out.Doing == nil && out.Next != c.Now().UnixMilli() {
		t.Errorf("it is tried again at %s, and now it is %s", time.UnixMilli(out.Next).UTC(), c.Now())
	}
	// A file in the place of the folder.
	s.Config.Backups = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(s.Config.Backups, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := owner.backups(); !out.Unreadable {
		t.Errorf("%+v", out)
	}
}

// Who only looks after backups cannot choose what opens them: with that and a backup they would read everything.
func TestWhoMayOpenBackups(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		w.works()
		person := func(name string, caps ...authz.Cap) *browser {
			role := store.Role{ID: id.New(), Scope: "site", Name: name, Caps: caps, CreatedAt: 1}
			w.tx(func(t *store.Tx) error { return t.PutRole(role) })
			return w.as(name, role.ID, "")
		}
		helper := person("Back Up", authz.BackupManage)
		nearly := person("Nearly All", slices.DeleteFunc(authz.Every(), func(x authz.Cap) bool { return x == authz.AuditRead })...)
		for name, b := range map[string]*browser{"who looks after backups": helper, "who may do all but one thing": nearly} {
			if b.backups().MayLock {
				t.Errorf("%s may choose what opens the backups", name)
			}
			b.fails("POST", backups+"/code", nil, "not_allowed")
			b.fails("POST", backups+"/code/kept", BackupCodeKept{1}, "not_allowed")
			b.fails("POST", backups+"/key", BackupKeyIn{"age1"}, "not_allowed")
		}
		owner := w.as("Own Er", authz.RoleOwner, "")
		var code BackupCode
		owner.ok("POST", backups+"/code", nil, &code)
		// The same try asked again gets another code, because no answer with a code in it is kept anywhere.
		try := id.New()
		_, first := owner.again(try, "POST "+backups+"/code", asJSON, "")
		status, second := owner.again(try, "POST "+backups+"/code", asJSON, "")
		if err := json.Unmarshal([]byte(second), &code); status != 200 || err != nil || first == second || len(code.Code) < 20 {
			t.Errorf("%d %q, then %q", status, first, second)
		}
		owner.ok("POST", backups+"/code/kept", BackupCodeKept{code.Since}, nil)
		owner.idle(c)
		helper.ok("POST", backups, nil, nil)
		out := helper.idle(c)
		if len(out.Items) != 2 {
			t.Errorf("%+v", out.Items)
		}
		helper.ok("DELETE", backups+"/"+out.Items[0].Name, nil, nil)
	})
}

// The code or key outlives the role of whoever chose it.
func TestWhoIsOwnerForAWhileCannotOpenBackups(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		guest, _ := testkit.Person(t, s, "Guest Person", "", "")
		w.holds(guest.ID, authz.RoleOwner, "", authz.Rows{Kind: "all"}, c.Now().Add(24*time.Hour).UnixMilli())
		b := w.signIn(guest)
		if b.backups().MayLock {
			t.Error("the page offers it")
		}
		b.fails("POST", backups+"/code", nil, "not_allowed")
		b.fails("POST", backups+"/code/kept", BackupCodeKept{1}, "not_allowed")
		b.fails("POST", backups+"/key", BackupKeyIn{"age1"}, "not_allowed")
		if !w.as("Own Er", authz.RoleOwner, "").backups().MayLock {
			t.Error("an owner for good may")
		}
	})
}

// The overview speaks of backups that nobody has set up from the first record on, and of nothing else.
func TestBackupsAreMissedFromTheFirstRecordOn(t *testing.T) {
	eachRecords(t, func(w *records) {
		if got := waitsForServer(w.as("Own Er", authz.RoleOwner, "")); !slices.Equal(got, []string{"backup_none"}) {
			w.t.Errorf("the overview says %q", got)
		}
	})
}

// What is not there is not deleted, and the audit log does not say that it was.
func TestDeletingABackup(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Own Er", authz.RoleOwner, "")
		const name = "obhijatra-2026-12-01-0200.zip"
		entries := func() (n int) {
			var out AuditPage
			owner.ok("GET", "/api/v1/audit?action=backup.removed", nil, &out)
			return len(out.Entries)
		}
		owner.fails("DELETE", backups+"/"+name, nil, "not_found")
		if entries() != 0 {
			t.Error("the audit log says that it was deleted")
		}
		// A folder of that name cannot be a backup.
		file := filepath.Join(s.Config.BackupFolder(), name)
		if err := os.MkdirAll(filepath.Join(file, "inside"), 0o700); err != nil {
			t.Fatal(err)
		}
		owner.fails("DELETE", backups+"/"+name, nil, "not_found")
		if err := errors.Join(os.RemoveAll(file), os.WriteFile(file, []byte("x"), 0o600)); err != nil {
			t.Fatal(err)
		}
		owner.ok("DELETE", backups+"/"+name, nil, nil)
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) || entries() != 1 {
			t.Error(err, entries())
		}
	})
}

// The clocks change before the next backup, and the page tells its time by the clock as it will be then.
func TestTheNextBackupIsInSummerTime(t *testing.T) {
	s, c := testkit.Open(t, "")
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	lock, _, err := backup.NewLock(1)
	if err != nil {
		t.Fatal(err)
	}
	now := c.Now()
	saturday := time.Date(now.Year()+1, 3, 31, 20, 0, 0, 0, zone)
	for saturday.Weekday() != time.Saturday || saturday.AddDate(0, 0, 1).Month() != time.March {
		saturday = saturday.AddDate(0, 0, -1)
	}
	s.Clock = func() time.Time { return saturday }
	w := newWorld(t, s, c)
	owner := w.as("Own Er", authz.RoleOwner, "")
	w.tx(func(t *store.Tx) error {
		return errors.Join(backup.SaveLock(t, lock, 1, backup.Asked{By: authz.System}, s.ID),
			backup.SaveSettings(t, backup.Settings{Every: "day", At: "05:00", Keep: 7}, 1),
			t.PutSetting("backup.state", backup.State{Good: &backup.Made{At: saturday.UnixMilli(), LockedSince: 1}, Scheduled: saturday.UnixMilli()}, 1))
	})
	out := owner.backups()
	if out.Clock.Zone != "+01:00" || out.NextZone != "+02:00" || time.UnixMilli(out.Next).In(zone).Format("Mon 15:04") != "Sun 05:00" {
		t.Errorf("%+v", out)
	}
}

// The disk for backups is not connected, so the page says that and nothing about the files.
func TestTheDiskForBackupsIsNotConnected(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	owner := w.as("Own Er", authz.RoleOwner, "")
	lock, _, err := backup.NewLock(1)
	if err != nil {
		t.Fatal(err)
	}
	s.Config.Backups = filepath.Join(t.TempDir(), "stick")
	good := &backup.Made{Name: "obhijatra-2026-12-01-0200.zip", At: c.Now().UnixMilli(), LockedSince: 1}
	w.tx(func(t *store.Tx) error {
		return errors.Join(backup.SaveLock(t, lock, 1, backup.Asked{By: authz.System}, s.ID), t.PutSetting("backup.state", backup.State{Good: good, Disks: map[string]string{s.Config.Backups: "/media/stick"}}, 1))
	})
	if out := owner.backups(); !out.Away || out.Unreadable || out.SameDisk || out.Free != nil || out.Good == nil {
		t.Errorf("%+v", out)
	}
	s.Config.Backups = t.TempDir() // another folder is a decision
	if out := owner.backups(); out.Away || !out.SameDisk || out.Free == nil {
		t.Errorf("%+v", out)
	}
}

// The page goes on asking while a backup is due, which it sees from these two times.
func TestWhatIsDueNowIsNotLaterThanNow(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	owner := w.as("Own Er", authz.RoleOwner, "")
	lock, _, err := backup.NewLock(1)
	if err != nil {
		t.Fatal(err)
	}
	w.tx(func(t *store.Tx) error {
		return backup.SaveLock(t, lock, 1, backup.Asked{By: authz.System}, s.ID)
	})
	s.Clock = func() time.Time { c.Add(time.Millisecond); return c.Now() } // time goes on between two looks
	if out := owner.backups(); out.Next == 0 || out.Next > out.Clock.Now {
		t.Errorf("due at %d, and now it is %d", out.Next, out.Clock.Now)
	}
}

// Files that the server does not have any more, or cannot read, are not in a backup. Whoever sees only the
// overview has to hear of it.
func TestFilesAreMissingInTheBackup(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	owner := w.as("Own Er", authz.RoleOwner, "")
	if _, _, err := s.StoreFile(t.Context(), strings.NewReader("a picture"), 100); err != nil {
		t.Fatal(err)
	}
	lock, _, err := backup.NewLock(1)
	if err != nil {
		t.Fatal(err)
	}
	w.tx(func(t *store.Tx) error {
		return backup.SaveLock(t, lock, 1, backup.Asked{By: authz.System}, s.ID)
	})
	for _, want := range []string{"", "missing"} {
		if want != "" {
			if err := os.RemoveAll(filepath.Join(s.Config.Data, site.FilesFolder)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.api.Backups.Make(t.Context(), backup.Manual, backup.Asked{By: authz.System}); err != nil {
			t.Fatal(err)
		}
		var waiting []WaitingOut
		owner.ok("GET", "/api/v1/waiting", nil, &waiting)
		out, told := owner.backups(), slices.ContainsFunc(waiting, func(x WaitingOut) bool { return x.Kind == "backup_missing" && x.Count == c.Now().UnixMilli() })
		if out.Concern != want || told != (want != "") {
			t.Errorf("%q: %q %+v", want, out.Concern, waiting)
		}
	}
}

func TestTheServerItself(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		w.api.Chores = ops.New(s.Clock, s.Log, []ops.Job{{ID: "files", Name: "files", Every: time.Hour, Do: func(context.Context) (int, error) { return 0, nil }}})
		if _, _, err := s.StoreFile(t.Context(), strings.NewReader("a picture"), 100); err != nil {
			t.Fatal(err)
		}
		c.Add(time.Hour)
		owner := w.as("Own Er", authz.RoleOwner, "")
		free := int64(70_000)
		s.Config.KeepFree, s.Free = 50_000, func(string) (int64, error) { return free, nil }
		var out ServerOut
		owner.ok("GET", "/api/v1/server", nil, &out)
		started := c.Now().Add(-time.Hour).UnixMilli()
		if out.Version != site.Version || out.System != runtime.GOOS+"/"+runtime.GOARCH || out.Started != started || out.DatabaseBytes < 50_000 || out.Files != 1 || out.FileBytes != 9 ||
			*out.Free != 70_000 || out.KeepFree != 50_000 || out.Full || !slices.Equal(out.Chores, []Chore{{ID: "files"}}) || out.Clock.Time != "07:00" || out.Clock.Zone != "+00:00" {
			t.Errorf("%+v", out)
		}
		if want := map[store.Kind]string{store.SQLite: "sqlite", store.Postgres: "postgres"}[s.DB.Kind()]; out.Database != want {
			t.Errorf("%q is %q", out.Database, want)
		}
		free = 40_000
		if owner.ok("GET", "/api/v1/server", nil, &out); !out.Full {
			t.Error("the disk is full, and the page does not say so")
		}
		s.Config.KeepFree = 0
		if owner.ok("GET", "/api/v1/server", nil, &out); out.Free != nil {
			t.Error("nobody looks after the disk, and the page says how much is free")
		}

		res := w.as("No Body", "", "").stream("GET", "/api/v1/licences", nil)
		text, err := io.ReadAll(res.Body)
		if err != nil || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
			t.Fatal(res.Header, err)
		}
		for _, name := range []string{"Go and its standard library", "filippo.io/age@", "github.com/ncruces/go-sqlite3@", "github.com/jackc/pgx/v5@"} {
			if !strings.Contains(string(text), name) {
				t.Errorf("the licence of %s is missing", name)
			}
		}
	})
}
