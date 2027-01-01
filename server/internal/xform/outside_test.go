// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/xform"
)

func TestSubmissions(t *testing.T) {
	// The form has a question named submission, and a comment and an attribute that only look like the element.
	const form = `<?xml version="1.0"?><!-- <h:head><model><submission/></model></h:head> -->
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:orx="http://openrosa.org/xforms">
<h:head><h:title>submission</h:title><model>%s<instance><data id="f"><submission/><উৎস/><meta><instanceID/></meta></data></instance>
<bind nodeset="/data/submission" type="string" constraint=". != '&lt;submission/>'"/>%s</model></h:head>
<h:body><input ref="/data/submission"><label><![CDATA[<submission>]]></label></input></h:body></h:html>`
	without := fmt.Sprintf(form, "", "")
	for name, with := range map[string][2]string{
		"none":        {"", ""},
		"empty":       {`<submission action="https://old.example.org/submission" method="form-data-post" orx:auto-delete="true"/>`, ""},
		"with a key":  {"", `<submission base64RsaPublicKey="MIIB>/"></submission>`},
		"with more":   {"<submission\n ref='/data/উৎস' ><extra a='/'><submission/></extra> text</submission>", ""},
		"two of them": {`<submission/>`, `<submission action="a"/>`},
		"a prefix":    {`<x:submission xmlns:x="http://www.w3.org/2002/xforms" action="a"/>`, ""},
	} {
		whole := []byte(fmt.Sprintf(form, with[0], with[1]))
		if _, err := xform.Parse(whole); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var b strings.Builder
		at := int64(0)
		for _, s := range xform.Submissions(whole) {
			b.Write(whole[at:s.From])
			at = s.To
		}
		b.Write(whole[at:])
		if b.String() != without {
			t.Errorf("%s: left is\n%s", name, b.String())
		}
	}
	if got := xform.Submissions([]byte(`</submission`)); got != nil {
		t.Error(got)
	}
}
