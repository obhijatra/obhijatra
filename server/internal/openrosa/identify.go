// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"crypto/hmac"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const (
	// A network may try so many wrong passwords at once, and then one more every ten seconds. Nobody guesses
	// 24 random letters that way or any other; this keeps the noise down.
	triesAtOnce   = 30
	triesPerMilli = 1.0 / 10_000
	// knownFor is how long the server remembers from which network a phone has signed in; see blocked.
	knownFor = 24 * time.Hour
	// usedEvery is how often the server notes at most that a phone was there.
	usedEvery = time.Minute
)

// bucket counts wrong tries. It empties slowly.
type bucket struct {
	wrong float64
	at    int64
}

func (b *bucket) leak(now int64) {
	b.wrong = max(0, b.wrong-float64(max(0, now-b.at))*triesPerMilli) // the clock may have been set back
	b.at = now
}

// claim is a user name and how to check what came with it.
type claim struct {
	username string
	right    func(secret string) bool
	// stale means that the app used a nonce that is not good any more. With the right password it only has to
	// try again.
	stale bool
}

// identify finds out whose phone this is (contract, section 1). Whether a user name exists shows neither in the
// answer nor in how long it takes.
func (s *Server) identify(r *request) error {
	c, err := s.claim(r)
	if err != nil {
		return s.ask(r, err, false)
	}
	now := s.Site.Clock.Ms()
	pair := c.username + " " + r.network
	if s.blocked(r.network, pair, now) {
		return errTries
	}
	var app store.SurveyApp
	var ended error
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		if app, err = s.find(t, c); err == nil && app.ID != "" {
			r.who, ended = s.principal(t, app)
		}
		return err
	})
	switch {
	case err != nil:
		return err
	case app.ID == "":
		s.tries.Change(r.network, func(b *bucket) { b.leak(now); b.wrong++ })
		return s.ask(r, errWrong, false)
	}
	// From here on the password was right. So nothing counts as a wrong try, and the answer can say more.
	s.known.Change(pair, func(at *int64) { *at = now })
	if ended != nil {
		if !errors.Is(ended, errEnded) {
			return ended
		}
		return s.ask(r, ended, false)
	}
	if c.stale {
		drain(r)
		return s.ask(r, errSignIn, true)
	}
	r.app = app
	s.noteUse(r, now)
	return nil
}

// blocked reports whether too many wrong passwords came from a network. Whole districts can share one address of
// a mobile network. So a phone that has signed in from there within a day goes on, whatever others do.
func (s *Server) blocked(network, pair string, now int64) bool {
	full := false
	s.tries.Change(network, func(b *bucket) { b.leak(now); full = b.wrong >= triesAtOnce })
	if !full {
		return false
	}
	at := s.known.Get(pair)
	return at == 0 || now-at > knownFor.Milliseconds()
}

// find returns the access that a claim proves, or one without an ID. A name that does not exist is checked like
// one that does.
func (s *Server) find(t *store.Tx, c claim) (store.SurveyApp, error) {
	nobody := store.SurveyApp{Secret: s.nobody}
	app := nobody
	if maybeUsername(c.username) {
		found, err := t.SurveyAppByUser(c.username)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nobody, err
		}
		if err == nil {
			app = found
		}
	}
	secret, err := s.Site.Keys.DecryptSecret(secretPlace(app.ID), app.Secret)
	if err != nil {
		return nobody, err
	}
	if !c.right(string(secret)) {
		return nobody, nil
	}
	return app, nil
}

// principal returns the person in whose name a phone sends records, with the rights that they have now, or
// errEnded.
func (s *Server) principal(t *store.Tx, app store.SurveyApp) (authz.Principal, error) {
	now := s.Site.Clock.Ms()
	if app.Ended(now) {
		return authz.Principal{}, errEnded
	}
	a, err := t.Account(app.Account)
	if err != nil {
		return authz.Principal{}, err
	}
	if a.Status != "active" {
		return authz.Principal{}, errEnded
	}
	who, err := t.Principal(a, now)
	return who.OnSurveyApp(app.ID, app.Project), err
}

// claim reads the user name and the proof of a request. An error is what the app is told.
func (s *Server) claim(r *request) (c claim, err error) {
	given := r.Header.Values("Authorization")
	if len(given) == 0 {
		return c, errSignIn
	}
	if len(given) > 1 || len(given[0]) > maxAuthorization {
		return c, errWrong
	}
	scheme, rest, _ := strings.Cut(given[0], " ")
	switch {
	case strings.EqualFold(scheme, "Digest"):
		d, ok := parseDigest(rest)
		if !ok || !sameAddress(d.uri, r.URL) {
			return c, errWrong
		}
		age := nonceTime
		if r.Method == http.MethodPost {
			age = sendingTime
		}
		return claim{username: d.username, stale: !s.nonces.good(d.nonce, s.Site.Clock.Ms(), age),
			right: func(secret string) bool { return d.right(secret, r.Method) }}, nil
	case strings.EqualFold(scheme, "Basic"):
		// Over a connection that is not encrypted the password has just been shown to everybody on the way.
		// Nothing can undo that, but it does not open anything either.
		if !s.secure(r.Request) {
			return c, errSignIn
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rest))
		username, password, ok := strings.Cut(string(b), ":")
		if err != nil || !ok {
			return c, errWrong
		}
		return claim{username: username, right: func(secret string) bool {
			return hmac.Equal([]byte(secretOf(username, password)), []byte(secret))
		}}, nil
	}
	return c, errWrong
}

// ask returns a refusal and says how the app can prove who it is. Digest comes first, because apps take the first
// that they know.
func (s *Server) ask(r *request, why error, stale bool) error {
	digest := `Digest realm="` + realm + `", qop="auth", algorithm=MD5, nonce="` + s.nonces.make(s.Site.Clock.Ms()) + `"`
	if stale {
		digest += ", stale=true"
	}
	h := r.w.Header()
	h.Add("WWW-Authenticate", digest)
	if s.secure(r.Request) {
		h.Add("WWW-Authenticate", `Basic realm="`+realm+`", charset="UTF-8"`)
	}
	return why
}

// noteUse keeps when a phone was last there and what its app says about itself. A fault here is none of the
// phone's business.
func (s *Server) noteUse(r *request, now int64) {
	if at := r.app.LastUsedAt; at <= now && now-at < usedEvery.Milliseconds() {
		return
	}
	app, phone := saidByApp(r.UserAgent()), saidByApp(r.URL.Query().Get("deviceID"))
	err := s.Site.DB.Write(r.Context(), func(t *store.Tx) error { return t.SurveyAppUsed(r.app.ID, app, phone, now) })
	if err != nil && r.Context().Err() == nil {
		s.Site.Log.Warn("could not note that a phone with another survey app was there", "error", err)
	}
}

// saidByApp cuts what an app says about itself to a text that can be stored and shown.
func saidByApp(text string) string {
	if !utf8.ValidString(text) {
		return ""
	}
	text = strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, text))
	if r := []rune(text); len(r) > 200 {
		return string(r[:200])
	}
	return text
}
