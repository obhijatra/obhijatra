// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"math/big"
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
	Name    string `json:"name"`
	Message string `json:"message"`
	// JWK, if given, is the key to check this message with instead of the one for the whole file.
	JWK     *JWK            `json:"jwk,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

const vectorFile = "../../../contracts/vectors/jws.json"

// signRaw signs any header and payload text, so that tests can make bad messages with good signatures.
func signRaw(t *testing.T, s *Signer, head, body string) string {
	t.Helper()
	return signParts(t, s, b64.EncodeToString([]byte(head)), b64.EncodeToString([]byte(body)))
}

func signParts(t *testing.T, s *Signer, head, body string) string {
	t.Helper()
	signed := head + "." + body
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
	// Sets a bit that stands for nothing at the end of base64url text. Lenient decoders skip it.
	spare := func(p string) string {
		const digits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		if len(p)%4 == 0 {
			t.Fatal("this text has no spare bits")
		}
		return p[:len(p)-1] + string(digits[strings.IndexByte(digits, p[len(p)-1])|1])
	}
	payload := b64.EncodeToString([]byte(`{"m":"GET","u":"/osp/v1/hello"}`))
	broken := other.jwk
	broken.X = broken.X[:20] + "\n" + broken.X[20:]
	nested := func(levels int) string {
		return strings.Repeat(`{"a":`, levels-1) + "{}" + strings.Repeat("}", levels-1)
	}
	v := jwsVectors{
		About: "Signed messages every platform must accept or refuse. The key is a test key. contracts/crypto-v1.md, section 2.",
		JWK:   s.jwk, Kind: KindRequest,
		Good: []jwsVector{
			{Name: "plain", Message: ok, Payload: json.RawMessage(body)},
			{Name: "header in another order", Message: signRaw(t, s, `{"typ":"obhijatra-request+jws","alg":"ES256","kid":"`+s.kid+`"}`, body), Payload: json.RawMessage(body)},
			{Name: "Bangla and spaces in the payload", Message: signRaw(t, s, good, "{ \"name\" : \"\u0985\u09ad\u09bf\u09af\u09be\u09a4\u09cd\u09b0\u09be\" }"), Payload: json.RawMessage("{\"name\":\"\u0985\u09ad\u09bf\u09af\u09be\u09a4\u09cd\u09b0\u09be\"}")},
			{Name: "nested payload", Message: signRaw(t, s, good, `{"a":{"x":1},"b":{"x":2},"c":[{"x":1},{"x":1}]}`), Payload: json.RawMessage(`{"a":{"x":1},"b":{"x":2},"c":[{"x":1},{"x":1}]}`)},
			{Name: "64 levels", Message: signRaw(t, s, good, nested(64)), Payload: json.RawMessage(nested(64))},
			{Name: "names that differ only in capitals are different names", Message: signRaw(t, s, good, `{"m":"GET","u":"/osp/v1/pull","M":"POST","U":"/"}`), Payload: json.RawMessage(`{"m":"GET","u":"/osp/v1/pull","M":"POST","U":"/"}`)},
			{Name: "a name in capitals is not the known one", Message: signRaw(t, s, good, `{"M":"POST","u":"/osp/v1/pull"}`), Payload: json.RawMessage(`{"M":"POST","u":"/osp/v1/pull"}`)},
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
			{Name: "spare bits at the end of the signature", Message: parts[0] + "." + parts[1] + "." + spare(parts[2])},
			{Name: "spare bits at the end of the payload", Message: signParts(t, s, parts[0], spare(payload))},
			{Name: "payload is not UTF-8", Message: signRaw(t, s, good, "{\"m\":\"GET\",\"u\":\"/caf\xe9\"}")},
			{Name: "name is not UTF-8", Message: signRaw(t, s, good, "{\"m\":\"GET\",\"caf\xe9\":1}")},
			{Name: "65 levels", Message: signRaw(t, s, good, nested(65))},
			{Name: "65 levels of lists", Message: signRaw(t, s, good, `{"a":`+strings.Repeat("[", 64)+strings.Repeat("]", 64)+`}`)},
			{Name: "line break in the key", JWK: &broken, Message: signRaw(t, other, head("ES256", broken.Thumbprint(), "obhijatra-request+jws"), body)},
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
	if len(v.Good) < 7 || len(v.Bad) < 34 {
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
		// Read the way the server does, into fields with names.
		var fields struct {
			M string `json:"m"`
			U string `json:"u"`
		}
		if err := Verify(g.Message, v.Kind, v.JWK, &fields); err != nil {
			t.Errorf("%s: %v", g.Name, err)
		}
		names := got.(map[string]any)
		if m, _ := names["m"].(string); fields.M != m {
			t.Errorf("%s: m is %q, want %q", g.Name, fields.M, m)
		}
		if u, _ := names["u"].(string); fields.U != u {
			t.Errorf("%s: u is %q, want %q", g.Name, fields.U, u)
		}
	}
	for _, bad := range v.Bad {
		key := v.JWK
		if bad.JWK != nil {
			key = *bad.JWK
		}
		var got any
		if err := Verify(bad.Message, v.Kind, key, &got); err == nil {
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
	var out struct {
		V int `json:"v"`
	}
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

func TestKeysWithRoomForMore(t *testing.T) {
	s, err := NewSigner()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.jwk.Key(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(string) string{
		func(p string) string { return p[:10] + "\n" + p[10:] },
		func(p string) string { return p + "\r\n" },
		func(p string) string { return p + "=" },
		func(p string) string { return "" },
	} {
		x, y := s.jwk, s.jwk
		x.X, y.Y = change(x.X), change(y.Y)
		if _, err := x.Key(); err == nil {
			t.Errorf("x %q was accepted", x.X)
		}
		if _, err := y.Key(); err == nil {
			t.Errorf("y %q was accepted", y.Y)
		}
	}
}

func TestStrictObject(t *testing.T) {
	for _, good := range []string{`{}`, ` {"a":[{"b":1},{"b":1}],"A":null} `, "{\"\u0985\":\"\\ud83d\\ude00\"}"} {
		if err := StrictObject([]byte(good)); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{``, ` `, `null`, `[]`, `"a"`, `{`, `{"a":1`, `{"a":1,}`, `{"a":1}x`, `{"a":1} {}`, `{"a":1,"a":2}`, `{"a":1,"\u0061":2}`,
		`{"a":{"b":[{"c":1,"c":1}]}}`, `{"a":"\ud800"}`, "{\"a\":\"\xff\"}", `{'a':1}`, `{"a":01}`} {
		if err := StrictObject([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestMessageHash(t *testing.T) {
	s, err := NewSigner()
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Sign(KindPackage, map[string]any{"seq": 1})
	if err != nil {
		t.Fatal(err)
	}
	signed := m[:strings.LastIndexByte(m, '.')]
	hash, err := MessageHash(m)
	if err != nil || hash != Hex([]byte(signed)) || len(hash) != 64 || hash != strings.ToLower(hash) {
		t.Fatal(hash, err)
	}
	// Anyone can turn a signature (r, s) into (r, n-s), which is just as valid. The hash must not move.
	sig, err := b64.DecodeString(m[len(signed)+1:])
	if err != nil {
		t.Fatal(err)
	}
	other := new(big.Int).Sub(elliptic.P256().Params().N, new(big.Int).SetBytes(sig[32:]))
	other.FillBytes(sig[32:])
	twin := signed + "." + b64.EncodeToString(sig)
	var out any
	if err := Verify(twin, KindPackage, s.JWK(), &out); err != nil || twin == m {
		t.Fatal("the other signature should be valid too", err)
	}
	if again, err := MessageHash(twin); err != nil || again != hash {
		t.Fatal("the hash changed with the signature", again, err)
	}
	for _, bad := range []string{"", signed, signed + ".", m + "\n", m + "=", "a." + m} {
		if h, err := MessageHash(bad); !errors.Is(err, ErrSignature) || h != "" {
			t.Errorf("%q: %q %v", bad, h, err)
		}
	}
}
