// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"encoding/csv"
	"io"
	"regexp"
	"strings"
)

const byteOrderMark = "\ufeff"

// csvFiles writes one CSV file, or a ZIP with one per table.
type csvFiles struct {
	j      *Job
	out    io.Writer
	bundle *bundle
	files  []*csv.Writer
	line   []string
}

func newCSV(j *Job, w io.Writer) *csvFiles {
	c := &csvFiles{j: j, out: w, files: make([]*csv.Writer, len(j.tables))}
	if len(j.tables) > 1 {
		c.bundle = newBundle(j.s.Data.Site, w)
	}
	return c
}

// start opens a table's file and writes its header.
func (c *csvFiles) start(t *table) error {
	w := c.out
	if c.bundle != nil {
		var err error
		if w, err = c.bundle.add(t.name + ".csv"); err != nil {
			return err
		}
	}
	if c.j.o.BOM {
		if _, err := io.WriteString(w, byteOrderMark); err != nil {
			return err
		}
	}
	c.files[t.index] = csv.NewWriter(w)
	c.line = c.line[:0]
	for _, col := range t.columns {
		c.line = append(c.line, c.guard(textCell(col.name)))
	}
	return c.files[t.index].Write(c.line)
}

func (c *csvFiles) row(t *table, _ *row, cells []cell) error {
	if c.files[t.index] == nil {
		if err := c.start(t); err != nil {
			return err
		}
	}
	c.line = c.line[:0]
	for _, x := range cells {
		c.line = append(c.line, c.guard(x))
	}
	return c.files[t.index].Write(c.line)
}

// signed leaves telephone numbers such as +8801700000000 alone.
var signed = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)

// guard keeps spreadsheets from taking an answer for a formula, which could send data elsewhere.
func (c *csvFiles) guard(x cell) string {
	if c.j.o.RawFormulas || x.text == "" || !strings.ContainsRune("=+-@\t\r\n", rune(x.text[0])) || signed.MatchString(x.text) {
		return x.text
	}
	return "'" + x.text
}

func (c *csvFiles) close() error {
	for _, t := range c.j.tables {
		if c.files[t.index] == nil {
			// A table without rows still says what it would hold.
			if err := c.start(t); err != nil {
				return err
			}
		}
		c.files[t.index].Flush()
		if err := c.files[t.index].Error(); err != nil {
			return err
		}
	}
	if c.bundle == nil {
		return nil
	}
	if err := c.bundle.settle(); err != nil {
		return err
	}
	return c.bundle.zip.Close()
}

// Close removes temporary files.
func (c *csvFiles) Close() error {
	if c.bundle == nil {
		return nil
	}
	return c.bundle.Close()
}
