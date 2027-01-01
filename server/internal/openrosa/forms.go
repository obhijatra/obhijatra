// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"bytes"
	"cmp"
	"context"
	"crypto/md5" //nolint:gosec // the only hash that these apps know; it only tells them what has changed
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

type formItem struct {
	FormID      string `xml:"formID"`
	Name        string `xml:"name"`
	Version     string `xml:"version"`
	Hash        string `xml:"hash"`
	DownloadURL string `xml:"downloadUrl"`
	ManifestURL string `xml:"manifestUrl,omitempty"`
}

// formList lists the forms that this phone should have (contract, section 2). Many apps make their forms equal to
// this list and delete all others. So a fault ends the whole answer: one form that is left out by mistake would
// vanish from every phone.
func (s *Server) formList(r *request) error {
	type one struct {
		formItem
		sha string
	}
	var found []one
	only, base := r.URL.Query().Get("formID"), s.address(r)+Path+"/forms/"
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		found = nil
		ids, err := s.Forms.VisibleTo(t, r.who)
		if err != nil {
			return err
		}
		for _, form := range ids {
			f, err := t.Form(form)
			if err != nil {
				return err
			}
			// While a form is closing, its records still come, but nobody is to begin new ones.
			if f.Status != forms.StatusOpen || f.Encryption.Mode == forms.ModeE2EE || only != "" && only != f.XMLFormID {
				continue
			}
			v, err := t.FormVersion(f.CurrentVersion)
			if err != nil {
				return err
			}
			files, err := t.FormFiles(v.ID)
			if err != nil {
				return err
			}
			o := one{formItem{FormID: f.XMLFormID, Name: formName(f, v), Version: v.Version, DownloadURL: base + v.ID + "/form.xml"}, v.XFormSHA}
			if len(files) > 0 {
				o.ManifestURL = base + v.ID + "/manifest"
			}
			found = append(found, o)
		}
		return nil
	})
	if err != nil {
		return err
	}
	list := struct {
		XMLName xml.Name   `xml:"http://openrosa.org/xforms/xformsList xforms"`
		Forms   []formItem `xml:"xform"`
	}{}
	for _, o := range found {
		text, err := s.textOf(r, o.sha)
		if err != nil {
			return err
		}
		o.Hash = text.sum
		list.Forms = append(list.Forms, o.formItem)
	}
	writeXML(r.w, http.StatusOK, list)
	return nil
}

// formName is never empty: an app throws the whole list away when one form has no name.
func formName(f store.Form, v store.FormVersion) string {
	return cmp.Or(strings.TrimSpace(f.Name), strings.TrimSpace(v.Title), f.XMLFormID)
}

// published is a version of a form that a phone may fetch.
type published struct {
	form    store.Form
	version store.FormVersion
	schema  *xform.Schema
}

// fetchable returns the version that an address names. Also one that was replaced or whose form was closed, so
// that a download which has begun ends well. To everybody else it does not exist.
func (s *Server) fetchable(t *store.Tx, r *request) (p published, err error) {
	if !id.Valid(r.PathValue("version")) {
		return p, store.ErrNotFound // not even a text that a database takes
	}
	if p.form, p.version, p.schema, err = s.Forms.Version(t, r.PathValue("version")); err != nil {
		return p, err
	}
	if p.form.Project != r.app.Project || p.form.Deleted || p.form.Encryption.Mode == forms.ModeE2EE {
		return p, store.ErrNotFound
	}
	if active, err := t.ProjectActive(p.form.Project); err != nil || !active {
		return p, errors.Join(err, store.ErrNotFound)
	}
	may, err := s.Forms.MayFill(t, r.who, p.form)
	if err == nil && !may {
		err = store.ErrNotFound
	}
	return p, err
}

func (s *Server) form(r *request) error {
	var p published
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		p, err = s.fetchable(t, r)
		return err
	})
	if err != nil {
		return err
	}
	text, err := s.textOf(r, p.version.XFormSHA)
	if err != nil {
		return err
	}
	f, err := s.Site.Blobs.Open(p.version.XFormSHA)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	about(r, "form.xml", "text/xml; charset=utf-8")
	r.w.Header().Set("Content-Length", strconv.FormatInt(text.size, 10))
	// Whoever gets less than was announced knows that it is not the whole form.
	if err := text.copy(r.w, f); err != nil && r.Context().Err() == nil {
		s.Site.Log.Error("sending a form to another survey app broke off", "error", err)
	}
	return nil
}

// formText is a form as these apps get it: without the submission element. That would have them send records to the
// server for which the form was once made, encrypt them with a key that is not here, or delete them by themselves.
type formText struct {
	sum  string
	size int64
	cuts []xform.Span
}

func (x formText) copy(to io.Writer, f io.ReadSeeker) error {
	at := int64(0)
	for _, cut := range x.cuts {
		if _, err := io.CopyN(to, f, cut.From-at); err != nil {
			return err
		}
		if _, err := f.Seek(cut.To, io.SeekStart); err != nil {
			return err
		}
		at = cut.To
	}
	_, err := io.Copy(to, f)
	return err
}

// textOf finds out how these apps get a form. It is kept, like the sums of files.
func (s *Server) textOf(r *request, sha string) (formText, error) {
	if known := s.texts.Get(sha); known.sum != "" {
		return known, nil
	}
	leave, err := s.turn(r)
	if err != nil {
		return formText{}, err
	}
	defer leave()
	f, err := s.Site.Blobs.Open(sha)
	if err != nil {
		return formText{}, err
	}
	defer func() { _ = f.Close() }()
	whole, err := io.ReadAll(whileThere{r.Context(), f})
	if err != nil {
		return formText{}, err
	}
	x := formText{size: int64(len(whole)), cuts: xform.Submissions(whole)}
	h := md5.New() //nolint:gosec // as above
	for _, cut := range x.cuts {
		x.size -= cut.To - cut.From
	}
	if err := x.copy(h, bytes.NewReader(whole)); err != nil {
		return formText{}, err
	}
	x.sum = hashText(h.Sum(nil))
	s.texts.Change(sha, func(v *formText) { *v = x })
	return x, nil
}

type mediaFile struct {
	Type         string `xml:"type,attr,omitempty"`
	Filename     string `xml:"filename"`
	Hash         string `xml:"hash"`
	DownloadURL  string `xml:"downloadUrl"`
	IntegrityURL string `xml:"integrityUrl,omitempty"`
}

// manifest lists the files of a form. A shared list is one of them, and its hash is that of the rows which this
// person gets now.
func (s *Server) manifest(r *request) error {
	leave, err := s.turn(r)
	if err != nil {
		return err
	}
	defer leave()
	var files []store.FormFile
	var schema *xform.Schema
	var lists map[string]store.List
	var sums map[string]string
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		p, err := s.fetchable(t, r)
		if err != nil {
			return err
		}
		if files, err = t.FormFiles(p.version.ID); err != nil {
			return err
		}
		if _, _, schema, err = s.Forms.Version(t, p.version.ID); err != nil {
			return err
		}
		if lists, err = entities.FormReads(t, p.version.ID); err != nil {
			return err
		}
		sums = map[string]string{}
		for name, l := range lists {
			h := md5.New() //nolint:gosec // as above
			if err := s.Lists.WriteFormFile(t, r.who, l, h); err != nil {
				return err
			}
			sums[name] = hashText(h.Sum(nil))
		}
		return nil
	})
	if err != nil {
		return err
	}
	out := struct {
		XMLName xml.Name    `xml:"http://openrosa.org/xforms/xformsManifest manifest"`
		Files   []mediaFile `xml:"mediaFile"`
	}{}
	base := s.address(r) + Path + "/forms/" + r.PathValue("version")
	for _, f := range files {
		m := mediaFile{Filename: f.Name, Hash: sums[f.Name], DownloadURL: base + "/files/" + url.PathEscape(f.Name)}
		if f.List == "" {
			if m.Hash, err = s.md5Of(r, f.SHA); err != nil {
				return err
			}
		} else if f.Name == lists[f.Name].Name+".csv" && !schema.ReadsAsFile(f.Name) {
			// The app then shows rows that it has made itself before they have come back from here. It keeps one copy
			// of such a list for all forms, and renews it only from entries like this one. So a form that only reads
			// the list has it as well: it would get the old copy for ever once the last form that changes rows is gone.
			// It knows that copy only by the name of the file, though. Another list under this name would take its
			// place in every form, so that one goes out as a plain file, which each form has for itself.
			m.Type, m.IntegrityURL = "entityList", base+"/rows/"+url.PathEscape(f.Name)
		}
		out.Files = append(out.Files, m)
	}
	writeXML(r.w, http.StatusOK, out)
	return nil
}

// file sends one of the files of a form, or a shared list as the table that the form reads.
func (s *Server) file(r *request) error {
	var found store.FormFile
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		found, _, err = s.formFile(t, r)
		return err
	})
	if err != nil {
		return err
	}
	if found.List == "" {
		return s.sendFile(r, found.SHA, found.Name, found.Type)
	}
	list, err := s.listFile(r)
	if err != nil {
		return err
	}
	defer func() { _ = list.Close() }()
	s.send(r, list, found.Name, "text/csv; charset=utf-8")
	return nil
}

func (s *Server) listFile(r *request) (list entities.FormFile, err error) {
	leave, err := s.turn(r)
	if err != nil {
		return list, err
	}
	defer leave()
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		_, l, err := s.formFile(t, r)
		if err == nil {
			list, err = s.Lists.SpoolFormFile(t, r.who, l)
		}
		return err
	})
	return list, err
}

// formFile finds the file of a form that an address names, and the shared list that it stands for, if it is one.
func (s *Server) formFile(t *store.Tx, r *request) (f store.FormFile, l store.List, err error) {
	p, err := s.fetchable(t, r)
	if err != nil {
		return f, l, err
	}
	files, err := t.FormFiles(p.version.ID)
	if err != nil {
		return f, l, err
	}
	i := slices.IndexFunc(files, func(f store.FormFile) bool { return f.Name == r.PathValue("name") })
	if i < 0 {
		return f, l, store.ErrNotFound
	}
	if f = files[i]; f.List != "" {
		l, err = t.List(f.List)
	}
	return f, l, err
}

// rows says which of the rows that an app asks about were deleted, or are none of this person's any more. An app
// asks about rows that it has made itself and does not find in the list. One that the server does not know may
// still be on its way in a record, or wait for a person, so it stays on the phone.
func (s *Server) rows(r *request) error {
	type row struct {
		ID      string `xml:"id,attr"`
		Deleted bool   `xml:"deleted"`
	}
	out := struct {
		XMLName  xml.Name `xml:"data"`
		Entities struct {
			Rows []row `xml:"entity"`
		} `xml:"entities"`
	}{}
	var asked []string
	gone := map[string]bool{}
	for _, row := range strings.Split(r.URL.Query().Get("id"), ",") {
		row = strings.TrimSpace(row)
		if _, twice := gone[row]; row != "" && !twice {
			asked, gone[row] = append(asked, row), false
		}
	}
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		_, l, err := s.formFile(t, r)
		if err != nil {
			return err
		}
		if l.ID == "" {
			return store.ErrNotFound
		}
		found, err := t.EntitiesByID(l.ID, asked)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(found))
		for _, e := range found {
			keys = append(keys, e.Key)
		}
		items, err := s.Lists.RowsForDevice(t, r.who, keys)
		if err != nil {
			return err
		}
		for row, e := range found {
			item, had := items[e.Key]
			gone[row] = had && item == nil
		}
		return nil
	})
	if errors.Is(err, store.ErrText) {
		return errNothing
	}
	if err != nil {
		return err
	}
	for _, name := range asked {
		out.Entities.Rows = append(out.Entities.Rows, row{name, gone[name]})
	}
	writeXML(r.w, http.StatusOK, out)
	return nil
}

func hashText(sum []byte) string { return "md5:" + hex.EncodeToString(sum) }

// md5Of returns the MD5 of a stored file as apps want it. It is kept, so that phones which ask every quarter of an
// hour whether something has changed cost nothing.
func (s *Server) md5Of(r *request, sha string) (string, error) {
	if known := s.sums.Get(sha); known != "" {
		return known, nil
	}
	f, err := s.Site.Blobs.Open(sha)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := md5.New() //nolint:gosec // as above
	if _, err := io.Copy(h, whileThere{r.Context(), f}); err != nil {
		return "", err
	}
	sum := hashText(h.Sum(nil))
	s.sums.Change(sha, func(v *string) { *v = sum })
	return sum, nil
}

// whileThere ends reading when whoever asked has left.
type whileThere struct {
	ctx context.Context
	r   io.Reader
}

func (w whileThere) Read(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.r.Read(p)
}

func (s *Server) sendFile(r *request, sha, name, mediaType string) error {
	f, err := s.Site.Blobs.Open(sha)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	s.send(r, f, name, mediaType)
	return nil
}

// send sends a file. It may hold anything, so a browser must not show it as a page of this server.
func (s *Server) send(r *request, content io.ReadSeeker, name, mediaType string) {
	about(r, name, mediaType)
	http.ServeContent(r.w, r.Request, "", time.Time{}, content)
}

func about(r *request, name, mediaType string) {
	h := r.w.Header()
	h.Set("Content-Type", cmp.Or(mediaType, "application/octet-stream"))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("X-Content-Type-Options", "nosniff")
}
