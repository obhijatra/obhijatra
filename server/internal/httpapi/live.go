// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net/http"
	"reflect"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// LiveSessionOut is a live session in a list. people counts its participants.
type LiveSessionOut struct {
	ID           string `json:"id"`
	Project      string `json:"project"`
	Name         string `json:"name"`
	Place        string `json:"place"`
	State        string `json:"state"`
	Code         string `json:"code"`
	OpensAt      int64  `json:"opens_at"`
	ClosesAt     int64  `json:"closes_at"`
	EndedAt      int64  `json:"ended_at"`
	ClearedAt    int64  `json:"cleared_at"`
	CreatedAt    int64  `json:"created_at"`
	People       int64  `json:"people"`
	Interactions int64  `json:"interactions"`
}

// LivePage is a page of live sessions, newest first.
type LivePage struct {
	Sessions []LiveSessionOut `json:"sessions"`
	More     bool             `json:"more"`
}

// LiveDetail is a live session with everything a host can set. The passcode is empty for someone who may
// only read the results.
type LiveDetail struct {
	Session  LiveSessionOut `json:"session"`
	Settings live.Settings  `json:"settings"`
	Revision string         `json:"revision"`
}

// LiveIn changes a live session that still is as the page saw it.
type LiveIn struct {
	Settings live.Settings `json:"settings"`
	Revision string        `json:"revision"`
}

// LiveInteractionIn changes an interaction that still is as the page saw it.
type LiveInteractionIn struct {
	Draft    live.Draft `json:"draft"`
	Revision string     `json:"revision"`
}

// LiveCopyIn makes a copy of a session. Without a name it has that of the session.
type LiveCopyIn struct {
	Name string `json:"name"`
}

// LiveMade names something that was made: an interaction, a picture or a page for the screen.
type LiveMade struct {
	ID string `json:"id"`
}

// LiveShares are the links with which others can read the results of a session.
type LiveShares struct {
	Shares []store.LiveShare `json:"shares"`
}

// LiveShareMade is a new link. Secret is what stands after /live/results/# in the address of the page; it is not shown
// again.
type LiveShareMade struct {
	Share  store.LiveShare `json:"share"`
	Secret string          `json:"secret"`
}

// LiveOrderIn names every interaction of a session once, in their new order.
type LiveOrderIn struct {
	IDs []string `json:"ids"`
}

// LiveItemsDone names the entries that were left as they are, because they have changed since the page fetched them.
type LiveItemsDone struct {
	Changed []string `json:"changed"`
}

// LiveReplyIn is a written answer to a question. Only its author sees a private one.
type LiveReplyIn struct {
	Text    string `json:"text"`
	Private bool   `json:"private"`
}

// LiveWordIn takes a word out of a word cloud, or puts it back.
type LiveWordIn struct {
	Interaction string `json:"interaction"`
	Part        string `json:"part"`
	Word        string `json:"word"`
	Out         bool   `json:"out"`
}

const (
	livePage       = 50
	maxLivePicture = 5 << 20
)

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		var f *live.FieldError
		if errors.As(err, &f) {
			return Invalid(f.Field, f.Reason), true
		}
		for _, e := range []error{live.ErrArchived, live.ErrFull, live.ErrAnswered, live.ErrStep, live.ErrPictures, live.ErrShares, live.ErrOneOnly} {
			if errors.Is(err, e) {
				return Problem{Status: http.StatusConflict, Code: e.Error()}, true
			}
		}
		if errors.Is(err, live.ErrPicture) {
			return Problem{Status: http.StatusUnsupportedMediaType, Code: err.Error()}, true
		}
		return Problem{}, false
	})
}

// told is raw for a route whose answer is JSON of the type Out, but written by somebody else.
func told[Out any](a *API, pattern string, access Access, fn func(*Req) error) {
	raw(a, pattern, access, fn)
	last := &a.routes[len(a.routes)-1]
	last.in, last.out = reflect.TypeFor[None](), reflect.TypeFor[Out]()
}

func liveProject(t *store.Tx, r *http.Request) (string, error) {
	if !id.Valid(r.PathValue("session")) {
		return "", store.ErrNotFound
	}
	return t.LiveProject(r.PathValue("session"))
}

func (a *API) liveRoutes() {
	host, lead, read := Project(authz.LiveHost, liveProject), Project(authz.LiveLead, liveProject), Project(authz.LiveResults, liveProject)
	s := a.Live

	// before is the ID of the last session of the page before.
	route(a, "GET /api/v1/projects/{project}/live", Project(authz.LiveResults, InPath), func(r *Req, _ None) (out LivePage, err error) {
		before := r.URL.Query().Get("before")
		if before != "" && !id.Valid(before) {
			return out, Invalid("before", "cursor_invalid")
		}
		return out, a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			all, err := t.LiveSessions(r.Scope, before, livePage+1)
			if out.More = len(all) > livePage; out.More {
				all = all[:livePage]
			}
			out.Sessions = []LiveSessionOut{}
			for _, l := range all {
				out.Sessions = append(out.Sessions, a.liveOut(l))
			}
			return err
		})
	})
	route(a, "POST /api/v1/projects/{project}/live", Project(authz.LiveHost, InPath), func(r *Req, in live.Settings) (LiveDetail, error) {
		l, err := s.Create(r.Ctx(), r.Scope, in, r.Origin.IP)
		if err != nil {
			return LiveDetail{}, err
		}
		return a.liveDetail(r, l.ID)
	})
	route(a, "GET /api/v1/live/{session}", read, func(r *Req, _ None) (LiveDetail, error) { return a.liveDetail(r, r.Path("session")) })
	route(a, "PUT /api/v1/live/{session}", host, func(r *Req, in LiveIn) (LiveDetail, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			l, err := t.LiveSession(r.Path("session"))
			if err != nil {
				return "", err
			}
			settings, err := s.SettingsOf(l, true)
			return revisionOf(settings), err
		})
		if err := s.Change(r.Ctx(), r.Scope, r.Path("session"), in.Settings, r.Origin.IP); err != nil {
			return LiveDetail{}, err
		}
		return a.liveDetail(r, r.Path("session"))
	})
	route(a, "DELETE /api/v1/live/{session}", host.Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, s.Delete(r.Ctx(), r.Scope, r.Path("session"), r.Origin.IP)
	})
	route(a, "POST /api/v1/live/{session}/copy", host, func(r *Req, in LiveCopyIn) (LiveDetail, error) {
		l, err := s.Copy(r.Ctx(), r.Scope, r.Path("session"), in.Name, r.Origin.IP)
		if err != nil {
			return LiveDetail{}, err
		}
		return a.liveDetail(r, l.ID)
	})
	raw(a, "POST /api/v1/live/{session}/pictures", host, func(r *Req) error {
		if err := r.atMost(maxLivePicture); err != nil {
			return err
		}
		return a.reply(r, func() (any, error) {
			picture, err := s.AddPicture(r.Ctx(), r.Scope, r.Path("session"), r.Body, r.Origin.IP)
			return LiveMade{picture}, err
		})
	})
	a.liveInteractionRoutes(s, host)
	a.liveRunRoutes(s, lead, read)
}

func (a *API) liveInteractionRoutes(s *live.Service, host Access) {
	const one = "/api/v1/live/{session}/interactions/{interaction}"
	route(a, "POST /api/v1/live/{session}/interactions", host, func(r *Req, in live.Draft) (LiveMade, error) {
		made, err := s.Add(r.Ctx(), r.Scope, r.Path("session"), in, r.Origin.IP)
		return LiveMade{made}, err
	})
	route(a, "PUT "+one, host, func(r *Req, in LiveInteractionIn) (None, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			i, err := t.LiveInteraction(r.Path("session"), r.Path("interaction"))
			if err != nil {
				return "", err
			}
			return live.Revision(i)
		})
		return None{}, s.Edit(r.Ctx(), r.Scope, r.Path("session"), r.Path("interaction"), in.Draft, r.Origin.IP)
	})
	route(a, "DELETE "+one, host, func(r *Req, _ None) (None, error) {
		return None{}, s.Remove(r.Ctx(), r.Scope, r.Path("session"), r.Path("interaction"), r.Origin.IP)
	})
	route(a, "POST "+one+"/clear", host, func(r *Req, _ None) (None, error) {
		return None{}, s.Clear(r.Ctx(), r.Scope, r.Path("session"), r.Path("interaction"), r.Origin.IP)
	})
	route(a, "PUT /api/v1/live/{session}/order", host, func(r *Req, in LiveOrderIn) (None, error) {
		return None{}, s.Order(r.Ctx(), r.Scope, r.Path("session"), in.IDs, r.Origin.IP)
	})
	route(a, "POST /api/v1/live/{session}/shares", host, func(r *Req, in live.NewShare) (LiveShareMade, error) {
		secret, share, err := s.Share(r.Ctx(), r.Scope, r.Path("session"), in, r.Origin.IP)
		return LiveShareMade{share, secret}, err
	})
	route(a, "DELETE /api/v1/live/{session}/shares/{share}", host, func(r *Req, _ None) (None, error) {
		return None{}, s.Unshare(r.Ctx(), r.Scope, r.Path("session"), r.Path("share"), r.Origin.IP)
	})
}

// liveRunRoutes are for whoever leads a session in front of people. Making and changing one takes more.
func (a *API) liveRunRoutes(s *live.Service, lead, read Access) {
	route(a, "POST /api/v1/live/{session}/control", lead, func(r *Req, in live.Control) (None, error) {
		return None{}, s.Do(r.Ctx(), r.Scope, r.Path("session"), in, r.Origin.IP)
	})
	route(a, "POST /api/v1/live/{session}/items", lead, func(r *Req, in live.ItemsDo) (LiveItemsDone, error) {
		changed, err := s.Items(r.Ctx(), r.Scope, r.Path("session"), in, r.Origin.IP)
		return LiveItemsDone{changed}, err
	})
	route(a, "POST /api/v1/live/{session}/items/{item}/reply", lead, func(r *Req, in LiveReplyIn) (None, error) {
		return None{}, s.Reply(r.Ctx(), r.Scope, r.Path("session"), r.Path("item"), in.Text, in.Private, r.Origin.IP)
	})
	route(a, "POST /api/v1/live/{session}/words", lead, func(r *Req, in LiveWordIn) (None, error) {
		return None{}, s.Word(r.Ctx(), r.Scope, r.Path("session"), in.Interaction, in.Part, in.Word, in.Out, r.Origin.IP)
	})
	// The ID is what stands after /live/screen/# in the address of the page.
	route(a, "POST /api/v1/live/{session}/screen", lead, func(r *Req, _ None) (LiveMade, error) {
		screen, err := s.Screen(r.Ctx(), r.Scope, r.Path("session"), r.Origin.IP)
		return LiveMade{screen}, err
	})

	route(a, "GET /api/v1/live/{session}/figures", read, func(r *Req, _ None) (store.LiveFigures, error) {
		return s.Figures(r.Ctx(), r.Path("session"))
	})

	// All projects in which this person may see results, or the one that ?project= names.
	raw(a, "GET /api/v1/live/figures", SignedIn(), func(r *Req) error {
		q := r.URL.Query()
		e, err := s.Overview(r.Ctx(), r.Who, q.Get("project"), q.Get("format"), r.Origin.IP)
		if err != nil {
			return err
		}
		attachment(r.W, e.Name, e.Type)
		return e.Write(r.W)
	})

	route(a, "GET /api/v1/live/{session}/shares", read, func(r *Req, _ None) (LiveShares, error) {
		shares, err := s.Shares(r.Ctx(), r.Path("session"))
		return LiveShares{shares}, err
	})

	// contracts/live-v1.md, section 5, says what these answer.
	told[live.State](a, "GET /api/v1/live/{session}/state", read, func(r *Req) error { return s.Watch(r.W, r.Request, r.Path("session"), "state") })
	told[live.State](a, "GET /api/v1/live/{session}/changes", read, func(r *Req) error { return s.Watch(r.W, r.Request, r.Path("session"), "changes") })
	told[live.List](a, "GET /api/v1/live/{session}/interactions/{interaction}/items", read, func(r *Req) error { return s.Watch(r.W, r.Request, r.Path("session"), "items") })
	raw(a, "GET /api/v1/live/{session}/updates", read, func(r *Req) error { return s.Watch(r.W, r.Request, r.Path("session"), "updates") })
	raw(a, "GET /api/v1/live/{session}/export/{what}", read, func(r *Req) error {
		e, err := s.Export(r.Ctx(), r.Scope, r.Path("session"), r.Path("what"), r.URL.Query().Get("format"), r.Origin.IP)
		if err != nil {
			return err
		}
		attachment(r.W, e.Name, e.Type)
		return e.Write(r.W)
	})
}

func (a *API) liveOut(l store.LiveSession) LiveSessionOut {
	state, since := live.StateOf(l, a.Site.Clock.Ms())
	return LiveSessionOut{ID: l.ID, Project: l.Project, Name: l.Name, Place: l.Place, State: state, Code: l.Code, OpensAt: l.OpensAt, ClosesAt: l.ClosesAt, EndedAt: since,
		ClearedAt: l.ClearedAt, CreatedAt: l.CreatedAt, People: l.People, Interactions: l.Interactions}
}

func (a *API) liveDetail(r *Req, session string) (out LiveDetail, err error) {
	return out, a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		l, err := t.LiveSessionCounted(session)
		if err != nil {
			return err
		}
		out.Session = a.liveOut(l)
		if out.Settings, err = a.Live.SettingsOf(l, true); err != nil {
			return err
		}
		out.Revision = revisionOf(out.Settings)
		if !authz.Can(r.Who, authz.LiveHost, l.Project) {
			out.Revision = ""
		}
		if !authz.Can(r.Who, authz.LiveLead, l.Project) {
			out.Settings.Passcode = ""
		}
		return nil
	})
}
