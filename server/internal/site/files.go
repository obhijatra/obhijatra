// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"context"
	"io"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// fileRest is how long a stored file stays at least: its record may still be on its way into the
// database.
const fileRest = 24 * time.Hour

// RemoveFile deletes a stored file, unless something refers to it, and reports whether it is gone.
// A file that was stored less than a day ago stays for now, and CleanFiles removes it later. This and
// RemoveFileAfter are the only ways in which stored files are removed.
func (s *Site) RemoveFile(ctx context.Context, sha string) (gone bool, err error) {
	return s.RemoveFileAfter(ctx, sha, fileRest)
}

// RemoveFileAfter does the same with a file that was stored at least so long ago. Less than a day is only for files
// whose senders keep their own copy and send it again when the server asks for it.
func (s *Site) RemoveFileAfter(ctx context.Context, sha string, rest time.Duration) (gone bool, err error) {
	// Unchecked: nothing refers to the file, whoever asks, and it must not stay because their rights ended.
	return gone, s.DB.Write(store.Unchecked(ctx), func(t *store.Tx) error {
		gone = false
		free, err := t.ReleaseBlob(sha, s.Clock.Ms())
		if err != nil || !free {
			return err
		}
		// Inside the transaction: whoever stores the same content now waits for it, and then sees that
		// the file is gone.
		if gone, err = s.Blobs.DeleteUnused(sha, rest); err != nil || !gone {
			return err
		}
		return t.ForgetBlob(sha)
	})
}

// StoreFile stores a file that nothing refers to yet. If nothing does so within a day, CleanFiles
// removes it.
func (s *Site) StoreFile(ctx context.Context, r io.Reader, limit int64) (sha string, size int64, err error) {
	sha, size, err = s.Blobs.Put(ctx, r, limit)
	if err != nil {
		return "", 0, err
	}
	// Unchecked: the file is on the disk already, and without this note nobody would ever remove it.
	return sha, size, s.DB.Write(store.Unchecked(ctx), func(t *store.Tx) error {
		return t.NoteBlobs(map[string]int64{sha: size}, s.Clock.Ms())
	})
}

// CleanFiles removes the files that nothing has used for a day. Run it now and then.
func (s *Site) CleanFiles(ctx context.Context) (removed int, err error) {
	before := s.Clock.Ms() - fileRest.Milliseconds()
	for {
		var unused []string
		err := s.DB.Read(ctx, func(t *store.Tx) (err error) {
			unused, err = t.UnusedBlobs(before, 100)
			return err
		})
		if err != nil || len(unused) == 0 {
			return removed, err
		}
		for _, sha := range unused {
			gone, err := s.RemoveFile(ctx, sha)
			if err != nil {
				return removed, err
			}
			if gone {
				removed++
			}
		}
	}
}
