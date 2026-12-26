// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package osp is the server's side of the sync protocol with devices: contracts/osp-v1.md.
//
// One running program serves one database: nonces, used request numbers, speed limits and the locks
// around half-received packages are kept in its memory.
package osp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Forms is what this package needs from forms.Service.
type Forms interface {
	Version(t *store.Tx, version string) (store.Form, store.FormVersion, *xform.Schema, error)
	MayFill(t *store.Tx, who authz.Principal, f store.Form) (bool, error)
	ForDevice(t *store.Tx, who authz.Principal, form string) (json.RawMessage, bool, error)
	VisibleTo(t *store.Tx, who authz.Principal) ([]string, error)
	MayReadFile(t *store.Tx, who authz.Principal, sha string) (bool, error)
}

// Records is what this package needs from data.Service.
type Records interface {
	Receive(t *store.Tx, who authz.Principal, in data.Incoming) (data.Outcome, error)
	// ForDevice must say no for records of closed projects. Whether the changes to lists are dealt with is
	// for Lists to say.
	ForDevice(t *store.Tx, who authz.Principal, submission string) (data.DeviceItem, bool, error)
}

// Lists is what this package needs from entities.Service.
type Lists interface {
	VisibleLists(t *store.Tx, who authz.Principal, forms []string) ([]string, error)
	ListForDevice(t *store.Tx, list string) (json.RawMessage, error)
	// RowsForDevice returns the items of rows by the keys that RowsFor gives. An item is nil when this
	// person may not have the row any more, and missing when their devices can never have had it.
	RowsForDevice(t *store.Tx, who authz.Principal, rows []string) (map[string]json.RawMessage, error)
	RowsFor(t *store.Tx, who authz.Principal, lists []string, after string, limit int) ([]string, error)
	// Settled reports whether every change to a shared list in a record has been dealt with: carried out,
	// dropped by a person, or there was none. When its answer changes for a record, somebody has to call
	// store.Tx.RecordChanged.
	Settled(t *store.Tx, submission string) (bool, error)
}

// Server answers /osp/v1.
type Server struct {
	Site    *site.Site
	Forms   Forms
	Records Records
	Lists   Lists
	// TrustProxy takes the visitor's address from X-Forwarded-For. Only for servers behind a proxy, and
	// inside httpapi.API.Handler, which removes that header from requests that no believed proxy brought.
	TrustProxy bool

	mux    *http.ServeMux
	nonces *nonces
	limits *limiter
	locks  *locks
	// start names the present start of the server; see restore.go.
	start atomic.Pointer[string]
	// work limits how many packages are opened and checked at once, which bounds memory. finishTime is how
	// long that may take for one, and pauses holds back those that took longer.
	work       chan struct{}
	finishTime time.Duration
	pauses     *pauses
	// readRecord reads a record against its form.
	readRecord func(*xform.Schema, []byte) (*xform.Record, error)
	// step is called between the steps of storing a package. Tests use it to fail at each of them.
	step func(name string) error
}

// New sets up the protocol. The caller calls Start before the first request, and Clean now and then.
func New(s *site.Site, f Forms, r Records, l Lists) *Server {
	o := &Server{
		Site: s, Forms: f, Records: r, Lists: l,
		mux: http.NewServeMux(), nonces: newNonces(s.Clock), limits: newLimiter(s.Clock), locks: newLocks(),
		work: make(chan struct{}, max(2, runtime.NumCPU())), finishTime: finishTime, pauses: newPauses(s.Clock),
		readRecord: (*xform.Schema).Read,
		step:       func(string) error { return nil },
	}
	o.open("GET /osp/v1/hello", o.hello)
	o.open("GET /osp/v1/site", o.site)
	o.open("POST /osp/v1/enrol", o.enrol)
	o.signed("GET /osp/v1/pull", o.pull, o.pullWipe)
	o.signed("GET /osp/v1/blobs/{sha}", o.blob, nil)
	o.signed("POST /osp/v1/packages", o.packages, o.handIn(o.packages))
	o.signed("PATCH /osp/v1/packages/{package}/blobs/{sha}", o.upload, o.handIn(o.upload))
	o.signed("POST /osp/v1/checkin", o.checkin, o.checkin)
	o.open("/osp/", func(*request) error { return problem{Status: http.StatusNotFound, Code: "not_found"} })
	return o
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// request is one request with what is known about its sender.
type request struct {
	*http.Request
	w  http.ResponseWriter
	ip string
	// Filled for signed requests. known means that the signature is that of device.
	known   bool
	claims  claims
	device  store.Device
	account store.Account
	who     authz.Principal
	// keys are those the server signs with. signer picks the one that counts for this device.
	keys site.SignKeys
	// cut is why the device may only hand in finished work: device_revoked, account_disabled or empty.
	cut string
}

// signer is the key the device trusts. Everything it gets is signed with that one.
func (r *request) signer() *crypto.Signer { return r.keys.For(r.device.SignKID) }

// problem is an error answer (RFC 9457). Code is what the app acts on.
type problem struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	// Have is how much of a file the server holds, when a part was sent for the wrong place.
	Have *int64 `json:"have,omitempty"`
	// retryAfter is in seconds; every 429 and 503 has one.
	retryAfter int
}

func (p problem) Error() string { return p.Code + ": " + p.Detail }

// open declares a route that needs no known device. The handler does its own checks.
func (s *Server) open(pattern string, fn func(*request) error) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, hr *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Obhijatra-Nonce", s.nonces.fresh())
		defer func() {
			if p := recover(); p != nil && p != http.ErrAbortHandler { //nolint:errorlint // sentinel by contract
				s.Site.Log.Error("panic", "path", hr.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				writeProblem(w, problem{Status: http.StatusInternalServerError, Code: "internal"})
			}
		}()
		err := fn(&request{Request: hr, w: w, ip: s.address(hr)})
		if err == nil {
			return
		}
		p := problemFor(err)
		if p.Status == http.StatusInternalServerError && hr.Context().Err() == nil {
			s.Site.Log.Error("sync request failed", "method", hr.Method, "path", hr.URL.Path, "error", err)
		}
		writeProblem(w, p)
	})
}

// signed declares a route for known devices: the request must pass section 2 of the contract. late
// serves devices that were revoked and those of disabled accounts; without it they are refused.
func (s *Server) signed(pattern string, fn, late func(*request) error) {
	s.open(pattern, func(r *request) error {
		err := s.identify(r)
		switch {
		case err != nil:
		case r.cut == "":
			err = fn(r)
		case late != nil:
			err = late(r)
		default:
			err = unauthorised(r.cut)
		}
		if r.known {
			// An app that is still sending would lose the answer if the connection closed now. What it
			// can still send is little: no request may be larger than this.
			_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, maxChunk))
		}
		return err
	})
}

// handIn lets a revoked device, or one of a disabled account, send what was finished before, unless
// the administrator chose to refuse its records too.
func (s *Server) handIn(fn func(*request) error) func(*request) error {
	return func(r *request) error {
		if r.device.RefuseRecords {
			return unauthorised(r.cut)
		}
		return fn(r)
	}
}

func problemFor(err error) problem {
	var p problem
	switch {
	case errors.As(err, &p):
		return p
	case errors.Is(err, store.ErrNotFound):
		return problem{Status: http.StatusNotFound, Code: "not_found"}
	case errors.Is(err, site.ErrFull):
		return errNoRoom
	case errors.Is(err, store.ErrBusy):
		return errBusy
	}
	return problem{Status: http.StatusInternalServerError, Code: "internal"}
}

func writeProblem(w http.ResponseWriter, p problem) {
	p.Title = http.StatusText(p.Status)
	b, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	if p.Status == http.StatusTooManyRequests || p.Status == http.StatusServiceUnavailable {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, p.retryAfter)))
	}
	w.WriteHeader(p.Status)
	_, _ = w.Write(b)
}

func (r *request) reply(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	r.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = r.w.Write(b) // a device that is gone by now asks again
	return nil
}

func (s *Server) hello(r *request) error {
	if !s.limits.take("hello|"+crowd(r.ip), 600, 100) {
		return errTooFast
	}
	keys, err := s.Site.ReadSignKeys(r.Context())
	if err != nil {
		return err
	}
	return r.reply(struct {
		OSP          []int    `json:"osp"`
		Site         string   `json:"site"`
		Name         string   `json:"name"`
		Fingerprints []string `json:"fingerprints"`
		Time         int64    `json:"time"`
		Nonce        string   `json:"nonce"`
	}{[]int{1}, s.Site.ID, s.Site.Settings().Name, keys.Fingerprints(), s.Site.Clock.Ms(), s.nonces.fresh()})
}

// site sends the server's signed description of itself. A device checks it before it shows its code
// to anyone (contract, section 3). That device is new, so it gets the newest key.
func (s *Server) site(r *request) error {
	if !s.limits.take("hello|"+crowd(r.ip), 600, 100) {
		return errTooFast
	}
	keys, err := s.Site.ReadSignKeys(r.Context())
	if err != nil {
		return err
	}
	d, err := s.Site.Descriptor(keys, keys.Current)
	if err != nil {
		return err
	}
	return r.reply(struct {
		Site string `json:"site"`
	}{d})
}
