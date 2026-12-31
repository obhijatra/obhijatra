// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package live runs live sessions: polls, quizzes, word clouds, ideas and questions of an audience that
// answers at the same moment (contracts/live-v1.md).
//
// One running program serves one database. So a session that is in use is kept in memory, in a hub, and every
// change to it goes through that hub.
package live

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/recent"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// DefaultMost is how many participants a session may have unless the operator says otherwise.
const DefaultMost = 2000

// Service runs the sessions of a server. Make one with New: all parts of the program must use the same.
type Service struct {
	Site *site.Site
	// Most is how many participants a session may have.
	Most int
	// TrustProxy takes the visitor's address from X-Forwarded-For, as in osp.Server.
	TrustProxy bool

	mu     sync.Mutex
	hubs   map[string]*hub
	limits *limits
	ended  chan struct{} // closed when the server stops
	end    sync.Once

	tokenKey, macKey []byte
	// goneAfter is how long a page that listens may acknowledge nothing. It is as long as such a page waits
	// for a sign of the server.
	goneAfter time.Duration
	// quiet is how often a stream says that it is still there.
	quiet time.Duration
}

// New makes the service of a site.
func New(s *site.Site) *Service {
	return &Service{Site: s, Most: DefaultMost, hubs: map[string]*hub{}, limits: &limits{s.Clock, recent.New[bucket](100_000)}, ended: make(chan struct{}), goneAfter: 40 * time.Second, quiet: 25 * time.Second,
		tokenKey: s.Keys.MAC("live/token"), macKey: s.Keys.MAC("live/kept-token")}
}

// Stop ends all streams, so that the server can stop. Pages connect again when it is back.
func (s *Service) Stop() { s.end.Do(func() { close(s.ended) }) }

// hub returns a session in memory, which stays there until release is called.
func (s *Service) hub(ctx context.Context, session string) (h *hub, release func(), err error) {
	if !id.Valid(session) {
		return nil, nil, store.ErrNotFound
	}
	s.mu.Lock()
	h = s.hubs[session]
	if h == nil {
		h = s.newHub(session)
		s.hubs[session] = h
	}
	h.users++
	s.mu.Unlock()
	if err := h.load(ctx); err != nil {
		s.release(h)
		return nil, nil, err
	}
	return h, func() { s.release(h) }, nil
}

// hold keeps a hub in memory that is there. It says false if it was dropped.
func (s *Service) hold(h *hub) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hubs[h.id] != h {
		return false
	}
	h.users++
	return true
}

func (s *Service) release(h *hub) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.users--; h.users > 0 {
		return
	}
	if !h.loaded.Load() {
		delete(s.hubs, h.id)
		return
	}
	if h.idle != nil {
		h.idle.Reset(hubIdle)
		return
	}
	h.idle = time.AfterFunc(hubIdle, func() {
		s.mu.Lock()
		dropped := h.users == 0 && s.hubs[h.id] == h
		if dropped {
			delete(s.hubs, h.id)
		}
		s.mu.Unlock()
		if dropped {
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.timer != nil {
				h.timer.Stop() // it would keep the hub in memory
			}
		}
	})
}

// drop forgets a session that was deleted.
func (s *Service) drop(h *hub) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hubs[h.id] == h {
		delete(s.hubs, h.id)
	}
}

// Problems that the page of a participant has to tell apart.
var (
	errJoin        = errors.New("join_again")
	errPasscode    = errors.New("passcode_wrong")
	errTries       = errors.New("passcode_tries") // too many wrong ones from this address
	errNameNeeded  = errors.New("name_needed")
	errSoon        = errors.New("session_soon")
	errSessionOver = errors.New("session_ended")
	errFull        = errors.New("session_full")
)

// token is what a participant with this key shows to the server. The same key gives the same token, so
// joining can be repeated.
func (s *Service) token(session, key string) string {
	return base64.RawURLEncoding.EncodeToString(mac(s.tokenKey, session, key))
}

// kept is the form in which the database has a token.
func (s *Service) kept(session, token string) string {
	return hex.EncodeToString(mac(s.macKey, session, token))
}

func mac(key []byte, session, what string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(session + "|" + what))
	return m.Sum(nil)
}

// Found is what somebody with a code gets to know before joining.
type Found struct {
	Session  string `json:"session"`
	Name     string `json:"name"`
	Place    string `json:"place"`
	State    string `json:"state"`
	OpensAt  int64  `json:"opens_at"`
	ClosesAt int64  `json:"closes_at"`
	Passcode bool   `json:"passcode"`
	Names    string `json:"names"`
	Language string `json:"language"`
	KeepDays int64  `json:"keep_days"`
	Time     int64  `json:"time"`
}

// Code brings a code into the form in which it is kept: capitals and spaces do not matter.
func Code(typed string) string {
	return strings.ToLower(strings.Join(strings.Fields(typed), ""))
}

func (s *Service) find(ctx context.Context, code string) (out Found, err error) {
	return out, s.Site.DB.Read(ctx, func(t *store.Tx) error {
		l, err := t.LiveSessionWithCode(Code(code))
		if err != nil {
			return err
		}
		now := s.Site.Clock.Ms()
		state, _ := sessionState(l, now)
		out = Found{l.ID, l.Name, l.Place, state, l.OpensAt, l.ClosesAt, len(l.Passcode) > 0, l.Names, l.Language, l.KeepDays, now}
		return nil
	})
}

// join lets somebody in and returns their token.
func (s *Service) join(ctx context.Context, session, key, name, passcode, from string) (string, error) {
	h, release, err := s.hub(ctx, session)
	if err != nil {
		return "", err
	}
	defer release()
	if !h.active.Load() {
		return "", store.ErrNotFound
	}
	token := s.token(session, key)
	in := &joining{kept: s.kept(session, token), name: name, passcode: passcode, from: from}
	h.pub.RLock()
	_, there := h.tokens[in.kept]
	h.pub.RUnlock()
	if there {
		return token, nil
	}
	_, err = h.send(ctx, &job{join: in})
	return token, err
}

// joining is somebody who wants to come in.
type joining struct{ kept, name, passcode, from string }

// admit decides whether somebody may join. The caller holds h.mu.
func (h *hub) admit(in *joining) (store.LivePerson, error) {
	p := store.LivePerson{ID: id.Random(), Session: h.id, Token: in.kept}
	switch state, _ := sessionState(h.session, h.s.Site.Clock.Ms()); state {
	case "draft":
		return p, store.ErrNotFound
	case "soon":
		return p, errSoon
	case "ended":
		return p, errSessionOver
	}
	if len(h.session.Passcode) > 0 {
		tries := "passcode|" + h.id + "|" + in.from
		if !h.s.limits.has(tries, h.s.wrongPasscodes(), 1) {
			return p, errTries
		}
		right, err := h.s.passcode(h.session)
		if err != nil {
			return p, err
		}
		if !hmac.Equal([]byte(line(in.passcode)), []byte(right)) {
			h.s.limits.allow(tries, h.s.wrongPasscodes(), 1)
			return p, errPasscode
		}
	}
	var err error
	if p.Name, err = h.naming(in.name); err != nil && p.Name == "" {
		err = errNameNeeded
	}
	return p, err
}

// passcode returns what participants have to type, or nothing.
func (s *Service) passcode(l store.LiveSession) (string, error) {
	if len(l.Passcode) == 0 {
		return "", nil
	}
	b, err := s.Site.Keys.DecryptSecret("live passcode "+l.ID, l.Passcode)
	return string(b), err
}

// wrongPasscodes is how many wrong passcodes one address can send at once, and then one a second. A hall full of
// people can have one address, and one in ten of them may mistype it.
func (s *Service) wrongPasscodes() float64 { return max(20, float64(s.Most)/10) }

// limits holds a token bucket for each key, in memory.
type limits struct {
	clock   clock.Clock
	buckets *recent.Map[bucket]
}

type bucket struct {
	used float64 // tokens taken and not yet given back
	at   int64
}

// allow takes one token from key's bucket, which holds burst tokens and gains perSecond.
func (l *limits) allow(key string, burst, perSecond float64) bool {
	return l.take(key, burst, perSecond, 1)
}

// many is allow for n tokens at once.
func (l *limits) many(key string, burst, perSecond float64, n int) bool {
	return l.take(key, burst, perSecond, float64(n))
}

// has is allow without taking anything.
func (l *limits) has(key string, burst, perSecond float64) bool {
	return l.take(key, burst, perSecond, 0)
}

func (l *limits) take(key string, burst, perSecond, n float64) (ok bool) {
	now := l.clock.Ms()
	l.buckets.Change(key, func(b *bucket) {
		b.used = max(0, b.used-float64(max(0, now-b.at))/1000*perSecond) // the clock may have been set back
		b.at = now
		if ok = b.used+max(n, 1) <= burst; ok {
			b.used += n
		}
	})
	return ok
}
