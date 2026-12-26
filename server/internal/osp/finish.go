// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"slices"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// finishTime is how long opening and storing one package may take on the slowest machine.
const finishTime = 15 * time.Minute

// outcome is a package that has been opened: a record to store, or the reason for refusing it.
type outcome struct {
	in     data.Incoming
	reason string
	// files holds the hashes and sizes of what was put into the file store.
	files map[string]int64
}

// finish opens a package that has fully arrived, stores it and returns its receipt. The caller
// holds the package's lock. A device opens one package at a time, so that it cannot keep everyone else
// waiting, and one that took too long is not tried again at once.
func (s *Server) finish(r *request, p parcel) (result, error) {
	res := result{Package: p.m.Package, State: "complete"}
	if wait := s.pauses.left(p.key()); wait > 0 {
		return res, busyFor(wait)
	}
	if err := s.Site.Room(); err != nil {
		return res, err
	}
	unlock, ok := s.locks.lockWhile(r.Context(), store.PackageKey{Device: r.device.ID})
	if !ok {
		return res, errBusy
	}
	defer unlock()
	select {
	case s.work <- struct{}{}:
		defer func() { <-s.work }()
	case <-r.Context().Done():
		return res, errBusy
	}
	// A device that hangs up while a long video is being checked must find the work done when it
	// asks again, or it would never get past it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.finishTime)
	defer cancel()
	r = &request{Request: r.WithContext(ctx), w: r.w, ip: r.ip, claims: r.claims, device: r.device, account: r.account, who: r.who, keys: r.keys}
	res, err := s.openAndStore(r, p)
	if err != nil && ctx.Err() != nil {
		wait := s.pauses.longer(p.key())
		s.Site.Log.Warn("opening a package took too long", "device", r.device.ID, "package", p.m.Package, "next_attempt_in", wait, "error", err)
		return res, busyFor(wait)
	}
	return res, err
}

// openAndStore does the work of finish.
//
// Everything up to the last transaction can be done twice without harm: files are stored under the
// hash of their content. The record, its receipt and the end of the package are one transaction, so
// after a crash at any point the package is either still incomplete, with its files here, or done.
func (s *Server) openAndStore(r *request, p parcel) (result, error) {
	res := result{Package: p.m.Package, State: "complete"}
	out, err := s.unpack(r, p)
	if err == nil && out.reason != "" {
		err = s.doubt(r, &p)
	}
	if errors.Is(err, errPartLost) {
		return result{Package: p.m.Package, State: "incomplete", Missing: p.missing()}, nil
	}
	if err != nil {
		return res, err
	}
	if err := s.step("unpacked"); err != nil {
		return res, err
	}
	if res.Receipt, err = s.settle(r, p, out); err != nil {
		return res, err
	}
	if err := s.step("settled"); err != nil {
		return res, err
	}
	s.removeParts(p)
	return res, nil
}

// doubt looks again at the files of a package that is about to be refused for good. If the disk
// has damaged one, that is not the device's fault, and it is asked to send the file once more.
func (s *Server) doubt(r *request, p *parcel) error {
	lost := false
	for i, b := range p.blobs {
		if b.Have == 0 { // content that came along with the manifest
			continue
		}
		ok, err := s.intact(p.key(), b.SHA)
		if err != nil {
			return err
		}
		if !ok {
			lost = true
			p.blobs[i].Have = 0
			if err := s.setHave(r, p.key(), b.SHA, 0); err != nil {
				return err
			}
		}
	}
	if lost {
		return errPartLost
	}
	return nil
}

// unpack opens and checks a package and puts its files into the file store.
func (s *Server) unpack(r *request, p parcel) (outcome, error) {
	out := outcome{files: map[string]int64{}}
	var v verdict
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		v, err = s.judge(t, r, p.m)
		return err
	})
	if err != nil || v.reject != "" {
		out.reason = v.reject
		return out, err
	}
	out.in = data.Incoming{
		Form: v.form, Version: v.version, Schema: v.schema, Instance: p.m.Instance, Replaces: p.m.Replaces,
		Source: "device", Account: r.account.ID, Device: r.device.ID, Package: p.m.Package, CompletedAt: s.finishedAt(r, p.m.IAT),
	}
	sealed := p.content
	if sealed == nil {
		if sealed, err = os.ReadFile(s.partPath(p.key(), p.m.Content.SHA)); err != nil {
			return out, err
		}
	}
	if p.m.Mode == "e2ee" {
		return out, s.keepSealed(r, p, sealed, &out)
	}
	return out, s.openSealed(r, p, sealed, &out)
}

// keepSealed stores end-to-end encrypted content as it came: only the organisation's key opens it.
// Its files are known by the hash of the sealed file, which the sealed content lists.
func (s *Server) keepSealed(r *request, p parcel, sealed []byte, out *outcome) error {
	out.in.Content = sealed
	if out.in.Form.Encryption.Mode != "e2ee" {
		out.in.Quarantine = reasonMode
	}
	for _, f := range p.m.Files {
		src, err := os.Open(s.partPath(p.key(), f.SHA))
		if err != nil {
			return err
		}
		c := &checked{r: src, sum: sha256.New(), sha: f.SHA, size: f.Size}
		sha, size, err := s.Site.Blobs.Put(r.Context(), c, f.Size)
		err = errors.Join(err, src.Close())
		if c.wrong != "" {
			out.reason = reasonCannotOpen
			return nil
		}
		if err != nil {
			return err
		}
		out.files[sha] = size
		out.in.Files = append(out.in.Files, data.File{Name: sha, Type: anyType, Size: size, SHA: sha})
	}
	return nil
}

// openSealed opens content sealed to this server and checks it against the two contracts.
func (s *Server) openSealed(r *request, p parcel, sealed []byte, out *outcome) error {
	src, err := crypto.Open(bytes.NewReader(sealed), s.Site.Sealers()...)
	if err != nil {
		out.reason = reasonCannotOpen
		return nil //nolint:nilerr // the device is told why in the receipt
	}
	// Opened content is always smaller than the sealed content, so this is bounded too.
	plain, err := io.ReadAll(src)
	if err != nil {
		out.reason = reasonCannotOpen
		return nil //nolint:nilerr // as above
	}
	c, err := ParseContent(plain, p.m.Files)
	if err != nil {
		out.reason = reasonContent
		return nil //nolint:nilerr // as above
	}
	// A file that came along and that the content does not name could be stored nowhere. Saying "accepted"
	// would let the device delete it.
	for _, sent := range p.m.Files {
		if !slices.ContainsFunc(c.Files, func(f ContentFile) bool { return f.Blob == sent.SHA }) {
			out.reason = reasonContent
			return nil
		}
	}
	opened := map[string]ContentFile{}
	for _, f := range c.Files {
		if f.From != "" {
			if p.m.Replaces == "" {
				out.reason = reasonContent
				return nil
			}
			out.in.Earlier = append(out.in.Earlier, data.EarlierFile{File: data.File{Name: f.Name, Type: f.Type, Size: f.Size, SHA: f.SHA}, From: f.From})
			continue
		}
		out.in.Files = append(out.in.Files, data.File{Name: f.Name, Type: f.Type, Size: f.Size, SHA: f.SHA})
		// One file under several names is opened once.
		if one, ok := opened[f.Blob]; ok {
			if one.SHA != f.SHA || one.Size != f.Size {
				out.reason = reasonContent
				return nil
			}
			continue
		}
		if reason, err := s.openFile(r.Context(), p.key(), f); reason != "" || err != nil {
			out.reason = reason
			return err
		}
		opened[f.Blob], out.files[f.SHA] = f, f.Size
		if err := s.step("file stored"); err != nil {
			return err
		}
	}
	return s.readInstance(p.m, []byte(c.Instance), out)
}

// openFile opens one sealed attachment into the file store. The plain bytes go straight from one
// encryption to the other and never to the disk.
func (s *Server) openFile(ctx context.Context, pkg store.PackageKey, f ContentFile) (reason string, err error) {
	file, err := os.Open(s.partPath(pkg, f.Blob))
	if err != nil {
		return "", err
	}
	defer file.Close()
	disk := &watched{r: file}
	plain, err := crypto.Open(disk, s.Site.Sealers()...)
	if disk.err != nil {
		return "", disk.err
	}
	if err != nil {
		return reasonCannotOpen, nil //nolint:nilerr // the device is told why in the receipt
	}
	c := &checked{r: plain, sum: sha256.New(), sha: f.SHA, size: f.Size}
	_, _, err = s.Site.Blobs.Put(ctx, c, f.Size)
	if disk.err != nil {
		return "", disk.err
	}
	if c.wrong != "" {
		return c.wrong, nil
	}
	return "", err
}

// finishedAt is when a record was completed, by the server's clock. A device whose clock is far off
// now had a wrong one then too, most likely, so the same difference is taken off. Nothing is refused
// because of a clock, and a time that cannot be right counts as unknown.
func (s *Server) finishedAt(r *request, iat int64) int64 {
	iat = min(max(iat, -1<<53), 1<<53)
	if skew := s.skew(r); far(skew) {
		iat -= skew
	}
	if iat <= 0 || iat > s.Site.Clock.Ms() {
		return 0
	}
	return iat
}

// readInstance reads the record itself. One that does not fit its form or its manifest is kept, in
// quarantine, with only what the signed manifest says about it.
func (s *Server) readInstance(m Manifest, xml []byte, out *outcome) error {
	in := &out.in
	in.XML = xml
	rec, err := s.readRecord(in.Schema, xml)
	if err != nil && !errors.Is(err, xform.ErrRecord) {
		return err
	}
	if err == nil && rec.FormID == in.Form.XMLFormID && rec.Version == in.Version.Version && rec.Instance == m.Instance && rec.Replaces == m.Replaces {
		in.Record = rec
		if in.Form.Encryption.Mode == "e2ee" {
			in.Quarantine = reasonNotSealed
		}
		return nil
	}
	in.Quarantine = reasonRecord
	in.Record = &xform.Record{FormID: in.Form.XMLFormID, Version: in.Version.Version, Instance: m.Instance, Replaces: m.Replaces, Data: map[string]any{}}
	return nil
}

// settle stores the record, its receipt and the end of the package in one transaction, and returns
// the receipt once that is safely done.
func (s *Server) settle(r *request, p parcel, out outcome) (receipt string, err error) {
	err = s.Site.DB.Write(r.Context(), func(t *store.Tx) error {
		if !p.known {
			if err := s.create(t, r, p); err != nil {
				return err
			}
		}
		end, err := s.store(t, r, p, out)
		if err != nil {
			return err
		}
		if err := s.step("received"); err != nil {
			return err
		}
		if receipt, err = s.receipt(r, p, end.Status, end.Reason); err != nil {
			return err
		}
		state := "complete"
		if end.Status == "rejected" {
			state = "rejected"
		}
		return t.FinishPackage(p.key(), state, receipt, s.Site.Clock.Ms())
	})
	if err != nil {
		return "", err
	}
	return receipt, nil
}

func (s *Server) store(t *store.Tx, r *request, p parcel, out outcome) (data.Outcome, error) {
	// Noted also when the package is refused: only files that are noted can be cleared away.
	if err := t.NoteBlobs(out.files, s.Site.Clock.Ms()); err != nil {
		return data.Outcome{}, err
	}
	if out.reason != "" {
		return data.Outcome{Status: "rejected", Reason: out.reason}, nil
	}
	// The rights are looked at again here: they can have changed while a long upload was opened.
	v, err := s.judge(t, r, p.m)
	if err != nil {
		return data.Outcome{}, err
	}
	if v.reject != "" {
		return data.Outcome{Status: "rejected", Reason: v.reject}, nil
	}
	if out.in.Quarantine == "" {
		out.in.Quarantine = v.quarantine
	}
	end, err := s.Records.Receive(t, v.who, out.in)
	if err == nil && !slices.Contains([]string{"accepted", "duplicate", "quarantined", "rejected"}, end.Status) {
		err = fmt.Errorf("record was given the unknown status %q", end.Status)
	}
	return end, err
}

// watched remembers a fault of the disk, to tell it from a file that is wrong.
type watched struct {
	r   io.Reader
	err error
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if err != nil && err != io.EOF { //nolint:errorlint // io.Reader returns io.EOF itself
		w.err = err
	}
	return n, err
}

// checked passes a file on and ends with an error unless it has exactly the size and hash
// expected, so that the file store never keeps anything else.
type checked struct {
	r    io.Reader
	sum  hash.Hash
	sha  string
	size int64
	n    int64
	// wrong is the reason for the receipt.
	wrong string
}

var errWrongFile = errors.New("file is not what the sender said")

func (c *checked) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	_, _ = c.sum.Write(p[:n]) // never fails
	switch {
	case err != nil && err != io.EOF: //nolint:errorlint // io.Reader returns io.EOF itself
		c.wrong = reasonCannotOpen
	case c.n > c.size, err != nil && (c.n != c.size || hex.EncodeToString(c.sum.Sum(nil)) != c.sha):
		c.wrong, err = reasonContent, errWrongFile
	}
	return n, err
}
