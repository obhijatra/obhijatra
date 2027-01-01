// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/export"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Overview makes a table with the figures of every live session in one project, or in all where this person may see
// results. It has numbers only: no answers, and nobody's name.
func (s *Service) Overview(ctx context.Context, who authz.Principal, project, format, ip string) (*Export, error) {
	if format != "csv" && format != "xlsx" {
		return nil, wrong("format", "choice")
	}
	sheet := export.Sheet{Name: "sessions", Columns: []string{"Project", "Session", "Place", "State", "Made (UTC)", "Ended (UTC)", "Polls", "Joined", "Took part", "Answers", "Texts and ideas", "Questions", "Replies", "Votes", "Reactions"}}
	name, now := "live-sessions", s.Site.Clock.Ms()
	if err := s.Site.DB.Read(ctx, func(t *store.Tx) error {
		projects, err := t.Projects(authz.Projects(who))
		if err != nil {
			return err
		}
		may, known := false, project == ""
		for _, p := range projects {
			if project != "" && p.ID != project {
				continue
			}
			known = true
			scope, err := authz.Decide(who, authz.LiveResults, p.ID)
			if err != nil {
				continue
			}
			may = true
			if project != "" {
				name = p.Name + "-" + name
			}
			if err := overview(t, scope, p.Name, now, &sheet); err != nil {
				return err
			}
		}
		if !known {
			return store.ErrNotFound
		} else if !may {
			return authz.ErrDenied
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		return audit.Append(t, now, who, audit.Event{Action: "live.figures_saved", ObjectKind: "live", Project: project, IP: ip, Details: map[string]any{"format": format, "sessions": len(sheet.Rows)}})
	}); err != nil {
		return nil, err
	}
	e := &Export{s: s, format: format, sheets: []export.Sheet{sheet}}
	e.Name, e.Type = export.SheetsFile(name, format, 1)
	return e, nil
}

// overview adds the sessions of one project, newest first.
func overview(t *store.Tx, may authz.Scope, project string, now int64, to *export.Sheet) error {
	const many = 200
	at := func(ms int64) any {
		if ms == 0 {
			return ""
		}
		return time.UnixMilli(ms).UTC().Format(time.DateTime)
	}
	for before := ""; ; {
		page, err := t.LiveSessions(may, before, many)
		if err != nil {
			return err
		}
		for _, l := range page {
			f, err := figures(t, l)
			if err != nil {
				return err
			}
			state, since := sessionState(l, now)
			to.Rows = append(to.Rows, []any{project, l.Name, l.Place, state, at(l.CreatedAt), at(since), l.Interactions, f.Joined, f.Active, f.Answers, f.Entries, f.Questions, f.Replies, f.Votes, f.Reactions})
			before = l.ID
		}
		if len(page) < many {
			return nil
		}
	}
}
