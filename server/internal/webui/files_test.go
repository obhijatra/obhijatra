// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package webui

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const tool = "tools/converter-0123456789ab/"

func website() http.Handler {
	files := fstest.MapFS{}
	for name, content := range map[string]string{
		"index.html":              "<p>console",
		"index.html.br":           "small page",
		"collect/index.html":      "<p>collect",
		"assets/app-Bc_3x-9Y.js":  "let app = 1; let more = 2",
		"assets/both.css":         "p { color: red }",
		"assets/both.css.br":      "css as br",
		"assets/both.css.gz":      "css as gzip",
		tool + "python.wasm":      "a long, long program",
		tool + "python.wasm.gz":   "packed program",
		tool + "alone.whl":        "PK",
		"tools/readme.txt":        "no hash in the address",
		"collect/app.webmanifest": "{}",
	} {
		files[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return handler(files)
}

func get(h http.Handler, path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPackedFiles(t *testing.T) {
	h := website()
	const long, check = "public, max-age=31536000, immutable", "no-cache"
	browser := "gzip, deflate, br, zstd"
	for _, x := range []struct {
		path, accept             string
		body, encoding, kind, by string
		vary                     bool
	}{
		{"/assets/both.css", browser, "css as br", "br", "text/css; charset=utf-8", long, true},
		{"/assets/both.css", "gzip", "css as gzip", "gzip", "text/css; charset=utf-8", long, true},
		{"/assets/both.css", "br;q=0, *", "css as gzip", "gzip", "text/css; charset=utf-8", long, true},
		{"/assets/both.css", "", "p { color: red }", "", "text/css; charset=utf-8", long, true},
		{"/assets/both.css", "identity", "p { color: red }", "", "text/css; charset=utf-8", long, true},
		{"/" + tool + "python.wasm", browser, "packed program", "gzip", "application/wasm", long, true},
		{"/" + tool + "python.wasm", "gzip;q=0", "a long, long program", "", "application/wasm", long, true},
		{"/" + tool + "python.wasm.gz", browser, "packed program", "", "application/gzip", long, false},
		{"/" + tool + "alone.whl", browser, "PK", "", "application/octet-stream", long, false},
		{"/assets/app-Bc_3x-9Y.js", browser, "let app = 1; let more = 2", "", "text/javascript; charset=utf-8", long, false},
		{"/tools/readme.txt", browser, "no hash in the address", "", "text/plain; charset=utf-8", check, false},
		{"/", browser, "small page", "br", "text/html; charset=utf-8", check, true},
		{"/projects/1", "", "<p>console", "", "text/html; charset=utf-8", check, true},
		{"/collect/records", browser, "<p>collect", "", "text/html; charset=utf-8", check, false},
		{"/collect", browser, "<p>collect", "", "text/html; charset=utf-8", check, false},
		{"/collect/app.webmanifest", browser, "{}", "", "application/manifest+json", check, false},
	} {
		w := get(h, x.path, "Accept-Encoding", x.accept)
		out := w.Header()
		if w.Code != 200 || w.Body.String() != x.body || out.Get("Content-Encoding") != x.encoding || out.Get("Content-Type") != x.kind ||
			out.Get("Cache-Control") != x.by || (out.Get("Vary") == "Accept-Encoding") != x.vary || out.Get("Content-Length") != strconv.Itoa(len(x.body)) {
			t.Errorf("%s with %q: %d %q %v", x.path, x.accept, w.Code, w.Body, out)
		}
	}
	for _, path := range []string{"/assets/gone.js", "/" + tool + "gone.wasm", "/assets/../tools/none"} {
		if w := get(h, path); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestUnchangedFiles(t *testing.T) {
	h := website()
	tags := map[string]bool{}
	for _, accept := range []string{"br", "gzip", ""} {
		w := get(h, "/assets/both.css", "Accept-Encoding", accept)
		tag := w.Header().Get("ETag")
		if tag == "" || strings.HasPrefix(tag, "W/") || tags[tag] {
			t.Errorf("%q: the tag %s is missing, weak or that of another form of the file", accept, tag)
		}
		tags[tag] = true
		if w = get(h, "/assets/both.css", "Accept-Encoding", accept, "If-None-Match", tag); w.Code != 304 || w.Body.Len() != 0 || w.Header().Get("ETag") != tag || w.Header().Get("Vary") == "" {
			t.Errorf("%q again: %d %v", accept, w.Code, w.Header())
		}
	}
	w := get(h, "/"+tool+"python.wasm", "Accept-Encoding", "gzip", "Range", "bytes=0-5")
	if w.Code != 206 || w.Body.String() != "packed" || w.Header().Get("Content-Length") != "6" || w.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("a part: %d %q %v", w.Code, w.Body, w.Header())
	}
}

func TestWebsiteNotBuilt(t *testing.T) {
	if w := get(handler(fstest.MapFS{".gitkeep": {}}), "/"); w.Code != 404 || !strings.Contains(w.Body.String(), "npm run build") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestOfficePage(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<p>console")}, "office/index.html": {Data: []byte("<p>office")}, "assets/a.js": {Data: []byte("let a")}}
	h := office(files, "https://192.168.1.10", []byte(`{"name":"x"}`), []byte("DER"))
	for path, want := range map[string]string{
		"/": "<p>office", "/index.html": "<p>office", "/collect/records": "<p>office", "/api/v1/status": "<p>office", "/office/index.html": "<p>office",
		"/office.json": `{"name":"x"}`, "/obhijatra.crt": "DER", "/assets/a.js": "let a",
	} {
		w := get(h, "http://192.168.1.10"+path)
		if w.Code != 200 || w.Body.String() != want || !strings.Contains(w.Header().Get("Content-Security-Policy"), "connect-src 'self' https://192.168.1.10;") {
			t.Errorf("%s: %d %q %v", path, w.Code, w.Body, w.Header())
		}
	}
	if w := get(h, "/assets/gone.js"); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader("{}"))
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, r); w.Code != 405 {
		t.Errorf("%d", w.Code)
	}
	if w := get(office(fstest.MapFS{".gitkeep": {}}, "", nil, nil), "/"); w.Code != 404 || !strings.Contains(w.Body.String(), "npm run build") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := get(handler(files), "/office/index.html"); w.Body.String() != "<p>console" {
		t.Errorf("the encrypted website shows the page too: %s", w.Body)
	}
}
