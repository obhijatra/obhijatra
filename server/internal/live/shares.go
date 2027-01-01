// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// This file lets people who were not there read results through a link that ends (contracts/live-v1.md, section 5).

const (
	maxShares     = 20
	maxShareDays  = 90
	maxShareItems = 200 // of one poll
)

// NewShare is what a host wants to pass on: some polls, or all of them if none is named.
type NewShare struct {
	Polls []string `json:"polls"`
	Days  int      `json:"days"`
}

// Shares lists the links of a session that still work.
func (s *Service) Shares(ctx context.Context, session string) (out []store.LiveShare, err error) {
	return out, s.Site.DB.Read(ctx, func(t *store.Tx) error {
		out, err = t.LiveShares(session, s.Site.Clock.Ms())
		return err
	})
}

// Share makes a link to results and returns what stands in it after /live/results/#. Nobody can look that up later:
// the database has only its MAC.
func (s *Service) Share(ctx context.Context, may authz.Scope, session string, in NewShare, ip string) (string, store.LiveShare, error) {
	token := id.Token(32)
	l := store.LiveShare{ID: id.New(), Session: session, Token: s.kept(session, token), Polls: in.Polls, CreatedAt: s.Site.Clock.Ms()}
	if l.Polls == nil {
		l.Polls = []string{}
	}
	if err := number("days", in.Days, 1, maxShareDays); err != nil {
		return "", l, err
	}
	l.EndsAt = l.CreatedAt + int64(in.Days)*24*60*60*1000
	return session + "." + token, l, s.change(ctx, may, session, ip, func(w *work) error {
		w.action, w.details = "live.share_made", map[string]any{"days": in.Days, "polls": len(l.Polls)}
		for n, poll := range l.Polls {
			if _, err := w.at(poll); err != nil || slices.Contains(l.Polls[:n], poll) {
				return wrong("polls", "invalid")
			}
		}
		have, err := w.t.LiveShares(session, w.now)
		if err != nil {
			return err
		}
		if len(have) >= maxShares {
			return ErrShares
		}
		return w.t.CreateLiveShare(l)
	})
}

// Unshare ends a link at once.
func (s *Service) Unshare(ctx context.Context, may authz.Scope, session, share, ip string) error {
	return s.change(ctx, may, session, ip, func(w *work) error {
		w.action = "live.share_ended"
		return w.t.DeleteLiveShare(session, share)
	})
}

// Results is what a link shows: polls that are over, without anybody's name.
type Results struct {
	Name     string       `json:"name"`
	Place    string       `json:"place"`
	Language string       `json:"language"`
	MinShown int64        `json:"min_shown"`
	OpensAt  int64        `json:"opens_at"`
	EndedAt  int64        `json:"ended_at"`
	Joined   int64        `json:"joined"`
	EndsAt   int64        `json:"ends_at"`
	Polls    []ResultPoll `json:"polls"`
}

// ResultPoll is a poll in Results. Items are the texts that others could read, the best liked first, and More says
// that there are more than these.
type ResultPoll struct {
	Interaction
	Items []Item `json:"items,omitempty"`
	More  bool   `json:"more,omitempty"`
}

func (s *Service) serveResults(w http.ResponseWriter, r *http.Request) error {
	if !s.limits.allow("results|"+s.crowd(r), 300, 5) {
		return errTooFast
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Live ")
	session := r.PathValue("session")
	if !ok || len(token) != 43 {
		return store.ErrNotFound
	}
	out, err := s.results(r.Context(), session, s.kept(session, token))
	if err != nil {
		return err
	}
	return answer(w, pack(out))
}

func (s *Service) results(ctx context.Context, session, kept string) (out Results, err error) {
	h, release, err := s.hub(ctx, session)
	if err != nil {
		return out, err
	}
	defer release()
	if !h.inUse(ctx) {
		return out, store.ErrNotFound
	}
	shares, err := s.Shares(ctx, session)
	if err != nil {
		return out, err
	}
	n := slices.IndexFunc(shares, func(l store.LiveShare) bool { return l.Token == kept })
	if n < 0 {
		return out, store.ErrNotFound
	}
	h.mu.Lock()
	out, over := h.results(shares[n])
	h.mu.Unlock()
	return out, s.Site.DB.Read(ctx, func(t *store.Tx) error {
		for n, i := range over {
			p := &out.Polls[n]
			for offset := 0; listed(i.Kind) && !p.Totals.Few && offset == len(p.Items) && offset < maxShareItems; offset += pageSize {
				page, err := h.items(t, i, people, ListQuery{Sort: "liked"}, offset)
				if err != nil {
					return err
				}
				p.More = len(page) > pageSize
				for _, m := range page[:min(len(page), pageSize)] {
					p.Items = append(p.Items, m.nameless())
				}
			}
		}
		return nil
	})
}

// nameless leaves out who wrote something, and when.
func (m Item) nameless() Item {
	m.Name, m.At = "", 0
	for n := range m.Replies {
		m.Replies[n].Name, m.Replies[n].At = "", 0
	}
	return m
}

// results returns what a link shows but for the texts, and the polls that these are about. Polls that still take
// answers are left out: whoever knew the results could be led by them. The caller holds h.mu.
func (h *hub) results(l store.LiveShare) (Results, []*interaction) {
	state, since := sessionState(h.session, h.s.Site.Clock.Ms())
	h.pub.RLock()
	joined := int64(len(h.names)) + h.session.Joined
	h.pub.RUnlock()
	out := Results{Name: h.session.Name, Place: h.session.Place, Language: h.session.Language, MinShown: h.session.MinShown, OpensAt: h.session.OpensAt, EndedAt: since, Joined: joined, EndsAt: l.EndsAt, Polls: []ResultPoll{}}
	var over []*interaction
	for _, i := range h.interactions {
		all := h.totals[i.ID]
		if len(l.Polls) > 0 && !slices.Contains(l.Polls, i.ID) || i.State == "draft" || i.State == "live" && state != "ended" || all == nil || all.People == 0 {
			continue
		}
		p := Interaction{ID: i.ID, Kind: i.Kind, Title: i.Title, Picture: i.Picture, State: "locked", Results: "shown", Position: i.Position, Content: public(i, "")}
		t := all.few()
		if i.Kind == Quiz {
			p.Content.Parts, t.Parts = nil, nil
			for _, part := range i.content.Parts {
				if slices.Contains(i.answered(), part.ID) {
					if p.Content.Parts = append(p.Content.Parts, part); t.Parts == nil {
						t.Parts = map[string]Totals{}
					}
					t.Parts[part.ID] = all.Parts[part.ID]
				}
			}
		}
		if i.step.Revealed {
			p.Step = &Step{Revealed: true}
		}
		p.Totals = t.outside(h.session.MinShown, i.Kind)
		out.Polls, over = append(out.Polls, ResultPoll{Interaction: p}), append(over, i)
	}
	return out, over
}

// outside returns totals without what only those in the room or hosts get to know.
func (t Totals) outside(least int64, kind string) *Totals {
	if kind != Questions && t.People < least {
		return &Totals{People: t.People, Few: true}
	}
	t.Board, t.LeftOut, t.Waiting, t.Dismissed, t.Changed = nil, nil, 0, 0, 0
	parts := t.Parts
	if t.Parts = nil; len(parts) > 0 {
		t.Parts = make(map[string]Totals, len(parts))
		for id, p := range parts {
			// What people wrote in a survey stays with the hosts: only a quiz has parts too, and none of words.
			p.Words = nil
			t.Parts[id] = *p.outside(least, "")
		}
	}
	return &t
}
