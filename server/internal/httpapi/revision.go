// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// A page saves a person, a list or a project as a whole, with everything it does not show and everything
// that somebody else has changed since it was opened. So each thing that is saved like this has a revision,
// which differs as soon as one of the saved values does. The page sends the one it saw, and the server
// refuses when that is not the present one. Rows of lists and records have numbers of their own for this,
// and drafts of forms the time at which they were saved.

var errChanged = Problem{Status: http.StatusConflict, Code: "changed_meanwhile"}

// revisionOf makes the revision of a thing with these values.
func revisionOf(values ...any) string {
	b, err := json.Marshal(values)
	if err != nil {
		panic(err) // they come from JSON
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// saw lets r save only while now says that the thing is as the page saw it. It is asked in the
// transaction that saves, so nobody comes in between; the handler passes on r.Ctx() as always.
func (r *Req) saw(revision string, now func(*store.Tx) (string, error)) {
	r.Request = r.WithContext(store.Also(r.Context(), func(t *store.Tx) error {
		present, err := now(t)
		if err == nil && present != revision {
			err = errChanged
		}
		return err
	}))
}

func personRevision(a store.Account) string {
	if a.Properties == nil {
		a.Properties = map[string]string{}
	}
	return revisionOf(a.Name, a.Email, a.Language, a.Status, a.Properties)
}

func roleRevision(r store.Role) string { return revisionOf(r.Name, r.Description, r.Caps) }

func projectRevision(p store.Project) string {
	return revisionOf(p.Name, p.Description, p.Colour, p.Status)
}

func listRevision(title string, s store.ListSettings) string { return revisionOf(title, s) }

// formRevision is about all that is set for a form without a new version, except who is on its list.
func formRevision(f store.Form, s forms.Settings) string {
	return revisionOf(f.Name, f.Status, f.Access, s, f.Encryption)
}

func peopleRevision(access string, people []FormPersonOut) string {
	ids := make([]string, len(people))
	for i, p := range people {
		ids[i] = p.ID
	}
	slices.Sort(ids) // they come in the order of their names
	return revisionOf(access, ids)
}
