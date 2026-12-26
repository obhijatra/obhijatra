// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// Names with letters that encoding/xml does not know: khanda ta (Unicode 4.1), a vowel sign at the
// start, a joiner, and a letter of Chakma, which takes four bytes. U+4E00 and U+4E01 are the first
// letters that respell would use, so they are here too, in names and in text.
const lateNames = `<?xml version="1.0"?>
<!-- উৎস <ৎ> 一 -->
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:উৎ="http://www.opendatakit.org/xforms/entities">
<h:head><h:title>উৎসব 一</h:title><model>
<instance><উৎসব id="festival" version="1"><উৎস/><িক/><র‍্যাব/><𑄇/><一/><ভবিষ্যৎ><ৎ/></ভবিষ্যৎ><meta><instanceID/><entity dataset="wells" create="1" id=""><label/></entity></meta></উৎসব></instance>
<instance id="list"><root><item><নামৎ>ৎ&#x4E00;一</নামৎ><label><![CDATA[<ৎ>]]></label></item></root></instance>
<bind nodeset="/উৎসব/উৎস" type="int" উৎ:saveto="depth"/><bind nodeset="/উৎসব/ভবিষ্যৎ/ৎ" type="date"/>
</model></h:head><h:body>
<input ref="/উৎসব/উৎস"><label>উৎস > ৎ 一</label></input><input ref="/উৎসব/িক"/><input ref="/উৎসব/র‍্যাব"/><input ref="/উৎসব/𑄇"/>
<select1 ref="/উৎসব/一"><itemset nodeset="instance('list')/root/item"><value ref="নামৎ"/><label ref="label"/></itemset></select1>
<repeat nodeset="/উৎসব/ভবিষ্যৎ"><input ref="/উৎসব/ভবিষ্যৎ/ৎ"/></repeat>
</h:body></h:html>`

func TestLettersNewerThanTheDecoder(t *testing.T) {
	s, err := Parse([]byte(lateNames))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range s.Fields {
		paths = append(paths, f.Path)
	}
	if want := []string{"উৎস", "িক", "র‍্যাব", "𑄇", "一", "ভবিষ্যৎ", "ভবিষ্যৎ/ৎ", "meta", "meta/instanceID", "meta/entity", "meta/entity/label"}; !slices.Equal(paths, want) {
		t.Errorf("%q", paths)
	}
	if f, _ := s.Field("উৎস"); f.Type != "int" || f.Label[""] != "উৎস > ৎ 一" || s.Title != "উৎসব 一" || s.Entities[0].SaveTo["depth"] != "উৎস" {
		t.Errorf("%+v %q %+v", f, s.Title, s.Entities)
	}
	if f, _ := s.Field("一"); len(f.Choices) != 1 || f.Choices[0].Value != "ৎ一一" || f.Choices[0].Label[""] != "<ৎ>" {
		t.Errorf("%+v", f.Choices)
	}
	r, err := s.Read([]byte(`<উৎসব id="festival" version="1"><উৎস>12</উৎস><িক>一</িক><র‍্যাব>&#x4E00;&#x4E01;ৎ</র‍্যাব><𑄇 ৎ="1">'ৎ"</𑄇><ভবিষ্যৎ><ৎ>2026-12-26</ৎ></ভবিষ্যৎ><丁/>
		<meta><instanceID>uuid:1</instanceID><entity dataset="wells" create="1" id="x"><label>উৎস</label></entity></meta></উৎসব>`))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(r.Data["উৎস"]) != "12" || r.Data["িক"] != "一" || r.Data["র‍্যাব"] != "一丁ৎ" || r.Data["𑄇"] != `'ৎ"` ||
		r.Data["ভবিষ্যৎ"].([]any)[0].(map[string]any)["ৎ"] != "2026-12-26" {
		t.Errorf("%q", r.Data)
	}
	if !slices.Equal(r.Unknown, []string{"丁"}) || r.Entities[0].Values["depth"] != "12" || r.Entities[0].Label != "উৎস" {
		t.Errorf("%q %+v", r.Unknown, r.Entities)
	}
}

// TestLateLettersOpenNoDoor tries what the reader refuses, in documents that need respell.
func TestLateLettersOpenNoDoor(t *testing.T) {
	deep := strings.Repeat("<ৎ>", maxDepth+1) + strings.Repeat("</ৎ>", maxDepth+1)
	var many strings.Builder
	for r := rune(0x20000); r < 0x20000+21_000; r++ {
		many.WriteString("<" + string(r) + "/>")
	}
	for name, c := range map[string]struct{ doc, code string }{
		"document type":        {`<!DOCTYPE ৎ><ৎ id="a"/>`, "doctype"},
		"entity":               {`<!DOCTYPE ৎ [<!ENTITY ৎ "x">]><ৎ id="a">&ৎ;</ৎ>`, "doctype"},
		"unknown entity":       {`<ৎ id="a">&ৎ;</ৎ>`, "not_xml"},
		"depth":                {deep, "too_deep"},
		"wrong closing tag":    {`<ৎ id="a"></一>`, "not_xml"},
		"wrong closing tag 2":  {`<ৎ id="a"><b></ৎ></b>`, "not_xml"},
		"attribute twice":      {`<ৎ ৎ="1" ৎ="2" id="a"/>`, "not_xml"},
		"unknown prefix":       {`<ৎ:a id="a"/>`, "not_xml"},
		"no quotes":            {`<ৎ id=ৎ/>`, "not_xml"},
		"an accent begins":     {"<\u0301a/>", "not_xml"},
		"not a letter":         {"<a×/>", "not_xml"},
		"a space from outside": {"<ৎ\u00a0id='a'/>", "not_xml"},
		"half a tag":           {`<ৎ id="a"`, "not_xml"},
		"half a value":         {`<ৎ id="aৎ`, "not_xml"},
		"half a comment":       {`<ৎ id="a"><!-- ৎ`, "not_xml"},
		"too many letters":     {"<a>" + many.String() + "</a>", "not_xml"},
		"too many elements":    {"<ৎ>" + strings.Repeat("<a/>", maxRecordElements) + "</ৎ>", "too_many_elements"},
	} {
		_, _, err := Identify([]byte(c.doc))
		var r *Refusal
		if !errors.As(err, &r) || r.Code != c.code {
			t.Errorf("%s: %v, want %s", name, err, c.code)
		}
	}
}

// FuzzNames checks the two promises of respell: it leaves alone what encoding/xml can read, and what
// it changes can be put back exactly.
func FuzzNames(f *testing.F) {
	for _, s := range []string{lateNames, visit, "<ৎ><一 ৎ='<'/></ৎ>", "<a><!--ৎ--><?b ৎ?><![CDATA[<ৎ>]]>ৎ</a>", "<ৎ a='>ৎ' b=\">'\" />"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if !utf8.Valid(b) {
			return
		}
		out, back, ok := respell(b)
		d, readable := xml.NewDecoder(bytes.NewReader(b)), true
		for readable {
			_, err := d.RawToken()
			if errors.Is(err, io.EOF) {
				break
			}
			readable = err == nil
		}
		if readable && !bytes.Contains(b, []byte("<!")) && (!ok || back != nil) {
			t.Fatalf("changed what the decoder can read: %q", b)
		}
		if !ok {
			return
		}
		var was []byte
		from := 0
		eachNameLetter(out, func(at int, r rune, _ bool) {
			if x, changed := back[r]; changed {
				was = utf8.AppendRune(append(was, out[from:at]...), x)
				from = at + utf8.RuneLen(r)
			}
		})
		if was = append(was, out[from:]...); !bytes.Equal(was, b) {
			t.Fatalf("%q came back as %q", b, was)
		}
	})
}
