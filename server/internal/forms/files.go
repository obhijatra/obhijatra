// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// keepUploads is how long an uploaded file waits for a form to use it.
const keepUploads = 24 * time.Hour

// Upload stores a file for the forms of a project. It counts for nothing until a draft names it.
func (s Service) Upload(ctx context.Context, project string, body io.Reader, by By) (sha string, size int64, err error) {
	if err := s.Site.DB.Read(ctx, func(t *store.Tx) error { return active(t, project) }); err != nil {
		return "", 0, err
	}
	sha, size, err = s.Site.StoreFile(ctx, body, s.Site.Settings().Policy.MaxFileBytes)
	if err != nil {
		return "", 0, err
	}
	if size == 0 {
		return "", 0, invalid("file", "empty")
	}
	return sha, size, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.AddFormUpload(project, sha, size, s.Site.Clock.Ms(), by.Who.Account); err != nil {
			return err
		}
		if !s.Site.Blobs.Has(sha) {
			// An old copy of the same file was cleaned up a moment ago. Sending it again works.
			return store.ErrConflict
		}
		return audit.Append(t, s.Site.Clock.Ms(), by.Who, audit.Event{Action: "form.file_uploaded", ObjectKind: "file", ObjectID: sha, Project: project, IP: by.IP, Details: map[string]any{"size": size}})
	})
}

// compose brings the text of the attachments into the one spelling that everything inside has.
func (s Service) compose(ctx context.Context, project string, files []store.FormFile, by By) (err error) {
	readers := map[string]func(io.Reader) io.Reader{"text/csv": spelling.Reader, "application/xml": spelling.XML, "application/geo+json": spelling.GeoJSON}
	for i, f := range files {
		read := readers[f.Type]
		if f.List != "" || read == nil {
			continue
		}
		if files[i].SHA, files[i].Size, err = s.composed(ctx, project, f.SHA, f.Size, read, by); err != nil {
			return err
		}
	}
	return nil
}

// composed returns the hash and the size of an uploaded file with its text as read gives it, which is the form
// in which text is kept. If that is another file, it is stored as if it had been uploaded so. A file that is not
// UTF-8 stays as it is.
func (s Service) composed(ctx context.Context, project, sha string, size int64, read func(io.Reader) io.Reader, by By) (string, int64, error) {
	f, err := s.Site.Blobs.Open(sha)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, read(f))
	if errors.Is(err, encoding.ErrInvalidUTF8) || err == nil && hex.EncodeToString(h.Sum(nil)) == sha {
		return sha, size, nil
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		return "", 0, err
	}
	return s.Upload(ctx, project, read(f), by)
}

// CleanUploads removes uploaded files that no form has used for a day. Run it now and then.
func (s Service) CleanUploads(ctx context.Context) (removed int, err error) {
	const portion = 100
	before := s.Site.Clock.Ms() - keepUploads.Milliseconds()
	for {
		var unused []string
		err := s.Site.DB.Write(ctx, func(t *store.Tx) (err error) {
			unused, err = t.UnusedFormUploads(before, portion, s.Site.Clock.Ms())
			return err
		})
		if err != nil {
			return removed, err
		}
		for _, sha := range unused {
			gone, err := s.Site.RemoveFile(ctx, sha)
			if err != nil {
				return removed, err
			}
			if gone {
				removed++
			}
		}
		if len(unused) < portion {
			return removed, nil
		}
	}
}

// fileName reports whether a name is safe to use on every device (contracts/crypto-v1.md, section 3).
func fileName(n string) bool {
	return n != "" && utf8.ValidString(n) && utf8.RuneCountInString(n) <= 200 && n[0] != '.' && !strings.ContainsAny(n, `/\`) && strings.IndexFunc(n, unicode.IsControl) < 0
}

// The type of an attachment follows from its name; what the uploader says is not trusted.
var fileTypes = map[string]string{
	".csv": "text/csv", ".xml": "application/xml", ".geojson": "application/geo+json", ".json": "application/json", ".txt": "text/plain", ".pdf": "application/pdf",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".wav": "audio/wav", ".ogg": "audio/ogg", ".amr": "audio/amr",
	".mp4": "video/mp4", ".webm": "video/webm", ".3gp": "video/3gpp", ".mbtiles": "application/vnd.mbtiles",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// TypeOf returns the media type of a file, judged by its name.
func TypeOf(name string) string {
	if t := fileTypes[strings.ToLower(path.Ext(name))]; t != "" {
		return t
	}
	return "application/octet-stream"
}
