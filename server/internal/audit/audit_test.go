// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestChangesToTheLogShow(t *testing.T) {
	for name, tamper := range map[string]string{
		"":                  ``,
		"detail changed":    `UPDATE audit_log SET details = '{"n":9}' WHERE seq = 3`,
		"entry removed":     `DELETE FROM audit_log WHERE seq = 3`,
		"last removed":      `DELETE FROM audit_log WHERE seq = 5`,
		"time changed":      `UPDATE audit_log SET at = at + 1 WHERE seq = 1`,
		"actor moved":       `UPDATE audit_log SET actor_id = 'someone' WHERE seq = 4`,
		"everything erased": `DELETE FROM audit_log`,
	} {
		t.Run(name, func(t *testing.T) {
			testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
				ctx := context.Background()
				for i := range 5 {
					err := s.DB.Write(ctx, func(tx *store.Tx) error {
						return audit.Append(tx, s.Clock.Ms(), authz.System, audit.Event{Action: "test", Details: map[string]any{"n": i}})
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				if tamper != "" {
					if err := s.DB.Write(ctx, func(tx *store.Tx) error { _, err := tx.Exec(tamper); return err }); err != nil {
						t.Fatal(err)
					}
				}
				err := s.DB.Read(ctx, func(tx *store.Tx) error { _, err := audit.Verify(tx); return err })
				if (err != nil) != (tamper != "") || err != nil && !errors.Is(err, audit.ErrBroken) {
					t.Fatalf("got %v", err)
				}
			})
		})
	}
}
