// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Limits of one package (contract, section 8). Sizes are those of the sealed files.
const (
	maxContent  = 20 << 20
	maxFile     = 500 << 20
	maxFiles    = 500
	maxManifest = 256 << 10
	// maxPackage is for all files together. It is maxHeld, or a package could never be finished.
	maxPackage = maxHeld
)

// Reasons in receipts. The data package adds those that depend on other records.
const (
	reasonSignature  = "bad_signature"
	reasonManifest   = "bad_manifest"
	reasonTooLarge   = "too_large"
	reasonForm       = "unknown_form"
	reasonNotAllowed = "not_allowed"
	reasonConflict   = "hash_conflict"
	reasonCannotOpen = "cannot_open"
	reasonContent    = "bad_content"
	// These put a record in quarantine. Of several, the receipt names the first in this order.
	reasonRecord      = "bad_record"
	reasonMode        = "unexpected_encryption"
	reasonNotSealed   = "not_encrypted"
	reasonRevoked     = "device_revoked"
	reasonDisabled    = "account_disabled"
	reasonFormDeleted = "form_deleted"
	reasonAccessLost  = "access_lost"
)

// Ref names a sealed file.
type Ref struct {
	SHA  string `json:"sha256"`
	Size int64  `json:"size"`
}

// Manifest is the signed description of a package (contract, section 5).
type Manifest struct {
	V        int64  `json:"v"`
	Site     string `json:"site"`
	Package  string `json:"package"`
	Kind     string `json:"kind"`
	Device   string `json:"device"`
	Account  string `json:"account"`
	Seq      int64  `json:"seq"`
	Prev     string `json:"prev"`
	IAT      int64  `json:"iat"`
	Form     string `json:"form"`
	Version  string `json:"version"`
	Instance string `json:"instance"`
	Replaces string `json:"replaces,omitempty"`
	Mode     string `json:"mode"`
	Content  Ref    `json:"content"`
	Files    []Ref  `json:"files"`
}

var (
	errManifest = errors.New("manifest does not follow the contract")
	errTooLarge = errors.New("package is over a limit")
)

// Check checks everything about a manifest that needs no database: form, limits and references.
func (m Manifest) Check() error {
	switch {
	case m.V != 1, m.Kind != "submission", m.Mode != "sealed" && m.Mode != "e2ee",
		!id.Valid(m.Package), !id.Valid(m.Form), !id.Valid(m.Version),
		m.Seq < 1 || m.Seq > 1<<53, m.Files == nil,
		m.Prev != "" && !blob.ValidHash(m.Prev),
		!InstanceText(m.Instance), m.Replaces != "" && !InstanceText(m.Replaces), m.Replaces == m.Instance:
		return errManifest
	}
	seen, all := map[string]bool{}, int64(0)
	for _, f := range append([]Ref{m.Content}, m.Files...) {
		if !blob.ValidHash(f.SHA) || f.Size < 1 || seen[f.SHA] {
			return errManifest
		}
		seen[f.SHA] = true
		if f.Size > maxFile {
			return errTooLarge
		}
		all += f.Size
	}
	if m.Content.Size > maxContent || len(m.Files) > maxFiles || all > maxPackage {
		return errTooLarge
	}
	return nil
}

// InstanceText says whether this can be the ID of a record. Most are "uuid:" and a random number, but a form may make
// its own from an answer.
func InstanceText(s string) bool {
	return s != "" && store.CheckIDs(s) == nil && utf8.ValidString(s) && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

func (m Manifest) blobs() []store.PackageBlob {
	out := []store.PackageBlob{{SHA: m.Content.SHA, Size: m.Content.Size, Content: true}}
	for _, f := range m.Files {
		out = append(out, store.PackageBlob{SHA: f.SHA, Size: f.Size})
	}
	return out
}
