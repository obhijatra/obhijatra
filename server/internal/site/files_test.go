// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestRemovingFiles(t *testing.T) {
	ctx := context.Background()
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		water := testkit.Project(t, s, "Water")
		put := func(content string) string {
			t.Helper()
			sha, size, err := s.StoreFile(ctx, strings.NewReader(content), 100)
			if err != nil || size != int64(len(content)) {
				t.Fatal(size, err)
			}
			return sha
		}
		remove := func(sha string, want bool) {
			t.Helper()
			if gone, err := s.RemoveFile(ctx, sha); gone != want || err != nil {
				t.Errorf("gone is %v, %v", gone, err)
			}
			if s.Blobs.Has(sha) == want {
				t.Error("what it says about the file is wrong")
			}
		}
		clean := func(want int) {
			t.Helper()
			if n, err := s.CleanFiles(ctx); n != want || err != nil {
				t.Errorf("removed %d, want %d, %v", n, want, err)
			}
		}
		upload := func(sha string, at int64) {
			t.Helper()
			if err := s.DB.Write(ctx, func(tx *store.Tx) error {
				return tx.AddFormUpload(water, sha, 1, at, "")
			}); err != nil {
				t.Fatal(err)
			}
		}

		old := put("old")
		c.Add(23 * time.Hour)
		used, forgotten := put("used"), put("forgotten")
		upload(used, s.Clock.Ms())
		remove(old, false) // too new
		remove(used, false)
		c.Add(2 * time.Hour)
		clean(0) // it was looked at two hours ago
		remove(old, true)

		c.Add(23 * time.Hour)
		if again := put("forgotten"); again != forgotten {
			t.Fatal(again)
		}
		clean(0) // it was marked long enough, but came again just now
		if !s.Blobs.Has(forgotten) {
			t.Error("a file that just arrived is gone")
		}
		c.Add(25 * time.Hour)
		clean(1)
		clean(0)
		if s.Blobs.Has(forgotten) || !s.Blobs.Has(used) {
			t.Error("the wrong file is gone")
		}
	})
}

// TestCleaningManyFiles goes through more files than one portion holds.
func TestCleaningManyFiles(t *testing.T) {
	s, c := testkit.Open(t, "")
	for i := range 120 {
		if _, _, err := s.StoreFile(context.Background(), strings.NewReader(strings.Repeat("a", i)), 200); err != nil {
			t.Fatal(err)
		}
	}
	c.Add(25 * time.Hour)
	if n, err := s.CleanFiles(context.Background()); n != 120 || err != nil {
		t.Error(n, err)
	}
}
