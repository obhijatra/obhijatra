// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package numeral

import (
	"math"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]float64{
		"41": 41, "-3.5": -3.5, "007": 7, "10.250": 10.25, "+5": 5, ".5": .5, "-.5": -.5, "5.": 5, "1.0E7": 1e7, "1.23456785E7": 12345678.5, "5.0E-4": 5e-4, "1e+007": 1e7, "-0": 0,
		strings.Repeat("9", Max): 1e100, "1e99": 1e99,
	} {
		if n, ok := Parse(text); !ok || n != want {
			t.Errorf("%q: %v %v, want %v", text, n, ok, want)
		}
	}
	for _, text := range []string{"", " 1", "1 ", "1\n", ".", "-", "+", "e5", "1e", "1e5.5", "1,5", "1.2.3", "--1", "0x1p4", "1_000", "NaN", "Inf", "-Infinity", "2026-12-26", "017-5551", "৪১",
		"1.0E308", "5.0E-324", "1e999999999", strings.Repeat("9", Max+1), "1." + strings.Repeat("0", 17_000)} {
		if n, ok := Parse(text); ok {
			t.Errorf("%.40q is %v", text, n)
		}
	}
	if n, _ := Parse(strings.Repeat("9", Max-3) + "e99"); math.IsInf(n, 0) {
		t.Error("the largest number does not fit")
	}
}

func TestIsAmount(t *testing.T) {
	for text, want := range map[string]bool{
		"0": true, "7": true, "-3.5": true, ".5": true, "5.": true, "0.5": true, "100": true, "1.0E7": true, "5.0E-4": true, "-0": true, "123456789012345": true,
		"007": false, "-05": false, "00": false, "1.50": false, "7.0": false, "+5": false, "12E4": false, "1e7": false, "1234567890123456": false, "": false, "many": false,
	} {
		if IsAmount(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
}

func TestPlain(t *testing.T) {
	for text, want := range map[string]string{
		"1.0E7": "10000000", "1.23456785E7": "12345678.5", "5.0E-4": "0.0005", "-5.0e-4": "-0.0005", ".5": "0.5", "5.": "5", "+6000000.50": "6000000.50", "7": "7", "1.2E1": "12", "1.20": "1.20",
		"+1234567890123456789012345.123456789": "1234567890123456789012345.123456789", "1e99": "1" + strings.Repeat("0", 99), "0E0": "0", "many": "many", "1e999999999": "1e999999999",
	} {
		if got := Plain(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
