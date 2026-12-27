// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"context"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/vfs/xts" // encrypted database files
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// ErrKey means that Config.Key does not open the SQLite file.
var ErrKey = errors.New("the database cannot be opened with this key")

// Config says which database to open.
type Config struct {
	// URL is a postgres:// address. Empty means SQLite.
	URL string
	// Path is the SQLite file.
	Path string
	// Key encrypts the SQLite file: 64 bytes. Required for SQLite.
	Key []byte
	// Connections is the most connections to open to PostgreSQL, 3 or more; 0 leaves it to the server.
	Connections int
	// Log is told when changes have to wait long.
	Log *slog.Logger

	limits limits // only tests change them
}

// Open opens the database and brings its tables up to date.
func Open(ctx context.Context, c Config) (*DB, error) {
	d, err := open(c)
	if err != nil {
		return nil, err
	}
	if err := d.w.PingContext(ctx); err != nil {
		_ = d.Close()
		if errors.Is(err, sqlite3.NOTADB) {
			return nil, ErrKey
		}
		return nil, fmt.Errorf("open database: %w", err)
	}
	if d.kind == Postgres {
		var version, encoding string
		err := d.w.QueryRowContext(ctx, `SELECT current_setting('server_version_num'), current_setting('server_encoding')`).Scan(&version, &encoding)
		if err == nil {
			err = checkPostgres(version, encoding)
		}
		if err != nil {
			_ = d.Close()
			return nil, err
		}
	}
	if err := d.migrate(ctx); err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

// oldestPostgres is the oldest PostgreSQL the tests run on.
const oldestPostgres = 16

// checkPostgres refuses versions the tests do not cover, and databases that cannot compare Bangla words.
// version is server_version_num: 160016 is 16.16.
func checkPostgres(version, encoding string) error {
	n, err := strconv.Atoi(version)
	if err != nil {
		return fmt.Errorf("the database gives its version as %q, which is not a PostgreSQL version", version)
	}
	if n/10000 < oldestPostgres {
		return fmt.Errorf("this database is PostgreSQL %d, and Obhijatra needs PostgreSQL %d or newer; upgrade the database first", n/10000, oldestPostgres)
	}
	if encoding != "UTF8" {
		return fmt.Errorf("this database keeps its text in %s, and Obhijatra needs UTF8; make a new one with CREATE DATABASE name ENCODING 'UTF8' TEMPLATE template0", encoding)
	}
	return nil
}

func open(c Config) (*DB, error) {
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.limits == (limits{}) {
		c.limits = defaultLimits
	}
	connect := openSQLite
	if c.URL != "" {
		connect = openPostgres
	}
	d, err := connect(c)
	if err != nil {
		return nil, err
	}
	d.log, d.limits = c.Log, c.limits
	d.turns = make(chan struct{}, d.w.Stats().MaxOpenConnections)
	return d, nil
}

func openSQLite(c Config) (*DB, error) {
	if len(c.Key) != 64 {
		return nil, errors.New("the SQLite database needs a 64-byte key")
	}
	w, err := driver.Open(sqliteDSN(c, true), addFunctions)
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	r, err := driver.Open(sqliteDSN(c, false), addFunctions)
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	readers := max(2, min(8, runtime.NumCPU()))
	r.SetMaxOpenConns(readers)
	r.SetMaxIdleConns(readers)
	return &DB{kind: SQLite, w: w, r: r}, nil
}

func sqliteDSN(c Config, writer bool) string {
	q := url.Values{}
	q.Set("vfs", "xts")
	// The key must be the first thing the connection hears.
	q.Add("_pragma", "hexkey('"+hex.EncodeToString(c.Key)+"')")
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "journal_mode(wal)")
	q.Add("_pragma", "synchronous(full)")
	q.Add("_pragma", "foreign_keys(on)")
	q.Add("_pragma", "temp_store(memory)")
	q.Add("_pragma", "journal_size_limit(67108864)")
	q.Add("_pragma", "cache_size(-16000)")
	if writer {
		q.Set("_txlock", "immediate")
	} else {
		q.Add("_pragma", "query_only(on)")
	}
	return "file:" + (&url.URL{Path: c.Path}).EscapedPath() + "?" + q.Encode()
}

// migrate runs the numbered files in migrations/ that have not run yet, each in one transaction.
func (d *DB) migrate(ctx context.Context) error {
	err := d.write(ctx, d.limits.start, func(t *Tx) error {
		_, err := t.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (n INTEGER PRIMARY KEY, name TEXT NOT NULL)`)
		return err
	})
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}
	names, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name() < names[j].Name() })
	newest := 0
	for _, f := range names {
		n, err := strconv.Atoi(strings.SplitN(f.Name(), "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s has no number", f.Name())
		}
		newest = max(newest, n)
		body, err := migrationFiles.ReadFile(path.Join("migrations", f.Name()))
		if err != nil {
			return err
		}
		err = d.write(ctx, d.limits.start, func(t *Tx) error {
			var done int
			if err := t.Row(`SELECT COUNT(*) FROM schema_migrations WHERE n = ?`, []any{n}, &done); err != nil || done > 0 {
				return err
			}
			for _, stmt := range splitSQL(d.kind.translate(string(body))) {
				if _, err := t.Exec(stmt); err != nil {
					return fmt.Errorf("%w in: %s", err, firstLine(stmt))
				}
			}
			_, err := t.Exec(`INSERT INTO schema_migrations (n, name) VALUES (?, ?)`, n, f.Name())
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", f.Name(), err)
		}
	}
	var have int
	err = d.Read(ctx, func(t *Tx) error {
		return t.Row(`SELECT COALESCE(MAX(n), 0) FROM schema_migrations`, nil, &have)
	})
	if err != nil {
		return err
	}
	if have > newest {
		return fmt.Errorf("this database was last used by a newer version of Obhijatra (step %d, this program knows %d); install the newer version", have, newest)
	}
	return nil
}

// translate fills in the column types that differ.
func (k Kind) translate(s string) string {
	if k == Postgres {
		return strings.NewReplacer("{json}", "JSONB", "{blob}", "BYTEA", "{int}", "BIGINT").Replace(s)
	}
	return strings.NewReplacer("{json}", "TEXT", "{blob}", "BLOB", "{int}", "INTEGER").Replace(s)
}

// splitSQL cuts a file into statements at semicolons that end a line. Comments are dropped.
func splitSQL(s string) []string {
	var out []string
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t == "" || strings.HasPrefix(t, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if strings.HasSuffix(strings.TrimSpace(line), ";") {
			out = append(out, strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(b.String()), ";")))
			b.Reset()
		}
	}
	if t := strings.TrimSpace(b.String()); t != "" {
		out = append(out, t)
	}
	return out
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }
