// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
)

// packed is a schema for storage. Many questions can use one long list of choices; it is written
// once, and Uses says which fields it belongs to.
type packed struct {
	*plain
	Lists [][]Choice     `json:"lists,omitempty"`
	Uses  map[string]int `json:"uses,omitempty"`
}

// plain is Schema without its methods.
type plain Schema

// Pack returns the schema as JSON for storage. Reading it back into a Schema gives every field its
// choices again.
func (s *Schema) Pack() ([]byte, error) {
	out := packed{plain: new(plain), Uses: map[string]int{}}
	*out.plain = plain(*s)
	out.Fields = slices.Clone(s.Fields)
	seen := map[*Choice]int{}
	for i := range out.Fields {
		f := &out.Fields[i]
		if len(f.Choices) == 0 {
			continue
		}
		// Fields that share a list share its memory.
		n, ok := seen[&f.Choices[0]]
		if !ok {
			n = len(out.Lists)
			seen[&f.Choices[0]] = n
			out.Lists = append(out.Lists, f.Choices)
		}
		out.Uses[f.Path] = n
		f.Choices = nil
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads a schema written by Pack or by json.Marshal.
func (s *Schema) UnmarshalJSON(b []byte) error {
	in := packed{plain: new(plain)}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	for i := range in.Fields {
		f := &in.Fields[i]
		if n, ok := in.Uses[f.Path]; ok {
			if n < 0 || n >= len(in.Lists) {
				return errors.New("stored form is damaged")
			}
			f.Choices = in.Lists[n]
		}
	}
	*s = Schema(*in.plain)
	s.index = newIndex(s)
	return nil
}

// Within returns the schema with at most about max bytes of choices in total, for sending to a
// browser: the longest lists are left out first and their fields marked. The schema itself does not
// change.
func (s *Schema) Within(max int) *Schema {
	size := map[*Choice]int{}
	total := 0
	var order []int
	for i, f := range s.Fields {
		if len(f.Choices) == 0 {
			continue
		}
		first := &f.Choices[0]
		if size[first] == 0 {
			size[first] = bytesOf(f.Choices)
		}
		total += size[first]
		order = append(order, i)
	}
	if total <= max {
		return s
	}
	out := *s
	out.Fields = slices.Clone(s.Fields)
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(size[&s.Fields[b].Choices[0]], size[&s.Fields[a].Choices[0]])
	})
	for _, i := range order {
		if total <= max {
			break
		}
		total -= size[&s.Fields[i].Choices[0]]
		out.Fields[i].Choices, out.Fields[i].ChoicesCut = nil, true
	}
	return &out
}

func bytesOf(choices []Choice) int {
	n := 0
	for _, c := range choices {
		n += len(c.Value) + len(`{"value":"","label":{}},`)
		for l, w := range c.Label {
			n += len(l) + len(w) + len(`"":"",`)
		}
	}
	return n
}
