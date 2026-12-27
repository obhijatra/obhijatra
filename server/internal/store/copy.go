// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file copies whole databases, for backups. A copy names the steps (migrations) that its tables have
// gone through. Whoever puts it back first makes empty tables with the same steps, fills them, and only
// then takes the steps that have been added to the program since.

// step is one file in migrations/.
type step struct {
	n    int
	name string
	sql  string
}

// steps returns all that this program knows, in order.
func steps() ([]step, error) {
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []step
	for _, f := range files {
		n, err := strconv.Atoi(strings.SplitN(f.Name(), "_", 2)[0])
		if err != nil {
			return nil, fmt.Errorf("migration %s has no number", f.Name())
		}
		body, err := migrationFiles.ReadFile(path.Join("migrations", f.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, step{n, f.Name(), string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].n < out[j].n })
	return out, nil
}

// Steps returns the numbers of the steps that the tables have gone through, in order. It is empty for a
// database that was never used.
func (t *Tx) Steps() ([]int, error) {
	there, err := t.hasTable("schema_migrations")
	if err != nil || !there {
		return nil, err
	}
	var out []int
	err = t.Rows(`SELECT n FROM schema_migrations ORDER BY n`, nil, func(scan func(...any) error) error {
		var n int
		err := scan(&n)
		out = append(out, n)
		return err
	})
	return out, err
}

func (t *Tx) hasTable(name string) (bool, error) {
	q := `SELECT COUNT(*) FROM sqlite_schema WHERE type = 'table' AND name = ?`
	if t.kind == Postgres {
		q = `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?`
	}
	var n int
	err := t.Row(q, []any{name}, &n)
	return n > 0, err
}

// Pending returns the steps that the program will take when this database is opened. It is an error if the
// database has gone through steps that the program does not know.
func (t *Tx) Pending() ([]int, error) {
	done, err := t.Steps()
	if err != nil {
		return nil, err
	}
	known, err := steps()
	if err != nil {
		return nil, err
	}
	var out []int
	for _, s := range known {
		if !slices.Contains(done, s.n) {
			out = append(out, s.n)
		}
	}
	return out, newer(done, known)
}

// ErrNewer means that a newer version of the program has changed the tables.
var ErrNewer = errors.New("the data comes from a newer version of Obhijatra")

func newer(done []int, known []step) error {
	for _, n := range done {
		if !slices.ContainsFunc(known, func(s step) bool { return s.n == n }) {
			return fmt.Errorf("%w (step %d, this program knows %d); install the newer version", ErrNewer, done[len(done)-1], known[len(known)-1].n)
		}
	}
	return nil
}

// Table is a table and its columns.
type Table struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	// types are those of the database: "jsonb", "BLOB".
	types []string
}

var tableMade = regexp.MustCompile(`(?m)^\s*(CREATE|DROP) TABLE (\w+)`)

// Tables returns every table that the steps so far have made, in an order in which they can be filled: a row
// refers only to rows of tables before its own. schema_migrations is not among them.
func (t *Tx) Tables() ([]Table, error) {
	done, err := t.Steps()
	if err != nil {
		return nil, err
	}
	known, err := steps()
	if err != nil {
		return nil, err
	}
	if err := newer(done, known); err != nil {
		return nil, err
	}
	var names []string
	for _, s := range known {
		if !slices.Contains(done, s.n) {
			continue
		}
		for _, m := range tableMade.FindAllStringSubmatch(s.sql, -1) {
			if m[1] == "CREATE" {
				names = append(names, m[2])
			} else {
				names = slices.DeleteFunc(names, func(n string) bool { return n == m[2] })
			}
		}
	}
	out := make([]Table, len(names))
	for i, name := range names {
		if out[i], err = t.table(name); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (t *Tx) table(name string) (Table, error) {
	q := `SELECT name, type FROM pragma_table_info(?) ORDER BY cid`
	if t.kind == Postgres {
		q = `SELECT column_name, data_type FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = ? ORDER BY ordinal_position`
	}
	out := Table{Name: name}
	err := t.Rows(q, []any{name}, func(scan func(...any) error) error {
		var column, kind string
		err := scan(&column, &kind)
		out.Columns, out.types = append(out.Columns, column), append(out.types, kind)
		return err
	})
	if err == nil && len(out.Columns) == 0 {
		err = fmt.Errorf("the table %s is missing from the database", name)
	}
	return out, err
}

// Copy calls each for every row of a table from Tables. A value is nil, an int64, a string or a []byte.
// The slice is used again for the next row.
func (t *Tx) Copy(table Table, each func(row []any) error) error {
	list := make([]string, len(table.Columns))
	for i, c := range table.Columns {
		if list[i] = c; table.types[i] == "jsonb" {
			list[i] = "CAST(" + c + " AS text)"
		}
	}
	row, into := make([]any, len(list)), make([]any, len(list))
	for i := range row {
		into[i] = &row[i]
	}
	return t.Rows(`SELECT `+strings.Join(list, ", ")+` FROM `+table.Name, nil, func(scan func(...any) error) error {
		if err := scan(into...); err != nil {
			return err
		}
		for i, v := range row {
			switch v := v.(type) {
			case nil, int64, string:
			case int32:
				row[i] = int64(v)
			case []byte:
				if table.types[i] != "BLOB" && table.types[i] != "bytea" && utf8.Valid(v) {
					row[i] = string(v)
				}
			default:
				return fmt.Errorf("%s.%s holds a value of type %T, which cannot be copied", table.Name, table.Columns[i], v)
			}
		}
		return each(row)
	})
}

// Fill returns a function that adds rows to a table, with the values as Copy gives them, and one that must
// be called after the last row. add keeps the values and not the slice.
func (t *Tx) Fill(name string, columns []string) (add func(row []any) error, flush func() error, err error) {
	table, err := t.table(name)
	if err != nil {
		return nil, nil, err
	}
	places := make([]string, len(columns))
	for i, c := range columns {
		at := slices.Index(table.Columns, c)
		if at < 0 {
			return nil, nil, fmt.Errorf("the table %s has no column %q", name, c)
		}
		if places[i] = "?"; table.types[at] == "jsonb" {
			places[i] = t.kind.JSONParam()
		}
	}
	one := "(" + strings.Join(places, ", ") + ")"
	start := `INSERT INTO ` + name + ` (` + strings.Join(columns, ", ") + `) VALUES `
	const values, bytes = 2000, 1 << 20 // in one statement; more does not make it any faster
	most := max(1, values/max(1, len(columns)))
	var args []any
	rows, size := 0, 0
	flush = func() error {
		if rows == 0 {
			return nil
		}
		_, err := t.Exec(start+strings.TrimSuffix(strings.Repeat(one+", ", rows), ", "), args...)
		args, rows, size = args[:0], 0, 0
		if err != nil {
			return fmt.Errorf("table %s: %w", name, err)
		}
		return nil
	}
	add = func(row []any) error {
		if len(row) != len(columns) {
			return fmt.Errorf("table %s: a row has %d values for %d columns", name, len(row), len(columns))
		}
		args = append(args, row...)
		rows++
		for _, v := range row {
			switch v := v.(type) {
			case string:
				size += len(v)
			case []byte:
				size += len(v)
			}
		}
		if rows == most || size > bytes {
			return flush()
		}
		return nil
	}
	return add, flush, nil
}

// ErrInUse means that a database is not empty.
var ErrInUse = errors.New("the database is not empty")

// Fresh opens a database that must be empty, makes the tables as they are after these steps, and calls fill
// in one transaction. If fill returns an error, nothing is kept. Afterwards the tables are as old as the
// steps; Migrate takes the rest.
func Fresh(ctx context.Context, c Config, done []int, fill func(*Tx) error) (*DB, error) {
	known, err := steps()
	if err != nil {
		return nil, err
	}
	if len(done) == 0 || !slices.IsSorted(done) {
		return nil, errors.New("a copy of a database must name the steps of its tables, in order")
	}
	if err := newer(done, known); err != nil {
		return nil, err
	}
	d, err := connect(ctx, c)
	if err != nil {
		return nil, err
	}
	err = d.write(ctx, d.limits.start, func(t *Tx) error {
		if had, err := t.hasTables(); err != nil || had {
			return errors.Join(err, ErrInUse)
		}
		if d.kind == Postgres {
			// Files are written while the transaction is open, and that may take long.
			if _, err := t.Exec(`SET LOCAL idle_in_transaction_session_timeout = 0`); err != nil {
				return err
			}
		}
		if err := t.prepareSteps(); err != nil {
			return err
		}
		for _, s := range known {
			if slices.Contains(done, s.n) {
				if err := t.take(s); err != nil {
					return err
				}
			}
		}
		return fill(t)
	})
	if err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

func (t *Tx) hasTables() (bool, error) {
	q := `SELECT COUNT(*) FROM sqlite_schema`
	if t.kind == Postgres {
		q = `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema()`
	}
	var n int
	err := t.Row(q, nil, &n)
	return n > 0, err
}
