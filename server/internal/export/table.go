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
	"github.com/obhijatra/obhijatra/server/internal/numeral"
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
	// codes are the values with what they stand for, where the values are codes.
	codes []choice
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
	// line is a line or an area, written here from numbers.
	line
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
	// isCode finds what numeral takes for a number too, but would not look the same as one: 007, 1.50,
	// +880 and 12E4. Java, which calculates 1.0E7, always writes a point.
	isCode = regexp.MustCompile(`^(\+.*|-?0[0-9].*|[^.]*[eE].*|[^eE]*\.[^eE]*0)$`)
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
				at.places = append(at.places, place{strings.TrimSuffix(f.Path, data.PlainMark), f.Type, rest})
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
		col.value = func(r *row) cell { return lineCell(get(r)) }
	case "select", "select1", "rank":
		return j.choiceColumns(col, get)
	default:
		col.value = func(r *row) cell { return anyCell(get(r)) }
		if f.Calculated {
			// Calculated answers are text to XForms, but people mostly calculate numbers.
			col.numeric = true
			col.value = func(r *row) cell {
				said := anyCell(get(r))
				if c := numberCell(get(r)); c.kind == number && fits(c.text) && !isCode.MatchString(said.text) {
					return c
				}
				return said
			}
		}
	}
	return []*column{col}
}

func (j *Job) choiceColumns(col *column, get func(*row) any) []*column {
	f := col.field
	codes := j.choices(f)
	labels := map[string]string{}
	numeric := len(codes) > 0 && f.Type == "select1" && f.ChoicesFrom == ""
	for _, c := range codes {
		labels[c.code] = c.words
		numeric = numeric && isPlain.MatchString(c.code) && !strings.Contains(c.code, ".")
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
	if j.o.Values == "names" && f.Type == "select1" {
		col.numeric, col.codes = numeric, codes
	}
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
	for _, c := range codes {
		cols = append(cols, &column{name: col.name + "/" + c.code, label: col.label + ": " + c.words, field: f, numeric: true, value: func(r *row) cell {
			switch v := get(r).(type) {
			case nil:
				return cell{}
			case []any:
				for _, x := range v {
					if x == c.code {
						return cell{number, "1"}
					}
				}
			case string:
				if v == c.code {
					return cell{number, "1"}
				}
			}
			return cell{number, "0"}
		}})
		if j.o.Headers == "labels" {
			cols[len(cols)-1].name = col.name + "/" + c.words
		}
	}
	return cols
}

// choice is a code of a list with what it stands for.
type choice struct {
	code, words string
	// several means that the code stands for more than one thing, as area codes do that begin anew in
	// every district. Another answer decides which, so words then has them all.
	several bool
}

// wordingsShown keeps a code that is used in every district from filling the cell.
const wordingsShown = 5

// choices returns the codes of a question's list, each once.
func (j *Job) choices(f xform.Field) []choice {
	var out []choice
	at := make(map[string]int, len(f.Choices))
	words := map[int][]string{}
	said := map[[2]string]bool{}
	for _, c := range f.Choices {
		w := j.label(c.Label, c.Value)
		i, again := at[c.Value]
		if !again {
			at[c.Value] = len(out)
			out = append(out, choice{code: c.Value, words: w})
			continue
		}
		said[[2]string{c.Value, out[i].words}] = true
		if key := [2]string{c.Value, w}; !said[key] {
			said[key] = true
			words[i] = append(words[i], w)
		}
	}
	for i, more := range words {
		all := append([]string{out[i].words}, more...)
		if len(all) > wordingsShown {
			all = append(all[:wordingsShown], "…")
		}
		out[i].words, out[i].several = fmt.Sprintf("%s (%s)", out[i].code, strings.Join(all, " / ")), true
	}
	return out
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
	_, ok := numeral.Parse(c.text)
	switch {
	case !ok:
	case isNumber.MatchString(c.text):
		c.kind = number
	default:
		if s := numeral.Plain(c.text); len(s) <= 40 {
			return cell{number, s}
		}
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

// lineCell writes a line or an area as XForms does: "lat lon alt acc; lat lon alt acc".
func lineCell(v any) cell {
	l, ok := v.([]any)
	if !ok {
		return anyCell(v)
	}
	parts := make([]string, len(l))
	for i, x := range l {
		m, ok := x.(map[string]any)
		if !ok {
			return anyCell(v)
		}
		var p []string
		for _, k := range []string{"lat", "lon", "alt", "acc"} {
			n := numberCell(m[k])
			switch n.kind {
			case number:
			case blank:
				n.text = "0"
			default:
				return anyCell(v)
			}
			p = append(p, n.text)
		}
		parts[i] = strings.Join(p, " ")
	}
	if len(parts) == 0 {
		return cell{}
	}
	return cell{line, strings.Join(parts, "; ")}
}

// names returns the header of a question, and its label for statistics programs.
func (j *Job) names(f xform.Field) (name, label string) {
	name = strings.TrimSuffix(f.Path[strings.LastIndexByte(f.Path, '/')+1:], data.PlainMark)
	label = j.label(f.Label, name)
	inWords := j.o.Headers == "labels"
	if inWords {
		name = label
	}
	if groups := j.groups(f, inWords); j.o.Groups && len(groups) > 0 {
		name = strings.Join(groups, "/") + "/" + name
	}
	return name, label
}

// groups returns what the groups around a question are called, as far as they are inside its table.
func (j *Job) groups(f xform.Field, inWords bool) []string {
	var out []string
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
		if g, ok := j.shape.Field(group); ok && inWords {
			part = j.label(g.Label, part)
		}
		out = append(out, part)
	}
	return out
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

// nameColumns makes the names in a table differ: first with the groups around the question, then with
// a number. All columns of one question get the same, so that it is clear what belongs together.
func (j *Job) nameColumns(t *table) {
	sameName := repeated(t.columns, func(c *column) string { return strings.ToLower(c.name) })
	sameLabel := repeated(t.columns, func(c *column) string { return c.label })
	names := &nameList{seen: map[string]bool{}}
	for _, c := range t.columns {
		if groups := j.groups(c.field, j.o.Headers == "labels"); sameName[c.field.Path] && !j.o.Groups && len(groups) > 0 {
			c.name = strings.Join(groups, "/") + "/" + c.name
		}
		if groups := j.groups(c.field, true); sameLabel[c.field.Path] && len(groups) > 0 {
			c.label = strings.Join(groups, " / ") + " / " + c.label
		}
		c.name = names.take(c.name)
	}
}

// repeated returns the questions of which a column says the same as another one.
func repeated(columns []*column, say func(*column) string) map[string]bool {
	count := map[string]int{}
	for _, c := range columns {
		count[say(c)]++
	}
	out := map[string]bool{}
	for _, c := range columns {
		if count[say(c)] > 1 {
			out[c.field.Path] = true
		}
	}
	return out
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
