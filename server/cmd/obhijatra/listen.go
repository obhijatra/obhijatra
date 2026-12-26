// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"context"
	"net"
	"sync"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/people"
)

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

// certificates keeps the certificates that -domain gets, and their private keys, encrypted like
// everything else in the data folder.
type certificates struct {
	files autocert.Cache
	keys  *crypto.Keys
}

func (c certificates) Get(ctx context.Context, name string) ([]byte, error) {
	b, err := c.files.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	if b, err = c.keys.DecryptSecret("certificates|"+name, b); err != nil {
		return nil, autocert.ErrCacheMiss // a new one is free
	}
	return b, nil
}

func (c certificates) Put(ctx context.Context, name string, b []byte) error {
	b, err := c.keys.EncryptSecret("certificates|"+name, b)
	if err != nil {
		return err
	}
	return c.files.Put(ctx, name, b)
}

func (c certificates) Delete(ctx context.Context, name string) error {
	return c.files.Delete(ctx, name)
}
