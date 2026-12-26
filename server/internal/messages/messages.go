// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package messages holds the rules about notes from the office to the people of a project, which
// they read on their devices.
package messages

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Problems a person can do something about. The text is a code; the website has the wording.
var (
	ErrTitle    = errors.New("title_invalid")
	ErrBody     = errors.New("message_length")
	ErrAudience = errors.New("not_available")
	ErrRole     = errors.New("role_empty")
	ErrNobody   = errors.New("required")
	ErrPerson   = errors.New("person_invalid")
	// Both are for someone whose role covers only some of the people.
	ErrEveryone = errors.New("person_needed")
	ErrOutside  = errors.New("person_outside")
)

// Limits: letters of the texts, and people chosen one by one.
const (
	MaxTitle  = 120
	MaxBody   = 2000
	MaxPeople = 1000
)

// To says who a message is for: everyone in the project, those who have a role in it now, or certain
// people.
type To struct {
	Audience string
	Role     string
	People   []string
}

// PageSize is the number of messages in one page.
const PageSize = 50

// Service applies the rules.
type Service struct{ Site *site.Site }

// Send sends a message to people of the project the scope is for. The title may be empty. Someone
// limited to certain rows reaches only the people whose records they may see, and names each of them.
func (s Service) Send(ctx context.Context, may authz.Scope, to To, title, body, ip string) (out store.Message, err error) {
	m := store.Message{ID: id.New(), Project: may.Project(), Audience: to.Audience, Title: strings.Join(strings.Fields(title), " "),
		Body: strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")), CreatedAt: s.Site.Clock.Ms(), CreatedBy: may.Who().Account}
	if utf8.RuneCountInString(m.Title) > MaxTitle || !plain(m.Title) {
		return m, ErrTitle
	}
	if m.Body == "" || utf8.RuneCountInString(m.Body) > MaxBody || !plain(m.Body) {
		return m, ErrBody
	}
	return out, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		people, err := s.people(t, may, &m, to)
		if err != nil {
			return err
		}
		if err := t.CreateMessage(m, people); err != nil {
			return err
		}
		if err := t.Changed("message", m.ID, m.Project, ""); err != nil {
			return err
		}
		if err := audit.Append(t, m.CreatedAt, may.Who(), audit.Event{Action: "message.sent", ObjectKind: "message", ObjectID: m.ID, Project: m.Project, IP: ip,
			Details: map[string]any{"to": m.Audience, "role": m.Role, "people": len(people)}}); err != nil {
			return err
		}
		out, err = t.Message(m.ID, m.CreatedAt)
		return err
	})
}

// people returns whom a message is for one by one, or nobody for everyone.
func (s Service) people(t *store.Tx, may authz.Scope, m *store.Message, to To) ([]string, error) {
	if len(may.Rows()) > 0 && (to.Audience == "everyone" || to.Audience == "role") {
		return nil, ErrEveryone
	}
	switch to.Audience {
	case "everyone":
		return nil, nil
	case "role":
		m.Role = to.Role
		people, err := t.WithRole(m.Project, to.Role, m.CreatedAt)
		if err == nil && len(people) == 0 {
			err = ErrRole
		}
		return people, err
	case "people":
		people := slices.Compact(slices.Sorted(slices.Values(to.People)))
		if len(people) == 0 {
			return nil, ErrNobody
		}
		if len(people) > MaxPeople {
			return nil, ErrPerson
		}
		for _, p := range people {
			if err := s.inProject(t, p, m.Project); err != nil {
				return nil, err
			}
			if ok, err := t.WithinLimit(may, p); err != nil || !ok {
				return nil, cmp.Or(err, ErrOutside)
			}
		}
		return people, nil
	}
	return nil, ErrAudience
}

// plain reports whether s is text without control characters, except line breaks and tabs.
func plain(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' })
}

func (s Service) inProject(t *store.Tx, account, project string) error {
	if !id.Valid(account) {
		return ErrPerson
	}
	a, err := t.Account(account)
	if errors.Is(err, store.ErrNotFound) {
		return ErrPerson
	}
	if err != nil {
		return err
	}
	p, err := t.Principal(a, s.Site.Clock.Ms())
	if err == nil && !authz.Can(p, authz.ProjectRead, project) {
		err = ErrPerson
	}
	return err
}

// List returns a page of the project's messages, newest first, from before the one with ID before,
// and whether there are older ones.
func (s Service) List(t *store.Tx, may authz.Scope, before string) (page []store.Message, more bool, err error) {
	page, err = t.Messages(may, before, PageSize+1, s.Site.Clock.Ms())
	if more = len(page) > PageSize; more {
		page = page[:PageSize]
	}
	return page, more, err
}

// Get returns one message with everyone it is for, as far as the scope reaches.
func (s Service) Get(t *store.Tx, may authz.Scope, message string) (m store.Message, to []store.Receiver, err error) {
	now := s.Site.Clock.Ms()
	if m, err = t.MessageIn(may, message, now); err != nil {
		return m, nil, err
	}
	to, err = t.Receivers(may, m, now)
	return m, to, err
}

// Delete takes a message back, also from devices that have it. Someone limited to certain rows can
// take back what they sent themselves and what went only to their own people.
func (s Service) Delete(ctx context.Context, may authz.Scope, message, ip string) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		m, err := t.MessageIn(may, message, now)
		if err != nil {
			return err
		}
		if len(may.Rows()) > 0 && m.CreatedBy != may.Who().Account {
			to, err := t.Receivers(may, m, now)
			if err != nil {
				return err
			}
			if m.Audience == "everyone" || int64(len(to)) < m.People {
				return authz.ErrDenied
			}
		}
		if err := t.DeleteMessage(m.ID); err != nil {
			return err
		}
		if err := t.Removed("message", m.ID, m.Project, ""); err != nil {
			return err
		}
		return audit.Append(t, now, may.Who(), audit.Event{Action: "message.deleted", ObjectKind: "message", ObjectID: m.ID, Project: m.Project, IP: ip})
	})
}
