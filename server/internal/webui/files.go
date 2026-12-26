// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// file is one file of the website.
type file struct {
	name string
	tag  string // names the content
	size int64
	kind string
	// packed are smaller copies that were made when the website was built, best first.
	packed []packed
}

type packed struct {
	encoding, ending string
	size             int64
}

// The packed copies we look for beside a file, best first.
var encodings = []packed{{encoding: "br", ending: ".br"}, {encoding: "gzip", ending: ".gz"}}

// The kinds are named here, because browsers are told not to guess, and the lists of the computer
// that the server runs on differ.
var kinds = map[string]string{
	".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".json": "application/json", ".map": "application/json", ".webmanifest": "application/manifest+json", ".wasm": "application/wasm", ".txt": "text/plain; charset=utf-8",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp", ".ico": "image/x-icon", ".woff2": "font/woff2",
	".zip": "application/zip", ".gz": "application/gzip", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// list reads all files once, to know what there is and to name the contents.
func list(root fs.FS) map[string]file {
	files := map[string]file{}
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		sum := sha256.New()
		size, err := io.Copy(sum, f)
		kind := kinds[path.Ext(name)]
		if kind == "" {
			kind = "application/octet-stream"
		}
		files[name] = file{name: name, tag: hex.EncodeToString(sum.Sum(nil))[:32], size: size, kind: kind}
		return err
	})
	if err != nil {
		panic(err) // the files are part of the program
	}
	for name, f := range files {
		for _, e := range encodings {
			if p, ok := files[name+e.ending]; ok {
				e.size = p.size
				f.packed = append(f.packed, e)
			}
		}
		files[name] = f
	}
	return files
}

// Files whose address holds a hash of their content never change: those of the bundler, and those in
// a folder such as tools/converter-0123456789ab/.
var hashed = regexp.MustCompile(`^(assets/|tools/[^/]+-[0-9a-f]{12,}/)`)

func (f file) serve(w http.ResponseWriter, r *http.Request, root fs.FS) {
	h := w.Header()
	name, tag := f.name, f.tag
	if len(f.packed) > 0 {
		h.Add("Vary", "Accept-Encoding")
	}
	for _, p := range f.packed {
		if accepts(r.Header.Values("Accept-Encoding"), p.encoding) {
			name, tag = f.name+p.ending, f.tag+"-"+p.encoding
			h.Set("Content-Encoding", p.encoding)
			// http.ServeContent does not say this by itself when there is an encoding.
			h.Set("Content-Length", strconv.FormatInt(p.size, 10))
			break
		}
	}
	h.Set("ETag", `"`+tag+`"`)
	h.Set("Content-Type", f.kind)
	if hashed.MatchString(f.name) {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	content, err := root.Open(name)
	if err != nil {
		http.Error(w, "the file cannot be read", http.StatusInternalServerError)
		return
	}
	defer func() { _ = content.Close() }()
	http.ServeContent(w, r, "", time.Time{}, content.(io.ReadSeeker))
}

// accepts reports whether a browser takes an encoding (RFC 9110, section 12.5.3).
func accepts(headers []string, encoding string) bool {
	others := false
	for item := range strings.SplitSeq(strings.Join(headers, ","), ",") {
		name, weight, _ := strings.Cut(item, ";")
		name = strings.TrimSpace(name)
		if name != "*" && !strings.EqualFold(name, encoding) {
			continue
		}
		q, given := strings.CutPrefix(strings.ToLower(strings.ReplaceAll(weight, " ", "")), "q=")
		value, err := strconv.ParseFloat(q, 64)
		yes := !given || err == nil && value > 0
		if name != "*" {
			return yes
		}
		others = yes
	}
	return others
}
