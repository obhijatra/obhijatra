// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package data holds the rules about submissions: receiving, reviewing, correcting, finding and
// deleting them.
package data

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Service applies the rules. Service{Site: s} works; New also remembers merged schemas, which
// matters to callers that find and summarise records.
type Service struct {
	Site *site.Site
	// Read reads a record against a version of its form. Nil means (*xform.Schema).Read.
	Read func(*xform.Schema, []byte) (*xform.Record, error)
	// Lists carries out what records ask of shared lists. Nil means entities.Service.
	Lists Lists

	shapes *shapes
}

// Lists changes shared lists; entities.Service does.
type Lists interface {
	Apply(t *store.Tx, project string, changes []xform.EntityChange, from entities.Source) (problems []string, err error)
	Accept(t *store.Tx, submission string, revs []int64) (problems []string, err error)
	AcceptLate(t *store.Tx, submission string, revs []int64, present int64) (problems []string, err error)
	Refuse(t *store.Tx, submission string) error
	Settle(t *store.Tx, submission string, rev int64, lost []int64) error
	Reviewed(t *store.Tx, submission, review string, by authz.Principal) (problems []string, err error)
	Moved(t *store.Tx, from string, rev int64, into string, as int64) error
	Purge(t *store.Tx, submission string) error
}

// New returns a service for a site.
func New(s *site.Site) Service {
	return Service{Site: s, shapes: &shapes{have: map[string]*shapeOf{}}}
}

// Problems a person can do something about. The text is a code; the website has the wording.
var (
	// ErrNewer means the record has changed since the person looked at it.
	ErrNewer = errors.New("record_changed")
	// ErrHeld means the record is held back and must be accepted first.
	ErrHeld = errors.New("record_held")
	// ErrNotHeld means there is nothing to accept or refuse.
	ErrNotHeld = errors.New("record_not_held")
	// ErrNoConflict means there is nothing to settle.
	ErrNoConflict = errors.New("record_no_conflict")
	// ErrSealed means the answers of the record or of its form are end-to-end encrypted.
	ErrSealed = errors.New("record_sealed")
	// ErrLeavesRows means a correction would move the record to rows the person may not see.
	ErrLeavesRows = errors.New("record_leaves_rows")
	// ErrUnreadable means the record does not fit its form.
	ErrUnreadable = errors.New("record_unreadable")
	// The rest is about what the person sent along.
	ErrReason  = errors.New("no reason given")
	ErrText    = errors.New("the text is empty or too long")
	ErrFile    = errors.New("not a name for a file")
	ErrState   = errors.New("not a state of a review")
	ErrTooMany = errors.New("too many at once")
)

const (
	// MaxBulk is how many records one request may change.
	MaxBulk = 1000
	noteMax = 2000

	reviewReceived  = "received"
	reviewHasIssues = "has_issues"
	reviewApproved  = "approved"
	reviewRejected  = "rejected"

	modeSealed = "sealed"
	modeE2EE   = "e2ee"
)

// Kinds of event in a record's history.
const (
	eventReceived  = "received"
	eventEdited    = "edited"
	eventConflict  = "conflict"
	eventCorrected = "corrected"
	eventReviewed  = "reviewed"
	eventComment   = "comment"
	eventSettled   = "settled"
	eventAccepted  = "accepted"
	eventRefused   = "refused"
	eventDeleted   = "deleted"
	eventRestored  = "restored"
	eventLists     = "list_problems"
)

func (s Service) read(schema *xform.Schema, xml []byte) (*xform.Record, error) {
	if s.Read != nil {
		return s.Read(schema, xml)
	}
	return schema.Read(xml)
}

func (s Service) lists() Lists {
	if s.Lists != nil {
		return s.Lists
	}
	return entities.Service{Site: s.Site}
}

// apply hands the changes to shared lists of a revision that has just been stored to the lists. With waits
// they are only kept there, until a person has decided about the record or the revision.
func (s Service) apply(t *store.Tx, sub store.Submission, r store.SubmissionRevision, changes []xform.EntityChange, waits bool) error {
	problems, err := s.lists().Apply(t, sub.Project, changes,
		entities.Source{Submission: sub.ID, Rev: r.Rev, Account: r.Account, Device: r.Device, At: r.CreatedAt, Waits: waits})
	return s.noteLists(t, sub.ID, r.Account, problems, err, r.CreatedAt)
}

// changes are what a record asks of shared lists. A record that does not fit its manifest is held back
// with nothing in it; what it asks is then only in the XML, and must wait with it.
func (s Service) changes(in Incoming) []xform.EntityChange {
	if in.held() != "" && in.XML != nil && in.Schema != nil {
		if rec, err := s.read(in.Schema, in.XML); err == nil {
			return rec.Entities
		}
	}
	if in.Record == nil {
		return nil
	}
	return in.Record.Entities
}

// noteLists keeps in a record's history what did not work in shared lists.
func (s Service) noteLists(t *store.Tx, submission, account string, problems []string, err error, now int64) error {
	if err != nil || len(problems) == 0 {
		return err
	}
	return s.event(t, submission, eventLists, account, map[string]any{"problems": problems}, now)
}

func (s Service) event(t *store.Tx, submission, kind, account string, data map[string]any, now int64) error {
	if data == nil {
		data = map[string]any{}
	}
	if err := t.AddSubmissionEvent(store.SubmissionEvent{ID: id.New(), Submission: submission, Kind: kind, Account: account, Data: json.RawMessage(store.JSON(data)), At: now}); err != nil {
		return err
	}
	rev, _ := data["rev"].(int64)
	return s.tell(t, submission, told[kind], rev, now)
}

// schema returns the stored schema of one version of a form.
func (s Service) schema(t *store.Tx, form, version string) (*xform.Schema, error) {
	raw, err := t.SubmissionSchema(form, version)
	if err != nil {
		return nil, err
	}
	out := &xform.Schema{}
	return out, json.Unmarshal(raw, out)
}

func formSettings(f store.Form) (forms.Settings, error) {
	var st forms.Settings
	if len(f.Settings) == 0 {
		return st, nil
	}
	return st, json.Unmarshal(f.Settings, &st)
}

// shorten cuts text to at most n characters.
func shorten(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
