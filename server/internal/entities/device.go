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
	if !authz.Can(who, authz.ListRead, l.Project) {
		if !authz.Can(who, authz.SubmissionCreate, l.Project) {
			return none, nil
		}
		if ok, err := t.ListInOpenForm(l.ID, who.Account); err != nil || !ok {
			return none, err
		}
	}
	return rowsGiven(who, l)
}

// rowsGiven says which rows a person's devices get of a list that they need: those that their role lets
// them read, or else those that the list gives to people who fill in forms.
func rowsGiven(who authz.Principal, l store.List) (none store.RowAccess, err error) {
	if read, err := authz.Decide(who, authz.ListRead, l.Project); err == nil {
		return store.ScopeRows(read), nil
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
	case "both":
		return store.OwnRows(who.Account).Or(store.MatchingRows(rules.Property, who.Properties[rules.PersonProperty])), nil
	}
	return none, nil
}

// RowsForDevice returns the pull items of rows by their keys. An item is nil when this person's devices may
// not have the row but may have had it before, so that they must be told to delete it. Rows that they can
// never have had are missing: even that such a row has changed is none of their business.
func (s Service) RowsForDevice(t *store.Tx, who authz.Principal, keys []string) (map[string]json.RawMessage, error) {
	found, err := t.EntitiesByKey(keys)
	if err != nil {
		return nil, err
	}
	byList := map[string][]store.Entity{}
	for _, e := range found {
		byList[e.List] = append(byList[e.List], e)
	}
	out := make(map[string]json.RawMessage, len(found))
	for list, rows := range byList {
		l, err := t.List(list)
		if errors.Is(err, store.ErrNotFound) {
			continue // devices drop the rows with the list
		}
		if err != nil {
			return nil, err
		}
		may, err := deviceRows(t, who, l)
		if err != nil {
			return nil, err
		}
		var gone []string
		for _, e := range rows {
			if e.DeletedAt > 0 || !may.Allows(l, e) {
				gone = append(gone, e.Key)
				continue
			}
			if out[e.Key], err = json.Marshal(struct {
				List    string            `json:"list"`
				UUID    string            `json:"uuid"`
				Label   string            `json:"label"`
				Version int64             `json:"version"`
				Owner   string            `json:"owner"`
				At      int64             `json:"at"`
				Data    map[string]string `json:"data"`
			}{e.List, e.ID, e.Label, e.Version, e.Owner, e.UpdatedAt, shown(l, e.Data)}); err != nil {
				return nil, err
			}
		}
		had, err := t.EverAllowed(l, may, gone)
		if err != nil {
			return nil, err
		}
		for key := range had {
			out[key] = nil
		}
	}
	return out, nil
}

// RowsFor pages through the rows this person's devices may have, in a fixed order, starting after
// the row with the key after. It returns their keys.
func (s Service) RowsFor(t *store.Tx, who authz.Principal, lists []string, after string, limit int) (keys []string, err error) {
	// The order is by list, then by row, so that every page can be read from an index.
	lists = slices.Compact(slices.Sorted(slices.Values(lists)))
	from := ""
	if after != "" {
		of, err := t.RowLists([]string{after})
		if err != nil {
			return nil, err
		}
		from = of[after]
	}
	for _, list := range lists {
		if list < from || len(keys) >= limit {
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
		page, err := t.EntityKeys(l, may, start, limit-len(keys))
		if err != nil {
			return nil, err
		}
		keys = append(keys, page...)
	}
	return keys, nil
}
