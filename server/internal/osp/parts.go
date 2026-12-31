// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Partly received files lie in the file store's folder for incoming files. They hold what the
// device sent, which it sealed, so nothing readable is ever on the disk. How much of a file counts
// is in the database and is noted only after those bytes are safely on the disk.

const maxChunk = 4 << 20

const partPrefix = "part-"

// partPath tells where a partly received file lies. Its name begins with the device, because two devices
// may give their packages the same ID.
func (s *Server) partPath(pkg store.PackageKey, sha string) string {
	return filepath.Join(s.Site.Blobs.Incoming(), partPrefix+pkg.Device+"-"+pkg.ID+"-"+sha)
}

// errPartLost means that a file is shorter on the disk than the database says.
var errPartLost = errors.New("part of a received file is lost")

func (s *Server) writePart(pkg store.PackageKey, sha string, at int64, b []byte) error {
	return s.appendPart(pkg, sha, at, bytes.NewReader(b))
}

// appendPart writes bytes at a place in a file, cuts off anything after them, and waits for the disk.
func (s *Server) appendPart(pkg store.PackageKey, sha string, at int64, src io.Reader) error {
	f, err := os.OpenFile(s.partPath(pkg, sha), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() < at {
		return errPartLost
	}
	// An attempt that broke off can have left bytes that never counted.
	if err := f.Truncate(at); err != nil {
		return err
	}
	if _, err := f.Seek(at, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(f, src); err != nil {
		return err
	}
	return f.Sync()
}

func (s *Server) removeParts(p parcel) {
	for _, b := range p.m.blobs() {
		if err := os.Remove(s.partPath(p.key(), b.SHA)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			// Clean removes it later.
			s.Site.Log.Warn("could not remove a received part", "error", err)
		}
	}
}

// intact reports whether a received file is on the disk with the bytes the manifest names.
func (s *Server) intact(pkg store.PackageKey, sha string) (bool, error) {
	f, err := os.Open(s.partPath(pkg, sha))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == sha, nil
}

// checkParts corrects the database when a received file has gone from the disk, for example after a
// restore. The device then sends it again.
func (s *Server) checkParts(r *request, p *parcel) error {
	for i, b := range p.blobs {
		if b.Have == 0 {
			continue
		}
		st, err := os.Stat(s.partPath(p.key(), b.SHA))
		if err == nil && st.Size() >= b.Have {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := s.setHave(r, p.key(), b.SHA, 0); err != nil {
			return err
		}
		p.blobs[i].Have = 0
	}
	return nil
}

func (s *Server) setHave(r *request, pkg store.PackageKey, sha string, have int64) error {
	return s.Site.DB.Write(r.Context(), func(t *store.Tx) error { return t.SetHave(pkg, sha, have, s.Site.Clock.Ms()) })
}

type uploadOut struct {
	Have    int64  `json:"have"`
	State   string `json:"state"`
	Receipt string `json:"receipt,omitempty"`
}

func wrongOffset(have int64) problem {
	return problem{Status: http.StatusConflict, Code: "wrong_offset", Have: &have}
}

// upload takes the next part of a sealed file (contract, section 5).
func (s *Server) upload(r *request) error {
	pkg, sha := store.PackageKey{Device: r.device.ID, ID: r.PathValue("package")}, r.PathValue("sha")
	if !id.Valid(pkg.ID) || !blob.ValidHash(sha) {
		return store.ErrNotFound
	}
	offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
	if err != nil || offset < 0 {
		return problem{Status: http.StatusBadRequest, Code: "offset_invalid"}
	}
	// A first look, so that bytes for the wrong place need not be sent at all.
	if _, done, err := s.place(r, pkg, sha, offset, max(0, r.ContentLength)); err != nil || done {
		return err
	}
	// The bytes go to a file of their own first. Nobody else waits for a slow connection then, and
	// bytes that do not have the signed hash never touch what is already here.
	tmp, err := os.CreateTemp(s.Site.Blobs.Incoming(), "chunk-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	n, err := r.copyBody(tmp, maxChunk)
	if err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}

	defer s.locks.lock(pkg)()
	b, done, err := s.place(r, pkg, sha, offset, n)
	if err != nil || done {
		return err
	}
	if n > 0 {
		if err := s.add(r, pkg, &b, n, tmp); err != nil {
			return err
		}
	}
	return s.afterUpload(r, pkg, b.Have)
}

// place checks that the server expects n bytes at offset of this file. done means that the package
// is finished and has been answered.
func (s *Server) place(r *request, pkg store.PackageKey, sha string, offset, n int64) (b store.PackageBlob, done bool, err error) {
	var old store.Package
	var blobs []store.PackageBlob
	var most error // why n more bytes are too many for the device
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		if old, err = t.Package(pkg); err != nil {
			return err
		}
		if blobs, err = t.PackageBlobs(pkg); err == nil && old.State == "incomplete" && n > 0 {
			most = mayHold(t, r, pkg, n)
		}
		return err
	})
	if err != nil {
		return b, false, err
	}
	if old.State != "incomplete" {
		err := s.answered(r, old, sha)
		return b, err == nil, err
	}
	i := slices.IndexFunc(blobs, func(b store.PackageBlob) bool { return b.SHA == sha })
	switch {
	case i < 0:
		return b, false, store.ErrNotFound
	case !blobs[i].Content && blobs[i].Size > sealedLimit(s.Site.Settings().Policy.MaxFileBytes):
		// The package stays open: the administrator may raise the limit.
		return b, false, errBodyTooLarge
	case offset != blobs[i].Have:
		return b, false, wrongOffset(blobs[i].Have)
	case n > blobs[i].Size-offset:
		return b, false, problem{Status: http.StatusBadRequest, Code: "too_long", Detail: "more bytes than the manifest says"}
	case most != nil:
		return b, false, most
	}
	return blobs[i], false, s.Site.Room()
}

// sealedLimit turns the administrator's limit, which is about plain files, into one for sealed files.
// The server sees only the sealed size, and gives sealing far more room than it needs, so it never
// refuses a file that the app has let through.
func sealedLimit(plain int64) int64 { return min(plain+1<<20, maxFile) }

// answered replies to an upload for a package that is finished: the answer may have been lost.
func (s *Server) answered(r *request, old store.Package, sha string) error {
	m, err := storedManifest(old)
	if err != nil {
		return err
	}
	receipt, err := r.sameReceipt(old)
	if err != nil {
		return err
	}
	for _, b := range m.blobs() {
		if b.SHA == sha {
			return r.reply(uploadOut{Have: b.Size, State: "complete", Receipt: receipt})
		}
	}
	return store.ErrNotFound
}

// storedManifest reads the manifest of a package whose signature was checked before it was stored.
func storedManifest(p store.Package) (m Manifest, err error) {
	err = unsignedPayload(p.Manifest, &m)
	return m, err
}

// add appends n checked bytes and corrects b.Have. The caller holds the lock.
func (s *Server) add(r *request, pkg store.PackageKey, b *store.PackageBlob, n int64, src io.Reader) error {
	err := s.appendPart(pkg, b.SHA, b.Have, src)
	if errors.Is(err, errPartLost) {
		if err := s.setHave(r, pkg, b.SHA, 0); err != nil {
			return err
		}
		return wrongOffset(0)
	}
	if err != nil {
		return err
	}
	if err := s.step("part written"); err != nil {
		return err
	}
	if b.Have += n; b.Have == b.Size {
		// Read back from the disk, so that a full count always means the right bytes.
		ok, err := s.intact(pkg, b.SHA)
		if err != nil {
			return err
		}
		if !ok {
			b.Have = 0
			if err := os.Remove(s.partPath(pkg, b.SHA)); err != nil {
				return err
			}
		}
	}
	return s.setHave(r, pkg, b.SHA, b.Have)
}

// afterUpload answers an upload, and finishes the package when nothing is missing any more.
func (s *Server) afterUpload(r *request, pkg store.PackageKey, have int64) error {
	p := parcel{known: true}
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		old, err := t.Package(pkg)
		if err != nil {
			return err
		}
		p.message, p.sha = old.Manifest, old.ManifestSHA
		if p.m, err = storedManifest(old); err != nil {
			return err
		}
		p.blobs, err = t.PackageBlobs(pkg)
		return err
	})
	if err != nil {
		return err
	}
	res := result{State: "incomplete"}
	if len(p.missing()) == 0 {
		if res, err = s.finish(r, p); err != nil {
			return err
		}
	}
	return r.reply(uploadOut{Have: have, State: res.State, Receipt: res.Receipt})
}
