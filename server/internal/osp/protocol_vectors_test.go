// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
)

// ospVectors is one conversation between a server and a device, message by message, with others that
// must be refused in their place. contracts/crypto-v1.md, section 6 describes the parts.
type ospVectors struct {
	About string  `json:"about"`
	Keys  ospKeys `json:"keys"`
	// Site is the ID of the site; Descriptor its signed description of itself.
	Site       string `json:"site"`
	Descriptor string `json:"descriptor"`
	Device     string `json:"device"`
	Account    string `json:"account"`

	Hashes     []hashVector    `json:"hashes"`
	Requests   []requestVector `json:"requests"`
	Enrolment  enrolVector     `json:"enrolment"`
	Page       pageVector      `json:"page"`
	BadPages   []pageVector    `json:"bad_pages"`
	Packages   []packVector    `json:"packages"`
	Receipts   []namedMessage  `json:"receipts"`
	BadReceipt []namedMessage  `json:"bad_receipts"`
}

type ospKeys struct {
	Site    testKey `json:"site"`
	Request testKey `json:"request"`
	Record  testKey `json:"record"`
	// Other belongs to neither of the two.
	Other testKey `json:"other"`
	// SealIdentity opens what is sealed to SealRecipient.
	SealIdentity  string `json:"seal_identity"`
	SealRecipient string `json:"seal_recipient"`
}

// testKey is a private key as a JWK, with its thumbprint.
type testKey struct {
	crypto.JWK
	D   string `json:"d"`
	KID string `json:"kid"`
}

type hashVector struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	SHA     string `json:"sha256"`
}

// requestVector is a signed request: what the message has to say about it.
type requestVector struct {
	Name    string `json:"name"`
	Method  string `json:"method"`
	URL     string `json:"url"`
	Body    string `json:"body,omitempty"`
	Nonce   string `json:"nonce"`
	J       string `json:"j"`
	Time    int64  `json:"time"`
	Message string `json:"message"`
}

type enrolVector struct {
	Link string `json:"link"`
	Code string `json:"code"`
	// Plain is what the body holds sealed; Request is that body and its signature.
	Plain   string        `json:"plain"`
	Request requestVector `json:"request"`
	// Answer is the message in "enrolled". The bad ones must not connect the device.
	Answer     string         `json:"answer"`
	BadAnswers []namedMessage `json:"bad_answers"`
}

type pageVector struct {
	Name string `json:"name,omitempty"`
	// J is the number of the request that the page came as an answer to.
	J      string `json:"j"`
	Body   string `json:"body"`
	Header string `json:"header"`
}

// packVector is a package with everything in it. Prev and Seq in the manifests make a chain.
type packVector struct {
	Name     string       `json:"name"`
	Manifest string       `json:"manifest"`
	SHA      string       `json:"sha256"`
	Payload  osp.Manifest `json:"payload"`
	Content  string       `json:"content"`
	// Sealed holds the sealed content and files, base64url, by hash. Plain holds the files opened.
	Sealed map[string]string `json:"sealed"`
	Plain  map[string]string `json:"plain"`
}

type namedMessage struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

var b64 = base64.RawURLEncoding

func newTestKey(t *testing.T) testKey {
	t.Helper()
	s, err := crypto.NewSigner()
	if err != nil {
		t.Fatal(err)
	}
	return testKey{s.JWK(), b64.EncodeToString(s.Secret()), s.KID()}
}

func (k testKey) signer(t *testing.T) *crypto.Signer {
	t.Helper()
	d, err := b64.DecodeString(k.D)
	if err != nil {
		t.Fatal(err)
	}
	s, err := crypto.ParseSigner(d)
	if err != nil {
		t.Fatal(err)
	}
	if s.JWK() != k.JWK || s.KID() != k.KID {
		t.Fatal("the parts of a key do not fit")
	}
	return s
}

// ospTestKeys keeps the keys that are in the file already, so that writing it again changes less.
func ospTestKeys(t *testing.T) ospKeys {
	t.Helper()
	var old ospVectors
	b, err := os.ReadFile(filepath.FromSlash("../../../contracts/vectors/osp.json"))
	if err == nil && json.Unmarshal(b, &old) == nil && old.Keys.SealIdentity != "" {
		return old.Keys
	}
	seal, err := crypto.NewSealer()
	if err != nil {
		t.Fatal(err)
	}
	return ospKeys{newTestKey(t), newTestKey(t), newTestKey(t), newTestKey(t), seal.Secret(), seal.Recipient()}
}

// otherSignature returns the second valid signature of a message: s becomes the order of the curve
// minus s.
func otherSignature(t *testing.T, message string) string {
	t.Helper()
	at := strings.LastIndex(message, ".") + 1
	sig, err := b64.DecodeString(message[at:])
	if err != nil {
		t.Fatal(err)
	}
	s := new(big.Int).SetBytes(sig[32:])
	s.Sub(elliptic.P256().Params().N, s).FillBytes(sig[32:])
	return message[:at] + b64.EncodeToString(sig)
}

func makeOSPVectors(t *testing.T) ospVectors {
	t.Helper()
	keys := ospTestKeys(t)
	server, request, record, other := keys.Site.signer(t), keys.Request.signer(t), keys.Record.signer(t), keys.Other.signer(t)
	const (
		site      = "0197a000-0000-7000-8000-000000000001"
		otherSite = "0197a000-0000-7000-8000-000000000002"
		device    = "0197a000-0000-7000-8000-000000000011"
		account   = "0197a000-0000-7000-8000-000000000021"
		project   = "0197a000-0000-7000-8000-000000000031"
		form      = "0197a000-0000-7000-8000-000000000041"
		version   = "0197a000-0000-7000-8000-000000000042"
		list      = "0197a000-0000-7000-8000-000000000051"
		item      = "0197a000-0000-7000-8000-000000000061"
		row       = "5f0c6a2e-0002-4000-8000-000000000062"
		record1   = "uuid:0197a000-0000-7000-8000-000000000071"
		record2   = "uuid:0197a000-0000-7000-8000-000000000072"
		record3   = "uuid:0197a000-0000-7000-8000-000000000073"
		at        = int64(1798262400000)
		code      = "7KQ2MX4T9B"
		nonce     = "bm9uY2UgZm9yIHRlc3Rz"
	)
	j := func(n int) string { return "dGVzdCBudW1iZXIgMDA" + string(rune('A'+n)) + "AA" }
	type object = map[string]any
	sign := func(s *crypto.Signer, kind string, payload any) string {
		t.Helper()
		m, err := s.Sign(kind, payload)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	hash := func(message string) string { return hashOf(t, message) }
	// with is payload with some of its fields replaced.
	with := func(payload object, change object) object {
		out := object{}
		for k, v := range payload {
			out[k] = v
		}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	ask := func(name, method, url, body string, n int) requestVector {
		claims := object{"s": site, "m": method, "u": url, "n": nonce, "j": j(n), "t": at}
		if body != "" {
			claims["b"] = crypto.Hash64([]byte(body))
		}
		return requestVector{Name: name, Method: method, URL: url, Body: body, Nonce: nonce, J: j(n), Time: at, Message: sign(request, crypto.KindRequest, claims)}
	}

	v := ospVectors{
		About: "One conversation between a server and a device, with test keys that are used nowhere else. contracts/osp-v1.md and contracts/crypto-v1.md, section 6.",
		Keys:  keys, Site: site, Device: device, Account: account,
		Descriptor: sign(server, crypto.KindSite, object{"v": 1, "id": site, "name": "\u09aa\u09b0\u09c0\u0995\u09cd\u09b7\u09be Test Organisation", "url": "https://survey.example.org",
			"jwk": server.JWK(), "seal": []string{keys.SealRecipient}, "iat": at}),
		Requests: []requestVector{
			ask("without a body", "GET", "/osp/v1/pull?cursor=eyJzIjo0MX0&limit=200", "", 0),
			ask("with a body", "POST", "/osp/v1/checkin", "{\"app\":\"0.1.0\",\"os\":\"\u09aa\u09b0\u09c0\u0995\u09cd\u09b7\u09be\",\"unsent\":0}", 1),
		},
	}

	enrolment := sign(record, crypto.KindEnrol, object{"v": 1, "site": site, "code": code, "request_kid": request.KID(), "record_jwk": record.JWK()})
	plain := jsonText(t, object{"code": code, "request_jwk": request.JWK(), "enrolment": enrolment,
		"device": object{"platform": "web", "os": "Test OS 1", "app": "0.1.0", "model": "Test phone"}})
	body, err := osptest.Seal([]byte(plain), []string{keys.SealRecipient})
	if err != nil {
		t.Fatal(err)
	}
	answer := object{"v": 1, "site": site, "j": j(2), "device": device, "account": object{"id": account, "name": "Test Collector"},
		"request_kid": request.KID(), "record_kid": record.KID(), "iat": at}
	bad := func(name string, change object) namedMessage {
		return namedMessage{name, sign(server, crypto.KindEnrolled, with(answer, change))}
	}
	v.Enrolment = enrolVector{
		Link: "https://survey.example.org/collect/#e=" + code + "." + server.KID(), Code: code, Plain: plain,
		Request: ask("enrolment", "POST", "/osp/v1/enrol", string(body), 2), Answer: sign(server, crypto.KindEnrolled, answer),
		BadAnswers: []namedMessage{
			bad("another request key", object{"request_kid": other.KID()}),
			bad("another record key", object{"record_kid": other.KID()}),
			bad("the two keys changed places", object{"request_kid": record.KID(), "record_kid": request.KID()}),
			bad("answer to another request", object{"j": j(1)}),
			bad("from another site", object{"site": otherSite}),
			bad("no device", object{"device": ""}),
			bad("later version", object{"v": 2}),
			{"signed by another key", sign(other, crypto.KindEnrolled, answer)},
			{"another kind of message", sign(server, crypto.KindReceipt, answer)},
		},
	}

	page := jsonText(t, object{"v": 1, "site": site, "device": device, "reset": true, "more": false, "cursor": "eyJzIjo0Mn0", "time": at, "items": []object{
		{"kind": "command", "id": "0197a000-0000-7000-8000-000000000091", "op": "put", "data": object{"type": "resend", "since": 0}},
		{"kind": "project", "id": project, "op": "put", "data": object{"name": "\u09aa\u09be\u09a8\u09bf", "description": "", "colour": "", "capabilities": []string{"submission.create"}}},
		{"kind": "list", "id": list, "op": "put", "data": object{"project": project, "name": "villages", "title": "Villages", "properties": []string{"district"}}},
		{"kind": "entity", "id": item, "op": "put", "data": object{"list": list, "uuid": row, "label": "\u09aa\u09c2\u09b0\u09cd\u09ac \u09aa\u09be\u09a1\u09bc\u09be", "version": 3, "owner": "",
			"data": object{"district": "Test"}}},
		{"kind": "form", "id": form, "op": "delete"},
	}})
	header := object{"sha256": crypto.Hex([]byte(page)), "j": j(0), "device": device, "iat": at}
	v.Page = pageVector{J: j(0), Body: page, Header: sign(server, crypto.KindPage, header)}
	badPage := func(name, body, header string) pageVector { return pageVector{name, j(0), body, header} }
	v.BadPages = []pageVector{
		badPage("one letter changed", strings.Replace(page, "villages", "Villages", 1), v.Page.Header),
		badPage("a space added", page+" ", v.Page.Header),
		badPage("answer to another request", page, sign(server, crypto.KindPage, with(header, object{"j": j(1)}))),
		badPage("for another device", page, sign(server, crypto.KindPage, with(header, object{"device": otherSite}))),
		badPage("signed by another key", page, sign(other, crypto.KindPage, header)),
		badPage("another kind of message", page, sign(server, crypto.KindReceipt, header)),
		badPage("no signature", page, ""),
	}

	xml := func(instance, replaces, name string) string {
		if replaces != "" {
			replaces = "<deprecatedID>" + replaces + "</deprecatedID>"
		}
		return `<data id="household" version="1"><name>` + name + `</name><meta><instanceID>` + instance + `</instanceID>` + replaces + `</meta></data>`
	}
	photo := func(name, content string) osptest.File {
		return osptest.File{Name: name, Type: "image/jpeg", Data: []byte(content)}
	}
	first := photo("\u099b\u09ac\u09bf \u09e7.jpg", "not really a photo")
	again := first
	again.From = record2
	c := &osptest.Client{Request: request, Record: record, Device: device, Account: account, Now: func() int64 { return at },
		Site: osptest.Site{V: 1, ID: site, JWK: server.JWK(), Seal: []string{keys.SealRecipient}}}
	for _, x := range []struct {
		name string
		r    osptest.Record
	}{
		{"the first package, without files", osptest.Record{Instance: record1, XML: xml(record1, "", "Rina")}},
		{"with a file", osptest.Record{Instance: record2, XML: xml(record2, "", "\u09b0\u09bf\u09a8\u09be"), Files: []osptest.File{first}}},
		{"an edit that brings one file and names another of the earlier revision", osptest.Record{Instance: record3, Replaces: record2,
			XML: xml(record3, record2, "\u09b0\u09bf\u09a8\u09be \u09a6\u09be\u09b8"), Files: []osptest.File{again, photo("2.jpg", "another one")}}},
	} {
		x.r.Form, x.r.Version = form, version
		p, err := c.Pack(x.r)
		if err != nil {
			t.Fatal(err)
		}
		v.Packages = append(v.Packages, packOf(t, x.name, p, keys.SealIdentity))
	}

	last := v.Packages[1]
	receipt := object{"v": 1, "site": site, "device": device, "package": last.Payload.Package, "manifest": last.SHA, "status": "accepted", "reason": "", "instance": record2, "at": at}
	good := func(name, status, reason string) namedMessage {
		return namedMessage{name, sign(server, crypto.KindReceipt, with(receipt, object{"status": status, "reason": reason}))}
	}
	v.Receipts = []namedMessage{good("accepted", "accepted", ""), good("the same content was here", "duplicate", ""), good("a person must look", "quarantined", "access_lost"),
		good("refused for good", "rejected", "hash_conflict"), good("a reason of a later version", "rejected", "something_new")}
	wrong := func(name string, change object) namedMessage {
		return namedMessage{name, sign(server, crypto.KindReceipt, with(receipt, change))}
	}
	v.BadReceipt = []namedMessage{
		wrong("for another package", object{"package": v.Packages[0].Payload.Package}),
		wrong("for another manifest under the same name", object{"manifest": v.Packages[0].SHA}),
		wrong("hash over the signature too", object{"manifest": crypto.Hex([]byte(last.Manifest))}),
		wrong("no hash", object{"manifest": ""}),
		wrong("from another site", object{"site": otherSite}),
		wrong("for another device", object{"device": otherSite}),
		wrong("for no device", object{"device": nil}),
		wrong("later version", object{"v": 2}),
		{"signed by another key", sign(other, crypto.KindReceipt, receipt)},
		{"another kind of message", sign(server, crypto.KindPage, receipt)},
	}

	v.Hashes = []hashVector{
		{"a manifest", last.Manifest, last.SHA},
		{"the same manifest with its other valid signature", otherSignature(t, last.Manifest), last.SHA},
		{"the next manifest", v.Packages[2].Manifest, v.Packages[2].SHA},
		{"a receipt", v.Receipts[0].Message, hash(v.Receipts[0].Message)},
	}
	return v
}

// packOf writes down a package with everything in it opened.
func packOf(t *testing.T, name string, p osptest.Package, identity string) packVector {
	t.Helper()
	v := packVector{Name: name, Manifest: p.Message, SHA: p.SHA, Payload: p.Manifest, Sealed: map[string]string{}, Plain: map[string]string{}}
	for sha, sealed := range p.Sealed {
		v.Sealed[sha] = b64.EncodeToString(sealed)
		text := opened(t, sealed, identity)
		if sha == p.Content.SHA {
			v.Content = text
		} else {
			v.Plain[sha] = text
		}
	}
	return v
}

func opened(t *testing.T, sealed []byte, identity string) string {
	t.Helper()
	key, err := crypto.ParseSealer(identity)
	if err != nil {
		t.Fatal(err)
	}
	src, err := crypto.Open(bytes.NewReader(sealed), key)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(src)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOSPVectors(t *testing.T) {
	var v ospVectors
	vectors(t, "osp.json", func() any { return makeOSPVectors(t) }, &v)
	if len(v.Requests) < 2 || len(v.Packages) < 3 || len(v.Receipts) < 4 || len(v.BadReceipt) < 6 || len(v.BadPages) < 5 || len(v.Enrolment.BadAnswers) < 6 || len(v.Hashes) < 3 {
		t.Fatal("too few vectors")
	}
	v.Keys.Site.signer(t)
	v.Keys.Other.signer(t)
	c := &osptest.Client{Request: v.Keys.Request.signer(t), Record: v.Keys.Record.signer(t), Device: v.Device}
	var err error
	if c.Site, err = osptest.ReadSite(v.Descriptor, v.Keys.Site.KID); err != nil || c.Site.ID != v.Site || c.Site.Seal[0] != v.Keys.SealRecipient {
		t.Fatal("the description of the site", err)
	}
	if _, err := osptest.ReadSite(v.Descriptor, v.Keys.Other.KID); err == nil {
		t.Error("the description passes under another fingerprint")
	}
	for _, h := range v.Hashes {
		if got, err := crypto.MessageHash(h.Message); err != nil || got != h.SHA {
			t.Errorf("hash of %s: %s %v", h.Name, got, err)
		}
	}
	v.checkRequests(t)
	v.checkEnrolment(t, c)
	c.Device = v.Device
	v.checkPages(t, c)
	v.checkPackages(t)
	v.checkReceipts(t, c)
}

func (v ospVectors) checkRequests(t *testing.T) {
	t.Helper()
	for _, r := range append(v.Requests, v.Enrolment.Request) {
		var got struct {
			S, M, U, N, J, B string
			T                int64
		}
		var claims map[string]any
		if err := crypto.Verify(r.Message, crypto.KindRequest, v.Keys.Request.JWK, &claims); err != nil {
			t.Errorf("%s: %v", r.Name, err)
			continue
		}
		if err := json.Unmarshal([]byte(jsonText(t, claims)), &got); err != nil {
			t.Fatal(err)
		}
		sum := ""
		if r.Body != "" {
			sum = crypto.Hash64([]byte(r.Body))
		}
		if got.S != v.Site || got.M != r.Method || got.U != r.URL || got.N != r.Nonce || got.J != r.J || got.T != r.Time || got.B != sum {
			t.Errorf("%s: %+v", r.Name, got)
		}
	}
}

func (v ospVectors) checkEnrolment(t *testing.T, c *osptest.Client) {
	t.Helper()
	x := v.Enrolment
	if x.Link != "https://survey.example.org/collect/#e="+x.Code+"."+v.Keys.Site.KID {
		t.Error("the link is", x.Link)
	}
	var body struct {
		Sealed string `json:"sealed"`
	}
	if err := json.Unmarshal([]byte(x.Request.Body), &body); err != nil {
		t.Fatal(err)
	}
	sealed, err := b64.DecodeString(body.Sealed)
	if err != nil || opened(t, sealed, v.Keys.SealIdentity) != x.Plain {
		t.Error("the sealed body holds something else", err)
	}
	var plain struct {
		Code       string     `json:"code"`
		RequestJWK crypto.JWK `json:"request_jwk"`
		Enrolment  string     `json:"enrolment"`
	}
	if err := json.Unmarshal([]byte(x.Plain), &plain); err != nil || plain.Code != x.Code || plain.RequestJWK != v.Keys.Request.JWK {
		t.Errorf("%+v %v", plain, err)
	}
	var e struct {
		Site       string     `json:"site"`
		Code       string     `json:"code"`
		RequestKID string     `json:"request_kid"`
		RecordJWK  crypto.JWK `json:"record_jwk"`
	}
	if err := crypto.Verify(plain.Enrolment, crypto.KindEnrol, v.Keys.Record.JWK, &e); err != nil || e.Site != v.Site || e.Code != x.Code ||
		e.RequestKID != v.Keys.Request.KID || e.RecordJWK != v.Keys.Record.JWK {
		t.Errorf("%+v %v", e, err)
	}
	for _, b := range x.BadAnswers {
		if err := c.ReadEnrolled(b.Message, x.Request.J); err == nil {
			t.Errorf("connected by an answer with %s", b.Name)
		}
	}
	if err := c.ReadEnrolled(x.Answer, x.Request.J); err != nil || c.Device != v.Device || c.Account != v.Account {
		t.Error("the good answer", err)
	}
}

func (v ospVectors) checkPages(t *testing.T, c *osptest.Client) {
	t.Helper()
	p, err := c.ReadPage(v.Page.Header, []byte(v.Page.Body), v.Page.J)
	if err != nil || !p.Reset || len(p.Items) != 5 {
		t.Errorf("the page: %+v %v", p, err)
	}
	for _, item := range p.Items {
		var row struct {
			UUID string `json:"uuid"`
		}
		if item.Kind != "entity" {
			continue
		}
		if err := json.Unmarshal(item.Data, &row); err != nil || row.UUID == "" || row.UUID == item.ID {
			t.Errorf("a row of a list is named %s in the protocol and %q in forms %v", item.ID, row.UUID, err)
		}
	}
	for _, b := range v.BadPages {
		if _, err := c.ReadPage(b.Header, []byte(b.Body), b.J); err == nil {
			t.Errorf("accepted a page: %s", b.Name)
		}
	}
}

func (v ospVectors) checkPackages(t *testing.T) {
	t.Helper()
	prev := ""
	from := 0
	for i, p := range v.Packages {
		var m osp.Manifest
		if err := crypto.Verify(p.Manifest, crypto.KindPackage, v.Keys.Record.JWK, &m); err != nil {
			t.Errorf("%s: %v", p.Name, err)
			continue
		}
		if err := m.Check(); err != nil || !reflect.DeepEqual(m, p.Payload) || m.Site != v.Site || m.Device != v.Device || m.Account != v.Account ||
			m.Seq != int64(i+1) || m.Prev != prev || hashOf(t, p.Manifest) != p.SHA {
			t.Errorf("%s: %+v %v", p.Name, m, err)
		}
		prev = p.SHA
		for _, ref := range append([]osp.Ref{m.Content}, m.Files...) {
			sealed, err := b64.DecodeString(p.Sealed[ref.SHA])
			if err != nil || crypto.Hex(sealed) != ref.SHA || int64(len(sealed)) != ref.Size {
				t.Errorf("%s: a file is not the one in the manifest %v", p.Name, err)
				continue
			}
			want := p.Plain[ref.SHA]
			if ref == m.Content {
				want = p.Content
			}
			if opened(t, sealed, v.Keys.SealIdentity) != want {
				t.Errorf("%s: a file holds something else", p.Name)
			}
		}
		doc, err := osp.ParseContent([]byte(p.Content), m.Files)
		if err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
		for _, f := range doc.Files {
			if f.From != "" {
				from++
				if f.From != m.Replaces {
					t.Errorf("%s: a file from %s", p.Name, f.From)
				}
			} else if text := p.Plain[f.Blob]; crypto.Hex([]byte(text)) != f.SHA || int64(len(text)) != f.Size {
				t.Errorf("%s: %s is not the file it says", p.Name, f.Name)
			}
		}
	}
	if from == 0 {
		t.Error("no package names a file of an earlier revision")
	}
}

func (v ospVectors) checkReceipts(t *testing.T, c *osptest.Client) {
	t.Helper()
	p := osptest.Package{Manifest: v.Packages[1].Payload, SHA: v.Packages[1].SHA}
	for _, r := range v.Receipts {
		if got, err := c.ReadReceipt(p, r.Message); err != nil || got.Instance != p.Instance {
			t.Errorf("%s: %+v %v", r.Name, got, err)
		}
	}
	for _, r := range v.BadReceipt {
		if _, err := c.ReadReceipt(p, r.Message); err == nil {
			t.Errorf("accepted a receipt: %s", r.Name)
		}
	}
}
