// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import "sync"

const (
	loadAll     = 192 << 20
	loadNetwork = 64 << 20
	// A file goes to the disk as it comes and takes little memory, but it holds a connection.
	loadFile = 2 << 20
)

// load bounds how much strangers can make the server hold in memory at one moment, in all and from one network.
type load struct {
	mu   sync.Mutex
	all  int64
	from map[string]int64
}

func newLoad() *load { return &load{from: map[string]int64{}} }

// hold is room for one request. Its owner frees it.
type hold struct {
	l       *load
	network string
	n       int64
}

func (l *load) hold(network string) *hold { return &hold{l: l, network: network} }

// grow makes room for n more bytes, or gives errBusy.
func (h *hold) grow(n int64) error {
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	if h.l.all+n > loadAll || h.l.from[h.network]+n > loadNetwork {
		return errBusy
	}
	h.l.all += n
	h.l.from[h.network] += n
	h.n += n
	return nil
}

func (h *hold) free() {
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	h.l.all -= h.n
	if h.l.from[h.network] -= h.n; h.l.from[h.network] <= 0 {
		delete(h.l.from, h.network)
	}
	h.n = 0
}
