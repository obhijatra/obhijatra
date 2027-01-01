// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// signature is the other side's own way to the same result, written out from the definition of HMAC (RFC 2104).
func signature(t *testing.T, secret, id, timestamp, body string) string {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil || len(key) > sha256.BlockSize {
		t.Fatalf("the secret cannot be read: %v", err)
	}
	inner, outer := make([]byte, sha256.BlockSize), make([]byte, sha256.BlockSize)
	copy(inner, key)
	copy(outer, key)
	for i := range inner {
		inner[i] ^= 0x36
		outer[i] ^= 0x5c
	}
	first := sha256.Sum256(append(inner, id+"."+timestamp+"."+body...))
	second := sha256.Sum256(append(outer, first[:]...))
	return "v1," + base64.StdEncoding.EncodeToString(second[:])
}

func TestSignatures(t *testing.T) {
	b, err := os.ReadFile("../../../contracts/vectors/webhooks.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Signatures []struct {
			Name      string
			Secrets   []string
			ID        string
			Timestamp int64
			Body      string
			Signature string
		}
	}
	if err := json.Unmarshal(b, &vectors); err != nil || len(vectors.Signatures) < 2 {
		t.Fatalf("%d vectors: %v", len(vectors.Signatures), err)
	}
	for _, v := range vectors.Signatures {
		var keys []secret
		var again []string
		at := time.Unix(v.Timestamp, 500_000_000)
		for i, text := range v.Secrets {
			key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(text, secretPrefix))
			if err != nil {
				t.Fatal(err)
			}
			k := secret{Key: key}
			if i > 0 {
				k.Until = at.UnixMilli() + 1
			}
			if k.text() != text {
				t.Errorf("%s: written as another secret", v.Name)
			}
			keys = append(keys, k)
			again = append(again, signature(t, text, v.ID, strconv.FormatInt(v.Timestamp, 10), v.Body))
		}
		if got := sign(keys, v.ID, at, []byte(v.Body)); got != v.Signature {
			t.Errorf("%s: %s, want %s", v.Name, got, v.Signature)
		}
		if got := strings.Join(again, " "); got != v.Signature {
			t.Errorf("%s, the other way: %s, want %s", v.Name, got, v.Signature)
		}
		// An old secret ends on time.
		if got := sign(keys, v.ID, at.Add(time.Millisecond), []byte(v.Body)); got != again[0] {
			t.Errorf("%s, later: %s", v.Name, got)
		}
	}
}
