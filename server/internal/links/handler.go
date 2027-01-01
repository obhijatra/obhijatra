// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// problem is an error answer (RFC 9457; contracts/public-v1.md, section 7).
type problem struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	// OpensAt comes with link_early, Begun and Until with link_closed, Sum with sum_wrong, Files with files_missing.
	OpensAt int64   `json:"opens_at,omitzero"`
	Begun   bool    `json:"begun,omitzero"`
	Until   int64   `json:"until,omitzero"`
	Sum     *sumOut `json:"sum,omitempty"`
	Files   []int   `json:"files,omitempty"`

	wait int64 // milliseconds until trying again makes sense
}

func (p problem) Error() string { return p.Code }

var (
	errUnknown  = problem{Status: http.StatusNotFound, Code: "link_unknown"}
	errPaused   = problem{Status: http.StatusForbidden, Code: "link_paused"}
	errClosed   = problem{Status: http.StatusGone, Code: "link_closed"}
	errFull     = problem{Status: http.StatusGone, Code: "link_full"}
	errAnswered = problem{Status: http.StatusConflict, Code: "already_answered"}
	errPass     = problem{Status: http.StatusForbidden, Code: "pass_needed"}
	errRecord   = problem{Status: http.StatusUnprocessableEntity, Code: "record_invalid"}
	errVersion  = problem{Status: http.StatusConflict, Code: "version_unknown"}
	errTooLarge = problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	errBusy     = problem{Status: http.StatusServiceUnavailable, Code: "busy", wait: 5_000}
	errDisk     = problem{Status: http.StatusServiceUnavailable, Code: "disk_full", wait: 600_000}
	// errRoom is for a file, while others wait for their records: those may come any moment.
	errRoom     = problem{Status: http.StatusServiceUnavailable, Code: errDisk.Code, wait: 60_000}
	errNotFound = problem{Status: http.StatusNotFound, Code: "not_found"}
	errJSON     = problem{Status: http.StatusBadRequest, Code: "json_invalid"}
)

func problemFor(err error) problem {
	var p problem
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, &large):
		return errTooLarge
	case errors.Is(err, store.ErrNotFound):
		return errNotFound
	case errors.Is(err, store.ErrText):
		return errRecord
	case errors.Is(err, site.ErrFull):
		return errDisk
	case errors.Is(err, store.ErrBusy), errors.Is(err, context.DeadlineExceeded):
		return errBusy
	}
	return problem{Status: http.StatusInternalServerError, Code: "internal"}
}

func writeProblem(w http.ResponseWriter, p problem) {
	p.Title = http.StatusText(p.Status)
	if p.wait > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt((p.wait+999)/1000, 10))
	}
	w.Header().Del("Content-Length")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_, _ = w.Write(pack(p))
}

func pack(v any) []byte {
	b, err := jsonv2.Marshal(v)
	if err != nil {
		panic(err) // these are our own types
	}
	return b
}

// Handler answers /public/v1/: what the page of a link asks for.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	open := func(pattern string, fn func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			begun := &started{ResponseWriter: w}
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				if p == http.ErrAbortHandler { //nolint:errorlint // sentinel by contract
					panic(p)
				}
				// The pattern and not the path: nothing about a visitor goes into the log.
				s.Site.Log.Error("panic", "route", pattern, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				if !begun.yes {
					writeProblem(w, problem{Status: http.StatusInternalServerError, Code: "internal"})
				}
			}()
			err := sameSite(r)
			if err == nil {
				err = fn(begun, r)
			}
			if err == nil || r.Context().Err() != nil {
				return
			}
			p := problemFor(err)
			if p.Status == http.StatusInternalServerError {
				s.Site.Log.Error("request by a public link failed", "route", pattern, "error", err)
			}
			if begun.yes {
				panic(http.ErrAbortHandler) // the visitor must not take half a file for a whole one
			}
			writeProblem(w, p)
		})
	}
	open("GET /public/v1/form", s.inside(s.serveForm))
	open("POST /public/v1/pass", s.inside(s.servePass))
	open("GET /public/v1/files/{sha}", s.inside(s.serveFile))
	open("GET /public/v1/lists/{name}", s.inside(s.serveList))
	open("PUT /public/v1/files/{sha}", s.inside(s.takeFile))
	open("POST /public/v1/records", s.inside(s.takeRecord))
	open("/public/v1/", func(http.ResponseWriter, *http.Request) error { return errNotFound })
	return mux
}

// started knows whether the answer has begun.
type started struct {
	http.ResponseWriter
	yes bool
}

func (w *started) WriteHeader(status int) {
	w.yes = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *started) Write(p []byte) (int, error) {
	w.yes = true
	return w.ResponseWriter.Write(p)
}

func (w *started) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// sameSite refuses what a page of another website sends in the name of a visitor. The page of a link that stands
// in a frame of another website is still one of this server.
func sameSite(r *http.Request) error {
	if from := r.Header.Get("Sec-Fetch-Site"); r.Method != http.MethodGet && r.Method != http.MethodHead && from != "" && from != "same-origin" && from != "none" {
		return problem{Status: http.StatusForbidden, Code: "cross_site"}
	}
	return nil
}

// visit is one request with a token that exists.
type visit struct {
	link     store.PublicLink
	settings LinkSettings
	person   store.LinkPerson // empty unless the link is for single persons
	form     store.Form
	active   bool // the project
	network  string
	room     *hold
	// row is what the shared list says about the person; open fills it in.
	row store.Entity
}

// tries is how often in an hour one network address may open the form, try a sum or try to send a record: more
// often than it may answer. Many look and do not answer, and lines break.
func (v *visit) tries() float64 { return 4 * float64(max(v.settings.PerHour, 10)) }

// inside lets in who shows the token of a link that was not revoked.
func (s *Service) inside(fn func(http.ResponseWriter, *http.Request, *visit) error) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		network := s.Network(r)
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Link ")
		if !ok || len(token) != 22 {
			return errUnknown
		}
		// Nobody finds 16 random bytes by trying, so wrong ones are not counted. All limits for an hour are those of
		// one link: what somebody does with another link must not shut out a school that shares their address.
		v := &visit{network: network}
		if err := s.Site.DB.Read(r.Context(), func(t *store.Tx) error { return s.look(t, v, s.hash(token)) }); err != nil {
			return err
		}
		v.room = s.records.hold(v.link.ID, network)
		defer v.room.free()
		return fn(w, r, v)
	}
}

// look finds the link of a token.
func (s *Service) look(t *store.Tx, v *visit, hash string) (err error) {
	v.link, err = t.PublicLinkByHash(hash)
	if errors.Is(err, store.ErrNotFound) {
		if v.person, err = t.LinkPersonByHash(hash); err == nil {
			v.link, err = t.PublicLink(v.person.Link)
		}
	}
	if errors.Is(err, store.ErrNotFound) || err == nil && v.link.Status == Revoked {
		return errUnknown
	}
	if err != nil {
		return err
	}
	return s.state(t, v)
}

// state reads what decides whether the link takes anything now.
func (s *Service) state(t *store.Tx, v *visit) (err error) {
	if v.settings, err = settingsOf(v.link); err != nil {
		return err
	}
	if v.form, err = t.AnyForm(v.link.Form); err != nil {
		return err
	}
	v.active, err = t.ProjectActive(v.link.Project)
	return err
}

// open says whether somebody may begin to answer now, or why not. Everything that is given out asks it.
func (s *Service) open(t *store.Tx, v *visit) error {
	if v.person.ID != "" {
		rows, err := present(t, v.person.Row)
		if err != nil {
			return err
		}
		var ok bool
		if v.row, ok = rows[v.person.Row]; !ok {
			return errUnknown // they are not one of the persons any more
		}
	}
	now := s.Site.Clock.Ms()
	why, err := blocked(t, v.settings, v.form)
	switch {
	case err != nil:
		return err
	case v.link.Status == Paused:
		return errPaused
	case v.settings.ClosesAt > 0 && now >= v.settings.ClosesAt, why == "form" && v.form.Status != "draft":
		// Whoever has begun in time need not throw their answers away.
		p, began := errClosed, now
		if end := v.settings.ClosesAt; end > 0 && now >= end {
			began, p.Until = end-1, end+grace.Milliseconds()
		}
		if p.Begun = s.wants(v, pass{At: began}) == nil; !p.Begun {
			p.Until = 0
		}
		return p
	case v.settings.MaxRecords > 0 && v.link.Records >= v.settings.MaxRecords:
		return errFull
	case now < v.settings.OpensAt:
		p := problem{Status: http.StatusForbidden, Code: "link_early"}
		p.OpensAt, p.wait = v.settings.OpensAt, v.settings.OpensAt-now
		return p
	case why != "":
		// The office has to put something right first, and its own page says what.
		return errPaused
	case v.person.AnsweredAt > 0:
		return errAnswered
	}
	return nil
}

// takes says whether somebody who began with this pass may still send.
func (s *Service) takes(v *visit, p pass) error {
	now, st := s.Site.Clock.Ms(), v.settings
	switch {
	case v.link.Status == Revoked:
		return errUnknown
	case v.link.Status == Paused || !v.active:
		return errPaused
	case v.form.Deleted || v.form.Status != "open" && v.form.Status != "closing":
		return errClosed
	case st.ClosesAt > 0 && now >= st.ClosesAt && (p.At >= st.ClosesAt || now >= st.ClosesAt+grace.Milliseconds()):
		return errClosed
	}
	return nil
}

// wants says whether the link takes one more record from somebody who began with this pass.
func (s *Service) wants(v *visit, p pass) error {
	switch err := s.takes(v, p); {
	case err != nil:
		return err
	case v.settings.MaxRecords > 0 && v.link.Records >= v.settings.MaxRecords:
		return errFull
	case v.person.AnsweredAt > 0:
		return errAnswered
	}
	return nil
}

func (s *Service) fast(key string, burst, perHour, n float64) error {
	if ok, wait := s.pace.Take(key, burst, perHour, n); !ok {
		return problem{Status: http.StatusTooManyRequests, Code: "too_fast", wait: wait}
	}
	return nil
}

// roomLeft says whether there is room on the disk for what strangers send. They have to stop earlier than devices
// and people with an account. Before they do, files make way whose records have not come for a while.
func (s *Service) roomLeft(ctx context.Context) error {
	for {
		if free, known := s.Site.FreeSpace(); !known || free >= s.stopAt() {
			return s.Site.Room()
		}
		old := s.unused.old()
		if len(old) == 0 {
			return errDisk
		}
		if err := s.makeWay(ctx, old); err != nil {
			return err
		}
	}
}

// stopAt is how much of the disk must be free for strangers to send anything.
func (s *Service) stopAt() int64 { return 2 * s.Site.Config.KeepFree }

// body reads a request in JSON, strictly. The error never says what stands in it.
func body(w http.ResponseWriter, r *http.Request, v *visit, most int64, into any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return problem{Status: http.StatusUnsupportedMediaType, Code: "json_needed"}
	}
	if r.ContentLength < 0 {
		return problem{Status: http.StatusLengthRequired, Code: "length_needed"}
	}
	if r.ContentLength > most {
		return errTooLarge
	}
	v.room.small = r.ContentLength <= smallBody
	if err := v.room.grow(loadRequest); err != nil {
		return err
	}
	// The text itself, what was read from it, and the content once it is open.
	b, err := io.ReadAll(counted{http.MaxBytesReader(w, r.Body, most), v.room, 3})
	if err != nil {
		return cut(err)
	}
	if len(b) == 0 || b[0] != '{' || jsonv2.Unmarshal(b, into, jsonv2.RejectUnknownMembers(true)) != nil {
		return errJSON
	}
	return nil
}

// cut is the problem of a body that did not arrive as a whole.
func cut(err error) error {
	if errors.As(err, new(problem)) {
		return err
	}
	if errors.As(err, new(*http.MaxBytesError)) {
		return errTooLarge
	}
	// The connection broke or stood still (httpapi.Handler). The page tries again.
	return problem{Status: http.StatusRequestTimeout, Code: "too_slow"}
}

func answer(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(pack(v)) // a page that is gone by now asks again
	return nil
}
