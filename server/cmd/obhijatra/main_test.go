// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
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

func open(t *testing.T, dir string) *site.Site {
	t.Helper()
	s, err := site.Open(t.Context(), site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json")})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestResetLink(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	if out, err := command(t.Context(), dir, "setup-code"); err != nil || len(strings.TrimSpace(out)) != 11 {
		t.Fatal(out, err)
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

func TestNoPasswordsInTheClear(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	for _, listen := range []string{"0.0.0.0:0", ":0", "[::]:0"} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		_, err := command(ctx, dir, "serve", "-listen", listen)
		cancel()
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
		ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		_, err := command(ctx, filepath.Join(dir, name), "serve", args...)
		cancel()
		if err != nil || !strings.Contains(log.String(), "ready") {
			t.Errorf("%s: %v\n%s", name, err, log)
		}
		if warned := strings.Contains(log.String(), "not encrypted"); warned != (name == "asked for") {
			t.Errorf("%s: warned: %v", name, warned)
		}
	}
}

func TestCertificateKeysAreEncrypted(t *testing.T) {
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := certificates{autocert.DirCache(dir), keys}
	secret := []byte("-----BEGIN EC PRIVATE KEY-----")
	if err := c.Put(t.Context(), "survey.example.org", secret); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "survey.example.org"))
	if err != nil || bytes.Contains(stored, []byte("PRIVATE")) {
		t.Fatalf("%q %v", stored, err)
	}
	if got, err := c.Get(t.Context(), "survey.example.org"); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("%q %v", got, err)
	}
	// Nothing that cannot be opened is used: not an old file in plain text, nor one that was moved.
	if err := os.WriteFile(filepath.Join(dir, "old.example.org"), secret, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "moved.example.org"), stored, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old.example.org", "moved.example.org", "never.example.org"} {
		if _, err := c.Get(t.Context(), name); !errors.Is(err, autocert.ErrCacheMiss) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := c.Delete(t.Context(), "survey.example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(t.Context(), "survey.example.org"); !errors.Is(err, autocert.ErrCacheMiss) {
		t.Error(err)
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
	go func() { _ = srv.Serve(limited(addressed{l, next}, 6, 2)) }()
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
