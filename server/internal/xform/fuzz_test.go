// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

func seedForms(f *testing.F) [][]byte {
	f.Helper()
	names, err := filepath.Glob("testdata/*.xml")
	if err != nil || len(names) == 0 {
		f.Fatal("no forms", err)
	}
	var out [][]byte
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err != nil {
			f.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

func FuzzParse(f *testing.F) {
	for _, b := range seedForms(f) {
		f.Add(b)
	}
	f.Add([]byte(form(`<bind nodeset="/f/a" type="int"/>`, `<f id="f"><a/><r><b/></r><r><b/></r></f>`, `<select1 ref="/f/a"><item><value>1</value></item></select1><repeat nodeset="/f/r"/>`)))
	f.Fuzz(func(t *testing.T, b []byte) {
		s, err := Parse(b)
		if err != nil {
			if !errors.Is(err, ErrForm) {
				t.Fatalf("not a refusal: %v", err)
			}
			return
		}
		seen := map[string]bool{}
		for _, x := range s.Fields {
			if x.Path == "" || seen[x.Path] || !seen[parent(x.Path)] && parent(x.Path) != "" {
				t.Fatalf("field %q is out of place", x.Path)
			}
			seen[x.Path] = true
		}
		p, err := s.Pack()
		if err != nil {
			t.Fatal(err)
		}
		var back Schema
		if err := json.Unmarshal(p, &back); err != nil {
			t.Fatal(err)
		}
		if c := Compare(s, &back); len(c) != 0 {
			t.Fatalf("storage changed the form: %+v", c)
		}
	})
}

func FuzzRead(f *testing.F) {
	var forms []*Schema
	for _, b := range seedForms(f) {
		s, err := Parse(b)
		if err != nil {
			f.Fatal(err)
		}
		forms = append(forms, s)
	}
	f.Add([]byte(visit))
	f.Add([]byte(`<data id="lists" version="3"><member><body><age>x</age></body><meta><entity id="p" create="1"><label>L</label></entity></meta></member><meta><instanceID>uuid:1</instanceID></meta></data>`))
	f.Add([]byte(`<data id="water" version="7"><place>1 2 3 4</place><tests><salt>low</salt></tests><odd/><meta><instanceID>uuid:1</instanceID></meta></data>`))
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, s := range forms {
			r, err := s.Read(b)
			if err != nil {
				if !errors.Is(err, ErrRecord) {
					t.Fatalf("not a refusal: %v", err)
				}
				continue
			}
			j, err := json.Marshal(r.Data)
			if err != nil || !json.Valid(j) || !utf8.Valid(j) {
				t.Fatalf("data is not JSON: %v", err)
			}
			if r.Instance == "" || r.FormID != s.ID {
				t.Fatal("a record without its identity was read")
			}
		}
	})
}
