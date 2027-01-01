// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// tree is what is in a folder: the names of all files with what is in them.
func tree(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() == "backup.lock" || d.Name() == "lock" {
				return err
			}
			b, err := os.ReadFile(p)
			out[p] = string(b)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func differ(a, b map[string]string) (names []string) {
	for n := range a {
		if b[n] != a[n] {
			names = append(names, n)
		}
	}
	for n := range b {
		if _, ok := a[n]; !ok {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names
}

// Wherever putting back breaks off, what was there comes back, and the next attempt works.
func TestPuttingBackBreaksOff(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		files := fill(t, s)
		code := lock(t, s)
		_, name := makeOne(t, s)
		c := s.Config
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		// Another server is there, with a key file and a certificate of its own.
		dir := t.TempDir()
		old := c
		old.Data, old.KeyFile = filepath.Join(dir, "data"), filepath.Join(dir, "keys", "keys.json")
		if c.DatabaseURL != "" {
			old.DatabaseURL = testkit.Postgres(t)
		}
		other, err := site.Open(t.Context(), old)
		if err != nil {
			t.Fatal(err)
		}
		if err := other.Certificates().Put(t.Context(), "old.example.org", []byte("made up")); err != nil {
			t.Fatal(err)
		}
		if err := other.Close(); err != nil {
			t.Fatal(err)
		}
		was := tree(t, dir)

		restore := func() (backup.Report, error) {
			t.Helper()
			c := old
			if c.DatabaseURL != "" {
				c.DatabaseURL = testkit.Postgres(t)
			}
			b := openFile(t, name)
			if err := b.UnlockWithCode(code); err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			return b.Restore(t.Context(), c, true)
		}
		errOff := errors.New("made to fail")
		moves := 0
		backup.Renames(t, func(from, to string) error { moves++; return os.Rename(from, to) })
		if _, err := restore(); err != nil {
			t.Fatal(err)
		}
		if changed := differ(was, tree(t, dir)); len(changed) == 0 {
			t.Fatal("nothing was put back")
		}
		if done, err := backup.Undo(old); !done || err != nil {
			t.Fatal(done, err)
		}
		if changed := differ(was, tree(t, dir)); len(changed) != 0 {
			t.Fatalf("not as it was after going back: %q", changed)
		}
		if done, err := backup.Undo(old); done || err != nil {
			t.Fatal("something was left to undo:", done, err)
		}
		all := moves / 2 // the rest was for going back
		if all < 5 {
			t.Fatal("only this many moves:", all)
		}
		for fails := 1; fails <= all; fails++ {
			// One move fails, and everything goes back at once.
			n := 0
			backup.Renames(t, func(from, to string) error {
				if n++; n == fails {
					return errOff
				}
				return os.Rename(from, to)
			})
			if _, err := restore(); !errors.Is(err, errOff) || errors.Is(err, backup.ErrHalfWay) {
				t.Fatalf("move %d: %v", fails, err)
			}
			if changed := differ(was, tree(t, dir)); len(changed) != 0 {
				t.Fatalf("move %d failed, and this is not as it was: %q", fails, changed)
			}
			// From one move on nothing works any more, as if the power were gone. Going back breaks off too.
			for back := range 3 {
				n = 0
				backup.Renames(t, func(from, to string) error {
					if n++; n >= fails {
						return errOff
					}
					return os.Rename(from, to)
				})
				if _, err := restore(); !errors.Is(err, backup.ErrHalfWay) {
					if fails == 1 && errors.Is(err, errOff) { // nothing had been moved
						break
					}
					t.Fatalf("off at move %d: %v", fails, err)
				}
				if _, err := site.Open(t.Context(), old); err == nil || !strings.Contains(err.Error(), "restore --undo") {
					t.Fatal("opened half a server:", err)
				}
				n = 0
				backup.Renames(t, func(from, to string) error {
					if n++; n > back {
						return errOff
					}
					return os.Rename(from, to)
				})
				if _, err := backup.Undo(old); err != nil && !errors.Is(err, backup.ErrHalfWay) {
					t.Fatal(err)
				}
				backup.Renames(t, os.Rename)
				if _, err := backup.Undo(old); err != nil {
					t.Fatal(err)
				}
				if changed := differ(was, tree(t, dir)); len(changed) != 0 {
					t.Fatalf("off at move %d and again when going back: %q", fails, changed)
				}
			}
		}
		// The next attempt does not need Undo.
		n := 0
		backup.Renames(t, func(from, to string) error {
			if n++; n > 4 {
				return errOff
			}
			return os.Rename(from, to)
		})
		if _, err := restore(); !errors.Is(err, backup.ErrHalfWay) {
			t.Fatal(err)
		}
		backup.Renames(t, os.Rename)
		r, err := restore()
		if err != nil || r.Lost != 0 || r.KeptKeys == "" {
			t.Fatalf("%+v %v", r, err)
		}
		for _, sha := range files {
			if _, err := os.Stat(filepath.Join(old.Data, site.FilesFolder, sha[:2], sha[2:4], sha)); err != nil {
				t.Error(err)
			}
		}
	})
}

// A backup made before an update has no files. They are found wherever this server has them.
func TestFilesThatTheBackupDoesNotHave(t *testing.T) {
	was := site.Version
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		defer func() { site.Version = was }()
		files := fill(t, s)
		code := lock(t, s)
		c := s.Config
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		c.BeforeUpdate = backup.Updating
		site.Version = "9.9"
		s, err := site.Open(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		list, err := os.ReadDir(c.BackupFolder())
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		restore := func(c site.Config, want int64) backup.Report {
			t.Helper()
			if c.DatabaseURL != "" {
				c.DatabaseURL = testkit.Postgres(t)
			}
			b := openFile(t, filepath.Join(c.BackupFolder(), list[0].Name()))
			if err := b.UnlockWithCode(code); err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			r, err := b.Restore(t.Context(), c, true)
			if err != nil || r.Lost != want {
				t.Fatalf("%d are missing, want %d: %+v %v", r.Lost, want, r, err)
			}
			if err := backup.Restored(c); err != nil {
				t.Fatal(err)
			}
			for _, sha := range files {
				_, err := os.Stat(filepath.Join(c.Data, site.FilesFolder, sha[:2], sha[2:4], sha))
				if (want == 0) != (err == nil) {
					t.Error(err)
				}
			}
			return r
		}
		// The key file is not where it should be: the backup has the keys.
		elsewhere := c
		elsewhere.KeyFile = filepath.Join(t.TempDir(), "keys.json")
		first := restore(elsewhere, 0)
		// The files are only in the folder with what was there before.
		if err := os.RemoveAll(filepath.Join(c.Data, site.FilesFolder)); err != nil {
			t.Fatal(err)
		}
		r := restore(c, 0)
		if !slices.Contains(r.Looked, filepath.Join(first.Kept, site.FilesFolder)) {
			t.Errorf("%q", r.Looked)
		}
		// They are those of another server, which other keys open.
		keys, err := crypto.NewKeys()
		if err != nil {
			t.Fatal(err)
		}
		strange, err := keys.EncryptSecret("somewhere", []byte("something"))
		if err != nil {
			t.Fatal(err)
		}
		for _, sha := range files {
			err := filepath.WalkDir(c.Data, func(p string, d os.DirEntry, err error) error {
				if err == nil && d.Name() == sha {
					return os.WriteFile(p, strange, 0o600)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := os.RemoveAll(filepath.Join(c.Data, site.FilesFolder)); err != nil {
			t.Fatal(err)
		}
		restore(c, 3)
	})
}

// The key file was put in its place first, and the data folder is empty or not there at all.
func TestPuttingBackBesideTheKeyFile(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		fill(t, s)
		_, name := makeOne(t, s)
		c := elsewhere(t, testkitURL(t, s))
		if err := s.Keys.Save(c.KeyFile); err != nil {
			t.Fatal(err)
		}
		b := openFile(t, name)
		if err := b.UnlockWithKeyFile(s.Keys); err != nil {
			t.Fatal(err)
		}
		if r, err := b.Restore(t.Context(), c, false); err != nil || r.NewKeys || r.Kept != "" || r.Lost != 0 {
			t.Errorf("%+v %v", r, err)
		}
		if left := leftOver(t, c.Data); left != "restore-not-finished" {
			t.Error("left in the data folder:", left)
		}
	})
}

// Putting back and making a backup use the same place for their work.
func TestPuttingBackWhileABackupIsMade(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	_, name := makeOne(t, s)
	l, err := disk.Lock(filepath.Join(s.Config.Data, "backup.lock"))
	if err != nil {
		t.Fatal(err)
	}
	b := openFile(t, name)
	if err := b.UnlockWithKeyFile(s.Keys); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Restore(t.Context(), s.Config, true); !errors.Is(err, backup.ErrBusy) {
		t.Error("both at a time:", err)
	}
	r := backup.New(s)
	if err := r.Start(operator); !errors.Is(err, backup.ErrBusy) || r.Doing() != nil {
		t.Error("both at a time:", err)
	}
	_ = l.Close()
	if err := r.Start(operator); err != nil {
		t.Error(err)
	}
	// It lets go of the file when it has made the backup.
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { r.Run(ctx); close(over) }()
	for end := time.Now().Add(time.Minute); r.Doing() != nil && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-over
	if r.Doing() != nil || len(names(t, r, backup.Manual)) != 2 {
		t.Error("the backup that could begin at last was not made")
	}
}

func names(t *testing.T, r *backup.Runner, kind string) (out []string) {
	t.Helper()
	list, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range list {
		if i.Info.Kind == kind {
			out = append(out, i.Name)
		}
	}
	return out
}

func every(t *testing.T, s *site.Site, n backup.Settings) {
	t.Helper()
	if err := s.DB.Write(t.Context(), func(tx *store.Tx) error { return backup.SaveSettings(tx, n, 1) }); err != nil {
		t.Fatal(err)
	}
}

// Whatever the clock did, the backup that was made just now stays.
func TestAWrongClock(t *testing.T) {
	s, c := testkit.Open(t, "")
	lock(t, s)
	r := backup.New(s)
	every(t, s, backup.Settings{Every: "day", At: "02:00", Keep: 3})
	make := func() string {
		t.Helper()
		made, err := r.Make(t.Context(), backup.Scheduled, operator)
		if err != nil {
			t.Fatal(err)
		}
		now := names(t, r, backup.Scheduled)
		if !slices.Contains(now, made.Name) || len(now) > 3 {
			t.Fatalf("made %s, and there are %q", made.Name, now)
		}
		c.Add(24 * time.Hour)
		return made.Name
	}
	const year = 365 * 24 * time.Hour
	c.Add(year) // ahead
	for range 4 {
		make()
	}
	c.Add(-year)
	if got := plan(t, s).Concern(c.Now()); got != "old" {
		t.Errorf("a backup of next year counts: %q", got)
	}
	var last []string
	for range 4 {
		last = append(last, make())
	}
	if got := names(t, r, backup.Scheduled); !reflect.DeepEqual(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(last[1:]))) {
		t.Errorf("there are %q, made were %q", got, last)
	}
	c.Add(-2 * year) // the battery of the clock is empty
	for range 4 {
		make()
	}
}

// The disk for backups is pulled out, and the server's own disk shows in its place.
func TestTheDiskForBackupsIsGone(t *testing.T) {
	s, _ := testkit.Open(t, "")
	stick, err := os.MkdirTemp("/dev/shm", "obhijatra-test-")
	if err != nil {
		t.Skip("no second disk here:", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(stick) })
	if same, known := disk.Same(stick, s.Config.Data); same || !known {
		t.Skip("no second disk here")
	}
	lock(t, s)
	s.Config.Backups = filepath.Join(t.TempDir(), "stick")
	plug := func() {
		t.Helper()
		if err := os.Symlink(stick, s.Config.Backups); err != nil {
			t.Fatal(err)
		}
	}
	plug()
	r := backup.New(s)
	if made, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil || made.Name == "" {
		t.Fatalf("%+v %v", made, err)
	}
	if err := os.Remove(s.Config.Backups); err != nil {
		t.Fatal(err)
	}
	gone := func() {
		t.Helper()
		if _, err := r.Make(t.Context(), backup.Scheduled, operator); !errors.Is(err, backup.ErrAway) {
			t.Error("made without the disk:", err)
		}
		if p := plan(t, s); p.State.Failed != "away" || !r.Away(p) {
			t.Errorf("%+v", p.State)
		}
	}
	gone()
	if _, err := os.Stat(s.Config.Backups); !errors.Is(err, os.ErrNotExist) {
		t.Error("made a folder in the place of the disk:", err)
	}
	if err := os.Mkdir(s.Config.Backups, 0o700); err != nil {
		t.Fatal(err)
	}
	gone()
	if err := os.Remove(s.Config.Backups); err != nil {
		t.Fatal(err)
	}
	plug()
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil || r.Away(plan(t, s)) {
		t.Error("the disk is back:", err)
	}
	// Another folder is a decision.
	was := s.Config.Backups
	s.Config.Backups = filepath.Join(t.TempDir(), "here")
	if made, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil || r.Away(plan(t, s)) {
		t.Errorf("%+v %v", made, err)
	}
	// It does not make the server forget the disk.
	s.Config.Backups = was
	if err := os.Remove(was); err != nil {
		t.Fatal(err)
	}
	gone()
	// On another computer nobody can know which disk there should be.
	if err := s.DB.Write(t.Context(), func(tx *store.Tx) error { return backup.Moved(tx, 1) }); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil {
		t.Error("after putting back:", err)
	}
}

// Another disk is in the place of the old one, and has nothing on it.
func TestANewDiskForBackups(t *testing.T) {
	s, _ := testkit.Open(t, "")
	var disks [2]string
	for i := range disks {
		var err error
		if disks[i], err = os.MkdirTemp("/dev/shm", "obhijatra-test-"); err != nil {
			t.Skip("no second disk here:", err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(disks[i]) })
	}
	if same, known := disk.Same(disks[0], s.Config.Data); same || !known {
		t.Skip("no second disk here")
	}
	lock(t, s)
	place := filepath.Join(t.TempDir(), "stick")
	s.Config.Backups = filepath.Join(place, "obhijatra")
	r := backup.New(s)
	for _, d := range disks {
		if err := errors.Join(os.RemoveAll(place), os.Symlink(d, place)); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil {
			t.Fatal(err)
		}
		if list, err := os.ReadDir(filepath.Join(d, "obhijatra")); err != nil || len(list) != 1 {
			t.Error(list, err)
		}
	}
	if err := os.Remove(place); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); !errors.Is(err, backup.ErrAway) {
		t.Error("made without the disk:", err)
	}
}

// Backups on the disk with the data go with it to another computer, where disks begin somewhere else.
func TestBackupsNextToTheData(t *testing.T) {
	s, _ := testkit.Open(t, "")
	lock(t, s)
	r := backup.New(s)
	if disk.Begins(r.Folder()) != disk.Begins(s.Config.Data) {
		t.Skip("another disk is mounted here")
	}
	for range 2 {
		makeOne(t, s)
		p := plan(t, s)
		if len(p.State.Disks) != 0 || r.Away(p) {
			t.Errorf("%+v", p.State)
		}
		// Before the folder came here it was on a disk of its own.
		p.State.Disks = map[string]string{r.Folder(): disk.Begins(s.Config.Data)}
		if err := s.DB.Write(t.Context(), func(tx *store.Tx) error { return tx.PutSetting("backup.state", p.State, 1) }); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWhatWasStoppedIsNoted(t *testing.T) {
	s, c := testkit.Open(t, "")
	fill(t, s)
	lock(t, s)
	r := backup.New(s)
	due := func(want bool) {
		t.Helper()
		if got, err := r.Due(t.Context()); err != nil || got != want {
			t.Errorf("%v %v", got, err)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	s.Free = func(string) (int64, error) { stop(); return 1 << 50, nil }
	if _, err := r.Make(ctx, backup.Manual, operator); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s.Free = disk.Free
	c.Add(10 * time.Minute)
	due(false) // perhaps it was the backup that brought the computer down
	if p := plan(t, s); p.State.Failed != "stopped" || p.Concern(c.Now()) != "failed" {
		t.Errorf("%+v", p.State)
	}
	c.Add(time.Hour)
	due(true)
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil {
		t.Fatal(err)
	}
	due(false)
	if p := plan(t, s); p.State.Failed != "" {
		t.Errorf("%+v", p.State)
	}
}

// Backups that the present code does not open are no backups for whoever has only that code.
func TestANewCode(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := backup.New(s)
	every(t, s, backup.Settings{Every: "off", At: "02:00", Keep: 7})
	check := func(due bool, concern string) {
		t.Helper()
		if got, err := r.Due(t.Context()); err != nil || got != due {
			t.Errorf("due: %v %v", got, err)
		}
		if got := plan(t, s).Concern(c.Now()); got != concern {
			t.Errorf("concern: %q", got)
		}
	}
	makeOne(t, s)
	c.Add(time.Hour)
	lock(t, s)
	check(true, "")
	c.Add(26 * time.Hour)
	check(true, "old")
	makeOne(t, s)
	check(false, "")
}

// If the server cannot remember what it did, it does not begin again every minute.
func TestTheResultCannotBeNoted(t *testing.T) {
	s, c := testkit.Open(t, "")
	lock(t, s)
	r := backup.New(s)
	err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
		_, err := tx.Exec("CREATE TRIGGER no_state BEFORE INSERT ON settings WHEN NEW.key = 'backup.state' BEGIN SELECT RAISE(ABORT, 'made to fail'); END")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	made := 0
	for range 90 {
		due, err := r.Due(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if due {
			made++
			if _, err := r.Make(t.Context(), backup.Scheduled, operator); err == nil {
				t.Fatal("the test does not keep the result from being saved")
			}
		}
		c.Add(time.Minute)
	}
	if made != 2 {
		t.Errorf("%d backups in 90 minutes", made)
	}
}

// Somebody wants fewer backups because there is too little room, and then there is room.
func TestFewerMakesRoom(t *testing.T) {
	s, c := testkit.Open(t, "")
	fill(t, s)
	lock(t, s)
	r := backup.New(s)
	every(t, s, backup.Settings{Every: "day", At: "02:00", Keep: 5})
	for range 5 {
		if _, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil {
			t.Fatal(err)
		}
		c.Add(24 * time.Hour)
	}
	s.Free = func(string) (int64, error) {
		if len(names(t, r, backup.Scheduled)) > 3 {
			return 0, nil
		}
		return 1 << 50, nil
	}
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); !errors.Is(err, backup.ErrRoom) {
		t.Fatal(err)
	}
	if n := len(names(t, r, backup.Scheduled)); n != 5 {
		t.Fatalf("%d are left, and nobody wanted fewer than 5", n)
	}
	every(t, s, backup.Settings{Every: "day", At: "02:00", Keep: 3})
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); err != nil {
		t.Fatal(err)
	}
	if n := len(names(t, r, backup.Scheduled)); n != 3 {
		t.Errorf("%d are left", n)
	}
	// The newest good one stays until there is a newer one, also if the clock was wrong when it was made.
	c.Add(500 * 24 * time.Hour)
	made, err := r.Make(t.Context(), backup.Scheduled, operator)
	if err != nil {
		t.Fatal(err)
	}
	c.Add(-500 * 24 * time.Hour)
	every(t, s, backup.Settings{Every: "day", At: "02:00", Keep: 1})
	s.Free = func(string) (int64, error) { return 0, nil }
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); !errors.Is(err, backup.ErrRoom) {
		t.Fatal(err)
	}
	if left := names(t, r, backup.Scheduled); !slices.Contains(left, made.Name) {
		t.Errorf("%s is gone: %q", made.Name, left)
	}
}

// Both make theirs at the same time of day, as two servers with the usual settings do.
func TestTwoServersAtTheSameTime(t *testing.T) {
	a, clock := testkit.Open(t, "")
	b, _ := testkit.Open(t, "")
	a.Config.Backups = t.TempDir()
	b.Config.Backups, b.Clock = a.Config.Backups, clock.Now
	made := map[string]bool{}
	for range 3 {
		names := make(chan string, 2)
		for _, s := range []*site.Site{a, b} {
			go func() {
				m, err := backup.New(s).Make(t.Context(), backup.Manual, operator)
				if err != nil {
					t.Error(err)
				}
				names <- s.ID + m.Name
			}()
		}
		for range 2 {
			made[<-names] = true
		}
	}
	list, err := backup.New(a).List()
	if err != nil || len(list) != 6 {
		t.Fatalf("%d backups, and 6 were made: %v", len(list), err)
	}
	for _, i := range list {
		if !made[i.Info.Site+i.Name] {
			t.Errorf("%s is not of the server that made it", i.Name)
		}
	}
}

// Nothing can note that a backup begins, so none is made, and whoever looks after them learns of it.
func TestTheLockCannotBeOpened(t *testing.T) {
	s, c := testkit.Open(t, "")
	lock(t, s)
	r := backup.New(s)
	in := filepath.Join(s.Config.Data, "backup.lock")
	if err := os.Mkdir(in, 0o700); err != nil {
		t.Fatal(err)
	}
	r.Look(t.Context())
	if p := plan(t, s); p.State.Failed != "other" || p.Concern(c.Now()) != "failed" {
		t.Errorf("%+v", p.State)
	}
	if due, err := r.Due(t.Context()); due || err != nil {
		t.Error("tries again at once:", err)
	}
	if err := os.Remove(in); err != nil {
		t.Fatal(err)
	}
	c.Add(time.Hour)
	r.Look(t.Context())
	if p := plan(t, s); p.State.Failed != "" || p.State.Good == nil {
		t.Errorf("%+v", p.State)
	}
}

// The disk with the data begins to fail. A backup without one photo is better than none.
func TestAFileThatCannotBeRead(t *testing.T) {
	s, c := testkit.Open(t, "")
	files := fill(t, s)
	lock(t, s)
	in := filepath.Join(s.Config.Data, site.FilesFolder, files[1][:2])
	if err := errors.Join(os.RemoveAll(in), os.WriteFile(in, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	made, name := makeOne(t, s)
	if got := made.Contents; got.Files != 2 || got.Missing+got.Damaged != 1 || !slices.Contains(got.Named, files[1]) {
		t.Errorf("%+v", got)
	}
	if got := plan(t, s).Concern(c.Now()); got != "missing" {
		t.Errorf("concern: %q", got)
	}
	b := openFile(t, name)
	if err := b.UnlockWithKeyFile(s.Keys); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Try(t.Context(), t.TempDir(), nil); err != nil {
		t.Error(err)
	}
}

func TestWhyABackupCouldNotBeWritten(t *testing.T) {
	const file = "stick/obhijatra-2026-12-25-0200.zip.part"
	tooLarge, tooMany := syscall.EFBIG, syscall.EMFILE
	if runtime.GOOS == "windows" {
		tooLarge, tooMany = 223, 4
	}
	for _, x := range []struct {
		err  error
		want error
	}{
		{&os.PathError{Op: "write", Path: file, Err: syscall.EIO}, backup.ErrFolder},
		{&os.PathError{Op: "write", Path: file, Err: tooLarge}, backup.ErrLarge},
		{&os.PathError{Op: "open", Path: "data/files/aa", Err: tooMany}, nil},
	} {
		got := backup.Writing(x.err, file)
		for _, one := range []error{backup.ErrFolder, backup.ErrLarge, backup.ErrRoom} {
			if errors.Is(got, one) != (one == x.want) { //nolint:errorlint // this one and no other
				t.Errorf("%v is %v", x.err, got)
			}
		}
	}
}

// A copy of the server on another computer uses the same folder.
func TestTwoServersInOneFolder(t *testing.T) {
	s, c := testkit.Open(t, "")
	lock(t, s)
	every(t, s, backup.Settings{Every: "day", At: "02:00", Keep: 2})
	r := backup.New(s)
	make := func(r *backup.Runner) string {
		t.Helper()
		made, err := r.Make(t.Context(), backup.Scheduled, operator)
		if err != nil {
			t.Fatal(err)
		}
		return made.Name
	}
	first, second := make(r), make(r)
	twin := elsewhere(t, "")
	twin.Backups, twin.Clock = r.Folder(), s.Clock
	b := openFile(t, filepath.Join(r.Folder(), second))
	if err := b.UnlockWithKeyFile(s.Keys); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Restore(t.Context(), twin, false); err != nil {
		t.Fatal(err)
	}
	if err := backup.Restored(twin); err != nil {
		t.Fatal(err)
	}
	other, err := site.Open(t.Context(), twin)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	c.Add(time.Hour)
	for range 3 {
		make(backup.New(other))
	}
	left := names(t, r, backup.Scheduled)
	if len(left) != 4 || !slices.Contains(left, first) || !slices.Contains(left, second) {
		t.Errorf("%q", left)
	}
}

// While files that nothing needs any more are removed, none is missing.
func TestBackupWhileFilesAreRemoved(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		fill(t, s)
		lock(t, s)
		for round := range 3 {
			for i := range 60 {
				if _, _, err := s.StoreFile(t.Context(), strings.NewReader(fmt.Sprint("nobody needs ", round, i)), 1000); err != nil {
					t.Fatal(err)
				}
			}
			c.Add(72 * time.Hour)
			done := make(chan error)
			go func() {
				n, err := s.CleanFiles(t.Context())
				if err == nil && n != 60 && runtime.GOOS != "windows" { // there a file that the backup reads stays
					err = fmt.Errorf("only %d were removed", n)
				}
				done <- err
			}()
			made, name := makeOne(t, s)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if made.Contents.Missing+made.Contents.Damaged != 0 {
				t.Errorf("%+v", made.Contents)
			}
			// Put back, it does not ask for files that nothing needs either.
			to := elsewhere(t, "")
			b := openFile(t, name)
			if err := b.UnlockWithKeyFile(s.Keys); err != nil {
				t.Fatal(err)
			}
			if r, err := b.Restore(t.Context(), to, false); err != nil || r.Lost != 0 || r.Took != 0 {
				t.Errorf("%+v %v", r, err)
			}
		}
	})
}

// Windows lets nobody open a file for the moment in which it is removed. Here a link to itself stands for such a file.
// The one is soon there again, the other is no longer needed, and the third cannot be opened at all.
func TestBackupOfFilesThatCannotBeOpenedForAMoment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights there; TestBackupWhileFilesAreRemoved meets the real thing")
	}
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		files := fill(t, s)
		spare, _, err := s.StoreFile(t.Context(), strings.NewReader("nobody needs this"), 1000)
		if err != nil {
			t.Fatal(err)
		}
		place := func(sha string) string { return filepath.Join(s.Config.Data, "files", sha[:2], sha[2:4], sha) }
		for _, sha := range []string{files[0], files[1], spare} {
			if err := errors.Join(os.Rename(place(sha), place(sha)+".away"), os.Symlink(sha, place(sha))); err != nil {
				t.Fatal(err)
			}
		}
		done := make(chan error)
		go func() {
			time.Sleep(300 * time.Millisecond)
			done <- errors.Join(os.Rename(place(files[0])+".away", place(files[0])),
				s.DB.Write(t.Context(), func(tx *store.Tx) error { return tx.ForgetBlob(spare) }))
		}()
		made, _ := makeOne(t, s)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if c := made.Contents; c.Files != 2 || c.Missing != 0 || c.Damaged != 1 || !slices.Equal(c.Named, files[1:2]) {
			t.Errorf("%+v", c)
		}
	})
}

// What gives the key back is damaged. Whoever tries the backup with the key file learns of it too.
func TestDamageWhereTheCodeIs(t *testing.T) {
	s, _ := testkit.Open(t, "")
	lock(t, s)
	_, name := makeOne(t, s)
	good, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"code.age", "keys.age"} {
		b := slices.Clone(good)
		b[bytes.Index(b, []byte(part))+len(part)+60] ^= 1
		file := filepath.Join(t.TempDir(), "damaged.zip")
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		f := openFile(t, file)
		if err := f.UnlockWithKeyFile(s.Keys); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Try(t.Context(), t.TempDir(), nil); !errors.Is(err, backup.ErrDamaged) {
			t.Errorf("%s: %v", part, err)
		}
	}
}

// Signs that mean something in a search for files are ordinary letters in the name of a folder.
func TestFoldersWithBrackets(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	c := s.Config
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "office [new")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(c.Data, filepath.Join(dir, "data")); err != nil {
		t.Fatal(err)
	}
	c.Data = filepath.Join(dir, "data")
	c.Backups = filepath.Join(dir, "stick [office]")
	s, err := site.Open(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, name := makeOne(t, s)
	mark, err := os.ReadFile(filepath.Join(c.Data, "backup-mark"))
	if err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(c.Backups, "obhijatra-2026-12-25-0200.zip."+string(mark[len(mark)-12:])+".part")
	if err := os.WriteFile(left, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	makeOne(t, s)
	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Error("left there:", err)
	}
	b := openFile(t, name)
	if err := b.UnlockWithKeyFile(s.Keys); err != nil {
		t.Fatal(err)
	}
	if r, err := b.Restore(t.Context(), site.Config{Data: filepath.Join(dir, "other]"), KeyFile: c.KeyFile}, false); err != nil || r.Files != 3 {
		t.Errorf("%+v %v", r, err)
	}
}

// Anybody can make a file that looks like a backup from outside.
func TestFilesFromStrangers(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	lock(t, s)
	_, name := makeOne(t, s)
	z, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, text := range []string{"0.1\\u001b[2J", strings.Repeat("9", 200), "০.১"} {
		file := filepath.Join(t.TempDir(), "odd.zip")
		repack(t, z, file, func(part string, content []byte) []byte {
			if part != "backup.json" {
				return content
			}
			return bytes.Replace(content, []byte(site.Version), []byte(text), 1)
		})
		if _, err := backup.Open(file); !errors.Is(err, backup.ErrNotBackup) {
			t.Errorf("%q: %v", text, err)
		}
	}
	for _, mode := range []os.FileMode{os.ModeSymlink | 0o777, os.ModeDir | 0o700} {
		file := filepath.Join(t.TempDir(), "odd.zip")
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		out := zip.NewWriter(f)
		for _, e := range z.File {
			if err := out.Copy(e); err != nil {
				t.Fatal(err)
			}
		}
		h := &zip.FileHeader{Name: "more"}
		h.SetMode(mode)
		if _, err = out.CreateHeader(h); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(out.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
		if _, err := backup.Open(file); !errors.Is(err, backup.ErrNotBackup) {
			t.Errorf("%v: %v", mode, err)
		}
	}
	// With the public key of the server, which is no secret inside it, somebody packs something else.
	for _, odd := range []tar.Header{{Name: "files/" + strings.Repeat("a", 64), Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}, {Name: "certificates/big", Typeflag: tar.TypeReg, Size: 1 << 40}} {
		file := filepath.Join(t.TempDir(), "odd.zip")
		repack(t, z, file, func(part string, content []byte) []byte {
			if part != "data.tar.age" {
				return content
			}
			r, err := crypto.Open(bytes.NewReader(content), s.Keys.Backup())
			if err != nil {
				t.Fatal(err)
			}
			in := tar.NewReader(r)
			h, err := in.Next()
			if err != nil {
				t.Fatal(err)
			}
			var plain bytes.Buffer
			out := tar.NewWriter(&plain)
			if err := out.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(out, in); err != nil {
				t.Fatal(err)
			}
			if err := out.WriteHeader(&odd); err != nil {
				t.Fatal(err)
			}
			_ = out.Flush()
			sealed, err := crypto.Seal(plain.Bytes(), s.Keys.Backup().Recipient())
			if err != nil {
				t.Fatal(err)
			}
			return sealed
		})
		b := openFile(t, file)
		if err := b.UnlockWithKeyFile(s.Keys); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Try(t.Context(), t.TempDir(), nil); !errors.Is(err, backup.ErrDamaged) || !strings.Contains(err.Error(), "cannot be in it") {
			t.Errorf("%s: %v", odd.Name, err)
		}
	}
}
