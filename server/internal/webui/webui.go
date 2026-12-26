// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package webui serves the built website, which is part of the program.
package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// The website is built by "npm run build" in web/ and copied here before the program is built.
//
//go:embed all:dist
var dist embed.FS

// Each part of the website is one page that handles every address below it.
var pages = []struct{ prefix, file string }{
	{"/collect/", "collect/index.html"},
	{"/f/", "f/index.html"},
	{"/live/", "live/index.html"},
	{"/", "index.html"},
}

const csp = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; " +
	"media-src 'self' blob:; font-src 'self'; connect-src 'self'; worker-src 'self'; manifest-src 'self'; frame-src 'self' blob:; " +
	"form-action 'self'; base-uri 'none'; object-src 'none'"

// Handler serves files and pages. Unknown addresses get the page of their part, which shows
// "not found" itself.
func Handler() http.Handler {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", csp+"; frame-ancestors "+framing(r.URL.Path))
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(self), microphone=(self), geolocation=(self), accelerometer=(self), magnetometer=(self), payment=(), usb=()")
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if b, err := fs.ReadFile(root, name); err == nil {
			// Built files carry a hash of their content in their name, so they never change.
			if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "tools/") {
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				h.Set("Cache-Control", "no-cache")
			}
			if strings.HasSuffix(name, ".webmanifest") {
				h.Set("Content-Type", "application/manifest+json")
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
			return
		}
		if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "tools/") {
			http.NotFound(w, r)
			return
		}
		for _, p := range pages {
			if strings.HasPrefix(r.URL.Path, p.prefix) || r.URL.Path+"/" == p.prefix {
				b, err := fs.ReadFile(root, p.file)
				if err != nil {
					http.Error(w, "The website is not part of this build. Build it with: npm run build, in web/.", http.StatusNotFound)
					return
				}
				h.Set("Cache-Control", "no-cache")
				h.Set("Content-Type", "text/html; charset=utf-8")
				http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(b))
				return
			}
		}
	})
}

// framing: only public forms and live sessions may be shown inside another website.
func framing(p string) string {
	if strings.HasPrefix(p, "/f/") || strings.HasPrefix(p, "/live/") {
		return "*"
	}
	return "'none'"
}
