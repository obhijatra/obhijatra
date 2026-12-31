// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Only an administrator can cut a network without a word to either side. So this looks at what the system
// was told: how long it waits for a page that listens before it counts it as gone.
func TestPageThatIsGoneIsNoticed(t *testing.T) {
	s, c := testkit.Open(t, "")
	r := newRoom(t, s, c)
	g := r.guest("Karim")
	connected := make(chan net.Conn, 1)
	srv := httptest.NewUnstartedServer(r.svc.Handler())
	srv.Config.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		connected <- c
		return WithConnection(ctx, c)
	}
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	get := func(path string) *http.Response {
		t.Helper()
		q, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/live/v1/s/"+r.session+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("Authorization", "Live "+g.token)
		res, err := srv.Client().Do(q)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatal(res, err)
		}
		return res
	}
	limit := func(on net.Conn) (limit time.Duration) {
		t.Helper()
		raw, err := on.(interface{ NetConn() net.Conn }).NetConn().(syscall.Conn).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		err = raw.Control(func(fd uintptr) {
			const tcpUserTimeout = 0x12
			ms, err := syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout)
			if err != nil {
				t.Error(err)
			}
			limit = time.Duration(ms) * time.Millisecond
		})
		if err != nil {
			t.Fatal(err)
		}
		return limit
	}
	res := get("/state")
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	on := <-connected
	if d := limit(on); d != 0 {
		t.Errorf("before anything listens, the limit is %v", d)
	}
	stream := get("/updates?after=-1")
	defer stream.Body.Close()
	if _, err := io.ReadFull(stream.Body, make([]byte, 10)); err != nil {
		t.Fatal(err)
	}
	if d := limit(on); d != 40*time.Second {
		t.Errorf("a page that listens and is gone counts for %v", d)
	}
}
