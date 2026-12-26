// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package httpapi serves the website's API under /api/v1. It turns HTTP into calls to the packages
// that hold the rules; it has no rules of its own.
//
// Every route is declared with route or raw, and must say who may use it. The TypeScript types in
// web/src/lib/api/types.gen.ts are generated from the declared types: run
// go test ./internal/httpapi -run TestTypeScript -update after changing them.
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
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// API answers /api/v1.
type API struct {
	Site   *site.Site
	People people.Service

	mux    *http.ServeMux
	routes []routeInfo
	limit  *limiter
	// TrustProxy says that a proxy in front encrypts. The visitor's address, and whether they came over
	// https, are then taken from X-Forwarded-For and X-Forwarded-Proto, but only in requests from Proxies.
	TrustProxy bool
	Proxies    []netip.Prefix
	// patience is how long a request's body may keep the server waiting.
	patience time.Duration
}

// New sets up all routes.
func New(s *site.Site) *API {
	a := &API{Site: s, People: people.Service{Site: s}, mux: http.NewServeMux(), limit: newLimiter(s.Clock), patience: defaultPatience, Proxies: Loopback}
	a.accountRoutes()
	a.peopleRoutes()
	a.projectRoutes()
	a.siteRoutes()
	a.featureRoutes()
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
	// Scope is the outcome of the route's permission check. Pass it to store functions.
	Scope authz.Scope
	// Project is the project the route is about, if any.
	Project string
	Origin  people.Origin

	access Access
}

// Path returns a path parameter.
func (r *Req) Path(name string) string { return r.PathValue(name) }

// None is the type of routes that take or return nothing.
type None struct{}

// Access says who may use a route.
type Access struct {
	public  bool
	cap     authz.Cap
	project func(t *store.Tx, r *http.Request) (string, error)
	confirm bool
	early   bool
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

// BeforeSecondStep also lets in people who must add a second step and have not yet. Only for what they
// need to do that and to look after their own account.
func (a Access) BeforeSecondStep() Access { a.early = true; return a }

// InPath finds the project in the {project} part of the address.
func InPath(_ *store.Tx, r *http.Request) (string, error) { return r.PathValue("project"), nil }

const (
	maxJSON       = 1 << 20
	maxPublicJSON = 16 << 10 // enough for a password; strangers must not make the server keep more
	confirmWindow = 10 * time.Minute
)

// route declares a JSON route.
func route[In, Out any](a *API, pattern string, access Access, fn func(*Req, In) (Out, error)) {
	a.routes = append(a.routes, routeInfo{pattern, access, reflect.TypeFor[In](), reflect.TypeFor[Out]()})
	a.mux.HandleFunc(pattern, a.wrap(access, func(r *Req) error {
		var in In
		if _, none := any(in).(None); !none {
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.again(r); err != nil {
				return err
			}
		}
		out, err := fn(r, in)
		if err != nil {
			return err
		}
		if _, none := any(out).(None); none {
			r.W.WriteHeader(http.StatusNoContent)
			return nil
		}
		return writeJSON(r.W, http.StatusOK, out)
	}))
}

// raw declares a route that reads or writes something other than JSON, such as a file. A handler that
// reads the body calls again when all of it is there, before it does anything with it.
func raw(a *API, pattern string, access Access, fn func(*Req) error) {
	a.routes = append(a.routes, routeInfo{pattern, access, nil, nil})
	a.mux.HandleFunc(pattern, a.wrap(access, fn))
}

func decode(r *Req, out any) error {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return Problem{Status: http.StatusUnsupportedMediaType, Code: "json_needed"}
	}
	limit := int64(maxJSON)
	if r.access.public {
		limit = maxPublicJSON
	}
	body, err := io.ReadAll(http.MaxBytesReader(r.W, r.Body, limit))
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
			if p := recover(); p != nil && p != http.ErrAbortHandler { //nolint:errorlint // sentinel by contract
				a.Site.Log.Error("panic", "path", hr.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				writeProblem(w, Problem{Status: 500, Code: "internal"})
			}
		}()
		r := &Req{Request: hr, W: w, Origin: people.Origin{IP: a.ip(hr), UserAgent: truncate(hr.UserAgent(), 300)}, access: access}
		if !access.public {
			r.Origin.Again = func(t *store.Tx) (authz.Principal, error) {
				now, err := a.now(t, r)
				return now.Who, err
			}
		}
		err := error(Problem{Status: http.StatusBadRequest, Code: "text_invalid"})
		if goodAddress(hr.URL) {
			err = a.check(r)
		}
		if err == nil {
			err = fn(r)
		}
		if err == nil {
			return
		}
		p := problemFor(err)
		if p.Status >= 500 && p.Status != http.StatusServiceUnavailable {
			a.Site.Log.Error("request failed", "method", hr.Method, "path", hr.URL.Path, "error", err)
		}
		writeProblem(w, p)
	}
}

// check identifies the person, then decides. It is the only way to a handler.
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
	if !a.limit.allow("ip|"+r.Origin.Network(), 60, 20) {
		return Problem{Status: http.StatusTooManyRequests, Code: "too_fast"}
	}
	return a.again(r)
}

// again is the permission check itself. It runs before the body is read and once more when all of it is
// there: a body can take many minutes, and the person may be switched off or signed out meanwhile.
func (a *API) again(r *Req) error {
	if r.access.public {
		return nil
	}
	if err := a.identify(r); err != nil {
		return err
	}
	return a.Site.DB.Read(r.Context(), func(t *store.Tx) error { return a.decide(t, r) })
}

// now is again inside a transaction, for one that saves something: writers wait for each other, and
// here nothing can change any more before the change is saved. It returns the request as it stands now.
func (a *API) now(t *store.Tx, r *Req) (Req, error) {
	n := *r
	if h := n.Header.Get("Authorization"); h != "" {
		return n, a.identifyKey(&n, h)
	}
	if err := a.load(t, &n); err != nil {
		return n, err
	}
	if a.over(&n) {
		return n, errNotSignedIn
	}
	return n, a.decide(t, &n)
}

// write is DB.Write for a handler. The permission check runs again in the same transaction.
func (a *API) write(r *Req, fn func(*store.Tx) error) error {
	return a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
		n, err := a.now(t, r)
		if err != nil {
			return err
		}
		*r = n
		return fn(t)
	})
}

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
	r.Scope, err = authz.Decide(r.Who, access.cap, r.Project)
	if err != nil && r.Project != "" && !authz.Can(r.Who, authz.ProjectRead, r.Project) {
		// Do not confirm that a project the person cannot see exists.
		return store.ErrNotFound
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
	if h := r.Header.Get("Authorization"); h != "" {
		return a.identifyKey(r, h)
	}
	if err := a.Site.DB.Read(r.Context(), func(t *store.Tx) error { return a.load(t, r) }); err != nil {
		return err
	}
	now := a.Site.Clock.Ms()
	if a.over(r) {
		a.note(r, func(t *store.Tx) error { return t.EndSession(r.Session.Hash) })
		return errNotSignedIn
	}
	if now-r.Session.LastSeenAt > 60_000 && r.Header.Get("X-Obhijatra") != "background" {
		a.note(r, func(t *store.Tx) error { return t.TouchSession(r.Session.Hash, now) })
	}
	return nil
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
	now, idle := a.Site.Clock.Ms(), int64(a.Site.Settings().SessionIdleMinutes)*60_000
	return r.Session.ExpiresAt <= now || r.Session.LastSeenAt+idle <= now || r.Account.Status != "active"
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

// note saves something about the session that the request does not depend on. People must be able to
// look at their data while the disk is full or changes wait. If the time of last use cannot be saved
// for long, the person is signed out as if they had been away, which is the safe side.
func (a *API) note(r *Req, fn func(*store.Tx) error) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := a.Site.DB.Write(ctx, fn); err != nil && r.Context().Err() == nil {
		a.Site.Log.Warn("the last use of a session could not be saved", "error", err)
	}
}
