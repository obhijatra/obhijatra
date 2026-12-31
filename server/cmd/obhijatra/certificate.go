// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"crypto/tls"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
)

type getCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error)

// watched notes which certificate browsers get.
type watched struct {
	clock       clock.Clock
	renews      bool
	from, until atomic.Int64

	// With a domain the certificate comes from somebody on the internet, and that can go wrong in many ways.
	domain string
	log    *slog.Logger
	tell   func(trouble string) // keeps it for the command status; "" when it is over
	said   atomic.Int64
}

// sayAgain is how long the log is silent after it said why there is no certificate. Every visitor asks for it.
const sayAgain = 10 * time.Minute

// failed notes why there is no certificate, or that there is one now. Whoever asks for another name gets an error
// too, but that is no trouble.
func (w *watched) failed(name string, err error) {
	if w.domain == "" || !strings.EqualFold(strings.TrimSuffix(name, "."), w.domain) {
		return
	}
	was, now := w.said.Load(), time.Now().UnixMilli()
	switch {
	case err == nil:
		if was != 0 && w.said.CompareAndSwap(was, 0) {
			w.log.Info("the server has its certificate now", "domain", w.domain)
			w.tell("")
		}
	case now-was > sayAgain.Milliseconds() && w.said.CompareAndSwap(was, now):
		w.log.Error("there is no certificate for the domain yet, so nobody can open the website. The domain has to lead to this computer, "+
			"and the ports 80 and 443 have to be open from the internet", "domain", w.domain, "error", err)
		w.tell(err.Error())
	}
}

func (w *watched) watch(get getCertificate) getCertificate {
	return func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		c, err := get(hello)
		if !slices.Contains(hello.SupportedProtos, acme.ALPNProto) {
			w.failed(hello.ServerName, err)
		}
		// The proof that the domain is ours looks like a certificate, but no browser ever gets it.
		if err == nil && c.Leaf != nil && !slices.Contains(hello.SupportedProtos, acme.ALPNProto) {
			w.from.Store(c.Leaf.NotBefore.UnixMilli())
			w.until.Store(c.Leaf.NotAfter.UnixMilli())
		}
		return c, err
	}
}

// about says how things are with the certificate. It is late three weeks before its end, or earlier the shorter it
// counts: one that renews itself has a new one long before.
func (w *watched) about() httpapi.CertificateOut {
	from, until := w.from.Load(), w.until.Load()
	early := min((until-from)/8, (21 * 24 * time.Hour).Milliseconds())
	return httpapi.CertificateOut{Until: until, Renews: w.renews, Late: until != 0 && w.clock.Ms() > until-early}
}

// ownFiles is a certificate that the operator gets from somewhere else. Other programs put a new one in its place
// long before it ends, and nobody then thinks of starting the server again.
type ownFiles struct {
	cert, key string
	log       *slog.Logger

	mu     sync.Mutex
	looked time.Time
	seen   [2]stamp
	now    *tls.Certificate
}

type stamp struct {
	at   time.Time
	size int64
}

func (o *ownFiles) stamps() (s [2]stamp) {
	for i, name := range []string{o.cert, o.key} {
		if st, err := os.Stat(name); err == nil {
			s[i] = stamp{st.ModTime(), st.Size()}
		}
	}
	return s
}

// load reads the files, and keeps what it had if they are not right.
func (o *ownFiles) load() error {
	o.looked, o.seen = time.Now(), o.stamps()
	pair, err := tls.LoadX509KeyPair(o.cert, o.key)
	if err != nil {
		return err
	}
	o.now = &pair
	return nil
}

// certificate is for the web server. It looks at the files once a minute at most.
func (o *ownFiles) certificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if time.Since(o.looked) > lookAgain {
		o.looked = time.Now()
		if o.stamps() != o.seen {
			if err := o.load(); err != nil {
				o.log.Error("the new certificate cannot be used, so the old one stays", "file", o.cert, "error", err)
			} else {
				o.log.Info("the certificate was changed", "file", o.cert, "until", o.now.Leaf.NotAfter)
			}
		}
	}
	return o.now, nil
}

// lookAgain is shorter in tests.
var lookAgain = time.Minute
