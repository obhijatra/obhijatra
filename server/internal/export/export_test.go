// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

var ctx = context.Background()

type world struct {
	t         *testing.T
	s         *site.Site
	clk       *testkit.Clock
	svc       Service
	project   string
	form      store.Form
	version   store.FormVersion
	schema    *xform.Schema
	collector authz.Principal
	manager   authz.Principal
	// ids are the records by the last letter of their instance.
	ids map[string]string
}

func newWorld(t *testing.T, s *site.Site, c *testkit.Clock) *world {
	w := &world{t: t, s: s, clk: c, svc: Service{Data: data.New(s)}, schema: datatest.Household(), ids: map[string]string{}}
	w.svc.Data.Read = datatest.ReadJSON
	w.project = testkit.Project(t, s, "Water")
	w.form = datatest.Form(t, s, w.project, "household", "")
	w.version = datatest.Version(t, s, w.form, w.schema)
	_, w.collector = testkit.Person(t, s, "Karim Ali", "collector", w.project)
	_, w.manager = testkit.Person(t, s, "Mina Roy", "data-manager", w.project)
	return w
}

func each(t *testing.T, fn func(*world)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(newWorld(t, s, c)) })
}

func (w *world) send(name, answers string, files ...data.File) {
	w.t.Helper()
	w.clk.Add(time.Hour)
	out := datatest.Receive(w.t, w.svc.Data, w.collector, datatest.Incoming(w.collector, w.form, w.version, w.schema, datatest.Record("uuid:"+name, "", answers), files...))
	if out.Status != "accepted" {
		w.t.Fatalf("%s: %+v", name, out)
	}
	w.ids[name] = out.Submission
}

const (
	rina = `{"start":"2026-12-20T09:15:00.000+06:00","name":"রিনা, \"বড়\"","district":"=cmd()","visit":{"date":"2026-12-20","age":41,"income":"10.50","water":"yes","crops":["rice","jute"]},
		"place":{"lat":25.75,"lon":89.25,"alt":12,"acc":4.5},"photo":"door.jpg",
		"member":[{"name":"Tuli","age":3,"illness":[{"what":"fever"},{"what":"cough\ncold"}]},{"name":"Babu","age":70}]}`
	karim = `{"name":"Karim","district":"+8801700000000","visit":{"date":"2026-12-21","age":7,"income":".5","water":"no","crops":["fish"]}}`
)

func (w *world) fill() {
	w.t.Helper()
	w.send("a", rina, datatest.File(w.t, w.s, "door.jpg", "image/jpeg", "picture"))
	w.send("b", karim)
}

func (w *world) prepare(who authz.Principal, o Options) (*Job, error) {
	w.t.Helper()
	sc, err := authz.Decide(who, authz.SubmissionExport, w.project)
	if err != nil {
		return nil, err
	}
	return w.svc.Prepare(ctx, sc, w.form.ID, o)
}

// export writes an export and returns it with IDs replaced by the letters of the records.
func (w *world) export(o Options) (*Job, []byte) {
	w.t.Helper()
	j, err := w.prepare(w.manager, o)
	if err != nil {
		w.t.Fatal(err)
	}
	var b bytes.Buffer
	if err := j.Write(ctx, &b); err != nil {
		w.t.Fatal(err)
	}
	if left, err := filepath.Glob(filepath.Join(w.s.Blobs.Incoming(), "*")); err != nil || len(left) > 0 {
		w.t.Errorf("temporary files left behind: %v %v", left, err)
	}
	return j, b.Bytes()
}

func (w *world) plain(s string) string {
	for letter, id := range w.ids {
		s = strings.ReplaceAll(s, id, letter)
	}
	return s
}

// unzip returns the entries of a ZIP file, in order.
func unzip(t *testing.T, b []byte) (names []string, content map[string]string) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	content = map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		names = append(names, f.Name)
		content[f.Name] = string(text)
	}
	return names, content
}

func want(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", what, got, want)
	}
}

func TestCSV(t *testing.T) {
	each(t, func(w *world) {
		w.fill()
		j, b := w.export(Options{Format: "csv"})
		want(w.t, "file", j.Name+" "+j.Type, "household-"+w.s.Clock().Format(time.DateOnly)+"-csv.zip application/zip")
		names, files := unzip(w.t, b)
		want(w.t, "entries", strings.Join(names, " "), "household.csv household-member.csv household-member-illness.csv")
		want(w.t, "records", w.plain(files["household.csv"]), `_record,start,name,district,date,age,income,water,crops,place_latitude,place_longitude,place_altitude,place_accuracy,photo
a,2026-12-20T09:15:00.000+06:00,"রিনা, ""বড়""",'=cmd(),2026-12-20,41,10.50,yes,rice jute,25.75,89.25,12,4.5,door.jpg
b,,Karim,+8801700000000,2026-12-21,7,0.5,no,fish,,,,,
`)
		want(w.t, "members", w.plain(files["household-member.csv"]), `_record,_row,_parent,_position,name,age
a,a/member[1],a,1,Tuli,3
a,a/member[2],a,2,Babu,70
`)
		want(w.t, "illnesses", w.plain(files["household-member-illness.csv"]), `_record,_row,_parent,_position,what
a,a/member[1]/illness[1],a/member[1],1,fever
a,a/member[1]/illness[2],a/member[1],2,"cough
cold"
`)

		_, b = w.export(Options{Format: "csv", Fields: []string{"name", "visit"}, Headers: "labels", Values: "labels", Language: "বাংলা (bn)", Groups: true, Split: true, BOM: true, RawFormulas: true})
		want(w.t, "labels", w.plain(string(b)), "\ufeff"+`_record,নাম,পরিদর্শন/তারিখ,পরিদর্শন/বয়স,পরিদর্শন/আয়,পরিদর্শন/নিরাপদ পানি?,পরিদর্শন/ফসল,পরিদর্শন/ফসল/ধান,পরিদর্শন/ফসল/পাট,পরিদর্শন/ফসল/মাছ
a,"রিনা, ""বড়""",2026-12-20,41,10.50,হ্যাঁ,ধান; পাট,1,1,0
b,Karim,2026-12-21,7,0.5,না,মাছ,0,0,1
`)
		_, b = w.export(Options{Format: "csv", Fields: []string{"visit/crops", "district"}, Split: true, RawFormulas: true})
		want(w.t, "codes", w.plain(string(b)), `_record,district,crops,crops/rice,crops/jute,crops/fish
a,=cmd(),rice jute,1,1,0
b,+8801700000000,fish,0,0,1
`)
		_, b = w.export(Options{Format: "csv", Fields: []string{"member/illness/what"}})
		names, files = unzip(w.t, b)
		want(w.t, "only what is needed", strings.Join(names, " ")+"\n"+w.plain(files["household-member.csv"]), `household.csv household-member.csv household-member-illness.csv
_record,_row,_parent,_position
a,a/member[1],a,1
a,a/member[2],a,2
`)
		_, b = w.export(Options{Format: "csv", Fields: []string{"name"}, Records: data.RecordSelection{Where: &data.RecordFilter{Field: "visit/age", Op: "lt", Value: "10"}}})
		want(w.t, "filtered", w.plain(string(b)), "_record,name\nb,Karim\n")
		_, b = w.export(Options{Format: "csv", Fields: []string{"name"}, Records: data.RecordSelection{Search: "nobody"}})
		want(w.t, "empty", string(b), "_record,name\n")
	})
}

// A number is the same in a filter, a chart and an export, however the device wrote it.
func TestNumbersInExports(t *testing.T) {
	each(t, func(w *world) {
		schema := datatest.Household()
		schema.Version = "2"
		schema.Fields = append(schema.Fields, xform.Field{Path: "sum", Kind: xform.KindValue, Type: "string", Calculated: true})
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		for i, answers := range []string{`"1.0E7"`, `"+6000000.50"`, `"5.0E-4"`, `".5"`, `"1.50"`, `"007"`, `"12E4"`, `"3.3333333333333335"`, `"8801700000000123"`, `"1.0E30"`, `"1e99"`, `"` + strings.Repeat("9", 101) + `"`} {
			w.send(string(rune('a'+i)), `{"visit":{"income":`+answers+`},"sum":`+answers+`}`)
		}
		_, b := w.export(Options{Format: "xlsx", Fields: []string{"visit/income", "sum"}})
		_, files := unzip(w.t, b)
		long := strings.Repeat("9", 101)
		want(w.t, "cells", w.plain(readSheet(w.t, files["xl/worksheets/sheet1.xml"])), `A1=s1:_record|B1=s1:income|C1=s1:sum|
A2=s:a|B2=n:10000000|C2=n:10000000|
A3=s:b|B3=n:6000000.50|C3=s:+6000000.50|
A4=s:c|B4=n:0.0005|C4=n:0.0005|
A5=s:d|B5=n:0.5|C5=n:0.5|
A6=s:e|B6=n:1.50|C6=s:1.50|
A7=s:f|B7=n:007|C7=s:007|
A8=s:g|B8=n:120000|C8=s:12E4|
A9=s:h|B9=n:3.3333333333333335|C9=n:3.3333333333333335|
A10=s:i|B10=s:8801700000000123|C10=s:8801700000000123|
A11=s:j|B11=s:1000000000000000000000000000000|C11=s:1.0E30|
A12=s:k|B12=s:1e99|C12=s:1e99|
A13=s:l|B13=s:`+long+`|C13=s:`+long+`|
`)
	})
}

func TestSystemColumns(t *testing.T) {
	each(t, func(w *world) {
		w.send("a", rina)
		w.send("b", karim)
		w.clk.Add(time.Minute)
		sc, err := authz.Decide(w.manager, authz.SubmissionDelete, w.project)
		if err != nil {
			w.t.Fatal(err)
		}
		if _, err := w.svc.Data.Delete(ctx, sc, w.form.ID, []string{w.ids["b"]}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		dhaka, err := time.LoadLocation("Asia/Dhaka")
		if err != nil {
			w.t.Fatal(err)
		}
		at := func(d time.Duration) string { return w.s.Clock().Add(d).In(dhaka).Format("2006-01-02T15:04:05-07:00") }
		_, b := w.export(Options{Format: "csv", Fields: []string{"visit/age"}, System: true, TimeZone: "Asia/Dhaka", Records: data.RecordSelection{Deleted: "with", Quarantined: "with"}})
		first, second := at(-61*time.Minute), at(-time.Minute)
		want(w.t, "columns", w.plain(string(b)), `_record,age,_name,_instance,_form_version,_revision,_collector,_source,_link,_review,_completed_at,_received_at,_updated_at,_files_missing,_quarantine,_deleted_at
a,41,Visit uuid:a,uuid:a,1,1,Karim Ali,device,,received,`+first+`,`+first+`,`+first+`,0,,
b,7,Visit uuid:b,uuid:b,1,1,Karim Ali,device,,received,`+second+`,`+second+`,`+at(0)+`,0,,`+at(0)+`
`)
		_, b = w.export(Options{Format: "ndjson", Fields: []string{"visit/age", "member/name"}, System: true, TimeZone: "Asia/Dhaka"})
		want(w.t, "ndjson", w.plain(string(b)), `{"id":"a","name":"Visit uuid:a","instance":"uuid:a","form_version":"1","revision":1,"collector":"Karim Ali","source":"device","link":"","review":"received","completed_at":"`+
			first+`","received_at":"`+first+`","updated_at":"`+first+`","files_missing":0,"data":{"member":[{"name":"Tuli"},{"name":"Babu"}],"visit":{"age":41}}}`+"\n")
	})
}

func TestJSON(t *testing.T) {
	each(t, func(w *world) {
		_, b := w.export(Options{Format: "json"})
		want(w.t, "no records", string(b), "[]\n")
		w.fill()
		_, b = w.export(Options{Format: "json"})
		var got []struct {
			ID   string
			Data any
		}
		if err := json.Unmarshal(b, &got); err != nil || len(got) != 2 {
			w.t.Fatalf("%v: %s", err, b)
		}
		var original any
		if err := json.Unmarshal([]byte(rina), &original); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "answers", store.JSON(got[0].Data), store.JSON(original))
	})
}

func TestMaps(t *testing.T) {
	line := `{"lat":1,"lon":2,"alt":0,"acc":0}`
	corner := func(lat, lon string) string { return `{"lat":` + lat + `,"lon":` + lon + `}` }
	each(t, func(w *world) {
		schema := datatest.Household()
		schema.Version = "2"
		schema.Fields = append(schema.Fields, xform.Field{Path: "road", Kind: xform.KindValue, Type: "geotrace"}, xform.Field{Path: "member/field", Kind: xform.KindValue, Type: "geoshape"})
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		w.fill()
		// The corners of the field are given clockwise and not closed.
		w.send("c", `{"name":"<Mina> & co","road":[`+line+`,`+corner("3", `"4.50"`)+`],"member":[{"field":[`+corner("0", "0")+`,`+corner("1", "0")+`,`+corner("1", "1")+`]},{"field":[`+line+`]}]}`)
		w.send("d", `{"place":{"lat":95,"lon":2},"road":[`+line+`]}`)
		_, b := w.export(Options{Format: "geojson", Fields: []string{"name", "place", "road", "member/field"}})
		want(w.t, "geojson", w.plain(string(b)), `{"type":"FeatureCollection","features":[
{"geometry":{"coordinates":[89.25,25.75,12],"type":"Point"},"properties":{"_question":"place","_record":"a","name":"রিনা, \"বড়\""},"type":"Feature"},
{"geometry":{"coordinates":[[2,1,0],[4.50,3]],"type":"LineString"},"properties":{"_question":"road","_record":"c","name":"\u003cMina\u003e \u0026 co"},"type":"Feature"},
{"geometry":{"coordinates":[[[0,0],[1,1],[0,1],[0,0]]],"type":"Polygon"},"properties":{"_parent":"c","_position":1,"_question":"member/field","_record":"c","_row":"c/member[1]"},"type":"Feature"}
]}
`)
		_, b = w.export(Options{Format: "kml", Fields: []string{"name", "place", "road", "member/field"}})
		text := w.plain(string(b))
		for _, part := range []string{
			`<name>Visit uuid:a</name><ExtendedData><Data name="_question"><value>place</value></Data><Data name="_record"><value>a</value></Data>`,
			`<Point><coordinates>89.25,25.75,12</coordinates></Point>`, `<value>&lt;Mina&gt; &amp; co</value>`,
			`<LineString><tessellate>1</tessellate><coordinates>2,1,0 4.50,3</coordinates></LineString>`,
			`<outerBoundaryIs><LinearRing><coordinates>0,0 1,1 0,1 0,0</coordinates></LinearRing></outerBoundaryIs>`,
		} {
			if !strings.Contains(text, part) {
				w.t.Errorf("KML has no %s:\n%s", part, text)
			}
		}
		if err := xml.Unmarshal(b, new(struct{ XMLName xml.Name })); err != nil || strings.Count(text, "<Placemark>") != 3 {
			w.t.Errorf("KML: %v\n%s", err, text)
		}
		nobody := data.RecordSelection{Search: "nobody"}
		_, b = w.export(Options{Format: "geojson", Records: nobody})
		if !json.Valid(b) {
			w.t.Errorf("empty GeoJSON: %s", b)
		}
		_, b = w.export(Options{Format: "kml", Records: nobody})
		if err := xml.Unmarshal(b, new(struct{ XMLName xml.Name })); err != nil {
			w.t.Errorf("empty KML: %v: %s", err, b)
		}
		var bad BadOption
		if _, err := w.prepare(w.manager, Options{Format: "kml", Fields: []string{"name"}}); !errors.As(err, &bad) || bad.Why != "no_places" {
			w.t.Errorf("a map without places: %v", err)
		}
	})
}

func TestMedia(t *testing.T) {
	each(t, func(w *world) {
		schema := datatest.Household()
		schema.Version = "2"
		schema.Fields = append(schema.Fields, xform.Field{Path: "voice", Kind: xform.KindValue, Type: "binary", Media: "audio/*"})
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		w.fill()
		lost := datatest.File(w.t, w.s, "lost.jpg", "image/jpeg", "gone")
		w.send("c", `{"photo":"ছবি.jpg","voice":"talk.m4a"}`, datatest.File(w.t, w.s, "ছবি.jpg", "image/jpeg", "bangla"), datatest.File(w.t, w.s, "talk.m4a", "audio/mp4", "sound"))
		w.send("e", `{}`, datatest.File(w.t, w.s, "a:b", "", "1"), datatest.File(w.t, w.s, "a_b", "", "2"))
		w.send("d", `{"photo":"lost.jpg"}`, lost)
		if _, err := w.s.Blobs.DeleteUnused(lost.SHA, 0); err != nil {
			w.t.Fatal(err)
		}
		names, files := unzip(w.t, func() []byte { _, b := w.export(Options{Format: "media"}); return b }())
		want(w.t, "files", w.plain(strings.Join(names, " ")), "a/door.jpg c/talk.m4a c/ছবি.jpg e/a_b e/a_b_2 missing-files.txt")
		want(w.t, "content", files[w.ids["a"]+"/door.jpg"]+files[w.ids["c"]+"/ছবি.jpg"], "picturebangla")
		want(w.t, "missing", w.plain(files["missing-files.txt"]), "These files are named by records but are not on the server:\nd/lost.jpg\n")
		names, _ = unzip(w.t, func() []byte { _, b := w.export(Options{Format: "media", Fields: []string{"voice"}}); return b }())
		want(w.t, "chosen files", w.plain(strings.Join(names, " ")), "c/talk.m4a")
	})
	for name, safe := range map[string]string{"../../etc/passwd": "_.._etc_passwd", "..": "file", "a:b\\c.jpg": "a_b_c.jpg", "photo.jpg ": "photo.jpg"} {
		want(t, name, entryName(name), safe)
	}
}

// unions is a form whose list uses the same codes in every district, as official area codes do.
const unions = `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"><h:head><h:title>Unions</h:title><model>
	<instance><data id="household" version="2"><district/><union/><seen/><meta><instanceID/></meta></data></instance>
	<instance id="unions"><root xmlns="">
		<item><name>1</name><label>Alpha</label><district>a</district></item><item><name>2</name><label>Gamma</label><district>a</district></item>
		<item><name>1</name><label>Beta</label><district>b</district></item><item><name>2</name><label>Gamma</label><district>b</district></item></root></instance>
	<bind nodeset="/data/district" type="string"/><bind nodeset="/data/union" type="string"/></model></h:head><h:body><input ref="/data/district"><label>District</label></input>
	<select1 ref="/data/union"><label>Union</label><itemset nodeset="instance('unions')/root/item[district = /data/district]"><value ref="name"/><label ref="label"/></itemset></select1>
	<select ref="/data/seen"><label>Seen</label><itemset nodeset="instance('unions')/root/item[district = /data/district]"><value ref="name"/><label ref="label"/></itemset></select></h:body></h:html>`

// A CSV file is split at semicolons in many countries, and one line of an answer is one row then. What
// people typed must not become a formula there; what was measured must stay readable for maps.
func TestCSVKeepsFormulasOut(t *testing.T) {
	each(t, func(w *world) {
		schema := datatest.Household()
		schema.Version = "2"
		schema.Fields = append(schema.Fields, xform.Field{Path: "road", Kind: xform.KindValue, Type: "geotrace"})
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		w.send("a", `{"name":"x;=1+cmd|' /C calc'!A0;y","district":"a\t=1","visit":{"income":"-5.0E0"},"road":[{"lat":-23.1,"lon":-46.1},{"lat":-23.2,"lon":"-46.2","alt":1,"acc":-1}]}`)
		w.send("b", `{"name":"a\n-1+1\n-5","district":"x;\"@y","road":"-1;=2"}`)
		w.send("c", `{"road":[{"lat":"=1","lon":2}]}`)
		o := Options{Format: "csv", Fields: []string{"name", "district", "visit/income", "road"}}
		_, b := w.export(o)
		want(w.t, "file", w.plain(string(b)), `_record,name,district,income,road
a,x;'=1+cmd|' /C calc'!A0;y,a	'=1,-5,-23.1 -46.1 0 0; -23.2 -46.2 1 -1
b,"a
'-1+1
-5","x;'""@y",,-1;'=2
c,,,,"[{""lat"":""=1"",""lon"":2}]"
`)
		o.RawFormulas = true
		_, b = w.export(o)
		if !strings.Contains(string(b), ",x;=1+cmd|") {
			w.t.Errorf("asked for as it is: %s", b)
		}
	})
}

// A code that stands for more than one place must never be exported under the name of just one.
func TestCodesWithSeveralMeanings(t *testing.T) {
	each(t, func(w *world) {
		schema, err := xform.Parse([]byte(unions))
		if err != nil {
			w.t.Fatal(err)
		}
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		w.send("a", `{"district":"a","union":"1","seen":["1","2"]}`)
		w.send("b", `{"district":"b","union":"1","seen":["2"]}`)
		w.send("c", `{"district":"b","union":"2"}`)
		fields := []string{"district", "union", "seen"}
		_, b := w.export(Options{Format: "csv", Fields: fields, Values: "labels", Headers: "labels", Split: true})
		want(w.t, "in words", w.plain(string(b)), `_record,District,Union,Seen,Seen/1 (Alpha / Beta),Seen/Gamma
a,a,1 (Alpha / Beta),1 (Alpha / Beta); Gamma,1,1
b,b,1 (Alpha / Beta),Gamma,0,1
c,b,Gamma,,,
`)
		_, b = w.export(Options{Format: "csv", Fields: fields, Split: true})
		want(w.t, "in codes", w.plain(string(b)), "_record,district,union,seen,seen/1,seen/2\na,a,1,1 2,1,1\nb,b,1,2,0,1\nc,b,2,,,\n")
		_, b = w.export(Options{Format: "spss", Fields: fields})
		_, files := unzip(w.t, b)
		if part := "VALUE LABELS union\n  1\n      '1'\n  2\n      'Gamma'.\n"; !strings.Contains(files["household.sps"], part) {
			w.t.Errorf("SPSS program has no %q:\n%s", part, files["household.sps"])
		}
		_, b = w.export(Options{Format: "stata", Fields: fields})
		_, files = unzip(w.t, b)
		if part := "label define union 1 \"1\", modify\nlabel define union 2 \"Gamma\", modify\nlabel values"; !strings.Contains(files["household.do"], part) {
			w.t.Errorf("Stata program has no %q:\n%s", part, files["household.do"])
		}

		sc, err := authz.Decide(w.manager, authz.SubmissionSummary, w.project)
		if err != nil {
			w.t.Fatal(err)
		}
		sum, err := w.svc.Data.Summarise(ctx, sc, w.form.ID, data.SummaryQuery{Questions: []string{"union", "seen"}})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "one bar for each code", fmt.Sprint(sum.Questions[0].Choices, sum.Questions[1].Choices), "[{1 2} {2 1}] [{1 1} {2 2}]")
	})
}

func TestManyMeaningsAreCutShort(t *testing.T) {
	f := xform.Field{Type: "select1"}
	for i := range 200_000 {
		f.Choices = append(f.Choices, xform.Choice{Value: "7", Label: xform.Text{"": fmt.Sprint("Place ", i)}})
	}
	got := (&Job{shape: &data.Shape{}}).choices(f)
	want(t, "choice", fmt.Sprint(got), "[{7 7 (Place 0 / Place 1 / Place 2 / Place 3 / Place 4 / …) true}]")
}

// TestVersionsTogether checks that records of different versions stand in the same columns.
func TestVersionsTogether(t *testing.T) {
	each(t, func(w *world) {
		w.send("a", karim)
		schema := datatest.Household()
		schema.Version = "2"
		i := slices.IndexFunc(schema.Fields, func(f xform.Field) bool { return f.Path == "district" })
		schema.Fields[i] = xform.Field{Path: "phone", Kind: xform.KindValue, Type: "string"}
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		w.send("b", `{"name":"Mina","phone":"0170","visit":{"age":30}}`)
		_, b := w.export(Options{Format: "csv", Fields: []string{"name", "phone", "district", "visit/age"}})
		want(w.t, "merged", w.plain(string(b)), "_record,name,district,phone,age\na,Karim,+8801700000000,,7\nb,Mina,,0170,30\n")
	})
}

// What a question asked stays in the files when its name becomes that of a group or repeat, and the
// other way round.
func TestQuestionsThatBecameGroups(t *testing.T) {
	each(t, func(w *world) {
		value := func(path, kind string) xform.Field {
			return xform.Field{Path: path, Kind: xform.KindValue, Type: kind, Label: xform.Text{"": strings.ToUpper(path)}}
		}
		in := func(kind, path string, fields ...xform.Field) []xform.Field {
			return append([]xform.Field{{Path: path, Kind: kind, Label: xform.Text{"": "All " + path}}}, fields...)
		}
		publish := func(version string, fields ...[]xform.Field) {
			w.schema = &xform.Schema{ID: "household", Version: version, Fields: slices.Concat(fields...)}
			w.version = datatest.Version(w.t, w.s, w.form, w.schema)
		}
		photo := []xform.Field{value("photo", "binary")}
		publish("2", []xform.Field{value("who", "string"), value("home", "geopoint")}, in(xform.KindRepeat, "kids", value("kids/age", "int")), photo)
		w.send("a", `{"who":"Rina","home":{"lat":25.5,"lon":89.5},"kids":[{"age":3},{"age":5}],"photo":"door.jpg"}`, datatest.File(w.t, w.s, "door.jpg", "image/jpeg", "picture"))
		publish("3", in(xform.KindRepeat, "who", value("who/name", "string")), in(xform.KindGroup, "home", value("home/lat", "string")), []xform.Field{value("kids", "int")}, in(xform.KindGroup, "photo", value("photo/of", "string")))
		w.send("b", `{"who":[{"name":"Karim"},{"name":"Mina"}],"home":{"lat":"north"},"kids":4,"photo":{"of":"barn"}}`)

		_, b := w.export(Options{Format: "csv", Fields: []string{"who", "who#", "home", "home#", "kids", "kids#", "photo", "photo#"}})
		_, files := unzip(w.t, b)
		want(w.t, "records", w.plain(files["household.csv"]), "_record,who,home_latitude,home_longitude,home_altitude,home_accuracy,lat,kids,photo,of\na,Rina,25.5,89.5,,,,,door.jpg,\nb,,,,,,north,4,,barn\n")
		want(w.t, "people", w.plain(files["household-who.csv"]), "_record,_row,_parent,_position,name\nb,b/who[1],b,1,Karim\nb,b/who[2],b,2,Mina\n")
		want(w.t, "kids", w.plain(files["household-kids.csv"]), "_record,_row,_parent,_position,age\na,a/kids[1],a,1,3\na,a/kids[2],a,2,5\n")
		_, b = w.export(Options{Format: "csv", Headers: "labels", Fields: []string{"who#", "kids#"}})
		want(w.t, "labels", w.plain(string(b)), "_record,WHO,KIDS\na,Rina,\nb,,4\n")

		_, b = w.export(Options{Format: "ndjson", Fields: []string{"who#", "home/lat", "kids#"}})
		want(w.t, "JSON", w.plain(string(b)), `{"id":"a","data":{"who":"Rina"}}`+"\n"+`{"id":"b","data":{"home":{"lat":"north"},"kids":4}}`+"\n")
		_, b = w.export(Options{Format: "geojson", Fields: []string{"home#", "who#"}})
		want(w.t, "places", string(b), `{"type":"FeatureCollection","features":[
{"geometry":{"coordinates":[89.5,25.5],"type":"Point"},"properties":{"_question":"home","_record":"`+w.ids["a"]+`","who":"Rina"},"type":"Feature"}
]}
`)
		_, b = w.export(Options{Format: "media", Fields: []string{"photo#"}})
		names, _ := unzip(w.t, b)
		want(w.t, "files", w.plain(strings.Join(names, " ")), "a/door.jpg")
		_, b = w.export(Options{Format: "media", Fields: []string{"photo"}})
		names, _ = unzip(w.t, b)
		want(w.t, "no files", strings.Join(names, " "), "")
	})
}

func TestNamesDiffer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		value := func(path, label string) xform.Field {
			return xform.Field{Path: path, Kind: xform.KindValue, Type: "string", Label: xform.Text{"": label}}
		}
		schema := &xform.Schema{ID: "household", Version: "2", Fields: []xform.Field{value("name", "Name"), value("a", "A"), {Path: "g", Kind: xform.KindGroup}, value("g/name", "Name"), value("g/_record", "x"), value("byte", "B"), value("2x", "B")}}
		w.schema, w.version = schema, datatest.Version(t, s, w.form, schema)
		w.send("a", `{"name":"1","g":{"name":"2","_record":"3"},"a":"4"}`)
		fields := Options{Format: "csv", Fields: []string{"name", "a", "g", "byte", "2x"}}
		_, b := w.export(fields)
		header, _, _ := strings.Cut(string(b), "\n")
		want(t, "names", header, "_record,name,a,g/name,g/_record,byte,2x")
		fields.Headers = "labels"
		_, b = w.export(fields)
		header, _, _ = strings.Cut(string(b), "\n")
		want(t, "labels", header, "_record,Name,A,g/Name,x,B,B_2")
		fields.Format = "stata"
		_, b = w.export(fields)
		_, files := unzip(t, b)
		header, _, _ = strings.Cut(files["household.csv"], "\n")
		want(t, "variables", header, "r_record,name,a,g_name,g__record,byte_,v2x")
	})
}

// Two groups can ask the same questions, and whoever reads the file has to know which is which.
func TestSameQuestionsInTwoGroups(t *testing.T) {
	each(t, func(w *world) {
		text := func(s string) xform.Text { return xform.Text{"": s} }
		schema := &xform.Schema{ID: "household", Version: "2", Fields: []xform.Field{{Path: "kid", Kind: xform.KindRepeat}}}
		for _, in := range []string{"", "kid/"} {
			for i, g := range []string{"a", "b"} {
				g = in + g
				choices := []xform.Choice{{Value: "rice", Label: text("Rice")}, {Value: []string{"jute", "fish"}[i], Label: text("Other")}}
				schema.Fields = append(schema.Fields, xform.Field{Path: g, Kind: xform.KindGroup, Label: text([]string{"Mother", ""}[i])},
					xform.Field{Path: g + "/age", Kind: xform.KindValue, Type: "int", Label: text("Age")},
					xform.Field{Path: g + "/crops", Kind: xform.KindValue, Type: "select", Label: text("Crops"), Choices: choices},
					xform.Field{Path: g + "/home", Kind: xform.KindValue, Type: "geopoint", Label: text("Home")},
					xform.Field{Path: g + "/only_" + g[len(in):], Kind: xform.KindValue, Type: "string", Label: text("Only " + g[len(in):])})
			}
		}
		w.schema, w.version = schema, datatest.Version(w.t, w.s, w.form, schema)
		w.send("a", `{"a":{"age":1},"b":{"age":2},"kid":[{"a":{"age":3},"b":{"age":4}}]}`)
		headers := func(o Options, ending string) string {
			_, b := w.export(o)
			_, files := unzip(w.t, b)
			main, _, _ := strings.Cut(files["household"+ending], "\n")
			kid, _, _ := strings.Cut(files["household-kid"+ending], "\n")
			return main + "\n" + kid
		}
		o := Options{Format: "csv", Split: true, Fields: []string{"a", "b", "kid"}}
		names := "a/age,a/crops,a/crops/rice,a/crops/jute,a/home_latitude,a/home_longitude,a/home_altitude,a/home_accuracy,only_a,b/age,b/crops,b/crops/rice,b/crops/fish,b/home_latitude,b/home_longitude,b/home_altitude,b/home_accuracy,only_b"
		want(w.t, "names", headers(o, ".csv"), "_record,"+names+"\n_record,_row,_parent,_position,"+names)
		o.Headers = "labels"
		words := "Mother/Age,Mother/Crops,Mother/Crops/Rice,Mother/Crops/Other,Mother/Home_latitude,Mother/Home_longitude,Mother/Home_altitude,Mother/Home_accuracy,Only a,b/Age,b/Crops,b/Crops/Rice,b/Crops/Other,b/Home_latitude,b/Home_longitude,b/Home_altitude,b/Home_accuracy,Only b"
		want(w.t, "words", headers(o, ".csv"), "_record,"+words+"\n_record,_row,_parent,_position,"+words)
		_, b := w.export(Options{Format: "stata", Split: true, Fields: []string{"a", "b"}})
		_, files := unzip(w.t, b)
		for _, part := range []string{"label variable a_age \"Mother / Age\"\n", "label variable b_age \"b / Age\"\n", "label variable a_crops_rice \"Mother / Crops: Rice\"\n", "label variable only_a \"Only a\"\n"} {
			if !strings.Contains(files["household.do"], part) {
				w.t.Errorf("Stata program has no %q:\n%s", part, files["household.do"])
			}
		}
	})
}

func TestStatistics(t *testing.T) {
	each(t, func(w *world) {
		w.fill()
		_, b := w.export(Options{Format: "spss", Fields: []string{"name", "visit", "member"}})
		names, files := unzip(w.t, b)
		want(w.t, "SPSS files", strings.Join(names, " "), "household.csv household-member.csv household-member-illness.csv household.sps household-member.sps household-member-illness.sps")
		for _, part := range []string{"    age F3.0\n", "    income F5.0\n", "FORMATS income (F5.2).\n", "    date SDATE10\n", "    water A3\n",
			"VARIABLE LABELS water\n      'Safe water?'.\nVALUE LABELS water\n  'yes'\n      'Yes'\n  'no'\n      'No'.\n"} {
			if !strings.Contains(files["household.sps"], part) {
				w.t.Errorf("SPSS program has no %q:\n%s", part, files["household.sps"])
			}
		}
		if !strings.Contains(files["household-member-illness.csv"], "cough cold") {
			w.t.Errorf("line breaks: %s", files["household-member-illness.csv"])
		}
		_, b = w.export(Options{Format: "stata", Fields: []string{"name", "visit", "member"}})
		names, files = unzip(w.t, b)
		want(w.t, "Stata files", strings.Join(names, " "), "household.csv household-member.csv household-member-illness.csv household.do household-member.do household-member-illness.do")
		for _, part := range []string{"destring age, replace\nlabel variable age \"Age\"\n", `replace water_n = 1 if water == "yes"` + "\n" + `label define water_n 1 "Yes", modify`, `generate long date_d = date(date, "YMD")`} {
			if !strings.Contains(files["household.do"], part) {
				w.t.Errorf("Stata program has no %q:\n%s", part, files["household.do"])
			}
		}
	})
	want(t, "Stata text", stataText("5\" `x' $y\n"), `"5' 'x' ＄y"`)
	want(t, "SPSS text", spssText("it's "+strings.Repeat("ক", 40)), "'it''s "+strings.Repeat("ক", 31)+"' +\n      '"+strings.Repeat("ক", 9)+"'")
}

func TestWhoMayExport(t *testing.T) {
	each(t, func(w *world) {
		w.fill()
		_, viewer := testkit.Person(w.t, w.s, "Viewer", "viewer", w.project)
		if _, err := w.prepare(viewer, Options{Format: "csv"}); !errors.Is(err, authz.ErrDenied) {
			w.t.Errorf("viewer: %v", err)
		}
		_, neighbour := testkit.Person(w.t, w.s, "Neighbour", "data-manager", testkit.Project(w.t, w.s, "Next door"))
		if _, err := w.prepare(neighbour, Options{Format: "csv"}); !errors.Is(err, authz.ErrDenied) {
			w.t.Errorf("neighbour: %v", err)
		}
		reading, err := authz.Decide(w.manager, authz.SubmissionRead, w.project)
		if err != nil {
			w.t.Fatal(err)
		}
		if _, err := w.svc.Prepare(ctx, reading, w.form.ID, Options{Format: "csv"}); !errors.Is(err, authz.ErrDenied) {
			w.t.Errorf("the right to read is not enough: %v", err)
		}
		_, analyst := datatest.Limited(w.t, w.s, "Limited", "analyst", w.project, authz.Rows{Kind: "match", Field: "district", Property: "area"}, map[string]string{"area": "=cmd()"})
		for _, format := range []string{"csv", "ndjson", "geojson", "media"} {
			j, err := w.prepare(analyst, Options{Format: format, Fields: []string{"name", "place", "photo"}, Records: data.RecordSelection{Deleted: "with", Quarantined: "with"}})
			if err != nil {
				w.t.Fatal(err)
			}
			var b bytes.Buffer
			if err := j.Write(ctx, &b); err != nil {
				w.t.Fatal(err)
			}
			if s := b.String(); !strings.Contains(s, w.ids["a"]) || strings.Contains(s, w.ids["b"]) || strings.Contains(s, "Karim") {
				w.t.Errorf("%s shows rows it must not: %s", format, s)
			}
		}
	})
}

func TestBadOptions(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	for want, o := range map[string]Options{
		"format: choice":        {Format: "exe"},
		"headers: choice":       {Format: "csv", Headers: "x"},
		"values: choice":        {Format: "csv", Values: "x"},
		"language: choice":      {Format: "csv", Language: "fr"},
		"time_zone: choice":     {Format: "csv", TimeZone: "../etc/passwd"},
		"fields: unknown_field": {Format: "csv", Fields: []string{"nowhere"}},
		"fields: too_many":      {Format: "csv", Fields: slices.Repeat([]string{"name"}, 100)},
		"fields: no_places":     {Format: "geojson", Fields: []string{"name"}},
	} {
		if _, err := w.prepare(w.manager, o); err == nil || err.Error() != "option "+want {
			t.Errorf("%v, want %s", err, want)
		}
	}
	var bad data.BadQuery
	if _, err := w.prepare(w.manager, Options{Format: "csv", Records: data.RecordSelection{Where: &data.RecordFilter{Field: "nowhere", Op: "eq", Value: "1"}}}); !errors.As(err, &bad) {
		t.Errorf("filter: %v", err)
	}
}

func TestLog(t *testing.T) {
	each(t, func(w *world) {
		j, err := w.prepare(w.manager, Options{Format: "csv", Records: data.RecordSelection{Search: "secret"}})
		if err != nil {
			w.t.Fatal(err)
		}
		if err := j.Log(ctx, "192.0.2.1"); err != nil {
			w.t.Fatal(err)
		}
		err = w.s.DB.Read(ctx, func(tx *store.Tx) error {
			var action, who, details string
			err := tx.Row(`SELECT action, actor_id, details FROM audit_log ORDER BY seq DESC LIMIT 1`, nil, &action, &who, &details)
			if action != "submission.exported" || who != w.manager.Account || strings.Contains(details, "secret") || !strings.Contains(details, "csv") {
				w.t.Errorf("logged: %s %s %s", action, who, details)
			}
			return err
		})
		if err != nil {
			w.t.Fatal(err)
		}
	})
}

// TestBrokenOff checks that an export whose reader goes away stops and leaves nothing behind.
func TestBrokenOff(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	w.fill()
	for format := range formats {
		j, err := w.prepare(w.manager, Options{Format: format})
		if err != nil {
			t.Fatal(err)
		}
		if err := j.Write(ctx, brokenPipe{}); !errors.Is(err, os.ErrClosed) {
			t.Errorf("%s: %v", format, err)
		}
	}
	if left, err := filepath.Glob(filepath.Join(s.Blobs.Incoming(), "*")); err != nil || len(left) > 0 {
		t.Errorf("temporary files left behind: %v %v", left, err)
	}
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, os.ErrClosed }
