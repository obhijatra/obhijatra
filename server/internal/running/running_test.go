// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package running

import (
	"cmp"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNote(t *testing.T) {
	dir := t.TempDir()
	see := func(state string) State {
		t.Helper()
		s, ago, err := Read(dir)
		if err != nil || s.State != state || ago > Silent {
			t.Fatalf("%+v %v %v, wanted %q", s, ago, err, state)
		}
		return s
	}
	see("")
	n := Begin(dir, "1.0.0")
	first := see(Starting)
	if first.Version != "1.0.0" || time.Since(time.UnixMilli(first.Started)) > time.Minute {
		t.Errorf("%+v", first)
	}
	n.Worries([]string{"no backup"})
	n.Trouble("no certificate")
	n.Ready(State{Listens: "http://localhost:1"})
	if s := see(Ready); s.Trouble != "no certificate" || len(s.Worries) != 1 || s.Listens != "http://localhost:1" || s.Started != first.Started || s.Version != "1.0.0" {
		t.Errorf("%+v", s)
	}
	n.End(nil)
	see("")

	n = Begin(dir, "1.1.0")
	n.End(errors.New("no room"))
	if s := see(Failed); s.Error != "no room" || s.Version != "1.1.0" {
		t.Errorf("%+v", s)
	}

	// Someone who looks at a server that ended without a word sees how old the note is.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, File), old, old); err != nil {
		t.Fatal(err)
	}
	if _, ago, err := Read(dir); err != nil || ago < 59*time.Minute {
		t.Error(ago, err)
	}
	if err := os.WriteFile(filepath.Join(dir, File), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(dir); err == nil {
		t.Error("read half a file")
	}
}

func TestAServerThatStartsShowsThatItIsThere(t *testing.T) {
	dir := t.TempDir()
	n := Begin(dir, "1.0.0")
	defer n.End(nil)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, File), old, old); err != nil {
		t.Fatal(err)
	}
	time.Sleep(beat + time.Second)
	if _, ago, err := Read(dir); err != nil || ago > beat {
		t.Error(ago, err)
	}
}

// On Windows nobody can replace the file while somebody else reads it. The last word must not be lost by that:
// whoever waits for "ready" would take a good update back.
func TestTheLastWordIsNotLost(t *testing.T) {
	dir := t.TempDir()
	n := Begin(dir, "1.0.0")
	block := func() {
		t.Helper()
		// A folder with something in it cannot be replaced by a file either.
		if err := cmp.Or(os.Remove(filepath.Join(dir, File)), os.MkdirAll(filepath.Join(dir, File, "x"), 0o700)); err != nil {
			t.Fatal(err)
		}
	}
	free := func() {
		if err := os.RemoveAll(filepath.Join(dir, File)); err != nil {
			t.Error(err)
		}
	}
	block()
	n.Ready(State{Listens: "http://localhost:1"})
	free()
	for end := time.Now().Add(5 * beat); ; time.Sleep(50 * time.Millisecond) {
		if s, _, err := Read(dir); err == nil && s.State == Ready {
			break
		} else if time.Now().After(end) {
			t.Fatal(s, err)
		}
	}
	block()
	time.AfterFunc(200*time.Millisecond, free)
	n.End(errors.New("no room"))
	if s, _, err := Read(dir); err != nil || s.Error != "no room" {
		t.Error(s, err)
	}
}

func TestTheNoteGoesWhenNobodyHoldsItAnyMore(t *testing.T) {
	dir := t.TempDir()
	n := Begin(dir, "1.0.0")
	// A folder with something in it cannot be taken away, like a file on Windows that somebody else reads.
	note := filepath.Join(dir, File)
	held := filepath.Join(note, "x")
	if err := cmp.Or(os.Remove(note), os.MkdirAll(held, 0o700)); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { _ = os.Remove(held) })
	n.End(nil)
	if s, _, err := Read(dir); err != nil || s.State != "" {
		t.Error("the note is still there:", s, err)
	}
	// A beat that waited all the time writes what stands here, if it writes at all.
	if n.now.State != "" {
		t.Error("it would come back as", n.now.State)
	}
}

// Before a server has a certificate for its domain it refuses everybody, but it is there. One that has ended is not.
func TestAServerWithoutACertificate(t *testing.T) {
	web := httptest.NewUnstartedServer(http.NotFoundHandler())
	web.TLS = &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return nil, errors.New("none yet") }}
	web.Config.ErrorLog = log.New(io.Discard, "", 0)
	web.StartTLS() // puts in a certificate of its own, which nobody gets who asks for another name
	s := State{State: Ready, Listens: web.URL, Address: "https://survey.example.org"}
	if err := s.Answers(t.Context()); !errors.Is(err, ErrNoCertificate) {
		t.Error("with nothing but a refusal:", err)
	}
	web.Close()
	if err := s.Answers(t.Context()); err == nil || errors.Is(err, ErrNoCertificate) {
		t.Error("when it has ended:", err)
	}
}
