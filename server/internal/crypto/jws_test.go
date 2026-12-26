// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the test vectors in contracts/vectors")

type jwsVectors struct {
	About string      `json:"about"`
	JWK   JWK         `json:"jwk"`
	Kind  string      `json:"kind"`
	Good  []jwsVector `json:"good"`
	Bad   []jwsVector `json:"bad"`
}

type jwsVector struct {
	Name    string          `json:"name"`
	Message string          `json:"message"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

const vectorFile = "../../../contracts/vectors/jws.json"

// signRaw signs any header and payload text, so that tests can make bad messages with good signatures.
func signRaw(t *testing.T, s *Signer, head, body string) string {
	t.Helper()
	signed := b64.EncodeToString([]byte(head)) + "." + b64.EncodeToString([]byte(body))
	sum := sha256.Sum256([]byte(signed))
	r, sv, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	var sig [64]byte
	r.FillBytes(sig[:32])
	sv.FillBytes(sig[32:])
	return signed + "." + b64.EncodeToString(sig[:])
}

func makeVectors(t *testing.T) jwsVectors {
	t.Helper()
	s, err := NewSigner()
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewSigner()
	if err != nil {
		t.Fatal(err)
	}
	head := func(alg, kid, typ string) string {
		return `{"alg":"` + alg + `","kid":"` + kid + `","typ":"` + typ + `"}`
	}
	good := head("ES256", s.kid, "obhijatra-request+jws")
	body := `{"m":"GET","u":"/osp/v1/pull"}`
	ok := signRaw(t, s, good, body)
	parts := strings.Split(ok, ".")
	flip := func(p string) string {
		c := byte('A')
		if p[3] == 'A' {
			c = 'B'
		}
		return p[:3] + string(c) + p[4:]
	}
	fromOther := signRaw(t, other, good, body)
	v := jwsVectors{
		About: "Signed messages every platform must accept or refuse. The key is a test key. contracts/crypto-v1.md, section 2.",
		JWK:   s.jwk, Kind: KindRequest,
		Good: []jwsVector{
			{"plain", ok, json.RawMessage(body)},
			{"header in another order", signRaw(t, s, `{"typ":"obhijatra-request+jws","alg":"ES256","kid":"`+s.kid+`"}`, body), json.RawMessage(body)},
			{"Bangla and spaces in the payload", signRaw(t, s, good, "{ \"name\" : \"\u0985\u09ad\u09bf\u09af\u09be\u09a4\u09cd\u09b0\u09be\" }"), json.RawMessage("{\"name\":\"\u0985\u09ad\u09bf\u09af\u09be\u09a4\u09cd\u09b0\u09be\"}")},
			{"nested payload", signRaw(t, s, good, `{"a":{"x":1},"b":{"x":2},"c":[{"x":1},{"x":1}]}`), json.RawMessage(`{"a":{"x":1},"b":{"x":2},"c":[{"x":1},{"x":1}]}`)},
		},
		Bad: []jwsVector{
			{Name: "empty", Message: ""},
			{Name: "two parts", Message: parts[0] + "." + parts[1]},
			{Name: "four parts", Message: ok + "." + parts[2]},
			{Name: "payload changed", Message: parts[0] + "." + flip(parts[1]) + "." + parts[2]},
			{Name: "signature changed", Message: parts[0] + "." + parts[1] + "." + flip(parts[2])},
			{Name: "signature missing", Message: parts[0] + "." + parts[1] + "."},
			{Name: "signature of zeros", Message: parts[0] + "." + parts[1] + "." + b64.EncodeToString(make([]byte, 64))},
			{Name: "signature too short", Message: parts[0] + "." + parts[1] + "." + parts[2][:80]},
			{Name: "padding", Message: ok + "=="},
			{Name: "line break", Message: parts[0] + ".\n" + parts[1] + "." + parts[2]},
			{Name: "space", Message: " " + ok},
			{Name: "signed by another key under this key's name", Message: fromOther},
			{Name: "another key's name", Message: signRaw(t, other, head("ES256", other.kid, "obhijatra-request+jws"), body)},
			{Name: "alg none", Message: signRaw(t, s, head("none", s.kid, "obhijatra-request+jws"), body)},
			{Name: "alg HS256", Message: signRaw(t, s, head("HS256", s.kid, "obhijatra-request+jws"), body)},
			{Name: "alg in lower case", Message: signRaw(t, s, head("es256", s.kid, "obhijatra-request+jws"), body)},
			{Name: "another kind", Message: signRaw(t, s, head("ES256", s.kid, "obhijatra-receipt+jws"), body)},
			{Name: "typ JWT", Message: signRaw(t, s, head("ES256", s.kid, "JWT"), body)},
			{Name: "no kid", Message: signRaw(t, s, `{"alg":"ES256","typ":"obhijatra-request+jws"}`, body)},
			{Name: "extra header field", Message: signRaw(t, s, `{"alg":"ES256","kid":"`+s.kid+`","typ":"obhijatra-request+jws","crit":"x"}`, body)},
			{Name: "key in the header", Message: signRaw(t, s, `{"alg":"ES256","kid":"`+s.kid+`","typ":"obhijatra-request+jws","jwk":"x"}`, body)},
			{Name: "alg twice", Message: signRaw(t, s, `{"alg":"none","alg":"ES256","kid":"`+s.kid+`","typ":"obhijatra-request+jws"}`, body)},
			{Name: "payload name twice", Message: signRaw(t, s, good, `{"m":"GET","m":"POST"}`)},
			{Name: "nested payload name twice", Message: signRaw(t, s, good, `{"a":{"m":1,"m":2}}`)},
			{Name: "payload is a list", Message: signRaw(t, s, good, `[1]`)},
			{Name: "payload is empty", Message: signRaw(t, s, good, ``)},
			{Name: "two payload objects", Message: signRaw(t, s, good, `{}{}`)},
		},
	}
	return v
}

func TestJWSVectors(t *testing.T) {
	if *update {
		b, err := json.MarshalIndent(makeVectors(t), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.FromSlash(vectorFile), append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(filepath.FromSlash(vectorFile))
	if err != nil {
		t.Fatal(err)
	}
	var v jwsVectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Good) < 4 || len(v.Bad) < 20 {
		t.Fatalf("too few vectors: %d good, %d bad", len(v.Good), len(v.Bad))
	}
	for _, g := range v.Good {
		var got, want any
		if err := Verify(g.Message, v.Kind, v.JWK, &got); err != nil {
			t.Errorf("%s: refused: %v", g.Name, err)
			continue
		}
		if err := json.Unmarshal(g.Payload, &want); err != nil {
			t.Fatal(err)
		}
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		if string(gb) != string(wb) {
			t.Errorf("%s: payload %s, want %s", g.Name, gb, wb)
		}
	}
	for _, bad := range v.Bad {
		var got any
		if err := Verify(bad.Message, v.Kind, v.JWK, &got); err == nil {
			t.Errorf("%s: accepted", bad.Name)
		} else if !errors.Is(err, ErrSignature) {
			t.Errorf("%s: wrong error type: %v", bad.Name, err)
		}
	}
}

func TestSignAndVerify(t *testing.T) {
	s, err := NewSigner()
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Sign(KindReceipt, map[string]any{"v": 1})
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ V int }
	if err := Verify(m, KindReceipt, s.JWK(), &out); err != nil || out.V != 1 {
		t.Fatal(err, out)
	}
	again, err := ParseSigner(s.Secret())
	if err != nil || again.KID() != s.KID() {
		t.Fatal("key does not survive saving", err)
	}
	if err := Verify(m, KindReceipt, JWK{"EC", "P-256", s.jwk.X, s.jwk.X}, &out); err == nil {
		t.Fatal("a key that is not on the curve was used")
	}
}
