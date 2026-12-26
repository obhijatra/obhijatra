// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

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

// limited accepts at most total connections at once, and at most each from one network, so that a
// single computer cannot use them all up. With each 0 only the total counts: behind a proxy, every
// connection comes from the same address.
func limited(l net.Listener, total, each int) net.Listener {
	return &limitedListener{Listener: l, total: total, each: each, open: map[string]int{}}
}

type limitedListener struct {
	net.Listener
	total, each int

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
		if l.enter(network) {
			return &countedConn{Conn: c, leave: sync.OnceFunc(func() { l.leave(network) })}, nil
		}
		_ = c.Close()
	}
}

func (l *limitedListener) enter(network string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.all >= l.total || l.each > 0 && l.open[network] >= l.each {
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
