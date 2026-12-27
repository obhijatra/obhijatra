// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"fmt"
	"io"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// Sheet is a table that is ready to be written. Its cells are text, whole numbers or float64.
type Sheet struct {
	Name    string
	Columns []string
	Rows    [][]any
}

// WriteSheets writes tables that are not the records of a form, with the same care: format is csv, one file
// or a ZIP with one for each table, or xlsx.
func WriteSheets(s *site.Site, w io.Writer, format string, sheets []Sheet) error {
	j := &Job{s: Service{Data: data.Service{Site: s}}, o: Options{Format: format, BOM: true}}
	names := &nameList{seen: map[string]bool{}}
	for i, sh := range sheets {
		t := &table{index: i, name: names.take(sh.Name)}
		for _, c := range sh.Columns {
			t.columns = append(t.columns, &column{name: c})
		}
		j.tables = append(j.tables, t)
	}
	var out interface {
		sink
		io.Closer
	}
	switch format {
	case "csv":
		out = newCSV(j, w)
	case "xlsx":
		out = newXLSX(j, w)
	default:
		return BadOption{"format", "choice"}
	}
	defer func() { _ = out.Close() }() // removes temporary files, also when something went wrong
	for i, sh := range sheets {
		for _, r := range sh.Rows {
			cells := make([]cell, len(r))
			for n, v := range r {
				cells[n] = sheetCell(v)
			}
			if err := out.row(j.tables[i], nil, cells); err != nil {
				return err
			}
		}
	}
	return out.close()
}

func sheetCell(v any) cell {
	switch v := v.(type) {
	case nil:
		return cell{}
	case string:
		return textCell(v)
	case float64:
		return cell{number, strconv.FormatFloat(v, 'f', -1, 64)}
	}
	return cell{number, fmt.Sprint(v)}
}

// SheetsFile returns the name and the media type of what WriteSheets writes.
func SheetsFile(name, format string, sheets int) (file, mediaType string) {
	f := formats[format]
	if format == "csv" && sheets > 1 {
		return plainName(name, "export") + "-csv.zip", "application/zip"
	}
	return plainName(name, "export") + f.ending, f.mediaType
}
