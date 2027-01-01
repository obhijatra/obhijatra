// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package httpapi serves the website's API under /api/v1. It turns HTTP into calls to the packages
// that hold the rules; it has no rules of its own.
//
// Every route is declared with route or raw, and must say who may use it. The TypeScript types in
// web/src/lib/api/types.gen.ts are generated from the declared types: run
// go test ./internal/httpapi -run TestTypeScript -update after changing them. What other programs may use is
// described in contracts/api-v1.json, which TestOpenAPI writes in the same way.
package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/hooks"
	"github.com/obhijatra/obhijatra/server/internal/links"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/mail"
	"github.com/obhijatra/obhijatra/server/internal/ops"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// API answers /api/v1.
type API struct {
	Site   *site.Site
	People people.Service
	Live   *live.Service
	Links  *links.Service
	// Backups makes the backups that somebody asks for.
	Backups *backup.Runner
	// Mail sends the server's messages, if somebody has set that up. Stop it before the site is closed.
	Mail *mail.Service
	// Hooks looks after webhooks. Sending their messages is for the program that runs the server.
	Hooks *hooks.Service
	// Chores are the small jobs of the server. It may be nil.
	Chores *ops.Scheduler
	// Office tells about the certificate that the server made itself, or is nil.
	Office func() OfficeOut
	// Certificate tells about the one that the website is encrypted with. It may be nil.
	Certificate func() CertificateOut

	started int64
	mux     *http.ServeMux
	routes  []routeInfo
	limit   *limiter
	// TrustProxy says that a proxy in front encrypts. The visitor's address, and whether they came over
	// https, are then taken from X-Forwarded-For and X-Forwarded-Proto, but only in requests from Proxies.
	TrustProxy bool
	Proxies    []netip.Prefix
	// patience is how long a request's body may keep the server waiting.
	patience time.Duration
	// look is how often the check runs again while a body arrives or an answer is sent; see guard.
	look time.Duration
	// reads is told by tests to watch which parameters of an address a route looks at.
	reads func(route, parameter string)
}

// New sets up all routes.
func New(s *site.Site) *API { return NewWith(s, live.New(s)) }

// NewWith is New with the service for live sessions that the rest of the program uses.
func NewWith(s *site.Site, audience *live.Service) *API { return newAPI(s, data.New(s), audience) }

// newAPI is New with a record service of the caller's own, for tests.
func newAPI(s *site.Site, records data.Service, audience *live.Service) *API {
	a := &API{Site: s, People: people.Service{Site: s}, Live: audience, Links: links.New(s, records), Backups: backup.New(s), Hooks: hooks.New(s), Mail: mail.New(s), started: s.Clock.Ms(), mux: http.NewServeMux(), limit: newLimiter(s.Clock), patience: defaultPatience, look: defaultLook, Proxies: Loopback}
	a.Links.Network = func(r *http.Request) string { return people.Origin{IP: a.ip(r)}.Network() }
	a.People.Changed = a.passwordChanged
	a.accountRoutes()
	a.peopleRoutes()
	a.projectRoutes()
	a.siteRoutes()
	a.featureRoutes(records)
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.mux.ServeHTTP(w, r) }

type routeInfo struct {
	pattern string
	access  Access
	in, out reflect.Type
}

// Req is one request, after its permission check.
type Req struct {
	*http.Request
	W       http.ResponseWriter
	Who     authz.Principal
	Account store.Account
	Session store.Session
	// Key is set instead of Session when a program asks.
	Key store.APIKey
	// Scope is the outcome of the route's permission check. Pass it to store functions.
	Scope authz.Scope
	// Project is the project the route is about, if any.
	Project string
	Origin  people.Origin

	access Access
	reads  func(route, parameter string)
}

// Path returns a path parameter.
func (r *Req) Path(name string) string { return r.PathValue(name) }

// query returns a parameter of the address, "" for one that is not there. A route for programs names those that
// it reads in ForPrograms.
func (r *Req) query(name string) string {
	if r.reads != nil {
		r.reads(r.Pattern, name)
	}
	return r.URL.Query().Get(name)
}

// queries returns the parameters whose names begin with prefix, by what comes after it.
func (r *Req) queries(prefix string) map[string]string {
	if r.reads != nil {
		r.reads(r.Pattern, prefix)
	}
	out := map[string]string{}
	for name, v := range r.URL.Query() {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			out[rest] = v[0]
		}
	}
	return out
}

// atMost limits the body to n bytes. A body that says it is longer is refused before any of it is read.
func (r *Req) atMost(n int64) error {
	if r.ContentLength > n {
		return blob.ErrTooLarge
	}
	r.Body = http.MaxBytesReader(r.W, r.Body, n)
	return nil
}

// None is the type of routes that take or return nothing.
type None struct{}

// Access says who may use a route.
type Access struct {
	public  bool
	cap     authz.Cap
	project func(t *store.Tx, r *http.Request) (string, error)
	confirm bool
	whole   bool
	early   bool
	secret  bool
	// program describes the route to programs; nil for one that is not for them.
	program *Doc
}

// Public lets anyone in. The handler must do its own checks.
func Public() Access { return Access{public: true} }

// SignedIn needs a signed-in person, whatever their rights.
func SignedIn() Access { return Access{} }

// Site needs a capability for the whole site.
func Site(c authz.Cap) Access { return Access{cap: c} }

// Project needs a capability in the project that find returns.
func Project(c authz.Cap, find func(t *store.Tx, r *http.Request) (string, error)) Access {
	return Access{cap: c, project: find}
}

// Confirmed also needs the person to have entered their password in the last 10 minutes.
func (a Access) Confirmed() Access { a.confirm = true; return a }

// Whole also needs every other right on the server, for good: see authz.Whole.
func (a Access) Whole() Access { a.whole = true; return a }

// BeforeSecondStep also lets in people who must add a second step and have not yet. Only for what they
// need to do that and to look after their own account.
func (a Access) BeforeSecondStep() Access { a.early = true; return a }

// NeverKept is for an answer that nobody but this person may ever have, such as a new code. It is not kept for
// another try, as attempt.go says of the others: a page that got no answer asks for a new one.
func (a Access) NeverKept() Access { a.secret = true; return a }

// InPath finds the project in the {project} part of the address.
func InPath(_ *store.Tx, r *http.Request) (string, error) { return r.PathValue("project"), nil }

const (
	maxJSON       = 1 << 20
	maxPublicJSON = 16 << 10 // enough for a password; strangers must not make the server keep more
	confirmWindow = 10 * time.Minute
)

// route declares a JSON route. What fn may rely on, and what it must do, is said at guard.
func route[In, Out any](a *API, pattern string, access Access, fn func(*Req, In) (Out, error)) {
	a.declare(routeInfo{pattern, access, reflect.TypeFor[In](), reflect.TypeFor[Out]()})
	a.mux.HandleFunc(pattern, a.wrap(access, func(r *Req) error {
		return a.reply(r, func() (any, error) {
			var in In
			if _, none := any(in).(None); !none {
				if err := decode(r, &in); err != nil {
					return nil, err
				}
			}
			return fn(r, in)
		})
	}))
}

// reply does the work of a request, unless that was done before, and sends its answer as JSON.
func (a *API) reply(r *Req, work func() (any, error)) error {
	out, err := a.once(r, func() ([]byte, error) {
		out, err := work()
		if _, none := out.(None); none || err != nil {
			return nil, err
		}
		return json.Marshal(out)
	})
	if err != nil {
		return err
	}
	if len(out) == 0 {
		r.W.WriteHeader(http.StatusNoContent)
		return nil
	}
	return writeJSON(r.W, http.StatusOK, json.RawMessage(out))
}

// raw declares a route that reads or writes something other than JSON, such as a file. A handler that
// reads the body reads it to its end before it does anything with it: see guard.
func raw(a *API, pattern string, access Access, fn func(*Req) error) {
	a.declare(routeInfo{pattern, access, nil, nil})
	a.mux.HandleFunc(pattern, a.wrap(access, fn))
}

func (a *API) declare(r routeInfo) {
	if r.access.program != nil && (r.access.public || r.access.confirm || r.access.secret) {
		// A program has no password to enter again, and is given no other credentials.
		panic(r.pattern + " cannot be for programs")
	}
	a.routes = append(a.routes, r)
}

func decode(r *Req, out any) error {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return Problem{Status: http.StatusUnsupportedMediaType, Code: "json_needed"}
	}
	limit := int64(maxJSON)
	if r.access.public {
		limit = maxPublicJSON
	}
	if err := r.atMost(limit); err != nil {
		return err
	}
	body, err := io.ReadAll(r.Body)
	var tooBig *http.MaxBytesError
	var known Problem
	switch {
	case errors.As(err, &tooBig), errors.As(err, &known):
		return err
	case err != nil:
		return Problem{Status: http.StatusBadRequest, Code: "json_invalid", Detail: err.Error()}
	}
	if !utf8.Valid(body) || hasNUL(body) {
		return Problem{Status: http.StatusBadRequest, Code: "json_invalid", Detail: "text that cannot be stored"}
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return Problem{Status: http.StatusBadRequest, Code: "json_invalid", Detail: err.Error()}
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return Problem{Status: http.StatusBadRequest, Code: "json_invalid"}
	}
	return nil
}

// hasNUL reports whether any text in body, at any depth, holds the character U+0000. PostgreSQL
// cannot store it, and nobody types it.
func hasNUL(body []byte) bool {
	if !bytes.Contains(body, []byte(`\u0000`)) {
		return false // the only way to write it in JSON
	}
	d := json.NewDecoder(bytes.NewReader(body))
	for {
		tok, err := d.Token()
		if err != nil {
			return false // the end, or not JSON at all, which the caller will find out
		}
		if s, ok := tok.(string); ok && strings.ContainsRune(s, 0) {
			return true
		}
	}
}

// goodAddress reports whether the path and the query hold only text that can be looked up.
func goodAddress(u *url.URL) bool {
	good := func(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }
	for k, vs := range u.Query() {
		if !good(k) || !good(strings.Join(vs, "")) {
			return false
		}
	}
	return good(u.Path)
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, err = w.Write(b)
	return err
}

func (a *API) wrap(access Access, fn func(*Req) error) http.HandlerFunc {
	return func(w http.ResponseWriter, hr *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler { //nolint:errorlint // sentinel by contract
				panic(p) // a handler breaks off an answer it has begun; the server ends the connection
			}
			a.Site.Log.Error("panic", "path", hr.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			writeProblem(w, Problem{Status: 500, Code: "internal"})
		}()
		out := &answer{ResponseWriter: w}
		r := &Req{Request: hr, W: out, Origin: people.Origin{IP: a.ip(hr), UserAgent: truncate(hr.UserAgent(), 300)}, access: access, reads: a.reads}
		err := error(Problem{Status: http.StatusBadRequest, Code: "text_invalid"})
		if goodAddress(hr.URL) {
			err = a.check(r)
		}
		if err == nil {
			a.guard(r, out)
			err = fn(r)
		}
		if out.ended != nil {
			err = out.ended // some handlers do not notice that nothing more was sent
		}
		if err == nil {
			return
		}
		if out.begun {
			// Without the proper end of an answer the browser reports a failed download, instead of
			// keeping half a file.
			if hr.Context().Err() == nil {
				a.Site.Log.Warn("an answer broke off", "path", hr.URL.Path, "error", err)
			}
			panic(http.ErrAbortHandler)
		}
		p := problemFor(err)
		if p.Status >= 500 && p.Status != http.StatusServiceUnavailable {
			a.Site.Log.Error("request failed", "method", hr.Method, "path", hr.URL.Path, "error", err)
		}
		writeProblem(w, p)
	}
}

// check identifies the person, then decides. It is the only way to a handler. What it finds in r is what
// guard holds on to.
func (a *API) check(r *Req) error {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Browsers send this header only from our own pages: another site cannot add it without
		// asking first, and this server never says yes.
		if r.Header.Get("X-Obhijatra") == "" && r.Header.Get("Authorization") == "" {
			return Problem{Status: http.StatusForbidden, Code: "cross_site"}
		}
		if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
			return Problem{Status: http.StatusForbidden, Code: "cross_site"}
		}
	}
	// A whole office can share one address, so the tight limit is that of the person.
	if !a.limit.allow("ip|"+r.Origin.Network(), 600, 200) {
		return Problem{Status: http.StatusTooManyRequests, Code: "too_fast"}
	}
	if r.access.public {
		return nil
	}
	if err := a.identify(r); err != nil {
		return err
	}
	if r.byKey() {
		return a.checkKey(r)
	}
	if of := r.Header.Get("X-Obhijatra-Person"); of != "" && of != r.Account.ID {
		return errOtherPerson
	}
	if !a.limit.allow("person|"+r.Account.ID, 100, 20) {
		return Problem{Status: http.StatusTooManyRequests, Code: "too_fast"}
	}
	return a.Site.DB.Read(r.Context(), func(t *store.Tx) error { return a.decide(t, r) })
}

// errOtherPerson is for a page that still shows the pages of one person after another one has signed in
// at the same browser. The cookie is that of the browser, so what the first one sees and does there would
// count as done by the second. The pages for administrators say with X-Obhijatra-Person whose they are.
var errOtherPerson = Problem{Status: http.StatusConflict, Code: "other_person"}

// errRightsChanged is for someone who may still use the route, but not in the same way as when the
// request came: for other records, for example.
var errRightsChanged = Problem{Status: http.StatusConflict, Code: "rights_changed"}

// still is the permission check once more, for a request that check let in as given. Everything a
// handler was told about the person must hold too, or its answer is an error.
func (a *API) still(t *store.Tx, given Req) error {
	n := given
	if n.byKey() {
		if err := a.loadKey(t, &n); err != nil {
			return err
		}
	} else {
		if err := a.load(t, &n); err != nil {
			return err
		}
		// That the session was not used lately does not count: this request uses it, and a large file or
		// an export can take longer than people may be away.
		if a.over(&n) {
			return errNotSignedIn
		}
	}
	if err := a.decide(t, &n); err != nil {
		return err
	}
	project := ""
	if n.Method == http.MethodGet || n.Method == http.MethodHead {
		// Who only looks at one project may finish that when their role in another one changes. Changes
		// can be about people with roles elsewhere, so for them everything counts.
		project = n.Project
	}
	if !authz.SameRights(given.Who, n.Who, project) {
		return errRightsChanged
	}
	return nil
}

// guard makes sure that the rights with which a handler begins hold until it is done: between the start
// of a request and what it does, time passes. A body arrives slowly, changes wait for each other, and an
// answer can take hours. In that time the person may be switched off, signed out or lose a role. So the
// check runs again
//   - now and then while the body arrives, and when its end is read: a handler never sees the end of a
//     body that it may not use;
//   - in every transaction that saves something, before anything else (store.Checked);
//   - now and then while the answer is made and sent, if it shows something.
//
// This is for all routes alike and needs nothing from them, except that they pass on r.Ctx() to whatever
// saves, and return the errors they get.
func (a *API) guard(r *Req, out *answer) {
	if r.access.public {
		return
	}
	given := *r
	r.Request = r.WithContext(store.Checked(r.Context(), func(t *store.Tx) error { return a.still(t, given) }))
	ctx := r.Context()
	w := &watch{every: a.look, last: time.Now(), check: func() error {
		if err := a.Site.DB.Read(ctx, (*store.Tx).Check); err != nil {
			// As a Problem, because whoever reads a body takes other errors for a broken line.
			return fmt.Errorf("%w (%w)", problemFor(err), err)
		}
		a.seen(&given)
		return nil
	}}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = &watchedBody{r.Body, w}
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		// Not for changes: when they are saved, the answer must say so.
		out.watch = w
	}
}

// defaultLook is short enough that whoever lost a right gets only a little more of a long answer, and
// long enough that the check costs nothing.
const defaultLook = 5 * time.Second

// watch runs a check now and then. Once it fails, it stays that way.
type watch struct {
	check  func() error
	every  time.Duration
	last   time.Time
	failed error
}

func (w *watch) now() error {
	if w.failed == nil {
		w.failed, w.last = w.check(), time.Now()
	}
	return w.failed
}

// due is now, unless the last time was only a moment ago.
func (w *watch) due() error {
	if time.Since(w.last) < w.every {
		return w.failed
	}
	return w.now()
}

type watchedBody struct {
	io.ReadCloser
	watch *watch
}

func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	look := b.watch.due
	if errors.Is(err, io.EOF) {
		look = b.watch.now
	}
	if gone := look(); gone != nil {
		return n, gone
	}
	return n, err
}

// answer is the way of an answer to the visitor. It knows whether anything was sent.
type answer struct {
	http.ResponseWriter
	watch *watch // nil for routes that anyone may use, and for changes
	begun bool
	ended error // why nothing more is sent
}

func (w *answer) allowed() bool {
	if w.watch != nil && w.ended == nil {
		w.ended = w.watch.due()
	}
	return w.ended == nil
}

func (w *answer) WriteHeader(status int) {
	if w.allowed() {
		w.begun = true
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *answer) Write(p []byte) (int, error) {
	if !w.allowed() {
		return 0, w.ended
	}
	w.begun = true
	return w.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach what this writer does not do itself.
func (w *answer) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// decide says whether the person in r may use its route.
func (a *API) decide(t *store.Tx, r *Req) (err error) {
	access := r.access
	if !access.early && r.Who.Kind == "account" && a.mustAddSecondStep(r) {
		return Problem{Status: http.StatusForbidden, Code: "second_step_required"}
	}
	if access.confirm {
		if err := a.confirmed(r); err != nil {
			return err
		}
	}
	if access.cap == "" {
		return nil
	}
	if access.project != nil {
		if r.Project, err = access.project(t, r.Request); err != nil {
			return err
		}
		if _, err = t.Project(r.Project); err != nil {
			return err
		}
	}
	if r.byKey() {
		if err := keyFits(r); err != nil {
			return err
		}
	}
	r.Scope, err = authz.Decide(r.Who, access.cap, r.Project)
	if err != nil && r.Project != "" && !authz.Can(r.Who, authz.ProjectRead, r.Project) {
		// Do not confirm that a project the person cannot see exists.
		return store.ErrNotFound
	}
	if err == nil && access.whole && !authz.Whole(r.Who) {
		return authz.ErrDenied
	}
	return err
}

// confirmed asks for the password when it was last entered too long ago.
func (a *API) confirmed(r *Req) error {
	if r.Who.Kind == "account" && a.Site.Clock.Ms()-r.Session.ConfirmedAt > confirmWindow.Milliseconds() {
		return Problem{Status: http.StatusForbidden, Code: "confirm_password"}
	}
	return nil
}

var errNotSignedIn = Problem{Status: http.StatusUnauthorized, Code: "sign_in"}

func (a *API) identify(r *Req) error {
	if r.byKey() {
		return a.identifyKey(r)
	}
	if err := a.Site.DB.Read(r.Context(), func(t *store.Tx) error { return a.load(t, r) }); err != nil {
		return err
	}
	now := a.Site.Clock.Ms()
	if a.over(r) || r.Session.LastSeenAt+a.idle() <= now {
		a.note(r, func(t *store.Tx) error { return t.EndSession(r.Session.Hash) })
		return errNotSignedIn
	}
	a.seen(r)
	return nil
}

// seen notes that the session or the key is in use, at most once a minute.
func (a *API) seen(r *Req) {
	now := a.Site.Clock.Ms()
	if r.byKey() {
		if now-r.Key.LastUsedAt > 60_000 {
			a.note(r, func(t *store.Tx) error { return t.APIKeyUsed(r.Key.ID, now) })
			r.Key.LastUsedAt = now
		}
		return
	}
	if now-r.Session.LastSeenAt > 60_000 && r.Header.Get("X-Obhijatra") != "background" {
		a.note(r, func(t *store.Tx) error { return t.TouchSession(r.Session.Hash, now) })
		r.Session.LastSeenAt = now
	}
}

// load looks up the session of the request's cookie, and whose it is.
func (a *API) load(t *store.Tx, r *Req) error {
	c, err := r.Cookie(a.cookieName(r.Request))
	if err != nil || len(c.Value) < 32 {
		return errNotSignedIn
	}
	if r.Session, err = t.Session(sessionHash(c.Value)); err == nil {
		r.Account, err = t.Account(r.Session.Account)
	}
	if err == nil {
		r.Who, err = t.Principal(r.Account, a.Site.Clock.Ms())
	}
	if errors.Is(err, store.ErrNotFound) {
		return errNotSignedIn
	}
	return err
}

// over reports whether the session has ended or its person was switched off.
func (a *API) over(r *Req) bool {
	return r.Session.ExpiresAt <= a.Site.Clock.Ms() || r.Account.Status != "active"
}

func sessionHash(token string) string {
	sum := sha256.Sum256([]byte("obhijatra-session|" + token))
	return hex.EncodeToString(sum[:])
}

// secure reports whether the visitor's browser speaks https. A proxy that is believed knows best: the
// connection between it and this server may be encrypted when the visitor's is not, and the reverse.
func secure(r *http.Request) bool {
	if p := lastOf(r, "X-Forwarded-Proto"); p != "" {
		return p == "https"
	}
	return r.TLS != nil
}

// lastOf returns the last entry of a header that every proxy on the way adds to. Only that one is
// from our own proxy; the ones before can be made up by the visitor. Some proxies add a line of their
// own instead of adding to the line that is there.
func lastOf(r *http.Request, header string) string {
	all := strings.Split(strings.Join(r.Header.Values(header), ","), ",")
	return strings.TrimSpace(all[len(all)-1])
}

func (a *API) cookieName(r *http.Request) string {
	if secure(r) {
		return "__Host-obhijatra"
	}
	return "obhijatra-local"
}

func (a *API) ip(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if a.TrustProxy {
		if ip := address(lastOf(r, "X-Forwarded-For")); ip.IsValid() {
			return ip.String()
		}
	}
	return host
}

// truncate cuts a header to n bytes of text that can be stored.
func truncate(s string, n int) string {
	return strings.ToValidUTF8(s[:min(len(s), n)], "")
}

// Ctx is a shorthand used by handlers.
func (r *Req) Ctx() context.Context { return r.Context() }

// idle is after how many milliseconds without use a session ends.
func (a *API) idle() int64 { return int64(a.Site.Settings().SessionIdleMinutes) * 60_000 }

// note saves something about the session or the key that the request does not depend on. People must be able to
// look at their data while the disk is full or changes wait. If the time of last use cannot be saved
// for long, the person is signed out as if they had been away, which is the safe side.
func (a *API) note(r *Req, fn func(*store.Tx) error) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := a.Site.DB.Write(ctx, fn); err != nil && r.Context().Err() == nil {
		a.Site.Log.Warn("the last use of a session or a key could not be saved", "error", err)
	}
}
