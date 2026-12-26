// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// forget makes the connections there are lose everything that is sent, as when a firewall forgot them:
// not even the system on the other side acknowledges it any more. After cut it still does.
func (l *line) forget(t *testing.T) {
	t.Helper()
	nothing := []syscall.SockFilter{*syscall.LsfStmt(syscall.BPF_RET|syscall.BPF_K, 0)}
	for _, c := range l.all() {
		raw, err := c.(*net.TCPConn).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		if gone := raw.Control(func(fd uintptr) { err = syscall.AttachLsf(int(fd), nothing) }); gone != nil || err != nil {
			t.Fatal(gone, err)
		}
	}
}

// The connections die while a page is in the middle, and its visitor stays. Here it has the only one for
// reading, so everybody else waits for that page to give it back.
func TestPageOnAConnectionThatDied(t *testing.T) {
	address := testkit.Postgres(t)
	if address == "" {
		t.Skip("no PostgreSQL to test with")
	}
	way := relay(t, address)
	c := store.Config{URL: way.address, Connections: 3}.WithLimits(time.Minute, 20*time.Second, time.Minute, time.Minute).WithDeadLimit(2 * time.Second)
	d := openStore(t, c)
	soon, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	next := make(chan error, 1)
	err := d.Read(soon, func(tx *store.Tx) error {
		go func() { next <- d.Read(soon, one) }()
		way.forget(t)
		return one(tx)
	})
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the page in the middle: %v", err)
	}
	if err := <-next; err != nil {
		t.Error("the next page:", err)
	}
}
