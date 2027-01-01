// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestOtherSurveyApps: the program has the door for them, closed, and believes the same proxy there as everywhere.
func TestOtherSurveyApps(t *testing.T) {
	s, _ := testkit.Open(t, "")
	apps, err := openrosa.New(s, data.New(s))
	if err != nil {
		t.Fatal(err)
	}
	devices := osp.New(s, forms.Service{Site: s}, data.New(s), entities.Service{Site: s})
	h := buildHandler(s, devices, apps, live.New(s), func(a *httpapi.API) { a.TrustProxy, a.Proxies = true, httpapi.Loopback })
	ask := func() *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/openrosa/formList", nil)
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("X-Forwarded-For", "192.0.2.7")
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := ask(); w.Code != http.StatusNotFound || w.Header().Get("X-OpenRosa-Version") != "1.0" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.SurveyApps = true })
	// Basic is offered over https only.
	if w := ask(); w.Code != http.StatusUnauthorized || len(w.Header().Values("WWW-Authenticate")) != 2 {
		t.Errorf("%d %v", w.Code, w.Header())
	}
}
