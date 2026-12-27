// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/numeral"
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

// Records keep whole numbers as numbers (contracts/xform-profile.md), and people's properties, which
// they are compared with, are always text.
func TestJSONTextOfNumbersAndLists(t *testing.T) {
	const record = `{"district":12,"negative":-7,"ward":"5","group":{"list":["a","b c","5"],"one":"a","number":5,"rows":[{"a":"x"}],"object":{"k":"a"}},"none":null}`
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		try(t, s, func(tx *store.Tx) error {
			if err := tx.PutSetting("r", json.RawMessage(record), 0); err != nil {
				return err
			}
			count := func(cond string, args ...any) (n int) {
				if err := tx.Row(`SELECT COUNT(*) FROM settings WHERE key = 'r' AND `+cond, args, &n); err != nil {
					t.Fatal(cond, err)
				}
				return n
			}
			for field, want := range map[string]string{"district": "12", "negative": "-7", "ward": "5"} {
				e, a := tx.Kind().JSONText("value", field)
				if count(e+" = ?", a, want) != 1 {
					t.Errorf("%s is not %q", field, want)
				}
			}
			for _, field := range []string{"none", "missing"} {
				if e, a := tx.Kind().JSONText("value", field); count(e+" IS NULL", a) != 1 {
					t.Errorf("%s is not NULL", field)
				}
			}
			e, a := tx.Kind().JSONText("value", "district")
			if count(tx.Kind().Numeric(e)+" > ?", a, 9) != 1 {
				t.Error("12 is not greater than 9")
			}
			for _, c := range []struct {
				field, value string
				want         int
			}{
				{"list", "a", 1}, {"list", "b c", 1}, {"list", "5", 1}, {"list", "b", 0}, {"list", "", 0}, {"list", `"a"`, 0},
				{"one", "a", 1}, {"one", "b", 0}, {"number", "5", 0}, {"rows", `{"a":"x"}`, 0}, {"object", "a", 0}, {"object", "k", 0}, {"missing", "a", 0},
			} {
				e, args := tx.Kind().JSONListHas("value", []string{"group", c.field}, c.value)
				if n := count(e, args...); n != c.want {
					t.Errorf("%s has %q: %d, want %d", c.field, c.value, n, c.want)
				}
				if n := count("NOT "+e, args...); n == c.want {
					t.Errorf("NOT is wrong for %s has %q", c.field, c.value)
				}
			}
			return nil
		})
	})
}

func TestNumericAgrees(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		try(t, s, func(tx *store.Tx) error {
			for text, want := range map[string]string{
				"12": "12", "41": "41", "-3.5": "-3.5", "0": "0", "007": "7", "10.250": "10.25",
				"2026-12-26": "", "017-5551": "", "1.2.3": "", "-": "", ".": "", "": "", "x": "", "--1": "", "1-": "", " 1": "", "1 ": "", "1\n": "", "\u09e7\u09e8": "",
				"5.": "5", ".5": "0.5", "-.5": "-0.5", "+5": "5", "1e3": "1000", "1.0E7": "10000000", "1.23456785E7": "12345678.5", "5.0E-4": "0.0005", "1e+007": "10000000",
				"1e99": "1" + strings.Repeat("0", 99), "1e100": "", "5.0E-324": "", "0x1p4": "", "NaN": "", "Infinity": "", "1_000": "",
				strings.Repeat("0", 99) + "7": "7", strings.Repeat("0", 100) + "7": "", "1." + strings.Repeat("3", 17_000): "", strings.Repeat("9", 140_000): "",
			} {
				var got sql.NullFloat64
				if err := tx.Row(`SELECT `+tx.Kind().Numeric("CAST(? AS TEXT)"), []any{text}, &got); err != nil {
					return err
				}
				say := ""
				if got.Valid {
					say = strconv.FormatFloat(got.Float64, 'f', -1, 64)
				}
				if say != want {
					t.Errorf("%.40q: got %q, want %q", text, say, want)
				}
				if err := tx.Row(`SELECT `+tx.Kind().Amount("CAST(? AS TEXT)"), []any{text}, &got); err != nil {
					return err
				}
				if number := want != ""; got.Valid != (number && !numeral.IsCode(text)) {
					t.Errorf("%.40q: an amount %v", text, got.Valid)
				}
			}
			return nil
		})
	})
}

func TestComposedAgrees(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		try(t, s, func(tx *store.Tx) error {
			for _, text := range []string{"", "Hat", "ম\u09dfমনসিংহ", "ম\u09af\u09bcমনসিংহ", "\u09c7\u09be", "e\u0301", "\u00e9", "ＡＢ", "\U0001f468\u200d\U0001f469"} {
				var got string
				if err := tx.Row(`SELECT `+tx.Kind().Composed("CAST(? AS TEXT)"), []any{text}, &got); err != nil {
					return err
				}
				if want := norm.NFC.String(text); got != want {
					t.Errorf("%+q: got %+q, want %+q", text, got, want)
				}
			}
			var none bool
			if err := tx.Row(`SELECT `+tx.Kind().Composed("CAST(NULL AS TEXT)")+` IS NULL`, nil, &none); err != nil || !none {
				t.Errorf("no text: %v %v", none, err)
			}
			return nil
		})
	})
}

// PostgreSQL cannot hold these, so SQLite must not take them either: the data could never be moved.
func TestTextThatCannotBeStored(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx := context.Background()
		for _, bad := range []string{"Ka\x00rim", "Caf\xe9", "\xed\xa0\x80"} {
			for name, fn := range map[string]func(tx *store.Tx) error{
				"write": func(tx *store.Tx) error {
					return tx.CreateAccount(store.Account{ID: id.New(), Name: bad, Status: "active"})
				},
				"look up": func(tx *store.Tx) error { _, err := tx.Session(bad); return err },
				"list":    func(tx *store.Tx) error { _, err := tx.Projects([]string{bad}, false); return err },
			} {
				if err := s.DB.Write(ctx, fn); !errors.Is(err, store.ErrText) {
					t.Errorf("%s %q: %v", name, bad, err)
				}
			}
		}
		if s.DB.Kind() == store.Postgres {
			// These reach the database: a query that does not go through Row, and an escape inside JSON.
			err := s.DB.Read(ctx, func(tx *store.Tx) error { _, err := tx.Account("\xff"); return err })
			if !errors.Is(err, store.ErrText) {
				t.Error("account:", err)
			}
			err = s.DB.Write(ctx, func(tx *store.Tx) error { return tx.PutSetting("x", "a\x00b", 0) })
			if !errors.Is(err, store.ErrText) {
				t.Error("setting:", err)
			}
		}
		testkit.Person(t, s, "\u09b0\u09bf\u09a8\u09be \U0001f600 \ufffd", "", "")
	})
}

func TestCheckIDs(t *testing.T) {
	long := strings.Repeat("\u0985", store.MaxIDLength)
	if err := store.CheckIDs("", "uuid:1", long); err != nil {
		t.Error(err)
	}
	if err := store.CheckIDs("uuid:1", long+"x"); !errors.Is(err, store.ErrIDLength) {
		t.Error("a longer one was accepted:", err)
	}
	// The limit is for the database: the longest allowed must fit its indexes, whatever the letters.
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project := testkit.Project(t, s, "Water")
		letters := make([]rune, store.MaxIDLength)
		for i := range letters {
			letters[i] = rune(0x20000 + rand.IntN(0xa000)) // four bytes each, and no pattern to compress
		}
		wide := string(letters)
		try(t, s, func(tx *store.Tx) error {
			list, json := id.New(), tx.Kind().JSONParam()
			if err := addRecords(tx, project, 1); err != nil {
				return err
			}
			for _, q := range []string{`UPDATE forms SET xml_form_id = ?`, `UPDATE form_versions SET version = ?`} {
				if _, err := tx.Exec(q, wide); err != nil {
					return err
				}
			}
			_, err := tx.Exec(`INSERT INTO lists (id, project_id, name, title, properties, settings, created_at) VALUES (?, ?, 'l', 'l', `+json+`, `+json+`, 0)`, list, project, "[]", "{}")
			if err != nil {
				return err
			}
			_, err = tx.Exec(`INSERT INTO entities (id, list_id, entity_id, label, version, data, created_at, updated_at) VALUES (?, ?, ?, 'l', 1, `+json+`, 0, 0)`, id.New(), list, wide, "{}")
			if err != nil {
				return err
			}
			_, err = tx.Exec(`INSERT INTO submission_revisions (submission_id, rev, form_id, instance_id, version_id, content, content_sha256, flags, source, created_at)
				SELECT id, 1, form_id, ?, version_id, ?, '', `+json+`, 'web', 0 FROM submissions`, wide, []byte("x"), "[]")
			return err
		})
	})
}

// A transaction keeps its statements. One that failed, or whose rows nobody read to the end, runs again like new,
// and so does one inside itself, which PostgreSQL does not allow.
func TestSameStatementAgain(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		enough := errors.New("enough")
		err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
			numbers := func(from int, each func(n int) error) error {
				return tx.Rows(`SELECT v.n FROM (SELECT 1 AS n UNION ALL SELECT 2 UNION ALL SELECT 3) v WHERE v.n >= ? ORDER BY v.n`, []any{from}, func(scan func(...any) error) error {
					var n int
					return errors.Join(scan(&n), each(n))
				})
			}
			all := func(from int) (got []int, err error) {
				err = numbers(from, func(n int) error { got = append(got, n); return nil })
				return got, err
			}
			if err := numbers(1, func(int) error { return enough }); !errors.Is(err, enough) {
				t.Errorf("stopped with %v", err)
			}
			for from := 1; from <= 3; from++ {
				if got, err := all(from); err != nil || len(got) != 4-from || got[0] != from {
					t.Errorf("from %d: %v, %v", from, got, err)
				}
			}
			if tx.Kind() == store.Postgres {
				return nil
			}
			var got []int
			err := numbers(1, func(n int) error {
				inside, err := all(n)
				got = append(got, len(inside))
				return err
			})
			if fmt.Sprint(got) != "[3 2 1]" {
				t.Errorf("one inside itself: %v", got)
			}
			return err
		})
		if err != nil {
			t.Error(err)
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
