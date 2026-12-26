// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestCountersHaveNoGapsOrRepeats(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx := context.Background()
		var wg sync.WaitGroup
		var mu sync.Mutex
		seen := map[int64]bool{}
		undo := errors.New("undo")
		for i := range 40 {
			wg.Go(func() {
				var v int64
				err := s.DB.Write(ctx, func(tx *store.Tx) (err error) {
					if v, err = tx.Next("test"); err == nil && i%4 == 0 {
						err = undo
					}
					return err
				})
				if errors.Is(err, undo) {
					return
				}
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				defer mu.Unlock()
				if seen[v] {
					t.Errorf("%d given twice", v)
				}
				seen[v] = true
			})
		}
		wg.Wait()
		for v := int64(1); v <= 30; v++ {
			if !seen[v] {
				t.Errorf("%d missing", v)
			}
		}
	})
}

func TestJSONQueriesAgree(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
			for k, v := range map[string]string{
				"a": `{"visit":{"age":41,"name":"Rina"},"we\"ird":"x"}`,
				"b": `{"visit":{"age":7,"name":"\u09b0\u09bf\u09a8\u09be"}}`,
				"c": `{"visit":{"age":"unknown"}}`,
			} {
				if _, err := tx.Exec(`INSERT INTO settings (key, value, updated_at) VALUES (?, `+tx.Kind().JSONParam()+`, 0)`, k, v); err != nil {
					return err
				}
			}
			for _, c := range []struct {
				path []string
				cond string
				arg  any
				want string
			}{
				{[]string{"visit", "name"}, " = ?", "\u09b0\u09bf\u09a8\u09be", "b"},
				{[]string{`we"ird`}, " = ?", "x", "a"},
				{[]string{"visit", "none"}, " = ?", "x", ""},
			} {
				e, a := tx.Kind().JSONText("value", c.path...)
				var got string
				err := tx.Row(`SELECT key FROM settings WHERE `+e+c.cond, []any{a, c.arg}, &got)
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					return err
				}
				if got != c.want {
					t.Errorf("%v: got %q, want %q", c.path, got, c.want)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestReadsCannotWrite(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		err := s.DB.Read(context.Background(), func(tx *store.Tx) error { return tx.PutSetting("x", 1, 0) })
		if err == nil {
			t.Fatal("a read transaction wrote")
		}
	})
}

func TestDatabaseFileIsEncrypted(t *testing.T) {
	s, _ := testkit.Open(t, "")
	testkit.Person(t, s, "Findable Name", "", "")
	files, err := filepath.Glob(filepath.Join(s.Config.Data, "obhijatra.db*"))
	if err != nil || len(files) == 0 {
		t.Fatal("no database files", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("Findable")) || bytes.Contains(b, []byte("SQLite format")) || bytes.Contains(b, []byte("CREATE TABLE")) {
			t.Errorf("%s holds readable data", filepath.Base(f))
		}
	}
}

func TestMissingKeyFileIsNotReplaced(t *testing.T) {
	s, _ := testkit.Open(t, "")
	c := s.Config
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(c.KeyFile, c.KeyFile+".away"); err != nil {
		t.Fatal(err)
	}
	if _, err := site.Open(context.Background(), c); err == nil {
		t.Fatal("opened without its key file")
	}
	if err := os.Rename(c.KeyFile+".away", c.KeyFile); err != nil {
		t.Fatal(err)
	}
	again, err := site.Open(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != s.ID || again.Signer().KID() != s.Signer().KID() || again.Recipients()[0] != s.Recipients()[0] {
		t.Fatal("the site changed its identity")
	}
	_ = again.Close()
}
