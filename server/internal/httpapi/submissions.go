// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // small servers often have no time zones of their own

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/export"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// RecordForm describes the answers that a form's records can hold, over all its versions.
type RecordForm struct {
	Languages       []string        `json:"languages"`
	DefaultLanguage string          `json:"default_language"`
	Fields          []xform.Field   `json:"fields"`
	Versions        []RecordVersion `json:"versions"`
	// Plain has the questions that are a group or a repeat in other versions of the form, by path,
	// with the IDs of the versions in which they are questions. Their paths, here and wherever answers
	// are asked for or given, end with #: who# stands beside the group or repeat who.
	Plain map[string][]string `json:"plain"`
}

// RecordVersion names a published version of a form.
type RecordVersion struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RecordOut is one record. Values holds the answers that a list asked for, by path; in lists long
// text is shortened, and a repeat gives its number of instances.
type RecordOut struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Instance is the ID that the form gave to this state of the record. ID stays the same through corrections.
	Instance string `json:"instance"`
	Revision int64  `json:"revision"`
	// Version is the ID of the version of the form.
	Version string `json:"version"`
	// Account is the ID of the person who sent it and Collector their name, as far as that may be seen.
	Account   string `json:"account"`
	Collector string `json:"collector"`
	Device    string `json:"device"`
	// Link is the ID of the public link by which it came and LinkName its name.
	Link     string `json:"link"`
	LinkName string `json:"link_name"`
	// Source is device, web, public, openrosa or import.
	Source string `json:"source"`
	// Review is received, has_issues, approved or rejected.
	Review string `json:"review"`
	// Quarantine says why the record is held back until a person decides; empty for all others.
	Quarantine string `json:"quarantine"`
	// Conflict means that two corrections were made without knowing of each other.
	Conflict bool `json:"conflict"`
	// Sealed means that the answers are end-to-end encrypted, so the server cannot read them.
	Sealed       bool                       `json:"sealed"`
	Files        int64                      `json:"files"`
	FilesMissing int64                      `json:"files_missing"`
	CompletedAt  int64                      `json:"completed_at"`
	ReceivedAt   int64                      `json:"received_at"`
	UpdatedAt    int64                      `json:"updated_at"`
	DeletedAt    int64                      `json:"deleted_at"`
	Values       map[string]json.RawMessage `json:"values"`
}

// RecordQueryIn asks for one page of a list.
type RecordQueryIn struct {
	Records data.RecordSelection `json:"records"`
	// Sort is the path of a question outside repeats, or @received (which is usual), @completed, @updated,
	// @title, @review or @collector. Desc turns the order round.
	Sort string `json:"sort,omitempty"`
	Desc bool   `json:"desc,omitempty"`
	// Cursor is the one that came with the page before. The page is then of the same order.
	Cursor string `json:"cursor,omitempty"`
	// Limit is how many records there are at most, from 1 to 200; usually 50.
	Limit int `json:"limit,omitempty"`
	// Fields are the paths of the questions whose answers are wanted.
	Fields []string `json:"fields,omitempty"`
	// Count also counts the records that fit; without it total is 0.
	Count bool `json:"count,omitempty"`
}

// RecordPage is one page. Cursor gets the next and is empty at the end. If more is set, there are
// more than total.
type RecordPage struct {
	Rows   []RecordOut `json:"rows"`
	Cursor string      `json:"cursor"`
	Total  int         `json:"total"`
	More   bool        `json:"more"`
}

// RecordPointsIn asks for the places given as answers to one question.
type RecordPointsIn struct {
	Records  data.RecordSelection `json:"records"`
	Question string               `json:"question"`
}

// RecordPoints are places for a map; more is set when there are too many to show.
type RecordPoints struct {
	Points []data.RecordPoint `json:"points"`
	More   bool               `json:"more"`
}

// RecordSummaryIn says what to sum up. Days begin at midnight in TimeZone, for example Asia/Dhaka.
type RecordSummaryIn struct {
	Records      data.RecordSelection `json:"records"`
	Questions    []string             `json:"questions,omitempty"`
	TimeZone     string               `json:"time_zone,omitempty"`
	ByCompletion bool                 `json:"by_completion,omitempty"`
}

// RecordSummary is what charts show.
type RecordSummary struct {
	Total       int64                  `json:"total"`
	Quarantined int                    `json:"quarantined"`
	Conflicts   int                    `json:"conflicts"`
	Days        []data.DayCount        `json:"days"`
	Reviews     map[string]int64       `json:"reviews"`
	Collectors  []data.CollectorCount  `json:"collectors"`
	Questions   []data.QuestionSummary `json:"questions"`
}

// RecordIDsIn names records.
type RecordIDsIn struct {
	IDs []string `json:"ids"`
}

// RecordReviewsIn sets the review state of many records.
type RecordReviewsIn struct {
	IDs []string `json:"ids"`
	// State is received, has_issues, approved or rejected.
	State string `json:"state"`
	Note  string `json:"note,omitempty"`
}

// RecordReviewIn sets the review state of one record. Revision is the one the person looked at.
type RecordReviewIn struct {
	Revision int64 `json:"revision"`
	// State is received, has_issues, approved or rejected.
	State string `json:"state"`
	Note  string `json:"note,omitempty"`
}

// RecordCommentIn adds a comment.
type RecordCommentIn struct {
	Note string `json:"note"`
}

// RecordSettleIn ends a conflict: Revision is the one that counts from now on, Newest the newest
// one the person has seen.
type RecordSettleIn struct {
	Revision int64 `json:"revision"`
	Newest   int64 `json:"newest"`
}

// RecordDecisionIn lets a record that was held back in, or refuses it.
type RecordDecisionIn struct {
	Accept bool   `json:"accept"`
	Note   string `json:"note,omitempty"`
}

// RecordDetail is everything about one record. Data is null when the server cannot read it.
type RecordDetail struct {
	Record  RecordOut       `json:"record"`
	Form    string          `json:"form"`
	Project string          `json:"project"`
	Data    json.RawMessage `json:"data"`
	Flags   []xform.Flag    `json:"flags"`
	// MadeWith describes the device; it is empty for a record from a website.
	MadeWith data.RecordDevice `json:"made_with"`
	Files    []RecordFile      `json:"files"`
	// Missing are the names of files that have not arrived. Extra are those that came with a record from another
	// survey app although no answer names them.
	Missing   []string         `json:"missing"`
	Extra     []string         `json:"extra"`
	Revisions []RecordRevision `json:"revisions"`
	Events    []RecordEvent    `json:"events"`
	// SameInstance are the IDs of other records that came with the same instance ID, for a person to
	// compare. They are the reason "same_instance" of a record that is held back.
	SameInstance []string `json:"same_instance"`
	// LinkPerson is the label of the person whose link it was, for whoever may see them in the shared list.
	LinkPerson string `json:"link_person"`
}

// RecordFile is a file of a record.
type RecordFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// RecordRevision is one state of a record. Differences are from revision Base; Base 0 means that
// there is none.
type RecordRevision struct {
	Revision    int64                   `json:"revision"`
	Base        int64                   `json:"base"`
	Instance    string                  `json:"instance"`
	Version     string                  `json:"version"`
	Source      string                  `json:"source"`
	Account     string                  `json:"account"`
	Name        string                  `json:"name"`
	Note        string                  `json:"note"`
	Conflict    bool                    `json:"conflict"`
	At          int64                   `json:"at"`
	Differences []data.RecordDifference `json:"differences"`
	More        bool                    `json:"more"`
	// Kept are the corrections in this revision that shared lists have not taken over: the record had
	// changed the row before, and the row may have moved on since. Who wants them corrects the row itself.
	Kept []entities.RecordKept `json:"kept"`
}

// RecordRevisionData is a revision with all its answers.
type RecordRevisionData struct {
	Revision int64           `json:"revision"`
	Instance string          `json:"instance"`
	Version  string          `json:"version"`
	Data     json.RawMessage `json:"data"`
}

// RecordEvent is something that happened to a record.
type RecordEvent struct {
	Kind    string          `json:"kind"`
	Account string          `json:"account"`
	Name    string          `json:"name"`
	Data    json.RawMessage `json:"data"`
	At      int64           `json:"at"`
}

// RecordCorrected is the answer to a correction.
type RecordCorrected struct {
	Revision int64 `json:"revision"`
}

// correctionAbout is the first part of a correction.
type correctionAbout struct {
	Reason  string   `json:"reason"`
	Version string   `json:"version"`
	Keep    []string `json:"keep"`
}

const (
	maxCorrectionAbout = 256 << 10
	maxCorrectionXML   = 20 << 20
	maxCorrection      = 2 << 30
)

func init() {
	problemHooks = append(problemHooks, recordProblem)
}

func recordProblem(err error) (Problem, bool) {
	var query data.BadQuery
	var option export.BadOption
	switch {
	case errors.As(err, &query) && query.Part == "cursor":
		// Nobody typed it, so there is no field to correct.
		return Problem{Status: http.StatusBadRequest, Code: "cursor_invalid"}, true
	case errors.As(err, &query):
		return Invalid(query.Part, query.Why), true
	case errors.As(err, &option):
		return Invalid(option.Option, option.Why), true
	case errors.Is(err, data.ErrReason):
		return Invalid("reason", "required"), true
	case errors.Is(err, data.ErrText):
		return Invalid("note", "length"), true
	case errors.Is(err, data.ErrState):
		return Invalid("state", "choice"), true
	case errors.Is(err, data.ErrFile):
		return Invalid("files", "file_name"), true
	case errors.Is(err, data.ErrTooMany):
		return Invalid("ids", "too_many"), true
	case errors.Is(err, data.ErrUnreadable):
		// The reason may quote an answer, so it stays here.
		return Problem{Status: http.StatusUnprocessableEntity, Code: data.ErrUnreadable.Error()}, true
	}
	for _, e := range []error{data.ErrNewer, data.ErrHeld, data.ErrNotHeld, data.ErrNoConflict, data.ErrSealed, data.ErrLeavesRows} {
		if errors.Is(err, e) {
			return Problem{Status: http.StatusConflict, Code: e.Error()}, true
		}
	}
	return Problem{}, false
}

// recordFormProject and recordProject find the project a route is about.
func recordFormProject(t *store.Tx, r *http.Request) (string, error) {
	f, err := t.SubmissionForm(r.PathValue("form"))
	return f.Project, err
}

func recordProject(t *store.Tx, r *http.Request) (string, error) {
	return t.SubmissionProject(r.PathValue("submission"))
}

// recordRoutes adds the routes about submissions and exports.
func (a *API) recordRoutes(records data.Service) {
	a.recordListRoutes(records)
	a.recordBulkRoutes(records)
	a.oneRecordRoutes(records)
	a.recordContentRoutes(records)
	a.exportRoutes(export.Service{Data: records})
}

func (a *API) recordListRoutes(records data.Service) {
	const base = "/api/v1/forms/{form}/submissions"
	read := Project(authz.SubmissionRead, recordFormProject)
	route(a, "GET "+base+"/fields", Project(authz.FormRead, recordFormProject).ForPrograms(Doc{Area: "forms", ID: "getFields",
		About: "The questions of a form with their types and choices, over all its versions. Paths such as visit/age name questions here and everywhere else."}), func(r *Req, _ None) (out RecordForm, err error) {
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			sh, err := records.Shape(t, r.Path("form"))
			if err != nil {
				return err
			}
			out = RecordForm{Languages: list(sh.Languages), DefaultLanguage: sh.DefaultLanguage, Fields: list(sh.Fields), Versions: []RecordVersion{}, Plain: sh.Plain}
			for id, name := range sh.Versions {
				out.Versions = append(out.Versions, RecordVersion{id, name})
			}
			slices.SortFunc(out.Versions, func(a, b RecordVersion) int { return strings.Compare(b.ID, a.ID) })
			return nil
		})
		return out, err
	})
	route(a, "POST "+base+"/query", read.ForPrograms(Doc{Area: "records", ID: "queryRecords",
		About: "One page of the records of a form, in the order in which they arrived if nothing else is asked for. Ask again with the cursor of the answer for the page after it, and with everything else as before. It changes nothing, although it is a POST: conditions can be longer than an address."}), func(r *Req, in RecordQueryIn) (RecordPage, error) {
		p, err := records.List(r.Ctx(), r.Scope, r.Path("form"), data.RecordQuery{RecordSelection: in.Records, Sort: in.Sort, Desc: in.Desc, Cursor: in.Cursor, Limit: in.Limit, Fields: in.Fields, Count: in.Count})
		out := RecordPage{Rows: make([]RecordOut, len(p.Rows)), Cursor: p.Cursor, Total: p.Total, More: p.More}
		for i, row := range p.Rows {
			out.Rows[i] = recordOut(row.SubmissionRow, row.Values)
		}
		return out, err
	})
	route(a, "POST "+base+"/points", read.ForPrograms(Doc{Area: "records", ID: "getPoints",
		About: "The places that were given as answers to one question, for a map. It changes nothing."}), func(r *Req, in RecordPointsIn) (out RecordPoints, err error) {
		out.Points, out.More, err = records.Points(r.Ctx(), r.Scope, r.Path("form"), in.Records, in.Question)
		return out, err
	})
	route(a, "POST "+base+"/summary", Project(authz.SubmissionSummary, recordFormProject).ForPrograms(Doc{Area: "records", ID: "summariseRecords",
		About: "Counts records by day, review state and collector, and sums up the answers to questions. It changes nothing."}), func(r *Req, in RecordSummaryIn) (RecordSummary, error) {
		zone, err := time.LoadLocation(in.TimeZone)
		if err != nil || in.TimeZone == "Local" {
			return RecordSummary{}, Invalid("time_zone", "choice")
		}
		s, err := records.Summarise(r.Ctx(), r.Scope, r.Path("form"), data.SummaryQuery{RecordSelection: in.Records, Questions: in.Questions, Zone: zone, ByCompletion: in.ByCompletion})
		out := RecordSummary{Total: s.Total, Quarantined: s.Quarantined, Conflicts: s.Conflicts, Days: s.Days, Reviews: map[string]int64{}, Collectors: s.Collectors, Questions: s.Questions}
		for _, n := range s.Reviews {
			out.Reviews[n.Key] = n.Count
		}
		return out, err
	})
}

func (a *API) recordBulkRoutes(records data.Service) {
	const base = "POST /api/v1/forms/{form}/submissions"
	remove := Project(authz.SubmissionDelete, recordFormProject)
	route(a, base+"/review", Project(authz.SubmissionReview, recordFormProject).ForPrograms(Doc{Area: "records", ID: "reviewRecords",
		About: "Sets the review state of up to 1,000 records, whatever state they are in. Those that it cannot be set for are named in the answer."}), func(r *Req, in RecordReviewsIn) (data.RecordBulk, error) {
		return records.ReviewMany(r.Ctx(), r.Scope, r.Path("form"), in.IDs, in.State, in.Note, recordOrigin(r))
	})
	route(a, base+"/delete", remove, func(r *Req, in RecordIDsIn) (data.RecordBulk, error) {
		return records.Delete(r.Ctx(), r.Scope, r.Path("form"), in.IDs, recordOrigin(r))
	})
	route(a, base+"/restore", remove, func(r *Req, in RecordIDsIn) (data.RecordBulk, error) {
		return records.Restore(r.Ctx(), r.Scope, r.Path("form"), in.IDs, recordOrigin(r))
	})
	route(a, base+"/purge", remove.Confirmed(), func(r *Req, in RecordIDsIn) (data.RecordBulk, error) {
		return records.Purge(r.Ctx(), r.Scope, r.Path("form"), in.IDs, recordOrigin(r))
	})
}

func (a *API) oneRecordRoutes(records data.Service) {
	const base = "/api/v1/submissions/{submission}"
	read, review := Project(authz.SubmissionRead, recordProject), Project(authz.SubmissionReview, recordProject)
	route(a, "GET "+base, read.ForPrograms(Doc{Area: "records", ID: "getRecord",
		About: "One record with all its answers, files, revisions and events."}), func(r *Req, _ None) (RecordDetail, error) {
		rec, err := records.Get(r.Ctx(), r.Scope, r.Path("submission"))
		out := recordDetail(rec)
		if err != nil || out.Record.Link == "" {
			return out, err
		}
		return out, a.Site.DB.Read(r.Ctx(), func(t *store.Tx) (err error) {
			out.LinkPerson, err = a.Links.Who(t, r.Who, out.Record.Link, out.Record.ID)
			return err
		})
	})
	route(a, "GET "+base+"/revisions/{revision}", read.ForPrograms(Doc{Area: "records", ID: "getRevision",
		About: "All the answers of one revision of a record."}), func(r *Req, _ None) (RecordRevisionData, error) {
		n, err := revisionNumber(r.Path("revision"))
		if err != nil {
			return RecordRevisionData{}, err
		}
		v, err := records.GetRevision(r.Ctx(), r.Scope, r.Path("submission"), n)
		return RecordRevisionData{v.Rev, v.Instance, v.Version, v.Data}, err
	})
	route(a, "POST "+base+"/review", review.ForPrograms(Doc{Area: "records", ID: "reviewRecord",
		About: "Sets the review state of one record: received, has_issues, approved or rejected. Refused with \"record_changed\" if there is a newer revision than the one that was looked at."}), func(r *Req, in RecordReviewIn) (None, error) {
		return None{}, records.Review(r.Ctx(), r.Scope, r.Path("submission"), in.Revision, in.State, in.Note, recordOrigin(r))
	})
	route(a, "POST "+base+"/comments", review, func(r *Req, in RecordCommentIn) (None, error) {
		return None{}, records.Comment(r.Ctx(), r.Scope, r.Path("submission"), in.Note, recordOrigin(r))
	})
	route(a, "POST "+base+"/settle", review, func(r *Req, in RecordSettleIn) (None, error) {
		return None{}, records.Settle(r.Ctx(), r.Scope, r.Path("submission"), in.Revision, in.Newest, recordOrigin(r))
	})
	route(a, "POST "+base+"/decision", review, func(r *Req, in RecordDecisionIn) (None, error) {
		decide := records.Refuse
		if in.Accept {
			decide = records.Accept
		}
		return None{}, decide(r.Ctx(), r.Scope, r.Path("submission"), in.Note, recordOrigin(r))
	})
}

func (a *API) recordContentRoutes(records data.Service) {
	const base = "/api/v1/submissions/{submission}"
	read := Project(authz.SubmissionRead, recordProject)
	revision := []Param{{Name: "revision", Type: "integer", About: "The number of a revision. Without it, the one that counts."}}
	raw(a, "GET "+base+"/xml", read.ForPrograms(Doc{Area: "records", ID: "getRecordXML",
		About: "The record as it was sent. A record that the server cannot read comes as it is, as application/octet-stream.",
		Query: revision, Sends: []string{"application/xml", "application/octet-stream"}}), func(r *Req) error {
		rev, err := revisionNumber(r.query("revision"))
		if err != nil {
			return err
		}
		content, sealed, err := records.Original(r.Ctx(), r.Scope, r.Path("submission"), rev)
		if err != nil {
			return err
		}
		mediaType, ending := "application/xml; charset=utf-8", ".xml"
		if sealed {
			mediaType, ending = "application/octet-stream", ".sealed"
		}
		attachment(r.W, r.Path("submission")+ending, mediaType)
		_, err = r.W.Write(content)
		return err
	})
	raw(a, "GET "+base+"/files/{name}", read.ForPrograms(Doc{Area: "records", ID: "getRecordFile",
		About: "One file of a record, such as a photo. A part of it can be asked for with Range.",
		Query: revision, Sends: []string{"*/*"}, Parts: true}), func(r *Req) error {
		rev, err := revisionNumber(r.query("revision"))
		if err != nil {
			return err
		}
		f, content, err := records.OpenFile(r.Ctx(), r.Scope, r.Path("submission"), rev, r.Path("name"))
		if err != nil {
			return err
		}
		defer func() { _ = content.Close() }()
		serveFile(r, f, content)
		return nil
	})
	raw(a, "POST "+base+"/revisions", Project(authz.SubmissionEdit, recordProject), func(r *Req) error {
		return a.reply(r, func() (any, error) { return a.correct(r, records) })
	})
}

func (a *API) correct(r *Req, records data.Service) (out RecordCorrected, err error) {
	id := r.Path("submission")
	if err := records.CanCorrect(r.Ctx(), r.Scope, id); err != nil {
		return out, err
	}
	c, err := readCorrection(r, records)
	if err == nil {
		if out.Revision, err = records.Correct(r.Ctx(), r.Scope, id, c, recordOrigin(r)); err == nil {
			return out, nil
		}
	}
	if err2 := records.Discard(context.WithoutCancel(r.Ctx()), c.Files); err2 != nil {
		a.Site.Log.Error("files of a refused correction stay on the disk", "error", err2)
	}
	return out, err
}

// revisionNumber reads the number of a revision; nothing means the present one, which is 0.
func revisionNumber(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return 0, Invalid("revision", "number")
	}
	return n, nil
}

// readCorrection reads a multipart form: "about" (JSON: reason, version, keep), "xml", then any
// number of "file" parts. Files go straight to the file store; on an error too, the correction
// names those that are already there.
func readCorrection(r *Req, records data.Service) (data.Correction, error) {
	var c data.Correction
	if err := r.atMost(maxCorrection); err != nil {
		return c, err
	}
	parts, err := r.MultipartReader()
	if err != nil {
		return c, Problem{Status: http.StatusUnsupportedMediaType, Code: "form_needed"}
	}
	about, err := namedPart(parts, "about", maxCorrectionAbout)
	if err != nil {
		return c, err
	}
	var in correctionAbout
	if err := json.Unmarshal(about, &in); err != nil {
		return c, Problem{Status: http.StatusBadRequest, Code: "json_invalid", Detail: err.Error()}
	}
	c.Reason, c.Version, c.Keep = in.Reason, in.Version, in.Keep
	if c.XML, err = namedPart(parts, "xml", maxCorrectionXML); err != nil {
		return c, err
	}
	limit := records.Site.Settings().Policy.MaxFileBytes
	for {
		p, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			// Browsers send nothing after the last part. The end of the body has to be read: see guard.
			_, err := io.Copy(io.Discard, r.Body)
			return c, err
		}
		if err != nil {
			return c, badUpload(err)
		}
		if p.FormName() != "file" {
			return c, Problem{Status: http.StatusBadRequest, Code: "form_invalid"}
		}
		f := data.File{Name: p.FileName(), Type: mediaTypeOf(p.Header.Get("Content-Type"))}
		// Checked before taking in the content: there may be a lot of it.
		if err := data.CheckFiles(append(slices.Clone(c.Files), f)); err != nil {
			return c, err
		}
		if f.SHA, f.Size, err = records.Site.StoreFile(r.Ctx(), p, limit); err != nil {
			return c, badUpload(err)
		}
		c.Files = append(c.Files, f)
	}
}

func namedPart(parts *multipart.Reader, name string, limit int64) ([]byte, error) {
	p, err := parts.NextPart()
	if err != nil {
		return nil, badUpload(err)
	}
	if p.FormName() != name {
		return nil, Problem{Status: http.StatusBadRequest, Code: "form_invalid"}
	}
	b, err := io.ReadAll(io.LimitReader(p, limit+1))
	if err != nil {
		return nil, badUpload(err)
	}
	if int64(len(b)) > limit {
		return nil, Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	return b, nil
}

// badUpload tells a form that is wrong or broke off from a server that is in trouble.
func badUpload(err error) error {
	var tooBig *http.MaxBytesError
	var known Problem // too slow, or not allowed any more
	if errors.As(err, &tooBig) || errors.As(err, &known) {
		return err
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || strings.HasPrefix(err.Error(), "multipart:") {
		return Problem{Status: http.StatusBadRequest, Code: "form_invalid"}
	}
	return err
}

func mediaTypeOf(header string) string {
	t, _, err := mime.ParseMediaType(header)
	if err != nil || len(t) > 100 {
		return "application/octet-stream"
	}
	return t
}

// shownTypes are the files a browser may show in a page. Everything else can only be downloaded:
// HTML or SVG from a stranger could otherwise act as the person who opens it.
var shownTypes = []string{
	"image/jpeg", "image/png", "image/webp", "image/gif", "image/avif", "image/heic", "image/heif", "image/bmp",
	"audio/mpeg", "audio/mp4", "audio/x-m4a", "audio/aac", "audio/ogg", "audio/webm", "audio/wav", "audio/x-wav", "audio/flac", "audio/amr", "audio/3gpp",
	"video/mp4", "video/webm", "video/ogg", "video/quicktime", "video/3gpp", "video/x-matroska",
}

// serveFile sends a file, or the part of it that a player asks for.
func serveFile(r *Req, f store.SubmissionFile, content io.ReadSeeker) {
	h := r.W.Header()
	if slices.Contains(shownTypes, f.Type) {
		h.Set("Content-Type", f.Type)
		h.Set("Content-Disposition", disposition("inline", f.Name))
	} else {
		attachment(r.W, f.Name, "application/octet-stream")
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+f.SHA+`"`)
	http.ServeContent(r.W, r.Request, "", time.Time{}, content)
}

func attachment(w http.ResponseWriter, name, mediaType string) {
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Disposition", disposition("attachment", name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

// disposition also takes care of quotes, line breaks and letters outside ASCII.
func disposition(kind, name string) string {
	return mime.FormatMediaType(kind, map[string]string{"filename": name})
}

func recordOrigin(r *Req) data.Origin { return data.Origin{IP: r.Origin.IP} }

// list makes sure that JSON says [] and not null.
func list[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}

func recordOut(s store.SubmissionRow, values map[string]json.RawMessage) RecordOut {
	if values == nil {
		values = map[string]json.RawMessage{}
	}
	return RecordOut{ID: s.ID, Title: s.Title, Instance: s.CurrentInstance, Revision: s.Rev, Version: s.Version, Account: s.Account, Collector: s.Collector,
		Device: s.Device, Link: s.Link, LinkName: s.LinkName, Source: s.Source, Review: s.Review, Quarantine: s.Quarantine, Conflict: s.Conflict, Sealed: s.Mode == "e2ee",
		Files: s.Files, FilesMissing: s.FilesMissing, CompletedAt: s.CompletedAt, ReceivedAt: s.ReceivedAt, UpdatedAt: s.UpdatedAt, DeletedAt: s.DeletedAt, Values: values}
}

func recordDetail(rec data.Record) RecordDetail {
	out := RecordDetail{Record: recordOut(rec.SubmissionRow, nil), Form: rec.Form, Project: rec.Project, Data: rec.Data, Flags: list(rec.Flags), MadeWith: rec.MadeWith, Missing: list(rec.Missing), Extra: list(rec.Extra),
		Files: make([]RecordFile, len(rec.Files)), Revisions: make([]RecordRevision, len(rec.Revisions)), Events: make([]RecordEvent, len(rec.Events)), SameInstance: list(rec.SameInstance)}
	for i, f := range rec.Files {
		out.Files[i] = RecordFile{f.Name, f.Type, f.Size}
	}
	for i, v := range rec.Revisions {
		out.Revisions[i] = RecordRevision{v.Rev, v.Base, v.Instance, v.Version, v.Source, v.Account, v.AccountName, v.Note, v.Conflict, v.CreatedAt, list(v.Differences), v.More, list(v.Kept)}
	}
	for i, e := range rec.Events {
		out.Events[i] = RecordEvent{e.Kind, e.Account, e.AccountName, e.Data, e.At}
	}
	return out
}
