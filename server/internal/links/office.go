// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/csvguard"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// This file is what the office does with links. Every function takes the outcome of the check that the caller
// may look after the links of the project.

// Link is a link with what is known about it.
type Link struct {
	store.PublicLink
	Settings LinkSettings
	// Blocked says why the link takes nothing at the moment although it is active, or is empty: "form",
	// "project" or "lists".
	Blocked string
}

// tokenPlace is where a token stands in the database, for its encryption.
func tokenPlace(table, id string) string { return table + "|token|" + id }

func (s *Service) newToken(table, of string) (token, hash string, sealed []byte, err error) {
	token = id.Token(16)
	sealed, err = s.Site.Keys.EncryptSecret(tokenPlace(table, of), []byte(token))
	return token, s.hash(token), sealed, err
}

// Address is the address to give to people, or empty for links for single persons.
func (s *Service) Address(site string, l store.PublicLink) (string, error) {
	if len(l.Token) == 0 {
		return "", nil
	}
	return s.address(site, "public_links", l.ID, l.Token)
}

func (s *Service) address(site, table, of string, sealed []byte) (string, error) {
	token, err := s.Site.Keys.DecryptSecret(tokenPlace(table, of), sealed)
	return site + "/f/#" + string(token), err
}

// Read returns a link of the project.
func (s *Service) Read(t *store.Tx, may authz.Scope, link string) (Link, error) {
	l, err := t.CountedPublicLink(link)
	if err == nil && (l.Project != may.Project() || !may.OK()) {
		err = store.ErrNotFound
	}
	if err != nil {
		return Link{}, err
	}
	return s.known(t, l)
}

// OfForm lists the links of a form, newest first.
func (s *Service) OfForm(t *store.Tx, may authz.Scope, form string) ([]Link, error) {
	if _, err := formOf(t, may, form); err != nil {
		return nil, err
	}
	ls, err := t.PublicLinks(form)
	out := make([]Link, len(ls))
	for i, l := range ls {
		if err == nil {
			out[i], err = s.known(t, l)
		}
	}
	return out, err
}

func (s *Service) known(t *store.Tx, l store.PublicLink) (Link, error) {
	st, err := settingsOf(l)
	if err != nil {
		return Link{}, err
	}
	f, err := t.AnyForm(l.Form)
	if err != nil {
		return Link{}, err
	}
	blocked, err := blocked(t, st, f)
	return Link{l, st, blocked}, err
}

func formOf(t *store.Tx, may authz.Scope, form string) (store.Form, error) {
	f, err := t.Form(form)
	if err == nil && (f.Project != may.Project() || !may.OK()) {
		err = store.ErrNotFound
	}
	return f, err
}

// Create makes a link to a form.
func (s *Service) Create(ctx context.Context, may authz.Scope, form, name string, st LinkSettings, ip string) (link string, err error) {
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	if err := st.check(); err != nil {
		return "", err
	}
	l := store.PublicLink{ID: id.New(), Name: name, Form: form, Status: Active, CreatedBy: may.Who().Account}
	if st.Mode != ModePerson {
		if _, l.Hash, l.Token, err = s.newToken("public_links", l.ID); err != nil {
			return "", err
		}
	}
	return l.ID, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		f, err := formOf(t, may, form)
		if err != nil {
			return err
		}
		if n, err := t.LivePublicLinks(form); err != nil {
			return err
		} else if n >= MaxPerForm {
			return ErrTooMany
		}
		if st.Mode == ModePerson {
			// Nobody deletes the list in the meantime: entities.Service.DeleteList.
			if err := t.LockLists(); err != nil {
				return err
			}
		}
		if err := s.checkForm(t, may.Who(), f, st, nil); err != nil {
			return err
		}
		now := s.Site.Clock.Ms()
		l.Project, l.Settings, l.CreatedAt, l.UpdatedAt = f.Project, json.RawMessage(store.JSON(st)), now, now
		if err := t.CreatePublicLink(l); err != nil {
			return err
		}
		return s.log(t, may, l, "link.made", ip, about(st))
	})
}

// Change gives a link another name and other settings. What kind of link it is, and for whom, stays.
func (s *Service) Change(ctx context.Context, may authz.Scope, link, name string, st LinkSettings, ip string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if err := st.check(); err != nil {
		return err
	}
	return s.change(ctx, may, link, func(t *store.Tx, l *Link) error {
		if st.Mode != l.Settings.Mode {
			return FieldError{"mode", "fixed"}
		}
		if st.List != l.Settings.List {
			return FieldError{"list", "fixed"}
		}
		f, err := t.Form(l.Form)
		if err != nil {
			return err
		}
		if err := s.checkForm(t, may.Who(), f, st, &l.Settings); err != nil {
			return err
		}
		l.Name, l.PublicLink.Settings = name, json.RawMessage(store.JSON(st))
		return s.log(t, may, l.PublicLink, "link.updated", ip, about(st))
	})
}

// about is what the audit log says about the settings: what opens the form to whom, without the texts.
func about(st LinkSettings) map[string]any {
	return map[string]any{"mode": st.Mode, "opens_at": st.OpensAt, "closes_at": st.ClosesAt, "max_records": st.MaxRecords, "share_lists": st.ShareLists, "list": st.List}
}

// SetStatus pauses a link, lets it go on, or ends it for good.
func (s *Service) SetStatus(ctx context.Context, may authz.Scope, link, status, ip string) error {
	action, ok := map[string]string{Active: "link.resumed", Paused: "link.paused", Revoked: "link.revoked"}[status]
	if !ok {
		return FieldError{"status", "choice"}
	}
	return s.change(ctx, may, link, func(t *store.Tx, l *Link) error {
		if l.Status == status {
			return nil
		}
		l.Status = status
		if status == Revoked {
			l.RevokedAt = s.Site.Clock.Ms()
		}
		return s.log(t, may, l.PublicLink, action, ip, nil)
	})
}

// change lets fn change a link that was not revoked, and saves it.
func (s *Service) change(ctx context.Context, may authz.Scope, link string, fn func(*store.Tx, *Link) error) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		l, err := s.Read(t, may, link)
		if err != nil {
			return err
		}
		if l.Status == Revoked {
			return ErrRevoked
		}
		if err := fn(t, &l); err != nil {
			return err
		}
		l.UpdatedAt = s.Site.Clock.Ms()
		return t.SavePublicLink(l.PublicLink)
	})
}

func (s *Service) log(t *store.Tx, may authz.Scope, l store.PublicLink, action, ip string, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["form"] = l.Form
	return audit.Append(t, s.Site.Clock.Ms(), may.Who(), audit.Event{Action: action, ObjectKind: "link", ObjectID: l.ID, Project: l.Project, Details: details, IP: ip})
}

// Person is somebody with a link of their own.
type Person struct {
	store.LinkPerson
	Address string
	// Entity is what the shared list says about them now, or empty if it does not have them any more.
	Entity store.Entity
}

// peopleOf returns a link for single persons and its list, for somebody who may see every row of that.
func (s *Service) peopleOf(t *store.Tx, may authz.Scope, link string) (Link, store.List, error) {
	l, err := s.Read(t, may, link)
	if err != nil {
		return l, store.List{}, err
	}
	if l.Settings.Mode != ModePerson {
		return l, store.List{}, ErrNoPeople
	}
	scope, err := authz.Decide(may.Who(), authz.ListRead, l.Project)
	if err != nil {
		return l, store.List{}, err
	}
	if !store.ScopeRows(scope).All() {
		return l, store.List{}, authz.ErrDenied
	}
	list, _, err := t.AnyList(l.Settings.List)
	return l, list, err
}

// AddPeople makes a link for each row of the list that has none yet, at most portion at a time, and says how many
// it made and whether there are more to come.
func (s *Service) AddPeople(ctx context.Context, may authz.Scope, link, ip string) (made int, more bool, err error) {
	const portion = 1000
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		l, list, err := s.peopleOf(t, may, link)
		if err != nil {
			return err
		}
		if l.Status == Revoked {
			return ErrRevoked
		}
		if err := t.LockPublicLink(l.ID); err != nil {
			return err
		}
		have, err := t.CountLinkPeople(l.ID)
		if err != nil {
			return err
		}
		rows, err := t.RowsWithoutLink(l.ID, list.ID, portion+1)
		if err != nil {
			return err
		}
		if more = len(rows) > portion; more {
			rows = rows[:portion]
		}
		if have+len(rows) > MaxPeople {
			return ErrTooMany
		}
		now := s.Site.Clock.Ms()
		for _, row := range rows {
			p := store.LinkPerson{ID: id.New(), Link: l.ID, Row: row, CreatedAt: now}
			if _, p.Hash, p.Token, err = s.newToken("link_people", p.ID); err != nil {
				return err
			}
			if err := t.AddLinkPerson(p); err != nil {
				return err
			}
		}
		if made = len(rows); made == 0 {
			return nil
		}
		return s.log(t, may, l.PublicLink, "link.people_added", ip, map[string]any{"count": made})
	})
	return made, more, err
}

// People returns a page of the persons of a link; after is the ID of the last one of the page before.
func (s *Service) People(t *store.Tx, may authz.Scope, site, link, state, after string, limit int) ([]Person, error) {
	l, _, err := s.peopleOf(t, may, link)
	if err != nil {
		return nil, err
	}
	ps, err := t.LinkPeople(l.ID, state, after, limit)
	if err != nil {
		return nil, err
	}
	return s.persons(t, site, ps)
}

// present returns those of the rows that are still in their list. Deleting a whole list does not mark its rows.
func present(t *store.Tx, keys ...string) (map[string]store.Entity, error) {
	rows, err := t.EntitiesByKey(keys)
	if err != nil {
		return nil, err
	}
	lists := map[string]bool{}
	for key, row := range rows {
		gone, known := lists[row.List]
		if !known {
			if _, gone, err = t.AnyList(row.List); err != nil {
				return nil, err
			}
			lists[row.List] = gone
		}
		if gone || row.DeletedAt > 0 {
			delete(rows, key)
		}
	}
	return rows, nil
}

func (s *Service) persons(t *store.Tx, site string, ps []store.LinkPerson) ([]Person, error) {
	keys := make([]string, len(ps))
	for i, p := range ps {
		keys[i] = p.Row
	}
	rows, err := present(t, keys...)
	if err != nil {
		return nil, err
	}
	out := make([]Person, len(ps))
	for i, p := range ps {
		address, err := s.address(site, "link_people", p.ID, p.Token)
		if err != nil {
			return nil, err
		}
		out[i] = Person{p, address, rows[p.Row]}
	}
	return out, nil
}

// AnswerAgain lets a person answer once more. The record that came before stays.
func (s *Service) AnswerAgain(ctx context.Context, may authz.Scope, link, person, ip string) error {
	return s.onPerson(ctx, may, link, person, func(t *store.Tx, l Link, p store.LinkPerson) error {
		if p.AnsweredAt == 0 {
			return ErrAnswered
		}
		if err := t.LetAnswerAgain(p.ID); err != nil {
			return err
		}
		return s.log(t, may, l.PublicLink, "link.answer_again", ip, map[string]any{"person": p.ID, "submission": p.Submission})
	})
}

// Renew gives a person another address. The one before stops working at once.
func (s *Service) Renew(ctx context.Context, may authz.Scope, link, person, ip string) error {
	return s.onPerson(ctx, may, link, person, func(t *store.Tx, l Link, p store.LinkPerson) error {
		_, hash, sealed, err := s.newToken("link_people", p.ID)
		if err != nil {
			return err
		}
		if err := t.RenewLinkPerson(p.ID, hash, sealed); err != nil {
			return err
		}
		return s.log(t, may, l.PublicLink, "link.renewed", ip, map[string]any{"person": p.ID})
	})
}

func (s *Service) onPerson(ctx context.Context, may authz.Scope, link, person string, fn func(*store.Tx, Link, store.LinkPerson) error) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		l, _, err := s.peopleOf(t, may, link)
		if err != nil {
			return err
		}
		if l.Status == Revoked {
			return ErrRevoked
		}
		p, err := t.LinkPerson(person)
		if err == nil && p.Link != l.ID {
			err = store.ErrNotFound
		}
		if err != nil {
			return err
		}
		return fn(t, l, p)
	})
}

// WritePeople writes the persons of a link as a CSV file: what the list knows about each, their address, and when
// they answered and with which record. With it an office can send everybody their own link. Whoever is not in the
// list any more is left out: their link does not open.
func (s *Service) WritePeople(ctx context.Context, may authz.Scope, site, link, ip string, w io.Writer) error {
	var l Link
	var list store.List
	err := s.Site.DB.Write(ctx, func(t *store.Tx) (err error) {
		if l, list, err = s.peopleOf(t, may, link); err != nil {
			return err
		}
		return s.log(t, may, l.PublicLink, "link.people_exported", ip, nil)
	})
	if err != nil {
		return err
	}
	// Spreadsheets take Bangla for another script without this mark.
	if _, err := io.WriteString(w, "\uFEFF"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	if err := c.Write(slices.Concat([]string{rowName, rowLabel}, list.Properties, []string{"link", "answered_at", "record"})); err != nil {
		return err
	}
	const page = 500
	for after := ""; ; {
		var ps []Person
		err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
			ps, err = s.People(t, may, site, link, "", after, page)
			return err
		})
		if err != nil {
			return err
		}
		for _, p := range ps {
			after = p.ID
			if p.Entity.ID == "" {
				continue
			}
			cells := []string{p.Entity.ID, csvguard.Guard(p.Entity.Label)}
			for _, name := range list.Properties {
				cells = append(cells, csvguard.Guard(p.Entity.Data[name]))
			}
			answered := ""
			if p.AnsweredAt > 0 {
				answered = time.UnixMilli(p.AnsweredAt).UTC().Format(time.RFC3339)
			}
			if err := c.Write(append(cells, p.Address, answered, p.Submission)); err != nil {
				return err
			}
		}
		if c.Flush(); c.Error() != nil || len(ps) < page {
			return c.Error()
		}
	}
}

// Who says for which single person a record came by a link: their label, for whoever may also see them in the
// list. It is empty for everybody else, and for a link that anybody may use.
func (s *Service) Who(t *store.Tx, who authz.Principal, link, submission string) (string, error) {
	l, err := t.PublicLink(link)
	if err != nil {
		return "", found(err)
	}
	p, err := t.LinkPersonOf(submission)
	if err != nil {
		return "", found(err)
	}
	scope, err := authz.Decide(who, authz.ListRead, l.Project)
	if err != nil {
		return "", nil //nolint:nilerr // they may not read lists, so they see only the link
	}
	rows, err := present(t, p.Row)
	row, ok := rows[p.Row]
	if err != nil || !ok {
		return "", err
	}
	list, err := t.List(row.List)
	if err != nil || !store.ScopeRows(scope).Allows(list, row) {
		return "", err
	}
	return strings.TrimSpace(row.Label), nil
}

// found passes over what is not there.
func found(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// blocked says why a link takes nothing although it is active.
func blocked(t *store.Tx, st LinkSettings, f store.Form) (string, error) {
	if f.Deleted || f.CurrentVersion == "" || f.Status != "open" {
		return "form", nil
	}
	if active, err := t.ProjectActive(f.Project); err != nil || !active {
		return "project", err
	}
	reads, err := entities.FormReads(t, f.CurrentVersion)
	if err != nil {
		return "", err
	}
	for _, l := range reads {
		if all, err := forAll(l); err != nil || !all || !st.ShareLists {
			return "lists", err
		}
	}
	return "", nil
}
