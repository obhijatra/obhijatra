// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package crypto implements contracts/crypto-v1.md: signatures, sealing, secrets at rest, passwords.
package crypto

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
)

// ErrSignature covers every way a signed message can be wrong. Callers never tell a sender which.
var ErrSignature = errors.New("signature check failed")

// MaxSigned is the largest signed message accepted, in bytes.
const MaxSigned = 1 << 20

// Message kinds; the JWS typ is "obhijatra-<kind>+jws".
const (
	KindSite     = "site"
	KindEnrol    = "enrol"
	KindEnrolled = "enrolled"
	KindRequest  = "request"
	KindPage     = "page"
	KindPackage  = "package"
	KindReceipt  = "receipt"
	KindNode     = "node"
)

var b64 = base64.RawURLEncoding.Strict()

// JWK is a public P-256 key.
type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// PublicJWK describes a public key.
func PublicJWK(k *ecdsa.PublicKey) JWK {
	raw, err := k.Bytes()
	if err != nil {
		panic("not a P-256 key: " + err.Error())
	}
	return JWK{Kty: "EC", Crv: "P-256", X: b64.EncodeToString(raw[1:33]), Y: b64.EncodeToString(raw[33:65])}
}

// Key checks the JWK and returns the key. Points that are not on the curve are refused.
func (j JWK) Key() (*ecdsa.PublicKey, error) {
	if j.Kty != "EC" || j.Crv != "P-256" {
		return nil, errors.New("only P-256 keys are supported")
	}
	x, errX := b64.DecodeString(j.X)
	y, errY := b64.DecodeString(j.Y)
	// 32 bytes are exactly 43 characters. The decoder skips line breaks, and with one the same key
	// would have a second thumbprint.
	if errX != nil || errY != nil || len(j.X) != 43 || len(j.Y) != 43 {
		return nil, errors.New("malformed key")
	}
	raw := append(append([]byte{4}, x...), y...)
	return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
}

// Thumbprint is the key's ID (RFC 7638). It means something only for a key that Key accepts.
func (j JWK) Thumbprint() string {
	sum := sha256.Sum256([]byte(`{"crv":"` + j.Crv + `","kty":"` + j.Kty + `","x":"` + j.X + `","y":"` + j.Y + `"}`))
	return b64.EncodeToString(sum[:])
}

// Signer signs messages with one key.
type Signer struct {
	key *ecdsa.PrivateKey
	jwk JWK
	kid string
}

// NewSigner makes a new P-256 key.
func NewSigner() (*Signer, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return signerFor(k), nil
}

// ParseSigner reads a key written by Signer.Secret.
func ParseSigner(secret []byte) (*Signer, error) {
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), secret)
	if err != nil {
		return nil, fmt.Errorf("signing key: %w", err)
	}
	return signerFor(k), nil
}

func signerFor(k *ecdsa.PrivateKey) *Signer {
	jwk := PublicJWK(&k.PublicKey)
	return &Signer{key: k, jwk: jwk, kid: jwk.Thumbprint()}
}

// Secret returns the private key as 32 bytes.
func (s *Signer) Secret() []byte {
	b, err := s.key.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

// JWK returns the public key.
func (s *Signer) JWK() JWK { return s.jwk }

// KID returns the public key's thumbprint.
func (s *Signer) KID() string { return s.kid }

// Sign returns payload as a signed compact message of the given kind.
func (s *Signer) Sign(kind string, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	head := `{"alg":"ES256","kid":"` + s.kid + `","typ":"obhijatra-` + kind + `+jws"}`
	signed := b64.EncodeToString([]byte(head)) + "." + b64.EncodeToString(body)
	sum := sha256.Sum256([]byte(signed))
	r, sv, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	var sig [64]byte
	r.FillBytes(sig[:32])
	sv.FillBytes(sig[32:])
	return signed + "." + b64.EncodeToString(sig[:]), nil
}

// KIDOf returns the key ID a message claims, to look the key up. It proves nothing by itself.
func KIDOf(message, kind string) (string, error) {
	head, _, _, _, err := split(message)
	if err != nil {
		return "", err
	}
	return checkHeader(head, kind)
}

// Verify checks a message of the given kind against a trusted key and decodes its payload into out.
// Names must match exactly, capitals included; names that out does not have are ignored.
func Verify(message, kind string, key JWK, out any) error {
	head, body, sig, signed, err := split(message)
	if err != nil {
		return err
	}
	kid, err := checkHeader(head, kind)
	if err != nil {
		return err
	}
	if kid != key.Thumbprint() {
		return fmt.Errorf("%w: made with another key", ErrSignature)
	}
	pub, err := key.Key()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSignature, err)
	}
	sum := sha256.Sum256([]byte(signed))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, sum[:], r, s) {
		return fmt.Errorf("%w: wrong signature", ErrSignature)
	}
	if err := StrictObject(body); err != nil {
		return fmt.Errorf("%w: %w", ErrSignature, err)
	}
	if err := jsonv2.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%w: payload: %w", ErrSignature, err)
	}
	return nil
}

// MessageHash is the name of a signed message in chains and receipts: the SHA-256, in lower-case hex,
// of its header and payload as sent ("header.payload"). The signature is left out, because anyone can
// change a valid one into another valid one. It does not check the signature.
func MessageHash(message string) (string, error) {
	_, _, _, signed, err := split(message)
	if err != nil {
		return "", err
	}
	return Hex([]byte(signed)), nil
}

func split(message string) (head, body, sig []byte, signed string, err error) {
	if len(message) > MaxSigned {
		return nil, nil, nil, "", fmt.Errorf("%w: too long", ErrSignature)
	}
	parts := strings.Split(message, ".")
	if len(parts) != 3 {
		return nil, nil, nil, "", fmt.Errorf("%w: not three parts", ErrSignature)
	}
	// The strict decoder still skips line breaks, so refuse them here.
	if strings.ContainsAny(message, "\r\n") {
		return nil, nil, nil, "", fmt.Errorf("%w: line breaks", ErrSignature)
	}
	var e1, e2, e3 error
	head, e1 = b64.DecodeString(parts[0])
	body, e2 = b64.DecodeString(parts[1])
	sig, e3 = b64.DecodeString(parts[2])
	if errors.Join(e1, e2, e3) != nil || len(sig) != 64 {
		return nil, nil, nil, "", fmt.Errorf("%w: malformed", ErrSignature)
	}
	return head, body, sig, parts[0] + "." + parts[1], nil
}

func checkHeader(head []byte, kind string) (string, error) {
	if err := StrictObject(head); err != nil {
		return "", fmt.Errorf("%w: header: %w", ErrSignature, err)
	}
	var h map[string]string
	if err := json.Unmarshal(head, &h); err != nil {
		return "", fmt.Errorf("%w: header", ErrSignature)
	}
	if len(h) != 3 || h["alg"] != "ES256" || h["typ"] != "obhijatra-"+kind+"+jws" || h["kid"] == "" {
		return "", fmt.Errorf("%w: header not allowed", ErrSignature)
	}
	return h["kid"], nil
}

// maxLevels is how deep a signed message may nest; the outermost object is the first level.
const maxLevels = 64

// StrictObject checks that b is exactly one JSON object in valid UTF-8, with no name used twice in
// one object and at most 64 levels of nesting.
func StrictObject(b []byte) error {
	d := jsontext.NewDecoder(bytes.NewReader(b)) // refuses repeated names and broken UTF-8 by itself
	if d.PeekKind() != '{' {
		return errors.New("not an object")
	}
	for {
		if _, err := d.ReadToken(); err != nil {
			return err
		}
		if d.StackDepth() > maxLevels {
			return errors.New("nested too deeply")
		}
		if d.StackDepth() == 0 {
			break
		}
	}
	if _, err := d.ReadToken(); !errors.Is(err, io.EOF) {
		return errors.New("text after the object")
	}
	return nil
}

// Hex returns the SHA-256 of b in lower-case hex, the form used in every contract.
func Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Hash64 returns the SHA-256 of b in base64url.
func Hash64(b []byte) string {
	sum := sha256.Sum256(b)
	return b64.EncodeToString(sum[:])
}
