// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 codes in authenticator apps use HMAC-SHA-1
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

const (
	argonMemory = 19 * 1024 // KiB
	argonPasses = 2
	argonLanes  = 1
)

// maxWaiting is how many passwords may wait for their turn. Beyond that everyone would wait for
// seconds, and the line would grow for as long as somebody keeps sending.
const maxWaiting = 20

// Two hashes at a time keep memory use low on small machines.
var (
	hashing = make(chan struct{}, 2)
	waiting atomic.Int32
)

// ErrBusy means too many passwords are being checked at this moment. It says nothing about the
// password, so it must never count as a wrong one.
var ErrBusy = errors.New("too many passwords are being checked")

// HashPassword returns a self-describing Argon2id hash. It waits for its turn, and gives up with an
// error when ctx ends or with ErrBusy when the line is too long.
func HashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	h := argonHash{memory: argonMemory, passes: argonPasses, lanes: argonLanes, salt: salt}
	sum, err := h.of(ctx, password)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonPasses, argonLanes,
		b64.EncodeToString(salt), b64.EncodeToString(sum)), nil
}

type argonHash struct {
	memory, passes uint32
	lanes          uint8
	salt, sum      []byte
}

func (h argonHash) of(ctx context.Context, password string) ([]byte, error) {
	select {
	case hashing <- struct{}{}:
	default:
		if waiting.Add(1) > maxWaiting {
			waiting.Add(-1)
			return nil, ErrBusy
		}
		var err error
		select {
		case hashing <- struct{}{}:
		case <-ctx.Done():
			err = ctx.Err()
		}
		waiting.Add(-1)
		if err != nil {
			return nil, err
		}
	}
	defer func() { <-hashing }()
	return argon2.IDKey([]byte(norm.NFC.String(password)), h.salt, h.passes, h.memory, h.lanes, 32), nil
}

func parseHash(hash string) (h argonHash, ok bool) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return h, false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &h.memory, &h.passes, &h.lanes); err != nil || h.memory > 1<<20 || h.passes > 16 || h.lanes == 0 {
		return h, false
	}
	var e1, e2 error
	h.salt, e1 = b64.DecodeString(parts[4])
	h.sum, e2 = b64.DecodeString(parts[5])
	return h, errors.Join(e1, e2) == nil
}

// NeedsRehash reports whether hash was made with weaker settings than new ones get.
func NeedsRehash(hash string) bool {
	h, ok := parseHash(hash)
	return !ok || h.memory < argonMemory || h.passes < argonPasses
}

// A hash of nothing in particular, so that unknown people take as long as known ones.
const dummyHash = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// CheckPassword reports whether password matches hash. An empty hash takes the same time and fails.
// An error means that the password was not checked at all: see HashPassword.
func CheckPassword(ctx context.Context, hash, password string) (bool, error) {
	real := hash != ""
	if !real {
		hash = dummyHash
	}
	h, ok := parseHash(hash)
	if !ok {
		return false, nil
	}
	got, err := h.of(ctx, password)
	return err == nil && real && subtle.ConstantTimeCompare(got, h.sum) == 1, err
}

// NewTOTPSecret returns a new secret for an authenticator app.
func NewTOTPSecret() []byte {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// TOTPText returns a secret in the form authenticator apps show.
func TOTPText(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// CheckTOTP checks a six-digit code, allowing one step of 30 seconds either way. Codes from step
// lastStep or earlier are refused, so a code works once. It returns the step to remember.
func CheckTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	step := now.Unix() / 30
	for _, s := range []int64{step, step - 1, step + 1} {
		if s > lastStep && subtle.ConstantTimeCompare([]byte(totp(secret, s)), []byte(code)) == 1 {
			return s, true
		}
	}
	return lastStep, false
}

// TOTPNow returns the code an authenticator app would show.
func TOTPNow(secret []byte, now time.Time) string { return totp(secret, now.Unix()/30) }

func totp(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	h := hmac.New(sha1.New, secret)
	h.Write(msg[:])
	sum := h.Sum(nil)
	at := sum[19] & 15
	v := binary.BigEndian.Uint32(sum[at:at+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}
