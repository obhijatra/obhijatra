// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// A new version of the program allows collectors more or less than the one before. Their devices must
// hear about it (contracts/osp-v1.md: a device whose person's rights changed starts again).
func TestUpgradeThatChangesAReadyMadeRole(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project := testkit.Project(t, s, "Water")
		rina, _ := testkit.Person(t, s, "Rina Das", "collector", project)
		karim, _ := testkit.Person(t, s, "Karim Ali", "supervisor", project)
		// marks returns how often a person's devices were told to start again, and the entries about it.
		marks := func(s *site.Site, account string) (version, changes, entries int) {
			t.Helper()
			err := s.DB.Read(t.Context(), func(tx *store.Tx) error {
				return tx.Row(`SELECT (SELECT perm_version FROM accounts WHERE id = ?),
					(SELECT COUNT(*) FROM changes WHERE kind = 'account' AND object_id = ? AND account_id = ?),
					(SELECT COUNT(*) FROM audit_log WHERE action = 'role.saved' AND actor_kind = 'system' AND object_id = 'collector')`,
					[]any{account, account, account}, &version, &changes, &entries)
			})
			if err != nil {
				t.Fatal(err)
			}
			return version, changes, entries
		}
		// start opens the server again, after an earlier version that had these rights for collectors.
		start := func(s *site.Site, caps ...authz.Cap) *site.Site {
			t.Helper()
			err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
				r, err := tx.Role("collector")
				if err != nil {
					return err
				}
				r.Caps = caps
				return tx.PutRole(r)
			})
			if err != nil {
				t.Fatal(err)
			}
			_ = s.Close()
			again, _, err := reopen(t, s.Config)
			if err != nil {
				t.Fatal(err)
			}
			return again
		}

		s = start(s, authz.SubmissionCreate, authz.ProjectRead)
		if v, c, e := marks(s, rina.ID); v != 1 || c != 0 || e != 0 {
			t.Errorf("only the order differed, and Rina has version %d, %d changes, %d entries", v, c, e)
		}
		s = start(s, authz.ProjectRead)
		if v, c, e := marks(s, rina.ID); v != 2 || c != 1 || e != 1 {
			t.Errorf("Rina may do more, and has version %d, %d changes, %d entries", v, c, e)
		}
		s = start(s, authz.ProjectRead, authz.SubmissionCreate, authz.SubmissionRead)
		if v, c, e := marks(s, rina.ID); v != 3 || c != 1 || e != 2 {
			t.Errorf("Rina may do less, and has version %d, %d changes, %d entries", v, c, e)
		}
		if v, c, _ := marks(s, karim.ID); v != 1 || c != 0 {
			t.Errorf("Karim has another role, and has version %d, %d changes", v, c)
		}
	})
}
