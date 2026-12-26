// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/people"
)

// webServer sets the limits of one connection. How long bodies and answers may take is in httpapi.
func webServer(h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10,
		// Over HTTP/2 every connection carries many requests, and each one that waits takes about 14 kB.
		// Browsers send what is over the limit when others are done.
		HTTP2:    &http.HTTP2Config{MaxConcurrentStreams: 50, WriteByteTimeout: time.Minute},
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
}

// addresses is an option that names computers or networks: "192.0.2.7,10.0.0.0/8".
type addresses []netip.Prefix

func (a *addresses) String() string { return fmt.Sprint(*a) }

func (a *addresses) Set(s string) error {
	for _, x := range strings.Split(s, ",") {
		x = strings.TrimSpace(x)
		p, err := netip.ParsePrefix(x)
		if err != nil {
			var one netip.Addr
			if one, err = netip.ParseAddr(x); err == nil {
				p, err = one.Unmap().Prefix(one.Unmap().BitLen())
			}
		}
		if err != nil {
			return fmt.Errorf("%q is not an address such as 192.0.2.7 or a network such as 192.0.2.0/24", x)
		}
		*a = append(*a, p)
	}
	return nil
}

// limited accepts at most total connections at once, and at most each from one network, so that a
// single computer cannot use them all up. For proxies only the total counts: they bring everybody.
func limited(l net.Listener, total, each int, proxies ...netip.Prefix) net.Listener {
	return &limitedListener{Listener: l, total: total, each: each, proxies: proxies, open: map[string]int{}}
}

type limitedListener struct {
	net.Listener
	total, each int
	proxies     []netip.Prefix

	mu   sync.Mutex
	all  int
	open map[string]int
}

func (l *limitedListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		host, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		network := people.Origin{IP: host}.Network()
		if httpapi.Within(l.proxies, host) {
			network = "" // no limit
		}
		if l.enter(network) {
			return &countedConn{Conn: c, leave: sync.OnceFunc(func() { l.leave(network) })}, nil
		}
		_ = c.Close()
	}
}

func (l *limitedListener) enter(network string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.all >= l.total || network != "" && l.open[network] >= l.each {
		return false
	}
	l.all++
	l.open[network]++
	return true
}

func (l *limitedListener) leave(network string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all--
	if l.open[network]--; l.open[network] == 0 {
		delete(l.open, network)
	}
}

type countedConn struct {
	net.Conn
	leave func()
}

func (c *countedConn) Close() error {
	c.leave()
	return c.Conn.Close()
}

// CloseWrite lets the web server finish an answer before it closes a connection.
func (c *countedConn) CloseWrite() error {
	if w, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return w.CloseWrite()
	}
	return nil
}
