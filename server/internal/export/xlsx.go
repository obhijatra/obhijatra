// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Limits of the spreadsheet programs.
const (
	xlsxColumns = 16_384
	xlsxText    = 32_767
	xlsxName    = 31
)

// xlsxRows is a variable so that a test does not need a million rows.
var xlsxRows = 1_048_576

// Cell styles, in the order of the cellXfs in xlsxStyles.
const (
	styleHeader = iota + 1
	styleDate
	styleDateTime
	styleTime
)

// workbook writes a spreadsheet file (ISO/IEC 29500) with one sheet per table.
type workbook struct {
	j      *Job
	bundle *bundle
	names  *nameList
	// open holds the sheet of each table that is being written; sheets are all sheets by name.
	open   []*sheet
	sheets []*sheet
}

type sheet struct {
	name string
	w    *bufio.Writer
	rows int
}

func newXLSX(j *Job, w io.Writer) *workbook {
	return &workbook{j: j, bundle: newBundle(j.s.Data.Site, w), names: &nameList{seen: map[string]bool{"history": true}}, open: make([]*sheet, len(j.tables))}
}

// sheetFor returns the sheet for the next row of a table. A full sheet is continued on another.
func (b *workbook) sheetFor(t *table) (*sheet, error) {
	if s := b.open[t.index]; s != nil {
		if s.rows < xlsxRows {
			return s, nil
		}
		if err := s.end(); err != nil {
			return nil, err
		}
	}
	w, err := b.bundle.add(fmt.Sprintf("xl/worksheets/sheet%d.xml", len(b.sheets)+1))
	if err != nil {
		return nil, err
	}
	s := &sheet{name: b.sheetName(t.name), w: bufio.NewWriterSize(w, 32<<10)}
	b.open[t.index] = s
	b.sheets = append(b.sheets, s)
	s.begin(len(b.sheets) == 1, len(t.columns))
	header := make([]cell, len(t.columns))
	for i, c := range t.columns {
		header[i] = textCell(c.name)
	}
	return s, s.write(header, styleHeader)
}

// sheetName fits a name to the rules for sheets, which count as UTF-16 does.
func (b *workbook) sheetName(name string) string {
	cut := func(n int) string {
		u := utf16.Encode([]rune(name))
		return strings.TrimRight(string(utf16.Decode(u[:min(len(u), n)])), "'\ufffd")
	}
	for i := 1; ; i++ {
		try := cut(xlsxName)
		if i > 1 {
			end := fmt.Sprintf(" (%d)", i)
			try = cut(xlsxName-len(end)) + end
		}
		if !b.names.seen[strings.ToLower(try)] {
			return b.names.take(try)
		}
	}
}

func (b *workbook) row(t *table, _ *row, cells []cell) error {
	s, err := b.sheetFor(t)
	if err != nil {
		return err
	}
	return s.write(cells, 0)
}

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

func (s *sheet) begin(first bool, columns int) {
	selected := ""
	if first {
		selected = ` tabSelected="1"`
	}
	// A bufio.Writer keeps the first error and returns it again from write.
	_, _ = fmt.Fprintf(s.w, xmlHead+`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView%s workbookViewId="0">`+
		`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`+
		`<cols><col min="1" max="%d" width="18" customWidth="1"/></cols><sheetData>`, selected, columns)
}

func (s *sheet) end() error {
	_, _ = s.w.WriteString(`</sheetData></worksheet>`)
	return s.w.Flush()
}

func (s *sheet) write(cells []cell, style int) error {
	s.rows++
	n := strconv.Itoa(s.rows)
	_, _ = s.w.WriteString(`<row r="` + n + `">`)
	for i, c := range cells {
		if c.kind != blank {
			s.cell(columnName(i)+n, c, style)
		}
	}
	_, err := s.w.WriteString(`</row>`)
	return err
}

func (s *sheet) cell(at string, c cell, style int) {
	value, kind := c.text, 0
	ok := false
	switch c.kind {
	case number:
		// Spreadsheets keep 15 digits. Longer whole numbers are mostly codes and stay text, so that
		// nothing is lost.
		ok = fits(c.text)
	case date:
		value, ok = serial(time.DateOnly, c.text)
		kind = styleDate
	case dateTime:
		value, ok = serialTime(c.text)
		kind = styleDateTime
	case timeOfDay:
		value, ok = clockTime(c.text)
		kind = styleTime
	}
	if ok {
		if kind != 0 {
			_, _ = s.w.WriteString(`<c r="` + at + `" s="` + strconv.Itoa(kind) + `"><v>` + value + `</v></c>`)
			return
		}
		_, _ = s.w.WriteString(`<c r="` + at + `"><v>` + value + `</v></c>`)
		return
	}
	_, _ = s.w.WriteString(`<c r="` + at + `" t="inlineStr"`)
	if style != 0 {
		_, _ = s.w.WriteString(` s="` + strconv.Itoa(style) + `"`)
	}
	_, _ = s.w.WriteString(`><is><t xml:space="preserve">`)
	_ = xml.EscapeText(s.w, []byte(sheetText(c.text)))
	_, _ = s.w.WriteString(`</t></is></c>`)
}

// fits reports whether other programs can keep a number: they have room for 15 digits, and lose
// only the end of a longer fraction.
func fits(n string) bool {
	whole, _, _ := strings.Cut(strings.TrimPrefix(n, "-"), ".")
	return len(strings.TrimLeft(whole, "0")) <= 15
}

// columnName turns 0, 25, 26 into A, Z, AA.
func columnName(i int) string {
	var b [4]byte
	at := len(b)
	for i++; i > 0; i = (i - 1) / 26 {
		at--
		b[at] = byte('A' + (i-1)%26)
	}
	return string(b[at:])
}

var (
	// dayZero is day 0 of spreadsheets, whose calendar is only right from March 1900.
	dayZero  = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	firstDay = time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC)
	lastDay  = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	zoneEnd  = regexp.MustCompile(`(Z|[+-][0-9]{2}(:?[0-9]{2})?)$`)
	escaped  = regexp.MustCompile(`_x[0-9A-Fa-f]{4}_`)
)

// serial turns a day, with or without a time, into the number spreadsheets use.
func serial(layout, s string) (string, bool) {
	t, err := time.Parse(layout, s)
	if err != nil || t.Before(firstDay) || t.After(lastDay) {
		return "", false
	}
	return strconv.FormatFloat(float64(t.UnixMilli()-dayZero.UnixMilli())/86_400_000, 'f', -1, 64), true
}

// serialTime shows the time that was on the collector's clock; spreadsheets know no time zones.
func serialTime(s string) (string, bool) {
	day, clock, ok := strings.Cut(s, "T")
	if !ok {
		return serial(time.DateOnly, day)
	}
	return serial("2006-01-02T15:04:05", day+"T"+seconds(zoneEnd.ReplaceAllString(clock, "")))
}

func clockTime(s string) (string, bool) {
	t, err := time.Parse("15:04:05", seconds(zoneEnd.ReplaceAllString(s, "")))
	if err != nil {
		return "", false
	}
	h, m, sec := t.Clock()
	ms := (h*3600+m*60+sec)*1000 + t.Nanosecond()/1_000_000
	return strconv.FormatFloat(float64(ms)/86_400_000, 'f', -1, 64), true
}

func seconds(clock string) string {
	if strings.Count(clock, ":") == 1 {
		return clock + ":00"
	}
	return clock
}

const cutMark = " … [cut: longer than a spreadsheet cell can be; use CSV]"

// sheetText prepares text for a cell: not too long, and nothing that would be read as an escape.
func sheetText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if len(s) > xlsxText && len(utf16.Encode([]rune(s))) > xlsxText {
		room := xlsxText - utf8.RuneCountInString(cutMark)
		for i, r := range s {
			if room -= utf16.RuneLen(r); room < 0 {
				s = s[:i] + cutMark
				break
			}
		}
	}
	return escaped.ReplaceAllStringFunc(s, func(m string) string { return "_x005F" + m })
}

func (b *workbook) close() error {
	for _, t := range b.j.tables {
		s := b.open[t.index]
		if s == nil {
			var err error
			if s, err = b.sheetFor(t); err != nil {
				return err
			}
		}
		if err := s.end(); err != nil {
			return err
		}
	}
	if err := b.bundle.settle(); err != nil {
		return err
	}
	var list, links, types strings.Builder
	for i, s := range b.sheets {
		n := i + 1
		var name strings.Builder
		if err := xml.EscapeText(&name, []byte(s.name)); err != nil {
			return err
		}
		fmt.Fprintf(&list, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, name.String(), n, n)
		fmt.Fprintf(&links, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
	}
	for _, part := range []struct{ name, content string }{
		{"xl/styles.xml", xlsxStyles},
		{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + list.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + links.String() +
			fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`, len(b.sheets)+1)},
		{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + types.String() + `</Types>`},
	} {
		w, err := b.bundle.entry(part.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, xmlHead+part.content); err != nil {
			return err
		}
	}
	return b.bundle.zip.Close()
}

// Close removes temporary files.
func (b *workbook) Close() error { return b.bundle.Close() }

const xlsxStyles = `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<numFmts count="3"><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd"/><numFmt numFmtId="165" formatCode="yyyy\-mm\-dd\ hh:mm:ss"/><numFmt numFmtId="166" formatCode="hh:mm:ss"/></numFmts>` +
	`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="5"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
	`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`
