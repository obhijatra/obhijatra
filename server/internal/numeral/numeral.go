// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package numeral says which texts are numbers. Answers keep the digits that were typed, so reading a
// record, filters, sorting, totals and exports all have to ask, and must get the same answer.
package numeral

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

const (
	// Pattern is how XForms writes a decimal. JavaRosa writes ten million as 1.0E7. PostgreSQL takes the
	// pattern as it is. Two digits are enough for an exponent, and keep every number within what
	// databases and other programs can hold.
	Pattern = `^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?0*[0-9]{1,2})?$`
	// Max is the most characters a number has. PostgreSQL refuses very long ones, and comparing two takes
	// time that grows with the square of their length.
	Max = 100
	// CodePattern finds the numbers that would not look the same as one, and so are codes: 007, 1.50, +880
	// and 12E4. Java, which calculates 1.0E7, always writes a point. PostgreSQL takes it as it is too.
	CodePattern = `^(\+.*|-?0[0-9].*|[^.]*[eE].*|[^eE]*\.[^eE]*0)$`
	// exact is how many characters surely fit in what computers calculate with.
	exact = 15
)

var (
	number = regexp.MustCompile(Pattern)
	code   = regexp.MustCompile(CodePattern)
)

// Parse returns the number in a text, if it is one.
func Parse(text string) (float64, bool) {
	if len(text) > Max || !number.MatchString(text) {
		return 0, false
	}
	n, err := strconv.ParseFloat(text, 64)
	return n, err == nil
}

// IsCode reports whether a number is more likely a code. See CodePattern.
func IsCode(number string) bool { return code.MatchString(number) }

// IsAmount reports whether a text is a number whose value counts and not how it is written, so that
// 10000000 is the same as 1.0E7. Codes are not, nor are long numbers.
func IsAmount(text string) bool {
	_, ok := Parse(text)
	return ok && len(text) <= exact && !IsCode(text)
}

// Plain writes a number the way every program reads it, without losing a digit: 1.0E7 as 10000000, .5
// as 0.5 and +5 as 5.
func Plain(text string) string {
	if _, ok := Parse(text); !ok {
		return text
	}
	x, ok := new(big.Rat).SetString(text)
	if !ok {
		return text
	}
	mantissa, exponent, short := strings.Cut(strings.ToLower(text), "e")
	_, part, _ := strings.Cut(mantissa, ".")
	moved, _ := strconv.Atoi(exponent)
	out := x.FloatString(max(0, len(part)-moved))
	if short && strings.Contains(out, ".") {
		out = strings.TrimSuffix(strings.TrimRight(out, "0"), ".")
	}
	return out
}
