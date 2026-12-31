// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import "maps"

// Problem is something a person can put right. The website has the wording for its codes.
type Problem struct {
	Code string
	// Fields says what is wrong with parts of the request; for files_missing, which files.
	Fields map[string]string
	// Detail names a place in the form. It never holds answers.
	Detail string
}

func (p Problem) Error() string { return p.Code + ": " + p.Detail }

// Is compares codes, so that errors.Is works although Problem holds a map.
func (p Problem) Is(other error) bool {
	o, ok := other.(Problem)
	return ok && o.Code == p.Code && maps.Equal(o.Fields, p.Fields)
}

// Problems with the state a form is in, as opposed to what was sent.
var (
	ErrFormIDTaken     = Problem{Code: "form_id_taken"}
	ErrFormIDChanged   = Problem{Code: "form_id_changed"}
	ErrDraftChanged    = Problem{Code: "draft_changed"}
	ErrNoDraft         = Problem{Code: "no_draft"}
	ErrUnfinished      = Problem{Code: "draft_unfinished"}
	ErrWarnings        = Problem{Code: "warnings_unconfirmed"}
	ErrDangers         = Problem{Code: "dangers_unconfirmed"}
	ErrNotPublished    = Problem{Code: "not_published"}
	ErrEncryptionFixed = Problem{Code: "encryption_fixed"}
	// ErrListsEncrypted: the server could not read what the records change in the lists.
	ErrListsEncrypted = Problem{Code: "lists_encrypted"}
	// ErrListsEarlier is the same for an earlier version, with which phones may still finish records.
	ErrListsEarlier = Problem{Code: "lists_encrypted_earlier"}
	ErrArchived     = Problem{Code: "project_archived"}
)

func invalid(field, code string) Problem {
	return Problem{Code: "invalid", Fields: map[string]string{field: code}}
}
