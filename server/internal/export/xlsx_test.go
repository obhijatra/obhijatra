// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"encoding/xml"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// readSheet returns the cells of a sheet as "type:style:value", with | between them.
func readSheet(t *testing.T, content string) string {
	t.Helper()
	var s struct {
		Rows []struct {
			Cells []struct {
				Ref   string `xml:"r,attr"`
				Type  string `xml:"t,attr"`
				Style string `xml:"s,attr"`
				Value string `xml:"v"`
				Text  string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal([]byte(content), &s); err != nil {
		t.Fatalf("%v\n%s", err, content)
	}
	var b strings.Builder
	for _, r := range s.Rows {
		for _, c := range r.Cells {
			kind := map[string]string{"": "n", "inlineStr": "s"}[c.Type]
			fmt.Fprintf(&b, "%s=%s%s:%s%s|", c.Ref, kind, c.Style, c.Value, c.Text)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestXLSX(t *testing.T) {
	each(t, func(w *world) {
		w.fill()
		j, b := w.export(Options{Format: "xlsx", Fields: []string{"start", "name", "visit/date", "visit/age", "visit/income", "member"}})
		if !strings.HasSuffix(j.Name, ".xlsx") {
			w.t.Errorf("name %s", j.Name)
		}
		names, files := unzip(w.t, b)
		want(w.t, "parts", strings.Join(names, " "), "xl/worksheets/sheet1.xml xl/worksheets/sheet2.xml xl/worksheets/sheet3.xml xl/styles.xml xl/workbook.xml xl/_rels/workbook.xml.rels _rels/.rels [Content_Types].xml")
		want(w.t, "sheet 1", w.plain(readSheet(w.t, files["xl/worksheets/sheet1.xml"])), `A1=s1:_record|B1=s1:start|C1=s1:name|D1=s1:date|E1=s1:age|F1=s1:income|
A2=s:a|B2=n3:46376.385416666664|C2=s:রিনা, "বড়"|D2=n2:46376|E2=n:41|F2=n:10.50|
A3=s:b|C3=s:Karim|D3=n2:46377|E3=n:7|F3=n:0.5|
`)
		if !strings.Contains(files["xl/workbook.xml"], `name="household-member-illness"`) {
			w.t.Errorf("workbook: %s", files["xl/workbook.xml"])
		}
	})
}

func TestXLSXGoesOnWithAnotherSheet(t *testing.T) {
	defer func(n int) { xlsxRows = n }(xlsxRows)
	xlsxRows = 3
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		w.send(name, `{"name":"`+name+`","member":[{"name":"x"}]}`)
	}
	_, b := w.export(Options{Format: "xlsx", Fields: []string{"name", "member"}})
	_, files := unzip(t, b)
	var all strings.Builder
	for i := 1; i <= 6; i++ {
		sheet := readSheet(t, files[fmt.Sprintf("xl/worksheets/sheet%d.xml", i)])
		all.WriteString(fmt.Sprint(strings.Count(sheet, "\n")) + sheet[len("A1=s1:"):strings.IndexByte(sheet, '|')] + " ")
	}
	want(t, "rows", all.String(), "3_record 3_record 3_record 3_record 2_record 2_record ")
	for _, name := range []string{"household", "household-member", "household (2)", "household-member (2)", "household (3)", "household-member (3)"} {
		if !strings.Contains(files["xl/workbook.xml"], `name="`+name+`"`) {
			t.Errorf("no sheet %s in %s", name, files["xl/workbook.xml"])
		}
	}
}

func TestSheetCells(t *testing.T) {
	var b strings.Builder
	for _, c := range []cell{
		{number, "123456789012345"}, {number, "1234567890123456"}, {number, "23.810332999999998"}, {number, "-0.5"},
		{date, "2024-02-29"}, {date, "1899-12-31"}, {date, "1900-03-01"}, {dateTime, "2026-12-26T06:00:00.500+06:00"}, {dateTime, "2026-12-26"}, {dateTime, "soon"},
		{timeOfDay, "06:00"}, {timeOfDay, "18:00:00.000+06:00"},
	} {
		value, ok := c.text, fits(c.text)
		switch c.kind {
		case date:
			value, ok = serial(time.DateOnly, c.text)
		case dateTime:
			value, ok = serialTime(c.text)
		case timeOfDay:
			value, ok = clockTime(c.text)
		}
		fmt.Fprintln(&b, c.text, value, ok)
	}
	want(t, "values", b.String(), `123456789012345 123456789012345 true
1234567890123456 1234567890123456 false
23.810332999999998 23.810332999999998 true
-0.5 -0.5 true
2024-02-29 45351 true
1899-12-31  false
1900-03-01 61 true
2026-12-26T06:00:00.500+06:00 46382.250005787035 true
2026-12-26 46382 true
soon  false
06:00 0.25 true
18:00:00.000+06:00 0.75 true
`)
	want(t, "escape", sheetText("a_x0041_b"), "a_x005F_x0041_b")
	long := sheetText(strings.Repeat("𝄞ক", 20_000))
	if n := len(utf16.Encode([]rune(long))); n > xlsxText || n < xlsxText-2 || !strings.HasSuffix(long, cutMark) {
		t.Errorf("a long text became %d long: %s", n, long[len(long)-80:])
	}
	for i, name := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA", xlsxColumns - 1: "XFD"} {
		want(t, "column", columnName(i), name)
	}
}

// many adds records without going through a device, which would take too long.
func (w *world) many(n int) {
	w.t.Helper()
	answers := strings.Replace(rina, `"district":"=cmd()"`, `"district":"`+strings.Repeat("জেলা ", 200)+`"`, 1)
	err := w.s.DB.Write(ctx, func(t *store.Tx) error {
		for range n {
			w.clk.Add(time.Second)
			now, submission := w.s.Clock.Ms(), id.New()
			sub := store.Submission{ID: submission, Form: w.form.ID, Project: w.project, RootInstance: submission, CurrentInstance: submission, Rev: 1, Version: w.version.ID, Source: "device",
				Account: w.collector.Account, Review: "received", Mode: "sealed", ReceivedAt: now, UpdatedAt: now, Data: []byte(answers)}
			if err := t.CreateSubmission(sub); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
}

// heapWatch measures the memory in use while an export is written to it.
type heapWatch struct{ written, next, peak uint64 }

func (h *heapWatch) Write(p []byte) (int, error) {
	if h.written += uint64(len(p)); h.written >= h.next {
		h.next = h.written + 1<<18
		h.look()
	}
	return len(p), nil
}

func (h *heapWatch) look() {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	h.peak = max(h.peak, m.HeapAlloc)
}

// TestMemoryStaysFlat exports ten times as many records and checks that it needs no more memory.
func TestMemoryStaysFlat(t *testing.T) {
	if testing.Short() {
		t.Skip("writes 20,000 records")
	}
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	measure := func(format string) uint64 {
		j, err := w.prepare(w.manager, Options{Format: format, System: true})
		if err != nil {
			t.Fatal(err)
		}
		h := &heapWatch{}
		begun := time.Now()
		if err := j.Write(ctx, h); err != nil {
			t.Fatal(err)
		}
		h.look()
		t.Logf("%-7s %6.1f MiB written in %5.2f s, at most %5.1f MiB of memory", format, float64(h.written)/(1<<20), time.Since(begun).Seconds(), float64(h.peak)/(1<<20))
		return h.peak
	}
	all := []string{"csv", "xlsx"}
	w.many(2000)
	few := map[string]uint64{}
	for _, f := range all {
		few[f] = measure(f)
	}
	w.many(18_000)
	for _, f := range all {
		if many := measure(f); many > few[f]+8<<20 {
			t.Errorf("%s: %d MiB for 2,000 records, %d MiB for 20,000", f, few[f]>>20, many>>20)
		}
	}
	if left, err := filepath.Glob(filepath.Join(s.Blobs.Incoming(), "*")); err != nil || len(left) > 0 {
		t.Errorf("temporary files left behind: %v %v", left, err)
	}
}
