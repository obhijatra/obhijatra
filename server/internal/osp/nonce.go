// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/clock"
)

const (
	nonceLife = 10 * time.Minute
	// maxSeen bounds the memory for used request numbers, at roughly 40 bytes each. The speed limit
	// allows one device about 12,000 within the life of a nonce.
	maxSeen = 1_000_000
	// slot is how finely used request numbers are kept by age.
	slot = int64(time.Minute / time.Millisecond)
)

var (
	errNonce = errors.New("nonce is not valid")
	errUsed  = errors.New("request number was used before")
	errFull  = errors.New("too many requests to remember")
)

var b64 = base64.RawURLEncoding.Strict()

// nonces makes and checks nonces without storing them, and remembers which request numbers were used.
//
// The key is random and lives only in memory. After a restart no older nonce is accepted, so
// forgetting the used request numbers then cannot let a request in twice.
type nonces struct {
	clock clock.Clock
	key   []byte
	start time.Time
	// base hides how long the server has been running.
	base int64

	mu sync.Mutex
	// seen holds used request numbers by the minute their nonce was made in.
	seen  map[int64]map[[16]byte]struct{}
	count int
}

func newNonces(c clock.Clock) *nonces {
	b := make([]byte, 40)
	if _, err := rand.Read(b); err != nil {
		panic("no secure random source: " + err.Error())
	}
	return &nonces{clock: c, key: b[:32], start: c(), base: int64(binary.BigEndian.Uint64(b[32:]) >> 24), seen: map[int64]map[[16]byte]struct{}{}}
}

// now runs evenly even when the machine's clock is set: time.Time holds a monotonic reading.
func (n *nonces) now() int64 { return n.base + n.clock().Sub(n.start).Milliseconds() }

func (n *nonces) sum(parts ...[]byte) []byte {
	h := hmac.New(sha256.New, n.key)
	for _, p := range parts {
		_, _ = h.Write(p) // never fails
	}
	return h.Sum(nil)[:16]
}

// fresh returns a new nonce.
func (n *nonces) fresh() string {
	b := binary.BigEndian.AppendUint64(nil, uint64(n.now()))
	return b64.EncodeToString(append(b, n.sum([]byte("nonce"), b)...))
}

// made returns when a nonce was made, or errNonce if it is not ours or too old at the time now.
func (n *nonces) made(nonce string, now int64) (int64, error) {
	b, err := b64.DecodeString(nonce)
	if err != nil || len(b) != 24 || !hmac.Equal(b[8:], n.sum([]byte("nonce"), b[:8])) {
		return 0, errNonce
	}
	at := int64(binary.BigEndian.Uint64(b))
	if age := now - at; age < 0 || age > nonceLife.Milliseconds() {
		return 0, errNonce
	}
	return at, nil
}

// use spends a request number of a device. It can be spent once within the life of its nonce.
func (n *nonces) use(nonce, device, j string) error {
	key := [16]byte(n.sum([]byte("j"), []byte(device), []byte{0}, []byte(j)))
	n.mu.Lock()
	defer n.mu.Unlock()
	// One reading of the clock for both: a number is never forgotten while its nonce still passes.
	now := n.now()
	at, err := n.made(nonce, now)
	if err != nil {
		return err
	}
	n.forget(now)
	s := n.seen[at/slot]
	if _, used := s[key]; used {
		return errUsed
	}
	if n.count >= maxSeen {
		return errFull
	}
	if s == nil {
		s = map[[16]byte]struct{}{}
		n.seen[at/slot] = s
	}
	s[key] = struct{}{}
	n.count++
	return nil
}

// clean frees the memory of expired numbers when no request comes in to do so.
func (n *nonces) clean() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.forget(n.now())
}

// forget drops the numbers whose nonces have all expired.
func (n *nonces) forget(now int64) {
	oldest := (now - nonceLife.Milliseconds()) / slot
	for k, s := range n.seen {
		if k < oldest {
			n.count -= len(s)
			delete(n.seen, k)
		}
	}
}
