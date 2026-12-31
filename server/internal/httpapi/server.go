// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/webui"
)

// Handler is the whole server: API, sync, other protocols and the website. more holds handlers for
// other path prefixes, for example "/osp/".
func (a *API) Handler(more map[string]http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/", a)
	for prefix, h := range more {
		mux.Handle(prefix, h)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		// The page about an office's certificate, which is not encrypted, looks here whether the certificate works.
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("/", webui.Handler())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refused := a.admit(r)
		limitBody(w, r, a.patience)
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		}
		// In an office without internet the unencrypted address must keep working: a device that does not have the
		// certificate finds help there.
		if secure(r) && a.Office == nil {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		answer := limitAnswer(w, r, a.patience, r.ProtoMajor == 1 || a.proxied(r))
		if refused != nil {
			writeProblem(answer, problemFor(refused))
		} else {
			mux.ServeHTTP(answer, r)
		}
		// The server sends the last piece after this function.
		answer.start()
	})
}
