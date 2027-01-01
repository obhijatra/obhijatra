// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Correction is a new revision of a record, made on the website with the form engine.
type Correction struct {
	// XML is the whole corrected record. It has a new instance ID and names the one it replaces.
	XML []byte
	// Version is the version of the form it was made with; empty means that of the record.
	Version string
	// Reason is kept with the revision. It is required.
	Reason string
	// Keep names files of the present revision that have to be there. Every one that the corrected answers name is
	// kept, also one that arrived after the page was opened. Files are new ones, whose content is already in the
	// file store.
	Keep  []string
	Files []File
}

// CanCorrect reports, as an error, why the person cannot correct a record. Ask before taking in
// large files; Correct asks again.
func (s Service) CanCorrect(ctx context.Context, sc authz.Scope, id string) error {
	return s.Site.DB.Read(ctx, func(t *store.Tx) error {
		_, err := correctable(t, sc, id)
		return err
	})
}

func correctable(t *store.Tx, sc authz.Scope, id string) (store.SubmissionRow, error) {
	if sc.Cap() != authz.SubmissionEdit {
		return store.SubmissionRow{}, authz.ErrDenied
	}
	sub, err := t.Submission(id, sc)
	switch {
	case err != nil:
		return sub, err
	case sub.DeletedAt != 0:
		return sub, store.ErrNotFound
	case sub.Mode == modeE2EE:
		return sub, ErrSealed
	}
	// The answers of a form that is encrypted now do not pass through the server, also not those of a
	// record from before.
	form, err := t.Form(sub.Form)
	if err == nil && form.Encryption.Mode == modeE2EE {
		err = ErrSealed
	}
	return sub, err
}

// Discard removes files that were stored for a correction that did not happen, unless something else
// uses them. They are gone within two days; see site.RemoveFile.
func (s Service) Discard(ctx context.Context, files []File) error {
	var all error
	for _, f := range files {
		_, err := s.Site.RemoveFile(ctx, f.SHA)
		all = errors.Join(all, err)
	}
	return all
}

// Correct stores a correction and returns the number of the new revision.
func (s Service) Correct(ctx context.Context, sc authz.Scope, id string, c Correction, from Origin) (int64, error) {
	c.Reason = strings.TrimSpace(c.Reason)
	if c.Reason == "" {
		return 0, ErrReason
	}
	if utf8.RuneCountInString(c.Reason) > noteMax {
		return 0, ErrText
	}
	var rev int64
	err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		if err := t.LockSubmissions([]string{id}); err != nil {
			return err
		}
		sub, err := correctable(t, sc, id)
		if err != nil {
			return err
		}
		in, err := s.correction(t, sub, c)
		if err != nil {
			return err
		}
		in.Account = sc.Who().Account
		if err := s.keepFiles(t, in.Files, now); err != nil {
			return err
		}
		r := in.revision(now)
		r.Note, r.Submission = c.Reason, id
		if r.Rev, err = t.NextRevision(id); err != nil {
			return err
		}
		rev = r.Rev
		err = s.addRevision(t, sc.Who(), from, sub.Submission, r, in.Files, eventCorrected, map[string]any{"reason": c.Reason, "review_was": sub.Review})
		if errors.Is(err, store.ErrConflict) {
			// The new instance ID is taken.
			return ErrNewer
		}
		if err != nil {
			return err
		}
		if err := s.use(t, sub.Submission, r, in.Record, missing(in.Record, in.Files)); err != nil {
			return err
		}
		if err := s.apply(t, sub.Submission, r, in.Record.Entities, sub.Quarantine != ""); err != nil {
			return err
		}
		if _, err := t.Submission(id, sc); errors.Is(err, store.ErrNotFound) {
			return ErrLeavesRows
		} else if err != nil {
			return err
		}
		return nil
	})
	return rev, err
}

func (s Service) correction(t *store.Tx, sub store.SubmissionRow, c Correction) (Incoming, error) {
	version := sub.Version
	if c.Version != "" && c.Version != version {
		published, err := t.SubmissionVersions(sub.Form)
		if err != nil {
			return Incoming{}, err
		}
		if !slices.ContainsFunc(published, func(v store.FormVersion) bool { return v.ID == c.Version }) {
			return Incoming{}, fmt.Errorf("%w: unknown version", ErrUnreadable)
		}
		version = c.Version
	}
	schema, err := s.schema(t, sub.Form, version)
	if err != nil {
		return Incoming{}, err
	}
	rec, err := s.read(schema, c.XML)
	if err != nil {
		return Incoming{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	switch {
	case rec.Replaces != sub.CurrentInstance:
		return Incoming{}, ErrNewer
	case rec.Instance == "" || store.CheckIDs(rec.Instance) != nil || rec.Instance == rec.Replaces:
		return Incoming{}, fmt.Errorf("%w: instance ID", ErrUnreadable)
	}
	files, err := s.correctedFiles(t, sub, c, rec.Files)
	return Incoming{Form: store.Form{ID: sub.Form, Project: sub.Project}, Version: store.FormVersion{ID: version}, Schema: schema,
		Instance: rec.Instance, Replaces: rec.Replaces, XML: c.XML, Record: rec, Files: files, Source: sourceWeb}, err
}

// correctedFiles collects the files that the corrected record uses.
func (s Service) correctedFiles(t *store.Tx, sub store.SubmissionRow, c Correction, used []string) ([]File, error) {
	files := slices.Clone(c.Files)
	had, err := t.SubmissionFiles(sub.ID, sub.Rev)
	if err != nil {
		return nil, err
	}
	for _, name := range c.Keep {
		i := slices.IndexFunc(had, func(f store.SubmissionFile) bool { return f.Name == name })
		if i < 0 {
			return nil, ErrFile
		}
		files = append(files, File(had[i]))
	}
	for _, f := range had {
		if slices.Contains(used, f.Name) && !slices.ContainsFunc(files, func(x File) bool { return strings.EqualFold(x.Name, f.Name) }) {
			files = append(files, File(f))
		}
	}
	if err := CheckFiles(files); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(files, func(f File) bool { return !slices.Contains(used, f.Name) }), nil
}
