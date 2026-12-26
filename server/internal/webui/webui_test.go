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
