// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"io"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// FormFile is what WriteFormFile writes, kept on disk, encrypted, until Close. So the database does not have to
// wait for a phone with a slow connection, and the phone is told how long the file is.
type FormFile struct {
	*io.SectionReader
	p *spooled
}

// Close removes the file.
func (f FormFile) Close() error { return f.p.Close() }

// SpoolFormFile is WriteFormFile for somebody far away.
func (s Service) SpoolFormFile(t *store.Tx, who authz.Principal, l store.List) (FormFile, error) {
	p, err := s.spool(func(w io.Writer) error { return s.WriteFormFile(t, who, l, w) })
	if err != nil {
		return FormFile{}, err
	}
	return FormFile{io.NewSectionReader(p, 0, p.size), p}, nil
}
