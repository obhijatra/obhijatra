// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// variable is a column as a statistics program sees it. The rest is learnt from the values while
// they are written, because the program must be told before it reads them.
type variable struct {
	*column
	name string
	// words is set as soon as a value is not a number; notDays when one is not a day.
	words, notDays bool
	bytes          int
	whole, part    int // digits before and after the point
}

func (v *variable) see(c cell) {
	if c.kind == blank {
		return
	}
	v.bytes = max(v.bytes, len(c.text))
	v.notDays = v.notDays || c.kind != date
	if c.kind != number || !fits(c.text) {
		v.words = true
		return
	}
	whole, part, _ := strings.Cut(c.text, ".")
	v.whole, v.part = max(v.whole, len(whole)), max(v.part, len(part))
}

// An empty column has the type its question suggests.
func (v *variable) isNumber() bool { return v.numeric && !v.words }
func (v *variable) isDay() bool    { return v.date && !v.notDays }

// choices returns the codes of the variable that can have a label.
func (v *variable) choices() []xform.Choice {
	if !v.coded {
		return nil
	}
	return v.field.Choices
}

// statistics writes a ZIP with a CSV file per table, and beside each a program that reads it and
// adds the questions and choices as labels. Line breaks inside answers become spaces, because
// not every version of these programs can read them.
type statistics struct {
	j      *Job
	bundle *bundle
	files  []*csv.Writer
	vars   [][]*variable
	line   []string
	syntax syntax
}

// syntax is the language of a statistics program.
type syntax struct {
	ending  string
	nameMax int
	// reserved words cannot be names.
	reserved *regexp.Regexp
	program  func(s syntax, j *Job, t *table, vars []*variable) string
}

func newStatistics(j *Job, w io.Writer, s syntax) *statistics {
	out := &statistics{j: j, bundle: newBundle(j.s.Data.Site, w), files: make([]*csv.Writer, len(j.tables)), vars: make([][]*variable, len(j.tables)), syntax: s}
	for i, t := range j.tables {
		names := &nameList{seen: map[string]bool{}}
		for _, c := range t.columns {
			out.vars[i] = append(out.vars[i], &variable{column: c, name: s.variableName(names, c.name)})
		}
	}
	return out
}

// variableName turns a header into a name the program accepts: letters, digits and underscores,
// starting with a letter.
func (s syntax) variableName(names *nameList, header string) string {
	name := strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf && (r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return r
		}
		return '_'
	}, header)
	switch {
	case strings.Trim(name, "_") == "":
		name = "v"
	case name[0] == '_':
		// About the record, not an answer.
		name = "r" + name
	case name[0] >= '0' && name[0] <= '9':
		name = "v" + name
	}
	if s.reserved.MatchString(name) {
		name += "_"
	}
	name = name[:min(len(name), s.nameMax)]
	try := name
	for i := 2; names.seen[strings.ToLower(try)]; i++ {
		end := "_" + strconv.Itoa(i)
		try = name[:min(len(name), s.nameMax-len(end))] + end
	}
	return names.take(try)
}

func (s *statistics) start(t *table) error {
	w, err := s.bundle.add(t.name + ".csv")
	if err != nil {
		return err
	}
	s.files[t.index] = csv.NewWriter(w)
	s.line = s.line[:0]
	for _, v := range s.vars[t.index] {
		s.line = append(s.line, v.name)
	}
	return s.files[t.index].Write(s.line)
}

var oneLine = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

func (s *statistics) row(t *table, _ *row, cells []cell) error {
	if s.files[t.index] == nil {
		if err := s.start(t); err != nil {
			return err
		}
	}
	s.line = s.line[:0]
	for i, c := range cells {
		c.text = oneLine.Replace(c.text)
		s.vars[t.index][i].see(c)
		s.line = append(s.line, c.text)
	}
	return s.files[t.index].Write(s.line)
}

func (s *statistics) close() error {
	for _, t := range s.j.tables {
		if s.files[t.index] == nil {
			if err := s.start(t); err != nil {
				return err
			}
		}
		s.files[t.index].Flush()
		if err := s.files[t.index].Error(); err != nil {
			return err
		}
	}
	if err := s.bundle.settle(); err != nil {
		return err
	}
	for _, t := range s.j.tables {
		w, err := s.bundle.entry(t.name + s.syntax.ending)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, s.syntax.program(s.syntax, s.j, t, s.vars[t.index])); err != nil {
			return err
		}
	}
	return s.bundle.zip.Close()
}

// Close removes temporary files.
func (s *statistics) Close() error { return s.bundle.Close() }

// cutBytes shortens text to at most n bytes without cutting a letter in two.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

var spssSyntax = syntax{
	ending: ".sps", nameMax: 64, program: spssProgram,
	reserved: regexp.MustCompile(`(?i)^(all|and|by|eq|ge|gt|le|lt|ne|not|or|to|with)$`),
}

// What SPSS can hold, in bytes.
const (
	spssAnswer = 32_767
	spssLabel  = 256
	spssChoice = 120
)

// spssText quotes text. Lines of a program may not be longer than 250 characters, so long text is
// written in pieces.
func spssText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var parts []string
	for s != "" {
		p := cutBytes(s, 100)
		parts = append(parts, "'"+strings.ReplaceAll(p, "'", "''")+"'")
		s = s[len(p):]
	}
	if parts == nil {
		return "''"
	}
	return strings.Join(parts, " +\n      ")
}

func spssProgram(_ syntax, j *Job, t *table, vars []*variable) string {
	var types, formats, labels, long strings.Builder
	for _, v := range vars {
		read, show := v.spssFormats()
		fmt.Fprintf(&types, "    %s %s\n", v.name, read)
		if show != "" {
			fmt.Fprintf(&formats, "FORMATS %s (%s).\n", v.name, show)
		}
		if v.bytes > spssAnswer {
			fmt.Fprintf(&long, "* %s has answers that are longer than SPSS allows. Their ends are only in the CSV file.\n", v.name)
		}
		fmt.Fprintf(&labels, "VARIABLE LABELS %s\n      %s.\n", v.name, spssText(cutBytes(v.label, spssLabel)))
		started := false
		for _, c := range v.choices() {
			code := c.Value
			if !v.isNumber() {
				code = spssText(c.Value)
			}
			if len(c.Value) > spssChoice {
				continue
			}
			if !started {
				fmt.Fprintf(&labels, "VALUE LABELS %s", v.name)
				started = true
			}
			fmt.Fprintf(&labels, "\n  %s\n      %s", code, spssText(cutBytes(j.label(c.Label, c.Value), spssChoice)))
		}
		if started {
			labels.WriteString(".\n")
		}
	}
	return fmt.Sprintf(`* Encoding: UTF-8.
* This program reads %[1]s.csv.
* Keep both files in one folder and first make it the working folder with the command CD.
* Line breaks inside answers were replaced by spaces.
%[2]sPRESERVE.
SET DECIMAL DOT.
GET DATA
  /TYPE=TXT
  /FILE='%[1]s.csv'
  /ENCODING='UTF8'
  /DELCASE=LINE
  /DELIMITERS=","
  /QUALIFIER='"'
  /ARRANGEMENT=DELIMITED
  /FIRSTCASE=2
  /VARIABLES=
%[3]s  .
CACHE.
EXECUTE.
RESTORE.
%[4]s%[5]s`, t.name, long.String(), types.String(), formats.String(), labels.String())
}

// spssFormats returns how to read a variable, and how to show it if that is not the same: a number
// is read without decimals, because SPSS would put a point into numbers that have none.
func (v *variable) spssFormats() (read, show string) {
	switch {
	case v.isNumber():
		width, part := min(max(v.whole+v.part+1, 2), 40), min(v.part, 16)
		read = fmt.Sprintf("F%d.0", width)
		if part > 0 {
			show = fmt.Sprintf("F%d.%d", width, part)
		}
		return read, show
	case v.isDay():
		return "SDATE10", ""
	}
	width := max(v.bytes, 1)
	for _, c := range v.choices() {
		if len(c.Value) <= spssChoice {
			width = max(width, len(c.Value))
		}
	}
	return fmt.Sprintf("A%d", min(width, spssAnswer)), ""
}

var stataSyntax = syntax{
	ending: ".do", nameMax: 32, program: stataProgram,
	reserved: regexp.MustCompile(`(?i)^(byte|double|float|if|in|int|long|str[0-9]+|strl|using|with)$`),
}

// What Stata can hold: characters of a variable's label and bytes of a choice's, and the largest
// code that can have a label.
const (
	stataLabel  = 80
	stataChoice = 32_000
	stataCode   = 2_147_483_620
)

// stataText quotes text. The replaced characters would end the text or start a macro.
func stataText(s string) string {
	return `"` + strings.NewReplacer(`"`, "'", "`", "'", "$", "\uff04").Replace(strings.Join(strings.Fields(s), " ")) + `"`
}

func stataProgram(s syntax, j *Job, t *table, vars []*variable) string {
	names := &nameList{seen: map[string]bool{}}
	for _, v := range vars {
		names.seen[strings.ToLower(v.name)] = true
	}
	var b strings.Builder
	fmt.Fprintf(&b, `* This program reads %[1]s.csv. It needs Stata 14 or newer.
* Keep both files in one folder and first change to it with the command cd.
* Line breaks inside answers were replaced by spaces.
version 14
clear
import delimited using "%[1]s.csv", delimiters(",") varnames(1) case(preserve) encoding("UTF-8") bindquote(strict) stringcols(_all)
`, t.name)
	for _, v := range vars {
		label := []rune(v.label)
		text := stataText(string(label[:min(len(label), stataLabel)]))
		b.WriteString("\n")
		switch {
		case v.isNumber():
			fmt.Fprintf(&b, "destring %s, replace\n", v.name)
			labelled := false
			for _, c := range v.choices() {
				if n, err := strconv.ParseInt(c.Value, 10, 64); err != nil || n > stataCode || n < -stataCode {
					continue
				}
				fmt.Fprintf(&b, "label define %s %s %s, modify\n", v.name, c.Value, stataText(cutBytes(j.label(c.Label, c.Value), stataChoice)))
				labelled = true
			}
			if labelled {
				fmt.Fprintf(&b, "label values %[1]s %[1]s\n", v.name)
			}
		case v.isDay():
			fmt.Fprintf(&b, "generate long %[2]s = date(%[1]s, \"YMD\")\nformat %%td %[2]s\norder %[2]s, after(%[1]s)\ndrop %[1]s\nrename %[2]s %[1]s\n",
				v.name, s.variableName(names, v.name+"_d"))
		case len(v.choices()) > 0:
			// Text codes stay as they are; beside them comes a number with the choice as its label.
			n := s.variableName(names, v.name+"_n")
			fmt.Fprintf(&b, "generate long %[2]s = .\norder %[2]s, after(%[1]s)\nlabel variable %[2]s %[3]s\n", v.name, n, text)
			for i, c := range v.choices() {
				fmt.Fprintf(&b, "replace %[2]s = %[3]d if %[1]s == %[4]s\nlabel define %[2]s %[3]d %[5]s, modify\n", v.name, n, i+1, stataText(c.Value), stataText(cutBytes(j.label(c.Label, c.Value), stataChoice)))
			}
			fmt.Fprintf(&b, "label values %[1]s %[1]s\n", n)
		}
		fmt.Fprintf(&b, "label variable %s %s\n", v.name, text)
	}
	return b.String()
}
