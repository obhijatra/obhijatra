// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"context"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Delete puts records in the bin.
func (s Service) Delete(ctx context.Context, sc authz.Scope, form string, ids []string, from Origin) (RecordBulk, error) {
	return s.bin(ctx, sc, form, ids, true, from)
}

// Restore takes records out of the bin.
func (s Service) Restore(ctx context.Context, sc authz.Scope, form string, ids []string, from Origin) (RecordBulk, error) {
	return s.bin(ctx, sc, form, ids, false, from)
}

func (s Service) bin(ctx context.Context, sc authz.Scope, form string, ids []string, in bool, from Origin) (RecordBulk, error) {
	kind := eventRestored
	if in {
		kind = eventDeleted
	}
	return s.bulk(ctx, sc, authz.SubmissionDelete, form, ids, "submission."+kind, nil, from, func(t *store.Tx, sub store.SubmissionRow, now int64) (bool, error) {
		if (sub.DeletedAt != 0) == in {
			return false, nil
		}
		at := int64(0)
		if in {
			at = now
		}
		if err := t.SetDeleted(sub.ID, at, now); err != nil {
			return false, err
		}
		if err := s.event(t, sub.ID, kind, sc.Who().Account, nil, now); err != nil {
			return false, err
		}
		return true, t.RecordChanged(sub.ID)
	})
}

// Purge deletes records for good: answers, revisions, history, changes to shared lists that were
// still waiting, and the files that nothing else uses. Only records in the bin can be purged. What
// stays is an audit entry, the rows of shared lists that the record made, and the instance IDs, so
// that a device that sends a record again does not bring it back. Files that arrived less than a day
// ago follow within two days; see site.RemoveFile.
func (s Service) Purge(ctx context.Context, sc authz.Scope, form string, ids []string, from Origin) (RecordBulk, error) {
	var hashes map[string]bool
	out, err := s.bulk(ctx, sc, authz.SubmissionDelete, form, ids, "submission.purged", nil, from, func(t *store.Tx, sub store.SubmissionRow, now int64) (bool, error) {
		if sub.DeletedAt == 0 {
			return false, nil
		}
		had, err := t.PurgeSubmission(form, sub.ID, now)
		if err != nil {
			return false, err
		}
		if err := s.lists().Purge(t, sub.ID); err != nil {
			return false, err
		}
		if hashes == nil {
			hashes = map[string]bool{}
		}
		for _, h := range had {
			// Marked together with the purge, so that the files go in any case, also if the server
			// stops before the loop below.
			if _, err := t.ReleaseBlob(h, now); err != nil {
				return false, err
			}
			hashes[h] = true
		}
		if sub.Account == "" {
			return true, nil
		}
		return true, t.Removed("submission", sub.ID, "", sub.Account)
	})
	if err != nil {
		return out, err
	}
	for h := range hashes {
		if _, err := s.Site.RemoveFile(context.WithoutCancel(ctx), h); err != nil {
			// The records are gone, and site.CleanFiles tries again.
			s.Site.Log.Error("a file of a purged record is still there", "file", h, "error", err)
		}
	}
	return out, nil
}
