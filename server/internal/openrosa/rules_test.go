// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// TestDigestAgainstTheStandard uses the numbers of RFC 7616, section 3.9.1. Only the realm is another there, so
// the secret is computed from the standard's own.
func TestDigestAgainstTheStandard(t *testing.T) {
	said := `username="Mufasa", realm="Obhijatra", uri="/dir/index.html", algorithm=MD5, nonce="7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v", nc=00000001, cnonce="f2/wE4q74E6zIJEtWaHKaf5wv/H5QzzpXusqGemxURZJ", qop=auth, response="8ca523f5e9506fed4657c9700eebdbec", opaque="FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"`
	d, ok := parseDigest(said)
	if !ok {
		t.Fatal("not read")
	}
	secret := md5Hex("Mufasa:http-auth@example.org:Circle of Life")
	if !d.right(secret, "GET") || d.right(secret, "POST") || d.right(md5Hex("x"), "GET") {
		t.Errorf("%+v", d)
	}
}

func TestParameters(t *testing.T) {
	for text, want := range map[string]string{
		`a=b`:                     "b",
		`A = "b"`:                 "b",
		`a="b\"c\\d"`:             `b"c\d`,
		`a="b, c=d" , e=f`:        "b, c=d",
		`a=""`:                    "",
		``:                        "!",
		`a`:                       "!",
		`a=`:                      "!",
		`=b`:                      "!",
		`a=b,`:                    "!",
		`a=b c=d`:                 "!",
		`a="b" c=d`:               "!",
		`a="b`:                    "!",
		`a="b\`:                   "!",
		`a=b, a=c`:                "!",
		`a=b, A=c`:                "!",
		`a b=c`:                   "!",
		"a=\x00":                  "!",
		`a=b"c`:                   "!",
		`a=b,,c=d`:                "!",
		strings.Repeat("x", 4000): "!",
	} {
		got, ok := parameters(text)
		if value := got["a"]; !ok && want != "!" || ok && value != want {
			t.Errorf("%q: %q %v, want %q", text, value, ok, want)
		}
	}
}

func FuzzParameters(f *testing.F) {
	f.Add(`username="karim-22aa", realm="Obhijatra", nonce="abc", uri="/openrosa/formList", response="8ca523f5e9506fed4657c9700eebdbec", qop=auth, nc=00000001, cnonce="x"`)
	f.Fuzz(func(t *testing.T, text string) {
		if d, ok := parseDigest(text); ok && (d.username == "" || d.nonce == "" || len(d.response) != 32) {
			t.Errorf("%+v", d)
		}
	})
}

func TestSameAddress(t *testing.T) {
	for signed, want := range map[string]bool{
		"/openrosa/formList?deviceID=a%3Ab&x=1":                         true,
		"/openrosa/formList?x=1&deviceID=a:b":                           true,
		"/openrosa/form%4cist?deviceID=a:b&x=1":                         true,
		"https://survey.example.org/openrosa/formList?deviceID=a:b&x=1": true, // a client that speaks to a proxy
		"/openrosa/formList":                                            false,
		"/openrosa/formList?deviceID=a:b":                               false,
		"/openrosa/formList?deviceID=a:b&x=2":                           false,
		"/openrosa/formlist?deviceID=a:b&x=1":                           false,
		"/openrosa/submission?deviceID=a:b&x=1":                         false,
		"openrosa/formList?deviceID=a:b&x=1":                            false,
		"*":                                                             false,
		"/%zz":                                                          false,
		"":                                                              false,
	} {
		asked, err := url.ParseRequestURI("/openrosa/formList?deviceID=a%3Ab&x=1")
		if err != nil {
			t.Fatal(err)
		}
		if got := sameAddress(signed, asked); got != want {
			t.Errorf("%q: %v", signed, got)
		}
	}
}

func TestNonces(t *testing.T) {
	n, other := nonces{[]byte("one key")}, nonces{[]byte("another key")}
	const now, minute = 1_798_000_000_000, 60_000
	good := n.make(now)
	for name, x := range map[string]struct {
		nonce string
		at    int64
		want  bool
	}{
		"at once":                   {good, now, true},
		"before its time is up":     {good, now + 5*minute - 1, true},
		"when its time is up":       {good, now + 5*minute, false},
		"from a clock that is back": {good, now - 1, false},
		"of another server":         {other.make(now), now, false},
		"another time in it":        {"B" + good[1:], now, false},
		"cut":                       {good[:len(good)-1], now, false},
		"nothing":                   {"", now, false},
		"no base64":                 {strings.Repeat("!", len(good)), now, false},
	} {
		if got := n.good(x.nonce, x.at, 5*time.Minute); got != x.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestNamesAndPasswords(t *testing.T) {
	seen := map[string]bool{}
	count := map[rune]int{}
	for range 2000 {
		p := random(passwordLetters)
		if len(p) != 24 || seen[p] {
			t.Fatalf("%q", p)
		}
		seen[p] = true
		for _, c := range p {
			count[c]++
		}
	}
	for _, c := range letters {
		if mean := 48_000 / len(letters); count[c] < mean*8/10 || count[c] > mean*12/10 {
			t.Errorf("%c came %d times, about %d expected", c, count[c], mean)
		}
	}
	if len(count) != len(letters) || strings.ContainsAny(letters, "il1o0") {
		t.Errorf("%d letters", len(count))
	}
	for person, want := range map[string]string{
		"Rina Das": "rina-", "Élodie": "lodie-", "করিম আলী": "phone-", "A B": "phone-", "": "phone-", "Abdurrahmanibnauf": "abdurrahmani-", "O'Brien": "obrien-", " Rina": "phone-",
	} {
		name := usernameFor(person)
		if !strings.HasPrefix(name, want) || len(name) != len(want)+4 || !maybeUsername(name) {
			t.Errorf("%q: %q", person, name)
		}
	}
}

func TestWhenARecordWasFinished(t *testing.T) {
	const now = 1_798_264_800_000
	field := func(name, kind string, meta bool) *xform.Schema {
		return &xform.Schema{Fields: []xform.Field{{Path: name, Type: kind, Meta: meta}}}
	}
	for name, x := range map[string]struct {
		schema *xform.Schema
		data   map[string]any
		want   int64
	}{
		"end":                           {field("end", "dateTime", true), map[string]any{"end": "2026-12-26T12:00:00.000+06:00"}, now},
		"another name":                  {field("end_time", "dateTime", true), map[string]any{"end_time": "2026-12-26T06:00:00Z"}, now},
		"the phone's clock is ahead":    {field("end", "dateTime", true), map[string]any{"end": "2026-12-26T12:00:00.001+06:00"}, 0},
		"a question that somebody asks": {field("end", "dateTime", false), map[string]any{"end": "2026-12-26T06:00:00Z"}, 0},
		"a text":                        {field("end", "string", true), map[string]any{"end": "2026-12-26T06:00:00Z"}, 0},
		"no answer":                     {field("end", "dateTime", true), map[string]any{}, 0},
		"no time":                       {field("end", "dateTime", true), map[string]any{"end": "noon"}, 0},
		"before there were computers":   {field("end", "dateTime", true), map[string]any{"end": "1066-10-14T09:00:00Z"}, 0},
		"no such question":              {field("name", "string", false), map[string]any{"name": "x"}, 0},
	} {
		if got := endOf(x.schema, &xform.Record{Data: x.data}, now); got != x.want {
			t.Errorf("%s: %d, want %d", name, got, x.want)
		}
	}
}

func TestWhatAnAppSaysAboutItself(t *testing.T) {
	for said, want := range map[string]string{
		" Collect/1 ":              "Collect/1",
		"a\x00b\nc":                "a b c",
		"\xff":                     "",
		strings.Repeat("ক", 300):   strings.Repeat("ক", 200),
		"<script>alert</script>":   "<script>alert</script>", // whoever shows it escapes it
		"\u09aa\u09be\u09a8\u09bf": "\u09aa\u09be\u09a8\u09bf",
	} {
		if got := saidByApp(said); got != want {
			t.Errorf("%q: %q", said, got)
		}
	}
}

// TestPlacesDoNotGetLost: nobody keeps a place who did not get one, or has left.
func TestPlacesDoNotGetLost(t *testing.T) {
	p := newPlaces(2, 1)
	background := context.Background()
	one, err := p.take(background, "a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.take(background, "a", time.Minute); !errors.Is(err, errBusy) {
		t.Errorf("a second place for the same phone: %v", err)
	}
	two, err := p.take(background, "b", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.take(background, "c", time.Millisecond); !errors.Is(err, errBusy) {
		t.Errorf("a third place of two: %v", err)
	}
	gone, leave := context.WithCancel(background)
	leave()
	if _, err := p.take(gone, "c", time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("somebody who has left: %v", err)
	}
	one()
	two()
	if len(p.all) != 0 || len(p.held) != 0 {
		t.Errorf("%d places taken, %v", len(p.all), p.held)
	}
}

// TestAnswersInWords: each is a document that an app can read, in both languages, and says nothing about the
// inside of the server.
func TestAnswersInWords(t *testing.T) {
	refused := &xform.Refusal{Code: "no_instance_id"}
	for _, x := range []struct {
		err  error
		want answer
	}{
		{errClosed, errClosed},
		{errors.Join(errors.New("x"), errClosed), errClosed},
		{store.ErrNotFound, errNothing},
		{site.ErrFull, errFull},
		{store.ErrBusy, errBusy},
		{blob.ErrTooLarge, errTooLarge},
		{refused, errNoID},
		{xform.ErrRecord, errUnreadable},
		{store.ErrText, errUnreadable},
		{errors.New("password abc"), errFault},
	} {
		a := answerFor(x.err)
		if a != x.want {
			t.Errorf("%v: %v", x.err, a)
		}
		for _, bangla := range []bool{true, false} {
			w := httptest.NewRecorder()
			a.write(w, bangla)
			var doc struct {
				XMLName xml.Name `xml:"http://openrosa.org/http/response OpenRosaResponse"`
				Message string   `xml:"http://openrosa.org/http/response message"`
			}
			if err := xml.Unmarshal(w.Body.Bytes(), &doc); err != nil {
				t.Errorf("%v: %v", a, err)
			}
			if want := map[bool]string{true: a.bn + " " + a.en, false: a.en}[bangla]; doc.Message != want || a.bn == "" {
				t.Errorf("%q, want %q", doc.Message, want)
			}
		}
	}
}
