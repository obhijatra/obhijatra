// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

// A body may take defaultPatience, and a second more for every slowest bytes that have arrived, but
// it may never pause for longer than four times defaultPatience.
const (
	defaultPatience = 15 * time.Second
	slowest         = 1024
)

// limitBody gives the body of a request a deadline that moves forward only while enough of it
// arrives. Without one, a visitor could hold any number of connections by sending the start of a
// request and then nothing. It works for handlers that never read the body too, because the server
// itself waits for the rest before it takes the next request.
func limitBody(w http.ResponseWriter, r *http.Request, patience time.Duration) {
	if r.Body == nil || r.Body == http.NoBody {
		return
	}
	b := &patientBody{ReadCloser: r.Body, c: http.NewResponseController(w), start: time.Now(), patience: patience}
	b.move()
	r.Body = b
}

type patientBody struct {
	io.ReadCloser
	c        *http.ResponseController
	start    time.Time
	patience time.Duration
	got      int64
	set      time.Time
}

func (b *patientBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.got += int64(n)
	switch {
	case errors.Is(err, io.EOF):
		// Everything is here. A deadline would now cut off the answer: the server keeps reading, to
		// notice when the visitor leaves.
		_ = b.c.SetReadDeadline(time.Time{})
	case errors.Is(err, os.ErrDeadlineExceeded):
		return n, Problem{Status: http.StatusRequestTimeout, Code: "too_slow"}
	case err == nil:
		b.move()
	}
	return n, err
}

func (b *patientBody) move() {
	until := b.start.Add(b.patience + time.Duration(b.got)*time.Second/slowest)
	if pause := time.Now().Add(4 * b.patience); until.After(pause) {
		until = pause
	}
	if until.Sub(b.set) > b.patience/100 {
		b.set = until
		_ = b.c.SetReadDeadline(until)
	}
}
