// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package webui serves the built website, which is part of the program.
package webui

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// The website is built by "npm run build" in web/ and copied here before the program is built.
//
//go:embed all:dist
var dist embed.FS

const notBuilt = "The website is not part of this build. Build it with: npm run build, in web/."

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

// Texts returns the files of the website with such a name; the converter for spreadsheets is in a folder that is
// called after its content.
func Texts(pattern string) ([]string, error) {
	names, err := fs.Glob(dist, "dist/"+pattern)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range names {
		b, err := dist.ReadFile(name)
		if err != nil {
			return nil, err
		}
		out = append(out, string(b))
	}
	return out, nil
}

// Handler serves files and pages. Unknown addresses get the page of their part, which shows
// "not found" itself.
func Handler() http.Handler {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return handler(root)
}

// Office is what a server with a certificate of its own shows where nothing is encrypted: the page that explains
// how to install the certificate, and the certificate. The page looks whether the address, the encrypted one,
// can be reached; about is what it has to know, as JSON. If somebody opened it at another address, it looks there
// too: routers sometimes give a computer a new one.
func Office(address string, about, certificate []byte) http.Handler {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return office(root, address, about, certificate)
}

func office(root fs.FS, address string, about, certificate []byte) http.Handler {
	files := list(root)
	port := ""
	if u, err := url.Parse(address); err == nil && u.Port() != "" {
		port = ":" + u.Port()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; "+
			"connect-src 'self' "+address+there(r.Host, port, address)+"; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		switch name := strings.TrimPrefix(path.Clean(r.URL.Path), "/"); {
		case name == "office.json":
			h.Set("Content-Type", kinds[".json"])
			h.Set("Cache-Control", "no-store")
			_, _ = w.Write(about)
		case name == "obhijatra.crt":
			// With this kind phones and computers know what to do with the file.
			h.Set("Content-Type", "application/x-x509-ca-cert")
			h.Set("Cache-Control", "no-store")
			_, _ = w.Write(certificate)
		case strings.HasPrefix(name, "assets/"):
			if f, ok := files[name]; ok {
				f.serve(w, r, root)
				return
			}
			http.NotFound(w, r)
		default:
			f, ok := files["office/index.html"]
			if !ok {
				http.Error(w, notBuilt, http.StatusNotFound)
				return
			}
			f.serve(w, r, root)
		}
	})
}

// there is the encrypted address on the host that somebody asked for, with a space before it. It becomes part of the
// rules for the page, so only a plain name or address counts. Those rules know no addresses such as [fd00::5].
func there(host, port, known string) string {
	name, _, _ := strings.Cut(host, ":")
	if name == "" || strings.Trim(strings.ToLower(name), "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		return ""
	}
	if at := "https://" + name + port; at != known {
		return " " + at
	}
	return ""
}

func handler(root fs.FS) http.Handler {
	files := list(root)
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
		// The page about an office's certificate is of no use here; see Office.
		if f, ok := files[name]; ok && !strings.HasPrefix(name, "office/") {
			f.serve(w, r, root)
			return
		}
		if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "tools/") {
			http.NotFound(w, r)
			return
		}
		for _, p := range pages {
			if strings.HasPrefix(r.URL.Path, p.prefix) || r.URL.Path+"/" == p.prefix {
				f, ok := files[p.file]
				if !ok {
					http.Error(w, notBuilt, http.StatusNotFound)
					return
				}
				f.serve(w, r, root)
				return
			}
		}
	})
}

// open returns a file of the website, or nil. The files are part of the program and are read from there
// piece by piece: with a copy for every request, visitors who ask and never read could fill the memory.
func open(root fs.FS, name string) io.ReadSeekCloser {
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	if about, err := f.Stat(); err != nil || about.IsDir() {
		_ = f.Close()
		return nil
	}
	return f.(io.ReadSeekCloser)
}

// framing: only public forms and live sessions may be shown inside another website.
func framing(p string) string {
	if strings.HasPrefix(p, "/f/") || strings.HasPrefix(p, "/live/") {
		return "*"
	}
	return "'none'"
}
