// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// What devices get of a list, and why:
//
//   - People who may read lists (list.read) get the rows their role allows.
//   - Everyone else who may fill in a form that uses the list gets the rows its settings allow.
//   - Nobody else gets anything.

// VisibleLists lists the IDs of the lists this person's devices need: those used by the forms they
// may fill in, and those they may read.
func (s Service) VisibleLists(t *store.Tx, who authz.Principal, forms []string) ([]string, error) {
	out, err := t.ListsOfForms(forms)
	if err != nil {
		return nil, err
	}
	projects, all := authz.Projects(who)
	ls, err := t.Lists(projects, all)
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		if authz.Can(who, authz.ListRead, l.Project) {
			out = append(out, l.ID)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// ListForDevice returns the pull item of a list.
func (s Service) ListForDevice(t *store.Tx, list string) (json.RawMessage, error) {
	l, err := t.List(list)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Project    string   `json:"project"`
		Name       string   `json:"name"`
		Title      string   `json:"title"`
		Properties []string `json:"properties"`
	}{l.Project, l.Name, l.Title, l.Properties})
}

// deviceRows says which rows of a list this person's devices may have.
func deviceRows(t *store.Tx, who authz.Principal, l store.List) (none store.RowAccess, err error) {
	if read, err := authz.Decide(who, authz.ListRead, l.Project); err == nil {
		return store.ScopeRows(read), nil
	}
	if !authz.Can(who, authz.SubmissionCreate, l.Project) {
		return none, nil
	}
	if ok, err := t.ListInOpenForm(l.ID, who.Account); err != nil || !ok {
		return none, err
	}
	rules, err := l.Rules()
	if err != nil {
		return none, err
	}
	switch rules.Access {
	case "all":
		return store.EveryRow(), nil
	case "owner":
		return store.OwnRows(who.Account), nil
	case "match":
		return store.MatchingRows(rules.Property, who.Properties[rules.PersonProperty]), nil
	}
	return none, nil
}

// RowsForDevice returns the pull items of rows by ID. Rows this person may not have are missing; a device
// that had one must be told to delete it.
func (s Service) RowsForDevice(t *store.Tx, who authz.Principal, rows []string) (map[string]json.RawMessage, error) {
	found, err := t.EntitiesByID(rows)
	if err != nil {
		return nil, err
	}
	type access struct {
		list store.List
		may  store.RowAccess
	}
	lists := map[string]access{}
	out := make(map[string]json.RawMessage, len(found))
	for _, e := range found {
		a, ok := lists[e.List]
		if !ok {
			a.list, err = t.List(e.List)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			if err == nil {
				if a.may, err = deviceRows(t, who, a.list); err != nil {
					return nil, err
				}
			}
			lists[e.List] = a
		}
		if e.DeletedAt > 0 || !a.may.Allows(a.list, e) {
			continue
		}
		if out[e.ID], err = json.Marshal(struct {
			List    string            `json:"list"`
			UUID    string            `json:"uuid"`
			Label   string            `json:"label"`
			Version int64             `json:"version"`
			Owner   string            `json:"owner"`
			Data    map[string]string `json:"data"`
		}{e.List, e.ID, e.Label, e.Version, e.Owner, shown(a.list, e.Data)}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// RowsFor pages through the rows this person's devices may have, in a fixed order, starting after
// the row with ID after.
func (s Service) RowsFor(t *store.Tx, who authz.Principal, lists []string, after string, limit int) (ids []string, err error) {
	// The order is by list, then by row, so that every page can be read from an index.
	lists = slices.Compact(slices.Sorted(slices.Values(lists)))
	from := ""
	if after != "" {
		e, err := t.EntityByID(after)
		if err != nil {
			return nil, err
		}
		from = e.List
	}
	for _, list := range lists {
		if list < from || len(ids) >= limit {
			continue
		}
		l, err := t.List(list)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		may, err := deviceRows(t, who, l)
		if err != nil {
			return nil, err
		}
		start := ""
		if list == from {
			start = after
		}
		page, err := t.EntityIDs(l, may, start, limit-len(ids))
		if err != nil {
			return nil, err
		}
		ids = append(ids, page...)
	}
	return ids, nil
}
