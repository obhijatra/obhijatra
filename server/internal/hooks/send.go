// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// patience is how long one try may take in all, from the first question for the address to the end of the answer.
	patience = 15 * time.Second
	// dialEach is how long to wait for one of several addresses of a computer.
	dialEach = 5 * time.Second
	dialMost = 4
	// textWait is how long to wait for the rest of an answer once its status is there.
	textWait = 2 * time.Second
	// answerMost is how many characters of an answer are kept, and headersMost how long its headers may be.
	answerMost  = 1000
	headersMost = 64 << 10
)

// Why no answer came. The website has the words.
var (
	errInside = errors.New("hook_inside")
	errName   = errors.New("hook_name")
)

const (
	noTime        = "hook_time"
	noCertificate = "hook_certificate"
	noConnection  = "hook_connection"
	ownMistake    = "hook_mistake"
	// noAuthorities means that this computer has no list of those who vouch for certificates, so it takes none.
	noAuthorities = "hook_authorities"
)

// letter is a message that is ready to go.
type letter struct {
	to      *url.URL
	headers []Header
	secrets []secret
	id      string
	content []byte
}

// post sends a letter once and says what became of it.
func (s *Service) post(ctx context.Context, l letter) result {
	began := time.Now()
	out := s.request(ctx, l)
	out.took = time.Since(began)
	return out
}

func (s *Service) request(ctx context.Context, l letter) result {
	ctx, cancel := context.WithTimeout(ctx, s.patience)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, l.to.String(), bytes.NewReader(l.content))
	if err != nil {
		return result{problem: ownMistake}
	}
	for _, h := range l.headers {
		r.Header.Set(h.Name, h.Value)
	}
	now := s.Site.Clock()
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "Obhijatra-Webhook/1")
	// Written as the specification writes them, for programs that look at small and large letters.
	r.Header["webhook-id"] = []string{l.id}
	r.Header["webhook-timestamp"] = []string{strconv.FormatInt(now.Unix(), 10)}
	r.Header["webhook-signature"] = []string{sign(l.secrets, l.id, now, l.content)}

	// A connection of its own for each message: one that was kept could lead to a computer that is not allowed any
	// more. Without Proxy, none is used, whatever the environment says: it would do the looking up for us.
	way := &http.Transport{DialContext: s.dial(l.to), TLSClientConfig: s.trust.Clone(), DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: headersMost}
	defer way.CloseIdleConnections()
	client := http.Client{Transport: way, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(r)
	if err != nil {
		problem := why(ctx, err)
		if problem == noCertificate && s.trust == nil && !s.authorities() {
			problem = noAuthorities
		}
		return result{problem: problem}
	}
	defer func() { _ = res.Body.Close() }()
	// What counts is the status. An answer that is slow or has no end is cut off, soon: as long as it comes, it
	// takes the place of another message.
	defer time.AfterFunc(s.textWait, cancel).Stop()
	text, _ := io.ReadAll(io.LimitReader(res.Body, answerMost*utf8.UTFMax))
	return result{status: res.StatusCode, answer: readable(text)}
}

// dial returns the function that makes the connection for a letter.
func (s *Service) dial(to *url.URL) func(context.Context, string, string) (net.Conn, error) {
	g := s.guard()
	return func(ctx context.Context, _, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := s.find(ctx, to.Hostname())
		if err != nil {
			return nil, errors.Join(errName, err)
		}
		d := net.Dialer{Timeout: dialEach, Control: g.control(to)}
		for _, ip := range ips[:min(len(ips), dialMost)] {
			var c net.Conn
			if c, err = d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port)); err == nil {
				return c, nil
			}
			if errors.Is(err, errInside) {
				return nil, err // not even its other addresses: this name is not what it was
			}
		}
		return nil, err
	}
}

// control is called with the very address that the system is about to connect to, after all looking up is done. So
// nothing can change between this check and the connection.
func (g guard) control(to *url.URL) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil || !g.allows(to.Scheme, to.Hostname(), at.Addr()) {
			return errInside
		}
		return nil
	}
}

// why finds the code for an error. The error itself can name computers inside the network, so nobody sees it.
func why(ctx context.Context, err error) string {
	var name *net.DNSError
	var wrong *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var noTLS tls.RecordHeaderError
	var refused *net.OpError
	var timeout net.Error
	switch {
	case errors.Is(err, errInside):
		return errInside.Error()
	case ctx.Err() != nil, errors.As(err, &timeout) && timeout.Timeout():
		return noTime
	case errors.Is(err, errName), errors.As(err, &name):
		return errName.Error()
	case errors.As(err, &wrong), errors.As(err, &unknown), errors.As(err, &noTLS), errors.Is(err, http.ErrSchemeMismatch), errors.As(err, &refused) && refused.Op == "remote error":
		return noCertificate
	}
	return noConnection
}

// hasAuthorities reports whether this computer knows anybody who vouches for certificates.
func hasAuthorities() bool {
	known, err := x509.SystemCertPool()
	return err == nil && !known.Equal(x509.NewCertPool())
}

// readable keeps the beginning of an answer, as text that can be stored and shown.
func readable(b []byte) string {
	text := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, strings.ToValidUTF8(string(b), "\uFFFD"))
	if utf8.RuneCountInString(text) > answerMost {
		text = string([]rune(text)[:answerMost])
	}
	return strings.TrimSpace(text)
}
