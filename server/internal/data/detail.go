// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Record is everything a page about one record shows.
type Record struct {
	store.SubmissionRow
	// Flags are remarks about the present revision.
	Flags []xform.Flag
	Files []store.SubmissionFile
	// MadeWith is what the record was collected with, as the device describes itself; empty without one.
	MadeWith RecordDevice
	// Missing names files that an answer refers to and that have not arrived, and Extra those that came although
	// no answer names them, as other survey apps send them.
	Missing []string
	Extra   []string
	// Revisions and Events are newest first. Older ones than revisionsShown and eventsShown are
	// left out.
	Revisions []Revision
	Events    []store.SubmissionEvent
	// SameInstance are other records that came with an instance ID of this one, as far as the person may
	// read them. Somebody has to compare them.
	SameInstance []string
}

// RecordDevice says what a record was collected with.
type RecordDevice struct {
	Model string `json:"model"`
	OS    string `json:"os"`
	App   string `json:"app"`
}

// Revision is one state of a record and how it differs from the one it replaced.
type Revision struct {
	store.SubmissionRevision
	// Base is the revision the differences are from; 0 for the first.
	Base        int64
	Differences []RecordDifference
	// More is set when there are too many differences to list.
	More bool
	// Kept is what this revision says and shared lists have not taken over, because the record had changed the
	// row before.
	Kept []entities.RecordKept
}

// RecordDifference is one answer that changed. From or To is nil when there was or is none.
type RecordDifference struct {
	// Path is the question; At is the same with the numbers of repeat instances: member[2]/age.
	Path string          `json:"path"`
	At   string          `json:"at"`
	From json.RawMessage `json:"from,omitempty"`
	To   json.RawMessage `json:"to,omitempty"`
}

const (
	revisionsShown   = 50
	eventsShown      = 500
	differencesShown = 300
	// differenceText is how much of a long answer the history shows, and differencesBytes how much of all
	// of them. Whoever needs more opens the revision itself.
	differenceText   = 5_000
	differencesBytes = 2 << 20
)

// nameless takes the names of people out of the history of a record.
func (r *Record) nameless() {
	for i := range r.Revisions {
		r.Revisions[i].AccountName = ""
	}
	for i := range r.Events {
		r.Events[i].AccountName = ""
	}
}

// Get returns one record with its history, files and events.
func (s Service) Get(ctx context.Context, sc authz.Scope, id string) (Record, error) {
	var out Record
	if sc.Cap() != authz.SubmissionRead {
		return out, authz.ErrDenied
	}
	err := s.Site.DB.Read(ctx, func(t *store.Tx) error {
		var err error
		if out.SubmissionRow, err = t.Submission(id, sc); err != nil {
			return err
		}
		if out.Files, err = t.SubmissionFiles(id, out.Rev); err != nil {
			return err
		}
		if out.Events, err = t.SubmissionEvents(id, "", eventsShown); err != nil {
			return err
		}
		others, err := t.SameInstance(id)
		if err != nil {
			return err
		}
		readable, err := t.SubmissionsByID(others, sc)
		if err != nil {
			return err
		}
		out.SameInstance = nil
		for _, o := range readable {
			out.SameInstance = append(out.SameInstance, o.ID)
		}
		sh, err := s.Shape(t, out.Form)
		if err != nil {
			return err
		}
		if out.Revisions, err = sh.revisions(t, id); err != nil {
			return err
		}
		kept, err := entities.Service{Site: s.Site}.PassedOver(t, id, out.Rev)
		if err != nil {
			return err
		}
		for _, k := range kept {
			if i := slices.IndexFunc(out.Revisions, func(r Revision) bool { return r.Rev == k.Revision }); i >= 0 {
				out.Revisions[i].Kept = append(out.Revisions[i].Kept, k)
			}
		}
		if err = s.remarks(t, &out); err != nil {
			return err
		}
		for i, f := range out.Flags {
			if q, ok := sh.FieldIn(out.Version, f.Path); ok {
				out.Flags[i].Path = q.Path
			}
		}
		if !authz.SeesNames(sc.Who(), sc.Project()) {
			out.nameless()
		}
		if out.Data, err = sh.marked(out.Version, out.Data); err != nil {
			return err
		}
		out.MadeWith, err = madeWith(t, out.Submission)
		return err
	})
	return out, err
}

// madeWith says what a phone calls itself. One with another survey app says only which app it has; its name is
// the one that somebody gave it here.
func madeWith(t *store.Tx, sub store.Submission) (out RecordDevice, err error) {
	switch {
	case sub.Device == "":
		return out, nil
	case sub.Source == sourceOpenRosa:
		var a store.SurveyApp
		a, err = t.SurveyApp(sub.Device)
		out = RecordDevice{Model: a.Name, App: a.App}
	default:
		var d store.Device
		d, err = t.Device(sub.Device)
		out = RecordDevice{Model: d.Model, OS: d.OS, App: d.App}
	}
	if errors.Is(err, store.ErrNotFound) {
		err = nil
	}
	return out, err
}

// remarks adds the flags of the present revision, and the files that are missing or too many.
func (s Service) remarks(t *store.Tx, r *Record) error {
	now, err := t.Revision(r.ID, r.Rev)
	if err != nil {
		return err
	}
	r.Flags, r.Missing, r.Extra = []xform.Flag{}, nil, nil
	if err := json.Unmarshal(now.Flags, &r.Flags); err != nil || r.Data == nil || r.FilesMissing == 0 && (r.Source != sourceOpenRosa || len(r.Files) == 0) {
		return err
	}
	schema, err := s.schema(t, r.Form, r.Version)
	if err != nil {
		return err
	}
	m, err := Decode(r.Data)
	if err != nil {
		return err
	}
	named := Merge([]*xform.Schema{schema}).FileNames(m, nil)
	for _, name := range named {
		if !slices.ContainsFunc(r.Files, func(f store.SubmissionFile) bool { return f.Name == name }) {
			r.Missing = append(r.Missing, name)
		}
	}
	for _, f := range r.Files {
		if !slices.Contains(named, f.Name) {
			r.Extra = append(r.Extra, f.Name)
		}
	}
	return nil
}

// FileNames lists the files that the answers name, or only those of some questions.
func (sh *Shape) FileNames(m map[string]any, questions []string) []string {
	var names []string
	for _, f := range sh.Fields {
		if f.Type != "binary" || questions != nil && !slices.Contains(questions, f.Path) {
			continue
		}
		repeats, rest := sh.Repeats(f.Path)
		at, above := []map[string]any{m}, ""
		for _, r := range repeats {
			var below []map[string]any
			for _, i := range at {
				below = append(below, Instances(Walk(i, strings.TrimPrefix(r, above)))...)
			}
			at, above = below, r+"/"
		}
		for _, i := range at {
			if name, ok := Walk(i, rest).(string); ok && name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

// revisions lists the newest revisions with their differences. Never more than two revisions'
// answers are in memory.
func (sh *Shape) revisions(t *store.Tx, id string) ([]Revision, error) {
	rs, err := t.Revisions(id, revisionsShown)
	if err != nil {
		return nil, err
	}
	out := make([]Revision, 0, len(rs))
	left := differencesBytes
	for _, r := range rs {
		v := Revision{SubmissionRevision: r, Differences: []RecordDifference{}}
		if r.Replaces != "" {
			base, err := t.RevisionOf(id, r.Replaces)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			if err == nil {
				v.Base = base.Rev
				ds, err := sh.compare(t, base, r)
				if err != nil {
					return nil, err
				}
				v.Differences, v.More = shown(ds, &left)
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// shown takes as many differences as there is room for, and says whether there are more.
func shown(ds []RecordDifference, left *int) ([]RecordDifference, bool) {
	for i := range ds {
		d := &ds[i]
		d.From, d.To = excerpt(d.From), excerpt(d.To)
		if *left -= len(d.From) + len(d.To); *left < 0 || i == differencesShown {
			return ds[:i], true
		}
	}
	return ds, false
}

func excerpt(answer json.RawMessage) json.RawMessage {
	var text string
	if len(answer) <= differenceText || json.Unmarshal(answer, &text) != nil {
		return answer
	}
	if short := shorten(text, differenceText); short != text {
		return raw(short + "…")
	}
	return answer
}

func (sh *Shape) compare(t *store.Tx, from, to store.SubmissionRevision) ([]RecordDifference, error) {
	var sides [2]map[string]any
	for i, r := range []store.SubmissionRevision{from, to} {
		raw, err := t.RevisionData(r.Submission, r.Rev)
		if err != nil {
			return nil, err
		}
		if raw == nil {
			return []RecordDifference{}, nil
		}
		if sides[i], err = sh.Answers(r.Version, raw); err != nil {
			return nil, err
		}
	}
	ds := slices.DeleteFunc(Differences(sides[0], sides[1]), func(d RecordDifference) bool {
		i, ok := sh.byPath[d.Path]
		return ok && sh.Fields[i].Type == "decimal" && sameDecimal(d.From, d.To)
	})
	slices.SortStableFunc(ds, func(a, b RecordDifference) int { return sh.byPath[a.Path] - sh.byPath[b.Path] })
	return ds, nil
}

// Differences lists the answers that differ, in the order of their names. The IDs in meta always differ and are left out.
func Differences(from, to map[string]any) []RecordDifference {
	out := differ([]RecordDifference{}, "", "", from, to)
	return slices.DeleteFunc(out, func(d RecordDifference) bool { return d.Path == "meta/instanceID" || d.Path == "meta/deprecatedID" })
}

func differ(out []RecordDifference, path, at string, from, to any) []RecordDifference {
	a, aGroup := from.(map[string]any)
	b, bGroup := to.(map[string]any)
	if aGroup && (bGroup || to == nil) || bGroup && from == nil {
		if point(a) || point(b) {
			return unequal(out, path, at, from, to)
		}
		for _, k := range keys(a, b) {
			out = differ(out, under(path, k), under(at, k), a[k], b[k])
		}
		return out
	}
	x, xRepeat := repeat(from)
	y, yRepeat := repeat(to)
	if xRepeat && (yRepeat || to == nil) || yRepeat && from == nil {
		for i := range max(len(x), len(y)) {
			var v, w any
			if i < len(x) {
				v = x[i]
			}
			if i < len(y) {
				w = y[i]
			}
			out = differ(out, path, fmt.Sprintf("%s[%d]", at, i+1), v, w)
		}
		return out
	}
	return unequal(out, path, at, from, to)
}

func unequal(out []RecordDifference, path, at string, from, to any) []RecordDifference {
	if equal(from, to) {
		return out
	}
	return append(out, RecordDifference{Path: path, At: at, From: raw(from), To: raw(to)})
}

// equal reports whether two answers say the same. A form that opens a record again may write 21 as
// 21.0, and nobody has changed anything then.
func equal(a, b any) bool {
	switch a := a.(type) {
	case json.Number:
		b, ok := b.(json.Number)
		return ok && sameNumber(a.String(), b.String())
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, equal)
	case map[string]any:
		b, ok := b.(map[string]any)
		return ok && maps.EqualFunc(a, b, equal)
	}
	return reflect.DeepEqual(a, b)
}

func sameNumber(a, b string) bool {
	// Long texts are no numbers: comparing those would take minutes.
	if a == b || !isNumber(a) || !isNumber(b) {
		return a == b
	}
	x, okA := new(big.Rat).SetString(a)
	y, okB := new(big.Rat).SetString(b)
	return okA && okB && x.Cmp(y) == 0
}

// sameDecimal compares decimal answers, which are stored as text so that no digit is lost.
func sameDecimal(from, to json.RawMessage) bool {
	var a, b string
	return json.Unmarshal(from, &a) == nil && json.Unmarshal(to, &b) == nil && sameNumber(a, b)
}

func raw(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	return json.RawMessage(store.JSON(v))
}

// repeat tells instances of a repeat from an answer with several values or points.
func repeat(v any) ([]any, bool) {
	l, ok := v.([]any)
	if !ok || len(l) == 0 {
		return nil, false
	}
	m, ok := l[0].(map[string]any)
	return l, ok && !point(m)
}

// point reports whether an object is a place, not a group. A group cannot look like this, because
// a place always has both and nothing else but height and accuracy.
func point(m map[string]any) bool {
	_, lat := m["lat"]
	_, lon := m["lon"]
	if !lat || !lon {
		return false
	}
	for k := range m {
		if k != "lat" && k != "lon" && k != "alt" && k != "acc" {
			return false
		}
	}
	return true
}

func keys(a, b map[string]any) []string {
	var out []string
	for k := range a {
		out = append(out, k)
	}
	for k := range b {
		if _, both := a[k]; !both {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func under(path, name string) string {
	if path == "" {
		return name
	}
	return path + "/" + name
}

// GetRevision returns one revision with its answers.
func (s Service) GetRevision(ctx context.Context, sc authz.Scope, id string, rev int64) (store.SubmissionRevision, error) {
	var out store.SubmissionRevision
	err := s.readable(ctx, sc, id, rev, func(t *store.Tx, _ store.SubmissionRow, rev int64) (err error) {
		if out, err = t.Revision(id, rev); err != nil {
			return err
		}
		sh, err := s.Shape(t, out.Form)
		if err != nil {
			return err
		}
		stored, err := t.RevisionData(id, rev)
		if err != nil {
			return err
		}
		out.Data, err = sh.marked(out.Version, stored)
		return err
	})
	return out, err
}

// Original returns a revision exactly as it was received, and whether it is sealed. rev 0 means the
// present one.
func (s Service) Original(ctx context.Context, sc authz.Scope, id string, rev int64) (content []byte, sealed bool, err error) {
	err = s.readable(ctx, sc, id, rev, func(t *store.Tx, _ store.SubmissionRow, rev int64) error {
		r, err := t.Revision(id, rev)
		if err != nil {
			return err
		}
		sealed = r.Mode == modeE2EE
		content, err = t.RevisionContent(id, rev)
		return err
	})
	return content, sealed, err
}

// OpenFile opens a file of a revision. rev 0 means the present one.
func (s Service) OpenFile(ctx context.Context, sc authz.Scope, id string, rev int64, name string) (store.SubmissionFile, *blob.File, error) {
	var file store.SubmissionFile
	err := s.readable(ctx, sc, id, rev, func(t *store.Tx, _ store.SubmissionRow, rev int64) error {
		files, err := t.SubmissionFiles(id, rev)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(files, func(f store.SubmissionFile) bool { return f.Name == name })
		if i < 0 {
			return store.ErrNotFound
		}
		file = files[i]
		return nil
	})
	if err != nil {
		return file, nil, err
	}
	f, err := s.Site.Blobs.Open(file.SHA)
	return file, f, err
}

// readable runs fn if the person may read the record.
func (s Service) readable(ctx context.Context, sc authz.Scope, id string, rev int64, fn func(*store.Tx, store.SubmissionRow, int64) error) error {
	if sc.Cap() != authz.SubmissionRead {
		return authz.ErrDenied
	}
	return s.Site.DB.Read(ctx, func(t *store.Tx) error {
		sub, err := t.Submission(id, sc)
		if err != nil {
			return err
		}
		if rev == 0 {
			rev = sub.Rev
		}
		return fn(t, sub, rev)
	})
}
