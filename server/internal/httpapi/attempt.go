// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// On a weak connection a request can arrive while its answer gets lost. The person sees that it did not
// work and tries again, and a message is sent twice or a list has every row two times. So a page gives
// each thing it wants done a name, in X-Obhijatra-Attempt, and keeps it until it has an answer. Under
// the same name nothing is done twice: the second request gets the answer that the first one had, with
// X-Obhijatra-Repeated.

// errArrived is for a second try when there is no answer to give: the first one is still at work or broke
// off in the middle, or it asked for something else.
var errArrived = Problem{Status: http.StatusConflict, Code: "arrived_before"}

// repeated ends a request whose work was done before.
type repeated struct{ answer []byte }

func (repeated) Error() string { return "this was done before" }

// once does the work of a route and returns its answer. When an earlier request of the same attempt has
// done it, nothing is saved and the answer is the earlier one.
func (a *API) once(r *Req, work func() ([]byte, error)) ([]byte, error) {
	name := r.Header.Get("X-Obhijatra-Attempt")
	if name == "" || r.access.public || r.Method == http.MethodGet {
		return work()
	}
	if !id.Valid(name) {
		return nil, Problem{Status: http.StatusBadRequest, Code: "text_invalid"}
	}
	// With a key, because a request can hold a password, and a plain hash of that is soon guessed.
	request := hmac.New(sha256.New, a.Site.Keys.MAC("attempt"))
	_, _ = io.WriteString(request, r.Method+" "+r.URL.String()+"\n")
	r.Body = readBody{io.TeeReader(r.Body, request), r.Body}
	mine := store.Attempt{Account: r.Account.ID, ID: name, Run: id.Random()}
	r.Request = r.WithContext(store.Also(r.Context(), func(t *store.Tx) error {
		// Nothing is saved before the body was read to its end: see guard.
		mine.Request = hex.EncodeToString(request.Sum(nil))
		was, err := t.BeginAttempt(mine, a.Site.Clock.Ms())
		if err == nil && was.Run != mine.Run {
			err = a.repeat(mine, was)
		}
		return err
	}))
	out, err := work()
	if was := (repeated{}); errors.As(err, &was) {
		r.W.Header().Set("X-Obhijatra-Repeated", "1")
		return was.answer, nil
	}
	if err == nil {
		a.keep(r, mine, out)
	}
	return out, err
}

// repeat returns what ends a request that asks for the same as was, as an error.
func (a *API) repeat(mine, was store.Attempt) error {
	if was.Request != mine.Request || was.Answer == nil {
		return errArrived
	}
	answer, err := a.Site.Keys.DecryptSecret(answerOf(mine), was.Answer)
	if err != nil {
		return err
	}
	return repeated{answer}
}

type readBody struct {
	io.Reader
	io.Closer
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
