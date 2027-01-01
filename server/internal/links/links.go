// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package links lets people without an account fill in a form by a link (contracts/public-v1.md). The office
// makes and looks after links; whoever has one opens the form, seals the answers in the browser and sends them.
//
// Nothing about a visitor is stored or logged: no network address, no browser. Limits for an address are in
// memory only.
package links

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/recent"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Service holds the rules about links.
type Service struct {
	Site    *site.Site
	Records data.Service
	Forms   forms.Service
	Lists   entities.Service
	// Network says from which network a request comes, for limits; see people.Origin.Network.
	Network func(*http.Request) string

	pace    *recent.Pace
	records *pool
	files   *pool
	unused  *unused
	solve   *recent.Map[bool] // sums that were solved, by their number
	spent   *recent.Map[int]  // how many records came with a pass that was earned with a sum
	lists   *lists
	// work holds one entry for each record that is being opened.
	work chan struct{}
}

// New returns the service of a site.
func New(s *site.Site, records data.Service) *Service {
	return &Service{Site: s, Records: records, Forms: forms.Service{Site: s}, Lists: entities.Service{Site: s},
		Network: func(r *http.Request) string { return r.RemoteAddr },
		pace:    recent.NewPace(s.Clock, 20_000), records: newRecordPool(), files: newFilePool(), unused: newUnused(s.Clock), solve: recent.New[bool](20_000), spent: recent.New[int](20_000),
		lists: &lists{made: map[string]*list{}}, work: make(chan struct{}, min(8, max(2, runtime.GOMAXPROCS(0))))}
}

// Kinds of link.
const (
	ModeOpen   = "open"
	ModeOnce   = "once"
	ModePerson = "person"
)

// States of a link.
const (
	Active  = "active"
	Paused  = "paused"
	Revoked = "revoked"
)

// LinkSettings say what a link allows (contracts/public-v1.md, section 2).
type LinkSettings struct {
	Mode       string `json:"mode"`
	OpensAt    int64  `json:"opens_at"`
	ClosesAt   int64  `json:"closes_at"`
	MaxRecords int64  `json:"max_records"`
	PerHour    int64  `json:"per_hour"`
	Question   bool   `json:"question"`
	KeepDrafts bool   `json:"keep_drafts"`
	ShareLists bool   `json:"share_lists"`
	MaxFileMB  int64  `json:"max_file_mb"`
	Intro      string `json:"intro"`
	Thanks     string `json:"thanks"`
	Follow     string `json:"follow"`
	// List is the shared list whose rows are the persons, for ModePerson.
	List string `json:"list"`
	// Prefill names for questions (paths) the property of the row that is their first answer.
	Prefill map[string]string `json:"prefill"`
}

// DefaultSettings are those of a new link.
func DefaultSettings() LinkSettings {
	return LinkSettings{Mode: ModeOpen, PerHour: 60, KeepDrafts: true, MaxFileMB: 20, Prefill: map[string]string{}}
}

func settingsOf(l store.PublicLink) (LinkSettings, error) {
	s := DefaultSettings()
	return s, json.Unmarshal(l.Settings, &s)
}

const (
	maxName    = 100
	maxIntro   = 4000
	maxThanks  = 2000
	maxFollow  = 1000
	maxPrefill = 100
	// MaxPerForm is how many links that were not revoked a form may have.
	MaxPerForm = 200
	// MaxPeople is how many single persons one link may have.
	MaxPeople = 50_000

	// The properties of every row, by the names that Prefill uses for them.
	rowLabel = "label"
	rowName  = "name"
)

// FieldError is something wrong with one field that a person has filled in. Reason is a code; the website has
// the words.
type FieldError struct{ Field, Reason string }

func (e FieldError) Error() string { return e.Field + ": " + e.Reason }

// Problems that concern more than one field.
var (
	ErrRevoked  = errors.New("link_revoked")
	ErrTooMany  = errors.New("too_many_links")
	ErrAnswered = errors.New("link_not_answered")
	ErrNoPeople = errors.New("link_not_for_people")
)

func (s LinkSettings) check() error {
	length := func(field, text string, most int) error {
		if utf8.RuneCountInString(text) > most {
			return FieldError{field, "length"}
		}
		return nil
	}
	switch {
	case s.Mode != ModeOpen && s.Mode != ModeOnce && s.Mode != ModePerson:
		return FieldError{"mode", "choice"}
	case s.OpensAt < 0:
		return FieldError{"opens_at", "range"}
	case s.ClosesAt < 0:
		return FieldError{"closes_at", "range"}
	case s.OpensAt > 0 && s.ClosesAt > 0 && s.ClosesAt <= s.OpensAt:
		return FieldError{"closes_at", "before_start"}
	case s.MaxRecords < 0 || s.MaxRecords > 10_000_000:
		return FieldError{"max_records", "range"}
	case s.PerHour < 1 || s.PerHour > 10_000:
		return FieldError{"per_hour", "range"}
	case s.MaxFileMB < 1 || s.MaxFileMB > site.MaxFile>>20:
		return FieldError{"max_file_mb", "range"}
	case s.Follow != "" && !validFollow(s.Follow):
		return FieldError{"follow", "https_address"}
	case s.Mode == ModePerson && s.List == "":
		return FieldError{"list", "required"}
	case s.Mode != ModePerson && s.List != "":
		return FieldError{"list", "not_for_mode"}
	case s.Mode != ModePerson && len(s.Prefill) > 0:
		return FieldError{"prefill", "not_for_mode"}
	case len(s.Prefill) > maxPrefill:
		return FieldError{"prefill", "too_many"}
	}
	return errors.Join(length("intro", s.Intro, maxIntro), length("thanks", s.Thanks, maxThanks), length("follow", s.Follow, maxFollow))
}

// validFollow says whether a page may be the one to go on to. Only https: anything else, such as
// javascript:, could act in the name of this website.
func validFollow(text string) bool {
	u, err := url.Parse(text)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// checkForm checks what depends on the form and on the list. before are the settings until now, or nil for a new
// link: what nobody changes now, and what the page of a change does not even show, must not keep somebody from
// changing the rest. It may have become wrong by itself: with a new version of the form, or for somebody who may
// look after the link and may not see the list. What a link takes does not depend on this check: see blocked.
func (s *Service) checkForm(t *store.Tx, may authz.Principal, f store.Form, st LinkSettings, before *LinkSettings) error {
	if f.CurrentVersion == "" {
		return FieldError{"form", "not_published"}
	}
	seesLists := func() bool {
		scope, err := authz.Decide(may, authz.ListRead, f.Project)
		return err == nil && store.ScopeRows(scope).All()
	}
	if before == nil || before.ShareLists != st.ShareLists {
		reads, err := entities.FormReads(t, f.CurrentVersion)
		if err != nil {
			return err
		}
		switch {
		case len(reads) > 0 && !st.ShareLists:
			return FieldError{"share_lists", "form_reads_list"}
		case len(reads) > 0 && !seesLists():
			return FieldError{"share_lists", "not_yours_to_share"}
		}
		for _, l := range reads {
			if all, err := forAll(l); err != nil || !all {
				return errors.Join(err, FieldError{"share_lists", "list_limited"})
			}
		}
	}
	if st.Mode != ModePerson || before != nil && maps.Equal(before.Prefill, st.Prefill) {
		return nil
	}
	if !seesLists() {
		return FieldError{"list", "not_yours_to_share"}
	}
	l, err := t.List(st.List)
	if errors.Is(err, store.ErrNotFound) || err == nil && l.Project != f.Project {
		return FieldError{"list", "choice"}
	}
	if err != nil {
		return err
	}
	_, _, schema, err := s.Forms.Version(t, f.CurrentVersion)
	if err != nil {
		return err
	}
	for path, property := range st.Prefill {
		field, ok := schema.Field(path)
		if !ok || field.Kind != xform.KindValue {
			return FieldError{"prefill", "question_unknown"}
		}
		if !hasProperty(l, property) {
			return FieldError{"prefill", "property_unknown"}
		}
	}
	return nil
}

// forAll says whether the rules of a list give all of its rows to everyone who fills in a form.
func forAll(l store.List) (bool, error) {
	rules, err := l.Rules()
	return rules.Access == "all", err
}

func hasProperty(l store.List, name string) bool {
	if name == rowLabel || name == rowName {
		return true
	}
	for _, p := range l.Properties {
		if p == name {
			return true
		}
	}
	return false
}

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > maxName {
		return "", FieldError{"name", "length"}
	}
	return name, nil
}

// hash is the stored form of a token. It is keyed, so a copy of the database alone does not let anybody check
// whether a token that they have found somewhere belongs here.
func (s *Service) hash(token string) string {
	return hex.EncodeToString(mac(s.Site.Keys.MAC("public-links"), token))
}

func mac(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}

// principal is whoever answers by a link: somebody who may send records of its project and nothing else. That it
// is only for one form is for the caller to check.
func principal(l store.PublicLink) authz.Principal {
	send := []authz.Cap{authz.SubmissionCreate}
	return authz.Principal{Kind: "link", Via: l.ID, Name: l.Name, Only: send, OnlyProject: l.Project,
		Grants: []authz.Grant{{Project: l.Project, Caps: send, Rows: authz.AllRows}}}
}
