// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const (
	// maxRequestJWS is far above what a request with the longest cursor needs.
	maxRequestJWS = 32 << 10
	// maxSkew is how wrong a device's clock may be before the person is told.
	maxSkew = 2 * 24 * time.Hour
	// touchEvery limits how often "last seen" is written.
	touchEvery = time.Minute
)

// claims is the payload of a signed request (contract, section 2).
type claims struct {
	Site   string `json:"s"`
	Method string `json:"m"`
	URL    string `json:"u"`
	Nonce  string `json:"n"`
	J      string `json:"j"`
	Time   int64  `json:"t"`
	Body   string `json:"b"`
}

var (
	errBadSignature = problem{Status: http.StatusUnauthorized, Code: "bad_signature"}
	errNonceExpired = problem{Status: http.StatusUnauthorized, Code: "nonce_expired"}
	errTooFast      = problem{Status: http.StatusTooManyRequests, Code: "too_fast", retryAfter: 5}
	errBusy         = problem{Status: http.StatusServiceUnavailable, Code: "busy", retryAfter: 60}
	errNoRoom       = problem{Status: http.StatusServiceUnavailable, Code: "busy", retryAfter: 600}
	errTooManyOpen  = problem{Status: http.StatusTooManyRequests, Code: "too_many_open", retryAfter: 600}
	errBodyTooLarge = problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
)

func unauthorised(code string) problem { return problem{Status: http.StatusUnauthorized, Code: code} }

// jText is the form of a request number: at least 128 bits written as base64url, hex or a UUID.
var jText = regexp.MustCompile(`^[A-Za-z0-9_-]{22,64}$`)

// kidText is a key's ID: 32 bytes in base64url. Nothing else can name a device.
var kidText = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// identify finds out which device sent the request and whether it may still talk to this server.
func (s *Server) identify(r *request) error {
	// Checking signatures costs time, so an address that keeps sending bad ones has to wait. Good
	// requests give their token back: many devices can share one address.
	strikes := "strike|" + crowd(r.ip)
	if !s.limits.take(strikes, 300, 20) {
		return errTooFast
	}
	message := r.Header.Get("Obhijatra-Request")
	if len(message) > maxRequestJWS {
		return errBadSignature
	}
	kid, err := crypto.KIDOf(message, crypto.KindRequest)
	if err != nil || !kidText.MatchString(kid) {
		return errBadSignature
	}
	err = s.Site.DB.Read(r.Context(), func(t *store.Tx) error {
		if r.device, err = t.DeviceByKey(kid); err != nil {
			return err
		}
		if r.keys, err = s.Site.SignKeys(t); err != nil {
			return err
		}
		r.account, r.who, err = s.principal(t, r.device)
		return err
	})
	if errors.Is(err, store.ErrNotFound) {
		return unauthorised("unknown_device")
	}
	if err != nil {
		return err
	}
	var key crypto.JWK
	if err := json.Unmarshal(r.device.RequestJWK, &key); err != nil {
		return err
	}
	if err := s.checkClaims(r, message, key); err != nil {
		return err
	}
	s.limits.giveBack(strikes)

	// Only now is it certain who asks, so only now may the answer say something about the device.
	r.known = true
	switch {
	case r.device.Status != "active":
		r.cut = "device_revoked"
	case r.account.Status != "active":
		r.cut = "account_disabled"
	}
	if !s.limits.take("device|"+r.device.ID, 60, 20) {
		return errTooFast
	}
	if err := s.spendNonce(r, r.device.ID); err != nil {
		return err
	}
	return s.seen(r)
}

// spendNonce uses up the request's number.
func (s *Server) spendNonce(r *request, sender string) error {
	switch err := s.nonces.use(r.claims.Nonce, sender, r.claims.J); {
	case errors.Is(err, errFull):
		return errBusy
	case err != nil:
		// A number used before gets the same answer: networks repeat requests by themselves, and the
		// device then simply asks again with a new number.
		return errNonceExpired
	}
	return nil
}

// checkClaims checks the signature and that it is for this very request, and tells a device whose
// clock is far off. The body is checked when it is read.
func (s *Server) checkClaims(r *request, message string, key crypto.JWK) error {
	if err := verify(message, crypto.KindRequest, key, &r.claims); err != nil {
		return errBadSignature
	}
	c := r.claims
	if c.Site != s.Site.ID || c.Method != r.Method || c.URL != r.RequestURI || !jText.MatchString(c.J) {
		return errBadSignature
	}
	if c.Body == "" && r.ContentLength != 0 {
		return errBadSignature
	}
	if skew := s.skew(r); far(skew) {
		r.w.Header().Set("Obhijatra-Clock-Skew", strconv.FormatInt(skew, 10))
	}
	return nil
}

// skew is the device's clock minus the server's, in milliseconds.
func (s *Server) skew(r *request) int64 {
	return min(max(r.claims.Time, 0), 1<<53) - s.Site.Clock.Ms()
}

func far(skew int64) bool {
	return skew > maxSkew.Milliseconds() || skew < -maxSkew.Milliseconds()
}

// seen notes the contact, at most once a minute.
func (s *Server) seen(r *request) error {
	now := s.Site.Clock.Ms()
	if age := now - r.device.LastSeenAt; age >= 0 && age < touchEvery.Milliseconds() {
		return nil
	}
	return s.Site.DB.Write(r.Context(), func(t *store.Tx) error { return t.TouchDevice(r.device.ID, now, s.skew(r)) })
}

// copyBody copies the body to dst and checks its size and its hash in the signed claims. What was
// written to dst is worth nothing until copyBody returns without an error.
func (r *request) copyBody(dst io.Writer, limit int64) (int64, error) {
	n, sum, err := r.readBody(dst, limit)
	if err == nil && (n > 0 || r.claims.Body != "") {
		err = r.checkBody(sum)
	}
	return n, err
}

// readBody copies the body to dst and returns its size and hash. How long that may take is decided
// where all requests come in (httpapi.Handler).
func (r *request) readBody(dst io.Writer, limit int64) (n int64, sum string, err error) {
	if r.ContentLength > limit {
		return 0, "", errBodyTooLarge
	}
	h := sha256.New()
	n, err = io.Copy(dst, io.TeeReader(http.MaxBytesReader(r.w, r.Body, limit), h))
	var tooBig *http.MaxBytesError
	var file *fs.PathError
	switch {
	case errors.As(err, &tooBig):
		err = errBodyTooLarge
	case err != nil && !errors.As(err, &file):
		// The connection broke or stood still. The device tries again.
		err = problem{Status: http.StatusRequestTimeout, Code: "too_slow"}
	}
	return n, b64.EncodeToString(h.Sum(nil)), err
}

func (r *request) checkBody(sum string) error {
	if subtle.ConstantTimeCompare([]byte(r.claims.Body), []byte(sum)) != 1 {
		return errBadSignature
	}
	return nil
}

// json reads a JSON body. Names used twice are refused, unknown ones ignored.
func (r *request) json(limit int64, out any) error {
	var b bytes.Buffer
	if _, err := r.copyBody(&b, limit); err != nil {
		return err
	}
	return parseBody(b.Bytes(), out)
}

func parseBody(b []byte, out any) error {
	if hasNUL(b) || strictJSON(b, out) != nil {
		return badJSON("the body is not the JSON expected here")
	}
	return nil
}

func badJSON(detail string) problem {
	return problem{Status: http.StatusBadRequest, Code: "json_invalid", Detail: detail}
}

// hasNUL reports whether any text in a JSON document holds the character U+0000. PostgreSQL cannot
// store it, and no app has a reason to send it.
func hasNUL(b []byte) bool {
	if !bytes.Contains(b, []byte(`\u0000`)) {
		return false // the only way to write it in JSON
	}
	d := json.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := d.Token()
		if err != nil {
			return false // the end, or not JSON at all, which the caller finds out
		}
		if text, ok := tok.(string); ok && strings.ContainsRune(text, 0) {
			return true
		}
	}
}

// strictJSON reads one JSON object. Names count exactly as written, a name used twice anywhere, text
// that is not Unicode and anything after the object are refused, unknown names are ignored. The
// older package would take "Code" for "code", which no other platform does.
func strictJSON(b []byte, out any) error {
	if b = bytes.TrimLeft(b, " \t\r\n"); len(b) == 0 || b[0] != '{' {
		return errors.New("not a JSON object")
	}
	return jsonv2.Unmarshal(b, out)
}

// verify is crypto.Verify with the payload read by strictJSON.
func verify(message, kind string, key crypto.JWK, out any) error {
	var payload json.RawMessage
	if err := crypto.Verify(message, kind, key, &payload); err != nil {
		return err
	}
	return strictJSON(payload, out)
}

// address is where the request came from, for speed limits and the audit log.
func (s *Server) address(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.TrustProxy {
		// The last entry is the one our own proxy added, perhaps in a line of its own; earlier ones can be
		// made up by the visitor.
		parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
			host = ip
		}
	}
	return host
}

// crowd is the part of an address that speed limits count by. One visitor can hold a whole /64 of
// IPv6 addresses.
func crowd(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Unmap().Is4() {
		return ip
	}
	p, err := a.WithZone("").Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}
