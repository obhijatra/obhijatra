// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func load(t testing.TB, name string) *Schema {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func field(t testing.TB, s *Schema, path string) Field {
	t.Helper()
	f, ok := s.Field(path)
	if !ok {
		t.Fatalf("no field %s", path)
	}
	return f
}

const (
	en = "English (en)"
	bn = "বাংলা (bn)"
)

func TestParseEveryQuestionType(t *testing.T) {
	s := load(t, "household.xml")
	if s.ID != "household" || s.Version != "2026122601" || s.Title != "Household" || s.DefaultLanguage != en || !slices.Equal(s.Languages, []string{en, bn}) {
		t.Fatalf("%q %q %q %q %q", s.ID, s.Version, s.Title, s.DefaultLanguage, s.Languages)
	}
	if want := []string{"card.png", "codes.xml", "lookup.csv", "lookx.xml", "places.geojson", "towns.csv"}; !slices.Equal(s.Files, want) {
		t.Errorf("files %q", s.Files)
	}
	// path, kind, type, control, then what else is set.
	want := []string{
		"start value dateTime  meta",
		"end value dateTime  meta",
		"today value date  meta",
		"deviceid value string  meta",
		"phonenumber value string  meta",
		"username value string  meta",
		"email value string  meta",
		"here value geopoint  meta",
		"name value string input required",
		"age value int input",
		"weight value decimal input",
		"n1 value string input read_only",
		"dob value date input",
		"tm value time input",
		"dt value dateTime input",
		"gp value geopoint input",
		"gt value geotrace input",
		"gs value geoshape input",
		"bc value barcode input",
		"photo value binary upload image/*",
		"sound value binary upload audio/*",
		"clip value binary upload video/*",
		"doc value binary upload application/*",
		"bg value binary  meta audio/*",
		"score value int range",
		"level value decimal range",
		"ok value string trigger required",
		"calc value string  calculated",
		"hid value string ",
		"married value select1 select1 minimal choices=2",
		"crops value select select choices=2",
		"village value select1 select1 choices=2",
		"ranked value rank rank choices=2",
		"town value select1 select1 from=towns.csv",
		"places value select select map from=places.geojson",
		"code2 value select1 select1 from=codes.xml",
		"lastname value string input",
		"when value string  calculated",
		"home group   field-list",
		"home/road value string input read_only",
		"member repeat  ",
		"member/mname value string input",
		"member/head value select1 select1",
		"member/visit_count value string  read_only calculated",
		"member/visit repeat  ",
		"member/visit/on value date input",
		"meta group   meta",
		"meta/audit value binary  meta text/csv",
		"meta/instanceID value string  read_only meta",
		"meta/instanceName value string  calculated meta",
	}
	var got []string
	for _, f := range s.Fields {
		got = append(got, describe(f))
	}
	for i := range max(len(got), len(want)) {
		g, w := "", ""
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			t.Errorf("field %d:\n got %q\nwant %q", i, g, w)
		}
	}
	if l := field(t, s, "age").Label; l[en] != "Age of ${name}" || l[bn] != "${name} এর বয়স" {
		t.Errorf("%q", l)
	}
	// pyxform writes "-" for a translation that is missing.
	if h := field(t, s, "name").Hint; len(h) != 1 || h.In(bn, en) != "As on the card" {
		t.Errorf("%q", h)
	}
	if c := field(t, s, "married").Choices; c[0].Value != "yes" || c[0].Label[bn] != "হ্যাঁ" || c[1].Value != "no" {
		t.Errorf("%+v", c)
	}
}

func describe(f Field) string {
	out := []string{f.Path, f.Kind, f.Type, f.Control}
	for name, on := range map[string]bool{"1read_only": f.ReadOnly, "2required": f.Required, "3calculated": f.Calculated, "4meta": f.Meta} {
		if on {
			out = append(out, name)
		}
	}
	slices.Sort(out[4:])
	for i := range out[4:] {
		out[4+i] = out[4+i][1:]
	}
	for _, v := range []string{f.Media, f.Appearance} {
		if v != "" {
			out = append(out, v)
		}
	}
	if len(f.Choices) > 0 {
		out = append(out, fmt.Sprintf("choices=%d", len(f.Choices)))
	}
	if f.ChoicesFrom != "" {
		out = append(out, "from="+f.ChoicesFrom)
	}
	return strings.Join(out, " ")
}

func TestParseLessCommonParts(t *testing.T) {
	s := load(t, "extras.xml")
	if len(s.Languages) != 0 || s.DefaultLanguage != "" {
		t.Errorf("a form without translations has languages %q", s.Languages)
	}
	if s.EncryptionKey != "bm90IGEgcmVhbCBrZXk=" || s.Sending != (Sending{URL: "https://collect.example.org/submission", AutoSend: "true", Editable: true}) {
		t.Errorf("%q %+v", s.EncryptionKey, s.Sending)
	}
	if want := []string{"itemsets.csv", "prices.csv", "pump-large.png", "pump.png", "unions.csv", "well.png"}; !slices.Equal(s.Files, want) {
		t.Errorf("files %q", s.Files)
	}
	for path, want := range map[string]string{
		"source": "source value select1 select1 choices=3",
		"second": "second value select1 select1 choices=3",
		"union":  "union value select1 select1 minimal search('unions', 'matches', 'zone', 'north') from=unions.csv",
		"ward":   "ward value select1 select1 from=itemsets.csv",
		"place":  "place value geopoint  meta",
		"taste":  "taste value int range",
		"tests":  "tests group   field-list",
	} {
		if got := describe(field(t, s, path)); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	if f := field(t, s, "source"); f.Label[""] != "Main water source" || f.Hint[""] != "One only" || f.Choices[2].Label[""] != "Other" {
		t.Errorf("%+v", f)
	}
	if l := field(t, s, "summary").Label[""]; l != "You chose ${source}, cost …" {
		t.Errorf("%q", l)
	}
}

func TestParseEntities(t *testing.T) {
	s := load(t, "lists.xml")
	want := []EntityRule{
		{List: "households", At: "", SaveTo: map[string]string{"head_name": "head"}, Create: true, Update: true},
		{List: "wells", At: "well", SaveTo: map[string]string{"geometry": "well/spot"}, Create: true},
		{List: "people", At: "member", SaveTo: map[string]string{"full_name": "member/full_name", "age": "member/body/age", "skills": "member/body/skills"}, Create: true},
	}
	if !reflect.DeepEqual(s.Entities, want) {
		t.Errorf("%+v", s.Entities)
	}
	if l := field(t, s, "member/hello").Label[""]; l != "Hello ${member/full_name}" {
		t.Errorf("a relative reference became %q", l)
	}
	if !field(t, s, "member/meta/entity/label").Meta || field(t, s, "member/body").Meta {
		t.Error("only the meta blocks are meta")
	}
}

// form builds a small form around the given parts.
func form(model, instance, body string) string {
	return `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms" xmlns:odk="http://www.opendatakit.org/xforms" xmlns:entities="http://www.opendatakit.org/xforms/entities">
<h:head><h:title>T</h:title><model><instance>` + instance + `</instance>` + model + `</model></h:head><h:body>` + body + `</h:body></h:html>`
}

// TestParseOlderForms covers how other tools and older converters write the same things.
func TestParseOlderForms(t *testing.T) {
	s, err := Parse([]byte("\ufeff" + form(
		`<bind id="b1" nodeset="/f/g/a" type="xsd:int" readonly=" true() "/>
		<bind nodeset="/f/pick" type="select1"/>
		<bind nodeset="/f/orx:meta/orx:instanceID" calculate="concat('uuid:', uuid())"/>
		<instance id="list"><root xmlns=""><item><name>x</name><title>Ex</title></item></root></instance>`,
		`<f id=" old form " orx:version="v2" xmlns=""><g><a/></g><pick/><multi/><many/><orx:meta><orx:instanceID/></orx:meta></f>`,
		`<group ref="/f/g"><label>G</label><secret bind="b1"><label>Pre <h:span>bold</h:span> <output ref="../../pick"/></label></secret></group>
		<select1 ref="/f/pick"><label>Pick</label><item><label>One</label><value> 1 </value></item><item><value>2</value></item></select1>
		<select ref="/f/multi"><itemset nodeset="randomize( instance(&quot;list&quot;)/root/item[ name = ']' and x = &quot;)&quot; ] )"><value ref="./name"/><label ref="title"/></itemset></select>
		<group><label>Around</label><repeat nodeset="/f/many" jr:count="/f/g/a" jr:noAddRemove="true()"/></group>`)))
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "old form" || s.Version != "v2" {
		t.Errorf("%q %q", s.ID, s.Version)
	}
	if a := field(t, s, "g/a"); describe(a) != "g/a value int input read_only" || a.Label[""] != "Pre bold ${pick}" {
		t.Errorf("%+v", a)
	}
	if c := field(t, s, "pick").Choices; len(c) != 2 || c[0].Value != "1" || c[0].Label[""] != "One" || c[1].Label == nil {
		t.Errorf("%+v", c)
	}
	if c := field(t, s, "multi").Choices; len(c) != 1 || c[0].Value != "x" || c[0].Label[""] != "Ex" {
		t.Errorf("%+v", c)
	}
	if r := field(t, s, "many"); r.Kind != KindRepeat || r.Label[""] != "Around" {
		t.Errorf("%+v", r)
	}
	if !field(t, s, "meta/instanceID").Meta {
		t.Error("meta with a prefix is not recognised")
	}
}

func TestParseRefuses(t *testing.T) {
	const f = `<f id="f" version="1"><a/><b><c/></b><meta><instanceID/></meta></f>`
	deep := strings.Repeat("<x>", 101) + strings.Repeat("</x>", 101)
	many := `<f id="f">` + func() string {
		var b strings.Builder
		for i := range maxFields + 1 {
			fmt.Fprintf(&b, "<q%d/>", i)
		}
		return b.String()
	}() + `</f>`
	for name, c := range map[string]struct{ form, code string }{
		"document type":        {`<!DOCTYPE x [<!ENTITY a "b">]>` + form("", f, ""), "doctype"},
		"in a comment":         {form("<!-- <!DocType x> -->", f, ""), "doctype"},
		"entity":               {form("", `<f id="f"><a>&boom;</a></f>`, ""), "not_xml"},
		"too deep":             {form("", `<f id="f">`+deep+`</f>`, ""), "too_deep"},
		"too large":            {strings.Repeat(" ", MaxBytes+1), "too_large"},
		"not closed":           {strings.TrimSuffix(form("", f, ""), "</h:html>"), "not_xml"},
		"crossed tags":         {form("", `<f id="f"><a><b></a></b></f>`, ""), "not_xml"},
		"two roots":            {form("", f, "") + "<x/>", "not_xml"},
		"text after":           {form("", f, "") + "x", "not_xml"},
		"unknown prefix":       {form("", `<f id="f"><no:a/></f>`, ""), "not_xml"},
		"attribute twice":      {form("", `<f id="f" id="g"/>`, ""), "not_xml"},
		"same attribute twice": {form("", `<f id="f" xmlns:p="urn:x" xmlns:q="urn:x"><a p:z="1" q:z="2"/></f>`, ""), "not_xml"},
		"not UTF-8":            {form("", "<f id=\"f\"><a>\xff</a></f>", ""), "not_xml"},
		"other encoding":       {`<?xml version="1.0" encoding="UTF-16"?>` + form("", f, ""), "not_xml"},
		"empty":                {"", "not_xml"},
		"just text":            {"hello", "not_xml"},
		"another document":     {`<html><body><p>Hi</p></body></html>`, "no_instance"},
		"no instance":          {form("", "", ""), "no_instance"},
		"no id":                {form("", `<f version="1"><a/></f>`, ""), "no_form_id"},
		"a model above":        {strings.Replace(form("", f, ""), "<h:head>", "<h:head><extra><p><model/></p></extra>", 1), "model_hidden"},
		"a model outside":      {strings.Replace(form("", f, ""), "<h:head>", "<extra><model/></extra><h:head>", 1), "model_hidden"},
		"a model before":       {strings.Replace(form("", f, ""), "<h:head>", "<model/><h:head>", 1), "model_hidden"},
		"a model after":        {strings.Replace(form("", f, ""), "</h:body>", "</h:body><h:model/>", 1), "model_hidden"},
		"a model around":       {strings.NewReplacer("<h:html", "<h:model", "</h:html", "</h:model").Replace(form("", f, "")), "model_hidden"},
		"bind to nothing":      {form(`<bind nodeset="/f/zz"/>`, f, ""), "bind_outside"},
		"bind outside":         {form(`<bind nodeset="/g/a"/>`, f, ""), "bind_outside"},
		"bind above the root":  {form(`<bind nodeset="../../a"/>`, f, ""), "bind_outside"},
		"bind without a node":  {form(`<bind type="int"/>`, f, ""), "bind_outside"},
		"bind to no attribute": {form(`<bind nodeset="/f/a/@id"/>`, f, ""), "bind_outside"},
		"control for nothing":  {form("", f, `<input ref="/f/zz"/>`), "control_outside"},
		"repeat of nothing":    {form("", f, `<repeat nodeset="/f/zz"/>`), "control_outside"},
		"two controls":         {form("", f, `<input ref="/f/a"/><select1 ref="/f/a"/>`), "two_controls"},
		"two repeats":          {form("", f, `<repeat nodeset="/f/b"/><repeat nodeset="/f/b"/>`), "two_controls"},
		"same name twice":      {form("", `<f id="f"><a/><a/></f>`, `<input ref="/f/a"/>`), "duplicate_field"},
		"too many fields":      {form("", many, ""), "too_many_fields"},
		"name too long":        {form("", `<f id="f"><`+strings.Repeat("a", maxPath+1)+`/></f>`, ""), "path_too_long"},
		"entity for no list":   {form("", `<f id="f"><a/><meta><entity dataset=""/></meta></f>`, ""), "entity_list_missing"},
		"saved to no entity":   {form(`<bind nodeset="/f/a" entities:saveto="x"/>`, f, ""), "entity_missing"},
	} {
		_, err := Parse([]byte(c.form))
		var r *Refusal
		if !errors.Is(err, ErrForm) || !errors.As(err, &r) || r.Code != c.code {
			t.Errorf("%s: got %v, want %s", name, err, c.code)
		}
	}
	// As much of a long path is shown in every script: a Bangla letter is three bytes long.
	for _, letter := range []string{"a", "ক"} {
		_, err := Parse([]byte(form(`<bind nodeset="/`+strings.Repeat(letter, 300)+`"/>`, f, "")))
		var r *Refusal
		if want := "/" + strings.Repeat(letter, 199) + "…"; !errors.As(err, &r) || r.Detail != want {
			t.Errorf("300 times %s: %v", letter, err)
		}
	}
	newer := strings.Replace(form("", f, ""), "<model>", `<model entities:entities-version="2026.1.0">`, 1)
	if _, err := Parse([]byte(newer)); err == nil || !strings.Contains(err.Error(), "entities_version") {
		t.Errorf("a newer entities version: %v", err)
	}
	for _, v := range []string{"2022.1.0", "2023.1.0", "2024.1.0", "2025.1.0", "2025.1.7"} {
		if !entitiesKnown(v) {
			t.Errorf("%s refused", v)
		}
	}
}

// TestSharedListsStaySmall checks that many questions on one long list, or one long label at many
// questions, do not multiply.
func TestSharedListsStaySmall(t *testing.T) {
	var items, nodes, body strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&items, "<item><name>v%d</name><label>Village %d</label></item>", i, i)
	}
	for i := range 500 {
		fmt.Fprintf(&nodes, "<q%d/>", i)
		fmt.Fprintf(&body, `<select1 ref="/f/q%d"><itemset nodeset="instance('v')/root/item[z=/f/q%d]"><value ref="name"/><label ref="label"/></itemset></select1>`, i, i)
	}
	s, err := Parse([]byte(form(`<instance id="v"><root>`+items.String()+`</root></instance>`, `<f id="f" version="1">`+nodes.String()+`</f>`, body.String())))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Pack()
	if err != nil || len(b) > 300_000 {
		t.Fatal(len(b), err)
	}
	var back Schema
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if c := field(t, &back, "q499").Choices; len(c) != 2000 || c[1999].Value != "v1999" {
		t.Fatal(len(c))
	}
	small := back.Within(200_000)
	kept := 0
	for _, f := range small.Fields {
		if len(f.Choices) > 0 {
			kept++
		} else if !f.ChoicesCut {
			t.Fatal("choices left out without saying so")
		}
	}
	if kept != 2 || len(field(t, &back, "q0").Choices) != 2000 {
		t.Errorf("%d lists kept", kept)
	}

	long := strings.Repeat("x", 1<<20)
	body.Reset()
	for i := range 500 {
		fmt.Fprintf(&body, `<input ref="/f/q%d"><label ref="jr:itext('l')"/></input>`, i)
	}
	_, err = Parse([]byte(form(`<itext><translation lang="en"><text id="l"><value>`+long+`<output value="/f/q1"/></value></text></translation></itext>`, `<f id="f" version="1">`+nodes.String()+`</f>`, body.String())))
	var r *Refusal
	if !errors.As(err, &r) || r.Code != "too_large" {
		t.Errorf("one long label at 500 questions: %v", err)
	}
}

func TestPackKeepsEverything(t *testing.T) {
	for _, name := range []string{"household.xml", "extras.xml", "lists.xml"} {
		s := load(t, name)
		packed, err := s.Pack()
		if err != nil {
			t.Fatal(err)
		}
		whole, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range [][]byte{packed, whole} {
			var back Schema
			if err := json.Unmarshal(b, &back); err != nil {
				t.Fatal(err)
			}
			if again, err := json.Marshal(&back); err != nil || string(again) != string(whole) {
				t.Errorf("%s changed in storage: %v", name, err)
			}
		}
		if strings.Contains(string(whole), "null") {
			t.Errorf("%s has a null list", name)
		}
	}
	if err := json.Unmarshal([]byte(`{"fields":[{"path":"a"}],"uses":{"a":3}}`), new(Schema)); err == nil {
		t.Error("a damaged schema was read")
	}
}
