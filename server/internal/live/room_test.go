// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// room is a session that is open, with a host and a server that people can reach.
type room struct {
	t       testing.TB
	s       *site.Site
	c       *testkit.Clock
	svc     *Service
	web     *httptest.Server
	may     authz.Scope
	project string
	session string
}

var background = context.Background()

func newRoom(t testing.TB, s *site.Site, c *testkit.Clock) *room {
	return newRoomWith(t, s, c, Settings{})
}

func newRoomWith(t testing.TB, s *site.Site, c *testkit.Clock, with Settings) *room {
	t.Helper()
	r := &room{t: t, s: s, c: c, svc: New(s), project: testkit.Project(t, s, "Water")}
	_, who := testkit.Person(t, s, "Host "+r.project, "live-host", r.project)
	var err error
	if r.may, err = authz.Decide(who, authz.LiveHost, r.project); err != nil {
		t.Fatal(err)
	}
	with.Name, with.Names = or(with.Name, "Training"), or(with.Names, "optional")
	made, err := r.svc.Create(background, r.may, with, "")
	if err != nil {
		t.Fatal(err)
	}
	r.session = made.ID
	r.do(Control{Do: "open"})
	r.serve()
	t.Cleanup(func() { r.svc.Stop() })
	return r
}

// serve starts the web server, or another one with nothing in memory.
func (r *room) serve() {
	r.svc.Stop()
	svc := New(r.s)
	svc.Most, svc.TrustProxy = r.svc.Most, r.svc.TrustProxy
	r.svc = svc
	r.web = httptest.NewServer(svc.Handler())
	web := r.web
	r.t.Cleanup(func() {
		svc.Stop()
		web.CloseClientConnections()
		web.Close()
	})
}

func (r *room) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *room) fails(err error, want string) {
	r.t.Helper()
	if err == nil || err.Error() != want {
		r.t.Errorf("%v, want %q", err, want)
	}
}

func (r *room) do(c Control) {
	r.t.Helper()
	r.must(r.svc.Do(background, r.may, r.session, c, ""))
}

func (r *room) add(d Draft) string {
	r.t.Helper()
	made, err := r.svc.Add(background, r.may, r.session, d, "")
	r.must(err)
	return made
}

// live adds an interaction and starts it.
func (r *room) live(d Draft) string {
	r.t.Helper()
	made := r.add(d)
	r.do(Control{Do: "start", Interaction: made})
	return made
}

// items does something with items as they are now.
func (r *room) items(do string, ids ...string) error {
	r.t.Helper()
	changed, err := r.svc.Items(background, r.may, r.session, ItemsDo{IDs: ids, Seen: r.versions(ids...), Do: do}, "")
	if len(changed) > 0 {
		r.t.Errorf("%v have changed", changed)
	}
	return err
}

// versions are those that a host has who has just looked.
func (r *room) versions(ids ...string) (out []string) {
	r.t.Helper()
	r.read(func(t *store.Tx) error {
		for _, one := range ids {
			m, err := t.LiveItem(r.session, one)
			if err != nil {
				return err
			}
			out = append(out, version(m))
		}
		return nil
	})
	return out
}

// later moves time on and brings the totals up to date, as the clock of the server would.
func (r *room) later(d time.Duration) {
	r.t.Helper()
	r.c.Add(d)
	h, release, err := r.svc.hub(background, r.session)
	r.must(err)
	defer release()
	h.mu.Lock()
	defer h.mu.Unlock()
	r.must(h.refresh(background, false))
}

// guest is somebody with a phone, or a page that shows a session.
type guest struct {
	r     *room
	token string
	seq   int64
	host  bool
}

// call asks the server for something. to is what comes after the session in the path.
func (g *guest) call(method, to string, in any) (int, []byte) {
	g.r.t.Helper()
	return g.r.call(method, "/live/v1/s/"+g.r.session+to, in, http.Header{"Authorization": {"Live " + g.token}})
}

func (r *room) call(method, path string, in any, head http.Header) (int, []byte) {
	r.t.Helper()
	var body io.Reader
	if in != nil {
		body = bytes.NewReader(pack(in))
	}
	req, err := http.NewRequestWithContext(background, method, r.web.URL+path, body)
	r.must(err)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range head {
		req.Header[k] = v
	}
	res, err := http.DefaultClient.Do(req)
	r.must(err)
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	r.must(err)
	return res.StatusCode, out
}

func codeOf(b []byte) string {
	var p problem
	_ = json.Unmarshal(b, &p)
	return p.Code
}

type entering struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Passcode string `json:"passcode"`
}

func (r *room) enter(in entering) (*guest, string) {
	r.t.Helper()
	status, b := r.call("POST", "/live/v1/s/"+r.session+"/join", in, nil)
	if status != http.StatusOK {
		return nil, codeOf(b)
	}
	var out struct{ Token string }
	r.must(json.Unmarshal(b, &out))
	return &guest{r: r, token: out.Token}, ""
}

func (r *room) guest(name string) *guest {
	r.t.Helper()
	g, code := r.enter(entering{Key: id.Random(), Name: name})
	if code != "" {
		r.t.Fatal(code)
	}
	return g
}

// screen is the page for the wall.
func (r *room) screen() *guest {
	r.t.Helper()
	link, err := r.svc.Screen(background, r.may, r.session, "")
	r.must(err)
	session, token, _ := strings.Cut(link, ".")
	if session != r.session {
		r.t.Fatalf("a link to %s", session)
	}
	return &guest{r: r, token: token}
}

func (g *guest) state() (out State) {
	g.r.t.Helper()
	status, b := g.call("GET", "/state", nil)
	if status != http.StatusOK {
		g.r.t.Fatalf("%d %s", status, b)
	}
	g.r.must(json.Unmarshal(b, &out))
	return out
}

// host is the state as hosts see it.
func (r *room) host() (out State) {
	r.t.Helper()
	w := httptest.NewRecorder()
	r.must(r.svc.Watch(w, httptest.NewRequestWithContext(background, "GET", "/", nil), r.session, "state"))
	r.must(json.Unmarshal(w.Body.Bytes(), &out))
	return out
}

func (s State) of(interaction string) *Interaction {
	for i := range s.Interactions {
		if s.Interactions[i].ID == interaction {
			return &s.Interactions[i]
		}
	}
	return nil
}

func (g *guest) list(interaction, query string) (out List) {
	g.r.t.Helper()
	status, b := g.call("GET", "/items/"+interaction+"?"+query, nil)
	if status != http.StatusOK {
		g.r.t.Fatalf("%d %s", status, b)
	}
	g.r.must(json.Unmarshal(b, &out))
	return out
}

func (r *room) hostList(interaction, query string) (out List) {
	r.t.Helper()
	w := httptest.NewRecorder()
	q := httptest.NewRequestWithContext(background, "GET", "/?"+query, nil)
	q.SetPathValue("interaction", interaction)
	r.must(r.svc.Watch(w, q, r.session, "items"))
	r.must(json.Unmarshal(w.Body.Bytes(), &out))
	return out
}

func texted(l List) (out []string) {
	for _, i := range l.Items {
		out = append(out, i.Text)
	}
	return out
}

// post sends events as they are.
func (g *guest) post(events ...Event) []Result {
	g.r.t.Helper()
	status, b := g.call("POST", "/events", map[string]any{"events": events})
	var out struct{ Results []Result }
	if status != http.StatusOK || json.Unmarshal(b, &out) != nil || len(out.Results) != len(events) {
		g.r.t.Fatalf("%d %s", status, b)
	}
	return out.Results
}

// event is the next thing somebody does.
func (g *guest) event(kind, target string, value any) Event {
	g.seq++
	return Event{ID: id.Random(), Seq: g.seq, Type: kind, Target: target, Value: pack(value)}
}

// send does it, and returns what became of it: taken, late or the code of a refusal.
func (g *guest) send(kind, target string, value any) string {
	g.r.t.Helper()
	return outcome(g.post(g.event(kind, target, value))[0])
}

func outcome(r Result) string { return or(r.Code, r.Result) }

type say = map[string]any

// write puts up an entry and returns its ID.
func (g *guest) write(target, text string) string {
	g.r.t.Helper()
	item := id.Random()
	if got := g.send("item", target, say{"item": item, "text": text, "named": true}); got != "taken" {
		g.r.t.Fatalf("%q: %s", text, got)
	}
	return item
}

// quizzed answers a question of a quiz.
func (g *guest) quizzed(quiz, part string, used int64, options ...string) string {
	g.r.t.Helper()
	e := g.event("answer", quiz, Value{Options: options})
	e.Part, e.Used = part, used
	return outcome(g.post(e)[0])
}

// listener reads a stream.
type listener struct {
	t    testing.TB
	news chan State
	stop func()
	have State
}

func (g *guest) listen(after int64) *listener {
	g.r.t.Helper()
	ctx, stop := context.WithCancel(background)
	req, err := http.NewRequestWithContext(ctx, "GET", g.r.web.URL+"/live/v1/s/"+g.r.session+"/updates?after="+strconv.FormatInt(after, 10), nil)
	g.r.must(err)
	req.Header.Set("Authorization", "Live "+g.token)
	res, err := http.DefaultClient.Do(req) //nolint:bodyclose // closed below, when the stream ends
	g.r.must(err)
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		g.r.t.Fatal(res.Status)
	}
	l := &listener{t: g.r.t, news: make(chan State, 1000), stop: stop}
	go func() {
		defer close(l.news)
		defer func() { _ = res.Body.Close() }()
		lines := bufio.NewScanner(res.Body)
		lines.Buffer(nil, 10<<20)
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				var s State
				if json.Unmarshal([]byte(data), &s) != nil {
					return
				}
				l.news <- s
			}
		}
	}()
	g.r.t.Cleanup(stop)
	return l
}

// next takes one event into what the page has.
func (l *listener) next() State {
	l.t.Helper()
	select {
	case s, ok := <-l.news:
		if !ok {
			l.t.Fatal("the stream has ended")
		}
		l.have = merged(l.have, s)
		return s
	case <-time.After(testkit.Allowed(5 * time.Second)):
		l.t.Fatal("no news")
	}
	return State{}
}

// until reads on until what the page has is as wanted.
func (l *listener) until(what string, ok func(State) bool) {
	l.t.Helper()
	for !ok(l.have) {
		select {
		case s, open := <-l.news:
			if !open {
				l.t.Fatalf("the stream ended before: %s", what)
			}
			l.have = merged(l.have, s)
		case <-time.After(testkit.Allowed(5 * time.Second)):
			l.t.Fatalf("never came: %s; there is %s", what, pack(l.have))
		}
	}
}

// merged does what a page does with news: it puts the new in place of the old.
func merged(have, news State) State {
	if news.All {
		return news
	}
	have.Rev, have.Time = news.Rev, news.Time
	for _, i := range news.Interactions {
		if old := have.of(i.ID); old != nil {
			*old = i
		} else {
			have.Interactions = append(have.Interactions, i)
		}
	}
	var left []Interaction
	for _, i := range have.Interactions {
		if !slices.Contains(news.Gone, i.ID) {
			left = append(left, i)
		}
	}
	have.Interactions = left
	if news.Session != nil {
		have.Session = news.Session
	}
	if news.Notice != nil {
		have.Notice = news.Notice
	}
	if news.Counts != nil {
		have.Counts = news.Counts
	}
	if m := news.Me; m != nil {
		if have.Me == nil {
			have.Me = &Me{}
		}
		if m.Name != nil {
			have.Me.Name = m.Name
		}
		if m.Answers != nil {
			have.Me.Answers = m.Answers
		}
		if m.Votes != nil {
			have.Me.Votes = m.Votes
		}
		if m.Items != nil {
			have.Me.Items = m.Items
		}
		if m.Quiz != nil {
			have.Me.Quiz = m.Quiz
		}
	}
	return have
}

func (r *room) write(fn func(*store.Tx) error) {
	r.t.Helper()
	r.must(r.s.DB.Write(background, fn))
}

func (r *room) read(fn func(*store.Tx) error) {
	r.t.Helper()
	r.must(r.s.DB.Read(background, fn))
}

// optionsOf makes options of these texts. The IDs are made up when they are saved.
func optionsOf(texts ...string) (out []Option) {
	for _, t := range texts {
		out = append(out, Option{ID: id.Random(), Text: t})
	}
	return out
}

func unpack(b []byte, into any) error { return json.Unmarshal(b, into) }
