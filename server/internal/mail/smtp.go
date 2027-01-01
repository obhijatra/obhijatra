// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Why a message did not go, for a person who can do something about it. The text is a code; the website has the
// wording.
var (
	ErrNoHost     = errors.New("mail_no_host")
	ErrRefused    = errors.New("mail_refused")
	ErrTimeout    = errors.New("mail_timeout")
	ErrEncryption = errors.New("mail_encryption")
	// The certificate is for another name, its time has not come or is over, or nobody whom this computer knows
	// vouches for it.
	ErrCertificate     = errors.New("mail_certificate")
	ErrCertificateDate = errors.New("mail_certificate_date")
	ErrAuthority       = errors.New("mail_certificate_authority")
	ErrLogin           = errors.New("mail_login")
	ErrNoLogin         = errors.New("mail_no_login")
	// The mail server wants a name and a password, and the settings have none.
	ErrWantsLogin = errors.New("mail_wants_login")
	ErrSender     = errors.New("mail_sender")
	ErrReceiver   = errors.New("mail_receiver")
	// The mail server takes messages only for people of its own.
	ErrRelay    = errors.New("mail_relay")
	ErrRejected = errors.New("mail_rejected")
	ErrLater    = errors.New("mail_later")
	ErrCutOff   = errors.New("mail_cut_off")
)

// Failure is one of the errors above and what the mail server said, if it said anything. For a certificate it is
// what this server itself found wrong. It never holds the password.
type Failure struct {
	Why  error
	Said string
	// Lasting says that the mail server has refused for good, so that trying again changes nothing.
	Lasting bool
	// Perhaps says that the message may have gone all the same: the line broke after it was handed over, before
	// the mail server said yes or no.
	Perhaps bool
}

func (f *Failure) Error() string {
	if f.Said == "" {
		return f.Why.Error()
	}
	return f.Why.Error() + ": " + f.Said
}

func (f *Failure) Unwrap() error { return f.Why }

const (
	// connecting is how long a mail server may take to answer at all.
	connecting = 10 * time.Second
	// heard is the most that is read from a mail server for one message. The answers of an honest one are short.
	heard = 256 << 10
)

// call is one message on its way to a mail server.
type call struct {
	to       Settings
	password string
	roots    *x509.CertPool // nil means the authorities that this computer trusts
	hello    string         // the name with which this server introduces itself
	receiver string
	content  []byte
}

// The steps in which a mail server can say no.
const (
	atConnect = iota
	atGreeting
	atLogin
	atSender
	atReceiver
	atContent
)

// do hands the message over. It ends when ctx does, whatever the other side does or leaves undone.
func (c call) do(ctx context.Context) error {
	step, err := c.talk(ctx)
	if err == nil {
		return nil
	}
	f := &Failure{Why: ErrTimeout} // whatever else it looks like after the connection was cut
	if ctx.Err() == nil {
		f = c.explain(step, err)
	}
	f.Perhaps = step == atContent && (errors.Is(f, ErrTimeout) || errors.Is(f, ErrCutOff))
	return f
}

func (c call) talk(ctx context.Context) (step int, err error) {
	dial, cancel := context.WithTimeout(ctx, connecting)
	defer cancel()
	line, err := (&net.Dialer{}).DialContext(dial, "tcp", net.JoinHostPort(c.to.Host, strconv.Itoa(c.to.Port)))
	if err != nil {
		return atConnect, err
	}
	defer line.Close()
	defer context.AfterFunc(ctx, func() { _ = line.Close() })()
	var conn net.Conn = &bounded{line, heard}

	secure := &tls.Config{ServerName: c.to.Host, RootCAs: c.roots, MinVersion: tls.VersionTLS12}
	if c.to.Encryption == TLS {
		t := tls.Client(conn, secure)
		if err := t.HandshakeContext(ctx); err != nil {
			return atConnect, err
		}
		conn = t
	}
	s, err := smtp.NewClient(conn, c.to.Host)
	if err != nil {
		return atGreeting, err
	}
	if err := s.Hello(c.hello); err != nil {
		return atGreeting, err
	}
	if c.to.Encryption == StartTLS {
		// A mail server that does not offer it, or somebody on the way who hides the offer, gets nothing to read.
		if ok, _ := s.Extension("STARTTLS"); !ok {
			return atGreeting, ErrEncryption
		}
		if err := s.StartTLS(secure); err != nil {
			return atGreeting, err
		}
	}
	if c.to.User != "" {
		_, offers := s.Extension("AUTH")
		way := login(offers, c.to.User, c.password)
		if way == nil {
			return atLogin, ErrNoLogin
		}
		if err := s.Auth(way); err != nil {
			return atLogin, err
		}
	}
	if err := s.Mail(c.to.From); err != nil {
		return atSender, err
	}
	if err := s.Rcpt(c.receiver); err != nil {
		return atReceiver, err
	}
	w, err := s.Data()
	if err != nil {
		return atContent, err
	}
	if _, err := w.Write(c.content); err != nil {
		return atContent, err
	}
	if err := w.Close(); err != nil {
		return atContent, err
	}
	// The message is theirs now. Saying goodbye is a courtesy, for which nobody has to wait.
	_ = line.SetDeadline(time.Now().Add(time.Second))
	_ = s.Quit()
	return atContent, nil
}

// bounded gives up when a mail server talks without end.
type bounded struct {
	net.Conn
	left int
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n, err := b.Conn.Read(p[:min(len(p), b.left)])
	b.left -= n
	return n, err
}

// login chooses a way to sign in that the mail server offers. Both send the password as it is, so both insist on
// an encrypted connection.
func login(offers, user, password string) smtp.Auth {
	for way := range strings.FieldsSeq(strings.ToUpper(offers)) {
		if way == "PLAIN" {
			return &plainLogin{user, password}
		}
	}
	for way := range strings.FieldsSeq(strings.ToUpper(offers)) {
		if way == "LOGIN" {
			return &askedLogin{left: []string{user, password}}
		}
	}
	return nil
}

var errNotEncrypted = errors.New("the connection is not encrypted")

type plainLogin struct{ user, password string }

func (p *plainLogin) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errNotEncrypted
	}
	return "PLAIN", []byte("\x00" + p.user + "\x00" + p.password), nil
}

func (p *plainLogin) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, ErrNoLogin
	}
	return nil, nil
}

// askedLogin is the older way LOGIN: the mail server asks twice, for the name and then for the password.
type askedLogin struct{ left []string }

func (l *askedLogin) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errNotEncrypted
	}
	return "LOGIN", nil, nil
}

func (l *askedLogin) Next(_ []byte, more bool) ([]byte, error) {
	switch {
	case !more:
		return nil, nil
	case len(l.left) == 0:
		return nil, ErrNoLogin
	}
	next := l.left[0]
	l.left = l.left[1:]
	return []byte(next), nil
}

var (
	// extended is the second code with which many answers begin (RFC 3463).
	extended = regexp.MustCompile(`^[245]\.\d{1,3}\.\d{1,3}\b`)
	// badSender is that for a sender whom the mail server does not let through.
	badSender = regexp.MustCompile(`^5\.1\.[78]\b`)
	// relay is how mail servers say that they take messages only for people of their own, or from those who sign in.
	// Each has words of its own for that, but nearly all have this one. Others ask outright for signing in.
	relay    = regexp.MustCompile(`(?i)\brelay`)
	signedIn = regexp.MustCompile(`(?i)\bauthenti|\blogged in\b`)
)

// explain finds the words for what went wrong in a step.
func (c call) explain(step int, err error) *Failure {
	var said *textproto.Error
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var name x509.HostnameError
	var invalid x509.CertificateInvalidError
	var timeout net.Error
	why := func(e error) *Failure { return &Failure{Why: e} }
	switch {
	case errors.As(err, &said):
		return c.answered(step, said)
	case errors.Is(err, ErrEncryption):
		return &Failure{Why: ErrEncryption, Lasting: true}
	case errors.Is(err, ErrNoLogin):
		return &Failure{Why: ErrNoLogin, Lasting: true}
	case errors.As(err, &dns):
		return why(ErrNoHost)
	case errors.As(err, &cert):
		f := &Failure{Why: ErrAuthority, Said: oneLine(cert.Err.Error())}
		switch {
		case errors.As(err, &name):
			f.Why = ErrCertificate
		case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
			f.Why = ErrCertificateDate // also for one whose time has not come
		}
		return f
	case errors.As(err, &timeout) && timeout.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return why(ErrTimeout)
	case errors.As(err, &record), strings.Contains(err.Error(), "tls: "):
		return why(ErrEncryption)
	case step == atConnect && errors.As(err, new(*net.OpError)):
		return why(ErrRefused)
	}
	return why(ErrCutOff)
}

// answered is for a mail server that said no in words of its own.
func (c call) answered(step int, said *textproto.Error) *Failure {
	words := said.Msg
	if step >= atLogin && c.repeats(step, words) {
		words = extended.FindString(words)
	}
	f := &Failure{Said: strings.TrimSpace(strconv.Itoa(said.Code) + " " + oneLine(words)), Lasting: said.Code >= 500}
	// Codes with 5.7 are about what is allowed, and somebody who has not signed in is allowed little. Many a mail server
	// says so only when it hears who the receiver is.
	stranger := c.to.User == "" && (said.Code == 530 || (step == atSender || step == atReceiver) && signedIn.MatchString(said.Msg) ||
		step == atReceiver && (strings.HasPrefix(said.Msg, "5.7.") || relay.MatchString(said.Msg)))
	switch {
	case said.Code < 400:
		f.Why, f.Lasting = ErrCutOff, false // it talks about something else
	case said.Code == 530 && strings.Contains(strings.ToUpper(said.Msg), "STARTTLS"):
		f.Why = ErrEncryption // it wants that first
	case stranger:
		f.Why = ErrWantsLogin
	case step == atReceiver && relay.MatchString(said.Msg):
		f.Why = ErrRelay // some say it with a 4, as if it were better in an hour
	case !f.Lasting:
		f.Why = ErrLater
	case step == atLogin, said.Code == 530:
		f.Why = ErrLogin
	case step == atSender, badSender.MatchString(said.Msg),
		step >= atReceiver && strings.Contains(strings.ToLower(said.Msg), "sender"):
		f.Why = ErrSender // some look at the sender only after they have heard who the receiver is
	case step == atReceiver:
		f.Why = ErrReceiver
	default:
		f.Why = ErrRejected
	}
	return f
}

// repeats says whether words, an answer to signing in or to what came after it, hold the user name or the password, as
// they are or in the form in which they were sent, or a part of the latter. Otherwise a person may read them: this is
// where providers say what to do instead. Once signed in, a user name that is a part of the sender's address is no
// secret: it stands on every message.
func (c call) repeats(step int, words string) bool {
	if c.to.User == "" {
		return false
	}
	words = strings.ToLower(words)
	user, from := strings.ToLower(c.to.User), strings.ToLower(c.to.From)
	short, _, _ := strings.Cut(user, "@") // some say it without what follows
	if strings.Contains(words, user) && (step == atLogin || !strings.Contains(from, user)) ||
		holdsWord(words, short) && (step == atLogin || !strings.Contains(from, short)) {
		return true
	}
	// As they stand there, and with anything between them that is not a part of a word, as in pass=secret.
	pieces := append(strings.Fields(words), strings.FieldsFunc(words, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '/'
	})...)
	for _, secret := range []string{c.password, coded(c.to.User), coded(c.password), coded("\x00" + c.to.User + "\x00" + c.password)} {
		secret = strings.ToLower(secret)
		if strings.Contains(words, secret) {
			return true
		}
		for _, word := range pieces {
			if word = strings.Trim(word, `"'<>()[]:;,.`); len(word) > 3 && strings.Contains(secret, word) {
				return true
			}
		}
	}
	return false
}

// holdsWord says whether word stands in text by itself: "info" does not stand in "information".
func holdsWord(text, word string) bool {
	part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for at := 0; word != ""; {
		i := strings.Index(text[at:], word)
		if i < 0 {
			break
		}
		at += i + len(word)
		before, _ := utf8.DecodeLastRuneInString(text[:at-len(word)])
		after, _ := utf8.DecodeRuneInString(text[at:])
		if !part(before) && !part(after) {
			return true
		}
	}
	return false
}

// coded is base64 without the signs at its end, which depend on what follows.
func coded(s string) string { return base64.RawStdEncoding.EncodeToString([]byte(s)) }

// oneLine makes one short line of a name or of what somebody else wrote: without line breaks, and without anything
// else that cannot be seen, except the two characters that join or part Bangla letters.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) && r != '\u200c' && r != '\u200d' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, " "))
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), 200)])
}
