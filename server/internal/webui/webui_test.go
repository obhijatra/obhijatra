// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package webui

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// counted counts how much is read from the files.
type counted struct {
	fstest.MapFS
	read *int
}

func (c counted) Open(name string) (fs.File, error) {
	f, err := c.MapFS.Open(name)
	return countedFile{f, c.read}, err
}

type countedFile struct {
	fs.File
	read *int
}

func (f countedFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	*f.read += n
	return n, err
}

func (f countedFile) Seek(offset int64, whence int) (int64, error) {
	return f.File.(io.Seeker).Seek(offset, whence)
}

// noReader is a visitor who asks and then takes nothing.
type noReader struct{ http.ResponseWriter }

func (noReader) Write([]byte) (int, error) { return 0, errors.New("nobody reads") }

func TestLargeFilesAreReadPieceByPiece(t *testing.T) {
	large := bytes.Repeat([]byte("0123456789"), 1<<20)
	read := 0
	h := handler(counted{fstest.MapFS{"assets/large.js": {Data: large}, "index.html": {Data: large}}, &read})
	for _, path := range []string{"/assets/large.js", "/people"} {
		r := httptest.NewRequest("GET", path, nil)
		read = 0
		h.ServeHTTP(noReader{httptest.NewRecorder()}, r)
		if read == 0 || read > 64<<10 {
			t.Errorf("%s: read %d bytes for someone who takes none", path, read)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), large) {
			t.Errorf("%s: %d, %d bytes", path, w.Code, w.Body.Len())
		}
	}
}

// The page about an office's certificate may ask only the server itself whether it can be reached: at its address, and
// at the one where somebody opened the page.
func TestThePageOfAnOfficeAsksOnlyTheServer(t *testing.T) {
	h := office(fstest.MapFS{"office/index.html": {Data: []byte("page")}}, "https://192.168.1.10:8443", nil, nil)
	for host, more := range map[string]string{
		"192.168.1.10":      "",
		"192.168.1.77":      " https://192.168.1.77:8443",
		"survey.lan:8080":   " https://survey.lan:8443",
		"[fd00::5]:80":      "",
		"":                  "",
		"a; script-src *":   "",
		"x' 'unsafe-inline": "",
		"*.example.org":     "",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if rules := w.Header().Get("Content-Security-Policy"); !strings.Contains(rules, "; connect-src 'self' https://192.168.1.10:8443"+more+"; form-action") {
			t.Errorf("%q: %s", host, rules)
		}
	}
}
