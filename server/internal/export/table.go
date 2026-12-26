// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// table is what becomes a sheet or a file: one row per record, or per instance of a repeat.
type table struct {
	index int
	// name is unique and safe in file names.
	name string
	// path is the repeat; empty for the main table. within is the same, seen from the table above.
	path    string
	within  string
	below   []*table
	columns []*column
	// places are the columns that maps draw.
	places []place
}

type place struct {
	name   string
	kind   string // geopoint, geotrace, geoshape
	within string
}

type column struct {
	name  string // unique in its table
	label string // the question, for statistics programs
	field xform.Field
	// numeric means that every proper value is a number; date that it is a day.
	numeric, date bool
	// coded means that the values are codes of field.Choices.
	coded bool
	// place marks the parts of a geopoint, which maps leave out.
	place bool
	value func(*row) cell
}

// row is one row of a table before it is written.
type row struct {
	record *store.SubmissionRow
	// answers are those of the record or repeat instance; nil when the server cannot read them.
	answers  map[string]any
	key      string
	parent   string
	position int
}

type cellKind byte

const (
	blank cellKind = iota
	text
	number
	date
	dateTime
	timeOfDay
)

// cell is one value, always with its text exactly as recorded.
type cell struct {
	kind cellKind
	text string
}

func textCell(s string) cell {
	if s == "" {
		return cell{}
	}
	return cell{text, s}
}

var (
	isNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
	// isLoose covers the other ways to write a number: .5, 5., +5 and 1e-7.
	isLoose = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]{1,2})?$`)
	// isPlain leaves out numbers that would not look the same as a number: 007, 1.50, very long ones.
	isPlain = regexp.MustCompile(`^(0|-?[1-9][0-9]{0,14}|-?(0|[1-9][0-9]{0,7})\.[0-9]{0,6}[1-9])$`)
)

func (j *Job) makeTables(base string) []*table {
	names := &nameList{seen: map[string]bool{}}
	main := &table{name: names.take(base)}
	main.columns = append(main.columns, &column{name: "_record", label: "Record", value: func(r *row) cell { return textCell(r.key) }})
	tables := []*table{main}
	byPath := map[string]*table{"": main}
	for _, f := range j.shape.Fields {
		if !j.wanted(f) && !(f.Kind == xform.KindRepeat && j.wantedBelow(f.Path)) {
			continue
		}
		repeats, rest := j.shape.Repeats(f.Path)
		above := ""
		if len(repeats) > 0 {
			above = repeats[len(repeats)-1]
		}
		at := byPath[above]
		switch f.Kind {
		case xform.KindRepeat:
			t := &table{index: len(tables), path: f.Path, within: rest, name: names.take(base + "-" + plainName(strings.ReplaceAll(f.Path, "/", "-"), "repeat"))}
			t.columns = keyColumns()
			at.below = append(at.below, t)
			tables, byPath[f.Path] = append(tables, t), t
		case xform.KindValue:
			at.columns = append(at.columns, j.fieldColumns(f, rest)...)
			if strings.HasPrefix(f.Type, "geo") {
				at.places = append(at.places, place{f.Path, f.Type, rest})
			}
		}
	}
	if j.o.System {
		main.columns = append(main.columns, j.systemColumns()...)
	}
	for _, t := range tables {
		j.nameColumns(t)
	}
	return tables
}

// wantedBelow reports whether a question inside a repeat was chosen, though not the repeat.
func (j *Job) wantedBelow(repeat string) bool {
	for _, p := range j.o.Fields {
		if strings.HasPrefix(p, repeat+"/") {
			return true
		}
	}
	return false
}

func keyColumns() []*column {
	return []*column{
		{name: "_record", label: "Record", value: func(r *row) cell { return textCell(r.record.ID) }},
		{name: "_row", label: "Row", value: func(r *row) cell { return textCell(r.key) }},
		{name: "_parent", label: "Row it belongs to", value: func(r *row) cell { return textCell(r.parent) }},
		{name: "_position", label: "Position", numeric: true, value: func(r *row) cell { return cell{number, strconv.Itoa(r.position)} }},
	}
}

func (j *Job) systemColumns() []*column {
	at := func(ms int64) cell {
		if ms == 0 {
			return cell{}
		}
		return cell{dateTime, time.UnixMilli(ms).In(j.zone).Format("2006-01-02T15:04:05Z07:00")}
	}
	cols := []*column{
		{name: "_name", label: "Name of the record", value: func(r *row) cell { return textCell(r.record.Title) }},
		{name: "_instance", label: "Instance ID", value: func(r *row) cell { return textCell(r.record.CurrentInstance) }},
		{name: "_form_version", label: "Form version", value: func(r *row) cell { return textCell(j.shape.Versions[r.record.Version]) }},
		{name: "_revision", label: "Revision", numeric: true, value: func(r *row) cell { return cell{number, strconv.FormatInt(r.record.Rev, 10)} }},
		{name: "_collector", label: "Collector", value: func(r *row) cell { return textCell(r.record.Collector) }},
		{name: "_source", label: "Source", value: func(r *row) cell { return textCell(r.record.Source) }},
		{name: "_review", label: "Review state", value: func(r *row) cell { return textCell(r.record.Review) }},
		{name: "_completed_at", label: "Completed", value: func(r *row) cell { return at(r.record.CompletedAt) }},
		{name: "_received_at", label: "Received", value: func(r *row) cell { return at(r.record.ReceivedAt) }},
		{name: "_updated_at", label: "Updated", value: func(r *row) cell { return at(r.record.UpdatedAt) }},
		{name: "_files_missing", label: "Files that have not arrived", numeric: true, value: func(r *row) cell { return cell{number, strconv.FormatInt(r.record.FilesMissing, 10)} }},
	}
	if j.o.Records.Quarantined != "" {
		cols = append(cols, &column{name: "_quarantine", label: "Held back because", value: func(r *row) cell { return textCell(r.record.Quarantine) }})
	}
	if j.o.Records.Deleted != "" {
		cols = append(cols, &column{name: "_deleted_at", label: "Deleted", value: func(r *row) cell { return at(r.record.DeletedAt) }})
	}
	return cols
}

// fieldColumns returns the columns for the answers to one question.
func (j *Job) fieldColumns(f xform.Field, within string) []*column {
	name, label := j.names(f)
	get := func(r *row) any {
		if r.answers == nil {
			return nil
		}
		return data.Walk(r.answers, within)
	}
	col := &column{name: name, label: label, field: f}
	switch f.Type {
	case "int", "decimal":
		col.numeric = true
		col.value = func(r *row) cell { return numberCell(get(r)) }
	case "date":
		col.date = true
		col.value = func(r *row) cell { return shaped(get(r), date, isDay) }
	case "dateTime":
		col.value = func(r *row) cell { return shaped(get(r), dateTime, isMoment) }
	case "time":
		col.value = func(r *row) cell { return shaped(get(r), timeOfDay, isClock) }
	case "geopoint":
		return pointColumns(name, label, f, get)
	case "geotrace", "geoshape":
		col.value = func(r *row) cell { return textCell(points(get(r))) }
	case "select", "select1", "rank":
		return j.choiceColumns(col, get)
	default:
		col.numeric = f.Calculated
		col.value = func(r *row) cell {
			c := anyCell(get(r))
			if f.Calculated && isPlain.MatchString(c.text) {
				c.kind = number
			}
			return c
		}
	}
	return []*column{col}
}

func (j *Job) choiceColumns(col *column, get func(*row) any) []*column {
	f := col.field
	labels := map[string]string{}
	numeric := len(f.Choices) > 0 && f.Type == "select1" && f.ChoicesFrom == ""
	for _, c := range f.Choices {
		labels[c.Value] = j.label(c.Label, c.Value)
		numeric = numeric && isPlain.MatchString(c.Value) && !strings.Contains(c.Value, ".")
	}
	show, sep := func(v string) string { return v }, " "
	if j.o.Values == "labels" {
		show = func(v string) string {
			if l, ok := labels[v]; ok {
				return l
			}
			return v
		}
		sep = "; "
	}
	col.numeric, col.coded = numeric && j.o.Values == "names", f.Type == "select1" && j.o.Values == "names"
	col.value = func(r *row) cell {
		v := get(r)
		if l, ok := v.([]any); ok {
			parts := make([]string, len(l))
			for i, x := range l {
				parts[i] = show(anyCell(x).text)
			}
			return textCell(strings.Join(parts, sep))
		}
		c := anyCell(v)
		c.text = show(c.text)
		if col.numeric && isPlain.MatchString(c.text) {
			c.kind = number
		}
		return c
	}
	cols := []*column{col}
	if !j.o.Split || f.Type != "select" || f.ChoicesFrom != "" {
		return cols
	}
	for _, c := range f.Choices {
		cols = append(cols, &column{name: col.name + "/" + c.Value, label: col.label + ": " + labels[c.Value], field: f, numeric: true, value: func(r *row) cell {
			switch v := get(r).(type) {
			case nil:
				return cell{}
			case []any:
				for _, x := range v {
					if x == c.Value {
						return cell{number, "1"}
					}
				}
			case string:
				if v == c.Value {
					return cell{number, "1"}
				}
			}
			return cell{number, "0"}
		}})
		if j.o.Headers == "labels" {
			cols[len(cols)-1].name = col.name + "/" + labels[c.Value]
		}
	}
	return cols
}

func pointColumns(name, label string, f xform.Field, get func(*row) any) []*column {
	var out []*column
	for _, p := range []struct{ key, name string }{{"lat", "latitude"}, {"lon", "longitude"}, {"alt", "altitude"}, {"acc", "accuracy"}} {
		out = append(out, &column{name: name + "_" + p.name, label: label + " (" + p.name + ")", field: f, numeric: true, place: true, value: func(r *row) cell {
			m, ok := get(r).(map[string]any)
			if !ok {
				if p.key == "lat" {
					// Not a place after all: keep what is there.
					return anyCell(get(r))
				}
				return cell{}
			}
			return numberCell(m[p.key])
		}})
	}
	return out
}

// numberCell keeps the digits as they were typed. Only what other programs would not take for a
// number is written in the usual way.
func numberCell(v any) cell {
	c := anyCell(v)
	if isNumber.MatchString(c.text) {
		c.kind = number
		return c
	}
	if len(c.text) > 40 || !isLoose.MatchString(c.text) {
		return c
	}
	n, err := strconv.ParseFloat(c.text, 64)
	if s := strconv.FormatFloat(n, 'f', -1, 64); err == nil && len(s) <= 40 {
		return cell{number, s}
	}
	return c
}

func shaped(v any, kind cellKind, is func(string) bool) cell {
	c := anyCell(v)
	if c.kind == text && is(c.text) {
		c.kind = kind
	}
	return c
}

func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func isMoment(s string) bool {
	_, ok := serialTime(s)
	return ok
}

func isClock(s string) bool {
	_, ok := clockTime(s)
	return ok
}

// anyCell never loses anything: what is not a plain value is written as JSON.
func anyCell(v any) cell {
	switch x := v.(type) {
	case nil:
		return cell{}
	case string:
		return textCell(x)
	case json.Number:
		return cell{text, x.String()}
	}
	return cell{text, store.JSON(v)}
}

// points writes a line or an area as XForms does: "lat lon alt acc; lat lon alt acc".
func points(v any) string {
	l, ok := v.([]any)
	if !ok {
		return anyCell(v).text
	}
	parts := make([]string, len(l))
	for i, x := range l {
		m, ok := x.(map[string]any)
		if !ok {
			return anyCell(v).text
		}
		var p []string
		for _, k := range []string{"lat", "lon", "alt", "acc"} {
			n := anyCell(m[k]).text
			if n == "" {
				n = "0"
			}
			p = append(p, n)
		}
		parts[i] = strings.Join(p, " ")
	}
	return strings.Join(parts, "; ")
}

// names returns the header of a question, and its label for statistics programs.
func (j *Job) names(f xform.Field) (name, label string) {
	last := f.Path[strings.LastIndexByte(f.Path, '/')+1:]
	label = j.label(f.Label, last)
	if j.o.Headers == "labels" {
		name = label
	} else {
		name = last
	}
	if !j.o.Groups {
		return name, label
	}
	var parts []string
	repeats, _ := j.shape.Repeats(f.Path)
	start := 0
	if len(repeats) > 0 {
		start = len(repeats[len(repeats)-1]) + 1
	}
	for i := start; i < len(f.Path); i++ {
		if f.Path[i] != '/' {
			continue
		}
		group := f.Path[:i]
		part := group[strings.LastIndexByte(group, '/')+1:]
		if g, ok := j.shape.Field(group); ok && j.o.Headers == "labels" {
			part = j.label(g.Label, part)
		}
		parts = append(parts, part)
	}
	return strings.Join(append(parts, name), "/"), label
}

// label returns wording in the wanted language, or the next best one, on one line.
func (j *Job) label(t xform.Text, otherwise string) string {
	for _, l := range []string{j.o.Language, j.shape.DefaultLanguage, ""} {
		if s := strings.Join(strings.Fields(t[l]), " "); s != "" {
			return s
		}
	}
	return otherwise
}

// nameColumns makes the names in a table differ: first with the whole path, then with a number.
func (j *Job) nameColumns(t *table) {
	count := map[string]int{}
	for _, c := range t.columns {
		count[strings.ToLower(c.name)]++
	}
	names := &nameList{seen: map[string]bool{}}
	for _, c := range t.columns {
		if count[strings.ToLower(c.name)] > 1 && c.field.Path != "" && !strings.Contains(c.name, "/") && j.o.Headers == "names" {
			last := c.field.Path[strings.LastIndexByte(c.field.Path, '/')+1:]
			c.name = c.field.Path + strings.TrimPrefix(c.name, last)
		}
		c.name = names.take(c.name)
	}
}

// nameList hands out names that differ even where upper and lower case are the same.
type nameList struct{ seen map[string]bool }

func (l *nameList) take(name string) string {
	try := name
	for i := 2; l.seen[strings.ToLower(try)]; i++ {
		try = fmt.Sprintf("%s_%d", name, i)
	}
	l.seen[strings.ToLower(try)] = true
	return try
}
