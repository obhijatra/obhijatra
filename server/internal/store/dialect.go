// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ncruces/go-sqlite3"
)

// Kind is the database product.
type Kind int

const (
	// SQLite is the built-in database: one encrypted file.
	SQLite Kind = iota
	// Postgres is PostgreSQL 16 or newer.
	Postgres
)

func (k Kind) String() string {
	if k == Postgres {
		return "postgresql"
	}
	return "sqlite"
}

// rebind turns ? placeholders into $1, $2 … for PostgreSQL. A ? inside quotes is left alone.
func (k Kind) rebind(q string) string {
	if k == SQLite || !strings.Contains(q, "?") {
		return q
	}
	var b strings.Builder
	b.Grow(len(q) + 16)
	n, quoted := 0, false
	for i := 0; i < len(q); i++ {
		switch c := q[i]; {
		case c == '\'':
			quoted = !quoted
			b.WriteByte(c)
		case c == '?' && !quoted:
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// JSONText returns an SQL expression for the text of a value inside a JSON column, and the argument
// it needs. Each path element is an object key. The result is NULL when the value is missing.
//
// Keys come from form definitions, so they are always passed as arguments, never put into the SQL.
func (k Kind) JSONText(column string, path ...string) (string, any) {
	if k == Postgres {
		return "(" + column + " #>> CAST(? AS text[]))", pgTextArray(path)
	}
	var b strings.Builder
	b.WriteString("$")
	for _, p := range path {
		b.WriteString(`."`)
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p))
		b.WriteString(`"`)
	}
	return "json_extract(" + column + ", ?)", b.String()
}

func pgTextArray(path []string) string {
	q := make([]string, len(path))
	for i, p := range path {
		q[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p) + `"`
	}
	return "{" + strings.Join(q, ",") + "}"
}

// JSONParam returns the placeholder to use when writing JSON text into a JSON column.
func (k Kind) JSONParam() string {
	if k == Postgres {
		return "CAST(? AS jsonb)"
	}
	return "?"
}

// Numeric returns an SQL expression that is the number in a text expression, or NULL if it is not one.
func (k Kind) Numeric(expr string) string {
	if k == Postgres {
		return "(CASE WHEN " + expr + ` ~ '^-?[0-9]+(\.[0-9]+)?$' THEN CAST(` + expr + " AS numeric) END)"
	}
	return "(CASE WHEN " + expr + " GLOB '[-0-9]*' AND " + expr + " NOT GLOB '*[^-0-9.]*' THEN CAST(" + expr + " AS REAL) END)"
}

func wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case isUnique(err):
		return fmt.Errorf("%w: %w", ErrConflict, err)
	default:
		return err
	}
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "23505"
	}
	return errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) || errors.Is(err, sqlite3.CONSTRAINT_PRIMARYKEY)
}

func retryable(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "40001" || pg.Code == "40P01"
	}
	return errors.Is(err, sqlite3.BUSY)
}
