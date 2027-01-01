// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"encoding/csv"
	"io"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// WriteFormFile writes the rows of a list that somebody may have while filling in a form, as the CSV file that
// the form reads. It is for those who do not keep lists as our own apps do: other survey apps and public
// links. Which rows these are is decided as in RowsForDevice, except that the caller has made sure that a form
// of theirs reads the list. The values are as they are, because a form and not a spreadsheet reads them.
func (s Service) WriteFormFile(t *store.Tx, who authz.Principal, l store.List, w io.Writer) error {
	may, err := rowsGiven(who, l)
	if err != nil {
		return err
	}
	c := csv.NewWriter(w)
	if err := c.Write(append([]string{"name", labelField, useVersion}, l.Properties...)); err != nil {
		return err
	}
	err = t.EachEntity(l, may, store.EntityQuery{}, func(e store.Entity, _ store.EntityCursor) error {
		cells := []string{e.ID, e.Label, strconv.FormatInt(e.Version, 10)}
		for _, p := range l.Properties {
			cells = append(cells, e.Data[p])
		}
		return c.Write(cells)
	})
	if err != nil {
		return err
	}
	c.Flush()
	return c.Error()
}

// FormReads returns the lists that a version of a form reads, by the names of the files under which the form
// knows them.
func FormReads(t *store.Tx, version string) (map[string]store.List, error) {
	files, err := t.FormFiles(version)
	if err != nil {
		return nil, err
	}
	out := map[string]store.List{}
	for _, f := range files {
		if f.List == "" {
			continue
		}
		if out[f.Name], err = t.List(f.List); err != nil {
			return nil, err
		}
	}
	return out, nil
}
