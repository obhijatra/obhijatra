// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func write(t *testing.T, s *site.Site, fn func(*store.Tx) error) {
	t.Helper()
	if err := s.DB.Write(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

func hash(n int) string { return fmt.Sprintf("%064x", n) }

func addForm(t *testing.T, s *site.Site, project, xmlID string) store.Form {
	t.Helper()
	f := store.Form{ID: id.New(), Project: project, XMLFormID: xmlID, Name: "Form " + xmlID, Status: "draft", Access: "project",
		Settings: json.RawMessage(`{"auto_send":true}`), Encryption: store.FormEncryption{Mode: "sealed"}, CreatedAt: 5, UpdatedAt: 5}
	write(t, s, func(tx *store.Tx) error { return tx.CreateForm(f) })
	return f
}

func addDraft(t *testing.T, s *site.Site, form, version string, xform, source string) store.FormVersion {
	t.Helper()
	v := store.FormVersion{ID: id.New(), Form: form, Version: version, Title: "T", XFormSHA: xform, XFormSize: 9, SourceSHA: source,
		Schema: json.RawMessage(`{"id":"x"}`), Converter: json.RawMessage(`{}`), CreatedAt: 6, UpdatedAt: 6}
	write(t, s, func(tx *store.Tx) error { return tx.CreateDraft(v) })
	return v
}

func publish(t *testing.T, s *site.Site, f store.Form, version string) {
	t.Helper()
	write(t, s, func(tx *store.Tx) error {
		if err := tx.PublishDraft(version, "first", 7, ""); err != nil {
			return err
		}
		f.CurrentVersion, f.Status = version, "open"
		return tx.UpdateForm(f)
	})
}

func addSubmission(t *testing.T, s *site.Site, project, form, version string, at int64) string {
	t.Helper()
	sub := id.New()
	write(t, s, func(tx *store.Tx) error {
		_, err := tx.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, source, received_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 1, 'device', ?, ?)`,
			sub, project, form, version, sub, sub, at, at)
		return err
	})
	return sub
}

func TestPublishedVersionsCannotChange(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx := context.Background()
		p := testkit.Project(t, s, "Water")
		f := addForm(t, s, p, "a")
		v := addDraft(t, s, f.ID, "1", hash(1), hash(2))
		files := []store.FormFile{{Name: "b.csv", Type: "text/csv", SHA: hash(3), Size: 4}, {Name: "a.csv", Type: "text/csv", List: "l1"}}
		write(t, s, func(tx *store.Tx) error { return tx.SetDraftFiles(v.ID, files) })
		second := v
		second.ID = id.New()
		if err := s.DB.Write(ctx, func(tx *store.Tx) error { return tx.CreateDraft(second) }); !errors.Is(err, store.ErrConflict) {
			t.Errorf("two drafts: %v", err)
		}
		publish(t, s, f, v.ID)
		v.Title = "Changed"
		for name, change := range map[string]func(*store.Tx) error{
			"update":  func(tx *store.Tx) error { return tx.UpdateDraft(v) },
			"files":   func(tx *store.Tx) error { return tx.SetDraftFiles(v.ID, nil) },
			"delete":  func(tx *store.Tx) error { return tx.DeleteDraft(v.ID) },
			"publish": func(tx *store.Tx) error { return tx.PublishDraft(v.ID, "again", 9, "") },
		} {
			if err := s.DB.Write(ctx, change); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("%s: %v", name, err)
			}
		}
		write(t, s, func(tx *store.Tx) error {
			got, err := tx.FormVersion(v.ID)
			if err != nil || got.Title != "T" || got.State != "published" || got.Notes != "first" || got.PublishedAt != 7 || got.SourceSHA != hash(2) {
				t.Errorf("%+v %v", got, err)
			}
			have, err := tx.FormFiles(v.ID)
			if !slices.Equal(have, []store.FormFile{files[1], files[0]}) {
				t.Errorf("%+v", have)
			}
			return err
		})
		// The same version text again, as a new draft of the same form.
		again := addDraft(t, s, f.ID, "1", hash(1), "")
		if err := s.DB.Write(ctx, func(tx *store.Tx) error { return tx.PublishDraft(again.ID, "", 9, "") }); !errors.Is(err, store.ErrConflict) {
			t.Errorf("same version text: %v", err)
		}
	})
}

func TestFormLists(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx := context.Background()
		p, other := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		b, a := addForm(t, s, p, "b"), addForm(t, s, p, "a")
		addForm(t, s, other, "a")
		if err := s.DB.Write(ctx, func(tx *store.Tx) error {
			f := a
			f.ID = id.New()
			return tx.CreateForm(f)
		}); !errors.Is(err, store.ErrConflict) {
			t.Errorf("a form ID used twice in a project: %v", err)
		}
		v := addDraft(t, s, a.ID, "1", hash(1), "")
		publish(t, s, a, v.ID)
		d := addDraft(t, s, a.ID, "2", hash(1), "")
		addSubmission(t, s, p, a.ID, v.ID, 100)
		gone := addSubmission(t, s, p, a.ID, v.ID, 200)
		aside := addSubmission(t, s, p, a.ID, v.ID, 300)
		var people []string
		for i := range 3 {
			who, _ := testkit.Person(t, s, fmt.Sprintf("Person %d", i), "collector", p)
			people = append(people, who.ID)
		}
		write(t, s, func(tx *store.Tx) error {
			if _, err := tx.Exec(`UPDATE submissions SET deleted_at = 1 WHERE id = ?`, gone); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE submissions SET quarantine = 'revoked' WHERE id = ?`, aside); err != nil {
				return err
			}
			return tx.SetFormPeople(a.ID, people)
		})
		write(t, s, func(tx *store.Tx) error {
			fs, err := tx.FormSummaries(p)
			if err != nil || len(fs) != 2 || fs[0].ID != a.ID || fs[1].ID != b.ID {
				t.Fatalf("%+v %v", fs, err)
			}
			if f := fs[0]; f.Version != "1" || f.PublishedAt != 7 || f.Draft != d.ID || f.DraftVersion != "2" || f.People != 3 || f.Records != 1 || f.LastAt != 100 || f.Kept != 3 {
				t.Errorf("%+v", f)
			}
			if used, err := tx.FormHasRecords(b.ID); used || err != nil {
				t.Error("a form without records has some", err)
			}
			if n, err := tx.CountTeam(p, append(people, id.New())); n != 3 || err != nil {
				t.Error(n, err)
			}
			if n, err := tx.CountTeam(other, people); n != 0 || err != nil {
				t.Error(n, err)
			}
			return tx.DeleteForm(b.ID, 9)
		})
		write(t, s, func(tx *store.Tx) error {
			if _, err := tx.Form(b.ID); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("a deleted form is still there: %v", err)
			}
			if _, err := tx.FormSummary(b.ID); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("a deleted form is still listed: %v", err)
			}
			_, err := tx.Exec(`UPDATE projects SET deleted_at = 1 WHERE id = ?`, p)
			return err
		})
		write(t, s, func(tx *store.Tx) error {
			if _, err := tx.Form(a.ID); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("a form of a deleted project is still there: %v", err)
			}
			return nil
		})
		addForm(t, s, other, "b")
	})
}

func TestLongFormLists(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p := testkit.Project(t, s, "Water")
		f := addForm(t, s, p, "a")
		var people []string
		write(t, s, func(tx *store.Tx) error {
			for i := range 1001 {
				a := store.Account{ID: id.New(), Name: fmt.Sprintf("P %04d", i), Status: "active", Language: "en"}
				if err := tx.CreateAccount(a); err != nil {
					return err
				}
				people = append(people, a.ID)
			}
			return tx.SetFormPeople(f.ID, people)
		})
		write(t, s, func(tx *store.Tx) error {
			got, err := tx.FormPeople(f.ID)
			if len(got) != 1001 || got[1000].Name != "P 1000" {
				t.Error(len(got))
			}
			return err
		})
	})
}

// TestBlobRefsAreComplete finds columns that look like they name a stored file. If this fails after
// you added a table, add the column to blobRefs, or here if it is a hash of something else.
func TestBlobRefsAreComplete(t *testing.T) {
	notFiles := []string{"blobs.sha256", "form_uploads.sha256", "submission_revisions.content_sha256", "submission_tombstones.content_sha256", "packages.manifest_sha256",
		"submission_files_wanted.size", "submission_files_wanted.sha256"}
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		q := `SELECT m.name || '.' || c.name FROM sqlite_master m JOIN pragma_table_info(m.name) c WHERE m.type = 'table'`
		if s.DB.Kind() == store.Postgres {
			q = `SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'public'`
		}
		seen := 0
		write(t, s, func(tx *store.Tx) error {
			return tx.Rows(q, nil, func(scan func(...any) error) error {
				var c string
				if err := scan(&c); err != nil {
					return err
				}
				name := strings.TrimPrefix(c, "live_shares.") // "shares" holds "sha"
				if !strings.Contains(name, "sha") && !strings.Contains(name, "blob") || strings.HasPrefix(c, "package_blobs.") && c != "package_blobs.sha256" {
					return nil
				}
				if slices.Contains(store.BlobRefs(), c) {
					seen++
				} else if !slices.Contains(notFiles, c) && !slices.Contains([]string{"blobs.size", "blobs.created_at", "blobs.unused_since"}, c) {
					t.Errorf("%s may name a stored file that nothing protects", c)
				}
				return nil
			})
		})
		if seen != len(store.BlobRefs()) {
			t.Errorf("%d of %d columns exist", seen, len(store.BlobRefs()))
		}
	})
}

func TestUnusedUploadsKeepWhatIsUsed(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p, other := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		f := addForm(t, s, p, "a")
		v := addDraft(t, s, f.ID, "1", hash(1), hash(2))
		sub := addSubmission(t, s, p, f.ID, v.ID, 5)
		write(t, s, func(tx *store.Tx) error {
			for i := 1; i <= 9; i++ {
				if err := tx.AddFormUpload(p, hash(i), int64(i), 10, ""); err != nil {
					return err
				}
			}
			if err := tx.AddFormUpload(other, hash(8), 8, 5000, ""); err != nil { // uploaded again elsewhere
				return err
			}
			if err := tx.SetDraftFiles(v.ID, []store.FormFile{{Name: "x", Type: "t", SHA: hash(3), Size: 3}}); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO submission_files (submission_id, rev, name, type, size, sha256) VALUES (?, 1, 'x', 't', 4, ?)`, sub, hash(4)); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO packages (id, device_id, account_id, form_id, instance_id, manifest, manifest_sha256, state, created_at, updated_at) VALUES ('p', 'd', 'a', ?, 'i', 'm', 'h', 'incomplete', 1, 1)`, f.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO package_blobs (device_id, package_id, sha256, size) VALUES ('d', 'p', ?, 5)`, hash(5)); err != nil {
				return err
			}
			if size, err := tx.UseFormUpload(p, hash(6), 5000); err != nil || size != 6 {
				t.Error(size, err)
			}
			if _, err := tx.UseFormUpload(other, hash(6), 5000); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("a file of another project can be used: %v", err)
			}
			return nil
		})
		write(t, s, func(tx *store.Tx) error {
			for _, want := range [][]string{{hash(7), hash(8)}, {hash(9)}, nil} {
				if got, err := tx.UnusedFormUploads(1000, 2, 6000); err != nil || !slices.Equal(got, want) {
					t.Errorf("%q, want %q, %v", got, want, err)
				}
			}
			if _, err := tx.UseFormUpload(p, hash(8), 6000); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("a forgotten upload can be used: %v", err)
			}
			if _, err := tx.UseFormUpload(other, hash(8), 6000); err != nil {
				t.Errorf("the upload to the other project is forgotten too: %v", err)
			}
			if got, err := tx.UnusedBlobs(6000, 10); err != nil || len(got) != 0 {
				t.Errorf("%q %v", got, err)
			}
			if got, err := tx.UnusedBlobs(6001, 10); err != nil || !slices.Equal(got, []string{hash(7), hash(9)}) {
				t.Errorf("%q %v", got, err)
			}
			for i, want := range map[int]bool{1: false, 4: false, 5: false, 6: false, 7: true, 8: false} {
				if free, err := tx.ReleaseBlob(hash(i), 6000); free != want || err != nil {
					t.Errorf("%d: free %v %v", i, free, err)
				}
			}
			return nil
		})
	})
}

// TestNotedFileStaysInUse: a file that came without a record waits a full day from the last time that it
// was sent, and one that a record already has is never marked as unused by somebody who sends it again.
func TestNotedFileStaysInUse(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		write(t, s, func(tx *store.Tx) error {
			if err := tx.KeepBlob("kept", 5, 1); err != nil {
				return err
			}
			for _, at := range []int64{10, 20} {
				if err := tx.NoteBlobs(map[string]int64{"kept": 5, "new": 7}, at); err != nil {
					return err
				}
				if got, err := tx.UnusedBlobs(at, 10); err != nil || len(got) != 0 {
					t.Errorf("%d: unused too early: %q %v", at, got, err)
				}
				if got, err := tx.UnusedBlobs(at+1, 10); err != nil || !slices.Equal(got, []string{"new"}) {
					t.Errorf("%d: unused: %q %v", at, got, err)
				}
			}
			return nil
		})
	})
}

// TestWorkbookStaysAsItWas: the order of columns matters to a designer, and so does 1.10 or a phone
// number with more digits than a computer's numbers hold.
func TestWorkbookStaysAsItWas(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		first := `{"survey": [{"type":"text","name":"b","a":1.10}],  "choices":[], "big":12345678901234567890123, "name":"ৎ"}`
		second := strings.Replace(first, "1.10", "1.100", 1)
		f := addForm(t, s, testkit.Project(t, s, "Water"), "a")
		v := store.FormVersion{ID: id.New(), Form: f.ID, Version: "1", Title: "T", Workbook: json.RawMessage(first),
			Schema: json.RawMessage(`{}`), Converter: json.RawMessage(`{}`), CreatedAt: 6, UpdatedAt: 6}
		read := func(want string) {
			t.Helper()
			write(t, s, func(tx *store.Tx) error {
				got, err := tx.FormWorkbook(v.ID)
				if string(got) != want {
					t.Errorf("%s\nwant %s", got, want)
				}
				return err
			})
		}
		write(t, s, func(tx *store.Tx) error { return tx.CreateDraft(v) })
		read(first)
		v.Workbook = json.RawMessage(second)
		write(t, s, func(tx *store.Tx) error { return tx.UpdateDraft(v) })
		read(second)
	})
}

// TestLongIDsAreRefused tries every function that stores an ID made by a device or a form designer.
func TestLongIDsAreRefused(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		long := strings.Repeat("\u0985", store.MaxIDLength+1)
		p := testkit.Project(t, s, "Water")
		f := addForm(t, s, p, "a")
		v := addDraft(t, s, f.ID, "1", hash(1), "")
		renamed, reversioned := f, v
		renamed.XMLFormID, reversioned.Version = long, long
		l := store.List{ID: id.New(), Project: p, Name: "wells", Settings: json.RawMessage(`{}`)}
		write(t, s, func(tx *store.Tx) error { return tx.CreateList(l) })
		row := store.EntityWrite{Row: store.Entity{ID: long, Label: "x", Version: 1}, Step: store.EntityVersion{Action: "create"}}
		for name, save := range map[string]func(*store.Tx) error{
			"form":             func(tx *store.Tx) error { return tx.CreateForm(renamed) },
			"changed form":     func(tx *store.Tx) error { return tx.UpdateForm(renamed) },
			"version":          func(tx *store.Tx) error { return tx.CreateDraft(reversioned) },
			"changed version":  func(tx *store.Tx) error { return tx.UpdateDraft(reversioned) },
			"record":           func(tx *store.Tx) error { return tx.CreateSubmission(store.Submission{RootInstance: long}) },
			"record, newer":    func(tx *store.Tx) error { return tx.CreateSubmission(store.Submission{CurrentInstance: long}) },
			"revision":         func(tx *store.Tx) error { return tx.AddRevision(store.SubmissionRevision{Instance: long}) },
			"what it replaces": func(tx *store.Tx) error { return tx.AddRevision(store.SubmissionRevision{Replaces: long}) },
			"list":             func(tx *store.Tx) error { return tx.CreateList(store.List{ID: id.New(), Project: p, Name: long}) },
			"row":              func(tx *store.Tx) error { return tx.SaveEntities(l, []store.EntityWrite{row}) },
			"held change": func(tx *store.Tx) error {
				return tx.AddEntityChange(store.EntityChange{ID: id.New(), List: l.ID, Row: long, State: store.ChangeWaiting})
			},
			"package": func(tx *store.Tx) error { return tx.CreatePackage(store.Package{ID: id.New(), Instance: long}, nil) },
		} {
			if err := s.DB.Write(context.Background(), save); !errors.Is(err, store.ErrIDLength) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}
