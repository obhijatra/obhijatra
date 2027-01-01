// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"context"
	"sync"
	"time"
)

// places lets so many requests send at the same time, in all and for each phone, so that one phone cannot take
// up the places of all others.
type places struct {
	all  chan struct{}
	each int
	mu   sync.Mutex
	held map[string]int
}

func newPlaces(all, each int) *places {
	return &places{all: make(chan struct{}, all), each: each, held: map[string]int{}}
}

// take takes a place for a phone, and returns the function that gives it back. It waits while others have all
// places, but not when the phone has too many itself.
func (p *places) take(ctx context.Context, phone string, patience time.Duration) (leave func(), err error) {
	if !p.count(phone, 1) {
		return nil, errBusy
	}
	late := time.NewTimer(patience)
	defer late.Stop()
	select {
	case p.all <- struct{}{}:
		return func() { <-p.all; p.count(phone, -1) }, nil
	case <-late.C:
		err = errBusy
	case <-ctx.Done():
		err = ctx.Err()
	}
	p.count(phone, -1)
	return nil, err
}

func (p *places) count(phone string, by int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.held[phone] + by
	switch {
	case n > p.each:
		return false
	case n == 0:
		delete(p.held, phone)
	default:
		p.held[phone] = n
	}
	return true
}
