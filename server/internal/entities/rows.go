// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// RowNew describes a row to make by hand. ID and Owner may be empty.
type RowNew struct {
	ID    string
	Label string
	Data  map[string]string
	Owner string
}

// RowChange changes some of a row. Properties that are not in Data stay as they are; an empty value
// clears a property.
type RowChange struct {
	// Version is the version the person was looking at.
	Version int64
	Label   *string
	Data    map[string]string
}

// CreateRow adds a row to a list.
func (s Service) CreateRow(ctx context.Context, may authz.Scope, list string, in RowNew, ip string) (out store.Entity, err error) {
	row := store.Entity{ID: id.New(), Data: map[string]string{}, Owner: in.Owner, CreatedBy: may.Who().Account}
	if in.ID != "" {
		if row.ID = cleanID(in.ID); row.ID == "" {
			return row, Refused{"id", "id_invalid"}
		}
	}
	if row.Label, err = cleanLabel(in.Label); err != nil {
		return row, err
	}
	return out, s.edit(ctx, may, list, func(t *store.Tx, l store.List) error {
		if _, err := t.EntityByID(l.ID, row.ID); err == nil {
			return ErrRowExists
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		changed, err := setValues(l, row.Data, in.Data)
		if err != nil {
			return err
		}
		if rowSize(row.Label, row.Data) > MaxRow {
			return Refused{"data", "row_too_large"}
		}
		access := store.ScopeRows(may)
		if row.Owner == "" && !access.Allows(l, row) {
			// Someone who sees only their own rows would lose sight of a row that nobody has.
			row.Owner = may.Who().Account
		}
		if !access.Allows(l, row) {
			return ErrOutsideRows
		}
		if row.Owner != "" {
			if err := s.checkOwner(t, l.Project, row.Owner); err != nil {
				return err
			}
		}
		out, err = s.show(t, l, row, store.EntityVersion{Action: "create", Changed: append([]string{labelField}, changed...), Source: "person", Account: may.Who().Account})
		if err != nil {
			return err
		}
		if in.ID != "" {
			// A change to a row with this ID may have arrived before the row.
			if err := s.turns(t).release(l, out.ID); err != nil {
				return err
			}
		}
		return s.logRow(t, may.Who(), l, row.ID, "row.created", ip, nil)
	})
}

// ChangeRow changes a row that nobody else has changed since the person saw it.
func (s Service) ChangeRow(ctx context.Context, may authz.Scope, list, row string, in RowChange, ip string) (store.Entity, error) {
	return s.change(ctx, may, list, row, in, "update", ip)
}

// SettleRow takes the mark of a conflict off a row, with the changes the person decided on, if any.
func (s Service) SettleRow(ctx context.Context, may authz.Scope, list, row string, in RowChange, ip string) (store.Entity, error) {
	return s.change(ctx, may, list, row, in, "settle", ip)
}

func (s Service) change(ctx context.Context, may authz.Scope, list, row string, in RowChange, action, ip string) (out store.Entity, err error) {
	return out, s.edit(ctx, may, list, func(t *store.Tx, l store.List) error {
		e, err := s.live(t, may, l, row)
		if err != nil {
			return err
		}
		if e.Version != in.Version {
			return ErrRowChanged
		}
		var changed []string
		if in.Label != nil {
			label, err := cleanLabel(*in.Label)
			if err != nil {
				return err
			}
			if label != e.Label {
				e.Label, changed = label, append(changed, labelField)
			}
		}
		values, err := setValues(l, e.Data, in.Data)
		if err != nil {
			return err
		}
		changed = append(changed, values...)
		if rowSize(e.Label, e.Data) > MaxRow {
			return Refused{"data", "row_too_large"}
		}
		if action == "update" && len(changed) == 0 || action == "settle" && !e.Conflict {
			out = e
			out.Data = shown(l, e.Data)
			return nil
		}
		if !store.ScopeRows(may).Allows(l, e) {
			return ErrOutsideRows
		}
		if action == "settle" {
			e.Conflict = false
		}
		out, err = s.show(t, l, e, store.EntityVersion{Action: action, Changed: changed, Source: "person", Account: may.Who().Account})
		if err != nil {
			return err
		}
		return s.logRow(t, may.Who(), l, row, map[string]string{"update": "row.updated", "settle": "row.settled"}[action], ip, map[string]any{"changed": changed})
	})
}

// DeleteRow takes a row away from the list and from devices. It can be restored.
func (s Service) DeleteRow(ctx context.Context, may authz.Scope, list, row, ip string) error {
	return s.edit(ctx, may, list, func(t *store.Tx, l store.List) error {
		e, err := s.live(t, may, l, row)
		if err != nil {
			return err
		}
		e.DeletedAt = s.Site.Clock.Ms()
		if _, err := s.step(t, l, e, store.EntityVersion{Action: "delete", Source: "person", Account: may.Who().Account}); err != nil {
			return err
		}
		if err := t.RowDeleted(l.ID, row, e.DeletedAt); err != nil {
			return err
		}
		return s.logRow(t, may.Who(), l, row, "row.deleted", ip, nil)
	})
}

// RestoreRow brings a deleted row back as it was.
func (s Service) RestoreRow(ctx context.Context, may authz.Scope, list, row, ip string) (out store.Entity, err error) {
	return out, s.edit(ctx, may, list, func(t *store.Tx, l store.List) error {
		e, err := s.row(t, may, l, row)
		if err != nil {
			return err
		}
		if e.DeletedAt == 0 {
			out = e
			out.Data = shown(l, e.Data)
			return nil
		}
		e.DeletedAt = 0
		if out, err = s.show(t, l, e, store.EntityVersion{Action: "restore", Source: "person", Account: may.Who().Account}); err != nil {
			return err
		}
		return s.logRow(t, may.Who(), l, row, "row.restored", ip, nil)
	})
}

// MaxAssign is how many rows can be assigned at once.
const MaxAssign = 1000

// Assign gives rows to a person, or with an empty owner to nobody. It returns how many changed
// hands. Rows that do not exist, or that who may not see, are left out.
func (s Service) Assign(ctx context.Context, may authz.Scope, list string, rows []string, owner, ip string) (n int, err error) {
	if len(rows) == 0 || len(rows) > MaxAssign {
		return 0, Refused{"rows", "count"}
	}
	rows = slices.Compact(slices.Sorted(slices.Values(rows)))
	rows = slices.DeleteFunc(rows, func(r string) bool { return !id.Valid(r) })
	return n, s.edit(ctx, may, list, func(t *store.Tx, l store.List) error {
		if owner != "" {
			if err := s.checkOwner(t, l.Project, owner); err != nil {
				return err
			}
		}
		found, err := t.EntitiesByID(l.ID, rows)
		if err != nil {
			return err
		}
		floor, err := t.VersionFloor()
		if err != nil {
			return err
		}
		access := store.ScopeRows(may)
		var writes []store.EntityWrite
		for _, r := range rows {
			e, ok := found[r]
			if !ok || e.DeletedAt > 0 || !access.Allows(l, e) || e.Owner == owner {
				continue
			}
			e.Owner = owner
			if !access.Allows(l, e) {
				return ErrOutsideRows
			}
			writes = append(writes, s.next(floor, e, store.EntityVersion{Action: "assign", Source: "person", Account: may.Who().Account}))
		}
		if n = len(writes); n == 0 {
			return nil
		}
		if err := t.SaveEntities(l, writes); err != nil {
			return err
		}
		return s.log(t, may.Who(), l, "row.assigned", ip, map[string]any{"rows": n, "to": owner})
	})
}

// checkOwner makes sure that rows are given only to people who work in the project.
func (s Service) checkOwner(t *store.Tx, project, owner string) error {
	if !id.Valid(owner) {
		return Refused{"owner", "person_invalid"}
	}
	a, err := t.Account(owner)
	if errors.Is(err, store.ErrNotFound) {
		return Refused{"owner", "person_invalid"}
	}
	if err != nil {
		return err
	}
	p, err := t.Principal(a, s.Site.Clock.Ms())
	if err != nil {
		return err
	}
	if !authz.Can(p, authz.ProjectRead, project) {
		return Refused{"owner", "person_invalid"}
	}
	return nil
}

// labelField is the label's name among changed properties. No property can have it.
const labelField = "label"

// setValues puts new values into data and returns the names of the properties that changed.
func setValues(l store.List, data, values map[string]string) (changed []string, err error) {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		p, v := composed(name), composed(values[name])
		switch {
		case !slices.Contains(l.Properties, p):
			return nil, Refused{"data." + p, "property_unknown"}
		case !isText(v):
			return nil, Refused{"data." + p, "text_invalid"}
		case v == data[p]:
			continue
		case v == "":
			delete(data, p)
		default:
			data[p] = v
		}
		changed = append(changed, p)
	}
	return changed, nil
}

// next is the write that brings a row to a new version now. floor is what store.Tx.VersionFloor says.
func (s Service) next(floor int64, row store.Entity, why store.EntityVersion) store.EntityWrite {
	now := s.Site.Clock.Ms()
	if why.At == 0 {
		why.At = now
	}
	was := row.Version
	if why.Source != "record" {
		why.Base, why.Trunk = was, was
	}
	if was == 0 {
		row.CreatedAt = now
	}
	row.Version = store.VersionAfter(was, floor)
	row.UpdatedAt = now
	return store.EntityWrite{Row: row, Step: why, Was: was}
}

// step saves one new version of a row and returns the row as stored.
func (s Service) step(t *store.Tx, l store.List, row store.Entity, why store.EntityVersion) (store.Entity, error) {
	floor, err := t.VersionFloor()
	if err != nil {
		return row, err
	}
	if err := t.SaveEntities(l, []store.EntityWrite{s.next(floor, row, why)}); err != nil {
		return row, err
	}
	return t.EntityByID(l.ID, row.ID)
}

// show is step for the person who asked.
func (s Service) show(t *store.Tx, l store.List, row store.Entity, why store.EntityVersion) (store.Entity, error) {
	out, err := s.step(t, l, row, why)
	out.Data = shown(l, out.Data)
	return out, err
}

// logRow notes a change to a row. The list is named too, since another can have a row with the same ID.
func (s Service) logRow(t *store.Tx, who authz.Principal, l store.List, row, action, ip string, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["list"] = l.ID
	return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: action, ObjectKind: "entity", ObjectID: row, Project: l.Project, IP: ip, Details: details})
}

// edit runs fn on a list, alone.
func (s Service) edit(ctx context.Context, may authz.Scope, list string, fn func(*store.Tx, store.List) error) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.LockLists(); err != nil {
			return err
		}
		l, err := s.List(t, may, list)
		if err != nil {
			return err
		}
		return fn(t, l)
	})
}

// row returns a row, also a deleted one, if it is in the list and within the scope.
func (s Service) row(t *store.Tx, may authz.Scope, l store.List, row string) (store.Entity, error) {
	e, err := t.EntityByID(l.ID, row)
	if err == nil && !store.ScopeRows(may).Allows(l, e) {
		err = store.ErrNotFound
	}
	return e, err
}

func (s Service) live(t *store.Tx, may authz.Scope, l store.List, row string) (store.Entity, error) {
	e, err := s.row(t, may, l, row)
	if err == nil && e.DeletedAt > 0 {
		err = ErrRowDeleted
	}
	return e, err
}

// Row returns one row for display.
func (s Service) Row(t *store.Tx, may authz.Scope, list, row string) (store.Entity, error) {
	l, err := s.List(t, may, list)
	if err != nil {
		return store.Entity{}, err
	}
	e, err := s.row(t, may, l, row)
	e.Data = shown(l, e.Data)
	return e, err
}

// PageSize is the most rows in one page.
const PageSize = 200

// pageBytes ends a page early when its rows are very large, so that it fits in the memory of a small
// server. The row that goes over it is still in the page.
const pageBytes = 4 << 20

// Query chooses rows of a list.
type Query struct {
	// Text is what the person typed: words from the label or the values, or the ID of a row.
	Text string
	// Values are properties and the whole value they must have, however it was typed; empty means no value.
	Values map[string]string
	// Owner is an account, or "none" for rows nobody has.
	Owner    string
	Conflict bool
	Deleted  bool
	// Newest puts the newest change first instead of ordering by label.
	Newest bool
	// After is the cursor that came with the page before.
	After string
	Limit int
}

const maxWords = 8

func (q Query) check(l store.List) (store.EntityQuery, error) {
	out := store.EntityQuery{Values: map[string]string{}, Owner: q.Owner, Conflict: q.Conflict, Deleted: q.Deleted, Newest: q.Newest, Limit: q.Limit}
	if utf8.RuneCountInString(q.Text) > 200 || !isText(q.Text) {
		return out, Refused{"q", "text_invalid"}
	}
	out.Words = strings.Fields(store.Fold(q.Text))
	if len(out.Words) > maxWords {
		return out, Refused{"q", "too_many_words"}
	}
	for name, v := range q.Values {
		p := composed(name)
		if !slices.Contains(l.Properties, p) {
			return out, Refused{"p." + p, "property_unknown"}
		}
		if !isText(v) {
			return out, Refused{"p." + p, "text_invalid"}
		}
		out.Values[p] = v
	}
	if !isText(q.Owner) {
		return out, Refused{"owner", "text_invalid"}
	}
	if q.After != "" {
		b, err := base64.RawURLEncoding.DecodeString(q.After)
		if err != nil || json.Unmarshal(b, &out.After) != nil || out.After.Key == "" || !isText(out.After.Key+out.After.Sort) {
			return out, Refused{"after", "cursor_invalid"}
		}
	}
	return out, nil
}

// Rows returns one page of a list, and the cursor for the next page or "".
func (s Service) Rows(t *store.Tx, may authz.Scope, list string, q Query) (rows []store.Entity, next string, err error) {
	l, err := s.List(t, may, list)
	if err != nil {
		return nil, "", err
	}
	if q.Limit <= 0 || q.Limit > PageSize {
		q.Limit = PageSize
	}
	sq, err := q.check(l)
	if err != nil {
		return nil, "", err
	}
	rows = []store.Entity{}
	if row := cleanID(q.Text); row != "" {
		e, err := s.row(t, may, l, row)
		if errors.Is(err, store.ErrNotFound) || err == nil && (e.DeletedAt > 0) != q.Deleted {
			return rows, "", nil
		}
		e.Data = shown(l, e.Data)
		return append(rows, e), "", err
	}
	sq.Limit++ // one more than asked for tells whether there is another page
	var at store.EntityCursor
	size := 0
	err = t.EachEntity(l, store.ScopeRows(may), sq, func(e store.Entity, c store.EntityCursor) error {
		if next != "" || len(rows) == q.Limit || size > pageBytes {
			next = base64.RawURLEncoding.EncodeToString([]byte(store.JSON(at)))
			return nil
		}
		e.Data = shown(l, e.Data)
		size += rowSize(e.Label, e.Data)
		rows, at = append(rows, e), c
		return nil
	})
	return rows, next, err
}

// History returns versions of a row, newest first, from before a version (0 = the newest), and
// whether there are older ones.
func (s Service) History(t *store.Tx, may authz.Scope, list, row string, before int64) (steps []store.EntityVersion, more bool, err error) {
	l, err := s.List(t, may, list)
	if err != nil {
		return nil, false, err
	}
	e, err := s.row(t, may, l, row)
	if err != nil {
		return nil, false, err
	}
	const page = 50
	size := 0
	err = t.EachEntityVersion(e.Key, before, page+1, func(v store.EntityVersion) {
		if more = more || len(steps) == page || size > pageBytes; more {
			return
		}
		v.Data = shown(l, v.Data)
		size += rowSize(v.Label, v.Data)
		steps = append(steps, v)
	})
	return steps, more, err
}
