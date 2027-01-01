// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package export writes the records of a form to files for other programs. Everything is written
// while it is read, so the size of a form does not matter to the memory needed.
package export

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Options say what to export and how.
type Options struct {
	// Format is csv, xlsx, json, ndjson, geojson, kml, spss, stata or media.
	Format string `json:"format"`
	// Records selects the records, as in a list.
	Records data.RecordSelection `json:"records"`
	// Fields are questions, groups or repeats; empty means everything.
	Fields []string `json:"fields,omitempty"`
	// Headers and Values are "names" (as in the form) or "labels" (as people see them, in Language).
	Headers  string `json:"headers,omitempty"`
	Values   string `json:"values,omitempty"`
	Language string `json:"language,omitempty"`
	// Groups puts the names of groups in front: visit/age instead of age.
	Groups bool `json:"groups,omitempty"`
	// Split adds a column with 0 or 1 for every choice of a select-multiple question.
	Split bool `json:"split,omitempty"`
	// System adds columns about the record itself: collector, times, review state and so on.
	System bool `json:"system,omitempty"`
	// BOM starts CSV files with the mark that Excel needs to read them as UTF-8.
	BOM bool `json:"bom,omitempty"`
	// RawFormulas leaves out the guard that keeps spreadsheets from running text as a formula.
	RawFormulas bool `json:"raw_formulas,omitempty"`
	// TimeZone is for the server's own times, for example Asia/Dhaka; empty means UTC. Dates and
	// times given as answers always stay as they were recorded.
	TimeZone string `json:"time_zone,omitempty"`
}

// BadOption says which option is wrong.
type BadOption struct{ Option, Why string }

func (b BadOption) Error() string { return "option " + b.Option + ": " + b.Why }

// Service makes exports.
type Service struct{ Data data.Service }

// Job is an export that is ready to be written.
type Job struct {
	// Name is a name for the file, and Type its media type.
	Name string
	Type string

	s     Service
	o     Options
	form  store.Form
	shape *data.Shape
	query store.SubmissionQuery
	zone  *time.Location
	who   authz.Principal
	// tables are the main table and one per repeat, parents first.
	tables []*table
}

var formats = map[string]struct{ ending, mediaType string }{
	"csv":     {".csv", "text/csv; charset=utf-8"},
	"xlsx":    {".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	"json":    {".json", "application/json"},
	"ndjson":  {".ndjson", "application/x-ndjson"},
	"geojson": {".geojson", "application/geo+json"},
	"kml":     {".kml", "application/vnd.google-earth.kml+xml"},
	"spss":    {"-spss.zip", "application/zip"},
	"stata":   {"-stata.zip", "application/zip"},
	"media":   {"-media.zip", "application/zip"},
}

// Types returns the media types that exports can have.
func Types() []string {
	var out []string
	for _, f := range formats {
		out = append(out, f.mediaType)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Prepare checks the options against the form. The person needs the right to export and the right
// to read, and gets only the rows that both allow.
func (s Service) Prepare(ctx context.Context, sc authz.Scope, form string, o Options) (*Job, error) {
	if sc.Cap() != authz.SubmissionExport {
		return nil, authz.ErrDenied
	}
	reader, err := authz.Decide(sc.Who(), authz.SubmissionRead, sc.Project())
	if err != nil {
		return nil, err
	}
	j := &Job{s: s, o: o, who: sc.Who()}
	f, ok := formats[o.Format]
	if !ok {
		return nil, BadOption{"format", "choice"}
	}
	if err := j.check(); err != nil {
		return nil, err
	}
	if o.Format == "spss" || o.Format == "stata" {
		// Their names may only have plain letters; the wording goes into labels.
		j.o.Headers = "names"
	}
	err = s.Data.Site.DB.Read(ctx, func(t *store.Tx) error {
		if j.form, err = t.SubmissionForm(form); err != nil {
			return err
		}
		if j.form.Project != sc.Project() {
			return store.ErrNotFound
		}
		if j.shape, err = s.Data.Shape(t, form); err != nil {
			return err
		}
		j.query, err = j.shape.Query(form, o.Records, sc, reader)
		return err
	})
	if err != nil {
		return nil, err
	}
	if o.Language != "" && !slices.Contains(j.shape.Languages, o.Language) {
		return nil, BadOption{"language", "choice"}
	}
	if len(o.Fields) > len(j.shape.Fields) {
		return nil, BadOption{"fields", "too_many"}
	}
	for _, path := range o.Fields {
		if _, ok := j.shape.Field(path); !ok {
			return nil, BadOption{"fields", "unknown_field"}
		}
	}
	base := plainName(j.form.XMLFormID, "records")
	j.tables = j.makeTables(base)
	j.Name, j.Type = base+"-"+s.Data.Site.Clock().In(j.zone).Format(time.DateOnly)+f.ending, f.mediaType
	if o.Format == "csv" && len(j.tables) > 1 {
		j.Name, j.Type = strings.TrimSuffix(j.Name, ".csv")+"-csv.zip", "application/zip"
	}
	if o.Format == "xlsx" {
		for _, t := range j.tables {
			if len(t.columns) > xlsxColumns {
				return nil, BadOption{"fields", "too_many"}
			}
		}
	}
	if (o.Format == "geojson" || o.Format == "kml") && !slices.ContainsFunc(j.tables, func(t *table) bool { return len(t.places) > 0 }) {
		return nil, BadOption{"fields", "no_places"}
	}
	return j, nil
}

func (j *Job) check() error {
	for name, v := range map[string]*string{"headers": &j.o.Headers, "values": &j.o.Values} {
		if *v == "" {
			*v = "names"
		}
		if *v != "names" && *v != "labels" {
			return BadOption{name, "choice"}
		}
	}
	var err error
	if j.zone, err = time.LoadLocation(j.o.TimeZone); err != nil || j.o.TimeZone == "Local" {
		return BadOption{"time_zone", "choice"}
	}
	return nil
}

// Log notes the export in the audit log. Call it before Write: an export that breaks off half-way
// has shown data too.
func (j *Job) Log(ctx context.Context, ip string) error {
	return j.s.Data.Site.DB.Write(ctx, func(t *store.Tx) error {
		return audit.Append(t, j.s.Data.Site.Clock.Ms(), j.who, audit.Event{Action: "submission.exported", ObjectKind: "form", ObjectID: j.form.ID, Project: j.form.Project, IP: ip,
			// Conditions can hold answers, so only that there were any is noted.
			Details: map[string]any{"format": j.o.Format, "filtered": j.o.Records.Where != nil || j.o.Records.Search != "", "fields": len(j.o.Fields),
				"deleted": j.o.Records.Deleted, "quarantined": j.o.Records.Quarantined}})
	})
}

// sink writes rows in one format.
type sink interface {
	row(t *table, r *row, cells []cell) error
	// close writes what comes after the last row.
	close() error
}

// Write writes the file.
func (j *Job) Write(ctx context.Context, w io.Writer) error {
	switch j.o.Format {
	case "json", "ndjson":
		return j.writeJSON(ctx, w)
	case "media":
		return j.writeMedia(ctx, w)
	}
	var out sink
	switch j.o.Format {
	case "csv":
		out = newCSV(j, w)
	case "xlsx":
		out = newXLSX(j, w)
	case "geojson":
		out = &geoJSON{w: w}
	case "kml":
		out = &kml{w: w, name: j.form.Name}
	case "spss":
		out = newStatistics(j, w, spssSyntax)
	case "stata":
		out = newStatistics(j, w, stataSyntax)
	default:
		return fmt.Errorf("no writer for %q", j.o.Format)
	}
	if c, ok := out.(io.Closer); ok {
		// Removes temporary files, also when something went wrong.
		defer func() { _ = c.Close() }()
	}
	if err := j.rows(ctx, out); err != nil {
		return err
	}
	return out.close()
}

// rows gives every row of every table to a sink.
func (j *Job) rows(ctx context.Context, out sink) error {
	buffers := make([][]cell, len(j.tables))
	var write func(t *table, r *row) error
	write = func(t *table, r *row) error {
		cells := buffers[t.index][:0]
		for _, c := range t.columns {
			cells = append(cells, c.value(r))
		}
		buffers[t.index] = cells
		if err := out.row(t, r, cells); err != nil {
			return err
		}
		for _, below := range t.below {
			for i, m := range data.Instances(data.Walk(r.answers, below.within)) {
				next := &row{record: r.record, answers: m, parent: r.key, position: i + 1}
				next.key = fmt.Sprintf("%s/%s[%d]", r.key, below.within, i+1)
				if err := write(below, next); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return j.s.Data.Each(ctx, j.query, func(rows []store.SubmissionRow) error {
		for i := range rows {
			r := &row{record: &rows[i], key: rows[i].ID, position: 1}
			if rows[i].Data != nil {
				var err error
				if r.answers, err = j.shape.Answers(rows[i].Version, rows[i].Data); err != nil {
					return err
				}
			}
			if err := write(j.tables[0], r); err != nil {
				return err
			}
		}
		return nil
	})
}

// wanted reports whether a field is part of the export.
func (j *Job) wanted(f xform.Field) bool {
	if len(j.o.Fields) == 0 {
		// The IDs and the name in meta are in the system columns.
		return !strings.HasPrefix(f.Path, "meta/")
	}
	return slices.ContainsFunc(j.o.Fields, func(p string) bool { return f.Path == p || strings.HasPrefix(f.Path, p+"/") })
}

// plainName keeps the characters of a name that every system accepts in file names.
func plainName(s, otherwise string) string {
	s = strings.Trim(strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '-'
	}, s), "-")
	if len(s) > 60 {
		s = s[:60]
	}
	if s == "" {
		return otherwise
	}
	return s
}
