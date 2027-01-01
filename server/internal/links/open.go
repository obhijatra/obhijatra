// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// This file gives out the form and what it needs (contracts/public-v1.md, section 3).

type sumOut struct {
	A      int64  `json:"a"`
	B      int64  `json:"b"`
	Ticket string `json:"ticket"`
}

type opening struct {
	Site      string            `json:"site"`
	Mode      string            `json:"mode"`
	Title     string            `json:"title"`
	Intro     string            `json:"intro"`
	Thanks    string            `json:"thanks"`
	Follow    string            `json:"follow"`
	ClosesAt  int64             `json:"closes_at"`
	Drafts    bool              `json:"keep_drafts"`
	Answered  bool              `json:"answered"`
	Form      *formOut          `json:"form,omitempty"`
	Seal      *sealOut          `json:"seal,omitempty"`
	Limits    limitsOut         `json:"limits"`
	Prefilled map[string]string `json:"prefill"`
	Pass      string            `json:"pass"`
	Sum       *sumOut           `json:"sum"`
}

type formOut struct {
	Name      string    `json:"name"`
	XMLFormID string    `json:"xml_form_id"`
	VersionID string    `json:"version_id"`
	Version   string    `json:"version"`
	XForm     xformOut  `json:"xform"`
	Files     []fileOut `json:"files"`
}

type xformOut struct {
	SHA  string `json:"sha256"`
	Size int64  `json:"size"`
}

type fileOut struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	SHA  string `json:"sha256,omitempty"`
	Size int64  `json:"size,omitzero"`
	List bool   `json:"list,omitzero"`
}

type sealOut struct {
	Mode       string   `json:"mode"`
	Recipients []string `json:"recipients"`
}

type limitsOut struct {
	File   int64 `json:"file"`
	Record int64 `json:"record"`
}

// maxRecord is how large all files of one record may be together, unless a single one may be larger.
const maxRecord = 100 << 20

func (s *Service) limits(st LinkSettings) limitsOut {
	file := min(st.MaxFileMB<<20, s.Site.Settings().Policy.MaxFileBytes)
	return limitsOut{File: file, Record: max(file, maxRecord)}
}

func (s *Service) serveForm(w http.ResponseWriter, r *http.Request, v *visit) error {
	st := v.settings
	out := opening{
		Site: s.Site.Settings().Name, Mode: st.Mode, Intro: st.Intro, Thanks: st.Thanks, Follow: st.Follow, ClosesAt: st.ClosesAt, Drafts: st.KeepDrafts,
		Limits: s.limits(st), Prefilled: map[string]string{},
	}
	if v.person.AnsweredAt > 0 {
		out.Answered, out.Title = true, v.form.Name
		return answer(w, out)
	}
	if err := s.fast("opens|"+v.link.ID+"|"+v.network, v.tries(), v.tries(), 1); err != nil {
		return err
	}
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		if err := s.open(t, v); err != nil {
			return err
		}
		f, version, schema, err := s.Forms.Version(t, v.form.CurrentVersion)
		if err != nil {
			return err
		}
		prefill(v, schema, out.Prefilled)
		out.Title = version.Title
		out.Form = &formOut{Name: f.Name, XMLFormID: f.XMLFormID, VersionID: version.ID, Version: version.Version, XForm: xformOut{version.XFormSHA, version.XFormSize}, Files: []fileOut{}}
		files, err := t.FormFiles(version.ID)
		for _, x := range files {
			if x.List != "" {
				out.Form.Files = append(out.Form.Files, fileOut{Name: x.Name, List: true})
			} else {
				out.Form.Files = append(out.Form.Files, fileOut{Name: x.Name, Type: x.Type, SHA: x.SHA, Size: x.Size})
			}
		}
		return err
	})
	if err != nil {
		return err
	}
	if out.Title == "" {
		out.Title = v.form.Name
	}
	if e := s.Forms.Encryption(v.form); e.Mode == forms.ModeE2EE {
		out.Seal = &sealOut{e.Mode, e.Recipients}
	} else {
		out.Seal = &sealOut{e.Mode, s.Site.Recipients()}
	}
	if st.Question {
		out.Sum = s.newSum(v.link)
	} else {
		out.Pass = s.newPass(v.link, v.person.ID, "")
	}
	return answer(w, out)
}

// prefill gives what the shared list says about the person whose link this is, in the way that a record holds it.
func prefill(v *visit, schema *xform.Schema, into map[string]string) {
	for path, property := range v.settings.Prefill {
		value := v.row.Data[property]
		switch property {
		case rowLabel:
			value = v.row.Label
		case rowName:
			value = v.row.ID
		}
		// A list holds what somebody has typed, and who writes Bangla types ১২০. Records have only the digits 0 to 9.
		if field, ok := schema.Field(path); ok && slices.Contains([]string{"int", "decimal", "date", "time", "dateTime"}, field.Type) {
			value = strings.Map(latin, strings.TrimSpace(value))
		}
		if value != "" {
			into[path] = value
		}
	}
}

func latin(r rune) rune {
	if r >= '০' && r <= '৯' {
		return r - '০' + '0'
	}
	return r
}

func (s *Service) servePass(w http.ResponseWriter, r *http.Request, v *visit) error {
	var in struct {
		Ticket string `json:"ticket"`
		Answer int64  `json:"answer"`
	}
	if err := body(w, r, v, 4<<10, &in); err != nil {
		return err
	}
	// Whoever gets it wrong over and over is a program.
	if err := s.fast("sums|"+v.link.ID+"|"+v.network, v.tries(), v.tries(), 1); err != nil {
		return err
	}
	if err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error { return s.open(t, v) }); err != nil {
		return err
	}
	number, ok := s.solved(v.link, in.Ticket, in.Answer)
	if !ok {
		return problem{Status: http.StatusUnprocessableEntity, Code: "sum_wrong", Sum: s.newSum(v.link)}
	}
	return answer(w, struct {
		Pass string `json:"pass"`
	}{s.newPass(v.link, v.person.ID, number)})
}

// fetch counts one of the files of a form, which has so many of them. An address may fetch all of them as often as
// it may open the form.
func (s *Service) fetch(v *visit, of int) error {
	return s.fast("files|"+v.link.ID+"|"+v.network, v.tries(), v.tries(), 1/float64(of))
}

func (s *Service) serveFile(w http.ResponseWriter, r *http.Request, v *visit) error {
	sha := r.PathValue("sha")
	if !blob.ValidHash(sha) {
		return errNotFound
	}
	var file store.FormFile
	var of int
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		if err := s.open(t, v); err != nil {
			return err
		}
		// Also of an earlier version: somebody may be filling that in, and its records are still taken.
		file, of, err = t.PublishedFile(v.form.ID, sha)
		return err
	})
	if err != nil {
		return err
	}
	if err := s.fetch(v, of); err != nil {
		return err
	}
	kind := file.Type
	switch {
	case file.Name == "":
		kind = "text/xml; charset=utf-8" // the form itself
	case kind == "":
		kind = "application/octet-stream"
	}
	f, err := s.Site.Blobs.Open(sha)
	if err != nil {
		return err
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Length", strconv.FormatInt(f.Size(), 10))
	if v.settings.KeepDrafts {
		// Its name is its fingerprint, so it never changes. Whoever comes back later does not load it again.
		h.Set("Cache-Control", "private, max-age=604800, immutable")
		h.Set("Vary", "Authorization")
	}
	_, err = io.Copy(w, f)
	return err
}

func (s *Service) serveList(w http.ResponseWriter, r *http.Request, v *visit) error {
	var list store.List
	var files []store.FormFile
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		if err := s.open(t, v); err != nil { // also makes sure that the rows may go to everyone
			return err
		}
		reads, err := entities.FormReads(t, v.form.CurrentVersion)
		if err != nil {
			return err
		}
		var ok bool
		if list, ok = reads[r.PathValue("name")]; !ok {
			return errNotFound
		}
		files, err = t.FormFiles(v.form.CurrentVersion)
		return err
	})
	if err != nil {
		return err
	}
	if err := s.fetch(v, len(files)+1); err != nil {
		return err
	}
	packed, err := s.lists.get(list.ID, s.Site.Clock.Ms(), func() ([]byte, error) {
		var b bytes.Buffer
		z := gzip.NewWriter(&roomy{&b, v.room})
		err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error { return s.Lists.WriteFormFile(t, principal(v.link), list, z) })
		err = errors.Join(err, z.Close())
		return b.Bytes(), err
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(packed)))
		_, err = w.Write(packed)
		return err
	}
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return err
	}
	_, err = io.Copy(w, z) //nolint:gosec // we have packed it ourselves
	return err
}

// roomy is a buffer that grows only while there is room for it.
type roomy struct {
	b    *bytes.Buffer
	room *hold
}

func (w *roomy) Write(p []byte) (int, error) {
	if w.b.Len()+len(p) > w.b.Cap() {
		if err := w.room.grow(int64(max(len(p), 2*w.b.Cap()))); err != nil {
			return 0, err
		}
	}
	return w.b.Write(p)
}

// A list is written once for all who ask within listFor. When a hall full of people opens a link at the same
// moment, the server does not read the same rows for each of them.
const (
	listFor  = 20 * time.Second
	listKeep = 32 << 20
)

type lists struct {
	mu   sync.Mutex
	made map[string]*list
}

type list struct {
	mu     sync.Mutex
	packed []byte
	at     int64
}

func (l *lists) get(id string, now int64, make func() ([]byte, error)) ([]byte, error) {
	one := l.one(id, now)
	one.mu.Lock()
	defer one.mu.Unlock()
	if age := now - one.at; one.packed != nil && age >= 0 && age < listFor.Milliseconds() {
		return one.packed, nil
	}
	packed, err := make()
	if err != nil {
		return nil, err
	}
	if one.packed, one.at = nil, now; len(packed) <= listKeep/4 {
		one.packed = packed
	}
	return packed, nil
}

func (l *lists) one(id string, now int64) *list {
	l.mu.Lock()
	defer l.mu.Unlock()
	if one := l.made[id]; one != nil {
		return one
	}
	// More than a few lists at a time are rare. The oldest makes room.
	for len(l.made) >= 4 {
		oldest := ""
		for id, one := range l.made {
			if !one.mu.TryLock() {
				continue // someone is writing it
			}
			if oldest == "" || one.at < l.made[oldest].at {
				oldest = id
			}
			one.mu.Unlock()
		}
		if oldest == "" {
			return &list{} // it is written for this visitor alone
		}
		delete(l.made, oldest)
	}
	one := &list{at: now}
	l.made[id] = one
	return one
}
