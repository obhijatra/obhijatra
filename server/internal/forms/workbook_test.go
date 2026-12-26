// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var workbooks = map[string]bool{
	`{}`:                                  true,
	` {"a":[1,-2.5,1e10,2E-3,true,null]}`: true,
	`{"a\"b\\":"\u0061 \ud83d\ude00 \\u0000 কখ","\/":""}`:               true,
	`{"a":` + strings.Repeat("[", 99) + strings.Repeat("]", 99) + `}`:   true,
	`{"a":` + strings.Repeat("[", 100) + strings.Repeat("]", 100) + `}`: false,
	`{"a":1e400000}`:                           false,
	`{"a":1e-400000}`:                          false,
	`{"a":0E+00400000}`:                        false,
	`{"a":1` + strings.Repeat("0", 1000):       false,
	`{"a":1` + strings.Repeat("0", 1000) + `}`: false,
	`{"\u0000":1}`:                             false,
	`{"a":"\ud83d"}`:                           false,
	`{"a":"\ud83dxxxxxx"}`:                     false,
	`{"a":"\ud83d\n"}`:                         false,
	`{"a":"\ude00"}`:                           false,
	`{"a":"` + "\xff" + `"}`:                   false,
	`{"a":1} {}`:                               false,
	`[1]`:                                      false,
	`"{}"`:                                     false,
	``:                                         false,
}

func TestStorableObject(t *testing.T) {
	for in, want := range workbooks {
		if got := storableObject([]byte(in)); got != want {
			t.Errorf("%.80q: %v", in, got)
		}
	}
	// What passes must really fit into both databases.
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		for in, ok := range workbooks {
			if !ok {
				continue
			}
			cast := "?"
			if s.DB.Kind() == store.Postgres {
				cast = "?::jsonb"
			}
			err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
				var out string
				return tx.Row(`SELECT CAST(`+cast+` AS TEXT)`, []any{in}, &out)
			})
			if err != nil {
				t.Errorf("%.80q: %v", in, err)
			}
		}
	})
}

func FuzzStorableObject(f *testing.F) {
	for in := range workbooks {
		f.Add([]byte(in))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if storableObject(b) && !json.Valid(b) {
			t.Error("not JSON")
		}
	})
}
