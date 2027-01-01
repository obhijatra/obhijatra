// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package mailtest is a made-up mail server for tests. It takes messages and keeps them, or behaves as badly as
// a test wants.
package mailtest

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"mime"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"mime/quotedprintable"
)

// Server is the mail server. Set its fields before the first message.
type Server struct {
	Host string
	Port int
	// Roots vouch for its certificate.
	Roots *x509.CertPool

	// TLS encrypts from the first byte. Otherwise the server offers STARTTLS, unless Bare.
	TLS, Bare bool
	// User and Password are needed to send, if they are set. Ways are the ways to sign in that it offers.
	User, Password, Ways string
	// Says holds answers instead of the usual ones, by the command that they answer: "HELLO" for the greeting,
	// "MAIL", "RCPT", "DATA", "END" for after the message. Of more than one answer each is given once, and the
	// last one from then on. An empty one is the usual answer.
	Says map[string][]string
	// Hangs names the command after which it says nothing more, and Leaves the one after which it cuts the line.
	Hangs, Leaves string
	// Newest is the newest version of TLS that it knows; 0 means all.
	Newest uint16
	// Names are those of its certificate; nil means the ones of this computer. Old says that its time is over.
	Names []string
	Old   bool

	t        testing.TB
	listener net.Listener
	config   *tls.Config
	mu       sync.Mutex
	got      []Message
	arrived  chan struct{} // gets one for each message
	heard    []string
	calls    int
	lines    map[net.Conn]bool
	over     bool
	going    sync.WaitGroup
}

// Message is one that the server has taken.
type Message struct {
	From, To string
	// Raw is what came, and Header and Text what a person gets to read.
	Raw       string
	Header    mail.Header
	Subject   string
	Text      string
	Encrypted bool
}

// New starts a server on this computer with a certificate for it. change may be nil.
func New(t testing.TB, change func(*Server)) *Server {
	t.Helper()
	s := &Server{Host: "127.0.0.1", t: t, Ways: "PLAIN LOGIN", Says: map[string][]string{}, arrived: make(chan struct{}, 1000), lines: map[net.Conn]bool{}}
	if change != nil {
		change(s)
	}
	if s.Names == nil {
		s.Names = []string{"127.0.0.1", "localhost"}
	}
	until := time.Now().Add(time.Hour)
	if s.Old {
		until = time.Now().Add(-time.Minute)
	}
	cert, roots := Certificate(t, until, s.Names...)
	s.Roots = roots
	s.config = &tls.Config{Certificates: []tls.Certificate{cert}, MaxVersion: s.Newest, MinVersion: tls.VersionTLS10} //nolint:gosec // a made-up server
	l, err := net.Listen("tcp", "127.0.0.1:0")                                                                        //nolint:noctx // a test
	if err != nil {
		t.Fatal(err)
	}
	s.listener, s.Port = l, l.Addr().(*net.TCPAddr).Port
	s.going.Go(s.accept)
	t.Cleanup(s.Close)
	return s
}

// Certificate makes one for these names and addresses, and the pool that trusts it.
func Certificate(t testing.TB, until time.Time, names ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "A made-up mail server"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: until,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			c.IPAddresses = append(c.IPAddresses, ip)
		} else {
			c.DNSNames = append(c.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	made, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(made)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}

// Close ends the server and every call.
func (s *Server) Close() {
	_ = s.listener.Close()
	s.mu.Lock()
	s.over = true
	for c := range s.lines {
		_ = c.Close()
	}
	s.mu.Unlock()
	s.going.Wait()
}

// Messages returns what has arrived so far.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.got...)
}

// Next waits for one message more and returns the newest.
func (s *Server) Next() Message {
	s.t.Helper()
	select {
	case <-s.arrived:
	case <-time.After(10 * time.Second):
		s.t.Fatal("no message arrived")
	}
	all := s.Messages()
	return all[len(all)-1]
}

// Say changes what the server answers to a command from now on, as in Says.
func (s *Server) Say(command string, answers ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Says[command] = answers
}

// Hang lets the server say nothing more after a command, or go on as usual if it is "".
func (s *Server) Hang(command string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Hangs = command
}

// Leave lets the server cut the line after a command, or go on as usual if it is "".
func (s *Server) Leave(command string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Leaves = command
}

// Calls is how many times somebody has connected, and Heard every line that they said, except of messages.
func (s *Server) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// Heard returns every line that arrived, outside of messages.
func (s *Server) Heard() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.heard, "\n")
}

func (s *Server) accept() {
	for {
		c, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.over {
			_ = c.Close()
			s.mu.Unlock()
			return
		}
		s.calls++
		s.lines[c] = true
		s.mu.Unlock()
		s.going.Go(func() {
			s.talk(c)
			_ = c.Close()
			s.mu.Lock()
			delete(s.lines, c)
			s.mu.Unlock()
		})
	}
}

// line is one call.
type line struct {
	s         *Server
	raw       net.Conn
	r         *bufio.Reader
	w         io.Writer
	encrypted bool
}

// say answers a command, in the way that the test wants. It returns false when the call is over.
func (l *line) say(command, usual string) bool {
	l.s.mu.Lock()
	hangs, leaves, all := l.s.Hangs == command, l.s.Leaves == command, l.s.Says[command]
	if len(all) > 0 {
		if all[0] != "" {
			usual = all[0]
		}
		if len(all) > 1 {
			l.s.Says[command] = all[1:]
		}
	}
	l.s.mu.Unlock()
	switch {
	case leaves:
		return false
	case hangs:
		_, _ = io.Copy(io.Discard, l.r) // until the other side gives up
		return false
	}
	_, err := io.WriteString(l.w, strings.ReplaceAll(usual, "\n", "\r\n")+"\r\n")
	return err == nil
}

func (l *line) encrypt() bool {
	c := tls.Server(l.raw, l.s.config)
	if c.Handshake() != nil {
		return false
	}
	l.r, l.w, l.encrypted = bufio.NewReader(c), c, true
	return true
}

func (l *line) read() (string, bool) {
	text, err := l.r.ReadString('\n')
	text = strings.TrimRight(text, "\r\n")
	l.s.mu.Lock()
	l.s.heard = append(l.s.heard, text)
	l.s.mu.Unlock()
	return text, err == nil
}

func (s *Server) talk(c net.Conn) {
	l := &line{s: s, raw: c, r: bufio.NewReader(c), w: c}
	if s.TLS && !l.encrypt() || !l.say("HELLO", "220 mail.example.org ready") {
		return
	}
	var m Message
	known := s.User == ""
	for {
		text, ok := l.read()
		if !ok {
			return
		}
		command, rest, _ := strings.Cut(text, " ")
		command = strings.ToUpper(command)
		switch command {
		case "EHLO", "HELO":
			offers := "250-mail.example.org\n250-8BITMIME\n"
			if !l.encrypted && !s.Bare {
				offers += "250-STARTTLS\n"
			}
			if s.User != "" {
				offers += "250-AUTH " + s.Ways + "\n"
			}
			ok = l.say("EHLO", offers+"250 SIZE 1000000")
		case "STARTTLS":
			if ok = l.say("STARTTLS", "220 go ahead"); ok {
				ok = l.encrypt()
			}
		case "AUTH":
			var user, password string
			if user, password, ok = l.login(rest); !ok {
				return
			}
			if known = user == s.User && password == s.Password; known {
				ok = l.say("AUTH", "235 welcome")
			} else {
				ok = l.say("AUTH", "535 5.7.8 name or password wrong: "+password)
			}
		case "MAIL":
			if !known {
				ok = l.say("MAIL", "530 5.7.0 sign in first")
				break
			}
			m = Message{From: between(rest), Encrypted: l.encrypted}
			ok = l.say("MAIL", "250 ok")
		case "RCPT":
			m.To = between(rest)
			ok = l.say("RCPT", "250 ok")
		case "DATA":
			if ok = l.say("DATA", "354 go on"); !ok {
				return
			}
			if m.Raw, ok = l.content(); !ok {
				return
			}
			if s.takes() {
				s.keep(m)
			}
			ok = l.say("END", "250 taken")
		case "QUIT":
			l.say("QUIT", "221 bye")
			return
		default:
			ok = l.say(command, "502 what?")
		}
		if !ok {
			return
		}
	}
}

// takes says whether the answer to the next message is yes.
func (s *Server) takes() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	says := s.Says["END"]
	return s.Leaves != "END" && (len(says) == 0 || says[0] == "")
}

// between returns the address in "FROM:<a@example.org> BODY=8BITMIME".
func between(s string) string {
	_, s, _ = strings.Cut(s, "<")
	s, _, _ = strings.Cut(s, ">")
	return s
}

func (l *line) login(rest string) (user, password string, ok bool) {
	way, first, _ := strings.Cut(rest, " ")
	ask := func(question string) string {
		_, _ = io.WriteString(l.w, "334 "+base64.StdEncoding.EncodeToString([]byte(question))+"\r\n")
		text, _ := l.read()
		b, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			return ""
		}
		return string(b)
	}
	switch strings.ToUpper(way) {
	case "PLAIN":
		b, err := base64.StdEncoding.DecodeString(first)
		parts := strings.Split(string(b), "\x00")
		if err != nil || len(parts) != 3 {
			return "", "", false
		}
		return parts[1], parts[2], true
	case "LOGIN":
		return ask("Username:"), ask("Password:"), true
	}
	return "", "", false
}

// content reads a message up to the line with only a dot.
func (l *line) content() (string, bool) {
	var b strings.Builder
	for {
		text, err := l.r.ReadString('\n')
		if err != nil {
			return "", false
		}
		if text == ".\r\n" {
			return b.String(), true
		}
		b.WriteString(strings.TrimPrefix(text, "."))
	}
}

func (s *Server) keep(m Message) {
	in, err := mail.ReadMessage(strings.NewReader(m.Raw))
	if err != nil {
		s.t.Errorf("not a message: %v\n%s", err, m.Raw)
		return
	}
	text, err := io.ReadAll(quotedprintable.NewReader(in.Body))
	if err != nil {
		s.t.Errorf("the text cannot be read: %v\n%s", err, m.Raw)
	}
	m.Header, m.Text = in.Header, strings.ReplaceAll(string(text), "\r\n", "\n")
	if m.Subject, err = new(mime.WordDecoder).DecodeHeader(in.Header.Get("Subject")); err != nil {
		s.t.Errorf("the subject cannot be read: %v", err)
	}
	s.mu.Lock()
	s.got = append(s.got, m)
	s.mu.Unlock()
	s.arrived <- struct{}{}
}

// At is the address of the server with its port.
func (s *Server) At() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }
