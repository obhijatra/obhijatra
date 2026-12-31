// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"context"
	"errors"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// place is a site with a project, a data manager and a list of households.
type place struct {
	*testing.T
	Service
	clock   *testkit.Clock
	project string
	manager authz.Principal
	list    store.List
}

var ctx = context.Background()

func each(t *testing.T, fn func(p *place)) {
	t.Helper()
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		p := &place{T: t, Service: Service{Site: s}, clock: c, project: testkit.Project(t, s, "Test project")}
		_, p.manager = testkit.Person(t, s, "Mita Roy", "data-manager", p.project)
		p.list = p.newList("households", store.ListSettings{}, "village", "phone", "size")
		fn(p)
	})
}

func (p *place) must(err error) {
	p.Helper()
	if err != nil {
		p.Fatal(err)
	}
}

func (p *place) refused(err, want error) {
	p.Helper()
	if !errors.Is(err, want) {
		p.Errorf("got %v, want %v", err, want)
	}
}

func (p *place) may(who authz.Principal, c authz.Cap) authz.Scope {
	p.Helper()
	s, err := authz.Decide(who, c, p.project)
	p.must(err)
	return s
}

func (p *place) read(fn func(*store.Tx) error)  { p.Helper(); p.must(p.Site.DB.Read(ctx, fn)) }
func (p *place) write(fn func(*store.Tx) error) { p.Helper(); p.must(p.Site.DB.Write(ctx, fn)) }

func (p *place) newList(name string, settings store.ListSettings, properties ...string) store.List {
	p.Helper()
	l, err := p.CreateList(ctx, p.may(p.manager, authz.ListManage), ListNew{Name: name, Properties: properties, Settings: settings}, "")
	p.must(err)
	return l
}

func (p *place) set(settings store.ListSettings) {
	p.Helper()
	p.must(p.ChangeList(ctx, p.may(p.manager, authz.ListManage), p.list.ID, "Households", settings, ""))
}

func (p *place) add(label string, data map[string]string, owner string) store.Entity {
	p.Helper()
	e, err := p.CreateRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, RowNew{Label: label, Data: data, Owner: owner}, "")
	p.must(err)
	return e
}

func (p *place) get(row string) store.Entity {
	p.Helper()
	var e store.Entity
	p.read(func(t *store.Tx) (err error) {
		e, err = t.EntityByID(p.list.ID, row)
		return err
	})
	return e
}

// send applies one change as if it came with a record of its own.
func (p *place) send(device string, c xform.EntityChange) []string {
	p.Helper()
	return p.sendAll(id.New(), device, c)
}

func (p *place) sendAll(submission, device string, c ...xform.EntityChange) []string {
	p.Helper()
	return p.sendRev(Source{Submission: submission, Rev: 1, Device: device}, c...)
}

// sendRev applies changes as if they came with one revision of a record.
func (p *place) sendRev(from Source, c ...xform.EntityChange) (problems []string) {
	p.Helper()
	from.At = p.clock.Now().UnixMilli()
	if from.Account == "" {
		from.Account = p.manager.Account
	}
	p.write(func(t *store.Tx) (err error) {
		problems, err = p.Apply(t, p.project, c, from)
		return err
	})
	return problems
}

func (p *place) settled(submission string, want bool) {
	p.Helper()
	p.read(func(t *store.Tx) error {
		got, err := p.Settled(t, submission)
		if err == nil && got != want {
			p.Errorf("dealt with: %v, want %v", got, want)
		}
		return err
	})
}

func (p *place) held() []store.EntityChange {
	p.Helper()
	var held []store.EntityChange
	p.read(func(t *store.Tx) (err error) {
		held, _, err = p.Held(t, p.may(p.manager, authz.ListRead), p.list.ID, "")
		return err
	})
	return held
}

func (p *place) history(row string) []store.EntityVersion {
	p.Helper()
	var steps []store.EntityVersion
	p.read(func(t *store.Tx) (err error) {
		steps, _, err = p.History(t, p.may(p.manager, authz.ListRead), p.list.ID, row, 0)
		return err
	})
	return steps
}

func (p *place) rows(who authz.Principal, q Query) []string {
	p.Helper()
	labels := []string{}
	p.read(func(t *store.Tx) error {
		rows, _, err := p.Rows(t, p.may(who, authz.ListRead), p.list.ID, q)
		for _, e := range rows {
			labels = append(labels, e.Label)
		}
		return err
	})
	return labels
}

// person adds someone with a role that is limited to some rows.
func (p *place) person(name, role string, rows authz.Rows, properties map[string]string) authz.Principal {
	p.Helper()
	a := store.Account{ID: id.New(), Name: name, Language: "en", Status: "active", Properties: properties, CreatedAt: 1}
	var who authz.Principal
	p.write(func(t *store.Tx) error {
		if err := t.CreateAccount(a); err != nil {
			return err
		}
		if err := t.CreateGrant(store.Grant{ID: id.New(), Account: a.ID, Project: p.project, Role: role, Rows: rows, CreatedAt: 1}); err != nil {
			return err
		}
		var err error
		who, err = t.Principal(a, 1)
		return err
	})
	return who
}

// form adds an open form that has the list as an attachment.
func (p *place) form(name, access, entities string, lists ...string) string {
	p.Helper()
	form, version := id.New(), id.New()
	p.write(func(t *store.Tx) error {
		_, err := t.Exec(`INSERT INTO forms (id, project_id, xml_form_id, name, status, access, current_version_id, settings, encryption, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'open', ?, ?, '{}', '{}', 1, 1)`, form, p.project, name, name, access, version)
		if err != nil {
			return err
		}
		_, err = t.Exec(`INSERT INTO form_versions (id, form_id, version, state, title, xform_sha256, xform_size, schema, converter, created_at, updated_at)
			VALUES (?, ?, '1', 'published', ?, '', 0, `+t.Kind().JSONParam()+`, '{}', 1, 1)`, version, form, name, `{"entities":`+entities+`}`)
		if err != nil {
			return err
		}
		for _, l := range lists {
			if _, err := t.Exec(`INSERT INTO form_files (version_id, name, type, list_id) VALUES (?, ?, 'text/csv', ?)`, version, l+".csv", l); err != nil {
				return err
			}
		}
		return nil
	})
	return form
}

// record adds a record of the manager for a form, without answers.
func (p *place) record(submission, form string) {
	p.Helper()
	p.write(func(t *store.Tx) error {
		_, err := t.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, account_id, source, received_at, updated_at)
			SELECT ?, f.project_id, f.id, f.current_version_id, 'i', 'i', 1, ?, 'web', 1, 1 FROM forms f WHERE f.id = ?`, submission, p.manager.Account, form)
		return err
	})
}
