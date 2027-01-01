// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net/http"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/hooks"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// HookOut is a webhook, which tells another program what happens to records (contracts/webhooks-v1.md).
type HookOut struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	// Form is empty for all forms of the project.
	Form string `json:"form"`
	// Events are some of record.received, record.changed, record.reviewed, record.deleted and record.restored.
	Events []string `json:"events"`
	// Answers is all, chosen (only Fields) or none.
	Answers string   `json:"answers"`
	Fields  []string `json:"fields"`
	// Headers are the names of the headers that it sends along. Nobody is shown what is in them.
	Headers []string `json:"headers"`
	// Status is active, paused (by a person) or stopped (by the server). StoppedWhy is then unreachable, gone if
	// the other program said that it does not want to hear anything any more, or restored if the server was put back
	// from a backup, so that somebody has to look first.
	Status     string `json:"status"`
	StoppedWhy string `json:"stopped_why"`
	// Failures is how often in a row the other program could not be reached, and RestUntil when the server tries again.
	Failures  int64 `json:"failures"`
	RestUntil int64 `json:"rest_until"`
	// Refused is how many tries in a row the other program has answered without taking the message.
	Refused int64 `json:"refused"`
	// Waiting counts the messages that wait, and Missed those that were not kept because too many waited.
	Waiting int64 `json:"waiting"`
	Missed  int64 `json:"missed"`
	// OldSecretUntil is until when messages are signed with an earlier secret as well, or 0.
	OldSecretUntil int64  `json:"old_secret_until"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
	LastOKAt       int64  `json:"last_ok_at"`
	Revision       string `json:"revision"`
}

// HooksOut lists the webhooks of a project, the oldest first.
type HooksOut struct {
	Hooks []HookOut `json:"hooks"`
	// Most is how many a project can have.
	Most int `json:"most"`
	// MayAnswers says that the person may make webhooks that send answers.
	MayAnswers bool `json:"may_answers"`
}

// HookNew makes a webhook.
type HookNew struct {
	Name    string       `json:"name"`
	URL     string       `json:"url"`
	Form    string       `json:"form"`
	Events  []string     `json:"events"`
	Answers string       `json:"answers"`
	Fields  []string     `json:"fields"`
	Headers []HookHeader `json:"headers"`
}

// HookHeader is a header to send along. Without a value the webhook keeps the one that it has under this name, which
// only works while its address stays the same.
type HookHeader struct {
	Name  string  `json:"name"`
	Value *string `json:"value,omitempty"`
}

// HookIn changes a webhook that still is as the page saw it.
type HookIn struct {
	HookNew
	Revision string `json:"revision"`
}

// HookMade is a new webhook with its secret, which is shown only here.
type HookMade struct {
	Hook   HookOut `json:"hook"`
	Secret string  `json:"secret"`
}

// HookSecret is a new secret, which is shown only here.
type HookSecret struct {
	Secret string `json:"secret"`
}

// HookMessage is something that a webhook had to say, and what became of it.
type HookMessage struct {
	ID string `json:"id"`
	// Kind is one of the events, or test.
	Kind string `json:"kind"`
	// Record and Form are IDs; the record can be gone by now.
	Record string `json:"record"`
	Form   string `json:"form"`
	Rev    int64  `json:"rev"`
	// State is waiting, done or failed.
	State    string `json:"state"`
	Attempts int64  `json:"attempts"`
	// Next is when a waiting message is sent, if its webhook does not rest or stand still then.
	Next int64 `json:"next"`
	// Status is that of the last answer, or 0 when none came; Problem says why, as a code.
	Status  int64  `json:"status"`
	Problem string `json:"problem"`
	// Answer is the beginning of the last answer. Hidden says that there is one that this person may not see,
	// because it can repeat answers of a record.
	Answer     string `json:"answer"`
	Hidden     bool   `json:"hidden"`
	TookMs     int64  `json:"took_ms"`
	TriedAt    int64  `json:"tried_at"`
	CreatedAt  int64  `json:"created_at"`
	FinishedAt int64  `json:"finished_at"`
}

// HookMessages is a page of messages, the newest first.
type HookMessages struct {
	Messages []HookMessage `json:"messages"`
	More     bool          `json:"more"`
}

// HookAgain says how many messages are sent once more.
type HookAgain struct {
	Messages int64 `json:"messages"`
}

const hookMessagesPage = 50

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		var r hooks.Refused
		switch {
		case errors.As(err, &r):
			return Invalid(r.Field, r.Why), true
		case errors.Is(err, hooks.ErrTooMany), errors.Is(err, hooks.ErrNotFinished):
			return Problem{Status: http.StatusConflict, Code: err.Error()}, true
		case errors.Is(err, hooks.ErrAnswers):
			return Problem{Status: http.StatusForbidden, Code: err.Error()}, true
		}
		return Problem{}, false
	})
}

func ofHook(t *store.Tx, r *http.Request) (string, error) {
	h, err := t.Hook(r.PathValue("hook"))
	return h.Project, err
}

func (a *API) hookRoutes() {
	const all, one = "/api/v1/projects/{project}/hooks", "/api/v1/hooks/{hook}"
	manage := Project(authz.HooksManage, ofHook)
	route(a, "GET "+all, Project(authz.HooksManage, InPath), func(r *Req, _ None) (out HooksOut, err error) {
		out = HooksOut{Hooks: []HookOut{}, Most: hooks.Max, MayAnswers: hooks.MaySendAnswers(r.Who, r.Project)}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			hs, err := t.Hooks(r.Project)
			for _, h := range hs {
				o, err := a.hookOut(h)
				if err != nil {
					return err
				}
				out.Hooks = append(out.Hooks, o)
			}
			return err
		})
		return out, err
	})
	// Answers can leave the server by a webhook from now on, so making and changing one asks for the password again.
	route(a, "POST "+all, Project(authz.HooksManage, InPath).Confirmed().NeverKept(), func(r *Req, in HookNew) (out HookMade, err error) {
		h, secret, err := a.Hooks.Make(r.Ctx(), r.Scope, in.draft(), r.Origin.IP)
		if err != nil {
			return out, err
		}
		out.Secret = secret
		out.Hook, err = a.oneHook(r, h.ID)
		return out, err
	})
	route(a, "GET "+one, manage, func(r *Req, _ None) (HookOut, error) {
		return a.oneHook(r, r.Path("hook"))
	})
	route(a, "PUT "+one, manage.Confirmed(), func(r *Req, in HookIn) (HookOut, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			h, err := t.Hook(r.Path("hook"))
			if err != nil {
				return "", err
			}
			o, err := a.hookOut(h)
			return o.Revision, err
		})
		if err := a.Hooks.Change(r.Ctx(), r.Scope, r.Path("hook"), in.draft(), r.Origin.IP); err != nil {
			return HookOut{}, err
		}
		return a.oneHook(r, r.Path("hook"))
	})
	route(a, "DELETE "+one, manage, func(r *Req, _ None) (None, error) {
		return None{}, a.Hooks.Delete(r.Ctx(), r.Scope, r.Path("hook"), r.Origin.IP)
	})
	route(a, "POST "+one+"/pause", manage, func(r *Req, _ None) (HookOut, error) {
		if err := a.Hooks.Pause(r.Ctx(), r.Scope, r.Path("hook"), r.Origin.IP); err != nil {
			return HookOut{}, err
		}
		return a.oneHook(r, r.Path("hook"))
	})
	route(a, "POST "+one+"/resume", manage, func(r *Req, _ None) (HookOut, error) {
		if err := a.Hooks.Resume(r.Ctx(), r.Scope, r.Path("hook"), r.Origin.IP); err != nil {
			return HookOut{}, err
		}
		return a.oneHook(r, r.Path("hook"))
	})
	route(a, "POST "+one+"/secret", manage.Confirmed().NeverKept(), func(r *Req, _ None) (HookSecret, error) {
		secret, err := a.Hooks.NewSecret(r.Ctx(), r.Scope, r.Path("hook"), r.Origin.IP)
		return HookSecret{secret}, err
	})
	a.hookMessageRoutes(one, manage)
}

func (a *API) hookMessageRoutes(one string, manage Access) {
	// Waits for the answer of the other program, up to 15 seconds.
	route(a, "POST "+one+"/test", manage, func(r *Req, _ None) (HookMessage, error) {
		// The other program did not ask for these, so nobody can send it many.
		if !a.limit.allow("hook-test|"+r.Path("hook"), 5, 0.1) {
			return HookMessage{}, Problem{Status: http.StatusTooManyRequests, Code: "too_fast"}
		}
		m, err := a.Hooks.Test(r.Ctx(), r.Scope, r.Path("hook"), r.Origin.IP)
		return hookMessage(m, false), err
	})
	// state is waiting, done or failed, or nothing for all; before is the ID that the page before ended with.
	route(a, "GET "+one+"/messages", manage, func(r *Req, _ None) (out HookMessages, err error) {
		out.Messages = []HookMessage{}
		state, before := r.query("state"), r.query("before")
		if !slices.Contains([]string{"", store.MessageWaiting, store.MessageDone, store.MessageFailed}, state) {
			return out, Invalid("state", "choice")
		}
		if before != "" && !id.Valid(before) {
			return out, Invalid("before", "cursor_invalid")
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			h, err := hooks.Get(t, r.Scope, r.Path("hook"))
			if err != nil {
				return err
			}
			ms, err := t.HookMessages(h.ID, state, before, hookMessagesPage+1)
			if out.More = len(ms) > hookMessagesPage; out.More {
				ms = ms[:hookMessagesPage]
			}
			for _, m := range ms {
				out.Messages = append(out.Messages, hookMessage(m, !hooks.MaySendAnswers(r.Who, r.Project)))
			}
			return err
		})
		return out, err
	})
	route(a, "POST "+one+"/messages/{message}/again", manage, func(r *Req, _ None) (HookAgain, error) {
		message, err := listPath(r, "message")
		if err != nil {
			return HookAgain{}, err
		}
		n, err := a.Hooks.Again(r.Ctx(), r.Scope, r.Path("hook"), message, r.Origin.IP)
		return HookAgain{n}, err
	})
	// All that have failed.
	route(a, "POST "+one+"/messages/again", manage, func(r *Req, _ None) (HookAgain, error) {
		n, err := a.Hooks.Again(r.Ctx(), r.Scope, r.Path("hook"), "", r.Origin.IP)
		return HookAgain{n}, err
	})
}

func (in HookNew) draft() hooks.Draft {
	d := hooks.Draft{Name: in.Name, URL: in.URL, Form: in.Form, Events: in.Events, Settings: hooks.Settings{Answers: in.Answers, Fields: list(in.Fields)}}
	for _, h := range in.Headers {
		d.Headers = append(d.Headers, hooks.HeaderDraft(h))
	}
	return d
}

func (a *API) oneHook(r *Req, hook string) (out HookOut, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		h, err := hooks.Get(t, r.Scope, hook)
		if err == nil {
			out, err = a.hookOut(h)
		}
		return err
	})
	return out, err
}

func (a *API) hookOut(h store.Hook) (HookOut, error) {
	set, err := hooks.ReadSettings(h)
	if err != nil {
		return HookOut{}, err
	}
	headers, old, err := a.Hooks.Hidden(h)
	return HookOut{ID: h.ID, Project: h.Project, Name: h.Name, URL: h.URL, Form: h.Form, Events: h.Events, Answers: set.Answers, Fields: list(set.Fields), Headers: headers,
		Status: h.Status, StoppedWhy: h.StoppedWhy, Failures: h.Failures, RestUntil: h.RestUntil, Refused: h.Refused, Waiting: h.Waiting, Missed: h.Missed, OldSecretUntil: old,
		CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt, LastOKAt: h.LastOKAt,
		// Not how it goes: that changes by itself while somebody looks at the page.
		Revision: revisionOf(h.Name, h.URL, h.Form, h.Events, set, headers, h.UpdatedAt)}, err
}

func hookMessage(m store.HookMessage, hide bool) HookMessage {
	out := HookMessage{ID: m.ID, Kind: m.Kind, Record: m.Submission, Form: m.Form, Rev: m.Rev, State: m.State, Attempts: m.Attempts, Next: m.RunAt, Status: m.Status, Problem: m.Problem,
		Answer: m.Answer, TookMs: m.Took, TriedAt: m.TriedAt, CreatedAt: m.CreatedAt, FinishedAt: m.FinishedAt}
	if m.State != store.MessageWaiting {
		out.Next = 0
	}
	if hide && m.Kind != hooks.KindTest && m.Answer != "" {
		out.Answer, out.Hidden = "", true
	}
	return out
}
