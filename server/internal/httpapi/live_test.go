// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestFiguresOfAllLiveSessions: one table for the whole organisation, with the projects that a person may look into.
func TestFiguresOfAllLiveSessions(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		health, water := testkit.Project(t, s, "Health"), testkit.Project(t, s, "Water")
		host, both, none := w.as("Live Host", "live-host", health), w.as("Rina Das", authz.RoleOwner, ""), w.as("Asha Sen", "viewer", health)
		manager := w.as("Neigh Bour", "project-manager", water)
		var made LiveDetail
		host.ok("POST", "/api/v1/projects/"+health+"/live", live.Settings{Name: "Training", Passcode: "sesame"}, &made)
		host.ok("POST", "/api/v1/live/"+made.Session.ID+"/interactions", live.Draft{Kind: live.Rating, Title: "How was it?"}, nil)
		manager.ok("POST", "/api/v1/projects/"+water+"/live", live.Settings{Name: "=Wells", Place: "Hall"}, &made)
		lines := func(who *browser, query string) (out []string) {
			t.Helper()
			status, b := who.do("GET", "/api/v1/live/figures?format=csv"+query, nil)
			if status != http.StatusOK {
				t.Fatalf("%d %s", status, b)
			}
			for _, line := range strings.Split(strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")), "\n")[1:] {
				out = append(out, strings.TrimSpace(line))
			}
			return out
		}
		at := time.UnixMilli(s.Clock.Ms()).UTC().Format(time.DateOnly)
		all := lines(both, "")
		if len(all) != 2 || !strings.HasPrefix(all[0], "Health,Training,,draft,"+at) || !strings.HasSuffix(all[0], ",1,0,0,0,0,0,0,0,0") || !strings.HasPrefix(all[1], "Water,'=Wells,Hall,draft,") {
			t.Errorf("%q", all)
		}
		if got := lines(both, "&project="+water); len(got) != 1 || got[0] != all[1] {
			t.Errorf("one project: %q", got)
		}
		if got := lines(host, ""); len(got) != 1 || got[0] != all[0] {
			t.Errorf("somebody who has one project: %q", got)
		}
		if status, _ := none.do("GET", "/api/v1/live/figures?format=csv", nil); status != http.StatusForbidden {
			t.Errorf("without the right: %d", status)
		}
		if status, _ := host.do("GET", "/api/v1/live/figures?format=pdf", nil); status != http.StatusUnprocessableEntity && status != http.StatusBadRequest {
			t.Errorf("another format: %d", status)
		}
	})
}

// TestLiveSessionsStayInTheirProject calls every route of a session that is there as people who may not.
func TestLiveSessionsStayInTheirProject(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		mine, other := testkit.Project(t, s, "Mine"), testkit.Project(t, s, "Other")
		host := w.as("Live Host", "live-host", mine)
		helper := w.as("Hel Per", "live-helper", mine)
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
		reads, leads := 0, 0
		for _, r := range w.api.routes {
			if !strings.Contains(r.pattern, "/live") {
				continue
			}
			method, path, _ := strings.Cut(r.pattern, " ")
			path = one.Replace(path)
			if strings.HasSuffix(path, "/export/all") {
				path += "?format=csv"
			} else if path == "/api/v1/live/figures" {
				path += "?format=csv&project=" + mine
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
			status, out := helper.do(method, path, body)
			switch lead := strings.HasSuffix(path, "/control") || strings.HasSuffix(path, "/items") || strings.HasSuffix(path, "/reply") || strings.HasSuffix(path, "/words") || strings.HasSuffix(path, "/screen"); {
			case method == "GET" || lead:
				if leads++; status == http.StatusForbidden {
					t.Errorf("%s by someone who helps: %d %s", r.pattern, status, out)
				}
			case status != http.StatusForbidden:
				t.Errorf("%s by someone who only helps: %d %s", r.pattern, status, out)
			}
			status, out = reader.do(method, path, body)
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
		if leads != reads+5 {
			t.Errorf("%d routes for helpers, %d for readers", leads, reads)
		}

		// Someone who helps lets people in, and leads. The settings stay as they are.
		var seen LiveDetail
		helper.ok("GET", at, nil, &seen)
		if seen.Settings.Passcode != "sesame" || seen.Revision != "" {
			t.Errorf("%+v", seen)
		}
		reader.ok("GET", at, nil, &seen)
		if seen.Settings.Passcode != "" || seen.Revision != "" {
			t.Errorf("%+v", seen)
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
