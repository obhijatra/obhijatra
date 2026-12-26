// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

var ctx = context.Background()

// The services below stand in for the real ones. They keep to the same rules, in the simplest way
// that works on the real tables.

type fakeForms struct {
	// files maps a stored file to the form it belongs to.
	files map[string]string
}

func (f *fakeForms) form(t *store.Tx, form string) (store.Form, error) {
	x := store.Form{ID: form}
	var enc string
	err := t.Row(`SELECT project_id, xml_form_id, name, status, access, COALESCE(current_version_id, ''), encryption, CASE WHEN deleted_at IS NULL THEN 0 ELSE 1 END
		FROM forms WHERE id = ?`, []any{form}, &x.Project, &x.XMLFormID, &x.Name, &x.Status, &x.Access, &x.CurrentVersion, &enc, &x.Deleted)
	if err != nil {
		return x, err
	}
	return x, json.Unmarshal([]byte(enc), &x.Encryption)
}

func (f *fakeForms) Version(t *store.Tx, version string) (store.Form, store.FormVersion, *xform.Schema, error) {
	v := store.FormVersion{ID: version}
	if err := t.Row(`SELECT form_id, version FROM form_versions WHERE id = ? AND state = 'published'`, []any{version}, &v.Form, &v.Version); err != nil {
		return store.Form{}, v, nil, err
	}
	x, err := f.form(t, v.Form)
	return x, v, &xform.Schema{ID: x.XMLFormID, Version: v.Version}, err
}

func (f *fakeForms) MayFill(t *store.Tx, who authz.Principal, x store.Form) (bool, error) {
	if !authz.Can(who, authz.SubmissionCreate, x.Project) {
		return false, nil
	}
	if x.Access != "listed" {
		return true, nil
	}
	var n int
	err := t.Row(`SELECT COUNT(*) FROM form_access WHERE form_id = ? AND account_id = ?`, []any{x.ID, who.Account}, &n)
	return n > 0, err
}

func (f *fakeForms) ForDevice(t *store.Tx, who authz.Principal, form string) (json.RawMessage, bool, error) {
	x, err := f.form(t, form)
	if errors.Is(err, store.ErrNotFound) || err == nil && (x.Deleted || x.Status != "open" && x.Status != "closing") {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	may, err := f.MayFill(t, who, x)
	return json.RawMessage(store.JSON(map[string]any{"project": x.Project, "xml_form_id": x.XMLFormID, "name": x.Name, "state": x.Status})), may, err
}

func (f *fakeForms) VisibleTo(t *store.Tx, who authz.Principal) ([]string, error) {
	all, err := ids(t, `SELECT id FROM forms ORDER BY name`)
	return slices.DeleteFunc(all, func(form string) bool {
		_, ok, e := f.ForDevice(t, who, form)
		err = errors.Join(err, e)
		return !ok
	}), err
}

func (f *fakeForms) MayReadFile(t *store.Tx, who authz.Principal, sha string) (bool, error) {
	form, ok := f.files[sha]
	if !ok {
		return false, nil
	}
	_, ok, err := f.ForDevice(t, who, form)
	return ok, err
}

func ids(t *store.Tx, query string, args ...any) (out []string, err error) {
	err = t.Rows(query, args, func(scan func(...any) error) error {
		var v string
		err := scan(&v)
		out = append(out, v)
		return err
	})
	return out, err
}

type fakeLists struct{}

func (fakeLists) VisibleLists(t *store.Tx, _ authz.Principal, forms []string) ([]string, error) {
	if len(forms) == 0 {
		return nil, nil
	}
	return ids(t, `SELECT DISTINCT l.id FROM form_files x JOIN form_versions v ON v.id = x.version_id JOIN lists l ON l.id = x.list_id
		WHERE l.deleted_at IS NULL AND v.form_id IN (`+store.In(len(forms))+`)`, store.Args(forms)...)
}

func (fakeLists) ListForDevice(t *store.Tx, list string) (json.RawMessage, error) {
	var project, name string
	err := t.Row(`SELECT project_id, name FROM lists WHERE id = ? AND deleted_at IS NULL`, []any{list}, &project, &name)
	return json.RawMessage(store.JSON(map[string]any{"project": project, "name": name})), err
}

func (fakeLists) RowsForDevice(t *store.Tx, who authz.Principal, rows []string) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	for _, row := range rows {
		var list, label, owner string
		var version int64
		err := t.Row(`SELECT list_id, label, version, COALESCE(owner_id, '') FROM entities WHERE id = ? AND deleted_at IS NULL`, []any{row}, &list, &label, &version, &owner)
		if errors.Is(err, store.ErrNotFound) || err == nil && owner != "" && owner != who.Account {
			out[row] = nil
			continue
		}
		if err != nil {
			return nil, err
		}
		out[row] = json.RawMessage(store.JSON(map[string]any{"list": list, "label": label, "version": version}))
	}
	return out, nil
}

func (fakeLists) RowsFor(t *store.Tx, who authz.Principal, lists []string, after string, limit int) ([]string, error) {
	return ids(t, `SELECT id FROM entities WHERE deleted_at IS NULL AND list_id IN (`+store.In(len(lists))+`) AND id > ?
		AND (owner_id IS NULL OR owner_id = ?) ORDER BY id LIMIT ?`, append(store.Args(lists), after, who.Account, limit)...)
}

// Settled calls a record settled unless its title says that it waits.
func (fakeLists) Settled(t *store.Tx, submission string) (bool, error) {
	var title string
	err := t.Row(`SELECT title FROM submissions WHERE id = ?`, []any{submission}, &title)
	return title != "waits", err
}

// fakeRecords stores records and remembers what it was given.
type fakeRecords struct {
	last atomic.Pointer[data.Incoming]
	// fail makes the next records fail in the middle.
	fail atomic.Bool
}

func (f *fakeRecords) Receive(t *store.Tx, _ authz.Principal, in data.Incoming) (data.Outcome, error) {
	f.last.Store(&in)
	sum := crypto.Hex(append(slices.Clone(in.XML), in.Content...))
	var old string
	err := t.Row(`SELECT content_sha256 FROM submission_revisions WHERE form_id = ? AND instance_id = ?`, []any{in.Form.ID, in.Instance}, &old)
	switch {
	case err == nil && old == sum:
		return data.Outcome{Status: "duplicate"}, nil
	case err == nil:
		return data.Outcome{Status: "rejected", Reason: "hash_conflict"}, nil
	case !errors.Is(err, store.ErrNotFound):
		return data.Outcome{}, err
	}
	sub := id.New()
	_, err = t.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, account_id, device_id, source, received_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, 'device', 1, 1)`, sub, in.Form.Project, in.Form.ID, in.Version.ID, in.Instance, in.Instance, in.Account, in.Device)
	if err != nil {
		return data.Outcome{}, err
	}
	if f.fail.Load() {
		return data.Outcome{}, errors.New("made to fail")
	}
	_, err = t.Exec(`INSERT INTO submission_revisions (submission_id, rev, form_id, instance_id, version_id, content, content_sha256, flags, source, created_at)
		VALUES (?, 1, ?, ?, ?, ?, ?, `+t.Kind().JSONParam()+`, 'device', 1)`, sub, in.Form.ID, in.Instance, in.Version.ID, []byte("x"), sum, "[]")
	if err != nil {
		return data.Outcome{}, err
	}
	if in.Quarantine != "" {
		return data.Outcome{Status: "quarantined", Reason: in.Quarantine, Submission: sub, Rev: 1}, nil
	}
	return data.Outcome{Status: "accepted", Submission: sub, Rev: 1}, t.Changed("submission", sub, in.Form.Project, in.Account)
}

func (f *fakeRecords) ForDevice(t *store.Tx, who authz.Principal, sub string) (data.DeviceItem, bool, error) {
	var account, instance, review string
	_, err := t.OpenProjectOf(sub)
	if err == nil {
		err = t.Row(`SELECT account_id, current_instance, review FROM submissions WHERE id = ? AND deleted_at IS NULL`, []any{sub}, &account, &instance, &review)
	}
	if errors.Is(err, store.ErrNotFound) {
		return data.DeviceItem{}, false, nil
	}
	return data.DeviceItem{Instance: instance, State: review}, account == who.Account, err
}

func readRecord(s *xform.Schema, b []byte) (*xform.Record, error) {
	var x struct {
		ID         string `xml:"id,attr"`
		Version    string `xml:"version,attr"`
		Instance   string `xml:"meta>instanceID"`
		Deprecated string `xml:"meta>deprecatedID"`
		Name       string `xml:"name"`
	}
	if err := xml.Unmarshal(b, &x); err != nil {
		return nil, fmt.Errorf("%w: not_xml", xform.ErrRecord)
	}
	return &xform.Record{FormID: x.ID, Version: x.Version, Instance: x.Instance, Replaces: x.Deprecated, Data: map[string]any{"name": x.Name}}, nil
}

// world is a server with one project, one form and one collector.
type world struct {
	t       *testing.T
	s       *site.Site
	clk     *testkit.Clock
	osp     *osp.Server
	forms   *fakeForms
	records *fakeRecords
	srv     *httptest.Server
	// slow stops the clock from moving on by itself with every request.
	slow atomic.Bool

	project string
	form    string
	version string
	person  store.Account
}

func newWorld(t *testing.T, s *site.Site, c *testkit.Clock) *world {
	t.Helper()
	w := &world{t: t, s: s, clk: c, forms: &fakeForms{files: map[string]string{}}, records: &fakeRecords{}}
	w.restart()
	w.project = testkit.Project(t, s, "Water")
	w.form, w.version = w.addForm(w.project, "household")
	w.person, _ = testkit.Person(t, s, "Karim Ali", "collector", w.project)
	return w
}

// restart replaces the running program by a new one on the same data.
func (w *world) restart() {
	w.t.Helper()
	if w.srv != nil {
		w.srv.Close()
	}
	w.osp = osp.New(w.s, w.forms, w.records, fakeLists{})
	w.osp.SetReader(readRecord)
	if err := w.osp.Start(ctx); err != nil {
		w.t.Fatal(err)
	}
	o := w.osp
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !w.slow.Load() {
			w.clk.Add(50 * time.Millisecond) // keeps the speed limit out of the way
		}
		o.ServeHTTP(rw, r)
	}))
	w.t.Cleanup(w.srv.Close)
}

func (w *world) write(fn func(t *store.Tx) error) {
	w.t.Helper()
	if err := w.s.DB.Write(ctx, fn); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) exec(query string, args ...any) {
	w.t.Helper()
	w.write(func(t *store.Tx) error { return t.MustChange(query, args...) })
}

func (w *world) changed(kind, object, project, account string) {
	w.t.Helper()
	w.write(func(t *store.Tx) error { return t.Changed(kind, object, project, account) })
}

func (w *world) addForm(project, name string) (form, version string) {
	w.t.Helper()
	form, version = id.New(), id.New()
	w.write(func(t *store.Tx) error {
		j := t.Kind().JSONParam()
		if _, err := t.Exec(`INSERT INTO forms (id, project_id, xml_form_id, name, status, settings, encryption, current_version_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'open', `+j+`, `+j+`, ?, 1, 1)`, form, project, name, name, "{}", `{"mode":"sealed"}`, version); err != nil {
			return err
		}
		if _, err := t.Exec(`INSERT INTO form_versions (id, form_id, version, state, title, xform_sha256, xform_size, schema, converter, created_at, updated_at)
			VALUES (?, ?, '1', 'published', ?, 'x', 1, `+j+`, `+j+`, 1, 1)`, version, form, name, "{}", "{}"); err != nil {
			return err
		}
		return t.Changed("form", form, project, "")
	})
	return form, version
}

func (w *world) addList(project, name string, rows int) string {
	w.t.Helper()
	list := id.New()
	w.write(func(t *store.Tx) error {
		j := t.Kind().JSONParam()
		if _, err := t.Exec(`INSERT INTO lists (id, project_id, name, title, properties, settings, created_at) VALUES (?, ?, ?, ?, `+j+`, `+j+`, 1)`,
			list, project, name, name, "[]", "{}"); err != nil {
			return err
		}
		if err := t.Changed("list", list, project, ""); err != nil {
			return err
		}
		for i := range rows {
			if _, err := addRow(t, project, list, fmt.Sprintf("%s %d", name, i)); err != nil {
				return err
			}
		}
		return nil
	})
	return list
}

func addRow(t *store.Tx, project, list, label string) (string, error) {
	row := id.Random() // in no order, so that new rows also land before the place a device is at
	if _, err := t.Exec(`INSERT INTO entities (id, list_id, entity_id, label, version, data, created_at, updated_at) VALUES (?, ?, ?, ?, 1, `+t.Kind().JSONParam()+`, 1, 1)`,
		row, list, row, label, "{}"); err != nil {
		return "", err
	}
	return row, t.Changed("entity", row, project, "")
}

func (w *world) useList(form, version, project, list string) {
	w.t.Helper()
	w.write(func(t *store.Tx) error {
		if _, err := t.Exec(`INSERT INTO form_files (version_id, name, type, list_id) VALUES (?, ?, 'text/csv', ?)`, version, list+".csv", list); err != nil {
			return err
		}
		return t.Changed("form", form, project, "")
	})
}

// code makes an enrolment code for a person, as they would themselves.
func (w *world) code(account string) string {
	w.t.Helper()
	code, _, err := people.Service{Site: w.s}.EnrolCode(ctx, authz.Principal{Kind: "account", Account: account}, account, "", 24*time.Hour, people.Origin{})
	if err != nil {
		w.t.Fatal(err)
	}
	return code
}

// device enrols a new device for a person.
func (w *world) device(account string) *osptest.Client {
	w.t.Helper()
	c, err := osptest.New(w.srv.URL, w.srv.Client())
	if err != nil {
		w.t.Fatal(err)
	}
	c.Now = func() int64 { return w.clk.Now().UnixMilli() }
	keys, err := w.s.ReadSignKeys(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := c.Enrol(ctx, w.code(account), keys.Current.KID()); err != nil {
		w.t.Fatal(err)
	}
	return c
}

func (w *world) sync(c *osptest.Client, o *osptest.Copy) {
	w.t.Helper()
	if err := c.Sync(ctx, o, 0); err != nil {
		w.t.Fatal(err)
	}
}

func instance() string { return "uuid:" + id.Random() }

// record is a filled-in household form.
func (w *world) record(name string, files ...osptest.File) osptest.Record {
	i := instance()
	return osptest.Record{Form: w.form, Version: w.version, Instance: i, XML: visit(i, name), Files: files}
}

func visit(instance, name string) string {
	return `<data id="household" version="1"><name>` + name + `</name><meta><instanceID>` + instance + `</instanceID></meta></data>`
}

func (w *world) pack(c *osptest.Client, r osptest.Record) osptest.Package {
	w.t.Helper()
	p, err := c.Pack(r)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// push sends a package and checks how it ended, as "status reason".
func (w *world) push(c *osptest.Client, p osptest.Package, want string) osptest.Receipt {
	w.t.Helper()
	r, err := c.Push(ctx, p, 100<<10)
	if err != nil {
		w.t.Fatal(err)
	}
	got := r.Status
	if r.Reason != "" {
		got += " " + r.Reason
	}
	if got != want {
		w.t.Fatalf("receipt says %q, want %q", got, want)
	}
	return r
}

func (w *world) count(query string, args ...any) (n int64) {
	w.t.Helper()
	if err := w.s.DB.Read(ctx, func(t *store.Tx) error { return t.Row(query, args, &n) }); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func each(t *testing.T, fn func(t *testing.T, w *world)) {
	t.Helper()
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(t, newWorld(t, s, c)) })
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if osptest.Code(err) != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}
