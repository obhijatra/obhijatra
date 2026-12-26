// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// xf writes a small XForm: each question is "name type" with an XForms type or repeat, and each file
// is one the form asks for.
type xf struct {
	id, version string
	questions   []string
	files       []string
	key         string
	list        string
}

func (f xf) String() string {
	var data, binds, body, files, extra strings.Builder
	for _, q := range f.questions {
		name, kind, _ := strings.Cut(q, " ")
		if kind == "repeat" {
			fmt.Fprintf(&data, "<%s><x/></%s>", name, name)
			fmt.Fprintf(&body, `<repeat nodeset="/data/%s"><input ref="/data/%s/x"><label>x</label></input></repeat>`, name, name)
			continue
		}
		fmt.Fprintf(&data, "<%s/>", name)
		fmt.Fprintf(&binds, `<bind nodeset="/data/%s" type="%s"/>`, name, kind)
		fmt.Fprintf(&body, `<input ref="/data/%s"><label>%s</label></input>`, name, name)
	}
	for i, n := range f.files {
		scheme := "file"
		if strings.HasSuffix(n, ".csv") {
			scheme = "file-csv"
		}
		fmt.Fprintf(&files, `<instance id="f%d" src="jr://%s/%s"/>`, i, scheme, n)
	}
	entity, model := "", ""
	if f.list != "" {
		entity = fmt.Sprintf(`<entity dataset="%s" id="" create="1"><label/></entity>`, f.list)
		model = ` xmlns:entities="http://www.opendatakit.org/xforms/entities" entities:entities-version="2024.1.0"`
	}
	if f.key != "" {
		extra.WriteString(`<submission base64RsaPublicKey="` + f.key + `"/>`)
	}
	return `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
<h:head><h:title>Wells ` + f.version + `</h:title><model` + model + `><instance><data id="` + f.id + `" version="` + f.version + `">` + data.String() +
		`<orx:meta><orx:instanceID/>` + entity + `</orx:meta></data></instance>` + files.String() + binds.String() + extra.String() + `</model></h:head><h:body>` + body.String() + `</h:body></h:html>`
}

// desk is a designer at work in one project.
type desk struct {
	t       *testing.T
	s       *site.Site
	f       forms.Service
	clk     *testkit.Clock
	project string
	by      forms.By
}

func each(t *testing.T, fn func(d *desk)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		p := testkit.Project(t, s, "Water")
		_, who := testkit.Person(t, s, "Rina Das", "project-manager", p)
		fn(&desk{t, s, forms.Service{Site: s}, c, p, forms.By{Who: who, IP: "192.0.2.7"}})
	})
}

func (d *desk) upload(content string) string {
	d.t.Helper()
	sha, size, err := d.f.Upload(context.Background(), d.project, strings.NewReader(content), d.by)
	if err != nil || size != int64(len(content)) {
		d.t.Fatal(size, err)
	}
	return sha
}

func (d *desk) create(f xf, files ...forms.File) store.Form {
	d.t.Helper()
	out, err := d.f.Create(context.Background(), d.project, "", forms.Draft{XForm: d.upload(f.String()), Files: files}, d.by)
	if err != nil {
		d.t.Fatal(err)
	}
	return out
}

// draftAt returns when the draft of a form was saved, or 0.
func (d *desk) draftAt(form string) int64 {
	d.t.Helper()
	var at int64
	d.read(func(tx *store.Tx) error {
		v, err := tx.FormDraft(form)
		at = v.UpdatedAt
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	})
	return at
}

func (d *desk) save(form string, f xf, files ...forms.File) error {
	d.t.Helper()
	return d.f.SaveDraft(context.Background(), form, forms.Draft{Base: d.draftAt(form), XForm: d.upload(f.String()), Files: files}, d.by)
}

func (d *desk) publish(form string) store.FormVersion {
	d.t.Helper()
	v, err := d.f.Publish(context.Background(), form, forms.Publication{Draft: d.draftAt(form), AcceptWarnings: true, AcceptDangers: true}, d.by)
	if err != nil {
		d.t.Fatal(err)
	}
	return v
}

func (d *desk) check(form string) forms.Check {
	d.t.Helper()
	var c forms.Check
	d.read(func(tx *store.Tx) error {
		f, err := tx.Form(form)
		if err != nil {
			return err
		}
		c, err = d.f.Check(tx, f)
		return err
	})
	return c
}

func (d *desk) form(form string) store.Form {
	d.t.Helper()
	var f store.Form
	d.read(func(tx *store.Tx) (err error) { f, err = tx.Form(form); return err })
	return f
}

func (d *desk) read(fn func(*store.Tx) error) {
	d.t.Helper()
	if err := d.s.DB.Read(context.Background(), fn); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) write(fn func(*store.Tx) error) {
	d.t.Helper()
	if err := d.s.DB.Write(context.Background(), fn); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) is(got, want error) {
	d.t.Helper()
	if !errors.Is(got, want) {
		d.t.Errorf("got %v, want %v", got, want)
	}
}

func (d *desk) invalid(got error, field, code string) {
	d.t.Helper()
	d.is(got, forms.Problem{Code: "invalid", Fields: map[string]string{field: code}})
}

// cursor returns the newest entry of the list of changes for devices.
func (d *desk) cursor() int64 {
	d.t.Helper()
	var seq int64
	d.read(func(tx *store.Tx) error {
		return tx.Row(`SELECT COALESCE(MAX(seq), 0) FROM changes`, nil, &seq)
	})
	return seq
}

// rights is a number that grows when the designer's devices have to ask again for all they may see.
func (d *desk) rights() int64 {
	d.t.Helper()
	var n int64
	d.read(func(tx *store.Tx) error {
		return tx.Row(`SELECT perm_version FROM accounts WHERE id = ?`, []any{d.by.Who.Account}, &n)
	})
	return n
}

// heard reports whether devices were told something about a form since then, and what.
func (d *desk) heard(form string, since int64) string {
	d.t.Helper()
	out := ""
	d.read(func(tx *store.Tx) error {
		return tx.Rows(`SELECT op FROM changes WHERE kind = 'form' AND object_id = ? AND seq > ? ORDER BY seq`, []any{form, since}, func(scan func(...any) error) error {
			var op string
			err := scan(&op)
			out += op + " "
			return err
		})
	})
	return strings.TrimSpace(out)
}

func (d *desk) audited(form string) []string {
	d.t.Helper()
	var out []string
	d.read(func(tx *store.Tx) error {
		return tx.Rows(`SELECT action FROM audit_log WHERE object_id = ? ORDER BY seq`, []any{form}, func(scan func(...any) error) error {
			var a string
			err := scan(&a)
			out = append(out, a)
			return err
		})
	})
	return out
}

func (d *desk) sharedList(name string) string {
	d.t.Helper()
	list := id.New()
	d.write(func(tx *store.Tx) error {
		_, err := tx.Exec(`INSERT INTO lists (id, project_id, name, title, properties, settings, created_at) VALUES (?, ?, ?, 'L', '[]', '{}', 1)`, list, d.project, name)
		return err
	})
	return list
}

func (d *desk) record(f store.Form) {
	d.t.Helper()
	d.write(func(tx *store.Tx) error {
		n := id.New()
		_, err := tx.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, source, received_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 1, 'device', 1, 1)`,
			n, f.Project, f.ID, f.CurrentVersion, n, n)
		return err
	})
}

func (d *desk) person(name, role, project string) authz.Principal {
	d.t.Helper()
	_, who := testkit.Person(d.t, d.s, name, role, project)
	return who
}
