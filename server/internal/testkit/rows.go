// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package testkit

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Rows returns every row of a database as text, by table and in order. The same content gives the same text on
// SQLite and on PostgreSQL, which keeps JSON in an order of its own.
func Rows(t testing.TB, db *store.DB) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := db.Read(t.Context(), func(tx *store.Tx) error {
		tables, err := tx.Tables()
		if err != nil {
			return err
		}
		for _, table := range tables {
			err := tx.Copy(table, func(row []any) error {
				said := map[string]any{}
				for i, v := range row {
					if s, ok := v.(string); ok && strings.ContainsAny(s[:min(1, len(s))], "{[") {
						var doc any
						if json.Unmarshal([]byte(s), &doc) == nil {
							v = doc
						}
					}
					said[table.Columns[i]] = v
				}
				b, err := json.Marshal(said)
				out[table.Name] = append(out[table.Name], string(b))
				return err
			})
			if err != nil {
				return err
			}
			slices.Sort(out[table.Name])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
