// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// codeIn reads the log of a new server up to the code that sets it up.
type codeIn chan string

func (c codeIn) Write(line []byte) (int, error) {
	if m := regexp.MustCompile(`code=(\S+)`).FindSubmatch(line); m != nil {
		c <- string(m[1])
	}
	return len(line), nil
}

// host is somebody who has just set a server up, with their browser.
type host struct {
	t       *testing.T
	url     string
	browser *http.Client
	site    httpapi.MeSite
}

// newHost starts a server without data and sets it up.
func newHost(t *testing.T, options ...string) (h *host, stop func() error) {
	t.Helper()
	old, log := slog.Default(), make(codeIn, 1)
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	state, stop := serveUntilReady(t, t.TempDir(), options...)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // whose certificate it is does not matter here
	h = &host{t: t, url: state.Listens, browser: &http.Client{Jar: jar, Timeout: time.Minute, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}}
	var me httpapi.Me
	h.call("/api/v1/setup", 2, map[string]any{"code": <-log, "organisation": "Hall", "name": "Selina Parvin", "email": "selina@example.org", "password": testkit.Password, "language": "en"}, &me)
	h.site = me.Site
	return h, stop
}

func (h *host) send(method, path, token string, in any) *http.Response {
	h.t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		h.t.Fatal(err)
	}
	r, err := http.NewRequestWithContext(h.t.Context(), method, h.url+path, strings.NewReader(string(b)))
	if err != nil {
		h.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Live "+token)
	}
	w, err := h.browser.Do(r)
	if err != nil {
		h.t.Fatal(err)
	}
	return w
}

// call sends something and wants an answer whose status begins with a figure.
func (h *host) call(path string, want int, in, out any) {
	h.t.Helper()
	w := h.send(http.MethodPost, path, "", in)
	defer w.Body.Close()
	b, err := io.ReadAll(w.Body)
	if err != nil || w.StatusCode/100 != want {
		h.t.Fatalf("%s: %s %s %v", path, w.Status, b, err)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			h.t.Fatal(err)
		}
	}
}

// TestStoppingWhilePagesFollowASession: a page follows a live session with a request that never ends. A server that
// waited for it would look as if it hung, and whoever updates it would wait too.
func TestStoppingWhilePagesFollowASession(t *testing.T) {
	h, stop := newHost(t, "-listen", "127.0.0.1:0", "-live-people", "1")
	if h.site.Spelled || h.site.CertificatePage != "" {
		t.Errorf("%+v", h.site)
	}
	var project struct{ ID string }
	h.call("/api/v1/projects", 2, map[string]any{"name": "Hall", "description": "", "colour": "teal"}, &project)
	var made struct{ Session struct{ ID string } }
	h.call("/api/v1/projects/"+project.ID+"/live", 2, live.Settings{Name: "Hall", Names: "off", MinShown: 1, Language: "en", Theme: "light", KeepDays: 90, Links: []live.Link{}, Blocked: []string{}}, &made)
	session := made.Session.ID
	h.call("/api/v1/live/"+session+"/control", 2, map[string]any{"do": "open", "interaction": "", "part": "", "n": 0, "alone": true, "text": "", "minutes": 0}, nil)
	var in struct{ Token string }
	h.call("/live/v1/s/"+session+"/join", 2, map[string]any{"key": id.Random(), "name": "", "passcode": ""}, &in)
	h.call("/live/v1/s/"+session+"/join", 4, map[string]any{"key": id.Random(), "name": "", "passcode": ""}, nil) // -live-people
	follows := h.send(http.MethodGet, "/live/v1/s/"+session+"/updates", in.Token, nil)
	defer follows.Body.Close()
	news := bufio.NewReader(follows.Body)
	if line, err := news.ReadString('\n'); err != nil || follows.StatusCode != http.StatusOK {
		t.Fatal(follows.Status, line, err)
	}
	begun := time.Now()
	if err := stop(); err != nil {
		t.Error(err)
	}
	if took := time.Since(begun); took > 10*time.Second {
		t.Errorf("stopping took %s", took)
	}
	if _, err := io.Copy(io.Discard, news); err != nil {
		t.Errorf("the page did not hear that the server ends: %v", err)
	}
}

// What the website says of addresses when nothing leads from the usual port to the encrypted one.
func TestAddressesThatPeopleType(t *testing.T) {
	page := freePort(t)
	for at, want := range map[string]string{"off": "", page: "http://" + page} {
		h, stop := newHost(t, "--office", "127.0.0.1", "--listen", freePort(t), "--office-page", at)
		if !h.site.Spelled || h.site.CertificatePage != want {
			t.Errorf("%s: %+v", at, h.site)
		}
		if err := stop(); err != nil {
			t.Error(err)
		}
	}
}
