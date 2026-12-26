// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package data holds the rules about submissions: receiving, reviewing, correcting, finding and
// deleting them.
package data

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

// File is an attachment of a record. Its content is already in the file store.
type File struct {
	Name string
	Type string
	Size int64
	SHA  string
}

// Incoming is a record that has been checked as far as its carrier can: signature, hashes, sealing.
type Incoming struct {
	Form    store.Form
	Version store.FormVersion
	Schema  *xform.Schema
	// Instance and Replaces come from the signed manifest and must equal those in Record.
	Instance string
	Replaces string
	// XML is the original record; Record is what was read from it. For end-to-end encrypted records
	// Record is nil and Content holds the sealed bytes as received.
	XML     []byte
	Record  *xform.Record
	Content []byte
	Files   []File
	Source  string // device, web, public, openrosa, import
	Account string
	Device  string
	Package string
	Link    string
	// Quarantine is a reason, found by the carrier, why a person must look at the record first.
	Quarantine string
	// ClosedAt is the device's own time of finalising, 0 if unknown.
	CompletedAt int64
}

// Outcome is what the receipt will say (contracts/osp-v1.md, section 5).
type Outcome struct {
	Status     string // accepted, duplicate, quarantined, rejected
	Reason     string
	Submission string
	Rev        int64
}

// Receive stores a record, or finds that it is already here. who is the person whose record it is.
// It returns an error only for faults worth trying again; a refusal is an Outcome.
func (s Service) Receive(t *store.Tx, who authz.Principal, in Incoming) (Outcome, error) {
	return Outcome{}, errTodo
}

// ForDevice returns the pull item "submission" for a record of this person: its review state and
// note. ok is false when it is not theirs.
func (s Service) ForDevice(t *store.Tx, who authz.Principal, submission string) (data json.RawMessage, ok bool, err error) {
	return nil, false, errTodo
}
