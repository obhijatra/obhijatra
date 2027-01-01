// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	jsonv2 "encoding/json/v2"
	"errors"
	"hash"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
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

// maxRest is more than any record brings.
const maxRest = 1 << 40

// smallFile is what a file counts at least: each is work, however small it is.
const smallFile = 64 << 10

func (s *Service) takeFile(w http.ResponseWriter, r *http.Request, v *visit) error {
	sha := r.PathValue("sha")
	if !blob.ValidHash(sha) {
		return errRecord
	}
	p, err := s.readPass(v, r)
	if err != nil {
		return err
	}
	if err := s.wants(v, p); err != nil {
		return err
	}
	rest, err := strconv.ParseInt(cmp.Or(r.Header.Get("Obhijatra-Rest"), "0"), 10, 64)
	if err != nil || rest < 0 || rest > maxRest {
		return errRecord
	}
	record, err := recordOf(r, sha) // without a mark it is one of its own
	if err != nil {
		return err
	}
	limits := s.limits(v.settings)
	switch {
	case r.ContentLength < 0:
		return problem{Status: http.StatusLengthRequired, Code: "length_needed"}
	case r.ContentLength > sealedLimit(limits.File):
		return errTooLarge
	}
	memory := s.files.hold(v.link.ID, v.network)
	defer memory.free()
	if err := memory.grow(loadFile); err != nil {
		return err
	}
	// Whoever hangs up when all of it has arrived finds the file here when they come back.
	ctx := context.WithoutCancel(r.Context())
	coming := unusedFile{link: v.link.ID, network: v.network, record: record, sha: sha, size: max(r.ContentLength, smallFile)}
	// Enough for as many records as may come, with a few photographs each.
	pace, perHour := "bytes|"+v.link.ID+"|"+v.network, float64(max(v.settings.PerHour*(10<<20), 2*limits.Record))
	if err := s.fast(pace, perHour, perHour, float64(coming.size)); err != nil {
		return err
	}
	var took, begun, stored bool
	end := func() {
		if begun {
			s.unused.end(coming, took, stored)
		}
	}
	defer end()
	err = s.makeRoom(ctx, limits, func(r room) (gone []unusedFile, ok bool) {
		end()
		took, begun, gone = s.unused.take(coming, rest, r)
		return gone, begun
	})
	if err != nil {
		// Asking is work, and costs as much as a small file.
		s.pace.Give(pace, float64(coming.size-smallFile))
		return err
	}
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
	coming.stored, stored = out.SHA, true
	out.Until = s.Site.Clock.Ms() + receiptLife.Milliseconds()
	return answer(w, struct {
		Receipt string `json:"receipt"`
	}{s.paper("receipt", out)})
}

// roomFor is how much of the disk strangers may take. They have to stop earlier than devices and people with an
// account. Where the server does not look after its disk, a
// small one is assumed.
func (s *Service) roomFor(l limitsOut) room {
	disk := int64(20 << 30)
	if free, known := s.Site.FreeSpace(); known {
		disk = free - s.stopAt()
	}
	return room{disk: disk, record: sealedLimit(l.Record), largest: sealedLimit(max(s.Site.Settings().Policy.MaxFileBytes, maxRecord))}
}

// makeRoom asks for room and deletes what has to make way, until nothing has to any more. The disk tells each time
// how much room there is, because a file that is the same as another one frees nothing.
func (s *Service) makeRoom(ctx context.Context, l limitsOut, ask func(room) (gone []unusedFile, ok bool)) error {
	for range 20 {
		r := s.roomFor(l)
		gone, ok := ask(r)
		switch {
		case !ok && r.disk <= 0:
			return errDisk
		case !ok:
			return errRoom
		case len(gone) == 0:
			return nil
		}
		if err := s.makeWay(ctx, gone); err != nil {
			return err
		}
	}
	return errRoom
}

// makeWay deletes files that had to make way. What cannot be deleted goes back on the account.
func (s *Service) makeWay(ctx context.Context, old []unusedFile) (err error) {
	for _, f := range old {
		if err == nil {
			_, err = s.Site.RemoveFileAfter(ctx, f.stored, unusedLeast)
		}
		if err != nil {
			s.unused.back(f)
		}
	}
	return err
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
	Instance    string   `json:"instance"`
	VersionID   string   `json:"version_id"`
	Mode        string   `json:"mode"`
	Content     string   `json:"content"`
	Files       []string `json:"files"`
	FinishedAgo int64    `json:"finished_ago"`
}

var recordMark = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// recordOf is the mark that the browser has given a record and sends with each of its parts. It is not the ID of the
// record, which a form may make from an answer, so that two people have the same.
func recordOf(r *http.Request, otherwise string) (string, error) {
	mark := r.Header.Get("Obhijatra-Record")
	if mark != "" && !recordMark.MatchString(mark) {
		return "", errRecord
	}
	return cmp.Or(mark, otherwise), nil
}

func (s *Service) takeRecord(w http.ResponseWriter, r *http.Request, v *visit) error {
	p, err := s.readPass(v, r)
	if err != nil {
		return err
	}
	var in recordIn
	if err := body(w, r, v, maxContent/3*4+1<<20, &in); err != nil {
		return err
	}
	content, err := b64.DecodeString(in.Content)
	if err != nil || !osp.InstanceText(in.Instance) || in.Mode != forms.ModeSealed && in.Mode != forms.ModeE2EE {
		return errRecord
	}
	if len(content) > maxContent {
		return errTooLarge
	}
	if len(in.Files) > data.MaxFiles {
		return errRecord
	}
	record, err := recordOf(r, in.Instance)
	if err != nil {
		return err
	}
	err = s.makeRoom(r.Context(), s.limits(v.settings), func(r room) ([]unusedFile, bool) {
		return s.unused.content(v.link.ID, v.network, record, int64(len(content)), r)
	})
	if err != nil {
		return err
	}
	// Opening a record is work, also when it turns out to be here already.
	if err := s.fast("tries|"+v.link.ID+"|"+v.network, v.tries(), v.tries(), 1); err != nil {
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
	rec, plain, err := s.unpack(ctx, v, in, content)
	if err != nil {
		return err
	}
	receipts, missing := s.receipts(v.link, in.Files)
	if len(missing) == 0 {
		if err := s.match(&rec, v, plain, receipts); err != nil {
			return err
		}
	}
	status, err := s.keep(ctx, v, p, rec, receipts, missing)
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

// unpack opens a record as far as this server can: its answers, or only what is sealed if they are for the
// organisation alone. plain is what the seal held.
func (s *Service) unpack(ctx context.Context, v *visit, in recordIn, content []byte) (rec data.Incoming, plain []byte, err error) {
	rec = data.Incoming{Instance: in.Instance, Source: data.SourceLink, Link: v.link.ID, CompletedAt: s.finished(in.FinishedAgo)}
	err = s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		rec.Form, rec.Version, rec.Schema, err = s.Forms.Version(t, in.VersionID)
		if errors.Is(err, store.ErrNotFound) || err == nil && rec.Form.ID != v.link.Form {
			return errVersion
		}
		return err
	})
	if err != nil {
		return rec, nil, err
	}
	src, err := crypto.Open(bytes.NewReader(content), s.Site.Sealers()...)
	if in.Mode == forms.ModeE2EE {
		if !errors.Is(err, crypto.ErrSealed) {
			return rec, nil, errRecord
		}
		rec.Content = content
		return rec, nil, nil
	}
	if err != nil {
		return rec, nil, errRecord
	}
	if plain, err = io.ReadAll(src); err != nil { // never larger than what was sealed
		return rec, nil, errRecord
	}
	var c struct {
		Instance string `json:"instance"`
	}
	if jsonv2.Unmarshal(plain, &c) != nil {
		return rec, nil, errRecord
	}
	rec.XML = []byte(c.Instance)
	return rec, plain, nil
}

// match checks that a record and the files that came for it belong together, and reads the record.
func (s *Service) match(rec *data.Incoming, v *visit, plain []byte, receipts []receipt) error {
	total, most := int64(0), s.limits(v.settings).Record
	for _, one := range receipts {
		total += one.Size
	}
	if rec.Content != nil {
		most = sealedLimit(most) + int64(len(receipts))*maxHead
	}
	if total > most {
		return errTooLarge
	}
	if rec.Content == nil {
		return s.read(rec, plain, receipts)
	}
	if rec.Form.Encryption.Mode != forms.ModeE2EE {
		rec.Quarantine = reasonMode
	}
	for _, one := range receipts {
		if one.SHA != one.Sealed {
			return errRecord
		}
		rec.Files = append(rec.Files, data.File{Name: one.Sealed, Type: "application/octet-stream", Size: one.Size, SHA: one.SHA})
	}
	return nil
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

// keep stores a record, unless it is here already, the link takes nothing more or files are missing. Everybody else
// who sends by the same link waits meanwhile, so that its limits hold.
func (s *Service) keep(ctx context.Context, v *visit, p pass, rec data.Incoming, receipts []receipt, missing gone) (status string, err error) {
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
		// First, and whatever else has changed since: the page must learn that it can delete its copy. It asks
		// without the files when the link takes no more of them (contracts/public-v1.md, section 5).
		if here, err := isHere(t, rec, known); err != nil || here {
			status = data.Duplicate
			return err
		}
		if err := s.mayKeep(t, v, p, receipts, missing); err != nil {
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
		if status == data.Quarantined {
			status = "held"
			if out.Reason == data.ReasonSameInstance {
				// A form may make the ID from an answer, such as a name. Nobody who guesses one learns here whether
				// somebody of that name has answered.
				status = data.Accepted
			}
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
	if status != data.Duplicate { // a record that was here already has taken none of these files
		if p.Sum != "" {
			s.spent.Change(p.Sum, func(n *int) { *n++ })
		}
		for _, one := range receipts {
			s.unused.used(v.link.ID, one.Sealed)
		}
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
func (s *Service) mayKeep(t *store.Tx, v *visit, p pass, receipts []receipt, missing gone) (err error) {
	if v.person.ID != "" {
		if v.person, err = t.LinkPerson(v.person.ID); err != nil {
			return err
		}
	}
	if err := s.wants(v, p); err != nil {
		return err
	}
	if p.Sum != "" && s.spent.Get(p.Sum) >= perSum {
		return errPass
	}
	for i, one := range receipts {
		if slices.Contains(missing, i) {
			continue
		}
		if s.Site.Clock.Ms() > one.Until || !s.Site.Blobs.Has(one.SHA) {
			missing = append(missing, i)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return missing.problem()
	}
	most := float64(v.settings.PerHour)
	return s.fast("records|"+v.link.ID+"|"+v.network, most, most, 1)
}
