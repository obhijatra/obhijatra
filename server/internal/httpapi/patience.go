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

// A body may take defaultPatience, and a second more for every slowest bytes that have arrived, but it
// may never pause for longer than maxPauses times defaultPatience. How long an answer may pause depends
// on whether it shares its connection: see limitAnswer.
const (
	defaultPatience = 15 * time.Second
	slowest         = 1024
	maxPauses       = 4
	sharedPauses    = 8
	alonePauses     = 60
)

// limitBody gives the body of a request a deadline that moves forward only while enough of it
// arrives. Without one, a visitor could hold any number of connections by sending the start of a
// request and then nothing. It works for handlers that never read the body too, because the server
// itself waits for the rest before it takes the next request.
//
// Time in which the handler does something else does not count: a busy server must not tell people
// that they are too slow, instead of what is really wrong with their request.
func limitBody(w http.ResponseWriter, r *http.Request, patience time.Duration) {
	if r.Body == nil || r.Body == http.NoBody {
		return
	}
	now := time.Now()
	b := &patientBody{ReadCloser: r.Body, c: http.NewResponseController(w), start: now, left: now, patience: patience}
	b.move()
	r.Body = b
}

type patientBody struct {
	io.ReadCloser
	c        *http.ResponseController
	start    time.Time // of the request, moved on by the time in which nobody read
	left     time.Time // when the last Read ended
	patience time.Duration
	got      int64
	set      time.Time // the deadline
}

func (b *patientBody) Read(p []byte) (int, error) {
	b.start = b.start.Add(time.Since(b.left))
	b.move()
	n, err := b.ReadCloser.Read(p)
	b.left = time.Now()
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
	if pause := time.Now().Add(maxPauses * b.patience); until.After(pause) {
		until = pause
	}
	if until.Sub(b.set) > b.patience/100 {
		b.set = until
		_ = b.c.SetReadDeadline(until)
	}
}

// patientWriter gives every piece of an answer a deadline. Without one, answers that a visitor never
// reads would wait for ever, and over HTTP/2 one connection holds many of them. The deadline is there
// only while a piece is on its way: large files, slow lines and work between two pieces may take long.
type patientWriter struct {
	http.ResponseWriter
	c     *http.ResponseController
	pause time.Duration
}

// Over HTTP/2 every answer on a connection waits for one piece of each of the others. On a slow line
// that must not take as long as a pause may.
const piece = 8 << 10

// limitAnswer sets how long an answer may pause. alone says that it has a connection of its own, or
// comes through a proxy. Then a pause holds up little, and does not mean that nobody reads: a proxy takes
// a megabyte or more at once, and nothing more until a visitor on a slow line has all of that.
func limitAnswer(w http.ResponseWriter, r *http.Request, patience time.Duration, alone bool) *patientWriter {
	p := &patientWriter{w, http.NewResponseController(w), sharedPauses * patience}
	if alone {
		p.pause = alonePauses * patience
	}
	if r.ProtoMajor == 1 {
		// The deadline of the last request is still there. A new one also covers what the server sends
		// before the answer ("100 Continue"). In HTTP/2 it would cut off work that takes longer.
		p.start()
	}
	return p
}

func (w *patientWriter) start() { _ = w.c.SetWriteDeadline(time.Now().Add(w.pause)) }
func (w *patientWriter) stop()  { _ = w.c.SetWriteDeadline(time.Time{}) }

func (w *patientWriter) Write(p []byte) (n int, err error) {
	defer w.stop()
	for {
		w.start()
		m, err := w.ResponseWriter.Write(p[n:min(n+piece, len(p))])
		if n += m; err != nil || n >= len(p) {
			return n, err
		}
	}
}

// ReadFrom is what io.Copy calls. Its own buffer is larger, and stays for as long as a visitor keeps the
// answer waiting.
func (w *patientWriter) ReadFrom(from io.Reader) (int64, error) {
	return io.CopyBuffer(struct{ io.Writer }{w}, from, make([]byte, piece))
}

// FlushError is what http.ResponseController calls.
func (w *patientWriter) FlushError() error {
	defer w.stop()
	w.start()
	return w.c.Flush()
}

func (w *patientWriter) Flush() { _ = w.FlushError() }

// Unwrap lets http.ResponseController reach what this writer does not do itself.
func (w *patientWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
