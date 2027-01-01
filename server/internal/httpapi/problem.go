// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Problem is an error answer (RFC 9457). The website shows the wording it has for Code; Detail is
// for logs and developers and never holds secrets or answers.
type Problem struct {
	Status int `json:"status"`
	// Code is a word for what went wrong. It keeps its meaning; new ones are added.
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
	// Fields has the codes of the parts that were wrong, by their names, when Code is "invalid".
	Fields map[string]string `json:"fields,omitempty"`
	// wait is after how many seconds it makes sense to ask again, where that is not the usual time.
	wait int
}

func (p Problem) Error() string { return p.Code + ": " + p.Detail }

// Invalid is a problem with one field of a form.
func Invalid(field, code string) Problem {
	return Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: map[string]string{field: code}}
}

var peopleProblems = map[error]Problem{
	people.ErrLogin:         {Status: 401, Code: "login_failed"},
	people.ErrLocked:        {Status: 429, Code: "login_locked"},
	people.ErrCodeNeeded:    {Status: 401, Code: "second_step_needed"},
	people.ErrCodeWrong:     {Status: 401, Code: "second_step_wrong"},
	people.ErrCodeInvalid:   {Status: 410, Code: "code_invalid"},
	people.ErrAlreadySetUp:  {Status: 409, Code: "already_set_up"},
	people.ErrLastOwner:     {Status: 409, Code: "last_owner"},
	people.ErrOwnGrant:      {Status: 409, Code: "own_grant"},
	people.ErrRoleInUse:     {Status: 409, Code: "role_in_use"},
	people.ErrRoleGiven:     {Status: 409, Code: "role_already_given"},
	people.ErrDisabled:      {Status: 409, Code: "account_disabled"},
	people.ErrSecondStep:    {Status: 409, Code: "person_needs_second_step", Detail: "this person must first add a second step"}, // "second_step_required" is about whoever is asking
	people.ErrOwnPassword:   {Status: 409, Code: "own_password"},
	people.ErrNotCollecting: Invalid("person", "not_collecting"),
	people.ErrPasswordShort: Invalid("password", "password_short"),
	people.ErrPasswordWeak:  Invalid("password", "password_common"),
	people.ErrPasswordWrong: Invalid("current", "password_wrong"),
	people.ErrEmail:         Invalid("email", "email_invalid"),
	people.ErrEmailTaken:    Invalid("email", "email_taken"),
	people.ErrRoleTaken:     Invalid("name", "role_name_taken"),
	people.ErrName:          Invalid("name", "name_invalid"),
	people.ErrRole:          Invalid("role", "role_invalid"),
	people.ErrKeyInvalid:    {Status: 401, Code: "api_key_invalid"},
	people.ErrKeysFull:      {Status: 409, Code: "too_many_keys"},
	people.ErrKeyCaps:       Invalid("capabilities", "key_rights"),
	people.ErrKeyEnd:        Invalid("expires_at", "key_end"),
}

// problemHooks let feature files add their own error types.
var problemHooks []func(error) (Problem, bool)

func problemFor(err error) Problem {
	var p Problem
	if errors.As(err, &p) {
		return p
	}
	for e, p := range peopleProblems {
		if errors.Is(err, e) {
			return p
		}
	}
	for _, h := range problemHooks {
		if p, ok := h(err); ok {
			return p
		}
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, blob.ErrNotFound):
		return Problem{Status: 404, Code: "not_found"}
	case errors.Is(err, authz.ErrDenied):
		return Problem{Status: 403, Code: "not_allowed"}
	case errors.Is(err, context.Canceled):
		// The visitor left. Nobody reads this, and it is no fault of the server.
		return Problem{Status: 499, Code: "left"}
	case errors.Is(err, site.ErrFull):
		return Problem{Status: 503, Code: "disk_full"}
	case errors.Is(err, crypto.ErrBusy), errors.Is(err, store.ErrBusy):
		return Problem{Status: 503, Code: "busy"}
	case errors.Is(err, authz.ErrOutlasts):
		return Invalid("expires_at", "after_yours")
	case errors.Is(err, store.ErrConflict):
		return Problem{Status: 409, Code: "conflict"}
	case errors.Is(err, store.ErrText):
		return Problem{Status: 422, Code: "text_invalid"}
	case errors.Is(err, store.ErrIDLength):
		return Problem{Status: 422, Code: "id_too_long"}
	case errors.Is(err, blob.ErrTooLarge), errors.As(err, &tooBig):
		return Problem{Status: 413, Code: "too_large"}
	}
	return Problem{Status: 500, Code: "internal"}
}

func writeProblem(w http.ResponseWriter, p Problem) {
	b, _ := json.Marshal(p)
	for _, about := range []string{"Content-Disposition", "Content-Length", "Content-Range", "Accept-Ranges", "ETag"} {
		w.Header().Del(about) // of the file that is not sent after all
	}
	w.Header().Set("Content-Type", "application/problem+json")
	// The answer to HEAD has no body, and a page that asks so before a download must still say what is wrong.
	w.Header().Set("X-Obhijatra-Problem", p.Code)
	wait := p.wait
	switch {
	case wait > 0:
	case p.Status == http.StatusTooManyRequests:
		wait = 30
	case p.Status == http.StatusServiceUnavailable && p.Code == "disk_full":
		wait = 600
	case p.Status == http.StatusServiceUnavailable:
		wait = 2
	}
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
	}
	w.WriteHeader(p.Status)
	_, _ = w.Write(b)
}
