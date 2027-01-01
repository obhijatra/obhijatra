// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package entities holds the rules about shared lists of people, places and things, which forms use
// and update. ODK calls the rows entities; a row that is followed over time is a case.
//
// The names and the meaning of versions follow the ODK entities specification
// (https://getodk.github.io/xforms-spec/entities), so that forms made for it work unchanged.
package entities

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xmlname"
)

// Service applies the rules.
type Service struct{ Site *site.Site }

// Source says what caused a change to a row.
type Source struct {
	Submission string
	// Rev is the revision of the record that asks for it.
	Rev     int64
	Account string
	Device  string
	At      int64
	// Waits keeps the changes until a person has decided about the record or the revision: Accept, Refuse
	// or Replace.
	Waits bool
}

// Limits.
const (
	MaxProperties = 100
	MaxRow        = 1 << 20 // bytes of label, property names and values together
	MaxLabel      = 500     // letters
	MaxName       = 100     // letters in the name of a list or property
	MaxTitle      = 120     // letters
	MaxImport     = 200_000 // rows in one file

	// HoldFor is how long a change waits for another one before people are asked about it.
	HoldFor = 5 * 24 * time.Hour
)

// Refused is an answer to something a person can put right. Field is the part of the request that
// is wrong, or empty when the state of the list or row is in the way. Code is for the wording.
type Refused struct{ Field, Code string }

func (r Refused) Error() string { return r.Field + " " + r.Code }

// Reasons that concern the state of a list or row.
var (
	ErrRowChanged    = Refused{Code: "row_changed"}
	ErrRowDeleted    = Refused{Code: "row_deleted"}
	ErrRowExists     = Refused{Code: "row_exists"}
	ErrListInUse     = Refused{Code: "list_in_use"}
	ErrListHasLinks  = Refused{Code: "list_has_links"}
	ErrPropertyInUse = Refused{Code: "property_in_use"}
	ErrOutsideRows   = Refused{Code: "outside_rows"}
)

// isName reports whether s can be the name of a field in a form.
func isName(s string) bool { return xmlname.Is(s) && utf8.RuneCountInString(s) <= MaxName }

// CheckListName applies the rules of ODK for the name of a list, which is also the name of the file
// that forms read it from.
func CheckListName(s string) error {
	if !isName(s) || strings.Contains(s, ".") || strings.HasPrefix(s, "__") {
		return Refused{"name", "list_name_invalid"}
	}
	return nil
}

// CheckPropertyName applies the rules of ODK for the name of a property.
func CheckPropertyName(s string) error {
	switch {
	case !isName(s) || strings.HasPrefix(s, "__"):
		return Refused{"properties", "property_name_invalid"}
	case strings.EqualFold(s, "name") || strings.EqualFold(s, "label"):
		return Refused{"properties", "property_name_reserved"}
	}
	return nil
}

// addProperties returns the properties with new ones at the end.
func addProperties(have, more []string) ([]string, error) {
	out := append([]string{}, have...)
	for _, p := range more {
		p = composed(p)
		if err := CheckPropertyName(p); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(out, func(o string) bool { return strings.EqualFold(o, p) })
		switch {
		case i < 0:
			out = append(out, p)
		case out[i] != p:
			// "Age" beside "age" is a slip of the keyboard, and spreadsheets cannot tell them apart.
			return nil, Refused{"properties", "property_name_case"}
		}
	}
	if len(out) > MaxProperties {
		return nil, Refused{"properties", "too_many_properties"}
	}
	return out, nil
}

// isText reports whether a value can be stored: PostgreSQL has no place for the character NUL.
func isText(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

// composed brings text into the one spelling that everything inside has, because the same word can be typed
// in two ways that look alike (contracts/xform-profile.md, section 3). It belongs wherever names, labels and
// values come in. What is there from before may be spelled as it was typed, so comparing needs it too.
func composed(s string) string { return spelling.Kept(s) }

// cleanTitle puts a person's wording on one line.
func cleanTitle(s string) (string, error) {
	s = composed(strings.Join(strings.Fields(s), " "))
	if s == "" || utf8.RuneCountInString(s) > MaxTitle || !isText(s) {
		return "", Refused{"title", "title_invalid"}
	}
	return s, nil
}

func cleanLabel(s string) (string, error) {
	s = composed(strings.TrimSpace(s))
	switch {
	case s == "":
		return "", Refused{"label", "label_missing"}
	case utf8.RuneCountInString(s) > MaxLabel:
		return "", Refused{"label", "label_too_long"}
	case !isText(s):
		return "", Refused{"label", "text_invalid"}
	}
	return s, nil
}

// cleanID brings the ID of a row into the form it is stored in, or returns "". Forms made for ODK
// may write "uuid:" in front of it.
func cleanID(s string) string {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "uuid:")
	if !id.Valid(s) {
		return ""
	}
	return s
}

func rowSize(label string, data map[string]string) int {
	n := len(label)
	for k, v := range data {
		n += len(k) + len(v)
	}
	return n
}

// shown returns a row with only the properties its list still has. The values of a property that was
// taken away stay in the database and come back with it.
func shown(l store.List, data map[string]string) map[string]string {
	out := make(map[string]string, len(data))
	for _, p := range l.Properties {
		if v := data[p]; v != "" {
			out[p] = v
		}
	}
	return out
}

// everyRow refuses people whose role is limited to some rows, for work that concerns a whole list.
func everyRow(s authz.Scope) error {
	if !store.ScopeRows(s).All() {
		return authz.ErrDenied
	}
	return nil
}
