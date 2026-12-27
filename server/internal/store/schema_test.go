// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var errUndo = errors.New("undo")

// try runs fn in a transaction that is always undone.
func try(t *testing.T, s *site.Site, fn func(tx *store.Tx) error) {
	t.Helper()
	err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return errUndo
	})
	if !errors.Is(err, errUndo) {
		t.Fatal(err)
	}
}

// addRecords adds a form with one version and a record for each time given; a negative time makes a
// deleted record.
func addRecords(tx *store.Tx, project string, received ...int64) error {
	form, version, json := id.New(), id.New(), tx.Kind().JSONParam()
	_, err := tx.Exec(`INSERT INTO forms (id, project_id, xml_form_id, name, settings, encryption, created_at, updated_at)
		VALUES (?, ?, ?, 'Visit', `+json+`, `+json+`, 0, 0)`, form, project, form, "{}", "{}")
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO form_versions (id, form_id, version, state, title, xform_sha256, xform_size, schema, converter, created_at, updated_at)
		VALUES (?, ?, '1', 'published', 'Visit', '', 0, `+json+`, `+json+`, 0, 0)`, version, form, "{}", "{}")
	if err != nil {
		return err
	}
	for _, at := range received {
		var deleted any
		if at < 0 {
			at, deleted = -at, 1
		}
		record := id.New()
		_, err := tx.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, source, received_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, 'web', ?, ?, ?)`, record, project, form, version, record, record, at, at, deleted)
		if err != nil {
			return err
		}
	}
	return nil
}

func TestProjectCounts(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		water, schools := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		try(t, s, func(tx *store.Tx) error {
			if err := errors.Join(addRecords(tx, water, 5, 9, 7, -20), addRecords(tx, water)); err != nil {
				return err
			}
			// Put aside, so in no list until somebody decides, and those of a form that is gone.
			if err := errors.Join(addRecords(tx, water, 30), addRecords(tx, water, 40)); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE submissions SET quarantine = 'revoked' WHERE received_at = 30`); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE forms SET deleted_at = 1 WHERE id = (SELECT form_id FROM submissions WHERE received_at = 40)`); err != nil {
				return err
			}
			ps, err := tx.Projects(nil, true)
			if err != nil {
				return err
			}
			if err := tx.CountProjects(ps); err != nil {
				return err
			}
			if len(ps) != 2 || ps[0].ID != schools || ps[1].ID != water {
				t.Fatalf("%+v", ps)
			}
			if p := ps[0]; p.Forms != 0 || p.Submissions != 0 || p.LastAt != 0 {
				t.Errorf("empty project: %+v", p)
			}
			if p := ps[1]; p.Forms != 3 || p.Submissions != 3 || p.LastAt != 9 {
				t.Errorf("project with records: %+v", p)
			}
			return nil
		})
	})
}

// What every request asks must not depend on how many records there are, so it must work without the
// table that holds them.
func TestRequestsDoNotReadRecords(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project := testkit.Project(t, s, "Water")
		a, _ := testkit.Person(t, s, "Rina Das", "project-manager", project)
		try(t, s, func(tx *store.Tx) error {
			err := tx.CreateSession(store.Session{Hash: "h", Account: a.ID})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`ALTER TABLE submissions RENAME TO away`); err != nil {
				return err
			}
			if _, err := tx.Session("h"); err != nil {
				t.Error("session:", err)
			}
			if a, err = tx.Account(a.ID); err != nil {
				t.Error("account:", err)
			}
			if _, err := tx.Principal(a, 1); err != nil {
				t.Error("rights:", err)
			}
			if p, err := tx.Project(project); err != nil || p.Name != "Water" {
				t.Error("project:", err)
			}
			if _, err := tx.Projects([]string{project}, false); err != nil {
				t.Error("projects:", err)
			}
			return nil
		})
	})
}

func TestIndexesForLargeTables(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		projects := make([]string, 10)
		for i := range projects {
			projects[i] = testkit.Project(t, s, fmt.Sprintf("Water %d", i))
		}
		try(t, s, func(tx *store.Tx) error {
			// Enough records of several projects that the database has a reason to choose an index.
			for _, p := range projects {
				if err := addRecords(tx, p, slices.Repeat([]int64{5}, 100)...); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`ANALYZE`); err != nil {
				return err
			}
			if tx.Kind() == store.Postgres {
				// PostgreSQL reads a small table whole whatever indexes there are.
				if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
					return err
				}
			}
			for query, index := range map[string]string{
				`SELECT COUNT(*), MAX(received_at) FROM submissions WHERE project_id = 'x' AND deleted_at IS NULL`: "submissions_project",
				`SELECT 1 FROM submissions WHERE version_id = 'x'`:                                                 "submissions_version",
				`SELECT 1 FROM package_blobs WHERE sha256 = 'x'`:                                                   "package_blobs_sha",
				`SELECT SUM(have) FROM package_blobs WHERE device_id = 'x' AND have > 0`:                           "package_blobs_have",
				`SELECT * FROM audit_log WHERE object_id = 'x' ORDER BY seq DESC LIMIT 50`:                         "audit_log_object",
				`SELECT * FROM audit_log WHERE actor_id = 'x' ORDER BY seq DESC LIMIT 50`:                          "audit_log_actor",
				`SELECT * FROM audit_log WHERE project_id = 'x' ORDER BY seq DESC LIMIT 50`:                        "audit_log_project",
			} {
				plan, err := planOf(tx, query)
				if err != nil {
					return err
				}
				if !strings.Contains(plan, index) || strings.Contains(strings.ToUpper(plan), "SORT") || strings.Contains(plan, "TEMP B-TREE") {
					t.Errorf("%s\ndoes not use %s:\n%s", query, index, plan)
				}
			}
			return nil
		})
	})
}

// PostgreSQL can make a plan while a list is empty and keep to it when a record has just filled the list. Going
// through the whole list for each row then would keep everybody else waiting.
func TestRowsAreFoundByTheirIDInAnEmptyList(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		try(t, s, func(tx *store.Tx) error {
			if tx.Kind() == store.Postgres {
				if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
					return err
				}
			}
			plan, err := planOf(tx, `SELECT * FROM entities e WHERE e.list_id = 'x' AND e.entity_id IN ('y')`)
			if !strings.Contains(plan, "entities_row") {
				t.Errorf("goes through the list:\n%s", plan)
			}
			return err
		})
	})
}

// planOf returns how the database means to carry out a query.
func planOf(tx *store.Tx, query string, args ...any) (string, error) {
	explain := "EXPLAIN QUERY PLAN "
	if tx.Kind() == store.Postgres {
		explain = "EXPLAIN "
	}
	var plan strings.Builder
	err := tx.Rows(explain+query, args, func(scan func(...any) error) error {
		var line string
		var err error
		if tx.Kind() == store.Postgres {
			err = scan(&line)
		} else {
			var skip int
			err = scan(&skip, &skip, &skip, &line)
		}
		plan.WriteString(line + "\n")
		return err
	})
	return plan.String(), err
}

func TestTeamOfAProject(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		water, schools := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		rina, _ := testkit.Person(t, s, "Rina Das", "collector", water)
		testkit.Person(t, s, "Karim Ali", "collector", schools)
		amina, _ := testkit.Person(t, s, "Amina Khatun", "collector", water)
		try(t, s, func(tx *store.Tx) error {
			// Two roles in one project, and still one person.
			err := tx.CreateGrant(store.Grant{ID: id.New(), Account: rina.ID, Project: water, Role: "project-manager", Rows: authz.AllRows})
			if err != nil {
				return err
			}
			team, err := tx.Accounts(water)
			if err != nil {
				return err
			}
			if len(team) != 2 || team[0].ID != amina.ID || team[1].ID != rina.ID {
				t.Errorf("%+v", team)
			}
			// Going through all people and looking each up among all grants takes four times as long for
			// twice the team.
			plan, err := planOf(tx, `SELECT a.name FROM accounts a`+store.InProject, water)
			if tx.Kind() == store.SQLite && strings.Contains(plan, "SCAN a") {
				t.Errorf("the plan goes through everyone:\n%s", plan)
			}
			return err
		})
	})
}

// The letter য় is kept as one sign that stands behind the whole alphabet, but রায়হান belongs between রানা and রাশেদ.
func TestNamesInTheOrderOfTheAlphabet(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		water := testkit.Project(t, s, "Water")
		want := []string{"রানা", "রা\u09dfহান", "রাশেদ"}
		for _, name := range []string{want[2], want[1], want[0]} {
			testkit.Person(t, s, name, "collector", water)
		}
		try(t, s, func(tx *store.Tx) error {
			team, err := tx.Accounts(water)
			var got []string
			for _, a := range team {
				got = append(got, a.Name)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%q", got)
			}
			return err
		})
	})
}

// contracts/osp-v1.md, reason same_instance: an end-to-end encrypted record that was sealed again is
// kept next to the first. Any other second record with one instance ID is a mistake of the program.
func TestTwoRecordsWithOneInstance(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project := testkit.Project(t, s, "Water")
		add := func(tx *store.Tx, duplicates ...int) error {
			if err := addRecords(tx, project, make([]int64, len(duplicates))...); err != nil {
				return err
			}
			var records []string
			err := tx.Rows(`SELECT id FROM submissions`, nil, func(scan func(...any) error) error {
				var id string
				err := scan(&id)
				records = append(records, id)
				return err
			})
			for i, d := range duplicates {
				if err == nil {
					_, err = tx.Exec(`INSERT INTO submission_revisions (submission_id, rev, form_id, instance_id, version_id, content, content_sha256, flags, source, duplicate, created_at)
						SELECT id, 1, form_id, 'uuid:1', version_id, ?, '', `+tx.Kind().JSONParam()+`, 'device', ?, 0 FROM submissions WHERE id = ?`, []byte{byte(i)}, "[]", d, records[i])
				}
			}
			return err
		}
		try(t, s, func(tx *store.Tx) error { return add(tx, 0, 1, 1) })
		err := s.DB.Write(t.Context(), func(tx *store.Tx) error { return add(tx, 0, 0) })
		if !errors.Is(err, store.ErrConflict) {
			t.Errorf("two first records with one instance ID: %v", err)
		}
	})
}

func TestWorkbookComesBackAsItWas(t *testing.T) {
	const workbook = `{"type":"text","name":"q1","label::English (en)":"b","n":1e2,"dot":41.50}`
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project := testkit.Project(t, s, "Water")
		try(t, s, func(tx *store.Tx) error {
			if err := addRecords(tx, project); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE form_versions SET workbook = ?`, workbook); err != nil {
				return err
			}
			var got string
			err := tx.Row(`SELECT workbook FROM form_versions`, nil, &got)
			if got != workbook {
				t.Errorf("got %s", got)
			}
			return err
		})
	})
}

func TestReadyMadeRoleWithATakenName(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx := context.Background()
		put := func(r store.Role) error {
			return s.DB.Write(ctx, func(tx *store.Tx) error { return tx.PutRole(r) })
		}
		own := store.Role{ID: id.New(), Scope: "project", Name: "Live session host", Caps: []authz.Cap{authz.ProjectRead}}
		if err := put(own); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("an own role took the name of a ready-made one: %v", err)
		}
		// As if the ready-made role came with a later version of the program.
		err := s.DB.Write(ctx, func(tx *store.Tx) error {
			_, err := tx.Exec(`DELETE FROM roles WHERE id = 'live-host'`)
			return err
		})
		if err := errors.Join(err, put(own), s.Close()); err != nil {
			t.Fatal(err)
		}
		again, err := site.Open(ctx, s.Config)
		if err != nil {
			t.Fatal("the server does not start:", err)
		}
		s = again
		defer s.Close()
		names := 0
		err = s.DB.Read(ctx, func(tx *store.Tx) error {
			rs, err := tx.Roles()
			for _, r := range rs {
				if r.Name == own.Name {
					names++
				}
			}
			return err
		})
		if err != nil || names != 2 {
			t.Fatal(names, err)
		}
		own.Caps = append(own.Caps, authz.FormRead)
		if err := put(own); err != nil {
			t.Fatal("the own role can no longer be changed:", err)
		}
		second := own
		second.ID, second.Name = id.New(), "Checker"
		if err := put(second); err != nil {
			t.Fatal(err)
		}
		second.ID = id.New()
		if err := put(second); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("two own roles with one name: %v", err)
		}
	})
}
