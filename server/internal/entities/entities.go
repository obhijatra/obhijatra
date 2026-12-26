// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package entities holds the rules about shared lists of people, places and things, which forms use
// and update. ODK calls the rows entities; a row that is followed over time is a case.
package entities

import (
	"encoding/json"
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Service applies the rules.
type Service struct{ Site *site.Site }

var errTodo = errors.New("not built yet")

// Source says what caused a change to a row.
type Source struct {
	Submission string
	Account    string
	Device     string
	At         int64
}

// Apply carries out what a record asks of the project's lists, in the same transaction that stores
// the record. A change that cannot be made (unknown list, missing label) is reported in problems and
// never stops the record from being stored.
func (s Service) Apply(t *store.Tx, project string, changes []xform.EntityChange, from Source) (problems []string, err error) {
	return nil, nil
}

// VisibleLists lists the IDs of the lists this person's devices need: those used by the forms they
// may fill in, and those they may read.
func (s Service) VisibleLists(t *store.Tx, who authz.Principal, forms []string) ([]string, error) {
	return nil, errTodo
}

// ListForDevice returns the pull item of a list.
func (s Service) ListForDevice(t *store.Tx, list string) (json.RawMessage, error) {
	return nil, errTodo
}

// RowForDevice returns the pull item of one row, or ok false when this person may not have it.
func (s Service) RowForDevice(t *store.Tx, who authz.Principal, row string) (data json.RawMessage, ok bool, err error) {
	return nil, false, errTodo
}

// RowsFor pages through the rows this person's devices may have, in a fixed order, starting after
// the row with ID after.
func (s Service) RowsFor(t *store.Tx, who authz.Principal, lists []string, after string, limit int) (ids []string, err error) {
	return nil, errTodo
}
