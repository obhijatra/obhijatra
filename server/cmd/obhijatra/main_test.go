// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/webui"
)

func quiet(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &log
}

// command runs obhijatra on the data in dir.
func command(ctx context.Context, dir, name string, args ...string) (string, error) {
	var out bytes.Buffer
	err := run(ctx, &out, append([]string{name, "-data", filepath.Join(dir, "data"), "-keys", filepath.Join(dir, "keys.json"), "-database", ""}, args...))
	return out.String(), err
}

// startOnce starts the server on the data in dir and stops it as soon as it says that it is ready. A busy
// machine may take a minute for that.
func startOnce(t *testing.T, log *bytes.Buffer, dir string, args ...string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(whenReady{log, cancel}, nil)))
	_, err := command(ctx, dir, "serve", args...)
	return err
}

type whenReady struct {
	log  *bytes.Buffer
	stop func()
}

func (w whenReady) Write(line []byte) (int, error) {
	if bytes.Contains(line, []byte("msg=ready")) {
		w.stop()
	}
	return w.log.Write(line)
}

func open(t *testing.T, dir string) *site.Site {
	t.Helper()
	s, err := site.Open(t.Context(), site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json")})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestResetLink(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	if out, err := command(t.Context(), dir, "setup-code"); err != nil || len(strings.TrimSpace(out)) != 11 {
		t.Fatal(out, err)
	}
	if !strings.Contains(log.String(), filepath.Join(dir, "data")) {
		t.Errorf("setup-code does not say which server its code is for: %s", log)
	}
	s := open(t, dir)
	rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
		return tx.LoginFailed(rina.ID, time.Now().Add(time.Hour).UnixMilli())
	})
	_ = s.Close()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := command(t.Context(), dir, "setup-code"); err == nil || !strings.Contains(err.Error(), "reset-link") {
		t.Errorf("setup-code on a server in use: %v", err)
	}
	for _, args := range [][]string{{}, {"nobody@example.org"}, {"a@example.org", "b@example.org"}} {
		if out, err := command(t.Context(), dir, "reset-link", args...); err == nil {
			t.Errorf("%v: %s", args, out)
		}
	}
	out, err := command(t.Context(), dir, "reset-link", "-url", "https://survey.example.org/", " Rina.Das@Example.org")
	link, _, _ := strings.Cut(out, "\n")
	token, ok := strings.CutPrefix(link, "https://survey.example.org/welcome#")
	if err != nil || !ok {
		t.Fatal(out, err)
	}

	s = open(t, dir)
	defer s.Close()
	p := people.Service{Site: s}
	none := func(*store.Tx, store.Account) error { return nil }
	if err := p.Accept(t.Context(), token, "seven brown jackfruits", people.Origin{}, none); err != nil {
		t.Fatal(err)
	}
	if err := p.Login(t.Context(), rina.Email, "seven brown jackfruits", "", people.Origin{}, none); err != nil {
		t.Errorf("still locked out: %v", err)
	}
	var kind string
	err = s.DB.Read(t.Context(), func(tx *store.Tx) error {
		return tx.Row(`SELECT actor_kind FROM audit_log WHERE action = 'account.reset_link' AND object_id = ?`, []any{rina.ID}, &kind)
	})
	if err != nil || kind != "system" {
		t.Errorf("audit log: %q %v", kind, err)
	}
}

// The only owner has lost the phone with the authenticator app, and the recovery codes too.
func TestResetLinkWithoutTheSecondStep(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	s := open(t, dir)
	rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
		return tx.SetTOTP(rina.ID, []byte("a lost phone"), 1, []string{"a lost sheet of paper"})
	})
	_ = s.Close()
	if err != nil {
		t.Fatal(err)
	}
	out, err := command(t.Context(), dir, "reset-link", rina.Email)
	if err != nil || !strings.Contains(out, "--without-second-step") {
		t.Fatalf("the way out is not named: %s %v", out, err)
	}
	out, err = command(t.Context(), dir, "reset-link", "--without-second-step", rina.Email)
	link, _, _ := strings.Cut(out, "\n")
	_, token, _ := strings.Cut(link, "#")
	if err != nil || strings.Contains(out, "still be asked") {
		t.Fatal(out, err)
	}

	s = open(t, dir)
	defer s.Close()
	in := false
	enter := func(*store.Tx, store.Account) error { in = true; return nil }
	if err := (people.Service{Site: s}).Accept(t.Context(), token, "seven brown jackfruits", people.Origin{}, enter); err != nil || !in {
		t.Errorf("still kept out: %v", err)
	}
	var kind string
	err = s.DB.Read(t.Context(), func(tx *store.Tx) error {
		return tx.Row(`SELECT actor_kind FROM audit_log WHERE action = 'account.second_step_off' AND object_id = ?`, []any{rina.ID}, &kind)
	})
	if err != nil || kind != "system" {
		t.Errorf("audit log: %q %v", kind, err)
	}
}

// Run in another folder or without the settings of the service, reset-link must not make a new, empty
// server and then say that nobody has this address.
func TestResetLinkMakesNoServer(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	out, err := command(t.Context(), dir, "reset-link", "rina@example.org")
	if err == nil || !strings.Contains(err.Error(), "no Obhijatra data in "+data) {
		t.Errorf("the built-in database: %s %v", out, err)
	}
	out, err = command(t.Context(), dir, "reset-link", "-database", "postgres://ob:secret@127.0.0.1:1/ob", "rina@example.org")
	if err == nil || !strings.Contains(err.Error(), "no key file "+filepath.Join(dir, "keys.json")) {
		t.Errorf("PostgreSQL: %s %v", out, err)
	}
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}

	_ = open(t, dir).Close()
	_, err = command(t.Context(), dir, "reset-link", "rina@example.org")
	if err == nil || !strings.Contains(err.Error(), "nobody has the address rina@example.org in "+data) {
		t.Errorf("an address nobody has: %v", err)
	}
}

func TestAddPerson(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	add := func(args ...string) (string, error) { return command(t.Context(), dir, "add-person", args...) }
	refused := func(why string, args ...string) {
		t.Helper()
		if out, err := add(args...); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%v: %s %v, not %q", args, out, err, why)
		}
	}
	karim := []string{"-url", "https://survey.example.org", "-name", "Karim  Ali", "-role", "administrator", "Karim@Example.org"}
	refused("no Obhijatra data", karim...)
	s := open(t, dir)
	defer s.Close()
	// The first owner names the organisation too, so that stays with the website.
	refused("not set up yet", karim...)
	testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	refused("usage", "karim@example.org")
	refused("usage", "-role", "owner")
	refused("the roles are: owner, administrator, people-manager, auditor, project-creator", "-name", "Karim Ali", "-role", "collector", "karim@example.org")
	refused("not an e-mail address", "-name", "Karim Ali", "-role", "owner", "karim")
	refused("give their name too", "-role", "owner", "karim@example.org")

	p := people.Service{Site: s}
	none := func(*store.Tx, store.Account) error { return nil }
	enter := func(password string) {
		t.Helper()
		if err := p.Login(t.Context(), "karim@example.org", password, "", people.Origin{}, none); err != nil {
			t.Errorf("with %q: %v", password, err)
		}
	}
	follow := func(out, password string) {
		t.Helper()
		_, rest, _ := strings.Cut(out, "https://survey.example.org/welcome#")
		token, _, _ := strings.Cut(rest, "\n")
		if err := p.Accept(t.Context(), token, password, people.Origin{}, none); err != nil {
			t.Fatal(out, err)
		}
		enter(password)
	}
	holds := func(want ...string) {
		t.Helper()
		var got []string
		err := s.DB.Read(t.Context(), func(tx *store.Tx) error {
			a, err := tx.AccountByEmail("karim@example.org")
			if err != nil {
				return err
			}
			if a.Name != "Karim Ali" {
				t.Errorf("name %q", a.Name)
			}
			gs, err := tx.Grants(a.ID, time.Now().UnixMilli())
			for _, g := range gs {
				if g.Project != "" || g.Rows != authz.AllRows || g.ExpiresAt != 0 {
					t.Errorf("%+v", g)
				}
				got = append(got, g.Role)
			}
			return err
		})
		if slices.Sort(got); err != nil || !slices.Equal(got, want) {
			t.Errorf("roles %v, want %v; %v", got, want, err)
		}
	}

	out, err := add(karim...)
	if err != nil || !strings.Contains(out, "Karim Ali has the role administrator") {
		t.Fatal(out, err)
	}
	holds("administrator")
	follow(out, "seven brown jackfruits")
	refused("has this role already", karim...)

	// Somebody who is there becomes an owner. What they have stays until they want something else.
	out, err = add("-url", "https://survey.example.org", "-role", "owner", "karim@example.org")
	if err != nil || !strings.Contains(out, "goes on working") {
		t.Fatal(out, err)
	}
	holds("administrator", "owner")
	enter("seven brown jackfruits")
	follow(out, "eight green coconuts")

	var did []string
	err = s.DB.Read(t.Context(), func(tx *store.Tx) error {
		return tx.Rows(`SELECT action FROM audit_log WHERE actor_kind = 'system' AND object_id = (SELECT id FROM accounts WHERE email = 'karim@example.org') ORDER BY seq`, nil, func(scan func(...any) error) error {
			var action string
			err := scan(&action)
			did = append(did, action)
			return err
		})
	})
	if want := []string{"account.created", "role.given", "account.invite_link", "role.given", "account.reset_link"}; err != nil || !slices.Equal(did, want) {
		t.Errorf("audit log: %v %v", did, err)
	}
}

func TestChangeSigningKey(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	if _, err := command(t.Context(), dir, "change-signing-key"); err == nil || !strings.Contains(err.Error(), "no Obhijatra data") {
		t.Fatal("a key for a server that does not exist", err)
	}
	s := open(t, dir)
	defer s.Close()
	print := func() string {
		t.Helper()
		keys, err := s.ReadSignKeys(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return keys.Current.KID()
	}
	was := print()
	rina, who := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	if _, _, err := (people.Service{Site: s}).EnrolCode(t.Context(), who, rina.ID, "", time.Hour, people.Origin{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		option string
		says   []string
	}{
		{"", []string{"by themselves", "Rina Das", "Make a backup now"}},
		{"-stolen", []string{"connected again with a new code", "Make a backup now"}},
	} {
		out, err := command(t.Context(), dir, "change-signing-key", strings.Fields(c.option)...)
		if err != nil {
			t.Fatal(err)
		}
		// The server that runs beside the command uses the new key.
		now := print()
		for _, text := range append(c.says, now[:12], filepath.Join(dir, "data")) {
			if !strings.Contains(out, text) {
				t.Errorf("%s: %q is missing in %s", c.option, text, out)
			}
		}
		if now == was {
			t.Error("the key is still the same")
		}
		was = now
	}
	if _, err := command(t.Context(), dir, "change-signing-key", "stolen"); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Error("a word without a dash was passed over:", err)
	}
}

func TestAfterRestore(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	if _, err := command(t.Context(), dir, "after-restore"); err == nil || !strings.Contains(err.Error(), "no Obhijatra data") {
		t.Fatal("a server that does not exist", err)
	}
	s := open(t, dir)
	defer s.Close()
	rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	count := func(what string) (n int) {
		t.Helper()
		if err := s.DB.Read(t.Context(), func(tx *store.Tx) error { return tx.Row(`SELECT COUNT(*) FROM `+what, nil, &n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
		return errors.Join(
			tx.CreateDevice(store.Device{ID: "d", Account: rina.ID, SignKID: s.Signer().KID(), RequestKID: "r", RequestJWK: []byte("{}"), RecordKID: "s", RecordJWK: []byte("{}")}),
			tx.CreateSession(store.Session{Hash: "h", Account: rina.ID, ExpiresAt: 1 << 50}))
	})
	if err != nil {
		t.Fatal(err)
	}
	// A copy of the whole folder has the mark of the first server, which may still use the same folder for backups.
	mark := filepath.Join(dir, "data", "backup-mark")
	if err := os.WriteFile(mark, []byte("of the first server"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := command(t.Context(), dir, "after-restore")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); !errors.Is(err, os.ErrNotExist) {
		t.Error("both have the same mark:", err)
	}
	for _, text := range []string{filepath.Join(dir, "data"), "knows (1)", "sign in again", "results of live sessions have ended", "switch off again", "disconnect again", "end again every session", "new device code"} {
		if !strings.Contains(out, text) {
			t.Errorf("%q is missing in %s", text, out)
		}
	}
	if count("sessions") != 0 || count("device_commands WHERE type = 'resend'") != 1 || count("audit_log WHERE action = 'site.restored'") != 1 {
		t.Error("not done")
	}
	during := "1 of the phones and browsers had not heard of the new key"
	if strings.Contains(out, during) {
		t.Error("the key was never changed:", out)
	}
	if _, err := s.ChangeSigningKey(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if out, err := command(t.Context(), dir, "after-restore"); err != nil || !strings.Contains(out, during) {
		t.Error(err, out)
	}
}

func TestLicences(t *testing.T) {
	var out bytes.Buffer
	if err := run(t.Context(), &out, []string{"licences"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Go and its standard library", "github.com/jackc/pgx/v5", "github.com/ncruces/go-sqlite3"} {
		if !strings.Contains(out.String(), name) {
			t.Errorf("%s is missing", name)
		}
	}
	// Those of the website are there when the website is in the program, which it is not in every test.
	if texts, err := webui.Texts("collect/licences.txt"); err != nil || len(texts) == 1 && !strings.Contains(out.String(), texts[0]) {
		t.Error("the texts of the website are missing", err)
	}
}

func TestNumberOfDatabaseConnections(t *testing.T) {
	quiet(t)
	const nobody = "postgres://nobody@127.0.0.1:1/none?connect_timeout=1"
	refused := func(args ...string) bool {
		_, err := command(t.Context(), t.TempDir(), "setup-code", append([]string{"-database", nobody}, args...)...)
		if err == nil {
			t.Fatal("opened a database that is not there")
		}
		return strings.Contains(err.Error(), "must be 3 or more")
	}
	if refused() || refused("-database-connections", "3") || !refused("-database-connections", "2") {
		t.Error("the option does not decide")
	}
	for value, bad := range map[string]bool{"5": false, "1": true, "many": true} {
		t.Setenv("OBHIJATRA_DATABASE_CONNECTIONS", value)
		if refused() != bad {
			t.Errorf("OBHIJATRA_DATABASE_CONNECTIONS=%s: refused %v", value, !bad)
		}
	}
}

func TestRoomKeptFreeOnTheDisk(t *testing.T) {
	quiet(t)
	f, c := siteFlags("serve")
	if c.KeepFree != 2_000_000_000 {
		t.Errorf("without the option: %d bytes", c.KeepFree)
	}
	if err := f.Parse([]string{"-keep-free", "500"}); err != nil || c.KeepFree != 500_000_000 {
		t.Errorf("-keep-free 500: %d bytes, %v", c.KeepFree, err)
	}
	if err := f.Parse([]string{"-keep-free", "0"}); err != nil || c.KeepFree != 0 {
		t.Errorf("-keep-free 0: %d bytes, %v", c.KeepFree, err)
	}
	for value, bad := range map[string]bool{"300": false, "-1": true, "2GB": true, "99999999999999999": true} {
		t.Setenv("OBHIJATRA_KEEP_FREE", value)
		_, err := command(t.Context(), t.TempDir(), "setup-code")
		if refused := err != nil && strings.Contains(err.Error(), "-keep-free"); refused != bad {
			t.Errorf("OBHIJATRA_KEEP_FREE=%s: %v", value, err)
		}
	}
}

func TestNoPasswordsInTheClear(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	for _, listen := range []string{"0.0.0.0:0", ":0", "[::]:0"} {
		err := startOnce(t, log, dir, "-listen", listen)
		if err == nil || !strings.Contains(err.Error(), "-insecure-http") {
			t.Errorf("%s: %v", listen, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "data")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a refused start should leave nothing behind")
	}
	for name, args := range map[string][]string{
		"only this computer": {"-listen", "127.0.0.1:0"},
		"behind a proxy":     {"-listen", "0.0.0.0:0", "-behind-proxy"},
		"asked for":          {"-listen", "0.0.0.0:0", "-insecure-http"},
	} {
		log.Reset()
		err := startOnce(t, log, filepath.Join(dir, name), args...)
		if err != nil || !strings.Contains(log.String(), "ready") {
			t.Errorf("%s: %v\n%s", name, err, log)
		}
		if warned := strings.Contains(log.String(), "not encrypted"); warned != (name == "asked for") {
			t.Errorf("%s: warned: %v", name, warned)
		}
	}
}

func TestAddressOfTheServer(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	for _, x := range []struct {
		url  string
		args []string
		ok   bool
	}{
		{"https://survey.example.org", nil, true}, {"https://survey.example.org:8443/", nil, true}, {"http://localhost:8080", nil, true},
		{"https://example.org/survey", nil, false}, {"https://example.org?x", nil, false}, {"https://rina@example.org", nil, false},
		{"survey.example.org", nil, false}, {"ftp://example.org", nil, false}, {"http://192.0.2.1:8080", nil, false},
		{"http://192.0.2.1:8080", []string{"-insecure-http"}, true}, {"http://192.0.2.1/x", []string{"-insecure-http"}, false},
	} {
		err := startOnce(t, log, dir, append([]string{"-listen", "127.0.0.1:0", "-url", x.url}, x.args...)...)
		if (err == nil) != x.ok || err != nil && !strings.Contains(err.Error(), "-url") {
			t.Errorf("%s %v: %v", x.url, x.args, err)
		}
	}
	if out, err := command(t.Context(), dir, "reset-link", "-url", "https://example.org/survey", "rina.das@example.org"); err == nil || !strings.Contains(err.Error(), "-url") {
		t.Errorf("%s %v", out, err)
	}
}

func TestProxyAddress(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	start := func(args ...string) error {
		log.Reset()
		return startOnce(t, log, dir, args...)
	}
	const everyone, here = "0.0.0.0:0", "127.0.0.1:0"
	for _, x := range []struct {
		args []string
		warn bool
	}{
		{[]string{"-listen", everyone, "-behind-proxy"}, true},
		{[]string{"-listen", here, "-behind-proxy"}, false},
		{[]string{"-listen", everyone, "-behind-proxy", "-proxy-address", "192.0.2.7, 10.0.0.0/8", "-proxy-address", "2001:db8::7"}, false},
	} {
		if err := start(x.args...); err != nil {
			t.Errorf("%v: %v", x.args, err)
		}
		if warned := strings.Contains(log.String(), "--proxy-address"); warned != x.warn {
			t.Errorf("%v: warned: %v", x.args, warned)
		}
	}
	for _, bad := range [][]string{{"-proxy-address", "192.0.2.7"}, {"-behind-proxy", "-proxy-address", "proxy.example.org"}} {
		if err := start(append([]string{"-listen", here}, bad...)...); err == nil {
			t.Errorf("%v: started", bad)
		}
	}
	t.Setenv("OBHIJATRA_PROXY_ADDRESS", "192.0.2.7")
	if err := start("-listen", everyone, "-behind-proxy"); err != nil || strings.Contains(log.String(), "--proxy-address") {
		t.Errorf("from the environment: %v\n%s", err, log)
	}
}

// addressed makes connections look as if they came from somewhere else.
type addressed struct {
	net.Listener
	next chan string
}

func (a addressed) Accept() (net.Conn, error) {
	c, err := a.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return from{c, &net.TCPAddr{IP: net.ParseIP(<-a.next), Port: 1}}, nil
}

type from struct {
	net.Conn
	addr net.Addr
}

func (f from) RemoteAddr() net.Addr { return f.addr }

func TestOneComputerCannotTakeAllConnections(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	next := make(chan string, 1)
	srv := &http.Server{ReadHeaderTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })}
	go func() { _ = srv.Serve(limited(addressed{l, next}, 9, 2, netip.MustParsePrefix("10.0.0.7/32"))) }()
	defer srv.Close()

	// dial opens a connection and reports whether the server answers on it.
	dial := func(ip string) (net.Conn, bool) {
		t.Helper()
		next <- ip
		c, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 8)
		n, _ := c.Read(b)
		return c, n > 0
	}
	var open []net.Conn
	for i, x := range []struct {
		ip string
		ok bool
	}{
		{"203.0.113.9", true}, {"203.0.113.9", true}, {"203.0.113.9", false},
		{"2001:db8::1", true}, {"2001:db8::2", true}, {"2001:db8::3", false}, // one network
		{"10.0.0.7", true}, {"10.0.0.7", true}, {"10.0.0.7", true}, // a proxy, which brings many people
		{"198.51.100.1", true}, {"198.51.100.2", true}, {"198.51.100.3", false}, // full
	} {
		c, ok := dial(x.ip)
		if ok != x.ok {
			t.Errorf("connection %d from %s: answered: %v", i, x.ip, ok)
		}
		if ok {
			open = append(open, c)
		} else {
			_ = c.Close()
		}
	}
	// Whoever leaves makes room.
	_ = open[0].Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, ok := dial("203.0.113.9")
		_ = c.Close()
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a closed connection still counts")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, c := range open {
		_ = c.Close()
	}
}

// One connection must not be able to ask for hundreds of answers at once. The visitor here sends frames by itself:
// Go's own client sends up to 100 requests before it has read the server's limit, and on a busy computer the server
// then ends the connection.
func TestAnHTTP2ConnectionCarriesFewRequests(t *testing.T) {
	const allowed = 16
	var now atomic.Int64
	done := make(chan struct{})
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = webServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Proto != "HTTP/2.0" {
			t.Error(r.Proto)
		}
		now.Add(1)
		<-done
	}), slog.New(slog.DiscardHandler))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	defer close(done)
	c, frame := rawHTTP2(t, srv, "")
	for i := range uint32(200) {
		frame(headers, 0x5, 2*i+1, getPage)
	}
	seenAll(t, c, frame)
	for deadline := time.Now().Add(10 * time.Second); now.Load() < allowed && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if n := now.Load(); n != allowed {
		t.Errorf("%d requests at once", n)
	}
}

const body, headers, wants, ping, windowUpdate, ack = 0, 1, 4, 6, 8, 1 // kinds of HTTP/2 frames, and a flag

// getPage asks for https://x/. longCookie is "cookie", the length 3900 in seven bits and two more bytes, and
// the text. It fills the table that both sides keep; from then on "\xbe" means the same.
const getPage = "\x82\x87\x84\x01\x01x"

var longCookie = "\x60\x7f\xbd\x1d" + strings.Repeat("a", 3900)

// rawHTTP2 opens a connection on which a test sends HTTP/2 frames that no ordinary client would send.
func rawHTTP2(t *testing.T, srv *httptest.Server, wishes string) (*tls.Conn, func(kind, flags byte, stream uint32, body string)) {
	t.Helper()
	conf := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	conf.NextProtos = []string{"h2"}
	c, err := tls.Dial("tcp", srv.Listener.Addr().String(), conf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	frame := func(kind, flags byte, stream uint32, body string) {
		head := binary.BigEndian.AppendUint32(nil, uint32(len(body))<<8|uint32(kind))
		_, _ = io.WriteString(c, string(binary.BigEndian.AppendUint32(append(head, flags), stream))+body)
	}
	_, _ = io.WriteString(c, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	frame(wants, 0, 0, wishes)
	return c, frame
}

// seenAll returns once the server has read everything that was sent before.
func seenAll(t *testing.T, c *tls.Conn, frame func(kind, flags byte, stream uint32, body string)) {
	t.Helper()
	frame(ping, 0, 0, "all sent")
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	for head := make([]byte, 9); head[3] != ping || head[4] != ack; {
		if _, err := io.ReadFull(c, head); err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint32(head)>>8)); err != nil {
			t.Fatal(err)
		}
	}
}

// In HTTP/2 a header that was sent once costs one byte when it comes again. A visitor who repeats a long
// one in every request, and takes no answers, must not fill the memory with a few bytes.
func TestRepeatedHeadersTakeLittleMemory(t *testing.T) {
	var held atomic.Int64
	done := make(chan struct{})
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = webServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		size := 0
		for name, values := range r.Header {
			for _, v := range values {
				size += len(name) + len(v) + 32
			}
		}
		held.Add(int64(size))
		<-done
		held.Add(-int64(size))
	}), slog.New(slog.DiscardHandler))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	defer close(done)

	// ask sends 60 requests on one connection. The first brings a header that fills the table which both
	// sides keep; each request refers to it this many times. It returns once the server has seen them all.
	ask := func(times int) {
		t.Helper()
		c, frame := rawHTTP2(t, srv, "")
		first := longCookie
		for i := range uint32(60) {
			frame(headers, 0x5, 2*i+1, getPage+first+strings.Repeat("\xbe", times))
			first = ""
		}
		seenAll(t, c, frame)
		time.Sleep(100 * time.Millisecond)
	}
	most := int64(0)
	for times := range 17 {
		before := held.Load()
		ask(times)
		most = max(most, held.Load()-before)
	}
	if most < 100<<10 || most > 300<<10 {
		t.Errorf("one connection holds %d kB of headers", most>>10)
	}
}

// counted counts what arrives on all connections.
type counted struct {
	net.Listener
	n *atomic.Int64
}

func (l counted) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	return countedReads{c, l.n}, err
}

type countedReads struct {
	net.Conn
	n *atomic.Int64
}

func (c countedReads) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n.Add(int64(n))
	return n, err
}

type endless struct{}

func (endless) Read(p []byte) (int, error) { return len(p), nil }

// The website never reads what comes with a request for a page. Over HTTP/2 that is kept until the answer
// has gone, so a visitor who takes no answers must not be able to send much of it.
func TestUnreadBodiesTakeLittleMemory(t *testing.T) {
	var arrived atomic.Int64
	done := make(chan struct{})
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = webServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }), slog.New(slog.DiscardHandler))
	srv.Listener = counted{srv.Listener, &arrived}
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	defer close(done)
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	defer wg.Wait()
	defer stop()
	for range 16 {
		wg.Go(func() {
			r, err := http.NewRequestWithContext(ctx, "GET", srv.URL, endless{})
			if err != nil {
				t.Error(err)
				return
			}
			if res, err := srv.Client().Do(r); err == nil {
				_ = res.Body.Close()
			}
		})
	}
	// Much less than this would slow down uploads.
	const least = 200 << 10
	n := int64(0)
	for deadline := time.Now().Add(10 * time.Second); (n < least || n != arrived.Load()) && time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		n = arrived.Load()
	}
	if n < least || n > 300<<10 {
		t.Errorf("one connection may leave %d kB unread", n>>10)
	}
}

// server/README.md says that one connection can take about 4 MB of memory, so that people can choose a number
// of connections that fits their computer. That is twice what this test allows to be in use, because Go
// clears up only when there is as much waste. The visitor here fills everything that is known to wait for
// someone who reads nothing: answers, headers, bodies, and pings, which ask only for a sign of life.
func TestOneConnectionTakesTheMemoryThatIsPromised(t *testing.T) {
	const connections = 8
	quiet(t)
	s := open(t, t.TempDir())
	defer s.Close()
	file := make([]byte, 1<<20)
	h := httpapi.New(s).Handler(map[string]http.Handler{"/{$}": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "file", time.Time{}, bytes.NewReader(file))
	})})
	var arrived atomic.Int64
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = webServer(h, slog.New(slog.DiscardHandler))
	srv.Listener = counted{limited(srv.Listener, connections, connections), &arrived}
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	defer srv.CloseClientConnections()
	// settled returns when the server has read all it is going to.
	settled := func() {
		for n := int64(-1); n != arrived.Load(); time.Sleep(500 * time.Millisecond) {
			n = arrived.Load()
		}
	}
	inUse := func() int64 {
		runtime.GC()
		runtime.GC() // what is kept for reuse goes the second time
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc + m.StackInuse)
	}
	before := inUse()
	type connection struct {
		*tls.Conn
		frame func(kind, flags byte, stream uint32, body string)
	}
	var all []connection
	for range connections {
		c, frame := rawHTTP2(t, srv, "\x00\x04\x00\x10\x00\x00") // send 1 MB of each answer without waiting for me,
		frame(windowUpdate, 0, 0, "\x00\xff\x00\x00")            // and 16 MB of all together
		cookie := longCookie
		for i := range uint32(16) {
			frame(headers, 0x4, 2*i+1, getPage+cookie+"\xbe\xbe\xbe")
			frame(body, 0, 2*i+1, strings.Repeat(" ", 15<<10))
			cookie = "\xbe"
		}
		all = append(all, connection{c, frame})
	}
	settled()
	// The line is full now, so the answers to these have to wait.
	pings := func(c connection, n int) {
		for range n {
			c.frame(ping, 0, 0, "waiting ")
		}
	}
	for _, c := range all {
		pings(c, 9800)
	}
	settled()
	if each := (inUse() - before) / connections; each < 1200<<10 || each > 2000<<10 {
		t.Errorf("one connection keeps %d kB in use", each>>10)
	}
	// Go closes a connection when more than 10,000 wait. Otherwise it could take more than the README says.
	pings(all[0], 2000)
	settled()
	_ = all[0].SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.Copy(io.Discard, all[0]); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("more than 10,000 answers to pings may wait now")
	}
}

// The system tells the server that there is room again only when a share of the buffer is free. On a slow
// line that must not take so long that a visitor who does read looks like one who does not.
func TestASlowReaderIsNoticed(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := limited(inner, 1, 1)
	defer l.Close()
	reader, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	_ = reader.(*net.TCPConn).SetReadBuffer(16 << 10)
	server, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var sent atomic.Int64
	go func() {
		for {
			n, err := server.Write(make([]byte, 8<<10))
			if sent.Add(int64(n)); err != nil {
				return
			}
		}
	}()
	// waits returns how much has gone out when nothing more does.
	waits := func() (n int64) {
		for n = -1; n != sent.Load(); time.Sleep(300 * time.Millisecond) {
			n = sent.Load()
		}
		return n
	}
	before := waits()
	if _, err := io.CopyN(io.Discard, reader, 256<<10); err != nil {
		t.Fatal(err)
	}
	if waits() == before {
		t.Error("the visitor has read 256 kB, and the server has not noticed")
	}
}
