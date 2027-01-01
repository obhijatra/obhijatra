// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/csvguard"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// File is an export, ready to be sent. Close it afterwards.
type File struct {
	io.Reader
	io.Closer
	Name string
	Type string
	Size int64
}

// Export writes the rows that a query finds into a file: "csv", or "geojson" for a list with a
// geometry property. The CSV can be imported again: its columns are named as Import expects.
func (s Service) Export(ctx context.Context, may authz.Scope, list string, q Query, format, ip string) (*File, error) {
	out := &File{}
	var l store.List
	rows := 0
	p, err := s.spool(func(w io.Writer) error {
		return s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
			if l, err = s.List(t, may, list); err != nil {
				return err
			}
			sq, err := q.check(l)
			if err != nil {
				return err
			}
			sq.Limit, sq.After = 0, store.EntityCursor{}
			names := authz.SeesNames(may.Who(), may.Project())
			each := func(fn func(store.Entity) error) error {
				return t.EachEntity(l, store.ScopeRows(may), sq, func(e store.Entity, _ store.EntityCursor) error {
					e.Data = shown(l, e.Data)
					if !names {
						e.OwnerName = ""
					}
					rows++
					return fn(e)
				})
			}
			b := bufio.NewWriterSize(w, 64<<10)
			switch format {
			case "csv":
				var makers map[string]string
				if names {
					if makers, err = t.RowMakers(l.ID); err != nil {
						return err
					}
				}
				out.Name, out.Type = l.Name+".csv", "text/csv; charset=utf-8"
				if err := writeCSV(b, l, makers, each); err != nil {
					return err
				}
			case "geojson":
				if !slices.Contains(l.Properties, GeometryProperty) {
					return Refused{"format", "geometry_missing"}
				}
				out.Name, out.Type = l.Name+".geojson", "application/geo+json"
				if err := writeGeoJSON(b, each); err != nil {
					return err
				}
			default:
				return Refused{"format", "choice"}
			}
			return b.Flush()
		})
	})
	if err != nil {
		return nil, err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		return s.log(t, may.Who(), l, "list.exported", ip, map[string]any{"format": format, "rows": rows})
	})
	if err != nil {
		return nil, errors.Join(err, p.Close())
	}
	out.Reader, out.Closer, out.Size = p.start(), p, p.size
	return out, nil
}

func writeCSV(w io.Writer, l store.List, makers map[string]string, each func(func(store.Entity) error) error) error {
	// Without this mark, spreadsheets take Bangla for another script.
	if _, err := w.Write(bom); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	head := append([]string{useID, useLabel}, l.Properties...)
	if err := c.Write(append(head, useVersion, "__owner", "__owner_name", "__created_at", "__created_by", "__created_by_name", "__updated_at")); err != nil {
		return err
	}
	err := each(func(e store.Entity) error {
		cells := []string{e.ID, csvguard.Guard(e.Label)}
		for _, p := range l.Properties {
			cells = append(cells, csvguard.Guard(e.Data[p]))
		}
		return c.Write(append(cells, strconv.FormatInt(e.Version, 10), e.Owner, csvguard.Guard(e.OwnerName),
			when(e.CreatedAt), e.CreatedBy, csvguard.Guard(makers[e.CreatedBy]), when(e.UpdatedAt)))
	})
	if err != nil {
		return err
	}
	c.Flush()
	return c.Error()
}

func when(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }

func writeGeoJSON(w io.Writer, each func(func(store.Entity) error) error) error {
	type feature struct {
		Type       string            `json:"type"`
		ID         string            `json:"id"`
		Geometry   *geometry         `json:"geometry"`
		Properties map[string]string `json:"properties"`
	}
	before := `{"type":"FeatureCollection","features":[` + "\n"
	err := each(func(e store.Entity) error {
		f := feature{Type: "Feature", ID: e.ID, Properties: e.Data}
		if f.Geometry = toGeoJSON(e.Data[GeometryProperty]); f.Geometry != nil {
			delete(f.Properties, GeometryProperty)
		}
		f.Properties[labelField] = e.Label
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, before); err != nil {
			return err
		}
		before = ",\n"
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		return err
	}
	if strings.HasPrefix(before, "{") {
		if _, err := io.WriteString(w, before); err != nil {
			return err
		}
	}
	_, err = io.WriteString(w, "\n]}\n")
	return err
}
