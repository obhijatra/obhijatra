// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"errors"
	"io"
	"os"
)

// spooled is a file kept on disk, encrypted, while one request needs it. An import is read several
// times; an export is finished before the first byte goes out, so that a slow connection does not
// hold up the database and a fault never looks like a complete file.
type spooled struct {
	io.ReaderAt
	size int64
	f    *os.File
}

func (s Service) spool(write func(io.Writer) error) (*spooled, error) {
	f, err := os.CreateTemp(s.Site.Blobs.Incoming(), "list-*")
	if err != nil {
		return nil, err
	}
	p := &spooled{f: f}
	w, err := s.Site.Keys.StorageWriter(f)
	if err == nil {
		err = write(w)
	}
	if err == nil {
		err = w.Close()
	}
	var info os.FileInfo
	if err == nil {
		info, err = f.Stat()
	}
	if err == nil {
		p.ReaderAt, p.size, err = s.Site.Keys.StorageReader(f, info.Size())
	}
	if err != nil {
		return nil, errors.Join(err, p.Close())
	}
	return p, nil
}

// start reads the file from the beginning.
func (p *spooled) start() io.Reader { return io.NewSectionReader(p, 0, p.size) }

// Close removes the file.
func (p *spooled) Close() error { return errors.Join(p.f.Close(), os.Remove(p.f.Name())) }
