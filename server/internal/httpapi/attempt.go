// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// On a weak connection a request can arrive while its answer gets lost. The person sees that it did not
// work and tries again, and a message is sent twice or a list has every row two times. So a page gives
// each thing it wants done a name, in X-Obhijatra-Attempt, and keeps it until it has an answer. Under
// the same name nothing is done twice: the second request gets the answer that the first one had, with
// X-Obhijatra-Repeated. What only looks needs no name, and never waits for a change that is being saved.

// errArrived is for a second try when there is no answer to give: the first one is still at work or broke
// off in the middle, or it asked for something else.
var errArrived = Problem{Status: http.StatusConflict, Code: "arrived_before"}

// once does the work of a route and returns its answer. When an earlier request of the same attempt has
// done it, nothing is saved and the answer is the earlier one.
func (a *API) once(r *Req, work func() ([]byte, error)) ([]byte, error) {
	name := strings.ToLower(r.Header.Get("X-Obhijatra-Attempt")) // some programs write a UUID in capital letters
	if name == "" || r.access.public || r.access.secret || r.Method == http.MethodGet {
		return work()
	}
	if !id.Valid(name) {
		return nil, Problem{Status: http.StatusBadRequest, Code: "text_invalid"}
	}
	request := a.fingerprint(r)
	r.Body = readBody{io.TeeReader(r.Body, request), r.Body}
	mine := store.Attempt{Account: r.Account.ID, ID: name, Run: id.Random()}
	ctx := r.Ctx() // what the route asks of r later is about the thing as it was before the first try

	// Before the work looks at anything. What it is to change has changed, so it would find nothing left to
	// do, or tell the person that somebody was faster.
	if was, known, err := a.earlier(ctx, r, mine, request); known || err != nil {
		return was, err
	}
	noted := false
	r.Request = r.WithContext(store.Also(ctx, func(t *store.Tx) (err error) {
		if t.Reading() {
			return nil // much is read, in parts, and each is checked
		}
		// Nothing is saved before the body was read to its end: see guard.
		mine.Request = request.String()
		noted, err = t.BeginAttempt(mine, a.Site.Clock.Ms())
		if err == nil && !noted {
			err = errArrived
		}
		return err
	}))
	out, err := work()
	if !noted {
		// The first try may have been at work when this one began, and be done by now.
		if was, known, err := a.earlier(ctx, r, mine, request); known {
			return was, err
		}
	} else if err == nil {
		a.keep(r, mine, out)
	}
	return out, err
}

// earlier returns the answer to an earlier request of the attempt mine; known says whether there was one.
func (a *API) earlier(ctx context.Context, r *Req, mine store.Attempt, request *fingerprint) (answer []byte, known bool, err error) {
	var was store.Attempt
	err = a.Site.DB.Read(ctx, func(t *store.Tx) error {
		// The answer is for somebody who may still have it.
		if err := t.Check(); err != nil {
			return err
		}
		was, err = t.Attempt(mine.Account, mine.ID)
		return err
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	// Only to compare it. No route takes more than a correction does.
	if err := r.atMost(maxCorrection); err != nil {
		return nil, true, err
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return nil, true, badUpload(err)
	}
	if was.Request != request.String() || was.Answer == nil {
		return nil, true, errArrived
	}
	r.W.Header().Set("X-Obhijatra-Repeated", "1")
	answer, err = a.Site.Keys.DecryptSecret(answerOf(mine), was.Answer)
	return answer, true, err
}

type readBody struct {
	io.Reader
	io.Closer
}

// fingerprint tells whether two requests ask for the same thing. The body is written to it.
type fingerprint struct {
	hash.Hash
	// boundary is what the browser puts between the parts of a form. It makes up another one each time, so
	// it is left out.
	boundary []byte
	rest     []byte // the end of what was written, which may be the beginning of a boundary
}

func (a *API) fingerprint(r *Req) *fingerprint {
	// With a key, because a request can hold a password, and a plain hash of that is soon guessed.
	f := &fingerprint{Hash: hmac.New(sha256.New, a.Site.Keys.MAC("attempt"))}
	// A key does not get the answer that its owner had, nor that of another key.
	_, _ = io.WriteString(f.Hash, r.Who.Via+" "+r.Method+" "+r.URL.String()+"\n")
	if _, about, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil {
		f.boundary = []byte(about["boundary"])
	}
	return f
}

func (f *fingerprint) Write(p []byte) (int, error) {
	if len(f.boundary) == 0 {
		return f.Hash.Write(p)
	}
	f.rest = append(f.rest, p...)
	for {
		before, after, found := bytes.Cut(f.rest, f.boundary)
		if !found {
			break
		}
		_, _ = f.Hash.Write(before)
		f.rest = after
	}
	sure := max(0, len(f.rest)-len(f.boundary)+1)
	_, _ = f.Hash.Write(f.rest[:sure])
	f.rest = append(f.rest[:0], f.rest[sure:]...)
	return len(p), nil
}

// String is only for when the body has ended.
func (f *fingerprint) String() string {
	_, _ = f.Hash.Write(f.rest)
	f.rest = nil
	return hex.EncodeToString(f.Sum(nil))
}

// answerOf is the place of an answer in the database. It is encrypted, because it can hold a link that
// lets somebody in.
func answerOf(m store.Attempt) string { return "attempts|answer|" + m.Account + "|" + m.ID }

// keep notes the answer for another try. The work is saved by now, so nothing that goes wrong here may
// change what the person is told.
func (a *API) keep(r *Req, m store.Attempt, answer []byte) {
	var err error
	if m.Answer, err = a.Site.Keys.EncryptSecret(answerOf(m), answer); err == nil {
		// Unchecked, and also when the visitor is gone: that is what it is for.
		ctx := store.Unchecked(context.WithoutCancel(r.Context()))
		err = a.Site.DB.Write(ctx, func(t *store.Tx) error { return t.EndAttempt(m) })
	}
	if err != nil {
		a.Site.Log.Warn("an answer was not kept for another try", "path", r.URL.Path, "error", err)
	}
}
