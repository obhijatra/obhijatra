// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"bytes"
	"crypto/md5" //nolint:gosec // what these apps use
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// app speaks as ODK Collect does, as far as its public source and the OpenRosa specification tell. It computes
// everything by itself, so that a mistake of the server does not hide behind the same mistake here.
type app struct {
	t                  *testing.T
	base               string
	username, password string
	device             string
	c                  *http.Client
	// header is added to each request, for example by a proxy.
	header http.Header
	// challenge is the last that the server sent. An app uses it until the server wants another.
	challenge map[string]string
	// asked counts requests, and wanted those that were answered with 401.
	asked, wanted int
}

func (o *office) appFor(username, password string) *app {
	// Each app has connections of its own.
	return &app{t: o.t, base: o.srv.URL + "/openrosa", username: username, password: password, device: "collect:Ab1Cd2Ef3Gh4Ij5K",
		c: &http.Client{Timeout: time.Minute, Transport: &http.Transport{DisableKeepAlives: true}}, header: http.Header{}}
}

func md5Of(b []byte) string {
	sum := md5.Sum(b) //nolint:gosec // as above
	return hex.EncodeToString(sum[:])
}

var pair = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|([^\s,]+))`)

// authorise answers the challenge with Digest (RFC 7616, sections 3.4.1 to 3.4.3).
func (a *app) authorise(r *http.Request) {
	ch := a.challenge
	if ch == nil {
		return
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	cnonce, uri := hex.EncodeToString(b[:]), r.URL.RequestURI()
	a1 := md5Of([]byte(a.username + ":" + ch["realm"] + ":" + a.password))
	a2 := md5Of([]byte(r.Method + ":" + uri))
	response := md5Of([]byte(a1 + ":" + ch["nonce"] + ":00000001:" + cnonce + ":auth:" + a2))
	r.Header.Set("Authorization", fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", qop=auth, nc=00000001, cnonce="%s", algorithm=MD5`,
		a.username, ch["realm"], ch["nonce"], uri, response, cnonce))
}

type reply struct {
	status int
	header http.Header
	body   []byte
}

// says returns the words of an answer. They are always in a document of this kind.
func (a *app) says(r reply) string {
	a.t.Helper()
	var doc struct {
		XMLName xml.Name `xml:"http://openrosa.org/http/response OpenRosaResponse"`
		Message string   `xml:"http://openrosa.org/http/response message"`
	}
	if err := xml.Unmarshal(r.body, &doc); err != nil {
		a.t.Fatalf("%d, no answer in words: %v: %s", r.status, err, r.body)
	}
	return doc.Message
}

// once sends one request. body may be nil.
func (a *app) once(method, address string, kind string, body io.Reader) reply {
	a.t.Helper()
	r, err := a.request(method, address, kind, body)
	if err != nil {
		a.t.Fatal(err)
	}
	return r
}

func (a *app) request(method, address string, kind string, body io.Reader) (reply, error) {
	r, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return reply{}, err
	}
	r.Header.Set("User-Agent", "org.odk.collect.android/v2026.1.2 Dalvik/2.1.0 (Linux; U; Android 13)")
	r.Header.Set("X-OpenRosa-Version", "1.0")
	r.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	if kind != "" {
		r.Header.Set("Content-Type", kind)
	}
	for name, v := range a.header {
		if name == "Host" {
			r.Host = v[0]
			continue
		}
		r.Header[name] = v
	}
	if r.Header.Get("Authorization") == "" {
		a.authorise(r)
	}
	a.asked++
	res, err := a.c.Do(r)
	if err != nil {
		return reply{}, err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return reply{}, err
	}
	if res.Header.Get("X-OpenRosa-Version") != "1.0" || res.Header.Get("Date") == "" {
		a.t.Errorf("%s %s: an answer without a version or a date: %v", method, address, res.Header)
	}
	return reply{res.StatusCode, res.Header, b}, nil
}

// do sends a request with the password. After a 401 it tries once more, and after that only when the server says
// that the nonce was too old.
func (a *app) do(method, address, kind string, body []byte) reply {
	a.t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		a.t.Fatal(err)
	}
	q := u.Query()
	q.Set("deviceID", a.device)
	u.RawQuery = q.Encode()
	for try := 0; ; try++ {
		var content io.Reader
		if body != nil {
			content = bytes.NewReader(body)
		}
		r := a.once(method, u.String(), kind, content)
		if r.status != http.StatusUnauthorized {
			return r
		}
		a.wanted++
		offers := r.header.Values("WWW-Authenticate")
		if len(offers) == 0 || !strings.HasPrefix(offers[0], "Digest ") {
			a.t.Fatalf("Digest is not offered first: %q", offers)
		}
		next := map[string]string{}
		for _, m := range pair.FindAllStringSubmatch(offers[0], -1) {
			next[m[1]] = m[2] + m[3]
		}
		if next["realm"] != "Obhijatra" || next["qop"] != "auth" || next["algorithm"] != "MD5" || next["nonce"] == "" {
			a.t.Fatalf("offered %q", offers[0])
		}
		had := a.challenge != nil
		a.challenge = next
		if try == 2 || had && next["stale"] != "true" {
			return r
		}
	}
}

// fetch is do for something that must be there, with what every list needs to be read at all.
func (a *app) fetch(address string) []byte {
	a.t.Helper()
	r := a.do("GET", address, "", nil)
	if r.status != http.StatusOK {
		a.t.Fatalf("%s: %d %s", address, r.status, r.body)
	}
	return r.body
}

func (a *app) document(address string, into any) {
	a.t.Helper()
	r := a.do("GET", address, "", nil)
	if r.status != http.StatusOK || !strings.Contains(r.header.Get("Content-Type"), "text/xml") {
		a.t.Fatalf("%s: %d %s %s", address, r.status, r.header.Get("Content-Type"), r.body)
	}
	if err := xml.Unmarshal(r.body, into); err != nil {
		a.t.Fatalf("%s: %v: %s", address, err, r.body)
	}
}

type listed struct {
	FormID      string `xml:"http://openrosa.org/xforms/xformsList formID"`
	Name        string `xml:"http://openrosa.org/xforms/xformsList name"`
	Version     string `xml:"http://openrosa.org/xforms/xformsList version"`
	Hash        string `xml:"http://openrosa.org/xforms/xformsList hash"`
	DownloadURL string `xml:"http://openrosa.org/xforms/xformsList downloadUrl"`
	ManifestURL string `xml:"http://openrosa.org/xforms/xformsList manifestUrl"`
}

// formList reads the list. One bad entry spoils all of it.
func (a *app) formList() []listed {
	a.t.Helper()
	var doc struct {
		XMLName xml.Name `xml:"http://openrosa.org/xforms/xformsList xforms"`
		Forms   []listed `xml:"http://openrosa.org/xforms/xformsList xform"`
	}
	a.document(a.base+"/formList", &doc)
	for _, f := range doc.Forms {
		if f.FormID == "" || f.Name == "" || f.DownloadURL == "" || !strings.HasPrefix(f.Hash, "md5:") {
			a.t.Fatalf("an app throws this whole list away because of %+v", f)
		}
	}
	return doc.Forms
}

type media struct {
	Type         string `xml:"type,attr"`
	Filename     string `xml:"http://openrosa.org/xforms/xformsManifest filename"`
	Hash         string `xml:"http://openrosa.org/xforms/xformsManifest hash"`
	DownloadURL  string `xml:"http://openrosa.org/xforms/xformsManifest downloadUrl"`
	IntegrityURL string `xml:"http://openrosa.org/xforms/xformsManifest integrityUrl"`
}

func (a *app) manifest(f listed) map[string]media {
	a.t.Helper()
	var doc struct {
		XMLName xml.Name `xml:"http://openrosa.org/xforms/xformsManifest manifest"`
		Files   []media  `xml:"http://openrosa.org/xforms/xformsManifest mediaFile"`
	}
	a.document(f.ManifestURL, &doc)
	out := map[string]media{}
	for _, m := range doc.Files {
		if m.Filename == "" || !strings.HasPrefix(m.Hash, "md5:") || m.DownloadURL == "" {
			a.t.Fatalf("an app throws this whole manifest away because of %+v", m)
		}
		out[m.Filename] = m
	}
	return out
}

// sent is a file of a record, or another part of a request.
type sent struct {
	name, kind, content string
	// field is set for a part that is no file, and for a file under another name than its own.
	field string
}

func (s sent) write(w *multipart.Writer) {
	quote := strings.NewReplacer(`"`, "%22", "\r", "%0D", "\n", "%0A").Replace
	about := `form-data; name="` + quote(s.field) + `"`
	if s.name != "" {
		field := s.field
		if field == "" {
			field = s.name
		}
		about = `form-data; name="` + quote(field) + `"; filename="` + quote(s.name) + `"`
	}
	h := textproto.MIMEHeader{"Content-Disposition": {about}}
	if s.kind != "" {
		h.Set("Content-Type", s.kind)
	}
	p, err := w.CreatePart(h)
	if err == nil {
		_, err = io.WriteString(p, s.content)
	}
	if err != nil {
		panic(err)
	}
}

func theRecord(document string) sent {
	return sent{name: "xml_submission_file.xml", field: "xml_submission_file", kind: "text/xml; charset=utf-8", content: document}
}

func multiple(parts ...sent) (kind string, body []byte) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range parts {
		p.write(w)
	}
	_ = w.Close()
	return w.FormDataContentType(), b.Bytes()
}

// post sends parts in one request.
func (a *app) post(parts ...sent) reply {
	a.t.Helper()
	kind, body := multiple(parts...)
	return a.do("POST", a.base+"/submission", kind, body)
}

// submit sends a record with its files the way the app does: it asks first, and divides the files among several
// requests when the server wants that. It returns the last answer.
func (a *app) submit(document string, files ...sent) reply {
	a.t.Helper()
	r := a.do("HEAD", a.base+"/submission", "", nil)
	if r.status != http.StatusNoContent {
		return r
	}
	most, err := strconv.Atoi(r.header.Get("X-OpenRosa-Accept-Content-Length"))
	if err != nil {
		a.t.Fatal(err)
	}
	for first := true; first || len(files) > 0; first = false {
		parts, size := []sent{theRecord(document)}, len(document)
		for n := 0; len(files) > 0 && n < 100 && (n == 0 || size+len(files[0].content) <= most); n++ {
			size += len(files[0].content)
			parts, files = append(parts, files[0]), files[1:]
		}
		if len(files) > 0 {
			parts = append(parts, sent{field: "*isIncomplete*", content: "yes"})
		}
		if r = a.post(parts...); r.status != http.StatusCreated && r.status != http.StatusAccepted {
			return r // the app keeps the record and begins anew another time
		}
	}
	return r
}

// gives checks the status of an answer, and that it has words.
func (a *app) gives(r reply, status int, words string) {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("%d %s, want %d", r.status, r.body, status)
	}
	if said := a.says(r); !strings.Contains(said, words) {
		a.t.Errorf("%d says %q, want %q", status, said, words)
	}
}
