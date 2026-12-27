// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const visit = `<?xml version='1.0' ?><data xmlns:jr="http://openrosa.org/javarosa" id="household" version="2026122601">
<start>2026-12-26T10:15:30.000+06:00</start><end>2026-12-26T10:20:00.000+06:00</end><today>2026-12-26</today>
<deviceid>collect:abc</deviceid><phonenumber/><username>karim</username><email/>
<here>23.810300 90.412500 0.0 4.900000095367432</here>
<name> রিনা দাস </name><age>0041</age><weight>41.50</weight><n1/><dob>1985-02-28</dob><tm>10:16:00.000+06:00</tm><dt>2026-12-26T10:16:00.000+06:00</dt>
<gp>.5 -90.4125</gp><gt>23.1 90.1 0 0;23.2 90.2 0 0;</gt><gs>23.1 90.1 0 0; 23.2 90.2 0 0; 23.3 90.3 0 0; 23.1 90.1 0 0</gs>
<bc>8901234567890</bc><photo>1735193.jpg</photo><sound/><clip/><doc>plan &amp; map.pdf</doc><bg>bg.m4a</bg>
<score>7</score><level>0.30</level><ok>OK</ok><calc>82</calc><hid>x</hid><married>yes</married><crops>rice  jute</crops><village>v2</village><ranked>jute rice</ranked>
<town>t-9</town><places>p1</places><code2/><lastname/><when/>
<home><road/></home>
<member jr:template=""><mname/><head/><visit_count/><visit><on/></visit></member>
<member><mname>Karim</mname><head>Karim</head><visit_count>2</visit_count><visit><on>2026-12-01</on></visit><visit><on/></visit></member>
<member><mname/><head/><visit_count>2</visit_count></member>
<meta><audit>audit.csv</audit><instanceID>uuid:3f0f5a4c-0f0a-4b52-9d0b-0a5c6b1d2e3f</instanceID><instanceName>রিনা দাস 41</instanceName><deprecatedID>uuid:0f0f5a4c-0f0a-4b52-9d0b-0a5c6b1d2e3f</deprecatedID></meta>
</data>`

func TestReadRecord(t *testing.T) {
	s := load(t, "household.xml")
	r, err := s.Read([]byte(visit))
	if err != nil {
		t.Fatal(err)
	}
	if r.FormID != "household" || r.Version != "2026122601" || r.Instance != "uuid:3f0f5a4c-0f0a-4b52-9d0b-0a5c6b1d2e3f" || r.Replaces != "uuid:0f0f5a4c-0f0a-4b52-9d0b-0a5c6b1d2e3f" || r.Name != "রিনা দাস 41" {
		t.Errorf("%+v", r)
	}
	if len(r.Unknown) != 0 || len(r.Flags) != 0 || len(r.Entities) != 0 {
		t.Errorf("%q %+v %+v", r.Unknown, r.Flags, r.Entities)
	}
	if want := []string{"1735193.jpg", "plan & map.pdf", "bg.m4a", "audit.csv"}; !slices.Equal(r.Files, want) {
		t.Errorf("files %q", r.Files)
	}
	var want any
	if err := json.Unmarshal([]byte(`{
		"start":"2026-12-26T10:15:30.000+06:00","end":"2026-12-26T10:20:00.000+06:00","today":"2026-12-26","deviceid":"collect:abc","username":"karim",
		"here":{"lat":23.810300,"lon":90.412500,"alt":0.0,"acc":4.900000095367432},
		"name":" রিনা দাস ","age":41,"weight":"41.50","dob":"1985-02-28","tm":"10:16:00.000+06:00","dt":"2026-12-26T10:16:00.000+06:00",
		"gp":{"lat":0.5,"lon":-90.4125},"gt":[{"lat":23.1,"lon":90.1,"alt":0,"acc":0},{"lat":23.2,"lon":90.2,"alt":0,"acc":0}],
		"gs":[{"lat":23.1,"lon":90.1,"alt":0,"acc":0},{"lat":23.2,"lon":90.2,"alt":0,"acc":0},{"lat":23.3,"lon":90.3,"alt":0,"acc":0},{"lat":23.1,"lon":90.1,"alt":0,"acc":0}],
		"bc":"8901234567890","photo":"1735193.jpg","doc":"plan & map.pdf","bg":"bg.m4a","score":7,"level":"0.30","ok":"OK","calc":"82","hid":"x",
		"married":"yes","crops":["rice","jute"],"village":"v2","ranked":["jute","rice"],"town":"t-9","places":["p1"],
		"member":[{"mname":"Karim","head":"Karim","visit_count":"2","visit":[{"on":"2026-12-01"},{}]},{"visit_count":"2"}],
		"meta":{"audit":"audit.csv","instanceID":"uuid:3f0f5a4c-0f0a-4b52-9d0b-0a5c6b1d2e3f","instanceName":"রিনা দাস 41"}}`), &want); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(r.Data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"lat":23.810300`) {
		t.Error("digits of a position were lost")
	}
	var got any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %s", b)
	}
}

// small is a form with one field of each type, for odd answers.
func small(t *testing.T) *Schema {
	t.Helper()
	s, err := Parse([]byte(form(`<bind nodeset="/f/i" type="int"/><bind nodeset="/f/d" type="decimal"/><bind nodeset="/f/day" type="date"/><bind nodeset="/f/t" type="time"/>
		<bind nodeset="/f/dt" type="dateTime"/><bind nodeset="/f/p" type="geopoint"/><bind nodeset="/f/line" type="geotrace"/><bind nodeset="/f/area" type="geoshape"/><bind nodeset="/f/yes" type="boolean"/><bind nodeset="/f/bar" type="barcode"/>`,
		`<f id="f" version="1"><i/><d/><day/><t/><dt/><p/><line/><area/><yes/><s/><bar/><one/><many/><g><s/></g><r><s/></r><meta><instanceID/></meta></f>`,
		`<select1 ref="/f/one"><item><value>a</value></item><item><value>b</value></item></select1><select ref="/f/many"><item><value>a</value></item><item><value>b</value></item></select><repeat nodeset="/f/r"/>`)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func record(inside string) []byte {
	return []byte(`<f id="f" version="1">` + inside + `<meta><instanceID>uuid:1</instanceID></meta></f>`)
}

func TestAnswersThatDoNotFit(t *testing.T) {
	s := small(t)
	for _, c := range []struct{ field, text, want string }{
		{"i", "7", "7"}, {"i", " -12 ", "-12"}, {"i", "+007", "7"}, {"i", "-0", "0"}, {"i", "9007199254740991", "9007199254740991"},
		{"i", "9007199254740992", "type"}, {"i", "1.0", "type"}, {"i", "৪১", "type"}, {"i", "many", "type"}, {"i", "1e3", "type"},
		{"d", "3.140", `"3.140"`}, {"d", "1.0E-4", `"1.0E-4"`}, {"d", "1.0E7", `"1.0E7"`}, {"d", "+5", `"+5"`}, {"d", "-.5", `"-.5"`}, {"d", "5.", `"5."`}, {"d", "NaN", "type"}, {"d", "3,5", "type"}, {"d", ".", "type"},
		{"d", "1.0E308", "type"}, {"d", "5.0E-324", "type"}, {"d", strings.Repeat("1", 100), `"` + strings.Repeat("1", 100) + `"`}, {"d", strings.Repeat("1", 101), "type"}, {"d", "1." + strings.Repeat("0", 17_000), "type"},
		{"s", "ক\u09af\u09bc", "\"ক\u09df\""}, {"s", "ক\u09df", "\"ক\u09df\""}, {"s", " e\u0301 ", "\" é \""}, {"bar", "ক\u09af\u09bc", "\"ক\u09af\u09bc\""},
		{"day", "2026-02-28", `"2026-02-28"`}, {"day", "2026-02-30", "type"}, {"day", "26/12/2026", "type"}, {"day", "2026-02-28+06:00", `"2026-02-28+06:00"`},
		{"t", "23:59", `"23:59"`}, {"t", "10:00:00.000+06", `"10:00:00.000+06"`}, {"t", "24:10:00", "type"},
		{"dt", "2026-12-26T10:16:00Z", `"2026-12-26T10:16:00Z"`}, {"dt", "2026-12-26", "type"}, {"dt", "2026-13-26T10:16:00Z", "type"},
		{"p", "91 10", "type"}, {"p", "10 181", "type"}, {"p", "10", "type"}, {"p", "1 2 3 4 5", "type"}, {"p", "a b", "type"}, {"p", "1 2 1e999", "type"}, {"p", "1 2 1e300", "type"},
		{"p", "-1.0E-4 5. 007 0", `{"acc":0,"alt":7,"lat":-1.0E-4,"lon":5}`},
		{"line", "1 2", "type"}, {"line", "1 2;;3 4", "type"}, {"area", "1 2;3 4", "type"},
		{"yes", "true", `"true"`}, {"yes", "maybe", "type"},
		{"one", "b", `"b"`}, {"one", "c", "choice"}, {"many", "b a", `["b","a"]`}, {"many", "a z", "choice"},
	} {
		r, err := s.Read(record("<" + c.field + ">" + c.text + "</" + c.field + ">"))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(r.Data[c.field])
		if c.want == "type" || c.want == "choice" {
			if len(r.Flags) != 1 || r.Flags[0] != (Flag{c.field, c.want}) {
				t.Errorf("%s %.60q: flags %v", c.field, c.text, r.Flags)
			}
			if c.want == "type" && r.Data[c.field] != c.text {
				t.Errorf("%s %.60q was not kept: %.60s", c.field, c.text, b)
			}
			continue
		}
		if string(b) != c.want || len(r.Flags) != 0 {
			t.Errorf("%s %.60q: %.60s %v, want %s", c.field, c.text, b, r.Flags, c.want)
		}
	}
}

func TestReadKeepsWhatTheFormDoesNotHave(t *testing.T) {
	s := small(t)
	r, err := s.Read(record(`<extra><deep>1</deep></extra><g><s>x</s><new/><new/></g><g><s>again</s></g><i>1<b/></i><r><odd/></r><r>text<odd/><s/></r>`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"extra", "g/new", "g", "i/b", "r/odd"}; !slices.Equal(r.Unknown, want) {
		t.Errorf("%q", r.Unknown)
	}
	b, _ := json.Marshal(r.Data)
	if string(b) != `{"g":{"s":"x"},"i":1,"meta":{"instanceID":"uuid:1"},"r":[{},{}]}` {
		t.Errorf("%s", b)
	}
	if !slices.Contains(r.Flags, Flag{"r", "type"}) || !slices.Contains(r.Flags, Flag{"extra", "unknown"}) || len(r.Flags) != 6 {
		t.Errorf("%+v", r.Flags)
	}
}

func TestReadWithoutListedMeta(t *testing.T) {
	s, err := Parse([]byte(form("", `<f id="f" version="1"><a/></f>`, "")))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Read([]byte(`<f id="f" version="1"><a>x</a><orx:meta xmlns:orx="http://openrosa.org/xforms"><orx:instanceID>uuid:9</orx:instanceID><orx:instanceName>N</orx:instanceName><orx:userID>u</orx:userID></orx:meta></f>`))
	if err != nil || r.Instance != "uuid:9" || r.Name != "N" || !slices.Equal(r.Unknown, []string{"meta/userID"}) {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestReadRefuses(t *testing.T) {
	s := small(t)
	for code, x := range map[string]string{
		"wrong_form":     `<f id="other" version="1"><meta><instanceID>uuid:1</instanceID></meta></f>`,
		"wrong_version":  `<f id="f" version="2"><meta><instanceID>uuid:1</instanceID></meta></f>`,
		"no_instance_id": `<f id="f" version="1"><i>1</i><meta><instanceID/></meta></f>`,
		"encrypted":      `<f id="f" version="1" encrypted="yes"><meta><instanceID>uuid:1</instanceID></meta></f>`,
		"doctype":        `<!DOCTYPE f><f id="f" version="1"/>`,
		"not_xml":        `<f id="f" version="1"><i>secret answer</i`,
		"too_deep":       `<f id="f" version="1">` + strings.Repeat("<x>", 101) + strings.Repeat("</x>", 101) + `</f>`,
		"too_large":      strings.Repeat(" ", MaxBytes+1),
		"too_many_elements": `<f id="f" version="1">` + strings.Repeat("<r/>", maxRecordElements) +
			`<meta><instanceID>uuid:1</instanceID></meta></f>`,
	} {
		_, err := s.Read([]byte(x))
		var r *Refusal
		if !errors.Is(err, ErrRecord) || !errors.As(err, &r) || r.Code != code {
			t.Errorf("got %v, want %s", err, code)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("an answer is in the message: %v", err)
		}
	}
}

func TestIdentify(t *testing.T) {
	form, version, err := Identify([]byte(visit))
	if err != nil || form != "household" || version != "2026122601" {
		t.Fatal(form, version, err)
	}
	if _, _, err := Identify([]byte(`<f><a/></f>`)); !errors.Is(err, ErrRecord) {
		t.Fatal(err)
	}
}

func TestReadEntities(t *testing.T) {
	s := load(t, "lists.xml")
	r, err := s.Read([]byte(`<data id="lists" version="3"><household>h-1</household><head>Rina</head>
<well><spot>23.1 90.1 0 0</spot><meta><entity dataset="wells" id="w-1" create="1"><label>Well of Rina</label></entity></meta></well>
<member><full_name>Karim</full_name><hello/><body><age>30</age><skills>sew fish</skills></body><meta><entity dataset="people" id="p-1" create="true"><label>Karim</label></entity></meta></member>
<member><full_name>Baby</full_name><body><age>0</age><skills/></body><meta><entity dataset="people" id="p-2" create="false"><label>Baby</label></entity></meta></member>
<member><full_name>Mina</full_name><body><skills/></body><meta><entity dataset="elsewhere" id="p-3" create="1"><label/></entity></meta></member>
<meta><entity dataset="households" id="h-1" create="false" update="1" baseVersion="4" trunkVersion="3" branchId="b"><label>Rina</label></entity><instanceID>uuid:5</instanceID></meta></data>`))
	if err != nil {
		t.Fatal(err)
	}
	want := []EntityChange{
		{List: "households", ID: "h-1", Update: true, Base: 4, Trunk: 3, Branch: "b", Label: "Rina", Values: map[string]string{"head_name": "Rina"}},
		{List: "wells", ID: "w-1", Create: true, Label: "Well of Rina", Values: map[string]string{"geometry": "23.1 90.1 0 0"}},
		{List: "people", ID: "p-1", Create: true, Label: "Karim", Values: map[string]string{"full_name": "Karim", "age": "30", "skills": "sew fish"}},
		{List: "people", ID: "p-3", Create: true, Values: map[string]string{"full_name": "Mina", "skills": ""}},
	}
	if !reflect.DeepEqual(r.Entities, want) {
		t.Errorf("%+v", r.Entities)
	}
	if len(r.Unknown) != 0 || len(r.Flags) != 0 {
		t.Errorf("%q %v", r.Unknown, r.Flags)
	}
}

// What a record may do to a list is for its form to say: whether the attribute is there at all. The record says
// whether it happens, since a form can make that depend on answers.
func TestReadEntityThatTheFormDoesNotDeclare(t *testing.T) {
	const both = `create="" update=""`
	for name, c := range map[string]struct {
		form, record string
		want         *EntityChange
	}{
		"only makes rows":            {`create="1"`, `create="1" update="1"`, &EntityChange{Create: true, Undeclared: true}},
		"only makes rows, asked no":  {`create="1"`, `create="0" update="1"`, &EntityChange{Undeclared: true}},
		"only changes rows":          {`update="1"`, `create="true" update="1"`, &EntityChange{Update: true, Undeclared: true}},
		"declares neither":           {``, `create="1"`, &EntityChange{Undeclared: true}},
		"makes rows on a condition":  {both, `create="1" update=""`, &EntityChange{Create: true}},
		"changes them on it":         {both, `create="0" update="1"`, &EntityChange{Update: true}},
		"does neither this time":     {both, `create="" update="false"`, nil},
		"repeats what is not wanted": {`create="1"`, `create="1" update="0"`, &EntityChange{Create: true}},
	} {
		s, err := Parse([]byte(form(`<bind nodeset="/f/a" type="string" entities:saveto="x"/>`, `<f id="f"><a/><meta><instanceID/><entity dataset="wells" id="" `+c.form+`><label/></entity></meta></f>`, `<input ref="/f/a"><label>A</label></input>`)))
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Read([]byte(`<f id="f"><a>1</a><meta><instanceID>uuid:1</instanceID><entity dataset="wells" id="w" ` + c.record + `><label>L</label></entity></meta></f>`))
		if err != nil {
			t.Fatal(err)
		}
		want := []EntityChange{}
		if c.want != nil {
			c.want.List, c.want.ID, c.want.Label, c.want.Values = "wells", "w", "L", map[string]string{"x": "1"}
			want = append(want, *c.want)
		}
		if !reflect.DeepEqual(append([]EntityChange{}, r.Entities...), want) {
			t.Errorf("%s: %+v, want %+v", name, r.Entities, want)
		}
	}
}
