// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import "github.com/obhijatra/obhijatra/server/internal/store"

// ErrFull means that the disk is too full to take in anything that can wait. It counts as
// store.ErrBusy too: the same request works once there is room again.
var ErrFull error = diskFull{}

type diskFull struct{}

func (diskFull) Error() string        { return "the disk has hardly any room left" }
func (diskFull) Is(target error) bool { return target == store.ErrBusy } //nolint:errorlint // this is how errors.Is asks

// Room gives ErrFull when less of the disk is free than Config.KeepFree. Ask it before taking in what
// can also come later: records and files from devices, uploads, imports. What is kept free is for the
// database, so that signing in, reviewing and everything else go on.
func (s *Site) Room() error {
	free, known := s.FreeSpace()
	if !known {
		return nil
	}
	full := free < s.Config.KeepFree
	if s.full.Swap(full) != full {
		if full {
			s.Log.Error("the disk with the data is nearly full. Nothing more is taken in from devices, and no uploads or imports, until there is room again. "+
				"Read \"Room on the disk\" in server/README.md", "free_bytes", free, "keep_free_bytes", s.Config.KeepFree)
		} else {
			s.Log.Info("there is room on the disk again", "free_bytes", free)
		}
	}
	if full {
		return ErrFull
	}
	return nil
}

// FreeSpace is how many bytes are free on the disk with the data. known is false when the server does
// not look after that, or cannot find out.
func (s *Site) FreeSpace() (free int64, known bool) {
	if s.Config.KeepFree <= 0 {
		return 0, false
	}
	free, err := s.Free(s.Config.Data)
	if err != nil {
		s.unknown.Do(func() {
			s.Log.Warn("cannot find out how much room is left on the disk, so the server does not stop before it is full", "error", err)
		})
	}
	return free, err == nil
}
