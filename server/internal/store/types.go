// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "encoding/json"

// Form is a form in a project. Its content is in its versions.
type Form struct {
	ID        string
	Project   string
	XMLFormID string
	Name      string
	// Status is draft (never published), open, closing (drafts may still be finished and sent) or closed.
	Status string
	// Access is "project" (everyone who may send records in the project) or "listed" (only the
	// people in form_access).
	Access         string
	CurrentVersion string
	Settings       json.RawMessage
	Encryption     FormEncryption
	CreatedAt      int64
	CreatedBy      string
	UpdatedAt      int64
	// Deleted is only ever true in what AnyForm returns.
	Deleted bool
}

// FormEncryption says to whom devices seal records of this form.
type FormEncryption struct {
	// Mode is "sealed" (the server can read records) or "e2ee" (only the organisation's key holders can).
	Mode string `json:"mode"`
	// Recipients are the organisation's own keys, for e2ee.
	Recipients []string `json:"recipients,omitempty"`
	// Holders name the people who keep the secret part of each recipient, in the same order. Only the
	// website shows them; devices do not get them.
	Holders []string `json:"holders,omitempty"`
}

// FormVersion is one version of a form. Published versions never change.
type FormVersion struct {
	ID          string
	Form        string
	Version     string
	State       string // draft or published
	Title       string
	XFormSHA    string
	XFormSize   int64
	SourceSHA   string
	SourceName  string
	Workbook    json.RawMessage // a TEXT column: write it with ?, not with JSONParam
	Unfinished  bool            // the workbook of a draft is newer than its XForm
	Schema      json.RawMessage
	Converter   json.RawMessage
	Notes       string
	CreatedAt   int64
	CreatedBy   string
	UpdatedAt   int64
	UpdatedBy   string
	PublishedAt int64
	PublishedBy string
}

// FormFile is an attachment of a form version: a stored file, or a shared list.
type FormFile struct {
	Name string
	Type string
	SHA  string
	Size int64
	List string
}

// Submission is the present state of one record. Its history is in its revisions.
type Submission struct {
	ID              string
	Project         string
	Form            string
	Version         string
	RootInstance    string
	CurrentInstance string
	Rev             int64
	Account         string
	Device          string
	Link            string
	Source          string // device, web, public, openrosa, import
	Title           string
	Data            json.RawMessage
	Review          string // received, has_issues, approved, rejected
	Mode            string // sealed or e2ee
	Quarantine      string
	Conflict        bool
	FilesMissing    int64
	CompletedAt     int64
	ReceivedAt      int64
	UpdatedAt       int64
}

// List is a shared list of people, places or things (ODK: an entity list).
type List struct {
	ID         string
	Project    string
	Name       string
	Title      string
	Properties []string
	Settings   json.RawMessage
	CreatedAt  int64
	CreatedBy  string
}
