// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/numeral"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// RecordFilter is a condition on records: either a group (all or any) or one comparison.
type RecordFilter struct {
	All []RecordFilter `json:"all,omitempty"`
	Any []RecordFilter `json:"any,omitempty"`
	// Field is the path of a question, such as "visit/age", or a property of the record itself:
	// @review, @account, @device, @link, @source, @version, @title, @received, @completed, @updated
	// (milliseconds), @files, @files_missing, @conflict and @flags (only filled or empty).
	Field string `json:"field,omitempty"`
	// Op is eq, ne, contains, lt, lte, gt, gte, in, filled or empty. For a question that can have
	// several answers, eq means "one of them is".
	Op    string `json:"op,omitempty"`
	Value string `json:"value,omitempty"`
	// Values is for in.
	Values []string `json:"values,omitempty"`
}

// RecordSelection says which records are meant. Everything left out means the records that lists
// normally show.
type RecordSelection struct {
	Where *RecordFilter `json:"where,omitempty"`
	// Search looks in the names of records and collectors, and finds a record by its ID.
	Search string `json:"search,omitempty"`
	// Quarantined and Deleted are "" (left out), "with" or "only".
	Quarantined string `json:"quarantined,omitempty"`
	Deleted     string `json:"deleted,omitempty"`
}

// BadQuery says what is wrong with a selection.
type BadQuery struct{ Part, Why string }

func (b BadQuery) Error() string { return "query " + b.Part + ": " + b.Why }

const (
	filterDepth  = 5
	filterParts  = 50
	filterValues = 500
	valueMax     = 1000
	searchMax    = 200
	// PageMax is the longest page of a list.
	PageMax = 200
	// countMax is how far records are counted exactly.
	countMax = 10_000
	cellMax  = 500
)

// recordProperties maps the @ names of a filter to columns, and says how they compare.
var recordProperties = map[string]struct {
	column string
	kind   string // text, time, yes
}{
	"@review": {"review", "text"}, "@account": {"account", "text"}, "@device": {"device", "text"}, "@link": {"link", "text"},
	"@source": {"source", "text"}, "@version": {"version", "text"}, "@title": {"title", "text"},
	"@received": {"received", "time"}, "@completed": {"completed", "time"}, "@updated": {"updated", "time"},
	"@files": {"files", "yes"}, "@files_missing": {"missing", "yes"}, "@conflict": {"conflict", "yes"}, "@flags": {"flags", "yes"},
}

// Query checks a selection against the form and prepares it for the database. The permission scopes
// belong to the query from here on: every one of them must allow a record.
func (sh *Shape) Query(form string, sel RecordSelection, scopes ...authz.Scope) (store.SubmissionQuery, error) {
	q := store.SubmissionQuery{Form: form, Scopes: scopes, Search: strings.TrimSpace(sel.Search)}
	if utf8.RuneCountInString(q.Search) > searchMax || !clean(q.Search) {
		return q, BadQuery{"search", "length"}
	}
	var ok bool
	if q.Quarantined, ok = include(sel.Quarantined); !ok {
		return q, BadQuery{"quarantined", "choice"}
	}
	if q.Deleted, ok = include(sel.Deleted); !ok {
		return q, BadQuery{"deleted", "choice"}
	}
	if sel.Where != nil {
		parts := 0
		c, err := sh.cond(*sel.Where, 1, &parts)
		if err != nil {
			return q, err
		}
		q.Where = c
	}
	return q, nil
}

func include(s string) (store.Include, bool) {
	switch s {
	case "":
		return store.Without, true
	case "with":
		return store.With, true
	case "only":
		return store.Only, true
	}
	return store.Without, false
}

// clean reports whether text can be given to both databases.
func clean(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

func (sh *Shape) cond(f RecordFilter, depth int, parts *int) (store.Cond, error) {
	if *parts++; *parts > filterParts || depth > filterDepth {
		return store.Cond{}, BadQuery{"where", "too_long"}
	}
	if f.Field == "" {
		return sh.group(f, depth, parts)
	}
	if f.All != nil || f.Any != nil {
		return store.Cond{}, BadQuery{"where", "group_and_field"}
	}
	c := store.Cond{Op: f.Op}
	switch f.Op {
	case store.OpFilled, store.OpEmpty:
	case store.OpIn:
		c.Values = f.Values
		if len(f.Values) == 0 || len(f.Values) > filterValues {
			return c, BadQuery{f.Field, "values"}
		}
	case store.OpEq, store.OpNe, store.OpContains, store.OpLt, store.OpLte, store.OpGt, store.OpGte:
		c.Values = []string{f.Value}
	default:
		return c, BadQuery{f.Field, "op"}
	}
	for _, v := range c.Values {
		if v == "" || utf8.RuneCountInString(v) > valueMax || !clean(v) {
			return c, BadQuery{f.Field, "value"}
		}
	}
	if strings.HasPrefix(f.Field, "@") {
		return propertyCond(f.Field, c)
	}
	return sh.fieldCond(f.Field, c)
}

func (sh *Shape) group(f RecordFilter, depth int, parts *int) (store.Cond, error) {
	c := store.Cond{Op: store.OpAll}
	subs := f.All
	if f.Any != nil {
		c.Op, subs = store.OpAny, f.Any
	}
	if f.All != nil && f.Any != nil || f.Op != "" || f.Value != "" || f.Values != nil {
		return c, BadQuery{"where", "shape"}
	}
	for _, s := range subs {
		sub, err := sh.cond(s, depth+1, parts)
		if err != nil {
			return c, err
		}
		c.Subs = append(c.Subs, sub)
	}
	return c, nil
}

func ordering(op string) bool {
	return op == store.OpLt || op == store.OpLte || op == store.OpGt || op == store.OpGte
}

func propertyCond(name string, c store.Cond) (store.Cond, error) {
	p, ok := recordProperties[name]
	if !ok {
		return c, BadQuery{name, "unknown_field"}
	}
	c.Column = p.column
	if name == "@title" {
		c.Values = composed(c.Values)
	}
	exists := c.Op == store.OpFilled || c.Op == store.OpEmpty
	switch p.kind {
	case "yes":
		ok = exists
	case "time":
		ok = ordering(c.Op)
		if ok {
			if _, err := strconv.ParseInt(c.Values[0], 10, 64); err != nil {
				return c, BadQuery{name, "value"}
			}
		}
	default:
		ok = !ordering(c.Op)
	}
	if !ok {
		return c, BadQuery{name, "op"}
	}
	return c, nil
}

var (
	dateText = regexp.MustCompile(`^[0-9]{4}(-[0-9]{2}(-[0-9]{2}(T[0-9:.]+)?)?)?$`)
	timeText = regexp.MustCompile(`^[0-9]{2}(:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?)?$`)
)

func (sh *Shape) fieldCond(path string, c store.Cond) (store.Cond, error) {
	f, ok := sh.Field(path)
	if !ok || f.Kind == xform.KindGroup {
		return c, BadQuery{path, "unknown_field"}
	}
	c.Field = sh.locate(f)
	if !slices.Contains([]string{"select", "select1", "rank", "barcode", "binary"}, f.Type) {
		c.Values = composed(c.Values)
	}
	if c.Op == store.OpFilled || c.Op == store.OpEmpty {
		return c, nil
	}
	switch {
	case f.Kind == xform.KindRepeat || strings.HasPrefix(f.Type, "geo"):
		return c, BadQuery{path, "op"}
	case c.Field.Kind == store.FieldNumber && c.Op != store.OpContains:
		if !each(c.Values, isNumber) {
			return c, BadQuery{path, "value"}
		}
	case c.Field.Kind == store.FieldList && ordering(c.Op):
		return c, BadQuery{path, "op"}
	case !ordering(c.Op):
		// Calculated answers are text to XForms, but people mostly calculate numbers.
		c.Amounts = f.Calculated && c.Op != store.OpContains
	case f.Type == "date" || f.Type == "dateTime":
		if !each(c.Values, dateText.MatchString) {
			return c, BadQuery{path, "value"}
		}
	case f.Type == "time":
		if !each(c.Values, timeText.MatchString) {
			return c, BadQuery{path, "value"}
		}
	case each(c.Values, isNumber):
		c.Numbers = true
	case !each(c.Values, dateText.MatchString):
		return c, BadQuery{path, "value"}
	}
	return c, nil
}

// composed puts typed text into the form that answers are stored in.
func composed(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = spelling.Kept(v)
	}
	return out
}

func isNumber(text string) bool {
	_, ok := numeral.Parse(text)
	return ok
}

func each(values []string, is func(string) bool) bool {
	return !slices.ContainsFunc(values, func(v string) bool { return !is(v) })
}

// RecordQuery asks for one page of a list.
type RecordQuery struct {
	RecordSelection
	// Sort is a question outside repeats, or @received, @completed, @updated, @title, @review or
	// @collector. Records without an answer come last.
	Sort string
	Desc bool
	// Cursor continues after an earlier page.
	Cursor string
	Limit  int
	// Fields are the questions whose answers are wanted.
	Fields []string
	// Count also counts all records that fit.
	Count bool
}

// Page is part of a list.
type Page struct {
	Rows []Row
	// Cursor gets the next page; empty at the end.
	Cursor string
	// Total is exact unless More is set; then there are more than Total.
	Total int
	More  bool
}

// Row is one record in a list.
type Row struct {
	store.SubmissionRow
	// Values holds the answers asked for, by path; shortened for display.
	Values map[string]json.RawMessage
}

type cursor struct {
	Sort  string  `json:"s"`
	Desc  bool    `json:"d,omitempty"`
	ID    string  `json:"i"`
	Value *string `json:"v"`
}

// List returns one page of a form's records.
func (s Service) List(ctx context.Context, sc authz.Scope, form string, rq RecordQuery) (Page, error) {
	page := Page{Rows: []Row{}}
	if sc.Cap() != authz.SubmissionRead {
		return page, authz.ErrDenied
	}
	if rq.Limit < 1 || rq.Limit > PageMax {
		rq.Limit = 50
	}
	if rq.Sort == "" {
		rq.Sort = "@received"
	}
	if rq.Sort == "@collector" && !authz.SeesNames(sc.Who(), sc.Project()) {
		return page, BadQuery{"sort", "unknown_field"} // the order would tell what they are called
	}
	after, err := openCursor(rq)
	if err != nil {
		return page, err
	}
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		sh, err := s.Shape(t, form)
		if err != nil {
			return err
		}
		q, err := sh.Query(form, rq.RecordSelection, sc)
		if err != nil {
			return err
		}
		by, err := sh.sort(rq.Sort, rq.Desc)
		if err != nil {
			return err
		}
		if len(rq.Fields) > len(sh.Fields) {
			return BadQuery{"fields", "too_many"}
		}
		for _, f := range rq.Fields {
			if _, ok := sh.Field(f); !ok {
				return BadQuery{f, "unknown_field"}
			}
		}
		rows, last, err := t.SubmissionPage(q, by, after, rq.Limit)
		if after != nil && errors.Is(err, store.ErrQuery) {
			return BadQuery{"cursor", "invalid"}
		}
		if err != nil {
			return err
		}
		for _, r := range rows {
			v, err := sh.pick(r, rq.Fields)
			if err != nil {
				return err
			}
			r.Data = nil
			page.Rows = append(page.Rows, Row{r, v})
		}
		if len(rows) == rq.Limit {
			page.Cursor = closeCursor(cursor{rq.Sort, rq.Desc, last.ID, last.Value})
		}
		if !rq.Count {
			return nil
		}
		page.Total, err = t.SubmissionCount(q, countMax+1)
		if page.Total > countMax {
			page.Total, page.More = countMax, true
		}
		return err
	})
	return page, err
}

func (sh *Shape) sort(by string, desc bool) (store.SubmissionSort, error) {
	out := store.SubmissionSort{Desc: desc}
	if strings.HasPrefix(by, "@") {
		if !slices.Contains([]string{"@received", "@completed", "@updated", "@title", "@review", "@collector"}, by) {
			return out, BadQuery{"sort", "unknown_field"}
		}
		out.Column = by[1:]
		return out, nil
	}
	f, ok := sh.Field(by)
	if !ok || f.Kind != xform.KindValue || strings.HasPrefix(f.Type, "geo") {
		return out, BadQuery{"sort", "unknown_field"}
	}
	if out.Field = sh.locate(f); len(out.Field.Repeats) > 0 {
		return out, BadQuery{"sort", "in_repeat"}
	}
	return out, nil
}

func closeCursor(c cursor) string {
	b, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func openCursor(rq RecordQuery) (*store.SubmissionMark, error) {
	if rq.Cursor == "" {
		return nil, nil
	}
	var c cursor
	b, err := base64.RawURLEncoding.DecodeString(rq.Cursor)
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil || c.Sort != rq.Sort || c.Desc != rq.Desc || !clean(c.ID) || c.Value != nil && !clean(*c.Value) {
		return nil, BadQuery{"cursor", "invalid"}
	}
	return &store.SubmissionMark{ID: c.ID, Value: c.Value}, nil
}

// pick takes the wanted answers out of a record. A repeat gives its number of instances, a line or
// area its number of points, and long text its beginning: enough for a table.
func (sh *Shape) pick(r store.SubmissionRow, fields []string) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if len(fields) == 0 || r.Data == nil {
		return out, nil
	}
	m, err := sh.Answers(r.Version, r.Data)
	if err != nil {
		return nil, err
	}
	for _, path := range fields {
		f, _ := sh.Field(path)
		repeats, rest := sh.Repeats(path)
		if len(repeats) > 0 {
			continue
		}
		v := Walk(m, rest)
		switch x := v.(type) {
		case nil:
			continue
		case string:
			v = shorten(x, cellMax)
		case []any:
			if f.Kind == xform.KindRepeat || strings.HasPrefix(f.Type, "geo") {
				v = len(x)
			}
		case map[string]any:
			if f.Kind == xform.KindRepeat {
				v = 1
			}
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[path] = b
	}
	return out, nil
}

// Decode reads stored answers, keeping numbers as they are written.
func Decode(data json.RawMessage) (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil {
		return nil, fmt.Errorf("stored answers: %w", err)
	}
	return m, nil
}

// Walk follows a path through groups. It returns nil when there is nothing.
func Walk(m map[string]any, path string) any {
	for {
		head, rest, more := strings.Cut(path, "/")
		v := m[head]
		if !more {
			return v
		}
		below, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		m, path = below, rest
	}
}

// Instances returns the instances of a repeat found by Walk.
func Instances(v any) []map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return []map[string]any{x}
	case []any:
		out := make([]map[string]any, 0, len(x))
		for _, i := range x {
			if m, ok := i.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

const (
	chunkRows  = 500
	chunkBytes = 8 << 20
)

// Each calls fn for every record of a query, in the order they arrived. It reads in small parts,
// each in a transaction of its own, so that a slow reader never holds up the database; records that
// arrive after the start are left out. Whoever loses the right to them in the middle gets no more parts.
func (s Service) Each(ctx context.Context, q store.SubmissionQuery, fn func([]store.SubmissionRow) error) error {
	q.Until = s.Site.Clock.Ms()
	at, last := int64(-1), ""
	for {
		var rows []store.SubmissionRow
		err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
			if err := t.Check(); err != nil {
				return err
			}
			rows, err = t.SubmissionChunk(q, at, last, chunkRows, chunkBytes)
			return err
		})
		if err != nil || len(rows) == 0 {
			return err
		}
		if err := fn(rows); err != nil {
			return err
		}
		at, last = rows[len(rows)-1].ReceivedAt, rows[len(rows)-1].ID
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}
