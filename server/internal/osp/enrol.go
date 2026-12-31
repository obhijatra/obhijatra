// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const maxEnrolBody = 32 << 10

// enrolIn is what a new device sends, sealed to this server: nobody on the way sees the code.
type enrolIn struct {
	Code       string     `json:"code"`
	RequestJWK crypto.JWK `json:"request_jwk"`
	Enrolment  string     `json:"enrolment"`
	Device     struct {
		Platform string `json:"platform"`
		OS       string `json:"os"`
		App      string `json:"app"`
		Model    string `json:"model"`
	} `json:"device"`
}

// enrolment is what the record key signs: it ties the two keys, the code and this site together.
type enrolment struct {
	V          int64      `json:"v"`
	Site       string     `json:"site"`
	Code       string     `json:"code"`
	RequestKID string     `json:"request_kid"`
	RecordJWK  crypto.JWK `json:"record_jwk"`
}

// enrolled is the signed answer. The device compares every key and number in it with its own.
type enrolled struct {
	V       int64  `json:"v"`
	Site    string `json:"site"`
	J       string `json:"j"`
	Device  string `json:"device"`
	Account struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"account"`
	RequestKID string `json:"request_kid"`
	RecordKID  string `json:"record_kid"`
	IAT        int64  `json:"iat"`
}

var (
	errCodeInvalid = problem{Status: http.StatusGone, Code: "code_invalid"}
	errManyCodes   = problem{Status: http.StatusTooManyRequests, Code: "too_many_attempts", retryAfter: 60}
	platformText   = regexp.MustCompile(`^[a-z0-9-]{1,20}$`)
)

// enrol connects a new device to the account a code was made for (contract, section 3).
func (s *Server) enrol(r *request) error {
	// Every try costs a token and a good one gives it back, so people who all enrol from one office
	// are not held up. The overall limit protects the server, not the codes: at this speed, finding
	// one of a hundred valid codes would take thousands of years.
	here, all := "enrol|"+crowd(r.ip), "enrol"
	if !s.limits.take(here, 20, 1.0/30) {
		return errManyCodes
	}
	if !s.limits.take(all, 1000, 20) {
		s.limits.giveBack(here)
		return errManyCodes
	}
	in, d, err := s.checkEnrolment(r)
	if err != nil {
		return err
	}
	out := enrolled{V: 1, Site: s.Site.ID, J: r.claims.J, RequestKID: d.RequestKID, RecordKID: d.RecordKID}
	err = s.Site.DB.Write(r.Context(), func(t *store.Tx) error {
		var err error
		if r.keys, err = s.Site.SignKeys(t); err != nil {
			return err
		}
		var acc store.Account
		r.device, acc, err = s.connect(t, r, in, d)
		out.Device, out.Account.ID, out.Account.Name = r.device.ID, acc.ID, acc.Name
		return err
	})
	if err != nil {
		return err
	}
	s.limits.giveBack(here)
	s.limits.giveBack(all)
	out.IAT = s.Site.Clock.Ms()
	signed, err := r.signer().Sign(crypto.KindEnrolled, out)
	if err != nil {
		return err
	}
	return r.reply(struct {
		Enrolled string `json:"enrolled"`
	}{signed})
}

// checkEnrolment opens the request and checks everything except the code itself.
func (s *Server) checkEnrolment(r *request) (in enrolIn, d store.Device, err error) {
	message := r.Header.Get("Obhijatra-Request")
	if len(message) > maxRequestJWS {
		return in, d, errBadSignature
	}
	kid, err := crypto.KIDOf(message, crypto.KindRequest)
	if err != nil {
		return in, d, errBadSignature
	}
	// The key that checks this one request comes with it. The body is therefore opened before the
	// signature is checked, and nothing in it counts until then.
	var body bytes.Buffer
	_, sum, err := r.readBody(&body, maxEnrolBody)
	if err != nil {
		return in, d, err
	}
	if err := s.openEnrolment(body.Bytes(), &in); err != nil {
		return in, d, err
	}
	if _, err := in.RequestJWK.Key(); err != nil || in.RequestJWK.Thumbprint() != kid {
		return in, d, errBadSignature
	}
	if err := s.checkClaims(r, message, in.RequestJWK); err != nil {
		return in, d, err
	}
	if err := r.checkBody(sum); err != nil {
		return in, d, err
	}
	if err := s.spendNonce(r, "enrol|"+kid); err != nil {
		return in, d, err
	}
	record, err := s.recordKey(in, kid)
	if err != nil {
		return in, d, err
	}
	if !platformText.MatchString(in.Device.Platform) {
		return in, d, badJSON("device.platform")
	}
	d = store.Device{
		ID: id.New(), Platform: in.Device.Platform, OS: label(in.Device.OS), App: label(in.Device.App), Model: label(in.Device.Model),
		RequestKID: kid, RequestJWK: json.RawMessage(store.JSON(in.RequestJWK)),
		RecordKID: record.Thumbprint(), RecordJWK: json.RawMessage(store.JSON(record)),
	}
	return in, d, nil
}

// openEnrolment opens the sealed body with the keys that the site descriptor names.
func (s *Server) openEnrolment(body []byte, in *enrolIn) error {
	var outer struct {
		Sealed string `json:"sealed"`
	}
	if err := parseBody(body, &outer); err != nil {
		return err
	}
	sealed, err := b64.DecodeString(outer.Sealed)
	if err != nil || outer.Sealed == "" {
		return badJSON("sealed")
	}
	errClosed := problem{Status: http.StatusBadRequest, Code: "cannot_open"}
	src, err := crypto.Open(bytes.NewReader(sealed), s.Site.Sealers()...)
	if err != nil {
		return errClosed
	}
	plain, err := io.ReadAll(src) // smaller than the sealed body
	if err != nil {
		return errClosed
	}
	return parseBody(plain, in)
}

// recordKey returns the key that signed the enrolment. The message carries it itself, and it counts
// only together with the request key, the code and the site named next to it.
func (s *Server) recordKey(in enrolIn, kid string) (key crypto.JWK, err error) {
	var e enrolment
	if err := unsignedPayload(in.Enrolment, &e); err != nil {
		return key, errBadSignature
	}
	key, e = e.RecordJWK, enrolment{}
	if err := verify(in.Enrolment, crypto.KindEnrol, key, &e); err != nil {
		return key, errBadSignature
	}
	if e.V != 1 || e.Site != s.Site.ID || e.Code != in.Code || e.RequestKID != kid || e.RecordJWK != key {
		return key, errBadSignature
	}
	return key, nil
}

// unsignedPayload reads a message only to find the key that must have signed it. Nothing else in
// out may be used before verify has said yes.
func unsignedPayload(message string, out any) error {
	parts := strings.Split(message, ".")
	if len(parts) != 3 {
		return crypto.ErrSignature
	}
	b, err := b64.DecodeString(parts[1])
	if err != nil {
		return err
	}
	return strictJSON(b, out)
}

// connect spends the code and saves the device.
func (s *Server) connect(t *store.Tx, r *request, in enrolIn, d store.Device) (store.Device, store.Account, error) {
	now := s.Site.Clock.Ms()
	codes := people.Service{Site: s.Site}
	d.EnrolHash = codes.EnrolHash(in.Code)
	acc, err := codes.UseEnrolCode(t, in.Code)
	if errors.Is(err, people.ErrCodeInvalid) {
		return s.connectedBefore(t, d)
	}
	if err != nil {
		return d, acc, err
	}
	// Only to tell people later where the browser was opened, so it does no harm that a request can say
	// anything. The link with the code was made from the same.
	if d.Host = cmp.Or(s.Site.Host(), r.Host); len(d.Host) > 255 {
		d.Host = ""
	}
	// A code is only good for the newest key: changing the key cancels those made before.
	d.Account, d.EnrolledAt, d.SignKID = acc.ID, now, r.keys.Current.KID()
	err = t.CreateDevice(d)
	if errors.Is(err, store.ErrConflict) {
		// The code is not spent: the transaction ends here.
		return d, acc, problem{Status: http.StatusConflict, Code: "key_in_use"}
	}
	if err != nil {
		return d, acc, err
	}
	who := authz.Principal{Kind: "device", Account: acc.ID, Device: d.ID}
	return d, acc, audit.Append(t, now, who, audit.Event{Action: "device.enrolled", ObjectKind: "account", ObjectID: acc.ID, IP: r.ip,
		Details: map[string]any{"device": d.ID, "platform": d.Platform}})
}

// connectedBefore answers a device whose first answer got lost: the same code with the same two
// keys gives the same device. For everyone else the code is simply used.
func (s *Server) connectedBefore(t *store.Tx, d store.Device) (store.Device, store.Account, error) {
	old, err := t.DeviceByKey(d.RequestKID)
	if errors.Is(err, store.ErrNotFound) {
		return d, store.Account{}, errCodeInvalid
	}
	if err != nil {
		return d, store.Account{}, err
	}
	if old.EnrolHash != d.EnrolHash || old.RecordKID != d.RecordKID || old.Status != "active" {
		return d, store.Account{}, errCodeInvalid
	}
	acc, err := t.Account(old.Account)
	if err == nil && acc.Status != "active" {
		err = errCodeInvalid
	}
	return old, acc, err
}

// label cleans a short text a device says about itself.
func label(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, s)
	if rs := []rune(s); len(rs) > 100 {
		s = string(rs[:100])
	}
	return strings.TrimSpace(s)
}
