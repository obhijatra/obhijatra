// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"crypto/hmac"
	"crypto/md5" //nolint:gosec // the only hash that these apps know; see docs/security/limits.md
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net/url"
	"reflect"
	"strings"
	"time"
)

// Digest (RFC 7616) lets a phone prove that it has the password without sending it. Of all its choices the
// server takes the one that the apps know: MD5 with qop="auth".

const (
	realm = "Obhijatra"
	// maxAuthorization is far more than any app sends.
	maxAuthorization = 4 << 10
	// nonceTime is how long a nonce is good, and sendingTime how long it is for a request that sends something.
	// An app learns only after its whole request that the nonce was too old, and has to send everything again.
	// So on a slow line every video would cross the network twice.
	nonceTime   = 5 * time.Minute
	sendingTime = 2 * time.Hour
)

func md5Hex(text string) string {
	sum := md5.Sum([]byte(text)) //nolint:gosec // as above
	return hex.EncodeToString(sum[:])
}

// secretOf is what the server keeps of a password: enough to check Digest and Basic with.
func secretOf(username, password string) string {
	return md5Hex(username + ":" + realm + ":" + password)
}

// digest is what an app sends to prove its password.
type digest struct {
	username, nonce, uri, response, cnonce, nc string
}

// right reports whether the proof fits the secret for a request with this method.
func (d digest) right(secret, method string) bool {
	want := md5Hex(strings.Join([]string{secret, d.nonce, d.nc, d.cnonce, "auth", md5Hex(method + ":" + d.uri)}, ":"))
	return hmac.Equal([]byte(want), []byte(d.response))
}

// parseDigest reads what stands after "Digest " and accepts only what section 1 of the contract offers.
func parseDigest(text string) (d digest, ok bool) {
	said, ok := parameters(text)
	if !ok {
		return d, false
	}
	for _, name := range []string{"username", "realm", "nonce", "uri", "response", "cnonce", "nc", "qop"} {
		if said[name] == "" {
			return d, false
		}
	}
	if a, given := said["algorithm"]; given && !strings.EqualFold(a, "MD5") {
		return d, false
	}
	if said["realm"] != realm || !strings.EqualFold(said["qop"], "auth") || said["userhash"] == "true" || !isHex(said["nc"], 8) || !isHex(said["response"], 32) {
		return d, false
	}
	return digest{username: said["username"], nonce: said["nonce"], uri: said["uri"], response: strings.ToLower(said["response"]),
		cnonce: said["cnonce"], nc: said["nc"]}, true
}

func isHex(s string, n int) bool {
	return len(s) == n && strings.Trim(s, "0123456789abcdefABCDEF") == ""
}

// parameters reads name=value pairs with commas between them (RFC 9110, section 11.2). A value may stand in
// quotes. A name that comes twice, or anything else that two programs could read in two ways, is refused.
func parameters(text string) (map[string]string, bool) {
	out := map[string]string{}
	for {
		name, rest, ok := strings.Cut(text, "=")
		name = strings.ToLower(strings.Trim(name, " \t"))
		if !ok || !isToken(name) {
			return nil, false
		}
		if _, twice := out[name]; twice {
			return nil, false
		}
		value, rest, ok := readValue(strings.TrimLeft(rest, " \t"))
		if !ok {
			return nil, false
		}
		out[name] = value
		if rest = strings.TrimLeft(rest, " \t"); rest == "" {
			return out, true
		}
		if rest[0] != ',' {
			return nil, false
		}
		text = rest[1:]
	}
}

// readValue reads a word, or text in quotes in which a backslash stands before what is meant as it is.
func readValue(text string) (value, rest string, ok bool) {
	if !strings.HasPrefix(text, `"`) {
		end := strings.IndexAny(text, " \t,")
		if end < 0 {
			end = len(text)
		}
		return text[:end], text[end:], isToken(text[:end])
	}
	var b strings.Builder
	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '"':
			return b.String(), text[i+1:], true
		case '\\':
			if i++; i == len(text) {
				return "", "", false
			}
		}
		b.WriteByte(text[i])
	}
	return "", "", false
}

func isToken(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return r <= ' ' || r >= 0x7f || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r)
	})
}

// sameAddress reports whether the address that was signed is that of the request. A proxy may write the same
// address in another way, for example a letter as %-code, so what they mean is compared.
func sameAddress(signed string, asked *url.URL) bool {
	u, err := url.ParseRequestURI(signed)
	if err != nil || u.Path != asked.Path {
		return false
	}
	a, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	b, err := url.ParseQuery(asked.RawQuery)
	return err == nil && reflect.DeepEqual(a, b)
}

// nonces makes numbers for Digest that the server knows again without keeping them: each holds the time at
// which it was made and a hash that only this server can make.
type nonces struct{ key []byte }

func (n nonces) hash(at []byte) []byte {
	h := hmac.New(sha256.New, n.key)
	h.Write(at)
	return h.Sum(nil)[:16]
}

func (n nonces) make(now int64) string {
	at := binary.BigEndian.AppendUint64(nil, uint64(now)) //nolint:gosec // read back in the same way
	return base64.RawURLEncoding.EncodeToString(append(at, n.hash(at)...))
}

// good reports whether this server made a nonce, no longer ago than age.
func (n nonces) good(nonce string, now int64, age time.Duration) bool {
	b, err := base64.RawURLEncoding.DecodeString(nonce)
	if err != nil || len(b) != 24 || !hmac.Equal(n.hash(b[:8]), b[8:]) {
		return false
	}
	at := int64(binary.BigEndian.Uint64(b)) //nolint:gosec // as above
	return at <= now && now-at < age.Milliseconds()
}
