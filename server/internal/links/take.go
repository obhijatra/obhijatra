// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// This file takes in what strangers send (contracts/public-v1.md, section 5).

const (
	// maxContent is how large the sealed content of a record may be.
	maxContent = 6 << 20
	// workTime is how long one record may take once it is here.
	workTime = 2 * time.Minute
	// waitTime is how long it may wait for its turn.
	waitTime = 10 * time.Second

	reasonMode      = "unexpected_encryption"
	reasonNotSealed = "not_encrypted"
)

// sealedLimit is how large a file of n bytes can be once it is sealed: 16 bytes more for each 64 KiB, and a head
// with a few hundred to a few thousand bytes for each key.
func sealedLimit(n int64) int64 { return n + n/2048 + 256<<10 }

func (s *Service) takeFile(w http.ResponseWriter, r *http.Request, v *visit) error {
	sha := r.PathValue("sha")
	if !blob.ValidHash(sha) {
		return errRecord
	}
	p, err := s.readPass(v, r.Header.Get("Obhijatra-Pass"))
	if err != nil {
		return err
	}
	if err := s.takes(v, p); err != nil {
		return err
	}
	limits := s.limits(v.settings)
	switch {
	case r.ContentLength < 0:
		return problem{Status: http.StatusLengthRequired, Code: "length_needed"}
	case r.ContentLength > sealedLimit(limits.File):
		return errTooLarge
	}
	if err := s.roomLeft(); err != nil {
		return err
	}
	if err := v.room.grow(loadFile); err != nil {
		return err
	}
	// Enough for as many records as may come, with a few photographs each.
	perHour := float64(max(v.settings.PerHour*(10<<20), 2*limits.Record))
	if err := s.fast("bytes|"+v.link.ID+"|"+v.network, perHour, perHour, float64(r.ContentLength)); err != nil {
		return err
	}
	// Whoever hangs up when all of it has arrived finds the file here when they come back.
	ctx := context.WithoutCancel(r.Context())
	in := &arriving{r: r.Body, sum: sha256.New(), head: []byte{}}
	out := receipt{Link: v.link.ID, Sealed: sha, SealedSize: r.ContentLength}
	file, limit := &whole{in: in, sha: sha}, limits.File
	plain, err := crypto.Open(in, s.Site.Sealers()...)
	switch {
	case in.err != nil:
		return cut(in.err)
	case errors.Is(err, crypto.ErrSealed):
		// Sealed to the organisation's own keys. It is kept as it is, under the fingerprint of the sealed file.
		file.r, limit = io.MultiReader(bytes.NewReader(in.head), in), sealedLimit(limit)
	case err != nil:
		return errRecord
	default:
		file.r = plain
	}
	in.head = nil
	out.SHA, out.Size, err = s.Site.StoreFile(ctx, file, limit)
	switch {
	case in.err != nil:
		return cut(in.err)
	case file.broken:
		return errRecord
	case errors.Is(err, blob.ErrTooLarge):
		return errTooLarge
	case err != nil:
		return err
	}
	out.Until = s.Site.Clock.Ms() + receiptLife.Milliseconds()
	return answer(w, struct {
		Receipt string `json:"receipt"`
	}{s.paper("receipt", out)})
}

// arriving is the sealed file as it comes.
type arriving struct {
	r   io.Reader
	sum hash.Hash
	// head keeps what was read so far, for a file that turns out to be sealed to somebody else, until it is nil.
	head []byte
	err  error // of the connection
}

// maxHead is more than the head of any file sealed for as many keys as a form can have.
const maxHead = 256 << 10

func (a *arriving) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	_, _ = a.sum.Write(p[:n]) // never fails
	if a.head != nil {
		if len(a.head)+n > maxHead {
			return 0, errHead
		}
		a.head = append(a.head, p[:n]...)
	}
	if err != nil && err != io.EOF { //nolint:errorlint // io.Reader returns io.EOF itself
		a.err = err
	}
	return n, err
}

var (
	errHead   = errors.New("the head of the sealed file is too long")
	errBroken = errors.New("not the file that the visitor named, or its seal is broken")
)

// whole passes on what is to be stored, and ends with an error unless the sealed file was the one expected and its
// seal is whole. So the file store never keeps anything else.
type whole struct {
	r      io.Reader
	in     *arriving
	sha    string
	broken bool
}

func (w *whole) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if err == nil || w.in.err != nil {
		return n, err
	}
	if err != io.EOF || hex.EncodeToString(w.in.sum.Sum(nil)) != w.sha { //nolint:errorlint // io.Reader returns io.EOF itself
		w.broken = true
		return n, errBroken
	}
	return n, err
}

type recordIn struct {
	Pass        string   `json:"pass"`
	Instance    string   `json:"instance"`
	VersionID   string   `json:"version_id"`
	Mode        string   `json:"mode"`
	Content     string   `json:"content"`
	Files       []string `json:"files"`
	FinishedAgo int64    `json:"finished_ago"`
}

var instanceID = regexp.MustCompile(`^uuid:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func (s *Service) takeRecord(w http.ResponseWriter, r *http.Request, v *visit) error {
	var in recordIn
	if err := body(w, r, v, maxContent/3*4+1<<20, &in); err != nil {
		return err
	}
	p, err := s.readPass(v, in.Pass)
	if err != nil {
		return err
	}
	content, err := b64.DecodeString(in.Content)
	if err != nil || !instanceID.MatchString(in.Instance) || in.Mode != forms.ModeSealed && in.Mode != forms.ModeE2EE {
		return errRecord
	}
	if len(content) > maxContent {
		return errTooLarge
	}
	if len(in.Files) > data.MaxFiles {
		return errRecord
	}
	if err := s.roomLeft(); err != nil {
		return err
	}
	// Opening a record is work, also when it turns out to be here already.
	tries := 4 * float64(v.settings.PerHour)
	if err := s.fast("tries|"+v.link.ID+"|"+v.network, tries, tries, 1); err != nil {
		return err
	}
	select {
	case s.work <- struct{}{}:
		defer func() { <-s.work }()
	case <-time.After(waitTime):
		return errBusy
	case <-r.Context().Done():
		return errBusy
	}
	// Once it is here, whoever hangs up must find it stored when they come back.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), workTime)
	defer cancel()
	receipts, missing := s.receipts(v.link, in.Files)
	if len(missing) > 0 {
		return missing.problem()
	}
	rec, err := s.unpack(ctx, v, in, content, receipts)
	if err != nil {
		return err
	}
	status, err := s.keep(ctx, v, p, rec, receipts)
	if err != nil {
		return err
	}
	return answer(w, struct {
		Status string `json:"status"`
	}{status})
}

// gone are the places of receipts that no longer hold.
type gone []int

func (g gone) problem() error {
	return problem{Status: http.StatusConflict, Code: "files_missing", Files: g}
}

func (s *Service) receipts(l store.PublicLink, papers []string) (out []receipt, missing gone) {
	for i, text := range papers {
		var one receipt
		if !s.readPaper("receipt", text, &one) || one.Link != l.ID {
			missing = append(missing, i)
		}
		out = append(out, one)
	}
	return out, missing
}

// unpack opens a record and checks it.
func (s *Service) unpack(ctx context.Context, v *visit, in recordIn, content []byte, receipts []receipt) (data.Incoming, error) {
	rec := data.Incoming{Instance: in.Instance, Source: "public", Link: v.link.ID, CompletedAt: s.finished(in.FinishedAgo)}
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		rec.Form, rec.Version, rec.Schema, err = s.Forms.Version(t, in.VersionID)
		if errors.Is(err, store.ErrNotFound) || err == nil && rec.Form.ID != v.link.Form {
			return errVersion
		}
		return err
	})
	if err != nil {
		return rec, err
	}
	total, most := int64(0), s.limits(v.settings).Record
	for _, one := range receipts {
		total += one.Size
	}
	if in.Mode == forms.ModeE2EE {
		most = sealedLimit(most) + int64(len(receipts))*maxHead
	}
	if total > most {
		return rec, errTooLarge
	}
	src, err := crypto.Open(bytes.NewReader(content), s.Site.Sealers()...)
	if in.Mode == forms.ModeE2EE {
		if !errors.Is(err, crypto.ErrSealed) {
			return rec, errRecord
		}
		rec.Content = content
		if rec.Form.Encryption.Mode != forms.ModeE2EE {
			rec.Quarantine = reasonMode
		}
		for _, one := range receipts {
			if one.SHA != one.Sealed {
				return rec, errRecord
			}
			rec.Files = append(rec.Files, data.File{Name: one.Sealed, Type: "application/octet-stream", Size: one.Size, SHA: one.SHA})
		}
		return rec, nil
	}
	if err != nil {
		return rec, errRecord
	}
	plain, err := io.ReadAll(src) // never larger than what was sealed
	if err != nil {
		return rec, errRecord
	}
	return rec, s.read(&rec, plain, receipts)
}

// read reads the opened content of a record.
func (s *Service) read(rec *data.Incoming, plain []byte, receipts []receipt) error {
	refs := make([]osp.Ref, len(receipts))
	for i, one := range receipts {
		refs[i] = osp.Ref{SHA: one.Sealed, Size: one.SealedSize}
	}
	c, err := osp.ParseContent(plain, refs)
	if err != nil {
		return errRecord
	}
	for _, f := range c.Files {
		// Nobody who answers by a link corrects a record, so no earlier revision can have brought a file.
		if f.From != "" || !slices.ContainsFunc(receipts, func(one receipt) bool { return one.Sealed == f.Blob && one.SHA == f.SHA && one.Size == f.Size }) {
			return errRecord
		}
		rec.Files = append(rec.Files, data.File{Name: f.Name, Type: f.Type, Size: f.Size, SHA: f.SHA})
	}
	for _, one := range receipts {
		// A file that came and that the content does not name could be stored nowhere.
		if !slices.ContainsFunc(c.Files, func(f osp.ContentFile) bool { return f.Blob == one.Sealed }) {
			return errRecord
		}
	}
	rec.XML = []byte(c.Instance)
	read, err := rec.Schema.Read(rec.XML)
	switch {
	case errors.Is(err, xform.ErrRecord):
		return nil // kept, and a person looks at it: data.ReasonUnreadable
	case err != nil:
		return err
	case read.Replaces != "":
		return errRecord
	case read.FormID != rec.Form.XMLFormID || read.Version != rec.Version.Version:
		rec.Quarantine = data.ReasonMismatch
	case rec.Form.Encryption.Mode == forms.ModeE2EE:
		rec.Quarantine = reasonNotSealed
	}
	rec.Record = read
	return nil
}

// finished is when somebody has finished, by the server's clock, or 0 if what they say cannot be.
func (s *Service) finished(ago int64) int64 {
	if ago < 0 || ago > (10*365*24*time.Hour).Milliseconds() {
		return 0
	}
	return s.Site.Clock.Ms() - ago
}

// keep stores a record, unless it is here already or the link takes nothing more. Everybody else who sends by the
// same link waits meanwhile, so that its limits hold.
func (s *Service) keep(ctx context.Context, v *visit, p pass, rec data.Incoming, receipts []receipt) (status string, err error) {
	sealed := rec.XML
	if sealed == nil {
		sealed = rec.Content
	}
	sum := sha256.Sum256(sealed)
	known := hex.EncodeToString(sum[:])
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.LockPublicLink(v.link.ID); err != nil {
			return err
		}
		if v.link, err = t.PublicLink(v.link.ID); err != nil {
			return err
		}
		if err := s.state(t, v); err != nil {
			return err
		}
		// First, and whatever else has changed since: the page must learn that it can delete its copy.
		if here, err := isHere(t, rec, known); err != nil || here {
			status = data.Duplicate
			return err
		}
		if err := s.mayKeep(t, v, p, rec, receipts); err != nil {
			return err
		}
		out, err := s.Records.Receive(t, principal(v.link), rec)
		if err != nil {
			return err
		}
		if status = out.Status; status == data.Rejected {
			return errRecord
		}
		if status == data.Duplicate {
			return nil
		}
		now := s.Site.Clock.Ms()
		if v.person.ID != "" {
			if err := t.AnswerLinkPerson(v.person.ID, out.Submission, now); err != nil {
				return err
			}
		}
		return t.CountLinkRecord(v.link.ID, now)
	})
	if err != nil {
		return "", err
	}
	if p.Sum != "" && status != data.Duplicate {
		s.spent.Change(p.Sum, func(n *int) { *n++ })
	}
	if status == data.Quarantined {
		status = "held"
	}
	return status, nil
}

func isHere(t *store.Tx, rec data.Incoming, known string) (bool, error) {
	have, err := t.RevisionsByInstance(rec.Form.ID, rec.Instance)
	if err != nil || slices.ContainsFunc(have, func(h store.SubmissionRevision) bool { return h.ContentSHA == known }) {
		return err == nil, err
	}
	gone, same, err := t.SubmissionPurged(rec.Form.ID, rec.Instance, known)
	return gone && same, err
}

// mayKeep says whether a new record may come by this link now.
func (s *Service) mayKeep(t *store.Tx, v *visit, p pass, rec data.Incoming, receipts []receipt) error {
	if err := s.takes(v, p); err != nil {
		return err
	}
	if v.settings.MaxRecords > 0 && v.link.Records >= v.settings.MaxRecords {
		return errFull
	}
	if v.person.ID != "" {
		now, err := t.LinkPerson(v.person.ID)
		if err != nil {
			return err
		}
		if now.AnsweredAt > 0 {
			return errAnswered
		}
	}
	if p.Sum != "" && s.spent.Get(p.Sum) >= perSum {
		return errPass
	}
	var missing gone
	for i, one := range receipts {
		if s.Site.Clock.Ms() > one.Until || !s.Site.Blobs.Has(one.SHA) {
			missing = append(missing, i)
		}
	}
	if len(missing) > 0 {
		return missing.problem()
	}
	most := float64(v.settings.PerHour)
	return s.fast("records|"+v.link.ID+"|"+v.network, most, most, 1)
}
