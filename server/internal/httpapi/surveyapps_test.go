// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestSurveyApps(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		water, schools := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		manager := w.as("Mina Roy", "project-manager", water)
		supervisor := w.as("Abdul Khan", "supervisor", water)
		analyst := w.as("Ana Lyst", "analyst", water)
		neighbour := w.as("Neigh Bour", "project-manager", schools)
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", water)
		stranger, _ := testkit.Person(t, s, "Lina Sen", "collector", schools)
		at := "/api/v1/projects/" + water + "/survey-apps"
		in := SurveyAppNew{Person: karim.ID, Name: "  Red phone ", ExpiresAt: c.Now().Add(time.Hour).UnixMilli()}

		manager.fails("POST", at, in, "survey_apps_off")
		testkit.Settings(t, s, func(n *site.Settings) { n.Outside.SurveyApps = true })

		var made SurveyAppMade
		supervisor.ok("POST", at, in, &made)
		app := made.SurveyApp
		if app.Name != "Red phone" || app.Person != karim.ID || app.PersonName != "Karim Ali" || app.Username != made.Username || app.ExpiresAt != in.ExpiresAt ||
			app.CreatedAt != c.Now().UnixMilli() || app.LastUsedAt != 0 || app.RevokedAt != 0 {
			t.Errorf("%+v", app)
		}
		if !strings.HasPrefix(made.Username, "karim-") || len(made.Password) != 24 {
			t.Errorf("%q, a password of %d letters", made.Username, len(made.Password))
		}
		if want := strings.Replace(w.srv.URL, "127.0.0.1", "localhost", 1) + "/openrosa"; made.Server != want {
			t.Errorf("the server is at %q, want %q", made.Server, want)
		}
		if set := opened(t, made.Setup); set.General["server_url"] != made.Server || set.General["username"] != made.Username ||
			set.General["password"] != made.Password || set.Project["name"] != "Water" {
			t.Error("the code for the phone says something else than the page")
		}
		if e := w.as("Owner Person", authz.RoleOwner, "").logged("survey_app.made"); e.ObjectID != app.ID || e.Project != water || strings.Contains(string(e.Details), made.Username) {
			t.Errorf("%+v", e)
		}

		// A link that the settings name is the one that phones must use.
		testkit.Settings(t, s, func(n *site.Settings) { n.URL = "https://survey.example.org" })
		in.ExpiresAt = 0
		time.Sleep(2 * time.Millisecond) // IDs made in the same millisecond have no order
		var second SurveyAppMade
		manager.ok("POST", at, in, &second)
		if second.Server != "https://survey.example.org/openrosa" || second.Username == made.Username || second.Password == made.Password {
			t.Errorf("%s as %s", second.Server, second.Username)
		}

		// The list never holds a password.
		status, text := manager.do("GET", at, nil)
		var page SurveyAppPage
		if err := json.Unmarshal(text, &page); err != nil || status != 200 || len(page.SurveyApps) != 2 || page.Before != "" {
			t.Fatalf("%d, %v, %+v", status, err, page)
		}
		if page.SurveyApps[0].ID != second.SurveyApp.ID || page.SurveyApps[1] != app {
			t.Errorf("%+v", page)
		}
		for _, secret := range []string{made.Password, second.Password, "secret", "password"} {
			if bytes.Contains(text, []byte(secret)) {
				t.Errorf("the list holds %q", secret)
			}
		}

		for name, refused := range map[string]struct {
			in   SurveyAppNew
			code string
		}{
			"a person of another project": {SurveyAppNew{Person: stranger.ID, Name: "x"}, "person:choice"},
			"nobody":                      {SurveyAppNew{Name: "x"}, "person:choice"},
			"somebody who does not exist": {SurveyAppNew{Person: id.New(), Name: "x"}, "person:choice"},
			"no name":                     {SurveyAppNew{Person: karim.ID, Name: " "}, "name:name_invalid"},
			"an end that is over":         {SurveyAppNew{Person: karim.ID, Name: "x", ExpiresAt: c.Now().UnixMilli()}, "expires_at:day_over"},
		} {
			if code := manager.code("POST", at, refused.in); code != refused.code {
				t.Errorf("%s: %q", name, code)
			}
		}
		analyst.fails("POST", at, in, "not_allowed")
		neighbour.fails("POST", at, in, "not_found")
		neighbour.fails("GET", at, nil, "not_found")
		neighbour.fails("DELETE", "/api/v1/survey-apps/"+app.ID, nil, "not_found")
		analyst.fails("DELETE", "/api/v1/survey-apps/"+app.ID, nil, "not_allowed")

		// The password is asked for to make one, but a lost phone is cut off at once.
		c.Add(11 * time.Minute)
		manager.fails("POST", at, in, "confirm_password")
		ended := c.Now().UnixMilli()
		manager.ok("DELETE", "/api/v1/survey-apps/"+app.ID, nil, nil)
		c.Add(time.Minute)
		manager.ok("DELETE", "/api/v1/survey-apps/"+app.ID, nil, nil)
		manager.ok("GET", at, nil, &page)
		if page.SurveyApps[1].RevokedAt != ended || page.SurveyApps[0].RevokedAt != 0 {
			t.Errorf("%+v", page)
		}
	})
}

// opened reads the text of a QR code as the app does.
func opened(t *testing.T, setup string) (set struct {
	General, Admin, Project map[string]string
}) {
	t.Helper()
	packed, err := base64.StdEncoding.DecodeString(setup)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zlib.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(text, &set); err != nil {
		t.Fatal(err)
	}
	return set
}

func TestSurveyAppsComeInPages(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	water := testkit.Project(t, s, "Water")
	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.SurveyApps = true })
	manager := w.as("Mina Roy", "project-manager", water)
	karim, _ := testkit.Person(t, s, "Karim Ali", "collector", water)
	at := "/api/v1/projects/" + water + "/survey-apps"
	for range surveyAppPage + 1 {
		c.Add(time.Second) // keeps the speed limit out of the way
		manager.ok("POST", at, SurveyAppNew{Person: karim.ID, Name: "Phone"}, nil)
	}
	var first, rest SurveyAppPage
	manager.ok("GET", at, nil, &first)
	manager.ok("GET", at+"?before="+first.Before, nil, &rest)
	if len(first.SurveyApps) != surveyAppPage || len(rest.SurveyApps) != 1 || rest.Before != "" || rest.SurveyApps[0].ID >= first.Before {
		t.Errorf("%d and %d", len(first.SurveyApps), len(rest.SurveyApps))
	}
}
