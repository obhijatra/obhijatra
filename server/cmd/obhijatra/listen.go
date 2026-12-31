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
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/people"
)

// webServer sets the limits of one connection. How long bodies and answers may take is in httpapi.
func webServer(h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		ErrorLog:    slog.NewLogLogger(log.Handler(), slog.LevelDebug),
		ConnContext: live.WithConnection,
		// Over HTTP/2 a visitor sends a long header once and then refers to it in one byte, but every
		// request that waits for its answer holds a copy. So what counts is the product of these three.
		// Browsers send what is over the limit when others are done.
		MaxHeaderBytes: 16 << 10, MaxHeaderValueCount: 100,
		HTTP2: &http.HTTP2Config{
			MaxConcurrentStreams: 16, WriteByteTimeout: 2 * time.Minute,
			// This much of all the bodies on a connection may wait to be read. Nobody reads a body that comes
			// with a request for a page, so it stays until the answer has gone. Less would slow uploads
			// down: no more than this is on its way at once, which is 7 Mbit/s if a round trip takes 0.3 s.
			MaxReceiveBufferPerConnection: 256 << 10,
		},
	}
}

// addresses is an option that names computers or networks: "192.0.2.7,10.0.0.0/8".
type addresses []netip.Prefix

func (a *addresses) String() string {
	all := make([]string, len(*a))
	for i, p := range *a {
		all[i] = p.String()
	}
	return strings.Join(all, ",") // as Set reads it
}

func (a *addresses) Set(s string) error {
	if s == "" {
		*a = nil // to take back what was said before
		return nil
	}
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

// sendBuffer is how much of its answers the system holds for one connection. Left alone it takes up to
// 4 MB, and lets the server go on only when a third of that has gone out. On a slow line that takes
// minutes, in which nothing tells a visitor who reads from one who does not.
const sendBuffer = 256 << 10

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
	said time.Time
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
			if t, ok := c.(interface{ SetWriteBuffer(bytes int) error }); ok {
				_ = t.SetWriteBuffer(sendBuffer)
			}
			return &countedConn{Conn: c, leave: sync.OnceFunc(func() { l.leave(network) })}, nil
		}
		_ = c.Close()
	}
}

func (l *limitedListener) enter(network string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.all >= l.total || network != "" && l.open[network] >= l.each {
		// Once a minute, so that nobody can fill the log.
		if now := time.Now(); now.Sub(l.said) > time.Minute {
			l.said = now
			slog.Warn("a visitor was turned away, because too many connections are open. A room full of people behind one address needs more",
				"open", l.all, "most", l.total, "of this address", l.open[network], "most of one address", l.each, "option", "--max-connections")
		}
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

// NetConn is the connection that is counted.
func (c *countedConn) NetConn() net.Conn { return c.Conn }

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
