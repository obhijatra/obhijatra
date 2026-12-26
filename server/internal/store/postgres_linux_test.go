// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// The connections die while a page is in the middle, and its visitor stays. Here it has the only one for
// reading, so everybody else waits for that page to give it back.
//
// Only an administrator can make this computer stop acknowledging what arrives. So the other side takes
// nothing any more instead, and the page asks for more than fits in between: for the system that is the
// same as a question nobody acknowledges, and the same limit ends both.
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
		const length = `SELECT length(?)`
		if err := tx.Row(length, []any{"known from now on, so that the next one is sent at once"}, new(int)); err != nil {
			t.Error(err)
		}
		way.cut()
		return tx.Row(length, []any{strings.Repeat("x", 64<<20)}, new(int))
	})
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the page in the middle: %v", err)
	}
	if err := <-next; err != nil {
		t.Error("the next page:", err)
	}
}
