// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestLiveSessionsStayInTheirProject calls every route of a session that is there as people who may not.
func TestLiveSessionsStayInTheirProject(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		mine, other := testkit.Project(t, s, "Mine"), testkit.Project(t, s, "Other")
		host := w.as("Live Host", "live-host", mine)
		reader := w.as("Ana Lyst", "analyst", mine)
		viewer := w.as("Asha Sen", "viewer", mine)
		neighbour := w.as("Neigh Bour", "project-manager", other)
		var made LiveDetail
		host.ok("POST", "/api/v1/projects/"+mine+"/live", live.Settings{Name: "Training", Passcode: "sesame"}, &made)
		if made.Settings.Passcode != "sesame" || made.Revision == "" {
			t.Errorf("%+v", made)
		}
		at := "/api/v1/live/" + made.Session.ID
		var poll LiveMade
		host.ok("POST", at+"/interactions", live.Draft{Kind: live.Rating, Title: "How was it?"}, &poll)

		one := strings.NewReplacer("{session}", made.Session.ID, "{interaction}", poll.ID, "{item}", poll.ID, "{what}", "all", "{project}", mine)
		reads := 0
		for _, r := range w.api.routes {
			if !strings.Contains(r.pattern, "/live") {
				continue
			}
			method, path, _ := strings.Cut(r.pattern, " ")
			path = one.Replace(path)
			if strings.HasSuffix(path, "/export/all") {
				path += "?format=csv"
			}
			var body any
			if method != "GET" && method != "DELETE" {
				body = map[string]any{}
			}
			c.Add(time.Second)
			if status, _ := neighbour.do(method, path, body); status != http.StatusNotFound {
				t.Errorf("%s as somebody from another project: %d", r.pattern, status)
			}
			if status, _ := viewer.do(method, path, body); status != http.StatusForbidden && status != http.StatusNotFound {
				t.Errorf("%s without the right: %d", r.pattern, status)
			}
			if strings.HasSuffix(path, "/updates") {
				continue // it does not end; the guard is the same as for the others
			}
			status, out := reader.do(method, path, body)
			if method == "GET" {
				if reads++; status != http.StatusOK || strings.Contains(string(out), "sesame") {
					t.Errorf("%s to read the results: %d %s", r.pattern, status, out)
				}
			} else if status != http.StatusForbidden {
				t.Errorf("%s by someone who may only read: %d %s", r.pattern, status, out)
			}
		}
		if reads < 6 {
			t.Errorf("only %d routes read", reads)
		}

		// Two hosts have the same page open.
		var again LiveDetail
		host.ok("GET", at, nil, &again)
		if again.Revision != made.Revision {
			t.Error("the revision has changed although nothing has")
		}
		host.ok("PUT", at, LiveIn{Settings: live.Settings{Name: "Training day"}, Revision: made.Revision}, &again)
		host.fails("PUT", at, LiveIn{Settings: live.Settings{Name: "Mine"}, Revision: made.Revision}, "changed_meanwhile")
		var state live.State
		host.ok("GET", at+"/state", nil, &state)
		before := state.Interactions[0].Revision
		host.ok("PUT", at+"/interactions/"+poll.ID, LiveInteractionIn{Draft: live.Draft{Kind: live.Rating, Title: "How was the day?"}, Revision: before}, nil)
		host.fails("PUT", at+"/interactions/"+poll.ID, LiveInteractionIn{Draft: live.Draft{Kind: live.Rating, Title: "How was lunch?"}, Revision: before}, "changed_meanwhile")
		// What happens while a session runs is not a change of its wording.
		host.ok("POST", at+"/control", live.Control{Do: "open"}, nil)
		host.ok("GET", at+"/state", nil, &state)
		before = state.Interactions[0].Revision
		host.ok("POST", at+"/control", live.Control{Do: "start", Interaction: poll.ID}, nil)
		if host.ok("GET", at+"/state", nil, &state); state.Interactions[0].Revision != before || state.Interactions[0].Title != "How was the day?" {
			t.Errorf("%+v", state.Interactions[0])
		}
		host.fails("POST", at+"/interactions", live.Draft{Kind: live.Choice, Title: "Which?"}, "content.options:options_count")
		host.fails("POST", at+"/control", live.Control{Do: "conceal", Interaction: poll.ID}, "live_step")

		var list LivePage
		reader.ok("GET", "/api/v1/projects/"+mine+"/live", nil, &list)
		if len(list.Sessions) != 1 || list.Sessions[0].State != "open" || list.Sessions[0].Interactions != 1 || list.More {
			t.Errorf("%+v", list)
		}
	})
}
