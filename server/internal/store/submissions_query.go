// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/numeral"
	"github.com/obhijatra/obhijatra/server/internal/xmlname"
)

// SubmissionQuery selects records of one form. The zero values of its parts select the records that
// lists normally show: not deleted, not held back.
type SubmissionQuery struct {
	Form string
	// Scopes are the outcomes of permission checks. Every one of them must allow a record; without
	// any, nothing is found.
	Scopes []authz.Scope
	Where  Cond
	// Search looks in the record's name and, for whoever may know it, its collector's name, and finds a record
	// by its ID.
	Search      string
	Quarantined Include
	Deleted     Include
	// Until leaves out records received after this time. 0 means no limit.
	Until int64
}

// Include says what to do with records that lists normally leave out.
type Include int

const (
	Without Include = iota
	With
	Only
)

// Kinds of value inside a record, which decide how it is compared.
const (
	FieldText   = "text"
	FieldNumber = "number"
	// FieldList is an answer that can hold several values, such as select-multiple.
	FieldList = "list"
)

// JSONField names a value inside a record's answers.
type JSONField struct {
	// Repeats are the paths of the repeats around the value, outermost first, each below the one
	// before. A condition on such a value holds if it holds in any instance.
	Repeats [][]string
	Path    []string
	Kind    string
	// Versions are the IDs of the form's versions in which the path leads to this value; in other
	// versions it means something else. None stands for all of them.
	Versions []string
}

// Operators of a condition.
const (
	OpAll      = "all"
	OpAny      = "any"
	OpEq       = "eq"
	OpNe       = "ne"
	OpContains = "contains"
	OpLt       = "lt"
	OpLte      = "lte"
	OpGt       = "gt"
	OpGte      = "gte"
	OpIn       = "in"
	OpFilled   = "filled"
	OpEmpty    = "empty"
)

// Cond is a condition on a record. The zero Cond holds for every record.
type Cond struct {
	Op   string
	Subs []Cond // for OpAll and OpAny
	// Column names one of the record's own properties, see submissionColumns. Otherwise Field is set.
	Column string
	Field  *JSONField
	Values []string
	// Numbers compares as numbers, whatever the kind of the field.
	Numbers bool
	// Amounts is for eq, ne and in on text: a number is also found where it is written in another way, as
	// 10000000 is in 1.0E7. A code is found only as it is: 007 is not 7.
	Amounts bool
}

// ErrQuery means a condition does not make sense. Callers should have checked before.
var ErrQuery = errors.New("the query does not make sense")

type column struct {
	sql  string
	kind string // text, int, yes
}

// submissionColumns are the properties of a record that can be used in conditions and for sorting.
var submissionColumns = map[string]column{
	"id":        {"s.id", "text"},
	"instance":  {"s.current_instance", "text"},
	"title":     {"s.title", "text"},
	"review":    {"s.review", "text"},
	"account":   {"s.account_id", "text"},
	"device":    {"s.device_id", "text"},
	"link":      {"s.link_id", "text"},
	"source":    {"s.source", "text"},
	"version":   {"s.version_id", "text"},
	"collector": {"COALESCE((SELECT a.name FROM accounts a WHERE a.id = s.account_id), '')", "text"},
	"received":  {"s.received_at", "int"},
	"updated":   {"s.updated_at", "int"},
	"completed": {"s.completed_at", "int"},
	"conflict":  {"s.conflict = 1", "yes"},
	"files":     {"EXISTS (SELECT 1 FROM submission_files sf WHERE sf.submission_id = s.id AND sf.rev = s.rev)", "yes"},
	"missing":   {"s.files_missing > 0", "yes"},
	"flags":     {"EXISTS (SELECT 1 FROM submission_revisions sr WHERE sr.submission_id = s.id AND sr.rev = s.rev AND CAST(sr.flags AS TEXT) <> '[]')", "yes"},
}

// sqlPart is a piece of a statement with its arguments.
type sqlPart struct {
	sql  string
	args []any
}

func part(sql string, args ...any) sqlPart { return sqlPart{sql, args} }

func join(sep string, ps []sqlPart) sqlPart {
	var out sqlPart
	texts := make([]string, len(ps))
	for i, p := range ps {
		texts[i] = p.sql
		out.args = append(out.args, p.args...)
	}
	out.sql = strings.Join(texts, sep)
	return out
}

// visible turns permission scopes into a condition on "submissions s". It is the only place that
// does. Whatever it does not understand allows nothing.
func (k Kind) visible(scopes []authz.Scope) (string, []any) {
	const nothing = "1 = 0"
	if len(scopes) == 0 {
		return nothing, nil
	}
	var all []sqlPart
	for _, sc := range scopes {
		if !sc.OK() || sc.Project() == "" {
			return nothing, nil
		}
		// Asked through the form, not the record's own project_id, which no index for lists holds.
		all = append(all, part("s.form_id IN (SELECT vf.id FROM forms vf WHERE vf.project_id = ?)", sc.Project()))
		if len(sc.Rows()) == 0 {
			continue
		}
		var any []sqlPart
		for _, r := range sc.Rows() {
			if p, ok := k.visibleRows(sc.Who(), r); ok {
				any = append(any, p)
			}
		}
		if len(any) == 0 {
			return nothing, nil
		}
		either := join(" OR ", any)
		all = append(all, part("("+either.sql+")", either.args...))
	}
	p := join(" AND ", all)
	return p.sql, p.args
}

func (k Kind) visibleRows(who authz.Principal, r authz.Rows) (sqlPart, bool) {
	switch r.Kind {
	case "own":
		return part("s.account_id = ?", who.Account), who.Account != ""
	case "match":
		// Someone without the property sees nothing, not the records where the answer is missing too.
		want := who.Properties[r.Property]
		path := strings.Split(r.Field, "/")
		if want == "" || !validPath(path) {
			return sqlPart{}, false
		}
		v := k.text("s.data", path)
		// Typed answers are stored composed, but codes of choices as the form has them.
		return part(k.Composed(v.sql)+" = ?", append(v.args, norm.NFC.String(want))...), true
	}
	return sqlPart{}, false
}

func validPath(path []string) bool {
	for _, p := range path {
		if !xmlname.Is(p) {
			return false
		}
	}
	return len(path) > 0
}

// text is the text of a single answer below base, or NULL.
func (k Kind) text(base string, path []string) sqlPart {
	e, arg := k.JSONText(base, path...)
	if k == SQLite {
		// json_extract gives numbers as numbers, which never equal text.
		e = "CAST(" + e + " AS TEXT)"
	}
	return part(e, arg)
}

// order makes text compare by code point, as SQLite always does. What it is given should be composed: in that form
// ড় comes right after ড, while the one sign for it stands behind the whole alphabet.
func (k Kind) order(expr string) string {
	if k == Postgres {
		return "(" + expr + `) COLLATE "C"`
	}
	return expr
}

// instances is a FROM item with one row per instance of a repeat below base. name.value is the
// instance.
func (k Kind) instances(base string, path []string, name string) sqlPart {
	_, arg := k.JSONText(base, path...)
	if k == Postgres {
		at := base + " #> CAST(? AS text[])"
		return part("jsonb_array_elements(CASE jsonb_typeof("+at+") WHEN 'array' THEN "+at+
			" WHEN 'object' THEN jsonb_build_array("+at+") ELSE CAST('[]' AS jsonb) END) AS "+name+"(value)", arg, arg, arg)
	}
	at := "json_extract(" + base + ", ?)"
	return part("json_each(CASE json_type("+base+", ?) WHEN 'array' THEN "+at+
		" WHEN 'object' THEN '[' || "+at+" || ']' ELSE '[]' END) AS "+name, arg, arg, arg)
}

// elements is a FROM item with one row per chosen value; the text is name.value.
func (k Kind) elements(base string, path []string, name string) sqlPart {
	_, arg := k.JSONText(base, path...)
	if k == Postgres {
		at := base + " #> CAST(? AS text[])"
		return part("jsonb_array_elements_text(CASE jsonb_typeof("+at+") WHEN 'array' THEN "+at+
			" ELSE jsonb_build_array("+base+" #>> CAST(? AS text[])) END) AS "+name+"(value)", arg, arg, arg)
	}
	at := "json_extract(" + base + ", ?)"
	return part("json_each(CASE json_type("+base+", ?) WHEN 'array' THEN "+at+" ELSE json_array("+at+") END) AS "+name, arg, arg, arg)
}

func (k Kind) cond(c Cond) (sqlPart, error) {
	switch c.Op {
	case "":
		return part("1 = 1"), nil
	case OpAll, OpAny:
		if len(c.Subs) == 0 {
			return part("1 = 1"), nil
		}
		var ps []sqlPart
		for _, s := range c.Subs {
			p, err := k.cond(s)
			if err != nil {
				return p, err
			}
			ps = append(ps, p)
		}
		sep := " AND "
		if c.Op == OpAny {
			sep = " OR "
		}
		p := join(sep, ps)
		return part("("+p.sql+")", p.args...), nil
	case OpNe, OpEmpty:
		// Also true where there is no answer.
		c.Op = map[string]string{OpNe: OpEq, OpEmpty: OpFilled}[c.Op]
		p, err := k.cond(c)
		return part("(("+p.sql+") IS NOT TRUE)", p.args...), err
	}
	if c.Field != nil {
		return k.fieldCond(c)
	}
	col, ok := submissionColumns[c.Column]
	switch {
	case !ok:
		return sqlPart{}, fmt.Errorf("%w: no column %q", ErrQuery, c.Column)
	case col.kind == "yes":
		if c.Op != OpFilled {
			return sqlPart{}, fmt.Errorf("%w: %s of a yes/no column", ErrQuery, c.Op)
		}
		return part("(" + col.sql + ")"), nil
	case col.kind == "int":
		return intCond(col.sql, c)
	}
	return k.compare(part(col.sql), c)
}

func intCond(expr string, c Cond) (sqlPart, error) {
	sign, ok := signs[c.Op]
	if !ok || len(c.Values) != 1 {
		return sqlPart{}, fmt.Errorf("%w: %s of a time", ErrQuery, c.Op)
	}
	n, err := strconv.ParseInt(c.Values[0], 10, 64)
	if err != nil {
		return sqlPart{}, fmt.Errorf("%w: %q is not a time", ErrQuery, c.Values[0])
	}
	return part(expr+" "+sign+" ?", n), nil
}

var signs = map[string]string{OpEq: "=", OpLt: "<", OpLte: "<=", OpGt: ">", OpGte: ">="}

// fieldCond wraps the comparison in one EXISTS over the repeats and chosen values around it.
func (k Kind) fieldCond(c Cond) (sqlPart, error) {
	f := c.Field
	if !validPath(f.Path) {
		return sqlPart{}, fmt.Errorf("%w: field path", ErrQuery)
	}
	base := "s.data"
	var from []sqlPart
	for i, r := range f.Repeats {
		if !validPath(r) {
			return sqlPart{}, fmt.Errorf("%w: repeat path", ErrQuery)
		}
		name := "r" + strconv.Itoa(i)
		from = append(from, k.instances(base, r, name))
		base = name + ".value"
	}
	v := k.text(base, f.Path)
	if f.Kind == FieldList && c.Op != OpFilled {
		from = append(from, k.elements(base, f.Path, "e"))
		v = part("CAST(e.value AS TEXT)")
	}
	v = f.of(v)
	c.Numbers = c.Numbers || f.Kind == FieldNumber && c.Op != OpContains && c.Op != OpFilled
	p, err := k.compare(v, c)
	if err != nil || len(from) == 0 {
		return p, err
	}
	items := join(", ", from)
	return part("EXISTS (SELECT 1 FROM "+items.sql+" WHERE "+p.sql+")", append(items.args, p.args...)...), nil
}

// of leaves out what other versions have in the place of the value.
func (f *JSONField) of(v sqlPart) sqlPart {
	if len(f.Versions) == 0 {
		return v
	}
	return part("CASE WHEN s.version_id IN ("+In(len(f.Versions))+") THEN "+v.sql+" END", append(Args(f.Versions), v.args...)...)
}

func (k Kind) compare(v sqlPart, c Cond) (sqlPart, error) {
	with := func(sql string, args ...any) sqlPart {
		return part(sql, append(append([]any(nil), v.args...), args...)...)
	}
	switch {
	case c.Op == OpFilled:
		return part("("+v.sql+" IS NOT NULL AND "+v.sql+" <> '')", append(append([]any(nil), v.args...), v.args...)...), nil
	case len(c.Values) == 0:
		return sqlPart{}, fmt.Errorf("%w: %s without a value", ErrQuery, c.Op)
	case c.Op == OpContains:
		return with(k.contains(v.sql), containing(c.Values[0])), nil
	case c.Numbers:
		return k.compareNumbers(part(k.Numeric(v.sql), v.args...), c)
	case c.Amounts:
		return k.compareAmounts(v, c.Values)
	case c.Op == OpIn:
		return with(v.sql+" IN ("+In(len(c.Values))+")", Args(c.Values)...), nil
	}
	sign, ok := signs[c.Op]
	switch {
	case !ok:
		return sqlPart{}, fmt.Errorf("%w: operator %q", ErrQuery, c.Op)
	case c.Op == OpEq:
		return with(v.sql+" = ?", c.Values[0]), nil
	}
	// Dates and times are compared as far as the wanted value goes: "up to 2026-12-26" includes
	// all of that day.
	return with(k.order(fmt.Sprintf("substr(%s, 1, %d)", v.sql, len([]rune(c.Values[0]))))+" "+sign+" CAST(? AS TEXT)", c.Values[0]), nil
}

func (k Kind) compareAmounts(v sqlPart, values []string) (sqlPart, error) {
	same, err := k.compare(v, Cond{Op: OpIn, Values: values})
	amounts := slices.DeleteFunc(slices.Clone(values), func(text string) bool { return !numeral.IsAmount(text) })
	if err != nil || len(amounts) == 0 {
		return same, err
	}
	equal, err := k.compareNumbers(part(k.Amount(v.sql), v.args...), Cond{Op: OpIn, Values: amounts})
	either := join(" OR ", []sqlPart{same, equal})
	return part("("+either.sql+")", either.args...), err
}

func (k Kind) compareNumbers(n sqlPart, c Cond) (sqlPart, error) {
	sign, ok := signs[c.Op]
	if c.Op == OpIn {
		sign, ok = "IN", true
	}
	if !ok {
		return sqlPart{}, fmt.Errorf("%w: %s of a number", ErrQuery, c.Op)
	}
	var wanted []sqlPart
	for _, text := range c.Values {
		param, n, err := k.numberParam(text)
		if err != nil {
			return sqlPart{}, err
		}
		wanted = append(wanted, part(param, n))
	}
	w := join(", ", wanted)
	return part(n.sql+" "+sign+" ("+w.sql+")", append(append([]any(nil), n.args...), w.args...)...), nil
}

var likeEscapes = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// contains asks whether an expression holds a text, whatever its capitals and however its letters were typed: also
// ড finds ড়, as long as somebody has only typed so far. Its argument is what containing returns.
func (k Kind) contains(expr string) string {
	return "lower(" + k.Composed(expr) + `) LIKE lower(CAST(? AS TEXT)) ESCAPE '\'`
}

func containing(text string) string {
	return "%" + likeEscapes.Replace(norm.NFC.String(text)) + "%"
}

// where builds the condition of a whole query.
func (q SubmissionQuery) where(k Kind) (sqlPart, error) {
	ps := []sqlPart{part("s.form_id = ?", q.Form)}
	scope, args := k.visible(q.Scopes)
	ps = append(ps, part(scope, args...))
	// Written exactly like the condition of the submissions_live indexes, so that they are used.
	switch q.Deleted {
	case Without:
		ps = append(ps, part("s.deleted_at IS NULL"))
	case Only:
		ps = append(ps, part("s.deleted_at IS NOT NULL"))
	}
	switch q.Quarantined {
	case Without:
		ps = append(ps, part("s.quarantine IS NULL"))
	case Only:
		ps = append(ps, part("s.quarantine IS NOT NULL"))
	}
	if q.Until > 0 {
		ps = append(ps, part("s.received_at <= ?", q.Until))
	}
	if q.Search != "" {
		like := containing(q.Search)
		find := []sqlPart{part(k.contains("s.title"), like)}
		if seesNames(q.Scopes) {
			find = append(find, part(`s.account_id IN (SELECT a.id FROM accounts a WHERE `+k.contains("a.name")+`)`, like))
		}
		find = append(find, part(`s.id = ? OR s.current_instance = ? OR s.root_instance = ?`, q.Search, q.Search, q.Search))
		either := join(" OR ", find)
		ps = append(ps, part("("+either.sql+")", either.args...))
	}
	c, err := k.cond(q.Where)
	return join(" AND ", append(ps, c)), err
}

// SubmissionSort orders a list. The zero value is by time received, oldest first.
type SubmissionSort struct {
	// Column is one of submissionColumns; or Field is set.
	Column string
	Field  *JSONField
	Desc   bool
}

// SubmissionMark is a place in a sorted list: right after the record with this ID and sort value.
type SubmissionMark struct {
	ID string
	// Value is nil for records without an answer, which come last.
	Value *string
}

// sortTextMax keeps the marks short when answers are long. Records that agree this far are in the
// order of their IDs.
const sortTextMax = 200

// SubmissionPage returns up to limit records after a mark (nil for the first page), and the mark of
// the last one.
func (t *Tx) SubmissionPage(q SubmissionQuery, by SubmissionSort, after *SubmissionMark, limit int) ([]SubmissionRow, *SubmissionMark, error) {
	where, err := q.where(t.kind)
	if err != nil {
		return nil, nil, err
	}
	if by.Column == "collector" && !seesNames(q.Scopes) {
		return nil, nil, fmt.Errorf("%w: the names of collectors are not for everyone", ErrQuery)
	}
	key, kind, err := t.kind.sortKey(by)
	if err != nil {
		return nil, nil, err
	}
	if after != nil {
		m, err := t.kind.afterMark(key, kind, by.Desc, *after)
		if err != nil {
			return nil, nil, err
		}
		where = join(" AND ", []sqlPart{where, m})
	}
	dir := ""
	if by.Desc {
		dir = " DESC"
	}
	order := "k" + dir + ", s.id" + dir
	if by.Field != nil {
		order = "missing, " + order
	}
	args := append(append(append(append([]any(nil), key.args...), key.args...), where.args...), limit)
	var ids []string
	var last *SubmissionMark
	// The IDs first, from an index where there is one; the wide rows only for what is shown.
	err = t.Rows(`SELECT s.id, `+key.sql+` AS k, (CASE WHEN `+key.sql+` IS NULL THEN 1 ELSE 0 END) AS missing FROM submissions s WHERE `+where.sql+
		` ORDER BY `+order+` LIMIT ?`, args, func(scan func(...any) error) error {
		m := SubmissionMark{}
		var missing int
		err := scan(&m.ID, &m.Value, &missing)
		ids = append(ids, m.ID)
		last = &m
		return err
	})
	if err != nil || len(ids) == 0 {
		return nil, nil, err
	}
	rows, err := t.SubmissionsByID(ids, q.Scopes...)
	return rows, last, err
}

func (k Kind) sortKey(by SubmissionSort) (sqlPart, string, error) {
	if by.Field != nil {
		if len(by.Field.Repeats) > 0 || !validPath(by.Field.Path) {
			return sqlPart{}, "", fmt.Errorf("%w: cannot sort by this field", ErrQuery)
		}
		v := by.Field.of(k.text("s.data", by.Field.Path))
		if by.Field.Kind == FieldNumber {
			return part(k.Numeric(v.sql), v.args...), "number", nil
		}
		return part(k.order(k.Composed(fmt.Sprintf("substr(%s, 1, %d)", v.sql, sortTextMax))), v.args...), "text", nil
	}
	name := by.Column
	if name == "" {
		name = "received"
	}
	c, ok := submissionColumns[name]
	switch {
	case !ok || c.kind == "yes":
		return sqlPart{}, "", fmt.Errorf("%w: cannot sort by %q", ErrQuery, name)
	case c.kind == "int":
		return part(c.sql), "int", nil
	case name == "id":
		return part(c.sql), "text", nil
	}
	return part(k.order(k.Composed(fmt.Sprintf("substr(COALESCE(%s, ''), 1, %d)", c.sql, sortTextMax)))), "text", nil
}

// markNumber is how the databases write the numbers that numeral.Parse accepts: PostgreSQL in full,
// with up to 199 digits, and SQLite as 1e+07.
var markNumber = regexp.MustCompile(`^-?[0-9]{1,200}(\.[0-9]{1,200})?(e[+-][0-9]{2,3})?$`)

func (k Kind) afterMark(key sqlPart, kind string, desc bool, m SubmissionMark) (sqlPart, error) {
	sign := ">"
	if desc {
		sign = "<"
	}
	if m.Value == nil {
		return part("("+key.sql+" IS NULL AND s.id "+sign+" ?)", append(append([]any(nil), key.args...), m.ID)...), nil
	}
	param, value := "?", any(*m.Value)
	var err error
	switch {
	case kind == "int":
		value, err = strconv.ParseInt(*m.Value, 10, 64)
	case kind == "number" && !markNumber.MatchString(*m.Value):
		err = strconv.ErrSyntax
	case kind == "number":
		// SQLite's own reading of the text might differ in the last digit.
		value, err = strconv.ParseFloat(*m.Value, 64)
		if k == Postgres {
			param, value = "CAST(? AS numeric)", *m.Value
		}
	}
	if err != nil {
		return sqlPart{}, fmt.Errorf("%w: mark", ErrQuery)
	}
	if kind == "int" {
		// A comparison of pairs can use an index on (time, id).
		return part("("+key.sql+", s.id) "+sign+" (?, ?)", append(append([]any(nil), key.args...), value, m.ID)...), nil
	}
	var args []any
	for _, extra := range [][]any{{value}, {value, m.ID}, nil} {
		args = append(append(args, key.args...), extra...)
	}
	return part("("+key.sql+" "+sign+" "+param+" OR ("+key.sql+" = "+param+" AND s.id "+sign+" ?) OR "+key.sql+" IS NULL)", args...), nil
}

// SubmissionCount counts records, but stops at limit.
func (t *Tx) SubmissionCount(q SubmissionQuery, limit int) (int, error) {
	w, err := q.where(t.kind)
	if err != nil {
		return 0, err
	}
	var n int
	err = t.Row(`SELECT COUNT(*) FROM (SELECT 1 AS one FROM submissions s WHERE `+w.sql+` LIMIT ?) x`, append(w.args, limit), &n)
	return n, err
}

// SubmissionTally is how many records share a value.
type SubmissionTally struct {
	Key   string
	Count int64
}

// SubmissionTallies counts records by "review", "account", or by quarter of an hour ("received" or
// "completed"; the key is then the number of the quarter since 1970), most frequent first.
func (t *Tx) SubmissionTallies(q SubmissionQuery, by string) ([]SubmissionTally, error) {
	w, err := q.where(t.kind)
	if err != nil {
		return nil, err
	}
	c, ok := submissionColumns[by]
	if !ok || c.kind == "yes" {
		return nil, fmt.Errorf("%w: cannot count by %q", ErrQuery, by)
	}
	key := "COALESCE(" + c.sql + ", '')"
	if c.kind == "int" {
		key = c.sql + " / 900000"
	}
	out := []SubmissionTally{}
	err = t.Rows(`SELECT `+key+` AS k, COUNT(*) AS n FROM submissions s WHERE `+w.sql+` GROUP BY 1 ORDER BY 2 DESC, 1`, w.args, func(scan func(...any) error) error {
		var y SubmissionTally
		err := scan(&y.Key, &y.Count)
		out = append(out, y)
		return err
	})
	return out, err
}

// AccountNames returns the names of the people whose IDs are the keys of tallies.
func (t *Tx) AccountNames(of []SubmissionTally) (map[string]string, error) {
	ids := make([]string, len(of))
	for i, y := range of {
		ids[i] = y.Key
	}
	out := map[string]string{}
	return out, inGroups(ids, func(group []string) error {
		return t.Rows(`SELECT id, name FROM accounts WHERE id IN (`+In(len(group))+`)`, Args(group), func(scan func(...any) error) error {
			var id, name string
			err := scan(&id, &name)
			out[id] = name
			return err
		})
	})
}

// SubmissionChunk returns records in the order they arrived, starting after the time and ID of the
// last one of the chunk before. It stops at limit records or, so that a few very large ones do not
// fill the memory, once their answers take more than maxBytes.
func (t *Tx) SubmissionChunk(q SubmissionQuery, afterAt int64, afterID string, limit, maxBytes int) ([]SubmissionRow, error) {
	w, err := q.where(t.kind)
	if err != nil {
		return nil, err
	}
	var out []SubmissionRow
	full := errors.New("full")
	size := 0
	err = t.Rows(`SELECT `+submissionCols+` FROM submissions s WHERE `+w.sql+` AND (s.received_at, s.id) > (?, ?)
		ORDER BY s.received_at, s.id LIMIT ?`, append(w.args, afterAt, afterID, limit), func(scan func(...any) error) error {
		s, err := scanSubmission(scan)
		if err != nil {
			return err
		}
		out = append(out, s.named(q.Scopes))
		if size += len(s.Data); size > maxBytes {
			return full
		}
		return nil
	})
	if errors.Is(err, full) {
		err = nil
	}
	return out, err
}

// RecordsSince returns how many records arrived at a time or after it, in every project. See also SessionsSince.
func (t *Tx) RecordsSince(at int64) (n int, err error) {
	return n, t.Row(`SELECT COUNT(*) FROM submissions WHERE received_at >= ? AND deleted_at IS NULL`, []any{at}, &n)
}
