// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"testing"
	"time"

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

// TestStoppingWhilePagesFollowASession: a page follows a live session with a request that never ends. A server that
// waited for it would look as if it hung, and whoever updates it would wait too.
func TestStoppingWhilePagesFollowASession(t *testing.T) {
	old, log := slog.Default(), make(codeIn, 1)
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	state, stop := serveUntilReady(t, t.TempDir(), "-listen", "127.0.0.1:0", "-live-people", "1")
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar, Timeout: time.Minute}
	send := func(method, path, token string, in any) *http.Response {
		t.Helper()
		b, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequestWithContext(t.Context(), method, state.Listens+path, strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Obhijatra", "1")
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Live "+token)
		}
		w, err := browser.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	call := func(path string, want int, in, out any) {
		t.Helper()
		w := send(http.MethodPost, path, "", in)
		defer w.Body.Close()
		b, err := io.ReadAll(w.Body)
		if err != nil || w.StatusCode/100 != want {
			t.Fatalf("%s: %s %s %v", path, w.Status, b, err)
		}
		if out != nil {
			if err := json.Unmarshal(b, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	call("/api/v1/setup", 2, map[string]any{"code": <-log, "organisation": "Hall", "name": "Selina Parvin", "email": "selina@example.org", "password": testkit.Password, "language": "en"}, nil)
	var project struct{ ID string }
	call("/api/v1/projects", 2, map[string]any{"name": "Hall", "description": "", "colour": "teal"}, &project)
	var made struct{ Session struct{ ID string } }
	call("/api/v1/projects/"+project.ID+"/live", 2, live.Settings{Name: "Hall", Names: "off", MinShown: 1, Language: "en", Theme: "light", KeepDays: 90, Links: []live.Link{}, Blocked: []string{}}, &made)
	session := made.Session.ID
	call("/api/v1/live/"+session+"/control", 2, map[string]any{"do": "open", "interaction": "", "part": "", "n": 0, "alone": true, "text": "", "minutes": 0}, nil)
	var in struct{ Token string }
	call("/live/v1/s/"+session+"/join", 2, map[string]any{"key": id.Random(), "name": "", "passcode": ""}, &in)
	call("/live/v1/s/"+session+"/join", 4, map[string]any{"key": id.Random(), "name": "", "passcode": ""}, nil) // -live-people
	follows := send(http.MethodGet, "/live/v1/s/"+session+"/updates", in.Token, nil)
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
