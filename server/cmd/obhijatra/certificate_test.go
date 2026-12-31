// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// freePort is one that nobody uses at the moment.
func freePort(t *testing.T) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// serveUntilReady starts the server on the data in dir. It ends when the result is called.
func serveUntilReady(t *testing.T, dir string, args ...string) (state running.State, stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() {
		_, err := command(ctx, dir, "serve", args...)
		ended <- err
	}()
	stop = func() error { cancel(); return <-ended }
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		state, _, _ = running.Read(filepath.Join(dir, "data"))
		if state.State == running.Ready {
			return state, stop
		}
		if state.State == running.Failed {
			break
		}
	}
	t.Fatalf("the server is not ready: %+v, %v", state, stop())
	return state, stop
}

func get(t *testing.T, c *http.Client, url string) (*http.Response, string, error) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := c.Do(r)
	if err != nil {
		return nil, "", err
	}
	defer w.Body.Close()
	b, err := io.ReadAll(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	return w, string(b), nil
}

// A phone in an office without internet: it does not trust the server, finds the certificate at the address
// without encryption, installs it, and is safe from then on, also after the server was started again.
func TestAnOfficeWithoutInternet(t *testing.T) {
	quiet(t)
	dir, main, page := t.TempDir(), freePort(t), freePort(t)
	options := []string{"--office", "127.0.0.1, survey.lan", "--listen", main, "--office-page", page}
	state, stop := serveUntilReady(t, dir, options...)
	if state.Address != "https://"+main || state.Office == nil || state.Office.Page != "http://"+page || len(state.Office.Fingerprint) != 95 {
		t.Errorf("%+v %+v", state, state.Office)
	}
	stranger := &http.Client{Transport: &http.Transport{}}
	if _, _, err := get(t, stranger, "https://"+main+"/healthz"); err == nil {
		t.Error("nobody can know this certificate yet")
	}
	_, text, err := get(t, stranger, "http://"+page+"/office.json")
	var about struct{ Address, Name string }
	if err != nil || json.Unmarshal([]byte(text), &about) != nil || about.Address != "https://"+main || about.Name != "Obhijatra 127.0.0.1" {
		t.Errorf("%v %s", err, text)
	}
	w, der, err := get(t, stranger, "http://"+page+"/obhijatra.crt")
	if err != nil || w.Header.Get("Content-Type") != "application/x-x509-ca-cert" {
		t.Fatal(w, err)
	}
	ca, err := x509.ParseCertificate([]byte(der))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	phone := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	w, text, err = get(t, phone, "https://"+main+"/healthz")
	if err != nil || text != "ok\n" || w.Header.Get("Strict-Transport-Security") != "" || w.Header.Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Error(err, text, w)
	}
	// The app finds the same certificate in what the server signs, so nobody has to install it there.
	if said := descriptor(t, phone, "https://"+main); len(said.TLS) != 1 || said.TLS[0] != base64.RawURLEncoding.EncodeToString([]byte(der)) || said.URL != "https://"+main {
		t.Errorf("%+v", said)
	}
	// Nothing that needs protection can be asked for without encryption.
	for _, path := range []string{"/api/v1/status", "/osp/v1/hello", "/healthz"} {
		if w, text, err := get(t, stranger, "http://"+page+path); err != nil || strings.Contains(text, "version") || text == "ok\n" || w.Header.Get("Set-Cookie") != "" {
			t.Errorf("%s: %v %q", path, err, text)
		}
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	_, stop = serveUntilReady(t, dir, options...)
	if _, text, err = get(t, phone, "https://"+main+"/healthz"); err != nil || text != "ok\n" {
		t.Error("the phone has to install a certificate again:", err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// described is part of what a server says about itself to devices.
type described struct {
	URL string   `json:"url"`
	TLS []string `json:"tls"`
}

func descriptor(t *testing.T, client *http.Client, address string) (d described) {
	t.Helper()
	_, text, err := get(t, client, address+"/osp/v1/site")
	var signed struct{ Site string }
	if err != nil || json.Unmarshal([]byte(text), &signed) != nil {
		t.Fatal(err, text)
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(signed.Site+"..", ".")[1])
	if err := errors.Join(err, json.Unmarshal(payload, &d)); err != nil {
		t.Fatal(err, text)
	}
	return d
}

// Without the page nothing is open that is not encrypted, also when it was turned off once and for all.
func TestAnOfficeWithoutThePage(t *testing.T) {
	quiet(t)
	dir, main := t.TempDir(), freePort(t)
	t.Setenv("OBHIJATRA_OFFICE_PAGE", "off")
	state, stop := serveUntilReady(t, dir, "--office", "127.0.0.1", "--listen", main)
	if state.Office == nil || state.Office.Page != "" {
		t.Errorf("%+v", state.Office)
	}
	if _, o := serveFlagsOnly(t); o.second() != "" {
		t.Error(o.second())
	}
	if out, err := command(t.Context(), dir, "status"); err != nil || strings.Contains(out, "Explained at") || !strings.Contains(out, state.Office.Thumbprint) {
		t.Errorf("%v\n%s", err, out)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if _, o := serveFlagsOnly(t, "--office-page="); o.second() != ":80" {
		t.Error("without a value it is as if nobody had said anything:", o.second())
	}
}

// at is a port, as far as anybody asks it where it is.
type at int

func (a at) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (a at) Close() error              { return nil }
func (a at) Addr() net.Addr            { return &net.TCPAddr{Port: int(a)} }

func TestWhereBrowsersLookFirst(t *testing.T) {
	for second, want := range map[net.Listener]bool{nil: false, at(80): true, at(8080): false} {
		if d := (&doors{main: at(443), second: second}); d.usual() != want {
			t.Errorf("%v: %v", second, !want)
		}
	}
}

// Many computers have a web server already, and nobody knows what "bind: address already in use" means.
func TestAPortThatAnotherProgramHas(t *testing.T) {
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	_, port, err := net.SplitHostPort(other.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	for option, args := range map[string][]string{
		"--listen":      {"--listen", other.Addr().String()},
		"--office-page": {"--office", "127.0.0.1", "--listen", freePort(t), "--office-page", other.Addr().String()},
	} {
		dir := t.TempDir()
		log := filepath.Join(dir, "log.txt")
		if err := os.Mkdir(filepath.Join(dir, "data"), 0o700); err != nil { // the first start with a mistake leaves nothing behind
			t.Fatal(err)
		}
		_, err := command(t.Context(), dir, "serve", append(args, "--log", log)...)
		if err == nil || !strings.Contains(err.Error(), "has the port "+port+" already") || !strings.Contains(err.Error(), "with "+option+".") {
			t.Error(option, err)
		}
		if said, err := os.ReadFile(log); err != nil || !strings.Contains(string(said), "the server has ended") {
			t.Errorf("the log does not say why: %s %v", said, err)
		}
	}
	d, err := (&serving{listen: other.Addr().String(), domain: "survey.example.org"}).open(t.Context())
	d.Close()
	if err == nil || !strings.Contains(err.Error(), "has the port") || strings.Contains(err.Error(), "--") {
		t.Error("a domain needs these ports, and no other will do:", err)
	}
}

func serveFlagsOnly(t *testing.T, args ...string) (*site.Config, *serving) {
	t.Helper()
	f, c, o := serveFlags("serve")
	if err := f.Parse(append(args, "--office", "192.168.1.10")); err != nil {
		t.Fatal(err)
	}
	if err := o.check(c); err != nil {
		t.Fatal(err)
	}
	return c, o
}

// The router gave the computer another address, or somebody typed the wrong one.
func TestTheOfficeIsElsewhere(t *testing.T) {
	log := quiet(t)
	dir, main := t.TempDir(), freePort(t)
	_, stop := serveUntilReady(t, dir, "--office", "10.99.99.99", "--listen", main, "--office-page", freePort(t))
	if out, err := command(t.Context(), dir, "status"); err == nil || !strings.Contains(err.Error(), "does not have the address 10.99.99.99") || !strings.Contains(out, "Certificate:") {
		t.Errorf("%v\n%s", err, out)
	}
	if !strings.Contains(log.String(), "does not have the address that people are given") {
		t.Error(log)
	}
	t.Setenv("OBHIJATRA_CONTAINER", "1")
	if out, err := command(t.Context(), dir, "status"); err != nil {
		t.Errorf("a container has other addresses than its computer: %v\n%s", err, out)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// If the server quietly made a new authority, every phone would refuse it.
func TestTheOfficesCertificateIsDamaged(t *testing.T) {
	quiet(t)
	dir, options := t.TempDir(), []string{"--office", "127.0.0.1", "--listen", freePort(t), "--office-page", "off"}
	_, stop := serveUntilReady(t, dir, options...)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "data", site.CertsFolder, "office")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2]++
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := command(t.Context(), dir, "serve", options...); err == nil || !strings.Contains(err.Error(), "is damaged") {
		t.Error(err)
	}
	if left, err := os.ReadFile(file); err != nil || !bytes.Equal(left, b) {
		t.Error("the damaged file is gone", err)
	}
}

// The operator hears why there is no certificate for the domain, but not from each visitor.
func TestWhyThereIsNoCertificate(t *testing.T) {
	log := quiet(t)
	var told []string
	why := errors.New("no such host")
	w := &watched{clock: time.Now, renews: true, domain: "survey.example.org", log: slog.Default(), tell: func(s string) { told = append(told, s) }}
	get := w.watch(func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &tls.Certificate{}, why })
	ask := func(name string) { _, _ = get(&tls.ClientHelloInfo{ServerName: name}) }
	ask("somebody.example.net")
	if ask("192.168.1.10"); log.Len() != 0 || told != nil {
		t.Errorf("a stranger's mistake is no trouble: %s %q", log, told)
	}
	ask("survey.example.org")
	ask("Survey.Example.org.")
	if n := strings.Count(log.String(), "no such host"); n != 1 || !slices.Equal(told, []string{"no such host"}) {
		t.Errorf("%s %q", log, told)
	}
	why = nil
	ask("survey.example.org")
	ask("survey.example.org")
	if !slices.Equal(told, []string{"no such host", ""}) || strings.Count(log.String(), "has its certificate now") != 1 {
		t.Errorf("%s %q", log, told)
	}
}

// makeCertificate writes a certificate for 127.0.0.1 and its key.
func makeCertificate(t *testing.T, cert, key string, from, until time.Time) *x509.Certificate {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	about := &x509.Certificate{SerialNumber: big.NewInt(until.Unix()), Subject: pkix.Name{CommonName: "test"}, NotBefore: from, NotAfter: until, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, about, about, k.Public(), k)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string]*pem.Block{cert: {Type: "CERTIFICATE", Bytes: der}, key: {Type: "PRIVATE KEY", Bytes: secret}} {
		if err := os.WriteFile(name, pem.EncodeToMemory(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestANewCertificateIsUsedWithoutARestart(t *testing.T) {
	log := quiet(t)
	old := lookAgain
	lookAgain = -1
	t.Cleanup(func() { lookAgain = old })
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	now := time.Now()
	day := 24 * time.Hour
	files := &ownFiles{cert: cert, key: key, log: slog.Default()}
	if err := files.load(); err == nil {
		t.Error("there is no certificate")
	}
	first := makeCertificate(t, cert, key, now.Add(-80*day), now.Add(10*day))
	if err := files.load(); err != nil {
		t.Fatal(err)
	}
	w := &watched{clock: time.Now}
	if a := w.about(); a.Until != 0 || a.Late {
		t.Errorf("nobody has got it yet: %+v", a)
	}
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := webServer(http.NotFoundHandler(), slog.Default())
	srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: w.watch(files.certificate)}
	go func() { _ = srv.ServeTLS(l, "", "") }()
	defer srv.Close()
	given := func() *x509.Certificate {
		t.Helper()
		c, err := (&tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}}).DialContext(t.Context(), "tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		return c.(*tls.Conn).ConnectionState().PeerCertificates[0]
	}
	if !given().Equal(first) {
		t.Error("another certificate")
	}
	if a := w.about(); a.Until != first.NotAfter.UnixMilli() || !a.Late || a.Renews {
		t.Errorf("ten days of ninety are left: %+v", a)
	}
	if err := os.WriteFile(cert, []byte("half of a certif"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !given().Equal(first) || strings.Count(log.String(), "the old one stays") != 1 {
		t.Errorf("a broken file: %s", log)
	}
	if given(); strings.Count(log.String(), "the old one stays") != 1 {
		t.Errorf("the log says it again and again: %s", log)
	}
	second := makeCertificate(t, cert, key, now, now.Add(90*day))
	if !given().Equal(second) {
		t.Errorf("the new certificate is not used: %s", log)
	}
	if a := w.about(); a.Until != second.NotAfter.UnixMilli() || a.Late {
		t.Errorf("%+v", a)
	}
}
