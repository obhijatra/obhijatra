// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

const (
	recordPart = "xml_submission_file"
	// splitAt is how large a request should be at most, which the server tells the apps. A record with more files
	// comes in several. When the line breaks, only the last of them has to be sent again. One file that is larger
	// comes in a request of its own, up to the limit for files.
	splitAt = 10_000_000
	// smallRecord is what every record may take up in memory. Few are larger.
	smallRecord = 1 << 20
	maxFields   = 20
	maxField    = 64 << 10
	maxHeader   = 16 << 10
	// maxLine is how long the line between two parts may be. 70 letters are allowed.
	maxLine = 200
	// keepTime is how long it may take to store a record that has arrived.
	keepTime = 5 * time.Minute
)

// mostAtOnce is the largest request that the server reads.
func (s *Server) mostAtOnce() int64 {
	return s.Site.Settings().Policy.MaxFileBytes + xform.MaxBytes + splitAt
}

func sayLimit(r *request) {
	r.w.Header().Set("X-OpenRosa-Accept-Content-Length", strconv.Itoa(splitAt))
}

// welcome answers the question with which an app begins: whether this is such a server, and whether it takes the
// password. So that does not have to come up in the middle of a long upload.
func (s *Server) welcome(r *request) error {
	sayLimit(r)
	r.w.WriteHeader(http.StatusNoContent)
	return nil
}

// upload is what a request has brought so far.
type upload struct {
	xml []byte
	// record says what the record is and which files it names, nil until it is there. Its answers are read again
	// when all files have come: they take many times as much memory as the XML, and a video may take an hour.
	record *xform.Record
	// version is the one with which the record was read.
	version string
	schema  *xform.Schema
	// files are in the file store already. Until the record arrives they have the names they came with, and after
	// that those which the record gives them. One that no answer names keeps its own.
	files []data.File
	// fields are the names of the parts that are no files.
	fields []string
}

// submission takes in a record, or a part of its files (contract, section 3).
func (s *Server) submission(r *request) error {
	sayLimit(r)
	most := s.mostAtOnce()
	if r.ContentLength > most {
		return errTooLarge
	}
	r.Body = http.MaxBytesReader(r.w, r.Body, most)
	a, err := s.takeIn(r)
	if err != nil {
		drain(r)
		return err
	}
	return a // an answer in words, also when all went well
}

func (s *Server) takeIn(r *request) (a answer, err error) {
	if err := s.Site.Room(); err != nil {
		return a, err
	}
	leave, err := s.sending.take(r.Context(), r.app.ID, s.patience)
	if err != nil {
		return a, err
	}
	defer leave()
	var u upload
	defer func() {
		if err == nil {
			return
		}
		if err := s.Records.Discard(context.WithoutCancel(r.Context()), u.files); err != nil {
			s.Site.Log.Error("files of a refused record stay on the disk", "error", err)
		}
	}()
	free, err := s.read(r, &u)
	defer free()
	if err != nil {
		return a, err
	}
	return s.keep(r, u)
}

// read takes the parts of a request in the order in which they come, and files at once into the file store. free
// gives back the place that a large record needed.
func (s *Server) read(r *request, u *upload) (free func(), err error) {
	free = func() {}
	kind, about, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if line := about["boundary"]; err != nil || kind != "multipart/form-data" || line == "" || len(line) > maxLine {
		return free, errNoRecord
	}
	body := &source{r: r.Body}
	r.Body = struct {
		io.Reader
		io.Closer
	}{body, r.Body}
	parts := multipart.NewReader(body, about["boundary"])
	for {
		p, err := body.nextPart(parts)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return free, err
		}
		switch name := p.FormName(); {
		case name == recordPart && u.record != nil:
			return free, errNoRecord
		case name == recordPart:
			if u.xml, free, err = s.readXML(r, p); err == nil {
				err = s.open(r, u)
			}
		case p.FileName() == "":
			err = u.skipField(name, p)
		default:
			err = s.readFile(r, u, p)
		}
		if err != nil {
			return free, body.orFault(err)
		}
	}
	if !bytes.Contains(body.last, []byte("--"+about["boundary"]+"--")) {
		return free, errBroken // cut off, and whoever passed it on took that for the end
	}
	// What stands behind the last part means nothing, but the app has to get rid of it.
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return free, body.orFault(err)
	}
	if u.record == nil {
		return free, errNoRecord
	}
	// A file without a name of its own would be taken for a field. Nothing that an answer names may get lost.
	if slices.ContainsFunc(u.fields, func(f string) bool { _, n := nameIn(u.record, f); return n == 1 }) {
		return free, errNoRecord
	}
	return free, nil
}

// readXML reads the record itself. While a large one is in memory, other large ones wait.
func (s *Server) readXML(r *request, p io.Reader) (b []byte, free func(), err error) {
	free = func() {}
	b, err = io.ReadAll(io.LimitReader(p, smallRecord+1))
	if err != nil || len(b) <= smallRecord {
		return b, free, err
	}
	if free, err = s.large.take(r.Context(), r.app.ID, s.patience); err != nil {
		return nil, func() {}, err
	}
	rest, err := io.ReadAll(io.LimitReader(p, xform.MaxBytes+1-int64(len(b))))
	if b = append(b, rest...); err == nil && len(b) > xform.MaxBytes {
		err = errTooLarge
	}
	return b, free, err
}

// open reads the record with its form as soon as it is there, and gives the files that came before it the names
// that it has for them. If nobody wants the record, the app learns that before it has sent all the videos.
func (s *Server) open(r *request, u *upload) error {
	form, version, err := xform.Identify(u.xml)
	if err != nil {
		return err
	}
	var p published
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		p, err = s.formOf(t, r, form, version)
		return err
	})
	if err != nil {
		return err
	}
	leave, err := s.turn(r)
	if err != nil {
		return err
	}
	rec, err := p.schema.Read(u.xml)
	leave()
	if err != nil {
		return err
	}
	if len(rec.Files) > data.MaxFiles {
		return errTooMany
	}
	u.version, u.schema = p.version.ID, p.schema
	u.record = &xform.Record{FormID: rec.FormID, Version: rec.Version, Instance: rec.Instance, Files: rec.Files}
	if err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error { return takes(t, p.form, u.record.Instance, r.app.Account) }); err != nil {
		return err
	}
	for i, f := range u.files {
		var n int
		if u.files[i].Name, n = nameIn(u.record, f.Name); n > 1 {
			return errWhich
		}
	}
	return checkFiles(u.files)
}

// formOf finds the form of a record by what the record says about itself, if this phone may send records for it
// now.
func (s *Server) formOf(t *store.Tx, r *request, form, version string) (p published, err error) {
	id, err := t.PublishedVersion(r.app.Project, form, version)
	if errors.Is(err, store.ErrNotFound) {
		return p, errNoForm
	}
	if err != nil {
		return p, err
	}
	if p.form, p.version, p.schema, err = s.Forms.Version(t, id); err != nil {
		return p, err
	}
	active, err := t.ProjectActive(p.form.Project)
	if err != nil {
		return p, err
	}
	may, err := s.Forms.MayFill(t, r.who, p.form)
	switch {
	case err != nil:
		return p, err
	case !active || !may:
		return p, errMayNot
	}
	return p, nil
}

// objection says why a person has to look at a record before it counts, apart from what package data finds. Such an
// app cannot seal. It no longer gets a form once that is end-to-end encrypted, but records from before may still be
// on the phone. Here they are as safe as they can be by now: they have crossed the server.
func objection(f store.Form) string {
	if f.Encryption.Mode == forms.ModeE2EE {
		return reasonNotSealed
	}
	return ""
}

// takes reports whether a form still takes this record. A closed one takes only what belongs to a record that is
// here already, or that record would stay without its files for ever.
func takes(t *store.Tx, f store.Form, instance, account string) error {
	if f.Status != forms.StatusClosed {
		return nil
	}
	have, err := t.RevisionsByInstance(f.ID, instance)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(have, func(r store.SubmissionRevision) bool { return r.Account == account }) {
		return errClosed
	}
	return nil
}

// skipField passes over a part that is no file. Apps say there, for example, that more requests will follow
// (*isIncomplete*). The record names its files, so the server sees for itself which are missing.
func (u *upload) skipField(name string, p io.Reader) error {
	if len(u.fields) >= maxFields {
		return errNoRecord
	}
	u.fields = append(u.fields, name)
	n, err := io.Copy(io.Discard, io.LimitReader(p, maxField+1))
	if err == nil && n > maxField {
		err = errNoRecord
	}
	return err
}

// readFile puts a file into the file store.
func (s *Server) readFile(r *request, u *upload, p *multipart.Part) error {
	f := data.File{Name: spelling.Kept(p.FileName()), Type: mediaType(p.Header.Get("Content-Type"))}
	if u.record != nil {
		// Checked before taking in the content: there may be a lot of it.
		var n int
		if f.Name, n = nameIn(u.record, f.Name); n > 1 {
			return errWhich
		}
	}
	if err := checkFiles(append(slices.Clone(u.files), f)); err != nil {
		return err
	}
	var err error
	if f.SHA, f.Size, err = s.Site.StoreFile(r.Context(), p, s.Site.Settings().Policy.MaxFileBytes); err != nil {
		return err
	}
	u.files = append(u.files, f)
	return nil
}

func checkFiles(files []data.File) error {
	err := data.CheckFiles(files)
	switch {
	case errors.Is(err, data.ErrTooMany):
		return errTooMany
	case err != nil:
		return errNoRecord
	}
	return nil
}

// nameIn returns the name that a record has for a file, and how many of its names fit. Apps and the systems of
// phones do not agree on how a letter such as য় is put together, nor whether IMG.JPG is another file than img.jpg.
// So where no name is exactly the same, one that looks the same will do, if there is only one.
//
// An app sends everything that lies with a record, also what was left over when a question went out of use. So a
// file that no answer names is kept with the record, under the name it came with. Were it refused, the record could
// never be sent; were it passed over, the app would delete the only copy.
func nameIn(rec *xform.Record, file string) (name string, fits int) {
	if slices.Contains(rec.Files, file) {
		return file, 1
	}
	name = file
	for _, f := range rec.Files {
		if strings.EqualFold(spelling.Kept(f), spelling.Kept(file)) {
			name, fits = f, fits+1
		}
	}
	return name, fits
}

func mediaType(said string) string {
	t, _, err := mime.ParseMediaType(said)
	if err != nil || len(t) > 100 {
		return "application/octet-stream"
	}
	return t
}

// keep stores a record that has arrived whole. An app that hangs up now must find the work done when it asks
// again.
func (s *Server) keep(r *request, u upload) (a answer, err error) {
	leave, err := s.turn(r)
	if err != nil {
		return a, err
	}
	defer leave()
	rec, err := u.schema.Read(u.xml)
	if err != nil {
		return a, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), keepTime)
	defer cancel()
	var out data.Outcome
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		// Everything is looked at again: a long upload leaves time for the access to end, a role to be taken away
		// and the form to be closed.
		if !s.Site.Settings().Outside.SurveyApps {
			return errOff
		}
		app, err := t.SurveyApp(r.app.ID)
		if err != nil {
			return err
		}
		now := *r
		if now.who, err = s.principal(t, app); err != nil {
			return err
		}
		p, err := s.formOf(t, &now, rec.FormID, rec.Version)
		if err != nil {
			return err
		}
		if p.version.ID != u.version {
			return errBusy // the form was deleted and made anew in the meantime
		}
		if err := takes(t, p.form, rec.Instance, app.Account); err != nil {
			return err
		}
		out, err = s.Records.Receive(t, now.who, data.Incoming{
			Form: p.form, Version: p.version, Schema: p.schema, Instance: rec.Instance, Replaces: rec.Replaces,
			XML: u.xml, Record: rec, Files: u.files, Source: "openrosa", Account: app.Account, Device: app.ID,
			CompletedAt: endOf(p.schema, rec, s.Site.Clock.Ms()), Quarantine: objection(p.form),
		})
		return err
	})
	switch {
	case errors.Is(err, errEnded):
		return a, s.ask(r, err, false)
	case err != nil:
		return a, err
	case out.Status == data.Rejected && out.Reason == reasonOtherContent:
		return a, errOther
	case out.Status == data.Rejected:
		return a, errUnreadable
	case out.Status == data.Quarantined:
		return saidHeld, nil
	}
	return saidStored, nil
}

const (
	// reasonOtherContent is what package data says about a record whose ID is here with something else.
	reasonOtherContent = "hash_conflict"
	// reasonNotSealed is the same as for a record of our own app (contracts/osp-v1.md, section 5).
	reasonNotSealed = "not_encrypted"
)

// endOf returns when a record was finished, as the form itself notes it, or 0. Forms made with a spreadsheet call
// that question "end"; the app fills it in. A time that cannot be right counts as unknown.
func endOf(schema *xform.Schema, rec *xform.Record, now int64) int64 {
	for _, name := range []string{"end", "endtime", "end_time"} {
		f, ok := schema.Field(name)
		said, text := rec.Data[name].(string)
		if !ok || !text || !f.Meta || f.Type != "dateTime" {
			continue
		}
		at, err := time.Parse(time.RFC3339, said)
		if ms := at.UnixMilli(); err == nil && ms > 0 && ms <= now {
			return ms
		}
	}
	return 0
}

// source is the body of a request. It remembers whether reading it failed, to tell an app that broke off from a
// server in trouble, and limits how long the lines before a part may be.
type source struct {
	r   io.Reader
	err error
	// header is how much may still be read before the next part begins, or -1 within a part.
	header int
	// last is the end of what was read, lastKept bytes at least.
	last []byte
}

// lastKept is more than a multipart.Reader reads ahead, so that the line which ends a request is still there.
const lastKept = 8 << 10

var errHeader = errors.New("the lines before a part are too long")

func (s *source) Read(p []byte) (int, error) {
	if s.header == 0 {
		s.err = errHeader
		return 0, s.err
	}
	if s.header > 0 {
		p = p[:min(len(p), s.header)]
	}
	n, err := s.r.Read(p)
	if s.header > 0 {
		s.header -= n
	}
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	if s.last = append(s.last, p[:n]...); len(s.last) > 8*lastKept {
		s.last = append(s.last[:0], s.last[len(s.last)-lastKept:]...)
	}
	return n, err
}

// nextPart goes on to the next part. What is left of the last one is read first, so that it does not count as
// lines before the next.
func (s *source) nextPart(parts *multipart.Reader) (*multipart.Part, error) {
	s.header = maxHeader
	p, err := parts.NextPart()
	s.header = -1
	if err != nil && !errors.Is(err, io.EOF) {
		err = s.orFault(errBroken)
	}
	return p, err
}

// orFault returns what really went wrong: err, or that the body could not be read.
func (s *source) orFault(err error) error {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(s.err, &tooBig):
		return errTooLarge
	case errors.Is(s.err, errHeader):
		return errNoRecord
	case s.err != nil, errors.Is(err, io.ErrUnexpectedEOF), strings.HasPrefix(err.Error(), "multipart:"):
		return errBroken
	}
	return err
}
