// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package audit

import (
	"context"
	"encoding/csv"
	"io"
	"strconv"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/csvguard"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// exportPage is how many entries are read at a time. Between two pages no transaction is open, so somebody
// who fetches the file slowly holds nothing up.
const exportPage = 1000

// WriteCSV writes the entries that q selects, newest first and without a limit. The hash is that of the
// chain: whoever keeps the file can see later whether the server still tells the same story.
func WriteCSV(ctx context.Context, db *store.DB, w io.Writer, q Query) error {
	// Without this mark, spreadsheets take Bangla for another script.
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	if err := c.Write([]string{"entry", "time", "actor_kind", "actor_id", "actor_name", "action", "object_kind", "object_id", "object_name",
		"project_id", "project_name", "details", "ip", "hash"}); err != nil {
		return err
	}
	q.Limit = exportPage
	for {
		var entries []Entry
		var names map[string]string
		if err := db.Read(ctx, func(t *store.Tx) (err error) {
			entries, names, err = List(t, q)
			return err
		}); err != nil {
			return err
		}
		for _, e := range entries {
			line := []string{strconv.FormatInt(e.Seq, 10), time.UnixMilli(e.At).UTC().Format("2006-01-02T15:04:05.000Z07:00"), e.ActorKind, e.ActorID, names[e.ActorID],
				e.Action, e.ObjectKind, e.ObjectID, names[e.ObjectID], e.Project, names[e.Project], e.Details, e.IP, e.Hash}
			for i := range line {
				line[i] = csvguard.Guard(line[i])
			}
			if err := c.Write(line); err != nil {
				return err
			}
		}
		c.Flush()
		if err := c.Error(); err != nil || len(entries) < exportPage {
			return err
		}
		q.Before = entries[len(entries)-1].Seq
	}
}
