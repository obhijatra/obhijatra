// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package changes tells what is different from one version of the program to the next.
package changes

import (
	_ "embed"
	"strconv"
	"strings"
)

// text begins with the newest version. Each has a line "## 0.2.0, 5 March 2027" and then what is different for
// the people who use it. The release on GitHub shows the same text.
//
//go:embed CHANGES.md
var text string

// Entry is one version.
type Entry struct{ Version, Title, Text string }

// All returns every version, the newest first.
func All() []Entry { return read(text) }

func read(text string) []Entry {
	var out []Entry
	for _, part := range strings.Split("\n"+text, "\n## ")[1:] {
		title, body, _ := strings.Cut(part, "\n")
		version, _, _ := strings.Cut(title, ",")
		out = append(out, Entry{strings.TrimSpace(version), strings.TrimSpace(title), strings.TrimSpace(body)})
	}
	return out
}

// Between returns what came after one version, up to another and with it.
func Between(from, to string) []Entry { return between(All(), from, to) }

func between(all []Entry, from, to string) []Entry {
	var out []Entry
	for _, e := range all {
		if Compare(e.Version, from) > 0 && Compare(e.Version, to) <= 0 {
			out = append(out, e)
		}
	}
	return out
}

// Compare returns a number below, equal to or above 0 when a is older than, the same as or newer than b. A version
// with something after its numbers, such as 1.2.0-dev, comes before the one without.
func Compare(a, b string) int {
	na, ra := numbers(a)
	nb, rb := numbers(b)
	for i := range na {
		if na[i] != nb[i] {
			return na[i] - nb[i]
		}
	}
	switch {
	case ra == rb:
		return 0
	case ra == "":
		return 1
	case rb == "":
		return -1
	}
	return strings.Compare(ra, rb)
}

func numbers(v string) (out [3]int, rest string) {
	v, rest, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-")
	for i, part := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(part)
	}
	return out, rest
}
