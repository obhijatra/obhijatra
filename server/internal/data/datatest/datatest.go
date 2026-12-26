// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package datatest makes forms and records for the tests of the packages that work with records.
package datatest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

func write(t *testing.T, s *site.Site, fn func(*store.Tx) error) {
	t.Helper()
	if err := s.DB.Write(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

// Form adds an open form without versions. settings is JSON, or empty for none.
func Form(t *testing.T, s *site.Site, project, name, settings string) store.Form {
	t.Helper()
	f := store.Form{ID: id.New(), Project: project, XMLFormID: name, Name: name, Status: "open", Access: "project", Settings: json.RawMessage(settings)}
	if settings == "" {
		f.Settings = json.RawMessage(`{}`)
	}
	f.Encryption.Mode = "sealed"
	write(t, s, func(tx *store.Tx) error {
		_, err := tx.Exec(`INSERT INTO forms (id, project_id, xml_form_id, name, status, settings, encryption, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'open', `+tx.Kind().JSONParam()+`, `+tx.Kind().JSONParam()+`, ?, ?)`,
			f.ID, project, name, name, string(f.Settings), `{"mode":"sealed"}`, s.Clock.Ms(), s.Clock.Ms())
		return err
	})
	return f
}

// Version publishes a version of a form.
func Version(t *testing.T, s *site.Site, f store.Form, schema *xform.Schema) store.FormVersion {
	t.Helper()
	v := store.FormVersion{ID: id.New(), Form: f.ID, Version: schema.Version, State: "published", Title: f.Name, Schema: json.RawMessage(store.JSON(schema))}
	write(t, s, func(tx *store.Tx) error {
		now := s.Clock.Ms()
		_, err := tx.Exec(`INSERT INTO form_versions (id, form_id, version, state, title, xform_sha256, xform_size, schema, converter, created_at, updated_at, published_at)
			VALUES (?, ?, ?, 'published', ?, '', 0, `+tx.Kind().JSONParam()+`, `+tx.Kind().JSONParam()+`, ?, ?, ?)`,
			v.ID, f.ID, v.Version, v.Title, string(v.Schema), `{}`, now, now, now)
		if err != nil {
			return err
		}
		return tx.MustChange(`UPDATE forms SET current_version_id = ? WHERE id = ?`, v.ID, f.ID)
	})
	return v
}

// ReadJSON stands in for reading XML: the "XML" of these tests is a record written as JSON.
func ReadJSON(_ *xform.Schema, b []byte) (*xform.Record, error) {
	var r xform.Record
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&r); err != nil {
		return nil, fmt.Errorf("%w: %w", xform.ErrRecord, err)
	}
	return &r, nil
}

// XML is the "XML" that ReadJSON reads.
func XML(r *xform.Record) []byte {
	b, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	return b
}

// Record makes a record of the household form. answers is JSON.
func Record(instance, replaces, answers string) *xform.Record {
	r := &xform.Record{FormID: "household", Version: "1", Instance: instance, Replaces: replaces, Name: "Visit " + instance}
	d := json.NewDecoder(strings.NewReader(answers))
	d.UseNumber()
	if err := d.Decode(&r.Data); err != nil {
		panic(err)
	}
	return r
}

// File puts a file into the store of files.
func File(t *testing.T, s *site.Site, name, mediaType, content string) data.File {
	t.Helper()
	sha, size, err := s.Blobs.Put(context.Background(), strings.NewReader(content), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return data.File{Name: name, Type: mediaType, Size: size, SHA: sha}
}

// Incoming is a record as a device sends it.
func Incoming(who authz.Principal, f store.Form, v store.FormVersion, schema *xform.Schema, r *xform.Record, files ...data.File) data.Incoming {
	return data.Incoming{Form: f, Version: v, Schema: schema, Instance: r.Instance, Replaces: r.Replaces, XML: XML(r), Record: r, Files: files,
		Source: "device", Account: who.Account, Device: who.Device}
}

// Receive gives a record to the service.
func Receive(t *testing.T, svc data.Service, who authz.Principal, in data.Incoming) data.Outcome {
	t.Helper()
	var out data.Outcome
	write(t, svc.Site, func(tx *store.Tx) (err error) {
		out, err = svc.Receive(tx, who, in)
		return err
	})
	return out
}

// Limited adds a person whose role in the project covers only some rows.
func Limited(t *testing.T, s *site.Site, name, role, project string, rows authz.Rows, properties map[string]string) (store.Account, authz.Principal) {
	t.Helper()
	a, _ := testkit.Person(t, s, name, "", "")
	a.Properties = properties
	var p authz.Principal
	write(t, s, func(tx *store.Tx) error {
		if err := tx.UpdateAccount(a); err != nil {
			return err
		}
		if err := tx.CreateGrant(store.Grant{ID: id.New(), Account: a.ID, Project: project, Role: role, Rows: rows, CreatedAt: a.CreatedAt}); err != nil {
			return err
		}
		var err error
		p, err = tx.Principal(a, a.CreatedAt)
		return err
	})
	return a, p
}

// Household is the form used by most tests: every kind of question, a group and nested repeats.
func Household() *xform.Schema {
	text := func(en, bn string) xform.Text { return xform.Text{"English (en)": en, "বাংলা (bn)": bn} }
	yesNo := []xform.Choice{{Value: "yes", Label: text("Yes", "হ্যাঁ")}, {Value: "no", Label: text("No", "না")}}
	return &xform.Schema{
		ID: "household", Version: "1", Title: "Household visit", Languages: []string{"English (en)", "বাংলা (bn)"}, DefaultLanguage: "English (en)",
		Fields: []xform.Field{
			{Path: "start", Kind: xform.KindValue, Type: "dateTime", Meta: true},
			{Path: "name", Kind: xform.KindValue, Type: "string", Control: "input", Label: text("Name", "নাম")},
			{Path: "district", Kind: xform.KindValue, Type: "string", Control: "input", Label: text("District", "জেলা")},
			{Path: "visit", Kind: xform.KindGroup, Label: text("Visit", "পরিদর্শন")},
			{Path: "visit/date", Kind: xform.KindValue, Type: "date", Control: "input", Label: text("Date", "তারিখ")},
			{Path: "visit/age", Kind: xform.KindValue, Type: "int", Control: "input", Label: text("Age", "বয়স")},
			{Path: "visit/income", Kind: xform.KindValue, Type: "decimal", Control: "input", Label: text("Income", "আয়")},
			{Path: "visit/water", Kind: xform.KindValue, Type: "select1", Control: "select1", Label: text("Safe water?", "নিরাপদ পানি?"), Choices: yesNo},
			{Path: "visit/crops", Kind: xform.KindValue, Type: "select", Control: "select", Label: text("Crops", "ফসল"), Choices: []xform.Choice{
				{Value: "rice", Label: text("Rice", "ধান")}, {Value: "jute", Label: text("Jute", "পাট")}, {Value: "fish", Label: text("Fish", "মাছ")}}},
			{Path: "place", Kind: xform.KindValue, Type: "geopoint", Control: "input", Label: text("Place", "স্থান")},
			{Path: "photo", Kind: xform.KindValue, Type: "binary", Control: "upload", Media: "image/*", Label: text("Photo", "ছবি")},
			{Path: "member", Kind: xform.KindRepeat, Label: text("Member", "সদস্য")},
			{Path: "member/name", Kind: xform.KindValue, Type: "string", Control: "input", Label: text("Member's name", "সদস্যের নাম")},
			{Path: "member/age", Kind: xform.KindValue, Type: "int", Control: "input", Label: text("Member's age", "সদস্যের বয়স")},
			{Path: "member/illness", Kind: xform.KindRepeat, Label: text("Illness", "অসুখ")},
			{Path: "member/illness/what", Kind: xform.KindValue, Type: "string", Control: "input", Label: text("What", "কী")},
			{Path: "meta/instanceID", Kind: xform.KindValue, Type: "string", Meta: true},
			{Path: "meta/instanceName", Kind: xform.KindValue, Type: "string", Meta: true},
		},
	}
}
