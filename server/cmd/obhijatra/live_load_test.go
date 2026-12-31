// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build linux && !race

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// A hall with this many people, who all answer within this time.
const (
	hall   = 1000
	moment = 2 * time.Second
)

// TestAThousandPeopleAnswerAtOnce runs the real program on one processor, as the smallest rented servers
// have, and lets 1,000 people take part in a session over https. They all come from one address, as
// behind the router of a hall, which is the hardest case for the limits of one address. The race detector
// slows everything down many times over, so this file is not part of tests that use it.
func TestAThousandPeopleAnswerAtOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a minute")
	}
	program := filepath.Join(t.TempDir(), "obhijatra")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Run("built-in database", func(t *testing.T) { fullHall(t, program, "") })
	t.Run("PostgreSQL", func(t *testing.T) {
		database := testkit.Postgres(t)
		if database == "" {
			t.Skip("there is no PostgreSQL to test with")
		}
		fullHall(t, program, database)
	})
}

func fullHall(t *testing.T, program, database string) {
	s := startProgram(t, program, database)
	table := table{}
	defer func() { table.write(t) }()

	// ---- The host prepares a session ----
	var project, made struct {
		ID string `json:"id"`
	}
	var session struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	s.host(t, "POST", "/api/v1/projects", map[string]any{"name": "Hall", "description": "", "colour": "teal"}, &project)
	s.host(t, "POST", "/api/v1/projects/"+project.ID+"/live", live.Settings{Name: "Full hall", Names: "asked", MinShown: 1, Language: "en", Theme: "light", KeepDays: 90, Links: []live.Link{}, Blocked: []string{}}, &session)
	at := "/api/v1/live/" + session.Session.ID
	options := func(n int, right bool) (out []map[string]any) {
		for i := range n {
			out = append(out, map[string]any{"id": id.Random(), "text": fmt.Sprintf("Answer number %d", i+1), "correct": right && i == 0})
		}
		return out
	}
	add := func(kind, title string, content map[string]any) string {
		s.host(t, "POST", at+"/interactions", map[string]any{"kind": kind, "title": title, "picture": "", "results": "shown", "content": content}, &made)
		return made.ID
	}
	chosen, part, quizOptions := options(5, false), id.Random(), options(4, true)
	choice := add("choice", "What does your village need first?", map[string]any{"options": chosen, "min": 1, "max": 1})
	words := add("words", "One word for this year", map[string]any{"length": 25, "entries": 3})
	quiz := add("quiz", "Safe water", map[string]any{"speed": true, "board": "each", "parts": []any{map[string]any{"id": part, "title": "How long must water boil?", "seconds": 60, "options": quizOptions}}})
	ask := add("questions", "Your questions", map[string]any{"length": 200, "asking": true, "voting": true, "moderated": false})
	control := func(do, interaction string, n int) {
		s.host(t, "POST", at+"/control", map[string]any{"do": do, "interaction": interaction, "part": "", "n": n, "alone": true, "text": "", "minutes": 0}, nil)
	}
	control("open", "", 0)
	empty := s.memory(t)
	table.add("Memory of the program before anybody joins", "%d MB", empty)

	// ---- Everybody joins within ten seconds, and listens ----
	people := make([]*participant, hall)
	for i := range people {
		people[i] = &participant{s: s, session: session.Session.ID, name: fmt.Sprintf("Person %d", i), seen: map[string]time.Time{}}
	}
	table.delays("Joining, with the first connection", each(t, people, 10*time.Second, func(p *participant) error { return p.join(t.Context()) }))
	for _, p := range people {
		if err := p.listen(t.Context(), t); err != nil {
			t.Fatal(err)
		}
	}
	everybody := func(mark string) func() bool {
		return func() bool {
			return !slices.ContainsFunc(people, func(p *participant) bool { return p.when(mark).IsZero() })
		}
	}
	wait(t, "the first news", everybody("first"))
	table.add("Memory with 1,000 people listening", "%d MB", s.memory(t))

	news := func(what, mark string, since time.Time) {
		wait(t, what, everybody(mark))
		table.delays(what, delays(people, mark, since))
	}
	starts := func(what, interaction string) {
		since := time.Now()
		control("start", interaction, 0)
		news(what, "live "+interaction, since)
	}
	busy := func(what string, do func(p *participant) error) {
		before := s.processor(t)
		table.delays(what, each(t, people, moment, do))
		table.add("… and the processor time for that", "%.1f s", (s.processor(t) - before).Seconds())
	}

	// ---- A choice ----
	starts("A new poll reaches everybody", choice)
	want := map[string]int{}
	for i, p := range people {
		p.choice = chosen[i*i%5]["id"].(string)
		want[p.choice]++
	}
	busy("1,000 answers within 2 seconds, each", func(p *participant) error {
		return p.send(t.Context(), map[string]any{"type": "answer", "target": choice, "value": map[string]any{"options": []string{p.choice}}})
	})
	news("The complete result reaches everybody", "all "+choice, time.Now())
	totals := s.totals(t, at)[choice]
	if totals.People != hall {
		t.Errorf("%d people are counted, not %d", totals.People, hall)
	}
	for o, n := range want {
		if totals.Votes[o] != n {
			t.Errorf("an option has %d votes, not %d", totals.Votes[o], n)
		}
	}

	// ---- The Wi-Fi of the hall fails for a moment, while a word cloud begins ----
	// The server does not hear of it: to it, all the old connections are still there.
	for _, p := range people {
		p.vanish()
	}
	control("start", words, 0)
	back := time.Now()
	table.delays("The Wi-Fi of the hall fails without a word, and 1,000 phones come back within 2 seconds, each", each(t, people, moment, func(p *participant) error {
		start, tries := time.Now(), 0
		for ; p.listen(t.Context(), t) != nil; tries++ {
			if time.Since(start) > time.Minute {
				return errors.New("no connection after a minute")
			}
			// As the page does (web/src/polls/follow.ts).
			time.Sleep(time.Duration(float64(min(15*time.Second, 500*time.Millisecond<<min(tries+1, 5))) * (0.5 + mathrand.Float64())))
			p.connect()
		}
		for p.when("live " + words).IsZero() {
			if time.Since(start) > time.Minute {
				return errors.New("no news after coming back")
			}
			time.Sleep(time.Millisecond)
		}
		return nil
	}))
	table[len(table)-1].allowed = 20 * time.Second // there is room for 24 more connections, and phones wait before they try again
	t.Logf("everybody was back after %v", time.Since(back).Round(time.Millisecond))
	busy("1,000 people send three words each within 2 seconds, each", func(p *participant) error {
		some := []string{"water", "hope", fmt.Sprintf("word %d", mathrand.IntN(300))}
		return p.send(t.Context(), map[string]any{"type": "answer", "target": words, "value": map[string]any{"words": some}})
	})
	news("The complete word cloud reaches everybody", "all "+words, time.Now())

	// ---- A quiz: everybody gets points of their own ----
	starts("A quiz reaches everybody", quiz)
	since := time.Now()
	control("ask", quiz, 1)
	news("A question of the quiz reaches everybody", "ask "+quiz, since)
	busy("1,000 answers in the quiz within 2 seconds, each", func(p *participant) error {
		return p.send(t.Context(), map[string]any{
			"type": "answer", "target": quiz, "part": part, "used": 700,
			"value": map[string]any{"options": []string{quizOptions[mathrand.IntN(4)]["id"].(string)}},
		})
	})
	control("stop", quiz, 0)
	since = time.Now()
	control("answer", quiz, 0)
	news("Everybody has their own points and place (the server first waits 2 seconds for late answers)", "points "+quiz, since)

	// ---- The questions of the audience: everybody votes, and gets the list again ----
	control("start", ask, 0)
	item := id.Random()
	if err := people[0].send(t.Context(), map[string]any{"type": "item", "target": ask, "value": map[string]any{"item": item, "text": "When does the clinic open?", "named": false}}); err != nil {
		t.Fatal(err)
	}
	busy("1,000 votes for a question within 2 seconds, each", func(p *participant) error {
		if p == people[0] {
			return nil // nobody votes for their own
		}
		return p.send(t.Context(), map[string]any{"type": "vote", "target": item, "value": map[string]any{"vote": 1}})
	})
	table.delays("1,000 people fetch the list of questions within 2 seconds, each", each(t, people, moment, func(p *participant) error {
		var list struct {
			Items []struct {
				Up int `json:"up"`
			} `json:"items"`
		}
		if err := p.ask(t.Context(), "GET", "items/"+ask+"?sort=liked", nil, &list); err != nil {
			return err
		}
		if len(list.Items) != 1 || list.Items[0].Up != hall-1 {
			return fmt.Errorf("the list has %+v", list.Items)
		}
		return nil
	}))

	// ---- A network that lets no stream through: everybody asks every three seconds ----
	for _, p := range people {
		p.lose()
	}
	table.delays("Without streams, 1,000 questions for news within 3 seconds, each", each(t, people, 3*time.Second, func(p *participant) error {
		return p.ask(t.Context(), "GET", "changes?after="+strconv.FormatInt(p.rev, 10), nil, nil)
	}))
	most := s.most(t)
	table.add("Most memory of the program at any time", "%d MB", most)

	table.check(t)
	// This fits a server with 1 GB beside everything else.
	if most > 500 {
		t.Errorf("the program needed %d MB", most)
	}
}

// ---- Figures ----

type line struct {
	what, says    string
	most, allowed time.Duration
}
type table []line

func (l *table) add(what, format string, args ...any) {
	*l = append(*l, line{what: what, says: fmt.Sprintf(format, args...)})
}

// delays allows three seconds: what a person notices, with room for a busy machine.
func (l *table) delays(what string, all []time.Duration) {
	slices.Sort(all)
	ms := func(d time.Duration) int64 { return d.Milliseconds() }
	half, almost, most := all[len(all)/2], all[len(all)*95/100], all[len(all)-1]
	*l = append(*l, line{what, fmt.Sprintf("half in %d ms, 95 of 100 in %d ms, the last in %d ms", ms(half), ms(almost), ms(most)), most, 3 * time.Second})
}

func (l *table) check(t *testing.T) {
	for _, x := range *l {
		if x.most > x.allowed {
			t.Errorf("%s: %s", x.what, x.says)
		}
	}
}

// write shows the figures in the log, and on GitHub on the page of the run.
func (l *table) write(t *testing.T) {
	var out strings.Builder
	fmt.Fprintf(&out, "### 1,000 people in a live session, %s, one processor\n\n| What | How long, how much |\n|---|---|\n", t.Name()[strings.LastIndex(t.Name(), "/")+1:])
	for _, x := range *l {
		fmt.Fprintf(&out, "| %s | %s |\n", x.what, x.says)
	}
	t.Log("\n" + out.String())
	if to := os.Getenv("GITHUB_STEP_SUMMARY"); to != "" {
		if f, err := os.OpenFile(to, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.WriteString(out.String() + "\n")
			_ = f.Close()
		}
	}
}

// each lets everybody do something at a moment of their own within the time given, and says how long it
// took for each.
func each(t *testing.T, people []*participant, within time.Duration, do func(p *participant) error) []time.Duration {
	t.Helper()
	took := make([]time.Duration, len(people))
	wrong := make([]error, len(people))
	var all sync.WaitGroup
	for i, p := range people {
		all.Go(func() {
			time.Sleep(mathrand.N(within))
			start := time.Now()
			wrong[i] = do(p)
			took[i] = time.Since(start)
		})
	}
	all.Wait()
	if err := errors.Join(wrong...); err != nil {
		text := err.Error()
		t.Fatal(text[:min(len(text), 2000)])
	}
	return took
}

// delays says how long after a moment each person saw something.
func delays(people []*participant, mark string, since time.Time) []time.Duration {
	out := make([]time.Duration, len(people))
	for i, p := range people {
		out[i] = max(0, p.when(mark).Sub(since))
	}
	return out
}

func wait(t *testing.T, what string, done func() bool) {
	t.Helper()
	for start := time.Now(); !done(); time.Sleep(2 * time.Millisecond) {
		if time.Since(start) > 30*time.Second {
			t.Fatalf("%s: not after 30 seconds", what)
		}
	}
}

// ---- The program ----

type runningServer struct {
	url     string
	roots   *x509.CertPool
	pid     int
	browser *http.Client // of the host
}

func startProgram(t *testing.T, program, database string) *runningServer {
	t.Helper()
	dir := t.TempDir()
	certificate, key, roots := selfSigned(t, dir)
	//nolint:gosec // the program that was built from this folder a moment ago
	c := exec.CommandContext(t.Context(), program, "serve", "-listen", "127.0.0.1:0", "-tls-cert", certificate, "-tls-key", key,
		"-data", filepath.Join(dir, "data"), "-keys", filepath.Join(dir, "keys.json"), "-database", database)
	c.Env = append(os.Environ(), "GOMAXPROCS=1")
	c.Cancel = func() error { return c.Process.Signal(os.Interrupt) }
	c.WaitDelay = 30 * time.Second
	log, err := c.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Signal(os.Interrupt)
		_ = c.Wait()
	})
	s := &runningServer{roots: roots, pid: c.Process.Pid}
	code := ""
	ready := make(chan struct{})
	go func() {
		lines, open := bufio.NewScanner(log), true
		for lines.Scan() {
			if m := regexp.MustCompile(`code=(\S+)`).FindStringSubmatch(lines.Text()); m != nil {
				code = m[1]
			}
			if m := regexp.MustCompile(`ready address=(\S+)`).FindStringSubmatch(lines.Text()); m != nil && open {
				s.url, open = m[1], false
				close(ready)
			}
			if strings.Contains(lines.Text(), " ERROR ") {
				t.Error(lines.Text())
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(time.Minute):
		t.Fatal("the program did not get ready")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.browser = &http.Client{Transport: s.connection(nil), Jar: jar, Timeout: time.Minute}
	s.host(t, "POST", "/api/v1/setup", map[string]any{"code": code, "organisation": "Hall", "name": "Selina Parvin", "email": "selina@example.org", "password": testkit.Password, "language": "en"}, nil)
	return s
}

// selfSigned makes a certificate for this computer.
func selfSigned(t *testing.T, dir string) (certificate, key string, roots *x509.CertPool) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	about := x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	made, err := x509.CreateCertificate(rand.Reader, &about, &about, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	certificate, key = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	public := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: made})
	if err := errors.Join(os.WriteFile(certificate, public, 0o600), os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret}), 0o600)); err != nil {
		t.Fatal(err)
	}
	roots = x509.NewCertPool()
	roots.AppendCertsFromPEM(public)
	return certificate, key, roots
}

// connection is what one browser has: a single connection for everything. opened gets it.
func (s *runningServer) connection(opened func(*phoneLine)) *http.Transport {
	return &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: s.roots, MinVersion: tls.VersionTLS13}, ForceAttemptHTTP2: true, MaxConnsPerHost: 1,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			c, err := (&net.Dialer{}).DialContext(ctx, network, address)
			if err == nil && opened != nil {
				l := &phoneLine{Conn: c}
				opened(l)
				return l, nil
			}
			return c, err
		},
	}
}

func (s *runningServer) host(t *testing.T, method, path string, in, out any) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, s.url+path, asJSON(in))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", "application/json")
	if err := answered(s.browser, r, out); err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
}

type total struct {
	People int            `json:"people"`
	Votes  map[string]int `json:"votes"`
}

func (s *runningServer) totals(t *testing.T, at string) map[string]total {
	t.Helper()
	var state struct {
		Interactions []struct {
			ID     string `json:"id"`
			Totals total  `json:"totals"`
		} `json:"interactions"`
	}
	s.host(t, "GET", at+"/state", nil, &state)
	out := map[string]total{}
	for _, i := range state.Interactions {
		out[i.ID] = i.Totals
	}
	return out
}

// fromSystem reads a figure in kB that the system has about the program, as MB.
func (s *runningServer) fromSystem(t *testing.T, name string) int {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", s.pid))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(name + `:\s+(\d+) kB`).FindSubmatch(b)
	kb, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	return kb / 1000
}

func (s *runningServer) memory(t *testing.T) int { t.Helper(); return s.fromSystem(t, "VmRSS") }
func (s *runningServer) most(t *testing.T) int   { t.Helper(); return s.fromSystem(t, "VmHWM") }

// processor is how long the program has kept a processor busy.
func (s *runningServer) processor(t *testing.T) time.Duration {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", s.pid))
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+2:]))
	ticks := 0
	for _, x := range f[11:13] { // in the program and in the system, in hundredths of a second
		n, err := strconv.Atoi(x)
		if err != nil {
			t.Fatal(err)
		}
		ticks += n
	}
	return time.Duration(ticks) * 10 * time.Millisecond
}

func asJSON(in any) io.Reader {
	if in == nil {
		return nil
	}
	b, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	return bytes.NewReader(b)
}

func answered(c *http.Client, r *http.Request, out any) error {
	res, err := c.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s", res.Status, b)
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}

// ---- One person with a phone ----

type participant struct {
	s                            *runningServer
	session, name, token, choice string
	client                       *http.Client
	line                         *phoneLine
	page                         string
	seq                          int
	hang                         context.CancelFunc

	mu   sync.Mutex
	rev  int64
	seen map[string]time.Time
}

func (p *participant) ask(ctx context.Context, method, path string, in, out any) error {
	r, err := http.NewRequestWithContext(ctx, method, p.s.url+"/live/v1/s/"+p.session+"/"+path, asJSON(in))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Live "+p.token)
	return answered(p.client, r, out)
}

func (p *participant) join(ctx context.Context) error {
	p.connect()
	var in struct {
		Token string `json:"token"`
	}
	err := p.ask(ctx, "POST", "join", map[string]any{"key": id.Random(), "name": p.name, "passcode": ""}, &in)
	p.token = in.Token
	return err
}

func (p *participant) send(ctx context.Context, event map[string]any) error {
	p.seq++
	event["id"], event["seq"] = id.Random(), p.seq
	var out struct {
		Results []struct {
			Result string `json:"result"`
			Code   string `json:"code"`
		} `json:"results"`
	}
	if err := p.ask(ctx, "POST", "events", map[string]any{"events": []any{event}}, &out); err != nil {
		return err
	}
	if len(out.Results) != 1 || out.Results[0].Result != "taken" {
		return fmt.Errorf("%+v", out)
	}
	return nil
}

func (p *participant) when(mark string) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seen[mark]
}

// lose cuts the connection.
func (p *participant) lose() {
	p.hang()
	_ = p.line.Close()
	p.connect()
}

// vanish leaves the connection without a word to the server.
func (p *participant) vanish() {
	p.line.silent.Store(true)
	p.hang()
	p.connect()
}

func (p *participant) connect() {
	p.client = &http.Client{Transport: p.s.connection(func(c *phoneLine) { p.line = c })}
}

// phoneLine is a connection over a network that can fail: then nothing that is sent arrives, not even a farewell.
type phoneLine struct {
	net.Conn
	silent atomic.Bool
}

func (l *phoneLine) Write(b []byte) (int, error) {
	if l.silent.Load() {
		return len(b), nil
	}
	return l.Conn.Write(b)
}

func (l *phoneLine) Close() error {
	if l.silent.Load() {
		go func() { // until the server gives up
			_, _ = io.Copy(io.Discard, l.Conn)
			_ = l.Conn.Close()
		}()
		return nil
	}
	return l.Conn.Close()
}

// listen opens the stream and notes when each thing arrives. An error means that there was no connection.
func (p *participant) listen(ctx context.Context, t *testing.T) error {
	ctx, p.hang = context.WithCancel(ctx)
	if p.page == "" {
		p.page = id.Random()
	}
	p.mu.Lock()
	after := p.rev
	p.mu.Unlock()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/live/v1/s/%s/updates?after=%d&page=%s", p.s.url, p.session, after, p.page), nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Live "+p.token)
	res, err := p.client.Do(r)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return fmt.Errorf("the stream: %s", res.Status)
	}
	go func() {
		defer res.Body.Close()
		lines := bufio.NewReader(res.Body)
		for {
			text, err := lines.ReadBytes('\n')
			if err != nil {
				if ctx.Err() == nil {
					t.Errorf("a stream ended: %v", err)
				}
				return
			}
			if data, ok := bytes.CutPrefix(text, []byte("data: ")); ok {
				p.note(data, time.Now(), t)
			}
		}
	}()
	return nil
}

func (p *participant) note(data []byte, now time.Time, t *testing.T) {
	var news struct {
		Rev          int64 `json:"rev"`
		Interactions []struct {
			ID    string `json:"id"`
			State string `json:"state"`
			Step  struct {
				Phase string `json:"phase"`
			} `json:"step"`
			Totals total `json:"totals"`
		} `json:"interactions"`
		Me struct {
			Quiz map[string]struct {
				Last *struct {
					Points int `json:"points"`
				} `json:"last"`
			} `json:"quiz"`
		} `json:"me"`
	}
	if err := json.Unmarshal(data, &news); err != nil {
		t.Error(err)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	mark := func(what string) {
		if p.seen[what].IsZero() {
			p.seen[what] = now
		}
	}
	p.rev = news.Rev
	mark("first")
	for _, i := range news.Interactions {
		if i.State == "live" {
			mark("live " + i.ID)
		}
		if i.Step.Phase != "" {
			mark(i.Step.Phase + " " + i.ID)
		}
		if i.Totals.People == hall {
			mark("all " + i.ID)
		}
	}
	for quiz, me := range news.Me.Quiz {
		if me.Last != nil {
			mark("points " + quiz)
		}
	}
}
