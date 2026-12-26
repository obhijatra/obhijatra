// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// What a column of a file can hold besides a property. The names are those of ODK, so that files
// can be exchanged. Other names that start with __ are for reading only and are passed over.
const (
	useLabel   = labelField
	useID      = "__id"
	useVersion = "__version"
)

// record is one row of a file. Line counts from 1, with the header, as a spreadsheet does; for
// GeoJSON it counts the features.
type record struct {
	line    int
	id      string
	label   string
	version string
	values  map[string]string
	// problem says why the row cannot be used, and column where.
	problem string
	column  string
}

// table reads the rows of a file one at a time. next returns io.EOF at the end, a broken error when
// the rest cannot be read.
type table interface{ next() (record, error) }

// broken means that a file cannot be read any further.
type broken struct {
	line int
	code string
}

func (b broken) Error() string { return b.code }

// maxRecord is the most one row of a file may take. It is more than a row may hold, because quotes
// and escapes take space too.
const maxRecord = 4 * MaxRow

var errRecordTooLong = errors.New("a row of the file is too long")

// rationed lets through only so many bytes until it is filled up again, so that a file which is one
// endless row does not fill the memory.
type rationed struct {
	r    io.Reader
	left int
}

func (r *rationed) refill() { r.left = maxRecord }

func (r *rationed) Read(p []byte) (int, error) {
	if r.left <= 0 {
		return 0, errRecordTooLong
	}
	n, err := r.r.Read(p[:min(len(p), r.left)])
	r.left -= n
	return n, err
}

// csvTable reads comma, semicolon or tab separated text.
type csvTable struct {
	ration  *rationed
	csv     *csv.Reader
	columns []ImportColumn
	line    int // where the row that was read last starts
}

var bom = []byte{0xEF, 0xBB, 0xBF}

func newCSV(file io.Reader, l store.List, chosen map[int]string) (*csvTable, error) {
	const head = 64 << 10
	b := bufio.NewReaderSize(file, head)
	start, err := b.Peek(head)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if bytes.HasPrefix(start, []byte{0xFF, 0xFE}) || bytes.HasPrefix(start, []byte{0xFE, 0xFF}) {
		return nil, Refused{"file", "not_utf8"}
	}
	if bytes.HasPrefix(start, bom) {
		start = start[len(bom):]
		if _, err := b.Discard(len(bom)); err != nil {
			return nil, err
		}
	}
	t := &csvTable{ration: &rationed{r: b}, line: 1}
	t.ration.refill()
	t.csv = csv.NewReader(t.ration)
	t.csv.Comma = separator(start)
	t.csv.FieldsPerRecord = -1
	header, err := t.csv.Read()
	switch {
	case errors.Is(err, io.EOF):
		return nil, Refused{"file", "file_empty"}
	case err != nil:
		return nil, Refused{"file", "file_broken"}
	case !isText(strings.Join(header, "")):
		return nil, Refused{"file", "not_utf8"}
	}
	t.columns, err = useColumns(header, l, chosen)
	return t, err
}

// separator guesses what separates the columns from what the header has most of.
func separator(start []byte) rune {
	count := map[byte]int{}
	quoted := false
	for _, c := range start {
		if c == '"' {
			quoted = !quoted
		}
		if c == '\n' && !quoted {
			break
		}
		if !quoted {
			count[c]++
		}
	}
	best := byte(',')
	for _, c := range []byte{';', '\t'} {
		if count[c] > count[best] {
			best = c
		}
	}
	return rune(best)
}

// useColumns decides what each column holds: what the person chose, or else what its header says.
func useColumns(header []string, l store.List, chosen map[int]string) ([]ImportColumn, error) {
	out := make([]ImportColumn, len(header))
	for i := range chosen {
		if i < 0 || i >= len(header) {
			return nil, Refused{"map." + strconv.Itoa(i), "column_unknown"}
		}
	}
	taken := map[string]bool{}
	for i, name := range header {
		c := ImportColumn{Index: i, Name: strings.TrimSpace(name)}
		use, ok := chosen[i]
		if !ok {
			use = guessUse(c.Name, l)
		} else if use != "" && use != useLabel && use != useID && use != useVersion && !slices.Contains(l.Properties, use) {
			return nil, Refused{"map." + strconv.Itoa(i), "property_unknown"}
		}
		if use != "" && taken[use] {
			return nil, Refused{"map." + strconv.Itoa(i), "column_twice"}
		}
		c.Use, taken[use] = use, true
		out[i] = c
	}
	return out, nil
}

func guessUse(name string, l store.List) string {
	if name == useID || name == useVersion || slices.Contains(l.Properties, name) {
		return name
	}
	if strings.EqualFold(name, useLabel) {
		return useLabel
	}
	if i := slices.IndexFunc(l.Properties, func(p string) bool { return strings.EqualFold(p, name) }); i >= 0 {
		return l.Properties[i]
	}
	return ""
}

func (t *csvTable) next() (record, error) {
	for {
		t.ration.refill()
		cells, err := t.csv.Read()
		if err != nil {
			var p *csv.ParseError
			switch {
			case errors.As(err, &p):
				return record{}, broken{p.StartLine, "file_broken"}
			case errors.Is(err, errRecordTooLong):
				return record{}, broken{t.line + 1, "row_too_large"}
			}
			return record{}, err
		}
		t.line, _ = t.csv.FieldPos(0)
		if strings.TrimSpace(strings.Join(cells, "")) == "" {
			continue // spreadsheets leave empty rows at the end
		}
		r := record{line: t.line, values: map[string]string{}}
		for i, v := range cells {
			if i >= len(t.columns) {
				if strings.TrimSpace(v) != "" {
					r.problem = "too_many_cells"
				}
				continue
			}
			r.set(t.columns[i].Use, t.columns[i].Name, plainCell(v))
		}
		return r, nil
	}
}

// set puts a value where it belongs and notes when it cannot be stored.
func (r *record) set(use, column, v string) {
	if use != "" && !isText(v) {
		r.problem, r.column = "text_invalid", column
	}
	switch use {
	case "":
	case useID:
		r.id = strings.TrimSpace(v)
	case useLabel:
		r.label = strings.TrimSpace(v)
	case useVersion:
		r.version = strings.TrimSpace(v)
	default:
		r.values[use] = v
	}
}

// A spreadsheet runs a cell that starts with one of these signs as a formula, and anyone who sends
// records can choose what is in a row. Numbers and phone numbers are harmless.
var (
	formula  = regexp.MustCompile(`^'*[=+\-@\t\r]`)
	harmless = regexp.MustCompile(`^[+-]?[0-9][0-9 .]*$`)
)

// safeCell puts an apostrophe before a value that a spreadsheet would run; plainCell takes it off
// again, so that a file which was exported and imported changes nothing.
func safeCell(v string) string {
	if formula.MatchString(v) && !harmless.MatchString(v) {
		return "'" + v
	}
	return v
}

func plainCell(v string) string {
	if strings.HasPrefix(v, "'") && formula.MatchString(v) {
		return v[1:]
	}
	return v
}

// geoTable reads the features of a GeoJSON file.
type geoTable struct {
	ration *rationed
	json   *json.Decoder
	list   store.List
	line   int
	names  map[string]bool // properties of features that the list does not have
}

func newGeoJSON(file io.Reader, l store.List) (*geoTable, error) {
	if !slices.Contains(l.Properties, GeometryProperty) {
		return nil, Refused{"format", "geometry_missing"}
	}
	b := bufio.NewReader(file)
	if start, err := b.Peek(len(bom)); err == nil && bytes.Equal(start, bom) {
		if _, err := b.Discard(len(bom)); err != nil {
			return nil, err
		}
	}
	t := &geoTable{ration: &rationed{r: b}, list: l, names: map[string]bool{}}
	t.ration.refill()
	t.json = json.NewDecoder(t.ration)
	t.json.UseNumber()
	notGeo := Refused{"file", "not_geojson"}
	if tok, err := t.json.Token(); err != nil || tok != json.Delim('{') {
		return nil, notGeo
	}
	for t.json.More() {
		t.ration.refill()
		name, err := t.json.Token()
		if err != nil {
			return nil, notGeo
		}
		if name == "features" {
			if tok, err := t.json.Token(); err != nil || tok != json.Delim('[') {
				return nil, notGeo
			}
			return t, nil
		}
		var skip json.RawMessage
		if t.json.Decode(&skip) != nil {
			return nil, notGeo
		}
	}
	return nil, notGeo
}

func (t *geoTable) next() (record, error) {
	t.line++
	t.ration.refill()
	if !t.json.More() {
		if _, err := t.json.Token(); err != nil {
			return record{}, broken{t.line, "file_broken"}
		}
		return record{}, io.EOF
	}
	var f struct {
		ID         any            `json:"id"`
		Geometry   *geometry      `json:"geometry"`
		Properties map[string]any `json:"properties"`
	}
	if err := t.json.Decode(&f); err != nil {
		if errors.Is(err, errRecordTooLong) {
			return record{}, broken{t.line, "row_too_large"}
		}
		return record{}, broken{t.line, "file_broken"}
	}
	r := record{line: t.line, values: map[string]string{}}
	if v, ok := f.ID.(string); ok && cleanID(v) != "" {
		r.id = v // other programs use the ID for numbers of their own
	}
	names := slices.Sorted(maps.Keys(f.Properties))
	labelled := slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, useLabel) })
	for _, name := range names {
		use := guessUse(name, t.list)
		if use == "" && name == "title" && !labelled {
			use = useLabel // ODK's name for the label in GeoJSON
		}
		if use == "" {
			t.names[name] = true
			continue
		}
		if _, exact := f.Properties[use]; exact && use != name {
			continue
		}
		s, err := jsonText(f.Properties[name])
		if err != nil {
			return r, err
		}
		r.set(use, name, s)
	}
	place, ok := fromGeoJSON(f.Geometry)
	if !ok {
		r.problem, r.column = "geometry_unsupported", GeometryProperty
	}
	if f.Geometry != nil {
		r.values[GeometryProperty] = place
	}
	return r, nil
}

// jsonText turns a value into the text that a property holds.
func jsonText(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case json.Number:
		return v.String(), nil
	}
	b, err := json.Marshal(v)
	return string(b), err
}
