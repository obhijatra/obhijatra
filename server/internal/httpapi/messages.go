// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/messages"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// MessageOut is a message to the people of a project. to is everyone, role or people; names are the
// first few of certain people. people counts whom it is for, received who has it on a device.
type MessageOut struct {
	ID       string   `json:"id"`
	To       string   `json:"to"`
	Role     string   `json:"role"`
	Names    []string `json:"names"`
	People   int64    `json:"people"`
	Received int64    `json:"received"`
	From     string   `json:"from"`
	FromName string   `json:"from_name"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	At       int64    `json:"at"`
}

// MessagePage is a page of messages, newest first.
type MessagePage struct {
	Messages []MessageOut `json:"messages"`
	More     bool         `json:"more"`
}

// MessageDetail is a message with everyone it is for.
type MessageDetail struct {
	Message   MessageOut    `json:"message"`
	Receivers []ReceiverOut `json:"receivers"`
}

// ReceiverOut is somebody a message is for. received_at is 0 until a device of theirs has it, and
// devices counts their connected devices.
type ReceiverOut struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ReceivedAt int64  `json:"received_at"`
	Devices    int64  `json:"devices"`
}

// MessageNew sends a message to everyone in the project, to those who have a role in it now, or to
// certain people. Someone whose role covers only certain rows has to choose people it covers.
type MessageNew struct {
	To     string   `json:"to"`
	Role   string   `json:"role"`
	People []string `json:"people"`
	Title  string   `json:"title"`
	Body   string   `json:"body"`
}

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		switch {
		case errors.Is(err, messages.ErrTitle):
			return Invalid("title", err.Error()), true
		case errors.Is(err, messages.ErrBody):
			return Invalid("body", err.Error()), true
		case errors.Is(err, messages.ErrAudience), errors.Is(err, messages.ErrEveryone):
			return Invalid("to", err.Error()), true
		case errors.Is(err, messages.ErrRole):
			return Invalid("role", err.Error()), true
		case errors.Is(err, messages.ErrNobody), errors.Is(err, messages.ErrPerson), errors.Is(err, messages.ErrOutside):
			return Invalid("people", err.Error()), true
		}
		return Problem{}, false
	})
}

func (a *API) messageRoutes() {
	notes := messages.Service{Site: a.Site}

	// before is the ID of the last message of the page before.
	route(a, "GET /api/v1/projects/{project}/messages", Project(authz.MessageSend, InPath), func(r *Req, _ None) (out MessagePage, err error) {
		out.Messages = []MessageOut{}
		before := r.URL.Query().Get("before")
		if before != "" && !id.Valid(before) {
			return out, Invalid("before", "cursor_invalid")
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			page, more, err := notes.List(t, r.Scope, before)
			for _, m := range page {
				out.Messages = append(out.Messages, messageOut(m))
			}
			out.More = more
			return err
		})
		return out, err
	})
	route(a, "GET /api/v1/projects/{project}/messages/{message}", Project(authz.MessageSend, InPath), func(r *Req, _ None) (out MessageDetail, err error) {
		out.Receivers = []ReceiverOut{}
		message := r.Path("message")
		if !id.Valid(message) {
			return out, store.ErrNotFound
		}
		return out, a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			m, to, err := notes.Get(t, r.Scope, message)
			out.Message = messageOut(m)
			for _, x := range to {
				out.Receivers = append(out.Receivers, ReceiverOut{x.Account, x.Name, x.ReceivedAt, x.Devices})
			}
			return err
		})
	})
	route(a, "POST /api/v1/projects/{project}/messages", Project(authz.MessageSend, InPath), func(r *Req, in MessageNew) (MessageOut, error) {
		m, err := notes.Send(r.Ctx(), r.Scope, messages.To{Audience: in.To, Role: in.Role, People: in.People}, in.Title, in.Body, r.Origin.IP)
		return messageOut(m), err
	})
	route(a, "DELETE /api/v1/projects/{project}/messages/{message}", Project(authz.MessageSend, InPath), func(r *Req, _ None) (None, error) {
		message := r.Path("message")
		if !id.Valid(message) {
			return None{}, store.ErrNotFound
		}
		return None{}, notes.Delete(r.Ctx(), r.Scope, message, r.Origin.IP)
	})
}

func messageOut(m store.Message) MessageOut {
	names := m.Names
	if names == nil {
		names = []string{}
	}
	return MessageOut{m.ID, m.Audience, m.Role, names, m.People, m.Received, m.CreatedBy, m.SenderName, m.Title, m.Body, m.CreatedAt}
}
