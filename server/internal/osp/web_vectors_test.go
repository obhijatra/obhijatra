// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/osp"
)

// webVectors is what the web app sends to a server. Its own tests write the file.
type webVectors struct {
	Site struct {
		ID          string     `json:"id"`
		JWK         crypto.JWK `json:"jwk"`
		Fingerprint string     `json:"fingerprint"`
		Identity    string     `json:"identity"`
	} `json:"site"`
	Device struct {
		ID         string     `json:"id"`
		Account    string     `json:"account"`
		Code       string     `json:"code"`
		RequestJWK crypto.JWK `json:"request_jwk"`
		RecordJWK  crypto.JWK `json:"record_jwk"`
	} `json:"device"`
	// Enrolment is the plain body of the request "enrol".
	Enrolment json.RawMessage `json:"enrolment"`
	Requests  []struct {
		Name    string            `json:"name"`
		Method  string            `json:"method"`
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
		Body    string            `json:"body"`
		Bytes   string            `json:"body_base64url"`
	} `json:"requests"`
	Packages []struct {
		XML   string `json:"xml"`
		Files []struct {
			Name string `json:"name"`
			Type string `json:"type"`
			Text string `json:"text"`
			From string `json:"from"`
		} `json:"files"`
		Manifest string       `json:"manifest"`
		Payload  osp.Manifest `json:"payload"`
		Content  string       `json:"content"`
		Sealed   []string     `json:"sealed_files"`
	} `json:"packages"`
}

// TestWebVectors reads what the web app wrote with the server's own functions.
func TestWebVectors(t *testing.T) {
	var v webVectors
	readVectors(t, "web.json", &v)
	if v.Site.JWK.Thumbprint() != v.Site.Fingerprint {
		t.Error("the fingerprint is that of another key")
	}
	v.checkRequests(t)
	v.checkPackages(t)
}

func (v webVectors) checkRequests(t *testing.T) {
	t.Helper()
	seen := map[string]bool{}
	for _, r := range v.Requests {
		var c struct {
			S string `json:"s"`
			M string `json:"m"`
			U string `json:"u"`
			N string `json:"n"`
			J string `json:"j"`
			B string `json:"b"`
		}
		if err := crypto.Verify(r.Headers["obhijatra-request"], crypto.KindRequest, v.Device.RequestJWK, &c); err != nil {
			t.Errorf("%s: %v", r.Name, err)
			continue
		}
		body := []byte(r.Body)
		if r.Bytes != "" {
			body = unbase64(t, r.Bytes)
		}
		sum := ""
		if len(body) > 0 {
			sum = crypto.Hash64(body)
		}
		if c.S != v.Site.ID || c.M != r.Method || c.U != r.Path || c.N == "" || len(c.J) < 22 || seen[c.J] || c.B != sum {
			t.Errorf("%s: %+v", r.Name, c)
		}
		seen[c.J] = true
		if r.Name == "enrol" {
			v.checkEnrolment(t, body)
		}
	}
	if len(seen) < 6 {
		t.Errorf("only %d requests", len(seen))
	}
}

func (v webVectors) checkEnrolment(t *testing.T, body []byte) {
	t.Helper()
	var outer struct {
		Sealed string `json:"sealed"`
	}
	if err := json.Unmarshal(body, &outer); err != nil {
		t.Fatal(err)
	}
	var sent, want any
	if err := json.Unmarshal([]byte(opened(t, unbase64(t, outer.Sealed), v.Site.Identity)), &sent); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(v.Enrolment, &want); err != nil || !reflect.DeepEqual(sent, want) {
		t.Errorf("sealed is %v, not %v: %v", sent, want, err)
	}
	var in struct {
		Code       string     `json:"code"`
		RequestJWK crypto.JWK `json:"request_jwk"`
		Enrolment  string     `json:"enrolment"`
	}
	var e struct {
		V          int        `json:"v"`
		Site       string     `json:"site"`
		Code       string     `json:"code"`
		RequestKID string     `json:"request_kid"`
		RecordJWK  crypto.JWK `json:"record_jwk"`
	}
	if err := json.Unmarshal(v.Enrolment, &in); err != nil || in.Code != v.Device.Code || in.RequestJWK != v.Device.RequestJWK {
		t.Errorf("%+v %v", in, err)
	}
	if err := crypto.Verify(in.Enrolment, crypto.KindEnrol, v.Device.RecordJWK, &e); err != nil || e.V != 1 || e.Site != v.Site.ID || e.Code != in.Code ||
		e.RequestKID != in.RequestJWK.Thumbprint() || e.RecordJWK != v.Device.RecordJWK {
		t.Errorf("%+v %v", e, err)
	}
}

func (v webVectors) checkPackages(t *testing.T) {
	t.Helper()
	prev := ""
	for i, p := range v.Packages {
		var m osp.Manifest
		if err := crypto.Verify(p.Manifest, crypto.KindPackage, v.Device.RecordJWK, &m); err != nil {
			t.Errorf("package %d: %v", i, err)
			continue
		}
		if err := m.Check(); err != nil || !reflect.DeepEqual(m, p.Payload) || m.Site != v.Site.ID || m.Device != v.Device.ID ||
			m.Account != v.Device.Account || m.Seq != int64(i+1) || m.Prev != prev {
			t.Errorf("package %d: %+v %v", i, m, err)
		}
		prev = hashOf(t, p.Manifest)
		plain := map[string]string{}
		for j, text := range p.Sealed {
			b := unbase64(t, text)
			if j >= len(m.Files) || m.Files[j] != (osp.Ref{SHA: crypto.Hex(b), Size: int64(len(b))}) {
				t.Fatalf("package %d: file %d is not in the manifest", i, j)
			}
			plain[m.Files[j].SHA] = opened(t, b, v.Site.Identity)
		}
		content := unbase64(t, p.Content)
		if m.Content != (osp.Ref{SHA: crypto.Hex(content), Size: int64(len(content))}) {
			t.Errorf("package %d: its content is not the one in the manifest", i)
		}
		doc, err := osp.ParseContent([]byte(opened(t, content, v.Site.Identity)), m.Files)
		if err != nil || doc.Instance != p.XML || !strings.Contains(p.XML, m.Instance) || len(doc.Files) != len(p.Files) {
			t.Errorf("package %d: %+v %v", i, doc, err)
			continue
		}
		for j, f := range doc.Files {
			w := p.Files[j]
			if f.Name != w.Name || f.Type != w.Type || f.From != w.From || f.SHA != crypto.Hex([]byte(w.Text)) || f.Size != int64(len(w.Text)) ||
				f.From == "" && plain[f.Blob] != w.Text {
				t.Errorf("package %d: %+v, want %+v", i, f, w)
			}
		}
	}
	if len(v.Packages) == 0 {
		t.Error("no packages")
	}
}

func unbase64(t *testing.T, text string) []byte {
	t.Helper()
	b, err := b64.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
