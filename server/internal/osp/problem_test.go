// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// TestBusyDatabase: a change that waited too long for its turn is no fault that somebody has to look
// into. The device is told when to come again.
func TestBusyDatabase(t *testing.T) {
	for err, want := range map[error]struct {
		status int
		code   string
		again  string
	}{
		fmt.Errorf("saving: %w", store.ErrBusy):     {http.StatusServiceUnavailable, "busy", "60"},
		fmt.Errorf("saving: %w", store.ErrNotFound): {http.StatusNotFound, "not_found", ""},
		errors.New("the disk is full"):              {http.StatusInternalServerError, "internal", ""},
	} {
		p := problemFor(err)
		w := httptest.NewRecorder()
		writeProblem(w, p)
		if w.Code != want.status || p.Code != want.code || w.Header().Get("Retry-After") != want.again {
			t.Errorf("%v: %d %s, again after %q", err, w.Code, p.Code, w.Header().Get("Retry-After"))
		}
	}
}
