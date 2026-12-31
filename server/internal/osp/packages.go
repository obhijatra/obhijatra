// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

const (
	maxSend     = 2 << 20
	maxPackages = 50
	maxInline   = 512 << 10
	// maxOpen is how many packages of one device may wait for their files.
	maxOpen = 5000
	// maxHeld is how many bytes of its unfinished packages the server keeps for a device, and maxHeldLate
	// for one that was cut off and hands in what it had finished; see mayHold.
	maxHeld     = 10 << 30
	maxHeldLate = 1 << 30
)

type sendIn struct {
	Packages []struct {
		Manifest string `json:"manifest"`
		Content  string `json:"content"`
	} `json:"packages"`
}

type sendOut struct {
	Results []result `json:"results"`
}

// result is the state of one package: complete (the receipt says how it ended), incomplete (some
// files are missing) or failed (nothing is wrong with it, but the server could not deal with it now).
type result struct {
	Package string    `json:"package"`
	State   string    `json:"state"`
	Receipt string    `json:"receipt,omitempty"`
	Missing []missing `json:"missing,omitempty"`
	Code    string    `json:"code,omitempty"`
}

type missing struct {
	Ref
	Have int64 `json:"have"`
}

// parcel is a package on its way in.
type parcel struct {
	m       Manifest
	message string
	// sha is the hash of the signed message, as crypto.MessageHash makes it.
	sha string
	// known means that the package is in the database.
	known bool
	blobs []store.PackageBlob
	// content is the sealed content when it came along with the manifest.
	content []byte
}

func (p *parcel) key() store.PackageKey { return store.PackageKey{Device: p.m.Device, ID: p.m.Package} }

func (p *parcel) missing() []missing {
	var out []missing
	for _, b := range p.blobs {
		if b.Have < b.Size && !(b.Content && p.content != nil) {
			out = append(out, missing{Ref{b.SHA, b.Size}, b.Have})
		}
	}
	return out
}

// packages takes signed packages, or tells what became of them (contract, section 5).
func (s *Server) packages(r *request) error {
	var in sendIn
	if err := r.json(maxSend, &in); err != nil {
		return err
	}
	if len(in.Packages) == 0 || len(in.Packages) > maxPackages {
		return badJSON("between 1 and 50 packages")
	}
	out := sendOut{Results: []result{}}
	var full error
	for _, p := range in.Packages {
		res, err := s.offer(r, p.Manifest, p.Content)
		if errors.Is(err, site.ErrFull) {
			full = err
		}
		if err != nil {
			// One package that cannot be dealt with now must not hold up the others.
			x := problemFor(err)
			if x.Status == http.StatusInternalServerError {
				s.Site.Log.Error("package failed", "device", r.device.ID, "package", res.Package, "error", err)
			}
			res = result{Package: res.Package, State: "failed", Code: x.Code}
		}
		out.Results = append(out.Results, res)
	}
	// With nothing to tell about any of them, the device had better wait than send the rest.
	if full != nil && !slices.ContainsFunc(out.Results, func(x result) bool { return x.State != "failed" }) {
		return full
	}
	return r.reply(out)
}

// offer deals with one package of a request.
func (s *Server) offer(r *request, message, inline string) (result, error) {
	p := parcel{message: message}
	// Something that is no signed message has no hash. Its receipt then names none.
	p.sha, _ = crypto.MessageHash(message)
	if reason, err := s.readManifest(r, &p); reason != "" || err != nil {
		return s.refuse(r, p, reason, err)
	}
	res := result{Package: p.m.Package}
	defer s.locks.lock(p.key())()

	receipt, reason, err := s.look(r, &p)
	if err != nil {
		return res, err
	}
	if reason == reasonConflict {
		return s.refuse(r, p, reason, nil)
	}
	if receipt == "" && reason != "" {
		receipt, err = s.settle(r, p, outcome{reason: reason})
	}
	if receipt != "" || err != nil {
		return result{Package: p.m.Package, State: "complete", Receipt: receipt}, err
	}
	p.takeInline(inline)
	if len(p.missing()) == 0 {
		return s.finish(r, p)
	}
	return s.announce(r, p)
}

// readManifest checks the signature and everything the manifest says about itself.
func (s *Server) readManifest(r *request, p *parcel) (reason string, err error) {
	if len(p.message) > maxManifest {
		p.m = claimed(p.message)
		return reasonTooLarge, nil
	}
	var key crypto.JWK
	if err := json.Unmarshal(r.device.RecordJWK, &key); err != nil {
		return "", err
	}
	var payload json.RawMessage
	if err := crypto.Verify(p.message, crypto.KindPackage, key, &payload); err != nil {
		p.m = claimed(p.message)
		return reasonSignature, nil
	}
	if err := strictJSON(payload, &p.m); err != nil {
		p.m = claimed(p.message)
		return reasonManifest, nil
	}
	switch err := p.m.Check(); {
	case errors.Is(err, errTooLarge):
		return reasonTooLarge, nil
	case err != nil, p.m.Site != s.Site.ID, p.m.Device != r.device.ID, p.m.Account != r.account.ID:
		return reasonManifest, nil
	}
	p.blobs = p.m.blobs()
	return "", nil
}

// claimed is what the answer about an unreadable manifest calls the package. It is used for nothing
// else.
func claimed(message string) Manifest {
	var m struct {
		Package string `json:"package"`
	}
	if unsignedPayload(message, &m) != nil || !id.Valid(m.Package) {
		return Manifest{}
	}
	return Manifest{Package: m.Package}
}

// refuse answers a package that cannot be stored under its own name: nothing about it is certain,
// or the name is taken. Such an answer is made anew each time.
func (s *Server) refuse(r *request, p parcel, reason string, err error) (result, error) {
	out := result{Package: p.m.Package, State: "complete"}
	if err != nil {
		return out, err
	}
	out.Receipt, err = s.receipt(r, p, "rejected", reason)
	return out, err
}

// receipt names the device that asked, so that a refusal given to one device means nothing to another.
func (s *Server) receipt(r *request, p parcel, status, reason string) (string, error) {
	return r.signer().Sign(crypto.KindReceipt, map[string]any{
		"v": 1, "site": s.Site.ID, "device": r.device.ID, "package": p.m.Package, "manifest": p.sha, "status": status, "reason": reason,
		"instance": p.m.Instance, "at": s.Site.Clock.Ms(),
	})
}

// sameReceipt returns the receipt of a finished package, or "". If another key counts for the device by
// now, it signs the same contents once more: a device forgets the old key.
func (r *request) sameReceipt(p store.Package) (string, error) {
	if p.Receipt == "" {
		return "", nil
	}
	if kid, err := crypto.KIDOf(p.Receipt, crypto.KindReceipt); err != nil || kid == r.signer().KID() {
		return p.Receipt, err
	}
	var contents json.RawMessage
	if err := unsignedPayload(p.Receipt, &contents); err != nil {
		return "", err
	}
	return r.signer().Sign(crypto.KindReceipt, contents)
}

// look finds what the server knows of a package. A receipt means it is finished; a reason, that it
// has to be refused.
func (s *Server) look(r *request, p *parcel) (receipt, reason string, err error) {
	var blobs []store.PackageBlob
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		old, err := t.Package(p.key())
		if errors.Is(err, store.ErrNotFound) {
			return s.lookNew(t, r, p, &reason)
		}
		if err != nil {
			return err
		}
		if p.known = true; old.ManifestSHA != p.sha {
			reason = reasonConflict
			return nil
		}
		if receipt, err = r.sameReceipt(old); err != nil {
			return err
		}
		blobs, err = t.PackageBlobs(p.key())
		return err
	})
	if err != nil || receipt != "" || reason != "" || !p.known {
		return receipt, reason, err
	}
	p.blobs = blobs
	return "", "", s.checkParts(r, p)
}

// lookNew checks a package that was not seen before, before any of its files are sent.
func (s *Server) lookNew(t *store.Tx, r *request, p *parcel, reason *string) error {
	if !s.limits.take("package|"+r.device.ID, maxOpen, 2) {
		return errTooFast
	}
	if n, err := t.UnfinishedPackages([]string{r.device.ID}); err != nil {
		return err
	} else if n[r.device.ID] >= maxOpen {
		return errTooManyOpen
	}
	v, err := s.judge(t, r, p.m)
	*reason = v.reject
	return err
}

// verdict is what the form and the person's rights say about a package.
type verdict struct {
	form    store.Form
	version store.FormVersion
	schema  *xform.Schema
	who     authz.Principal
	// reject refuses the package for good; quarantine keeps it for a person to look at.
	reject     string
	quarantine string
}

// judge checks rule 2 of the contract: whether this person may send this record, now or in the past.
// It reads everything again inside t, because rights can change while a long upload runs. The state of
// the form does not matter: any version this server published will do.
func (s *Server) judge(t *store.Tx, r *request, m Manifest) (v verdict, err error) {
	dev, err := t.Device(r.device.ID)
	if err != nil {
		return v, err
	}
	if dev.RefuseRecords {
		return v, unauthorised(reasonRevoked)
	}
	account, who, err := s.principal(t, dev)
	if err != nil {
		return v, err
	}
	v.who = who
	v.form, v.version, v.schema, err = s.Forms.Version(t, m.Version)
	if errors.Is(err, store.ErrNotFound) || err == nil && v.form.ID != m.Form {
		v.reject = reasonForm
		return v, nil
	}
	if err != nil {
		return v, err
	}
	may, err := s.Forms.MayFill(t, v.who, v.form)
	if err != nil {
		return v, err
	}
	if !may {
		// The device's clock is no proof of when a record was made, so having had access at any time
		// counts, and a person decides.
		if had, err := t.HadRole(account.ID, v.form.Project); err != nil || !had {
			v.reject = reasonNotAllowed
			return v, err
		}
	}
	switch {
	case dev.Status != "active":
		v.quarantine = reasonRevoked
	case account.Status != "active":
		v.quarantine = reasonDisabled
	case v.form.Deleted:
		v.quarantine = reasonFormDeleted
	case !may:
		v.quarantine = reasonAccessLost
	}
	return v, nil
}

// principal reads a device's person and their rights as they are inside t.
func (s *Server) principal(t *store.Tx, d store.Device) (store.Account, authz.Principal, error) {
	a, err := t.Account(d.Account)
	if err != nil {
		return a, authz.Principal{}, err
	}
	who, err := t.Principal(a, s.Site.Clock.Ms())
	who.Kind, who.Device = "device", d.ID
	return a, who, err
}

// takeInline uses content sent along with the manifest, if it is what the manifest says. If not,
// the content simply stays missing.
func (p *parcel) takeInline(text string) {
	if text == "" || len(text) > b64.EncodedLen(maxInline) {
		return
	}
	b, err := b64.DecodeString(text)
	if err == nil && int64(len(b)) == p.m.Content.Size && crypto.Hex(b) == p.m.Content.SHA {
		p.content = b
	}
}

// announce saves a package whose files are still to come.
func (s *Server) announce(r *request, p parcel) (result, error) {
	res := result{Package: p.m.Package, State: "incomplete", Missing: p.missing()}
	save := p.content != nil && p.blobs[0].Have < p.blobs[0].Size
	if p.known && !save {
		return res, nil
	}
	if err := s.Site.Room(); err != nil {
		return res, err
	}
	if save {
		err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error { return mayHold(t, r, p.key(), int64(len(p.content))) })
		if err != nil {
			return res, err
		}
		if err := s.writePart(p.key(), p.m.Content.SHA, 0, p.content); err != nil {
			return res, err
		}
	}
	if err := s.step("content saved"); err != nil {
		return res, err
	}
	err := s.Site.DB.Write(r.Context(), func(t *store.Tx) error {
		if !p.known {
			if err := s.create(t, r, p); err != nil {
				return err
			}
		}
		if save {
			return t.SetHave(p.key(), p.m.Content.SHA, p.m.Content.Size, s.Site.Clock.Ms())
		}
		return nil
	})
	return res, err
}

// mayHold checks that a device may send this many bytes more of a package before one is finished. The package
// of which most is here does not count and can always go on. Otherwise a long film would hold up every
// other record, or several of them each other.
func mayHold(t *store.Tx, r *request, pkg store.PackageKey, n int64) error {
	limit := int64(maxHeld)
	if r.cut != "" {
		limit = maxHeldLate
	}
	own, most, all, err := t.BytesHeld(pkg)
	if err == nil && own < most && all-most+n > limit {
		return errTooManyOpen
	}
	return err
}

func (s *Server) create(t *store.Tx, r *request, p parcel) error {
	return t.CreatePackage(store.Package{
		ID: p.m.Package, Device: r.device.ID, Account: r.account.ID, Form: p.m.Form, Instance: p.m.Instance,
		Manifest: p.message, ManifestSHA: p.sha, Seq: p.m.Seq, Prev: p.m.Prev, CreatedAt: s.Site.Clock.Ms(),
	}, p.m.blobs())
}
