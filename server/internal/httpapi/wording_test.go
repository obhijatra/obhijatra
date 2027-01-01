// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Every code the server answers with, and every action in the audit log, needs a text in English and in
// Bangla. web/scripts/check-strings.mjs looks for them in the code. All tests in this package help to
// find those it does not see: worded reads each answer.

var texts = sync.OnceValues(func() (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for _, file := range []string{"errors.en", "errors.bn", "people.en", "people.bn", "public.en", "public.bn"} {
		b, err := os.ReadFile("../../../strings/" + file + ".json")
		if err != nil {
			return nil, err
		}
		words := map[string]string{}
		if err := json.Unmarshal(b, &words); err != nil {
			return nil, err
		}
		out[file] = words
	}
	return out, nil
})

func (w *world) hasText(area, code string) {
	all, err := texts()
	if err != nil {
		w.t.Error(err)
		return
	}
	for _, file := range []string{area + ".en", area + ".bn"} {
		if all[file][code] == "" {
			w.t.Errorf("strings/%s.json has no text for %s", file, code)
		}
	}
}

// refusal keeps the body of an answer that says no.
type refusal struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (r *refusal) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *refusal) Write(p []byte) (int, error) {
	if r.status >= 400 {
		r.body.Write(p)
	}
	return r.ResponseWriter.Write(p)
}

func (r *refusal) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (w *world) worded(h http.Handler) http.Handler {
	w.t.Cleanup(func() {
		var actions []string
		if err := w.s.DB.Read(context.Background(), func(t *store.Tx) error {
			return t.Rows(`SELECT DISTINCT action FROM audit_log`, nil, func(scan func(...any) error) error {
				var a string
				err := scan(&a)
				actions = append(actions, a)
				return err
			})
		}); err != nil {
			w.t.Error(err)
		}
		for _, a := range actions {
			w.hasText("people", "act_"+strings.Replace(a, ".", "_", 1))
		}
	})
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		out := &refusal{ResponseWriter: rw, status: http.StatusOK}
		h.ServeHTTP(out, r)
		var p Problem
		if out.status < 400 || json.Unmarshal(out.body.Bytes(), &p) != nil {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/public/") {
			w.hasText("public", "why_"+p.Code)
			return
		}
		w.hasText("errors", p.Code)
		for _, code := range p.Fields {
			w.hasText("errors", code)
		}
	})
}
