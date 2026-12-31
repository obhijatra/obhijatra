// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"fmt"
	"net/http"
	"time"
)

// This file answers the page with which somebody tries out the network of a hall before an event
// (contracts/live-v1.md, section 5). It touches no session and saves nothing.

const (
	signs     = 5                      // the updates of one try
	signEvery = 400 * time.Millisecond // and the time between two of them
)

// checking lets one address try about ten phones at a time.
func (s *Service) checking(r *http.Request) error {
	if !s.limits.allow("check|"+s.crowd(r), 200, 5) {
		return errTooFast
	}
	return nil
}

// serveCheck is there and back as quickly as the network allows.
func (s *Service) serveCheck(w http.ResponseWriter, r *http.Request) error {
	if err := s.checking(r); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// serveSigns sends a few updates one after the other, in the same way as those of a session. A network that
// collects them hands them over together.
func (s *Service) serveSigns(w http.ResponseWriter, r *http.Request) error {
	if err := s.checking(r); err != nil {
		return err
	}
	eventStream(w)
	every := time.NewTicker(signEvery)
	defer every.Stop()
	for n := 1; ; n++ {
		if _, err := fmt.Fprintf(w, "id: %d\ndata: {}\n\n", n); err != nil || http.NewResponseController(w).Flush() != nil || n == signs {
			return nil
		}
		select {
		case <-r.Context().Done():
			return nil
		case <-s.ended:
			return nil
		case <-every.C:
		}
	}
}

// eventStream begins an answer that goes on for as long as the page listens.
func eventStream(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no") // proxies that collect answers must not collect this one
}
