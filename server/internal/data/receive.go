// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// File is an attachment of a record. Its content is already in the file store.
type File struct {
	Name string
	Type string
	Size int64
	SHA  string
}

// Incoming is a record that has been checked as far as its carrier can: signature, hashes, sealing.
type Incoming struct {
	Form    store.Form
	Version store.FormVersion
	Schema  *xform.Schema
	// Instance and Replaces come from the signed manifest and must equal those in Record.
	Instance string
	Replaces string
	// XML is the original record; Record is what was read from it. For end-to-end encrypted records
	// Record is nil and Content holds the sealed bytes as received.
	XML     []byte
	Record  *xform.Record
	Content []byte
	Files   []File
	// Earlier are files that an edit names without bringing them again.
	Earlier []EarlierFile
	Source  string // device, web, public, openrosa, import
	Account string
	// Device is the phone that sent it: a device of ours, or the access of one with another survey app
	// (store.SurveyApp). Changes to shared lists get the rights of a device from it.
	Device  string
	Package string
	Link    string
	// Quarantine is a reason, found by the carrier, why a person must look at the record first.
	Quarantine string
	// CompletedAt is when the record was finalised, 0 if unknown.
	CompletedAt int64

	// late means that a correction of this record counts already. What the record asks of shared lists waits
	// until the two are one; see join.
	late bool
}

// EarlierFile is a file that an earlier revision of the record already brought. From is the instance
// ID of that revision; name and hash say which file it is.
type EarlierFile struct {
	File
	From string
}

// Outcome is what the receipt will say (contracts/osp-v1.md, section 5).
type Outcome struct {
	Status string // accepted, duplicate, quarantined, rejected
	// Reason says why, for every status but a plain accepted or duplicate.
	Reason     string
	Submission string
	Rev        int64
}

// Outcome statuses.
const (
	Accepted    = "accepted"
	Duplicate   = "duplicate"
	Quarantined = "quarantined"
	Rejected    = "rejected"
)

// Reasons this package adds to those of the carrier.
const (
	// ReasonConflict: accepted, but someone else changed the record first; a person must choose.
	ReasonConflict = "conflict"
	// ReasonDeleted: the record was deleted here for good and is not stored again.
	ReasonDeleted = "deleted"
	// ReasonMismatch: the record names another instance than its signed manifest.
	ReasonMismatch = "manifest_mismatch"
	// ReasonUnreadable: the record could not be read with its form.
	ReasonUnreadable = "unreadable"
	// ReasonNotAllowed: this person may not change the record that this one replaces.
	ReasonNotAllowed = "edit_not_allowed"
	// ReasonInBin: the record that this one replaces is in the bin.
	ReasonInBin = "record_deleted"
	// ReasonNoOriginal: the record that this one replaces is not here. Once it arrives, join makes one
	// record of the two.
	ReasonNoOriginal = "original_missing"
	// ReasonTooMany: the record that this one replaces came, but too many edits had waited for it.
	ReasonTooMany = "too_many_edits"
	// ReasonNoFile: a file that an earlier revision should have is not here.
	ReasonNoFile = "file_missing"
	// ReasonSameInstance: another record has this instance ID. It came from somebody else, or one of the
	// two is end-to-end encrypted and the server cannot tell whether they say the same.
	ReasonSameInstance = "same_instance"

	reasonHash = "hash_conflict"
	reasonOpen = "cannot_open"

	flagReplaces = "replaces_unknown"
)

const (
	titleMax = 500
	flagsMax = 500
	// MaxFiles is how many files one record may have.
	MaxFiles = 500
)

// Receive stores a record, or finds that it is already here. who is the person whose record it is.
// It returns an error only for faults worth trying again; a refusal is an Outcome.
func (s Service) Receive(t *store.Tx, who authz.Principal, in Incoming) (Outcome, error) {
	if in.Instance == "" || store.CheckIDs(in.Instance, in.Replaces) != nil || CheckFiles(in.allFiles()) != nil {
		return Outcome{Status: Rejected, Reason: reasonOpen}, nil
	}
	if err := t.LockInstance(in.Form.ID, in.Instance); err != nil {
		return Outcome{}, err
	}
	have, err := t.RevisionsByInstance(in.Form.ID, in.Instance)
	if err != nil {
		return Outcome{}, err
	}
	if len(have) > 0 {
		return s.receiveAgain(t, who, in, have)
	}
	if gone, same, err := t.SubmissionPurged(in.Form.ID, in.Instance, in.hash()); err != nil {
		return Outcome{}, err
	} else if same {
		return Outcome{Status: Duplicate, Reason: ReasonDeleted}, nil
	} else if gone && in.Source != SourceLink {
		// These answers were never here, so nobody has decided to delete them. By a link they may be another person's.
		return Outcome{Status: Rejected, Reason: reasonHash}, nil
	}
	now := s.Site.Clock.Ms()
	if err := s.keepFiles(t, in.Files, now); err != nil {
		return Outcome{}, err
	}
	waiting, tooMany, err := waitingFor(t, in)
	if err != nil {
		return Outcome{}, err
	}
	in.late = slices.ContainsFunc(waiting, func(w store.WaitingEdit) bool { return !w.Held })
	out, err := s.receiveFirst(t, who, in, in.revision(now))
	if err != nil {
		return Outcome{}, err
	}
	var edits []string
	for _, w := range waiting {
		if w.ID != out.Submission { // two records that name each other
			edits = append(edits, w.ID)
		}
	}
	if tooMany {
		if err := t.KeepApart(in.Form.ID, in.Instance, append(edits, out.Submission), ReasonNoOriginal, ReasonTooMany, now); err != nil {
			return Outcome{}, err
		}
	}
	s.joinAfter(t, edits)
	return out, nil
}

// receiveFirst stores a record whose instance is not here yet, as a record of its own or as a
// revision of the one it edits.
func (s Service) receiveFirst(t *store.Tx, who authz.Principal, in Incoming, r store.SubmissionRevision) (Outcome, error) {
	if in.Replaces == "" {
		return s.receiveNew(t, who, in, r)
	}
	base, err := s.replaced(t, in.Form, in.Replaces, in.Account)
	if errors.Is(err, store.ErrNotFound) {
		if in.Source == sourceDevice || in.Source == sourceOpenRosa {
			// The phone may still have the original, and may not be allowed to change it.
			if in.held() == "" {
				in.Quarantine = ReasonNoOriginal
			}
		} else {
			r.Flags = addFlag(r.Flags, xform.Flag{Path: "meta/deprecatedID", Code: flagReplaces})
		}
		return s.receiveNew(t, who, in, r)
	}
	if err != nil {
		return Outcome{}, err
	}
	return s.receiveEdit(t, who, in, base, r)
}

// CheckFiles checks names as contracts/crypto-v1.md, section 3 asks, because names become part of
// paths in downloads.
func CheckFiles(files []File) error {
	if len(files) > MaxFiles {
		return ErrTooMany
	}
	seen := map[string]bool{}
	for _, f := range files {
		key := strings.ToLower(f.Name)
		if !validFileName(f.Name) || seen[key] || f.Size < 0 {
			return ErrFile
		}
		seen[key] = true
	}
	return nil
}

func validFileName(n string) bool {
	return n != "" && utf8.ValidString(n) && utf8.RuneCountInString(n) <= 200 && n[0] != '.' && !strings.ContainsAny(n, `/\`) && !strings.ContainsFunc(n, unicode.IsControl)
}

// keepFiles marks the files as used and makes sure that they are really there: a file may have been
// deleted together with another record a moment ago.
func (s Service) keepFiles(t *store.Tx, files []File, now int64) error {
	for _, f := range files {
		if err := t.KeepBlob(f.SHA, f.Size, now); err != nil {
			return err
		}
		if !s.Site.Blobs.Has(f.SHA) {
			return fmt.Errorf("file %s is not in the file store", f.SHA)
		}
	}
	return nil
}

// allFiles are the files the record names, brought along or not.
func (in Incoming) allFiles() []File {
	out := slices.Clone(in.Files)
	for _, f := range in.Earlier {
		out = append(out, f.File)
	}
	return out
}

func (in Incoming) sealed() bool { return in.XML == nil }

func (in Incoming) mode() string {
	if in.sealed() {
		return modeE2EE
	}
	return modeSealed
}

func (in Incoming) content() []byte {
	if in.sealed() {
		return in.Content
	}
	return in.XML
}

// hash is the hash of the content, by which a record is known again.
func (in Incoming) hash() string {
	sum := sha256.Sum256(in.content())
	return hex.EncodeToString(sum[:])
}

// held returns why a person must look at the record before it counts, or "".
func (in Incoming) held() string {
	switch {
	case in.Quarantine != "":
		return in.Quarantine
	case in.sealed():
		return ""
	case in.Record == nil:
		return ReasonUnreadable
	case in.Record.Instance != in.Instance || in.Record.Replaces != in.Replaces:
		return ReasonMismatch
	}
	return ""
}

func (in Incoming) revision(now int64) store.SubmissionRevision {
	r := store.SubmissionRevision{Rev: 1, Form: in.Form.ID, Instance: in.Instance, Replaces: in.Replaces, Version: in.Version.ID, Mode: in.mode(),
		Content: in.content(), ContentSHA: in.hash(), Flags: json.RawMessage(`[]`),
		Source: in.Source, Account: in.Account, Device: in.Device, Package: in.Package, CreatedAt: now}
	if in.Record != nil {
		r.Data = recordData(in.Record)
		r.Flags = json.RawMessage(store.JSON(in.Record.Flags[:min(len(in.Record.Flags), flagsMax)]))
	}
	return r
}

func recordData(r *xform.Record) json.RawMessage {
	if len(r.Data) == 0 {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(store.JSON(r.Data))
}

func addFlag(flags json.RawMessage, f xform.Flag) json.RawMessage {
	var all []xform.Flag
	if err := json.Unmarshal(flags, &all); err != nil {
		all = nil
	}
	return json.RawMessage(store.JSON(append(all, f)))
}

func recordTitle(r *xform.Record) string {
	if r == nil {
		return ""
	}
	// Normalised, because Bangla letters can be typed in two ways that look the same, and people
	// search in titles.
	return shorten(spelling.Kept(strings.Join(strings.Fields(r.Name), " ")), titleMax)
}

func storeFiles(files []File) []store.SubmissionFile {
	out := make([]store.SubmissionFile, len(files))
	for i, f := range files {
		out[i] = store.SubmissionFile(f)
	}
	return out
}

// missing counts the files that a record names and that are not there.
func missing(r *xform.Record, files []File) int64 {
	if r == nil {
		return 0
	}
	n := int64(0)
	for _, name := range r.Files {
		if !slices.ContainsFunc(files, func(f File) bool { return f.Name == name }) {
			n++
		}
	}
	return n
}

func (s Service) receiveNew(t *store.Tx, who authz.Principal, in Incoming, r store.SubmissionRevision) (Outcome, error) {
	now := r.CreatedAt
	sub := store.Submission{ID: id.New(), Project: in.Form.Project, Form: in.Form.ID, Version: in.Version.ID, RootInstance: in.Instance, CurrentInstance: in.Instance,
		Rev: 1, Account: in.Account, Device: in.Device, Link: in.Link, Source: in.Source, Title: recordTitle(in.Record), Data: r.Data,
		Review: reviewReceived, Mode: r.Mode, Quarantine: in.held(), FilesMissing: missing(in.Record, in.Files), CompletedAt: in.CompletedAt, ReceivedAt: now, UpdatedAt: now}
	r.Submission = sub.ID
	if err := t.CreateSubmission(sub); err != nil {
		return Outcome{}, err
	}
	out := Outcome{Status: Accepted, Submission: sub.ID, Rev: 1}
	if sub.Quarantine != "" {
		out.Status, out.Reason = Quarantined, sub.Quarantine
	}
	details := map[string]any{"source": in.Source}
	if out.Reason != "" {
		details["reason"] = out.Reason
	}
	if err := s.addReceived(t, who, in, sub, r, eventReceived, details); err != nil {
		return Outcome{}, err
	}
	if err := s.apply(t, sub, r, s.changes(in), sub.Quarantine != "" || in.late); err != nil {
		return Outcome{}, err
	}
	// The device that sent it has the receipt. The person's other devices hear of it here.
	return out, t.RecordChanged(sub.ID)
}

// addReceived is addRevision for what came from outside, with the files it names and did not bring.
func (s Service) addReceived(t *store.Tx, who authz.Principal, in Incoming, sub store.Submission, r store.SubmissionRevision, kind string, details map[string]any) error {
	if err := s.addRevision(t, who, Origin{}, sub, r, in.Files, kind, details); err != nil {
		return err
	}
	wanted := make([]store.WantedFile, len(in.Earlier))
	for i, f := range in.Earlier {
		wanted[i] = store.WantedFile{SubmissionFile: store.SubmissionFile(f.File), From: f.From}
	}
	return t.AddWantedFiles(sub.ID, r.Rev, wanted)
}

// addRevision stores a revision with its files, and notes in the history and the audit log how it came.
func (s Service) addRevision(t *store.Tx, who authz.Principal, from Origin, sub store.Submission, r store.SubmissionRevision,
	files []File, kind string, details map[string]any) error {
	if err := t.AddRevision(r); err != nil {
		return err
	}
	if err := t.AddSubmissionFiles(sub.ID, r.Rev, storeFiles(files)); err != nil {
		return err
	}
	details["rev"] = r.Rev
	if err := s.event(t, sub.ID, kind, r.Account, details, r.CreatedAt); err != nil {
		return err
	}
	logged := map[string]any{"form": sub.Form, "rev": r.Rev, "source": r.Source}
	if why, ok := details["reason"]; ok && kind != eventCorrected {
		logged["reason"] = why
	}
	return audit.Append(t, r.CreatedAt, who, audit.Event{Action: "submission." + kind, ObjectKind: "submission", ObjectID: sub.ID, Project: sub.Project, Details: logged, IP: from.IP})
}

// replaced returns the record that an edit corrects, locked. If several came with that instance ID, it is
// the one of the person who sent the edit: they cannot have meant another.
func (s Service) replaced(t *store.Tx, form store.Form, instance, account string) (store.SubmissionRow, error) {
	id, err := meant(t, form.ID, instance, account)
	if err != nil {
		return store.SubmissionRow{}, err
	}
	if err := t.LockSubmissions([]string{id}); err != nil {
		return store.SubmissionRow{}, err
	}
	return anyRecord(t, id, form.Project)
}

func meant(t *store.Tx, form, instance, account string) (id string, err error) {
	rs, err := t.RevisionsByInstance(form, instance)
	if err != nil {
		return "", err
	}
	if len(rs) == 0 {
		return "", store.ErrNotFound
	}
	return rs[max(0, slices.IndexFunc(rs, func(r store.SubmissionRevision) bool { return r.Account == account }))].Submission, nil
}

// anyRecord reads a record without looking at anyone's rights.
func anyRecord(t *store.Tx, id, project string) (store.SubmissionRow, error) {
	everything, err := authz.Decide(authz.System, authz.SubmissionRead, project)
	if err != nil {
		return store.SubmissionRow{}, err
	}
	return t.Submission(id, everything)
}

// earlier finds the files that an edit of a record names without bringing them. Those that the named
// revision does not have are lost.
func (s Service) earlier(t *store.Tx, record string, files []EarlierFile, now int64) (found []File, lost []EarlierFile, err error) {
	for _, f := range files {
		from, err := t.RevisionOf(record, f.From)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, nil, err
		}
		var had []store.SubmissionFile
		if err == nil {
			if had, err = t.SubmissionFiles(record, from.Rev); err != nil {
				return nil, nil, err
			}
		}
		i := slices.IndexFunc(had, func(h store.SubmissionFile) bool { return h.Name == f.Name && h.SHA == f.SHA })
		if i < 0 || !s.Site.Blobs.Has(f.SHA) {
			lost = append(lost, f)
			continue
		}
		f.Size = had[i].Size
		if err := s.keepFiles(t, []File{f.File}, now); err != nil {
			return nil, nil, err
		}
		found = append(found, f.File)
	}
	return found, lost, nil
}

// objection returns why an edit may not count before a person has looked at it, or "". held is what was
// found out about the edit itself; sub is the record it changes.
func objection(held string, editor bool, st forms.Settings, sub store.SubmissionRow, lostFiles bool) string {
	switch {
	case held != "":
		return held
	case !editor && !st.AllowEditSent && sub.Review != reviewHasIssues:
		return ReasonNotAllowed
	case sub.DeletedAt != 0:
		return ReasonInBin
	case lostFiles:
		return ReasonNoFile
	}
	return ""
}

// rights says whether a record is this person's own, and whether their role lets them correct it.
func rights(t *store.Tx, who authz.Principal, sub store.SubmissionRow) (own, editor bool, err error) {
	own = sub.Account != "" && sub.Account == who.Account
	editor, err = mayEdit(t, who, sub)
	return own, editor, err
}

func (s Service) receiveEdit(t *store.Tx, who authz.Principal, in Incoming, sub store.SubmissionRow, r store.SubmissionRevision) (Outcome, error) {
	own, editor, err := rights(t, who, sub)
	if err != nil {
		return Outcome{}, err
	}
	if !own && !editor {
		// Someone else's record: keep what was sent, but well away from it.
		if in.Quarantine == "" {
			in.Quarantine = ReasonNotAllowed
		}
		return s.receiveNew(t, who, in, r)
	}
	st, err := formSettings(in.Form)
	if err != nil {
		return Outcome{}, err
	}
	found, lost, err := s.earlier(t, sub.ID, in.Earlier, r.CreatedAt)
	if err != nil {
		return Outcome{}, err
	}
	in.Files, in.Earlier = append(in.Files, found...), lost
	why := objection(in.held(), editor, st, sub, len(lost) > 0)
	if r.Rev, err = t.NextRevision(sub.ID); err != nil {
		return Outcome{}, err
	}
	r.Submission = sub.ID
	out := Outcome{Status: Accepted, Submission: sub.ID, Rev: r.Rev}
	if why != "" || in.Replaces != sub.CurrentInstance {
		// Not lost, but not in use either until a person has chosen.
		out.Reason = ReasonConflict
		if why != "" {
			out.Status, out.Reason = Quarantined, why
		}
		r.Conflict = true
		if err := s.addReceived(t, who, in, sub.Submission, r, eventConflict, map[string]any{"reason": out.Reason}); err != nil {
			return Outcome{}, err
		}
		if err := t.SetConflict(sub.ID, true, r.CreatedAt); err != nil {
			return Outcome{}, err
		}
		if err := s.apply(t, sub.Submission, r, s.changes(in), true); err != nil {
			return Outcome{}, err
		}
		return out, t.RecordChanged(sub.ID)
	}
	if err := s.addReceived(t, who, in, sub.Submission, r, eventEdited, map[string]any{"source": in.Source, "review_was": sub.Review}); err != nil {
		return Outcome{}, err
	}
	if err := s.use(t, sub.Submission, r, in.Record, missing(in.Record, in.Files)); err != nil {
		return Outcome{}, err
	}
	if err := s.apply(t, sub.Submission, r, s.changes(in), sub.Quarantine != "" || in.late); err != nil {
		return Outcome{}, err
	}
	if sub.Quarantine != "" {
		out.Status, out.Reason = Quarantined, sub.Quarantine
	}
	return out, nil
}

// mayEdit reports whether a person may correct this record because of their role.
func mayEdit(t *store.Tx, who authz.Principal, sub store.SubmissionRow) (bool, error) {
	sc, err := authz.Decide(who, authz.SubmissionEdit, sub.Project)
	if err != nil {
		return false, nil //nolint:nilerr // a refusal is the answer
	}
	_, err = t.Submission(sub.ID, sc)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// use makes a stored revision the present state of its record. An earlier verdict was about other
// answers, so the record goes back to "received". Its changes to shared lists are for the caller.
func (s Service) use(t *store.Tx, sub store.Submission, r store.SubmissionRevision, rec *xform.Record, filesMissing int64) error {
	sub.Version, sub.CurrentInstance, sub.Rev, sub.Mode = r.Version, r.Instance, r.Rev, r.Mode
	sub.Title, sub.Data = recordTitle(rec), r.Data
	sub.Review, sub.FilesMissing, sub.UpdatedAt = reviewReceived, filesMissing, r.CreatedAt
	if err := t.SetCurrent(sub); err != nil {
		return err
	}
	return t.RecordChanged(sub.ID)
}

// receiveAgain handles a record whose instance ID is already here. have lists the revisions with it.
func (s Service) receiveAgain(t *store.Tx, who authz.Principal, in Incoming, have []store.SubmissionRevision) (Outcome, error) {
	for _, h := range have {
		if h.ContentSHA != in.hash() {
			continue
		}
		out := Outcome{Status: Duplicate, Submission: h.Submission, Rev: h.Rev}
		if in.sealed() {
			return out, nil // the sealed content names the files
		}
		stored, err := t.SubmissionFiles(h.Submission, h.Rev)
		if err != nil {
			return Outcome{}, err
		}
		if in.Source != sourceDevice {
			return s.receiveLate(t, who, in, h, stored)
		}
		// A device sends a record whole, so its files are part of what must be the same.
		wanted, err := t.WantedFiles(h.Submission, h.Rev)
		if err != nil {
			return Outcome{}, err
		}
		for _, f := range wanted {
			stored = append(stored, f.SubmissionFile)
		}
		if sameFiles(in.allFiles(), stored) {
			return out, nil
		}
	}
	return s.receiveOther(t, who, in, have)
}

// receiveLate handles a record that is here already and may bring files that were not.
func (s Service) receiveLate(t *store.Tx, who authz.Principal, in Incoming, same store.SubmissionRevision, stored []store.SubmissionFile) (Outcome, error) {
	out := Outcome{Status: Duplicate, Submission: same.Submission, Rev: same.Rev}
	var late []File
	for _, f := range in.Files {
		i := slices.IndexFunc(stored, func(x store.SubmissionFile) bool { return strings.EqualFold(x.Name, f.Name) })
		switch {
		case i < 0:
			late = append(late, f)
		case stored[i].SHA != f.SHA:
			return Outcome{Status: Rejected, Reason: reasonHash}, nil
		}
	}
	if in.Record == nil {
		return out, nil
	}
	if in.Source != sourceOpenRosa {
		// Other survey apps send everything that lies with a record, and delete it once it is here. Nobody else
		// sends a file that no answer names.
		late = slices.DeleteFunc(late, func(f File) bool { return !slices.Contains(in.Record.Files, f.Name) })
	}
	switch {
	case len(late) == 0:
		return out, nil
	case same.Account != who.Account:
		// Only whoever sent the record may add to it. Told that everything is here, their app would delete
		// the only copy of these files.
		return Outcome{Status: Rejected, Reason: reasonHash}, nil
	case len(stored)+len(late) > MaxFiles:
		return Outcome{}, ErrTooMany
	}
	return out, s.addLateFiles(t, in, same, stored, late)
}

// sameFiles compares names and contents.
func sameFiles(a []File, b []store.SubmissionFile) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(f File) bool {
		return !slices.ContainsFunc(b, func(x store.SubmissionFile) bool { return x.Name == f.Name && x.SHA == f.SHA })
	})
}

// receiveOther handles a record whose instance ID is here with other content. The same person cannot have
// finished two different records under one ID, so that is refused and their device keeps it. From somebody
// else it is a record of its own, and nobody knows who answers by a link. When one of the two is end-to-end
// encrypted, the server cannot compare them. In all these cases both are kept, and a person looks at them.
func (s Service) receiveOther(t *store.Tx, who authz.Principal, in Incoming, have []store.SubmissionRevision) (Outcome, error) {
	if !in.sealed() && in.Source != SourceLink {
		for _, h := range have {
			if h.Mode != modeE2EE && (in.Source != sourceDevice || h.Account == in.Account) {
				return Outcome{Status: Rejected, Reason: reasonHash}, nil
			}
		}
	}
	now := s.Site.Clock.Ms()
	if err := s.keepFiles(t, in.Files, now); err != nil {
		return Outcome{}, err
	}
	if in.held() == "" {
		in.Quarantine = ReasonSameInstance
	}
	r := in.revision(now)
	r.Duplicate = true
	return s.receiveNew(t, who, in, r)
}

// addLateFiles stores files that arrive after their record, as OpenRosa clients may send them. Somebody at the office
// may have corrected the record in the meantime: what the corrected answers still name belongs to them as well.
func (s Service) addLateFiles(t *store.Tx, in Incoming, have store.SubmissionRevision, stored []store.SubmissionFile, late []File) error {
	now := s.Site.Clock.Ms()
	if err := t.LockSubmissions([]string{have.Submission}); err != nil {
		return err
	}
	if err := s.keepFiles(t, late, now); err != nil {
		return err
	}
	if err := s.addFiles(t, have, in.Record, stored, late, now); err != nil {
		return err
	}
	sub, err := anyRecord(t, have.Submission, in.Form.Project)
	if err != nil {
		return err
	}
	counts := sub.Rev == have.Rev
	if !counts {
		revs, err := t.Revisions(have.Submission, revisionsShown)
		if err != nil {
			return err
		}
		for _, r := range revs {
			if r.Rev <= have.Rev || r.Source != sourceWeb {
				continue // whoever changed the record elsewhere brought the files along
			}
			if r.Data, err = t.RevisionData(r.Submission, r.Rev); err != nil {
				return err
			}
			rec, err := s.reread(t, sub, r)
			if err != nil {
				return err
			}
			if rec == nil {
				continue
			}
			had, err := t.SubmissionFiles(r.Submission, r.Rev)
			if err != nil {
				return err
			}
			wanted := slices.DeleteFunc(slices.Clone(late), func(f File) bool {
				return !slices.Contains(rec.Files, f.Name) || slices.ContainsFunc(had, func(h store.SubmissionFile) bool { return strings.EqualFold(h.Name, f.Name) })
			})
			if len(wanted) == 0 {
				continue
			}
			if err := s.addFiles(t, r, rec, had, wanted, now); err != nil {
				return err
			}
			counts = counts || r.Rev == sub.Rev
		}
	}
	if !counts {
		return nil
	}
	// Who was told of the record could not fetch these files then.
	return s.tell(t, have.Submission, HookChanged, 0, now)
}

// addFiles adds files to a revision that has come without them.
func (s Service) addFiles(t *store.Tx, r store.SubmissionRevision, rec *xform.Record, stored []store.SubmissionFile, late []File, now int64) error {
	if err := t.AddSubmissionFiles(r.Submission, r.Rev, storeFiles(late)); err != nil {
		return err
	}
	all := slices.Clone(late)
	for _, f := range stored {
		all = append(all, File(f))
	}
	return t.SetFilesMissing(r.Submission, r.Rev, missing(rec, all), now)
}
