// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"slices"
	"strings"
	"testing"
)

func parse(t *testing.T, model, instance, body string) *Schema {
	t.Helper()
	s, err := Parse([]byte(form(model, `<f id="f" version="1">`+instance+`<meta><instanceID/></meta></f>`, body)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCompare(t *testing.T) {
	item := func(values ...string) string {
		return "<item><value>" + strings.Join(values, "</value></item><item><value>") + "</value></item>"
	}
	old := parse(t, `<bind nodeset="/f/n" type="int"/><bind nodeset="/f/m" type="int"/><bind nodeset="/f/k" type="decimal"/><bind nodeset="/f/day" type="date"/><bind nodeset="/f/g/deep" type="int"/>`,
		`<a/><gone/><n/><m/><k/><day/><g><deep/><stay/></g><h><x/><y/></h><r><z/></r><c/>`,
		`<input ref="/f/a"><label>Old words</label></input><repeat nodeset="/f/r"/><select1 ref="/f/c">`+item("a", "b", "c")+`</select1>`)
	new := parse(t, `<bind nodeset="/f/n" type="decimal"/><bind nodeset="/f/m" type="string"/><bind nodeset="/f/k" type="int"/><bind nodeset="/f/day" type="dateTime"/><bind nodeset="/f/deep" type="string"/>`,
		`<a/><n/><m/><k/><day/><deep/><g><stay/><h><x/><y/></h></g><r><z/></r><c/><fresh/>`,
		`<input ref="/f/a"><label>New words</label></input><select1 ref="/f/c">`+item("a", "c", "d")+`</select1>`)
	want := []Change{
		{"a", Safe, "label", "Old words", "New words"},
		{"n", Warn, "type_wider", "int", "decimal"},
		{"m", Warn, "type_wider", "int", "string"},
		{"k", Danger, "type", "decimal", "int"},
		{"day", Danger, "type", "date", "dateTime"},
		{"deep", Warn, "moved", "g/deep", "deep"},
		{"deep", Warn, "type_wider", "int", "string"},
		{"g/h", Warn, "moved", "h", "g/h"},
		{"r", Danger, "shape", KindRepeat, KindGroup},
		{"c", Warn, "choice_removed", "b", ""},
		{"c", Safe, "choice_added", "", "d"},
		{"fresh", Safe, "added", "", ""},
		{"gone", Safe, "removed", "", ""},
	}
	if got := Compare(old, new); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := Compare(old, old); len(got) != 0 || got == nil {
		t.Errorf("a form differs from itself: %+v", got)
	}
}

// TestCompareTranslations: adding a language must not mark every question as changed.
func TestCompareTranslations(t *testing.T) {
	text := func(lang, words string) string {
		return `<translation lang="` + lang + `"><text id="a"><value>` + words + `</value></text></translation>`
	}
	body := `<input ref="/f/a"><label ref="jr:itext('a')"/></input>`
	one := parse(t, "", "<a/>", `<input ref="/f/a"><label>Age</label></input>`)
	two := parse(t, "<itext>"+text("en", "Age")+text("bn", "বয়স")+"</itext>", "<a/>", body)
	three := parse(t, "<itext>"+text("bn", "বয়স কত")+text("en", "Age")+"</itext>", "<a/>", body)
	if got := Compare(one, two); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := Compare(two, three); len(got) != 1 || got[0] != (Change{"a", Safe, "label", "বয়স", "বয়স কত"}) {
		t.Errorf("%+v", got)
	}
}
