// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/numeral"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
)

// convert turns an answer into its JSON value (section 3 of the profile). An answer that does not
// fit its type comes back as the text it is, with ok false. text is not empty. Typed text is composed,
// because the same word can be typed in two ways that look alike; codes and names of files are not.
func convert(kind, text string) (v any, ok bool) {
	t := strings.TrimSpace(text)
	switch kind {
	case "int":
		if n, ok := whole(t); ok {
			return n, true
		}
	case "decimal":
		if _, ok := numeral.Parse(t); ok {
			return t, true
		}
	case "boolean":
		if t == "true" || t == "false" || t == "1" || t == "0" {
			return t, true
		}
	case "date":
		if dateText.MatchString(t) && realDate(t) {
			return t, true
		}
	case "time":
		if timeText.MatchString(t) {
			return t, true
		}
	case "dateTime":
		if day, clock, found := strings.Cut(t, "T"); found && len(day) == 10 && dateText.MatchString(day) && realDate(day) && timeText.MatchString(clock) {
			return t, true
		}
	case "geopoint":
		if p, ok := point(t); ok {
			return p, true
		}
	case "geotrace":
		if ps, ok := points(t, 2); ok {
			return ps, true
		}
	case "geoshape":
		if ps, ok := points(t, 3); ok {
			return ps, true
		}
	case "select", "rank":
		out := []any{}
		for _, one := range strings.Fields(t) {
			out = append(out, one)
		}
		return out, true
	case "select1", "binary", "barcode":
		return t, true
	default:
		// Spaces around a typed answer are part of it.
		return spelling.Kept(text), true
	}
	return spelling.Kept(text), false
}

var (
	wholeText   = regexp.MustCompile(`^[+-]?[0-9]+$`)
	dateText    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(Z|[+-][0-9]{2}:[0-9]{2})?$`)
	timeText    = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9](\.[0-9]+)?)?(Z|[+-][0-9]{2}(:?[0-9]{2})?)?$`)
	numberParts = regexp.MustCompile(`^([+-]?)([0-9]*)(?:\.([0-9]*))?(.*)$`)
)

// maxWhole is the largest whole number that browsers and spreadsheets keep exactly.
const maxWhole = 1<<53 - 1

func whole(t string) (json.Number, bool) {
	if !wholeText.MatchString(t) {
		return "", false
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n > maxWhole || n < -maxWhole {
		return "", false
	}
	return json.Number(strconv.FormatInt(n, 10)), true
}

func wholeNumber(v any) int64 {
	n, _ := v.(json.Number)
	i, _ := n.Int64()
	return i
}

func realDate(t string) bool {
	_, err := time.Parse(time.DateOnly, t[:10])
	return err == nil
}

// number writes a decimal as JSON allows it, digit for digit: .5 becomes 0.5 and 5. becomes 5.
func number(t string) (json.Number, bool) {
	if _, ok := numeral.Parse(t); !ok || len(t) > 40 {
		return "", false
	}
	m := numberParts.FindStringSubmatch(t)
	units := strings.TrimLeft(m[2], "0")
	if units == "" {
		units = "0"
	}
	out := units
	if m[3] != "" {
		out += "." + m[3]
	}
	if m[1] == "-" {
		out = "-" + out
	}
	return json.Number(out + m[4]), true
}

// point reads "latitude longitude altitude accuracy"; the last two may be missing.
func point(t string) (map[string]any, bool) {
	parts := strings.Fields(t)
	if len(parts) < 2 || len(parts) > 4 {
		return nil, false
	}
	out := map[string]any{}
	for i, name := range []string{"lat", "lon", "alt", "acc"}[:len(parts)] {
		n, ok := number(parts[i])
		if !ok {
			return nil, false
		}
		if limit := []float64{90, 180}; i < 2 {
			if f, _ := n.Float64(); f > limit[i] || f < -limit[i] {
				return nil, false
			}
		}
		out[name] = n
	}
	return out, true
}

// points reads points separated by semicolons; one more semicolon may stand at the end.
func points(t string, least int) ([]any, bool) {
	out := []any{}
	for _, one := range strings.Split(strings.TrimRight(t, "; \t\r\n"), ";") {
		p, ok := point(one)
		if !ok {
			return nil, false
		}
		out = append(out, p)
	}
	return out, len(out) >= least
}
