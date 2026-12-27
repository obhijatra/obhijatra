// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package csvguard keeps spreadsheets from running what somebody typed. A cell of a CSV file that begins
// with = + - or @ is a formula to them, and a formula can send data elsewhere.
package csvguard

import (
	"regexp"
	"strings"
)

// In many countries spreadsheets split a CSV file at semicolons, whatever it was written with. They
// also start a new cell at a tab and a new row at a line break, once an earlier split has made the
// quotation marks around the cell worthless. Marks after such a place are taken off again.
const separators = ";\t\r\n"

var (
	formula = regexp.MustCompile(`^['"]*[=+\-@]`)
	// harmless are numbers, also those of telephones.
	harmless = regexp.MustCompile(`^[+-]?[0-9][0-9 .]*$`)
	// blankStart is a beginning that some programs skip.
	blankStart = regexp.MustCompile(`^'*[\t\r\n]`)
)

// Guard puts an apostrophe, which spreadsheets take as "this is text", before every part of a value
// that could become a formula.
func Guard(value string) string {
	out := eachPart(value, func(part string) string {
		if formula.MatchString(part) && !harmless.MatchString(part) {
			return "'" + part
		}
		return part
	})
	if blankStart.MatchString(value) {
		return "'" + out
	}
	return out
}

// Undo takes off again exactly what Guard has put in.
func Undo(value string) string {
	if strings.HasPrefix(value, "'") && blankStart.MatchString(value) {
		value = value[1:]
	}
	return eachPart(value, func(part string) string {
		if strings.HasPrefix(part, "'") && formula.MatchString(part) {
			return part[1:]
		}
		return part
	})
}

func eachPart(value string, fn func(string) string) string {
	if !strings.ContainsAny(value, "=+-@") {
		return value
	}
	var b strings.Builder
	for {
		end := strings.IndexAny(value, separators)
		if end < 0 {
			b.WriteString(fn(value))
			return b.String()
		}
		b.WriteString(fn(value[:end]))
		b.WriteByte(value[end])
		value = value[end+1:]
	}
}
