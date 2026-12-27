// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// jsonRecord is one record in a JSON export. Data has the form of contracts/xform-profile.md,
// section 3; it is null when only the organisation's key holders can read the record.
type jsonRecord struct {
	ID string `json:"id"`
	*jsonSystem
	Data json.RawMessage `json:"data"`
}

type jsonSystem struct {
	Name         string `json:"name"`
	Instance     string `json:"instance"`
	FormVersion  string `json:"form_version"`
	Revision     int64  `json:"revision"`
	Collector    string `json:"collector"`
	Source       string `json:"source"`
	Review       string `json:"review"`
	CompletedAt  string `json:"completed_at"`
	ReceivedAt   string `json:"received_at"`
	UpdatedAt    string `json:"updated_at"`
	FilesMissing int64  `json:"files_missing"`
	Quarantine   string `json:"quarantine,omitempty"`
	DeletedAt    string `json:"deleted_at,omitempty"`
}

// writeJSON writes a list of records, or one record per line for ndjson.
func (j *Job) writeJSON(ctx context.Context, out io.Writer) error {
	w := bufio.NewWriterSize(out, 32<<10)
	list := j.o.Format == "json"
	between := ""
	if list {
		between = "[\n"
	}
	err := j.s.Data.Each(ctx, j.query, func(rows []store.SubmissionRow) error {
		for i := range rows {
			b, err := j.jsonRecord(&rows[i])
			if err != nil {
				return err
			}
			_, _ = w.WriteString(between)
			if _, err := w.Write(b); err != nil {
				return err
			}
			between = "\n"
			if list {
				between = ",\n"
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	switch {
	case list && between == "[\n":
		_, _ = w.WriteString("[]\n")
	case list:
		_, _ = w.WriteString("\n]\n")
	case between != "":
		_, _ = w.WriteString("\n")
	}
	return w.Flush()
}

func (j *Job) jsonRecord(r *store.SubmissionRow) ([]byte, error) {
	out := jsonRecord{ID: r.ID, Data: r.Data}
	if j.o.System {
		at := func(ms int64) string {
			if ms == 0 {
				return ""
			}
			return time.UnixMilli(ms).In(j.zone).Format(time.RFC3339)
		}
		out.jsonSystem = &jsonSystem{r.Title, r.CurrentInstance, j.shape.Versions[r.Version], r.Rev, r.Collector, r.Source, r.Review,
			at(r.CompletedAt), at(r.ReceivedAt), at(r.UpdatedAt), r.FilesMissing, r.Quarantine, at(r.DeletedAt)}
	}
	if r.Data != nil && len(j.o.Fields) > 0 {
		m, err := data.Decode(r.Data)
		if err != nil {
			return nil, err
		}
		j.keepWanted(r.Version, "", m)
		out.Data = json.RawMessage(store.JSON(m))
	}
	return json.Marshal(out)
}

// keepWanted removes the answers to questions that were not chosen.
func (j *Job) keepWanted(version, at string, m map[string]any) {
	for k, v := range m {
		path := k
		if at != "" {
			path = at + "/" + k
		}
		f, known := j.shape.FieldIn(version, path)
		if known && j.wanted(f) {
			continue
		}
		if !known || f.Kind == xform.KindValue || !j.wantedBelow(path) {
			delete(m, k)
			continue
		}
		if f.Kind == xform.KindRepeat {
			for _, i := range data.Instances(v) {
				j.keepWanted(version, path, i)
			}
			continue
		}
		if below, ok := v.(map[string]any); ok {
			j.keepWanted(version, path, below)
		}
	}
}
