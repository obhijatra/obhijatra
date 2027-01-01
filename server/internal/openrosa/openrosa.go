// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package openrosa lets other survey apps, such as ODK Collect, fetch forms and send records:
// contracts/openrosa-v1.md.
//
// What such an app sends is neither signed nor sealed, and it shows its password to whoever holds the phone.
// So everything here starts closed, and a phone reaches no more than filling in the forms of one project needs.
package openrosa

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/recent"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Server answers everything below /openrosa.
type Server struct {
	Site    *site.Site
	Forms   forms.Service
	Records data.Service
	Lists   entities.Service
	// TrustProxy takes the visitor's address and whether they came over https from what the proxy in front says.
	// Only for servers behind a proxy, and inside httpapi.API.Handler, which removes those headers from requests
	// that no believed proxy brought.
	TrustProxy bool

	mux    *http.ServeMux
	nonces nonces
	// nobody is checked for a user name that does not exist, so that it takes as long as one that does.
	nobody []byte
	tries  *recent.Map[bucket]
	known  *recent.Map[int64]
	sums   *recent.Map[string]

	// sending limits how many records come in at the same time, in all and for each phone. large limits how
	// many large ones are held in memory, and work how many are read and stored, or lists written, at once.
	sending *places
	large   chan struct{}
	work    chan struct{}
	// patience is how long a request waits for its turn. Apps give up after a minute.
	patience time.Duration
}

const (
	sendingInAll = 64
	// A phone sends one record after the other. But it can begin again before the server has noticed that the
	// connection of the last one is dead.
	sendingEach = 4
	largeAtOnce = 4
)

// New sets up the protocol.
func New(s *site.Site, records data.Service) (*Server, error) {
	nobody, err := s.Keys.EncryptSecret(secretPlace(""), []byte(secretOf("", random(passwordLetters))))
	if err != nil {
		return nil, err
	}
	o := &Server{
		Site: s, Forms: forms.Service{Site: s}, Records: records, Lists: entities.Service{Site: s},
		mux: http.NewServeMux(), nonces: nonces{s.Keys.MAC("openrosa nonce")}, nobody: nobody,
		tries: recent.New[bucket](20_000), known: recent.New[int64](20_000), sums: recent.New[string](20_000),
		sending: newPlaces(sendingInAll, sendingEach), large: make(chan struct{}, largeAtOnce),
		work: make(chan struct{}, max(2, runtime.NumCPU())), patience: 20 * time.Second,
	}
	o.handle("GET "+Path+"/formList", o.formList)
	o.handle("GET "+Path+"/forms/{version}/form.xml", o.form)
	o.handle("GET "+Path+"/forms/{version}/manifest", o.manifest)
	o.handle("GET "+Path+"/forms/{version}/files/{name}", o.file)
	o.handle("GET "+Path+"/forms/{version}/rows/{name}", o.rows)
	o.handle("HEAD "+Path+"/submission", o.welcome)
	o.handle("POST "+Path+"/submission", o.submission)
	o.handle(Path+"/", nil)
	return o, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// request is one request with what is known about its sender.
type request struct {
	*http.Request
	w http.ResponseWriter
	// network is the part of the visitor's address that they cannot change at will.
	network string
	// Filled for everybody who gets as far as a handler.
	app store.SurveyApp
	who authz.Principal
}

// handle declares an address. Nobody gets to fn without a password; a nil fn stands for an address that does
// not exist.
func (s *Server) handle(pattern string, fn func(*request) error) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, hr *http.Request) {
		h := w.Header()
		h.Set("X-OpenRosa-Version", "1.0")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
		settings := s.Site.Settings()
		bangla := len(settings.Languages) > 0 && settings.Languages[0] == "bn"
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler { //nolint:errorlint // sentinel by contract
				panic(p)
			}
			s.Site.Log.Error("panic", "path", hr.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			errFault.write(w, bangla)
		}()
		r := &request{Request: hr, w: w, network: people.Origin{IP: s.visitor(hr)}.Network()}
		var err error
		switch {
		case !settings.Outside.SurveyApps:
			err = errOff
		case fn == nil:
			err = errNothing
		default:
			if err = s.identify(r); err == nil {
				err = fn(r)
			} else if errors.Is(err, errSignIn) && hr.Header.Get("Expect") == "" {
				drain(r) // an app that has to send its record once more should hear why
			}
		}
		if err == nil || hr.Context().Err() != nil {
			return
		}
		a := answerFor(err)
		if a.status == http.StatusInternalServerError {
			s.Site.Log.Error("a request of another survey app failed", "method", hr.Method, "path", hr.URL.Path, "error", err)
		}
		a.write(w, bangla)
	})
}

// visitor is the network address of whoever sent a request.
func (s *Server) visitor(r *http.Request) string {
	if s.TrustProxy {
		if a, err := netip.ParseAddr(lastOf(r, "X-Forwarded-For")); err == nil {
			return a.String()
		}
	}
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return a.Addr().String()
	}
	return r.RemoteAddr
}

// secure reports whether a request crossed the network encrypted, as httpapi decides it.
func (s *Server) secure(r *http.Request) bool {
	if said := lastOf(r, "X-Forwarded-Proto"); s.TrustProxy && said != "" {
		return said == "https"
	}
	return r.TLS != nil
}

// lastOf returns the last entry of a header that every proxy on the way adds to. Only that one is from our own
// proxy; the ones before can be made up by the visitor.
func lastOf(r *http.Request, header string) string {
	all := strings.Split(strings.Join(r.Header.Values(header), ","), ",")
	return strings.TrimSpace(all[len(all)-1])
}

// address is where this phone reaches the server, for the addresses in an answer. An app sends its password only
// to the computer that it was set up with. So this is the one that it has just used, also where the settings name
// another one: the server may have moved since, and the phone not.
func (s *Server) address(r *request) string {
	own := s.Site.Address()
	if u, err := url.Parse(own); err == nil && own != "" {
		// A proxy may pass on the name without the port that the visitor used, or its own name for the server.
		hidden := s.TrustProxy && (strings.EqualFold(u.Hostname(), r.Host) || isLoopback(r.Host))
		if r.Host == "" || strings.EqualFold(u.Host, r.Host) || hidden {
			return own
		}
	}
	if s.secure(r.Request) {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func isLoopback(host string) bool {
	name := (&url.URL{Host: host}).Hostname()
	a, err := netip.ParseAddr(name)
	return strings.EqualFold(name, "localhost") || err == nil && a.IsLoopback()
}

// turn waits for a place among those who do the same heavy thing, and returns the function that gives it back.
func (s *Server) turn(r *request, places chan struct{}) (leave func(), err error) {
	late := time.NewTimer(s.patience)
	defer late.Stop()
	select {
	case places <- struct{}{}:
		return func() { <-places }, nil
	case <-late.C:
		return nil, errBusy
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
}

// drain reads what an app is still sending, up to the size of an ordinary request. It would lose the answer if the
// connection closed while it sends.
func drain(r *request) { _, _ = io.Copy(io.Discard, io.LimitReader(r.Body, splitAt)) }
