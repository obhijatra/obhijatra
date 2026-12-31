// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// ImportOptions say how to read a file of rows.
type ImportOptions struct {
	// Format is "csv" (also for semicolons and tabs) or "geojson".
	Format string
	// DryRun reports what would happen and changes nothing.
	DryRun bool
	// SkipRefused imports the rest when some rows cannot be used. Otherwise nothing is imported.
	SkipRefused bool
	// Key is the property, or "label", that tells which row of the list a row of the file is.
	// Without it, the column __id tells; rows without an ID are new.
	Key string
	// Columns says what columns hold whose header does not: a property, "label", "__id",
	// "__version", or "" to pass over the column.
	Columns map[int]string
}

// ImportColumn is a column of the file and what it was used for; Use is empty when it was not.
type ImportColumn struct {
	Index int
	Name  string
	Use   string
}

// ImportProblem is a row that was refused. It never repeats what is in the file.
type ImportProblem struct {
	Line   int
	Code   string
	Column string
}

// ImportResult is what happened, or in a dry run what would happen.
type ImportResult struct {
	Applied                                    bool
	Rows, Created, Updated, Unchanged, Refused int
	Columns                                    []ImportColumn
	Problems                                   []ImportProblem // the first MaxProblems
	// Preview shows the first MaxPreview rows that would be made or changed. Only a dry run has it.
	Preview []ImportRow
}

// ImportRow is a row of the file that makes a row of the list or changes one.
type ImportRow struct {
	Line    int
	New     bool
	Label   string
	Changes []ImportChange
}

// ImportChange is a value before and after an import; long values are cut.
type ImportChange struct {
	Property, Before, After string
}

// MaxPreview is how many rows a dry run shows.
const MaxPreview = 100

// previewLetters is how much of a value a preview shows.
const previewLetters = 200

// ErrStopped means that an import ended when some of its rows were saved already: the person lost the
// right to it in the middle, or the database gave no turn. The audit log says how many rows there are.
var ErrStopped = errors.New("import_stopped")

// MaxProblems is how many refused rows a result describes.
const MaxProblems = 200

// Rows of a file are written in portions, each in its own transaction, so that records from
// devices do not have to wait until a long import is over.
const (
	portionRows  = 1000
	portionBytes = 4 << 20
)

// Import creates and updates rows from a file. The whole file is checked before the first row is
// written. Updates change only the columns that the file has, and win over earlier changes; with a
// __version column, rows that changed since the file was made are refused.
func (s Service) Import(ctx context.Context, may authz.Scope, list string, file io.Reader, o ImportOptions, ip string) (ImportResult, error) {
	if err := everyRow(may); err != nil {
		return ImportResult{}, err
	}
	o.Key = composed(o.Key)
	im := importer{s: s, may: may, o: o, ip: ip, first: map[string]*match{}}
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		im.l, err = s.List(t, may, list)
		return err
	})
	if err != nil {
		return ImportResult{}, err
	}
	if o.Format != "csv" && o.Format != "geojson" {
		return ImportResult{}, Refused{"format", "choice"}
	}
	if o.Key != "" && o.Key != useLabel && !slices.Contains(im.l.Properties, o.Key) {
		return ImportResult{}, Refused{"key", "property_unknown"}
	}
	im.file, err = s.spool(func(w io.Writer) error {
		_, err := io.Copy(w, file)
		return err
	})
	if err != nil {
		return ImportResult{}, err
	}
	defer im.file.Close()
	if o.Key != "" {
		if err := im.findKeys(ctx); err != nil {
			return ImportResult{}, err
		}
	}
	if err := im.run(ctx, false); err != nil {
		return im.out, err
	}
	if o.DryRun || im.stopped || im.out.Refused > 0 && !o.SkipRefused || im.out.Created+im.out.Updated == 0 {
		return im.out, nil
	}
	im.planned = im.out
	// The file is here in full, so a connection that breaks off now must not leave half of it.
	ctx = context.WithoutCancel(ctx)
	err = im.run(ctx, true)
	if err != nil && im.logged {
		return im.out, im.stoppedAfter(ctx, err)
	}
	return im.out, err
}

// stoppedAfter notes what an import that could not go on has done, and returns what to tell the person.
func (im *importer) stoppedAfter(ctx context.Context, why error) error {
	// Unchecked: the person may be the one who may not go on, and the log has the number of rows that
	// were meant to come.
	err := im.s.Site.DB.Write(store.Unchecked(ctx), func(t *store.Tx) error {
		return im.s.log(t, im.may.Who(), im.l, "list.import_stopped", im.ip, map[string]any{"created": im.out.Created, "updated": im.out.Updated})
	})
	return fmt.Errorf("%w: %v", ErrStopped, errors.Join(why, err)) //nolint:errorlint // the reason must not be taken for the answer
}

type importer struct {
	s    Service
	may  authz.Scope
	l    store.List
	o    ImportOptions
	ip   string
	file *spooled
	// first holds the keys or IDs in the file: where each comes first, and its rows in the list. The keys
	// are those of the list as it was after the change number seen.
	first   map[string]*match
	seen    int64
	stopped bool // the file could not be read to its end
	planned ImportResult
	logged  bool
	show    bool // collect the preview
	out     ImportResult
}

type match struct {
	line int
	rows []string // of the list that have this key
	more bool     // there are, or were, others that are not among rows
}

func (im *importer) open() (table, error) {
	if im.o.Format == "geojson" {
		return newGeoJSON(im.file.start(), im.l)
	}
	t, err := newCSV(im.file.start(), im.l, im.o.Columns)
	if err != nil {
		return nil, err
	}
	if im.o.Key != "" {
		for i := range t.columns {
			if t.columns[i].Use == useID {
				t.columns[i].Use = ""
			}
		}
	}
	im.out.Columns = t.columns
	if im.o.Key != "" && !slices.ContainsFunc(t.columns, func(c ImportColumn) bool { return c.Use == im.o.Key }) {
		return nil, Refused{"key", "key_column_missing"}
	}
	return t, nil
}

func (im *importer) key(r record) string {
	switch im.o.Key {
	case "":
		return cleanID(r.id)
	case useLabel:
		return r.label
	}
	return r.values[im.o.Key]
}

// findKeys looks up which rows have the keys of the file. It reads the list once and remembers only
// keys that are in the file, so the memory it takes does not grow with the list.
func (im *importer) findKeys(ctx context.Context) error {
	t, err := im.open()
	if err != nil {
		return err
	}
	for n := 0; ; n++ {
		r, err := t.next()
		if err != nil {
			var b broken
			if errors.Is(err, io.EOF) || errors.As(err, &b) {
				break // run reports what is broken
			}
			return err
		}
		if n >= MaxImport {
			return Refused{"file", "too_many_rows"}
		}
		if k := im.key(r); k != "" && im.first[k] == nil {
			im.first[k] = &match{line: r.line}
		}
	}
	return im.s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		if im.seen, err = t.ChangeHead(); err != nil {
			return err
		}
		return t.EachEntityValue(im.l.ID, im.o.Key, func(row, value string) error {
			if m := im.first[composed(value)]; m != nil {
				if m.more = len(m.rows) == 2; !m.more { // that is enough to know that it is not clear which is meant
					m.rows = append(m.rows, row)
				}
			}
			return nil
		})
	})
}

// refreshKeys takes in what phones and other people have done to the list since the keys were last read,
// so that a row which got a key meanwhile is changed and not made a second time.
func (im *importer) refreshKeys(t *store.Tx) error {
	now, err := t.ValuesSince(im.l.ID, im.o.Key, im.seen)
	if err != nil || len(now) == 0 {
		return err
	}
	for key, m := range im.first {
		m.rows = slices.DeleteFunc(m.rows, func(row string) bool {
			value, changed := now[row]
			return changed && composed(value) != key
		})
	}
	for row, value := range now {
		if m := im.first[composed(value)]; m != nil && !slices.Contains(m.rows, row) {
			m.rows = append(m.rows, row)
		}
	}
	return nil
}

// run goes through the file once, and writes when write is set.
func (im *importer) run(ctx context.Context, write bool) error {
	im.out = ImportResult{Problems: []ImportProblem{}, Preview: []ImportRow{}}
	im.show = im.o.DryRun
	t, err := im.open()
	if err != nil {
		return err
	}
	var portion []record
	size := 0
	flush := func() error {
		if len(portion) == 0 {
			return nil
		}
		err := im.portion(ctx, portion, write)
		portion, size = portion[:0], 0
		return err
	}
	for {
		r, err := t.next()
		if errors.Is(err, io.EOF) {
			break
		}
		var b broken
		if errors.As(err, &b) {
			im.stopped = true
			im.out.refuse(b.line, b.code, "")
			break
		}
		if err != nil {
			return err
		}
		if im.out.Rows++; im.out.Rows > MaxImport {
			return Refused{"file", "too_many_rows"}
		}
		portion = append(portion, r)
		if size += rowSize(r.label, r.values); len(portion) == portionRows || size > portionBytes {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	if g, ok := t.(*geoTable); ok {
		im.out.Columns = []ImportColumn{}
		for i, name := range slices.Sorted(maps.Keys(g.names)) {
			im.out.Columns = append(im.out.Columns, ImportColumn{Index: i, Name: name})
		}
	}
	im.out.Applied = write
	return nil
}

func (o *ImportResult) refuse(line int, code, column string) {
	o.Refused++
	if len(o.Problems) < MaxProblems {
		o.Problems = append(o.Problems, ImportProblem{line, code, column})
	}
}

func (im *importer) portion(ctx context.Context, rows []record, write bool) error {
	before, seen := im.out, int64(0)
	if !write {
		return im.s.Site.DB.Read(ctx, func(t *store.Tx) error {
			_, _, err := im.plan(t, rows)
			return err
		})
	}
	err := im.s.Site.DB.Write(ctx, func(t *store.Tx) (err error) {
		im.out = before // the database may run this more than once
		im.out.Problems = slices.Clone(before.Problems)
		if err := t.LockLists(); err != nil {
			return err
		}
		if im.l, err = im.s.List(t, im.may, im.l.ID); err != nil {
			return err
		}
		if im.o.Key != "" {
			if err := im.refreshKeys(t); err != nil {
				return err
			}
		}
		writes, awaited, err := im.plan(t, rows)
		if err != nil {
			return err
		}
		if err := t.SaveEntities(im.l, writes); err != nil {
			return err
		}
		if seen, err = t.ChangeHead(); err != nil || len(writes) == 0 {
			return err
		}
		w := im.s.turns(t)
		for _, row := range awaited {
			if err := w.release(im.l, row); err != nil {
				return err
			}
		}
		if im.logged {
			return nil
		}
		return im.s.log(t, im.may.Who(), im.l, "list.imported", im.ip, map[string]any{
			"created": im.planned.Created, "updated": im.planned.Updated, "refused": im.planned.Refused})
	})
	if err != nil {
		im.out = before
		return err
	}
	im.seen = seen
	im.logged = im.logged || im.out.Created+im.out.Updated > 0
	return nil
}

// plan works out what becomes of some rows of the file, and counts them. awaited are new rows whose
// ID came from the file: a change to them may have arrived already.
func (im *importer) plan(t *store.Tx, rows []record) (writes []store.EntityWrite, awaited []string, err error) {
	var ids []string
	for _, r := range rows {
		k := im.key(r)
		if im.o.Key == "" {
			ids = append(ids, k)
		} else if m := im.first[k]; m != nil {
			ids = append(ids, m.rows...)
		}
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return id == "" })
	have, err := t.EntitiesByID(im.l.ID, ids)
	if err != nil {
		return nil, nil, err
	}
	floor, err := t.VersionFloor()
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		row, problem, column := im.find(r, have)
		if problem != "" {
			im.out.refuse(r.line, problem, column)
			continue
		}
		why := store.EntityVersion{Action: "update", Source: "import", Account: im.may.Who().Account}
		isNew := row.Version == 0
		if isNew {
			why.Action, row.CreatedBy = "create", im.may.Who().Account
		}
		var before map[string]string
		show := im.show && len(im.out.Preview) < MaxPreview
		if show {
			before = fields(row.Label, row.Data)
		}
		if r.label != "" && r.label != row.Label {
			row.Label = r.label
			why.Changed = append(why.Changed, labelField)
		}
		if im.o.Format == "geojson" && samePlace(row.Data[GeometryProperty], r.values[GeometryProperty]) {
			delete(r.values, GeometryProperty) // the file cannot hold the accuracy; do not lose it
		}
		changed, err := setValues(im.l, row.Data, r.values)
		if err != nil {
			return nil, nil, err
		}
		why.Changed = append(why.Changed, changed...)
		switch {
		case rowSize(row.Label, row.Data) > MaxRow:
			im.out.refuse(r.line, "row_too_large", "")
			continue
		case len(why.Changed) == 0:
			im.out.Unchanged++
			continue
		case isNew:
			im.out.Created++
		default:
			im.out.Updated++
		}
		if show {
			im.out.Preview = append(im.out.Preview, preview(r.line, isNew, row, before, why.Changed))
		}
		w := im.s.next(floor, row, why)
		writes = append(writes, w)
		if isNew && im.o.Key == "" && r.id != "" {
			awaited = append(awaited, w.Row.ID)
		}
	}
	return writes, awaited, nil
}

func preview(line int, isNew bool, row store.Entity, before map[string]string, changed []string) ImportRow {
	after := fields(row.Label, row.Data)
	out := ImportRow{Line: line, New: isNew, Label: row.Label, Changes: []ImportChange{}}
	for _, p := range changed {
		if p == labelField {
			out.Changes = append(out.Changes, ImportChange{useLabel, cut(before[p]), cut(after[p])})
			continue
		}
		out.Changes = append(out.Changes, ImportChange{p, cut(before[p]), cut(after[p])})
	}
	return out
}

func cut(s string) string {
	n := 0
	for i := range s {
		if n++; n > previewLetters {
			return s[:i] + "…"
		}
	}
	return s
}

// isStill reports whether a row that was found by its key has not lost it since.
func (im *importer) isStill(e store.Entity, key string) bool {
	value := e.Data[im.o.Key]
	if im.o.Key == useLabel {
		value = e.Label
	}
	return e.DeletedAt == 0 && composed(value) == key
}

// find returns the row of the list that a row of the file is about, or a new one with version 0.
func (im *importer) find(r record, have map[string]store.Entity) (row store.Entity, problem, column string) {
	if r.problem != "" {
		return row, r.problem, r.column
	}
	if utf8.RuneCountInString(r.label) > MaxLabel {
		return row, "label_too_long", useLabel
	}
	column = im.o.Key
	if column == "" {
		column = useID
	}
	k := im.key(r)
	if k == "" && im.o.Key != "" {
		return row, "key_missing", column
	}
	if k == "" && r.id != "" {
		return row, "id_invalid", column
	}
	if k != "" {
		m := im.first[k]
		if m == nil {
			m = &match{line: r.line, rows: []string{k}}
			im.first[k] = m
		}
		if m.line != r.line {
			return row, "twice_in_file", column
		}
		if m.more || len(m.rows) > 1 {
			return row, "key_ambiguous", column
		}
		if len(m.rows) == 1 && (im.o.Key == "" || im.isStill(have[m.rows[0]], k)) {
			row.ID = m.rows[0]
		}
	}
	if e, known := have[row.ID]; known {
		switch {
		case e.DeletedAt > 0:
			return row, "row_deleted", column
		case r.version != "" && r.version != strconv.FormatInt(e.Version, 10):
			return row, "row_changed", useVersion
		}
		return e, "", ""
	}
	if r.label == "" {
		return row, "label_missing", useLabel
	}
	if row.ID == "" {
		row.ID = id.New()
	}
	row.Data = map[string]string{}
	return row, "", ""
}
