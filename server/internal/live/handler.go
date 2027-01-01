// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/wire"
)

// problem is an error answer (RFC 9457). Code is what the page acts on.
type problem struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	Field  string `json:"field,omitempty"`
}

func (p problem) Error() string { return p.Code }

var errTooFast = problem{Status: http.StatusTooManyRequests, Code: "too_fast"}

func problemFor(err error) problem {
	var p problem
	var f *FieldError
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, &f):
		return problem{Status: http.StatusBadRequest, Code: f.Reason, Field: f.Field}
	case errors.Is(err, errJoin):
		return problem{Status: http.StatusUnauthorized, Code: err.Error()}
	case errors.Is(err, errPasscode), errors.Is(err, errNameNeeded), errors.Is(err, errName):
		return problem{Status: http.StatusForbidden, Code: err.Error()}
	case errors.Is(err, errSoon), errors.Is(err, errSessionOver), errors.Is(err, errFull):
		return problem{Status: http.StatusConflict, Code: err.Error()}
	case errors.Is(err, errFast):
		return errTooFast
	case errors.Is(err, errTries):
		return problem{Status: http.StatusTooManyRequests, Code: err.Error()}
	case errors.Is(err, store.ErrText):
		return problem{Status: http.StatusBadRequest, Code: errValue.Error()}
	case errors.Is(err, store.ErrNotFound):
		return problem{Status: http.StatusNotFound, Code: "not_found"}
	case errors.Is(err, store.ErrBusy), errors.Is(err, context.DeadlineExceeded):
		return problem{Status: http.StatusServiceUnavailable, Code: "busy"}
	}
	return problem{Status: http.StatusInternalServerError, Code: "internal"}
}

func writeProblem(w http.ResponseWriter, p problem) {
	p.Title = http.StatusText(p.Status)
	w.Header().Set("Content-Type", "application/problem+json")
	switch p.Status {
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", "2")
	case http.StatusServiceUnavailable:
		w.Header().Set("Retry-After", "1")
	}
	w.WriteHeader(p.Status)
	_, _ = w.Write(pack(p))
}

// Handler answers /live/v1/: what the pages of participants and screens ask for.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	open := func(pattern string, fn func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				if p == http.ErrAbortHandler { //nolint:errorlint // sentinel by contract
					panic(p)
				}
				s.Site.Log.Error("panic", "path", r.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				writeProblem(w, problem{Status: http.StatusInternalServerError, Code: "internal"})
			}()
			err := s.sameSite(r)
			if err == nil {
				err = fn(w, r)
			}
			if err == nil || r.Context().Err() != nil {
				return
			}
			p := problemFor(err)
			if p.Status == http.StatusInternalServerError {
				s.Site.Log.Error("live request failed", "method", r.Method, "path", r.URL.Path, "error", err)
			}
			writeProblem(w, p)
		})
	}
	open("GET /live/v1/find/{code}", s.serveFind)
	open("POST /live/v1/s/{session}/join", s.serveJoin)
	open("GET /live/v1/s/{session}/state", s.inside(s.serveState))
	open("GET /live/v1/s/{session}/updates", s.inside(s.serveUpdates))
	open("GET /live/v1/s/{session}/changes", s.inside(s.serveChanges))
	open("GET /live/v1/s/{session}/items/{interaction}", s.inside(s.serveItems))
	open("POST /live/v1/s/{session}/events", s.inside(s.serveEvents))
	open("POST /live/v1/s/{session}/writing", s.inside(s.serveWriting))
	open("GET /live/v1/s/{session}/results", s.serveResults)
	open("GET /live/v1/pictures/{picture}", s.servePicture)
	open("GET /live/v1/check", s.serveCheck)
	open("GET /live/v1/check/updates", s.serveSigns)
	open("/live/v1/", func(http.ResponseWriter, *http.Request) error { return store.ErrNotFound })
	return mux
}

// sameSite refuses what a page of another website sends in the name of a visitor.
func (s *Service) sameSite(r *http.Request) error {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return nil
	}
	if from := r.Header.Get("Sec-Fetch-Site"); from != "" && from != "same-origin" && from != "none" {
		return problem{Status: http.StatusForbidden, Code: "cross_site"}
	}
	return nil
}

// crowd is the address of a visitor for limits: with IPv6 one connection has more addresses than anyone
// can count. It is kept in memory only.
func (s *Service) crowd(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.TrustProxy {
		all := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := strings.TrimSpace(all[len(all)-1]); last != "" {
			host = last
		}
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if ip = ip.Unmap(); ip.Is6() {
		if p, err := ip.WithZone("").Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.String()
}

// body reads a request in JSON, strictly.
func body(w http.ResponseWriter, r *http.Request, most int64, into any) error {
	bad := problem{Status: http.StatusBadRequest, Code: "json_invalid"}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return problem{Status: http.StatusUnsupportedMediaType, Code: "json_needed"}
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	if err != nil || !utf8.Valid(b) || strictly(b, into) != nil {
		return bad
	}
	return nil
}

func answer(w http.ResponseWriter, b []byte) error {
	if b == nil {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(b) // a page that is gone by now asks again
	return nil
}

func (s *Service) serveFind(w http.ResponseWriter, r *http.Request) error {
	// Trying out codes is what this slows down. The pages of a full hall that waits for the beginning behind
	// one address ask for a code that exists, which counts less.
	from, code := "find|"+s.crowd(r), r.PathValue("code")
	if !s.limits.has(from, 1000, 10) {
		return errTooFast
	}
	if !plain(code) {
		return store.ErrNotFound
	}
	found, err := s.find(r.Context(), code)
	if err != nil {
		s.limits.allow(from, 1000, 10)
		return err
	}
	s.limits.take(from, 1000, 10, 0.1)
	return answer(w, pack(found))
}

func (s *Service) serveJoin(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Key      string `json:"key"`
		Name     string `json:"name"`
		Passcode string `json:"passcode"`
	}
	if err := body(w, r, 4<<10, &in); err != nil {
		return err
	}
	if !id.Valid(in.Key) {
		return wrong("key", "invalid")
	}
	from := s.crowd(r)
	if !s.limits.allow("join|"+from, 1000, 10) {
		return errTooFast
	}
	token, err := s.join(r.Context(), r.PathValue("session"), in.Key, in.Name, in.Passcode, from)
	if err != nil {
		return err
	}
	return answer(w, pack(struct {
		Token string `json:"token"`
	}{token}))
}

// visitor is a participant or a screen in a session.
type visitor struct {
	h      *hub
	to     audience
	kept   string // MAC of the token
	person string // of a participant
}

// inside lets in who shows the token of a participant or a screen.
func (s *Service) inside(fn func(http.ResponseWriter, *http.Request, visitor) error) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Live ")
		if !ok || len(token) != 43 {
			return errJoin
		}
		session := r.PathValue("session")
		h, release, err := s.hub(r.Context(), session)
		if errors.Is(err, store.ErrNotFound) {
			return errJoin
		}
		if err != nil {
			return err
		}
		defer release()
		if !h.inUse(r.Context()) {
			return store.ErrNotFound
		}
		kept := s.kept(session, token)
		v := visitor{h: h, kept: kept}
		h.pub.RLock()
		v.person = h.tokens[kept]
		screen := h.screens[kept]
		h.pub.RUnlock()
		if v.person == "" {
			if !screen || h.dark() {
				return errJoin
			}
			v.to = screens
		}
		if !s.limits.allow("visitor|"+kept, 60, 10) {
			return errTooFast
		}
		return fn(w, r, v)
	}
}

// dark reports whether screens show nothing any more: a day after the end.
func (h *hub) dark() bool {
	now := h.s.Site.Clock.Ms()
	h.mu.Lock()
	defer h.mu.Unlock()
	state, since := sessionState(h.session, now)
	return state == "ended" && since+screenFor < now
}

func (s *Service) serveState(w http.ResponseWriter, r *http.Request, v visitor) error {
	b, _, _, err := v.h.news(r.Context(), v.to, v.person, -1)
	if err != nil {
		return err
	}
	return answer(w, b)
}

func after(r *http.Request) int64 {
	n, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

func (s *Service) serveChanges(w http.ResponseWriter, r *http.Request, v visitor) error {
	if v.to == people {
		defer v.h.arrive(v.person, false)()
	}
	b, _, _, err := v.h.news(r.Context(), v.to, v.person, after(r))
	if err != nil {
		return err
	}
	return answer(w, b)
}

func (s *Service) serveUpdates(w http.ResponseWriter, r *http.Request, v visitor) error {
	if v.to == people {
		defer v.h.arrive(v.person, true)()
	}
	return s.stream(w, r, v)
}

type connection struct{}

// WithConnection lets streams notice when nobody is at the other end any more: a phone that lost its
// network says nothing. It is the ConnContext of the web server.
func WithConnection(ctx context.Context, c net.Conn) context.Context {
	return context.WithValue(ctx, connection{}, c)
}

// listening is the stream that a page has.
type listening struct {
	on  net.Conn
	end chan struct{}
}

// follow notes that a page listens, and ends the stream it had before: when a network has failed without a
// word, the old connection would count for a while, and there may be no room for others at the same address. With
// close it also ends that connection, which is only right if nobody but this visitor uses it. mine is closed when
// the page has yet another stream. The caller calls left at the end.
func (h *hub) follow(page string, on net.Conn, closing bool) (mine <-chan struct{}, left func()) {
	now := &listening{on, make(chan struct{})}
	h.pub.Lock()
	old := h.lines[page]
	h.lines[page] = now
	h.pub.Unlock()
	if old != nil {
		close(old.end)
		if closing && old.on != nil && old.on != on {
			c := old.on
			if t, ok := c.(interface{ NetConn() net.Conn }); ok {
				c = t.NetConn() // without a farewell, which nobody would hear
			}
			_ = c.Close()
		}
	}
	return now.end, func() {
		h.pub.Lock()
		defer h.pub.Unlock()
		if h.lines[page] == now {
			delete(h.lines, page)
		}
	}
}

// stream sends the news of a session for as long as the page listens (contracts/live-v1.md, section 5).
func (s *Service) stream(w http.ResponseWriter, r *http.Request, v visitor) error {
	ctx, c := r.Context(), http.NewResponseController(w)
	at := after(r)
	// Before the answer begins, so that an error can still be one.
	b, rev, wake, err := v.h.news(ctx, v.to, v.person, at)
	if err != nil {
		return err
	}
	if b == nil {
		b = v.h.whole(rev, nil, nil)
	}
	var replaced <-chan struct{}
	// Otherwise the system would try for a quarter of an hour to reach a phone that is gone, and count its
	// connection for all that time, while the phone is back with a new one.
	on, _ := ctx.Value(connection{}).(net.Conn)
	if on != nil {
		wire.GiveUpAfter(on, s.goneAfter)
	}
	if page := r.URL.Query().Get("page"); v.kept != "" && id.Valid(page) {
		mine, left := v.h.follow(v.kept+"|"+page, on, !s.TrustProxy)
		defer left()
		replaced = mine
	}
	eventStream(w)
	still := time.NewTicker(s.quiet)
	defer still.Stop()
	for {
		if b != nil {
			if _, err := fmt.Fprintf(w, "id: %d\ndata: %s\n\n", rev, b); err != nil {
				return nil
			}
			if c.Flush() != nil {
				return nil
			}
		}
		at = rev
		select {
		case <-ctx.Done():
			return nil
		case <-s.ended:
			return nil
		case <-replaced:
			return nil
		case <-still.C:
			if v.to == screens && v.h.dark() {
				return nil
			}
			if _, err := io.WriteString(w, ":\n\n"); err != nil || c.Flush() != nil {
				return nil
			}
			b = nil
			continue
		case <-wake:
		}
		if !v.h.active.Load() && v.to != hosts {
			return nil // the page asks again, and is told
		}
		if b, rev, wake, err = v.h.news(ctx, v.to, v.person, at); err != nil {
			return nil
		}
	}
}

func (s *Service) serveItems(w http.ResponseWriter, r *http.Request, v visitor) error {
	b, err := v.h.list(r.Context(), v.to, query(r))
	if err != nil {
		return err
	}
	return answer(w, b)
}

func query(r *http.Request) ListQuery {
	q := r.URL.Query()
	return ListQuery{Interaction: r.PathValue("interaction"), Part: q.Get("part"), Sort: q.Get("sort"), Group: q.Get("group"), State: q.Get("state"), Star: q.Get("star") == "1",
		Cursor: q.Get("cursor"), After: after(r)}
}

func (s *Service) serveEvents(w http.ResponseWriter, r *http.Request, v visitor) error {
	if v.to != people {
		return problem{Status: http.StatusForbidden, Code: "not_allowed"}
	}
	var in struct {
		Events []Event `json:"events"`
	}
	if err := body(w, r, 64<<10, &in); err != nil {
		return err
	}
	if len(in.Events) == 0 || len(in.Events) > maxEvents {
		return wrong("events", "range")
	}
	if !s.limits.many("events|"+v.person, 100, 5, len(in.Events)) {
		return errTooFast
	}
	results, err := v.h.send(r.Context(), &job{person: v.person, events: in.Events})
	if err != nil {
		return err
	}
	v.h.pub.Lock()
	rev := v.h.rev
	if slices.ContainsFunc(in.Events, func(e Event) bool { return e.Type == "item" }) {
		delete(v.h.writing, v.person)
	}
	v.h.pub.Unlock()
	return answer(w, pack(struct {
		Results []Result `json:"results"`
		Rev     int64    `json:"rev"`
	}{results, rev}))
}

// serveWriting takes notice that a participant is writing an entry. Nothing of it is kept.
func (s *Service) serveWriting(w http.ResponseWriter, r *http.Request, v visitor) error {
	if v.to != people {
		return problem{Status: http.StatusForbidden, Code: "not_allowed"}
	}
	var in struct {
		Interaction string `json:"interaction"`
	}
	if err := body(w, r, 1<<10, &in); err != nil {
		return err
	}
	if err := v.h.writes(v.person, in.Interaction); err != nil {
		return err
	}
	return answer(w, nil)
}

func (s *Service) servePicture(w http.ResponseWriter, r *http.Request) error {
	if !id.Valid(r.PathValue("picture")) {
		return store.ErrNotFound
	}
	var p store.LivePicture
	if err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		p, err = t.LivePicture(r.PathValue("picture"))
		return err
	}); err != nil {
		return err
	}
	f, err := s.Site.Blobs.Open(p.SHA)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", p.Type)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}

// Watch answers a host who follows a session: the same as for participants, with everything in it. The
// caller has checked their rights, and checks them again now and then as the answer is written.
func (s *Service) Watch(w http.ResponseWriter, r *http.Request, session, how string) error {
	h, release, err := s.hub(r.Context(), session)
	if err != nil {
		return err
	}
	defer release()
	v := visitor{h: h, to: hosts}
	switch how {
	case "state":
		return s.serveState(w, r, v)
	case "changes":
		return s.serveChanges(w, r, v)
	case "items":
		return s.serveItems(w, r, v)
	}
	return s.stream(w, r, v)
}
