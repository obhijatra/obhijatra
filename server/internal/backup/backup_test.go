// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var operator = backup.Asked{By: authz.System}

// fill puts some of everything on a server and returns the hashes of its files.
func fill(t *testing.T, s *site.Site) []string {
	t.Helper()
	testkit.Settings(t, s, func(n *site.Settings) { n.Name = "Meghna Trust মেঘনা" })
	water := testkit.Project(t, s, "Water “ও” পানি")
	testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	var files []string
	for i := range 3 {
		sha, size, err := s.StoreFile(t.Context(), strings.NewReader(fmt.Sprint("photo ", i, strings.Repeat("x", i*100_000))), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, sha)
		err = s.DB.Write(t.Context(), func(tx *store.Tx) error { return tx.AddFormUpload(water, sha, size, 5, "") })
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Certificates().Put(t.Context(), "survey.example.org", []byte("made up certificate")); err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

// lock chooses a new code for the backups.
func lock(t *testing.T, s *site.Site) (code string) {
	t.Helper()
	l, code, err := backup.NewLock(s.Clock.Ms())
	if err != nil {
		t.Fatal(err)
	}
	save(t, s, l)
	return code
}

func save(t *testing.T, s *site.Site, l backup.Lock) {
	t.Helper()
	if err := s.DB.Write(t.Context(), func(tx *store.Tx) error { return backup.SaveLock(tx, l, 1, operator, s.ID) }); err != nil {
		t.Fatal(err)
	}
}

// make makes a backup and returns the file.
func makeOne(t *testing.T, s *site.Site) (backup.Made, string) {
	t.Helper()
	r := backup.New(s)
	made, err := r.Make(t.Context(), backup.Manual, operator)
	if err != nil {
		t.Fatal(err)
	}
	return made, filepath.Join(r.Folder(), made.Name)
}

func openFile(t *testing.T, name string) *backup.File {
	t.Helper()
	b, err := backup.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

// elsewhere describes a server that is not there yet.
func elsewhere(t *testing.T, databaseURL string) site.Config {
	t.Helper()
	dir := t.TempDir()
	return site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys", "keys.json"), DatabaseURL: databaseURL, Log: slog.New(slog.DiscardHandler)}
}

func plan(t *testing.T, s *site.Site) backup.Plan {
	t.Helper()
	var p backup.Plan
	if err := s.DB.Read(t.Context(), func(tx *store.Tx) (err error) { p, err = backup.ReadPlan(tx); return err }); err != nil {
		t.Fatal(err)
	}
	return p
}

// From each database to each, on a computer that has nothing but the file and the code.
func TestThereAndBack(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		files := fill(t, s)
		code := lock(t, s)
		was := testkit.Rows(t, s.DB)
		made, name := makeOne(t, s)
		if !made.Tried || made.Contents.Files != 3 || made.Contents.Rows["projects"] != 1 || made.Contents.Missing+made.Contents.Damaged != 0 || made.AuditBroken {
			t.Errorf("%+v", made)
		}
		if p := plan(t, s); p.State.Good == nil || p.State.Good.Name != made.Name || p.State.Failed != "" || p.Concern(s.Clock()) != "" {
			t.Errorf("%+v", p.State)
		}
		if left := leftOver(t, s.Config.Data); left != "" {
			t.Error("left in the data folder:", left)
		}
		check := func(t *testing.T, c site.Config) {
			t.Helper()
			b := openFile(t, name)
			if _, err := b.Restore(t.Context(), c, false); !errors.Is(err, backup.ErrLocked) {
				t.Fatal("put back without a key:", err)
			}
			if err := b.UnlockWithCode(" " + strings.ToLower(strings.ReplaceAll(code, "-", " ")) + "\n"); err != nil {
				t.Fatal(err)
			}
			r, err := b.Restore(t.Context(), c, false)
			if err != nil {
				t.Fatal(err)
			}
			if r.Name != "Meghna Trust মেঘনা" || r.Lost != 0 || r.Kept != "" || r.KeptKeys != "" || !r.NewKeys || r.Files != 3 {
				t.Errorf("%+v", r)
			}
			db, err := store.Open(t.Context(), store.Config{URL: c.DatabaseURL, Path: filepath.Join(c.Data, site.DatabaseFile), Key: s.Keys.Database()})
			if err != nil {
				t.Fatal(err)
			}
			got := testkit.Rows(t, db)
			_ = db.Close()
			if !reflect.DeepEqual(got, was) {
				for name := range was {
					if !reflect.DeepEqual(got[name], was[name]) {
						t.Errorf("%s was\n%q\nand is\n%q", name, was[name], got[name])
					}
				}
			}
			if _, err := site.Open(t.Context(), c); err == nil || !strings.Contains(err.Error(), "obhijatra after-restore") {
				t.Fatal("used without the last step:", err)
			}
			if err := backup.Restored(c); err != nil {
				t.Fatal(err)
			}
			again, err := site.Open(t.Context(), c)
			if err != nil {
				t.Fatal(err)
			}
			defer again.Close()
			for _, sha := range files {
				if err := again.Blobs.Check(sha); err != nil {
					t.Error(err)
				}
			}
			if again.ID != s.ID || again.Signer().KID() != s.Signer().KID() {
				t.Error("it is another server")
			}
			if b, err := again.Certificates().Get(t.Context(), "survey.example.org"); err != nil || string(b) != "made up certificate" {
				t.Errorf("certificate: %q %v", b, err)
			}
			if left := leftOver(t, c.Data); left != "" {
				t.Error("left in the data folder:", left)
			}
		}
		t.Run("to sqlite", func(t *testing.T) { check(t, elsewhere(t, "")) })
		if url := testkit.Postgres(t); url != "" {
			t.Run("to postgresql", func(t *testing.T) { check(t, elsewhere(t, url)) })
		}
	})
}

// leftOver names what is in a data folder and should not be.
func leftOver(t *testing.T, dir string) string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		switch n := e.Name(); {
		case strings.HasPrefix(n, site.DatabaseFile), n == site.FilesFolder, n == site.CertsFolder, n == "backup.lock", n == "backup-mark", n == "lock":
		default:
			out = append(out, n)
		}
	}
	return strings.Join(out, " ")
}

func TestWhatOpensABackup(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	_, bare := makeOne(t, s)
	first := lock(t, s)
	_, withFirst := makeOne(t, s)
	second := lock(t, s)
	_, withSecond := makeOne(t, s)
	own, err := crypto.NewSealer()
	if err != nil {
		t.Fatal(err)
	}
	l, err := backup.LockTo(" "+own.Recipient()+"\n", 7)
	if err != nil {
		t.Fatal(err)
	}
	save(t, s, l)
	_, withOwn := makeOne(t, s)
	other, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := crypto.NewSealer()
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, file string
		opens      func(*backup.File) error
		works      bool
	}{
		{"key file, no code", bare, func(b *backup.File) error { return b.UnlockWithKeyFile(s.Keys) }, true},
		{"key file, code", withSecond, func(b *backup.File) error { return b.UnlockWithKeyFile(s.Keys) }, true},
		{"key file, own key", withOwn, func(b *backup.File) error { return b.UnlockWithKeyFile(s.Keys) }, true},
		{"other key file", withFirst, func(b *backup.File) error { return b.UnlockWithKeyFile(other) }, false},
		{"first code on first", withFirst, func(b *backup.File) error { return b.UnlockWithCode(first) }, true},
		{"second code on first", withFirst, func(b *backup.File) error { return b.UnlockWithCode(second) }, false},
		{"first code on second", withSecond, func(b *backup.File) error { return b.UnlockWithCode(first) }, false},
		{"no code", withFirst, func(b *backup.File) error { return b.UnlockWithCode("") }, false},
		{"code where there is none", bare, func(b *backup.File) error { return b.UnlockWithCode(first) }, false},
		{"code instead of the own key", withOwn, func(b *backup.File) error { return b.UnlockWithCode(second) }, false},
		{"own key", withOwn, func(b *backup.File) error { return b.UnlockWithKey(own) }, true},
		{"stranger's key", withOwn, func(b *backup.File) error { return b.UnlockWithKey(stranger) }, false},
		{"own key on a code", withSecond, func(b *backup.File) error { return b.UnlockWithKey(own) }, false},
	} {
		b := openFile(t, c.file)
		err := c.opens(b)
		if c.works && err != nil || !c.works && !errors.Is(err, backup.ErrLocked) {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if c.works {
			if r, err := b.Try(t.Context(), t.TempDir(), nil); err != nil || r.Files != 3 {
				t.Errorf("%s: %+v %v", c.name, r, err)
			}
		}
	}

	if i := openFile(t, withOwn).Info; i.Lock != "key" || i.LockedSince != 7 || i.Fingerprint != crypto.Fingerprint(own.Recipient()) {
		t.Errorf("%+v", i)
	}
	for _, text := range []string{own.Secret(), "# public key: " + own.Recipient() + "\n" + strings.ToLower(own.Secret()) + "\n", own.Secret()[:40] + "\r\n" + own.Secret()[40:]} {
		if k, err := backup.ReadKey(text); err != nil || k.Secret() != own.Secret() {
			t.Errorf("%q: %v", text, err)
		}
	}
	for _, text := range []string{"", own.Recipient(), own.Secret()[:70]} {
		if _, err := backup.ReadKey(text); err == nil {
			t.Errorf("%q was taken for a secret key", text)
		}
	}
	if _, err := backup.LockTo(own.Secret(), 7); !errors.Is(err, backup.ErrRecipient) {
		t.Error("a secret key was taken for a public one:", err)
	}
}

// Nothing that anybody could use shows in the file, and what is written on it cannot be changed.
func TestNothingShowsInABackup(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	code := lock(t, s)
	_, name := makeOne(t, s)
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := os.ReadFile(s.Config.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	secrets := []string{"Meghna", "মেঘনা", "Rina", "rina.das", "photo 1", "survey.example.org", code, strings.ReplaceAll(code, "-", ""),
		plan(t, s).Lock.Recipient, plan(t, s).Lock.Recipient[8:60], s.Keys.Backup().Recipient()}
	for line := range strings.Lines(string(keys)) {
		if _, v, ok := strings.Cut(line, `": "`); ok && !strings.Contains(line, "about") && !strings.Contains(line, "format") {
			secrets = append(secrets, strings.Trim(v, "\",\n"))
		}
	}
	if len(secrets) != 13 {
		t.Fatalf("the test did not find the secrets of the key file: %q", secrets)
	}
	for _, x := range secrets {
		if bytes.Contains(b, []byte(x)) {
			t.Errorf("%q can be read", x)
		}
	}
	z, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var parts []string
	for _, f := range z.File {
		parts = append(parts, f.Name)
	}
	if !slices.Equal(parts, []string{"READ ME FIRST.txt", "backup.json", "code.age", "keys.age", "data.tar.age"}) {
		t.Errorf("%q", parts)
	}
	// The same file, except that it says to be of another day.
	at := bytes.Index(b, []byte(`"made_at": 17`))
	changed := filepath.Join(t.TempDir(), "changed.zip")
	repack(t, z, changed, func(part string, content []byte) []byte {
		if part == "backup.json" {
			return bytes.Replace(content, []byte(`"made_at": 17`), []byte(`"made_at": 18`), 1)
		}
		return content
	})
	if at < 0 {
		t.Fatal("the test does not know the time in the file")
	}
	c := openFile(t, changed)
	if err := c.UnlockWithCode(code); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Try(t.Context(), t.TempDir(), nil); !errors.Is(err, backup.ErrDamaged) {
		t.Error("another day was not noticed:", err)
	}
}

func repack(t *testing.T, z *zip.ReadCloser, to string, change func(part string, content []byte) []byte) {
	t.Helper()
	f, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for _, e := range z.File {
		r, err := e.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if b = change(e.Name, b); b == nil {
			continue
		}
		p, err := w.CreateHeader(&zip.FileHeader{Name: e.Name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDamageIsNoticed(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	code := lock(t, s)
	_, name := makeOne(t, s)
	good, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	try := func(b []byte) error {
		t.Helper()
		file := filepath.Join(t.TempDir(), "damaged.zip")
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := backup.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := f.UnlockWithCode(code); err != nil {
			return err
		}
		_, err = f.Try(t.Context(), t.TempDir(), nil)
		return err
	}
	if err := try(good); err != nil {
		t.Fatal(err)
	}
	begin := bytes.Index(good, []byte("data.tar.age")) + 100
	for i := range 40 {
		b := slices.Clone(good)
		b[begin+(len(b)-begin-800)*i/40] ^= 4
		if err := try(b); err == nil {
			t.Errorf("a changed byte at %d of 40 was not noticed", i)
		}
	}
	for _, n := range []int{0, 10, begin, len(good) / 2, len(good) - 1} {
		if err := try(good[:n]); !errors.Is(err, backup.ErrNotBackup) && !errors.Is(err, backup.ErrDamaged) {
			t.Errorf("cut off after %d bytes: %v", n, err)
		}
	}
	// Broken off inside, and packed again as if nothing had happened.
	z, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, cut := range []int{1, 1000, 100_000} {
		file := filepath.Join(t.TempDir(), "cut.zip")
		repack(t, z, file, func(part string, content []byte) []byte {
			if part == "data.tar.age" {
				return content[:len(content)-cut]
			}
			return content
		})
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := try(b); !errors.Is(err, backup.ErrDamaged) {
			t.Errorf("%d bytes are missing inside: %v", cut, err)
		}
	}
}

// Files that the server itself has lost must not keep it from making a backup, nor cost it an older one.
func TestFilesThatTheServerLost(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		files := fill(t, s)
		lock(t, s)
		runner := backup.New(s)
		set := func(n backup.Settings) {
			t.Helper()
			if err := s.DB.Write(t.Context(), func(tx *store.Tx) error { return backup.SaveSettings(tx, n, 1) }); err != nil {
				t.Fatal(err)
			}
		}
		set(backup.Settings{Every: "day", At: "02:00", Keep: 2})
		scheduled := func() backup.Made {
			t.Helper()
			made, err := runner.Make(t.Context(), backup.Scheduled, operator)
			if err != nil {
				t.Fatal(err)
			}
			c.Add(24 * time.Hour)
			return made
		}
		count := func(want int) {
			t.Helper()
			if list, err := runner.List(); err != nil || len(list) != want {
				t.Errorf("%d backups, want %d, %v", len(list), want, err)
			}
		}
		scheduled()
		second := scheduled()
		scheduled()
		count(2)
		path := func(sha string) string { return filepath.Join(s.Config.Data, site.FilesFolder, sha[:2], sha[2:4], sha) }
		if err := os.Remove(path(files[0])); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path(files[1]))
		if err != nil {
			t.Fatal(err)
		}
		b[len(b)-1] ^= 1
		if err := os.WriteFile(path(files[1]), b, 0o600); err != nil {
			t.Fatal(err)
		}
		made := scheduled()
		if made.Contents.Missing != 1 || made.Contents.Damaged != 1 || !slices.Equal(slices.Sorted(slices.Values(made.Contents.Named)), files[:2]) {
			t.Errorf("%+v", made.Contents)
		}
		count(3)
		if _, err := runner.OpenFile(second.Name); err != nil {
			t.Error("a backup that still has the files was removed:", err)
		}
		f := openFile(t, filepath.Join(runner.Folder(), made.Name))
		if err := f.UnlockWithKeyFile(s.Keys); err != nil {
			t.Fatal(err)
		}
		r, err := f.Restore(t.Context(), elsewhere(t, testkitURL(t, s)), false)
		if err != nil || r.Lost != 2 {
			t.Errorf("%+v %v", r, err)
		}
	})
}

// testkitURL is a new database of the same kind.
func testkitURL(t *testing.T, s *site.Site) string {
	if s.DB.Kind() == store.Postgres {
		return testkit.Postgres(t)
	}
	return ""
}

func TestPuttingBackOverSomething(t *testing.T) {
	s, _ := testkit.Open(t, "")
	files := fill(t, s)
	code := lock(t, s)
	_, name := makeOne(t, s)
	testkit.Project(t, s, "Made after the backup")
	c := s.Config
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	count := func(c site.Config, want int) {
		t.Helper()
		if err := backup.Restored(c); err != nil {
			t.Fatal(err)
		}
		s, err := site.Open(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if n := len(testkit.Rows(t, s.DB)["projects"]); n != want {
			t.Errorf("%d projects, want %d", n, want)
		}
		for _, sha := range files {
			if err := s.Blobs.Check(sha); err != nil {
				t.Error(err)
			}
		}
	}
	restore := func(c site.Config, replace bool) (backup.Report, error) {
		t.Helper()
		b := openFile(t, name)
		if err := b.UnlockWithCode(code); err != nil {
			t.Fatal(err)
		}
		return b.Restore(t.Context(), c, replace)
	}
	if _, err := restore(c, false); !errors.Is(err, backup.ErrThere) {
		t.Fatal(err)
	}
	count(c, 2)
	r, err := restore(c, true)
	if err != nil || r.Kept == "" || r.KeptKeys != "" || r.NewKeys {
		t.Fatalf("%+v %v", r, err)
	}
	count(c, 1)
	old := c
	old.Data = r.Kept
	count(old, 2)

	// A server that was started once, with a key file of its own.
	c = elsewhere(t, "")
	fresh, err := site.Open(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	_ = fresh.Close()
	if _, err := restore(c, false); !errors.Is(err, backup.ErrThere) {
		t.Fatal(err)
	}
	if r, err = restore(c, true); err != nil || r.Kept == "" || r.KeptKeys == "" || !r.NewKeys {
		t.Fatalf("%+v %v", r, err)
	}
	count(c, 1)
	old = c
	old.Data, old.KeyFile = r.Kept, r.KeptKeys
	files = nil
	count(old, 0)
}

// The disk fails, and that is why somebody puts the backup back.
func TestACertificateThatCannotBeRead(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		fill(t, s)
		_, name := makeOne(t, s)
		if err := s.Certificates().Put(t.Context(), "authority", []byte("made after the backup")); err != nil {
			t.Fatal(err)
		}
		c := s.Config
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if c.DatabaseURL != "" {
			c.DatabaseURL = testkit.Postgres(t)
		}
		bad := filepath.Join(c.Data, site.CertsFolder)
		var tried []string
		backup.Reading(t, func(name string) ([]byte, error) {
			tried = append(tried, name)
			return nil, errors.New("input/output error")
		})
		b := openFile(t, name)
		if err := b.UnlockWithKeyFile(s.Keys); err != nil {
			t.Fatal(err)
		}
		r, err := b.Restore(t.Context(), c, true)
		if want := []string{filepath.Join(bad, "authority")}; err != nil || !slices.Equal(r.Unread, want) || !slices.Equal(tried, want) {
			t.Errorf("%v %q %q", err, r.Unread, tried)
		}
		if err := backup.Restored(c); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAFolderOfCertificatesThatCannotBeRead(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		_, name := makeOne(t, s)
		if err := s.Certificates().Put(t.Context(), "authority", []byte("made after the backup")); err != nil {
			t.Fatal(err)
		}
		c := s.Config
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if c.DatabaseURL != "" {
			c.DatabaseURL = testkit.Postgres(t)
		}
		bad := filepath.Join(c.Data, site.CertsFolder)
		if err := os.Chmod(bad, 0o300); err != nil { //nolint:gosec // it is a folder
			t.Fatal(err)
		}
		if _, err := os.ReadDir(bad); err == nil {
			t.Skip("whoever runs this, or this system, can read every folder")
		}
		b := openFile(t, name)
		if err := b.UnlockWithKeyFile(s.Keys); err != nil {
			t.Fatal(err)
		}
		if r, err := b.Restore(t.Context(), c, true); err != nil || !slices.Equal(r.Unread, []string{bad}) || r.Kept == "" {
			t.Errorf("%v %q %q", err, r.Unread, r.Kept)
		} else if err := os.Chmod(filepath.Join(r.Kept, site.CertsFolder), 0o700); err != nil { //nolint:gosec // it is a folder
			t.Error("it was not moved aside:", err)
		}
	})
}

// After an update that changed the tables, the way back goes into another PostgreSQL database. The first one stays, and
// whoever uses it again must find its photos: also those that arrived after the backup.
func TestPuttingBackIntoAnotherDatabase(t *testing.T) {
	database := testkit.Postgres(t)
	if database == "" {
		t.Skip("needs PostgreSQL")
	}
	first, _ := testkit.Open(t, database)
	files := fill(t, first)
	_, name := makeOne(t, first)
	late, _, err := first.StoreFile(t.Context(), strings.NewReader("a photo after the backup"), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Certificates().Put(t.Context(), "authority", []byte("made after the backup")); err != nil {
		t.Fatal(err)
	}
	c := first.Config
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	photo := func(sha string) string { return filepath.Join(c.Data, site.FilesFolder, sha[:2], sha[2:4], sha) }
	if err := os.WriteFile(photo(files[0]), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	whole := func(c site.Config, files ...string) {
		t.Helper()
		s, err := site.Open(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		for _, sha := range files {
			if err := s.Blobs.Check(sha); err != nil {
				t.Error(sha, err)
			}
		}
		for _, name := range []string{"authority", "survey.example.org"} {
			if _, err := s.Certificates().Get(t.Context(), name); err != nil {
				t.Error(name, err)
			}
		}
	}
	second := c
	restore := func() {
		t.Helper()
		second.DatabaseURL = testkit.Postgres(t)
		b := openFile(t, name)
		if err := b.UnlockWithKeyFile(first.Keys); err != nil {
			t.Fatal(err)
		}
		r, err := b.Restore(t.Context(), second, true)
		if err != nil || !r.Stays || r.Lost != 0 || r.NewKeys {
			t.Fatalf("%+v %v", r, err)
		}
		if _, err := os.Stat(filepath.Join(r.Kept, site.FilesFolder)); r.Kept != "" && err == nil {
			t.Error("the photos of the first database were moved to", r.Kept)
		}
	}
	restore()
	if done, err := backup.Undo(second); !done || err != nil {
		t.Fatal(done, err)
	}
	whole(c, append(files, late)...)

	if err := os.WriteFile(photo(files[0]), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	restore()
	if err := backup.Restored(second); err != nil {
		t.Fatal(err)
	}
	whole(second, files...)
	whole(c, append(files, late)...)
	for _, name := range strings.Fields(leftOver(t, c.Data)) {
		if !strings.HasPrefix(name, "before-restore-") {
			t.Error("left behind:", name)
		}
	}
}

// Records keep coming in while a backup is made, and it holds the server as it was at one moment.
func TestBackupWhileTheServerWorks(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		fill(t, s)
		lock(t, s)
		ctx, stop := context.WithCancel(t.Context())
		var late atomic.Int64
		done := make(chan struct{})
		go func() {
			defer close(done)
			for ; ctx.Err() == nil; late.Add(1) {
				if _, _, err := s.StoreFile(t.Context(), strings.NewReader(fmt.Sprint("late ", late.Load())), 1000); err != nil {
					t.Error(err)
					break
				}
			}
		}()
		var names []string
		for len(names) < 3 || late.Load() < 10 && len(names) < 12 { // some disks take a third of a second for each file
			_, name := makeOne(t, s)
			names = append(names, name)
		}
		stop()
		<-done
		if n := late.Load(); n < 10 {
			t.Error("only this many changes meanwhile:", n)
		}
		for _, name := range names {
			b := openFile(t, name)
			if err := b.UnlockWithKeyFile(s.Keys); err != nil {
				t.Fatal(err)
			}
			if r, err := b.Restore(t.Context(), elsewhere(t, testkitURL(t, s)), false); err != nil || r.Lost != 0 || r.Files < 3 {
				t.Errorf("%+v %v", r, err)
			}
		}
	})
}

func TestOneBackupAtATime(t *testing.T) {
	s, _ := testkit.Open(t, "")
	fill(t, s)
	r := backup.New(s)
	if err := r.Start(operator); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(operator); !errors.Is(err, backup.ErrBusy) {
		t.Fatal("two at a time:", err)
	}
	if p := r.Doing(); p == nil || p.Doing != "waiting" {
		t.Errorf("%+v", p)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	over := make(chan struct{})
	go func() { r.Run(ctx); close(over) }()
	for end := time.Now().Add(testkit.Allowed(20 * time.Second)); r.Doing() != nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%+v", r.Doing())
		}
	}
	if p := plan(t, s); p.State.Good == nil || p.State.Failed != "" {
		t.Errorf("%+v", p.State)
	}
	stop()
	<-over
}

func TestNoRoomForABackup(t *testing.T) {
	s, c := testkit.Open(t, "")
	fill(t, s)
	lock(t, s)
	r := backup.New(s)
	s.Config.KeepFree = 2_000_000_000
	free := int64(2_001_000_000)
	s.Free = func(string) (int64, error) { return free, nil }
	if _, err := r.Make(t.Context(), backup.Scheduled, operator); !errors.Is(err, backup.ErrRoom) {
		t.Fatal(err)
	}
	p := plan(t, s)
	if p.State.Failed != "room" || p.State.Good != nil || p.Concern(c.Now()) != "failed" {
		t.Errorf("%+v", p.State)
	}
	// Enough for the file, and not for trying it out: then it is only read.
	calls := 0
	s.Free = func(string) (int64, error) {
		if calls++; calls == 1 {
			return 1 << 50, nil
		}
		return free, nil
	}
	made, err := r.Make(t.Context(), backup.Scheduled, operator)
	if err != nil || made.Tried || made.Contents.Files != 3 {
		t.Errorf("%+v %v", made, err)
	}
	if p := plan(t, s); p.State.Failed != "" || p.State.Good == nil {
		t.Errorf("%+v", p.State)
	}
}

func TestAFolderThatCannotBeUsed(t *testing.T) {
	s, _ := testkit.Open(t, "")
	s.Config.Backups = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(s.Config.Backups, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.New(s).Make(t.Context(), backup.Manual, operator); !errors.Is(err, backup.ErrFolder) {
		t.Fatal(err)
	}
	if p := plan(t, s); p.State.Failed != "folder" {
		t.Errorf("%+v", p.State)
	}
}

// What a killed program left is removed, and nothing else in the folder is touched.
func TestTheFolder(t *testing.T) {
	s, _ := testkit.Open(t, "")
	r := backup.New(s)
	if err := os.MkdirAll(r.Folder(), 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(name string) string {
		t.Helper()
		full := filepath.Join(r.Folder(), name)
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return full
	}
	mark := id.Random()
	if err := os.WriteFile(filepath.Join(s.Config.Data, "backup-mark"), []byte(mark), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := put("obhijatra-2026-12-25-0200.zip." + mark[len(mark)-12:] + ".part")
	others := put("obhijatra-2026-12-25-0200.zip.0123456789ab.part")
	put("notes.txt")
	put("obhijatra-2026-12-20-0200.zip")
	made, _ := makeOne(t, s)
	again, _ := makeOne(t, s)
	if made.Name != "obhijatra-2026-12-26-0600.zip" || again.Name != "obhijatra-2026-12-26-0600-2.zip" {
		t.Error(made.Name, again.Name)
	}
	if _, err := os.Stat(mine); !errors.Is(err, os.ErrNotExist) {
		t.Error("left there:", err)
	}
	if _, err := os.Stat(others); err != nil {
		t.Error(err)
	}
	list, err := r.List()
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	for _, i := range list {
		if i.Readable != (i.Name != "obhijatra-2026-12-20-0200.zip") {
			t.Errorf("%+v", i)
		}
	}
	for _, name := range []string{"notes.txt", "../data/obhijatra.db", "obhijatra-2026-12-26-0600.zip/../notes.txt", "", "obhijatra-2026-12-26-0601.zip"} {
		if err := r.Remove(name); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("removed %q: %v", name, err)
		}
		if _, err := r.OpenFile(name); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("opened %q: %v", name, err)
		}
	}
	if err := r.Remove(made.Name); err != nil {
		t.Error(err)
	}
}

// A new version of the program copies the database before it changes it, and the way back works.
func TestBeforeAnUpdate(t *testing.T) {
	was := site.Version
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		defer func() { site.Version = was }()
		files := fill(t, s)
		c := s.Config
		r := backup.New(s)
		rows := testkit.Rows(t, s.DB)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		c.BeforeUpdate = backup.Updating
		open := func(version string) error {
			site.Version = version
			s, err := site.Open(t.Context(), c)
			if err == nil {
				err = s.Close()
			}
			return err
		}
		if err := open(was); err != nil {
			t.Fatal(err)
		}
		if list, err := r.List(); err != nil || len(list) != 0 {
			t.Fatal("a backup for no reason:", list, err)
		}
		for i := range 5 {
			if err := open(fmt.Sprint("9.", i)); err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				list, err := r.List()
				if err != nil || len(list) != 1 || list[0].Info.Kind != backup.BeforeUpdate || list[0].Info.Version != was || list[0].Info.Files {
					t.Fatalf("%+v %v", list, err)
				}
				b := openFile(t, filepath.Join(r.Folder(), list[0].Name))
				if err := b.UnlockWithKeyFile(s.Keys); err != nil {
					t.Fatal(err)
				}
				back := c
				if c.DatabaseURL != "" {
					back.DatabaseURL = testkit.Postgres(t)
				}
				rep, err := b.Restore(t.Context(), back, true)
				if err != nil || rep.Lost != 0 || rep.Kept == "" {
					t.Fatalf("%+v %v", rep, err)
				}
				_ = b.Close() // Windows deletes no file that is open
				c = back
				if err := backup.Restored(c); err != nil {
					t.Fatal(err)
				}
				db, err := store.Open(t.Context(), store.Config{URL: c.DatabaseURL, Path: filepath.Join(c.Data, site.DatabaseFile), Key: s.Keys.Database()})
				if err != nil {
					t.Fatal(err)
				}
				if got := testkit.Rows(t, db); !reflect.DeepEqual(got, rows) {
					t.Errorf("the way back leads elsewhere: %v, was %v", got["settings"], rows["settings"])
				}
				_ = db.Close()
				for _, sha := range files {
					if _, err := os.Stat(filepath.Join(c.Data, site.FilesFolder, sha[:2], sha[2:4], sha)); err != nil {
						t.Error(err)
					}
				}
			}
		}
		if list, err := r.List(); err != nil || len(list) != 3 {
			t.Error("not three were kept:", list, err)
		}

		// While the version before is still running, and when there is no room, nothing changes.
		l, err := c.Lock()
		if err != nil {
			t.Fatal(err)
		}
		if err := open("10.0"); !errors.Is(err, site.ErrRunning) {
			t.Error(err)
		}
		_ = l.Close()
		c.Backups = filepath.Join(c.KeyFile, "below a file")
		if err := open("10.0"); !errors.Is(err, backup.ErrFolder) {
			t.Error(err)
		}
		c.Backups = ""
		if err := open("9.4"); err != nil {
			t.Error(err)
		}
		if list, err := r.List(); err != nil || len(list) != 3 {
			t.Error("something was changed:", list, err)
		}
	})
}
