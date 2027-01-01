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

	"github.com/obhijatra/obhijatra/server/internal/numeral"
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

// JSONText returns an SQL expression for the text of a single value inside a JSON column, and the
// argument it needs. Each path element is an object key. The result is NULL when the value is missing.
// A whole number reads the same on both databases. The rest that is not text does not, so do not
// compare true, false, lists or objects this way: records have no true or false, and lists have
// JSONListHas.
//
// Keys come from form definitions, so they are always passed as arguments, never put into the SQL.
func (k Kind) JSONText(column string, path ...string) (string, any) {
	if k == Postgres {
		return "(" + column + " #>> CAST(? AS text[]))", pgTextArray(path)
	}
	return "CAST(json_extract(" + column + ", ?) AS TEXT)", sqlitePath(path)
}

// jsonSize returns an SQL expression for how many bytes a JSON column takes, more or less. Neither database
// reads the value for it.
func (k Kind) jsonSize(column string) string {
	if k == Postgres {
		return "pg_column_size(" + column + ")"
	}
	return "octet_length(" + column + ")"
}

// JSONListHas returns an SQL condition that is true when the list at path holds the text value, and
// the arguments it needs. A single text counts as a list of one. It is never NULL.
func (k Kind) JSONListHas(column string, path []string, value string) (string, []any) {
	if k == Postgres {
		return "COALESCE((" + column + " #> CAST(? AS text[])) @> to_jsonb(CAST(? AS text)), FALSE)", []any{pgTextArray(path), value}
	}
	// json_each also goes through the values of an object, whose keys are text. The inner SELECT keeps
	// a column called "value" or "type" from being taken for one of json_each's own.
	return "EXISTS (SELECT 1 FROM (SELECT " + column + " AS doc) d, json_each(d.doc, ?) item WHERE item.value = ? AND item.type = 'text' AND typeof(item.key) <> 'text')",
		[]any{sqlitePath(path), value}
}

func sqlitePath(path []string) string {
	var b strings.Builder
	b.WriteString("$")
	for _, p := range path {
		b.WriteString(`."`)
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p))
		b.WriteString(`"`)
	}
	return b.String()
}

func pgTextArray(path []string) string {
	q := make([]string, len(path))
	for i, p := range path {
		q[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p) + `"`
	}
	return "{" + strings.Join(q, ",") + "}"
}

// Composed returns an SQL expression for a text expression in the composed form of Unicode (NFC). The same
// word can be typed in two ways that look alike, and in this form they are equal. Names are put in order by it
// too, because রায়হান then stands between রানা and রাশেদ. It needs the arguments of expr once.
func (k Kind) Composed(expr string) string {
	if k == Postgres {
		return "normalize(" + expr + ", NFC)"
	}
	return "composed(" + expr + ")"
}

// position returns an SQL expression for the place at which a text stands in another one, counted from 1, or 0.
func (k Kind) position(in, text string) string {
	if k == Postgres {
		return "strpos(" + in + ", " + text + ")"
	}
	return "instr(" + in + ", " + text + ")"
}

// JSONParam returns the placeholder to use when writing JSON text into a JSON column.
func (k Kind) JSONParam() string {
	if k == Postgres {
		return "CAST(? AS jsonb)"
	}
	return "?"
}

// Numeric returns an SQL expression that is the number in a text expression, or NULL if the text is
// not one, such as a date or a phone number. It needs the arguments of expr once. What a number is, is
// decided in package numeral, for both databases and for the rest of the program.
func (k Kind) Numeric(expr string) string {
	if k == SQLite {
		return "answer_number(" + expr + ")"
	}
	return pgNumber(expr, "")
}

// Amount is Numeric, but NULL also for codes such as 007.
func (k Kind) Amount(expr string) string {
	if k == SQLite {
		return "answer_amount(" + expr + ")"
	}
	return pgNumber(expr, " AND v !~ '"+numeral.CodePattern+"'")
}

func pgNumber(expr, and string) string {
	return fmt.Sprintf("(SELECT CASE WHEN length(v) <= %d AND v ~ '%s'%s THEN CAST(v AS numeric) END FROM (SELECT %s AS v) q)", numeral.Max, numeral.Pattern, and, expr)
}

// numberParam returns the placeholder and the argument for the number in a text.
func (k Kind) numberParam(text string) (string, any, error) {
	n, ok := numeral.Parse(text)
	switch {
	case !ok:
		return "", nil, fmt.Errorf("%w: %q is not a number", ErrQuery, text)
	case k == Postgres:
		return "CAST(? AS numeric)", text, nil
	}
	return "?", n, nil
}

func wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case isUnique(err):
		return fmt.Errorf("%w: %w", ErrConflict, err)
	case isText(err):
		return fmt.Errorf("%w: %w", ErrText, err)
	case isBusy(err):
		return fmt.Errorf("%w: %w", ErrBusy, err)
	case errors.Is(err, sqlite3.FULL):
		return fmt.Errorf("%w: %w", ErrFull, err)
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

// isText finds PostgreSQL's two refusals of text it cannot store: in plain text and inside JSON.
func isText(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "22021" || pg.Code == "22P05")
}

// isBusy finds a lock that did not come free in time: PostgreSQL's lock_timeout and SQLite's
// busy_timeout.
func isBusy(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "55P03"
	}
	return errors.Is(err, sqlite3.BUSY)
}

func retryable(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "40001" || pg.Code == "40P01"
	}
	return errors.Is(err, sqlite3.BUSY)
}
