// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/osp"
)

var update = flag.Bool("update", false, "write the test vectors in contracts/vectors")

const vectorsDir = "../../../contracts/vectors/"

// vectors writes the test vectors when asked to, and reads them back in any case.
func vectors(t *testing.T, name string, fresh func() any, out any) {
	t.Helper()
	if *update {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.SetIndent("", "  ")
		if err := e.Encode(fresh()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.FromSlash(vectorsDir+name), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readVectors(t, name, out)
}

// readVectors reads test vectors, also those that others write.
func readVectors(t *testing.T, name string, out any) {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(vectorsDir + name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatal(err)
	}
}

type contentVectors struct {
	About string `json:"about"`
	// Sealed is the list of files in the manifest, the same for every vector.
	Sealed []osp.Ref       `json:"sealed"`
	Good   []contentVector `json:"good"`
	Bad    []contentVector `json:"bad"`
}

type contentVector struct {
	Name string `json:"name"`
	// Content is the document as text; Base64 (base64url) is used where the bytes are not text.
	Content string `json:"content,omitempty"`
	Base64  string `json:"content_base64,omitempty"`
	// Instance and Files are what a reader must find in a good one.
	Instance string            `json:"instance,omitempty"`
	Files    []osp.ContentFile `json:"files,omitempty"`
}

func (v contentVector) bytes(t *testing.T) []byte {
	t.Helper()
	if v.Base64 == "" {
		return []byte(v.Content)
	}
	b, err := base64.RawURLEncoding.DecodeString(v.Base64)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func makeContentVectors() contentVectors {
	const xml = `<data id="visit" version="1"><name>Rina</name></data>`
	plain, blobA, blobB := crypto.Hex([]byte("plain")), crypto.Hex([]byte("sealed a")), crypto.Hex([]byte("sealed b"))
	file := func(change ...string) string {
		f := `{"name":"1.jpg","type":"image/jpeg","size":900,"sha256":"` + plain + `","blob":"` + blobA + `"}`
		return strings.NewReplacer(change...).Replace(f)
	}
	doc := func(files ...string) string {
		return `{"format":"obhijatra-content/1","instance":` + quote(xml) + `,"files":[` + strings.Join(files, ",") + `],"client":{"app":"web","version":"0.1.0"}}`
	}
	want := func(name, typ string, size int64, blob string) osp.ContentFile {
		return osp.ContentFile{Name: name, Type: typ, Size: size, SHA: plain, Blob: blob}
	}
	// earlier is a file that an earlier revision of the record brought.
	const instance = "uuid:0197a000-0000-7000-8000-000000000071"
	earlier := func(change ...string) string {
		return strings.NewReplacer(change...).Replace(`{"name":"0.jpg","type":"image/jpeg","size":900,"sha256":"` + plain + `","from":"` + instance + `"}`)
	}
	wantEarlier := osp.ContentFile{Name: "0.jpg", Type: "image/jpeg", Size: 900, SHA: plain, From: instance}
	bn := "\u099b\u09ac\u09bf \u09e7.jpg"
	return contentVectors{
		About:  "The plain content of a package: documents every reader must accept or refuse. contracts/crypto-v1.md, section 3.",
		Sealed: []osp.Ref{{SHA: blobA, Size: 2000}, {SHA: blobB, Size: 3000}},
		Good: []contentVector{
			{Name: "no files", Content: doc(), Instance: xml},
			{Name: "two files", Content: doc(file(), file("1.jpg", "2.jpg", blobA, blobB)), Instance: xml,
				Files: []osp.ContentFile{want("1.jpg", "image/jpeg", 900, blobA), want("2.jpg", "image/jpeg", 900, blobB)}},
			{Name: "Bangla file name", Content: doc(file("1.jpg", bn)), Instance: xml, Files: []osp.ContentFile{want(bn, "image/jpeg", 900, blobA)}},
			{Name: "file name of 200 characters", Content: doc(file("1.jpg", strings.Repeat("\u0995", 200))), Instance: xml,
				Files: []osp.ContentFile{want(strings.Repeat("\u0995", 200), "image/jpeg", 900, blobA)}},
			{Name: "empty type", Content: doc(file("image/jpeg", "")), Instance: xml, Files: []osp.ContentFile{want("1.jpg", "application/octet-stream", 900, blobA)}},
			{Name: "empty file", Content: doc(file("900", "0")), Instance: xml, Files: []osp.ContentFile{want("1.jpg", "image/jpeg", 0, blobA)}},
			{Name: "file of an earlier revision", Content: doc(earlier()), Instance: xml, Files: []osp.ContentFile{wantEarlier}},
			{Name: "file of an earlier revision and a new one", Content: doc(earlier(), file()), Instance: xml,
				Files: []osp.ContentFile{wantEarlier, want("1.jpg", "image/jpeg", 900, blobA)}},
			{Name: "unknown fields and no client", Content: `{"later":{"a":[1]},"files":[],"instance":` + quote(xml) + `,"format":"obhijatra-content/1"}`, Instance: xml},
			{Name: "spaces and escapes", Content: " {\n\t\"format\" : \"obhijatra-content\\/1\", \"instance\" : \"<a>\\u0995</a>\", \"files\" : [ ] }\n", Instance: "<a>\u0995</a>"},
		},
		Bad: []contentVector{
			{Name: "empty", Content: " "},
			{Name: "not JSON", Content: xml},
			{Name: "a list", Content: "[" + doc() + "]"},
			{Name: "null", Content: "null"},
			{Name: "two documents", Content: doc() + doc()},
			{Name: "cut short", Content: doc()[:60]},
			{Name: "not Unicode", Base64: base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(doc(), "Rina", "\xff\xfe", 1)))},
			{Name: "half a character", Content: strings.Replace(doc(), "Rina", `\ud83d`, 1)},
			{Name: "another format", Content: strings.Replace(doc(), "content/1", "content/2", 1)},
			{Name: "no format", Content: strings.Replace(doc(), `"format":"obhijatra-content/1",`, "", 1)},
			{Name: "field name in capitals", Content: strings.Replace(doc(), `"format"`, `"Format"`, 1)},
			{Name: "field twice", Content: strings.Replace(doc(), `"files":[]`, `"files":[],"files":[]`, 1)},
			{Name: "file field twice", Content: doc(file(`"size":900`, `"size":900,"size":901`))},
			{Name: "no record", Content: strings.Replace(doc(), quote(xml), `""`, 1)},
			{Name: "record is not text", Content: strings.Replace(doc(), quote(xml), `{}`, 1)},
			{Name: "no list of files", Content: strings.Replace(doc(), `"files":[],`, "", 1)},
			{Name: "files is null", Content: strings.Replace(doc(), `"files":[]`, `"files":null`, 1)},
			{Name: "file name twice", Content: doc(file(), file(blobA, blobB))},
			{Name: "file name twice but for capitals", Content: doc(file(), file("1.jpg", "1.JPG", blobA, blobB))},
			{Name: "file without a name", Content: doc(file("1.jpg", ""))},
			{Name: "file name of 201 characters", Content: doc(file("1.jpg", strings.Repeat("a", 201)))},
			{Name: "slash in a file name", Content: doc(file("1.jpg", "a/1.jpg"))},
			{Name: "backslash in a file name", Content: doc(file("1.jpg", `a\\1.jpg`))},
			{Name: "parent folder as a file name", Content: doc(file("1.jpg", ".."))},
			{Name: "hidden file", Content: doc(file("1.jpg", ".htaccess"))},
			{Name: "line break in a file name", Content: doc(file("1.jpg", `1\n.jpg`))},
			{Name: "zero character in a file name", Content: doc(file("1.jpg", `1.jpg\u0000`))},
			{Name: "type is not a media type", Content: doc(file("image/jpeg", "jpeg"))},
			{Name: "header smuggled into a type", Content: doc(file("image/jpeg", `image/jpeg\r\nX: 1`))},
			{Name: "type with parameters", Content: doc(file("image/jpeg", "text/html; charset=utf-8"))},
			{Name: "sealed file is not in the manifest", Content: doc(file(blobA, crypto.Hex([]byte("other"))))},
			{Name: "hash too short", Content: doc(file(plain, plain[:63]))},
			{Name: "hash in capitals", Content: doc(file(plain, strings.ToUpper(plain)))},
			{Name: "negative size", Content: doc(file("900", "-1"))},
			{Name: "size is not a whole number", Content: doc(file("900", "900.5"))},
			{Name: "size is text", Content: doc(file("900", `"900"`))},
			{Name: "file larger than its sealed form", Content: doc(file("900", "2000"))},
			{Name: "neither a sealed file nor an earlier revision", Content: doc(file(`,"blob":"`+blobA+`"`, ""))},
			{Name: "both a sealed file and an earlier revision", Content: doc(earlier(`"from"`, `"blob":"`+blobA+`","from"`))},
			{Name: "earlier revision without a name", Content: doc(earlier(instance, ""))},
			{Name: "file of an earlier revision with the name of a new one", Content: doc(earlier("0.jpg", "1.JPG"), file())},
			{Name: "file of an earlier revision without a hash", Content: doc(earlier(plain, ""))},
		},
	}
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestContentVectors(t *testing.T) {
	var v contentVectors
	vectors(t, "content.json", func() any { return makeContentVectors() }, &v)
	if len(v.Good) < 8 || len(v.Bad) < 15 {
		t.Fatalf("too few vectors: %d good, %d bad", len(v.Good), len(v.Bad))
	}
	for _, g := range v.Good {
		c, err := osp.ParseContent(g.bytes(t), v.Sealed)
		if err != nil {
			t.Errorf("%s: refused: %v", g.Name, err)
		} else if c.Instance != g.Instance || len(c.Files) != len(g.Files) || len(g.Files) > 0 && !reflect.DeepEqual(c.Files, g.Files) {
			t.Errorf("%s: read as %+v", g.Name, c)
		}
	}
	for _, b := range v.Bad {
		if _, err := osp.ParseContent(b.bytes(t), v.Sealed); !errors.Is(err, osp.ErrContent) {
			t.Errorf("%s: %v", b.Name, err)
		}
	}
}

type ageVectors struct {
	About    string `json:"about"`
	Identity string `json:"identity"`
	// Recipient is the public half of Identity.
	Recipient string      `json:"recipient"`
	Good      []ageVector `json:"good"`
	Bad       []ageVector `json:"bad"`
}

// ageVector is a sealed file in base64url. Its plain content is Text, written Times times.
type ageVector struct {
	Name   string `json:"name"`
	Sealed string `json:"sealed"`
	Text   string `json:"text,omitempty"`
	Times  int    `json:"times,omitempty"`
}

func makeAgeVectors(t *testing.T) ageVectors {
	t.Helper()
	key, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	other, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	classic, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	phrase, err := age.NewScryptRecipient("test")
	if err != nil {
		t.Fatal(err)
	}
	phrase.SetWorkFactor(10)
	seal := func(plain string, to ...age.Recipient) []byte {
		var b bytes.Buffer
		w, err := age.Encrypt(&b, to...)
		if err == nil {
			_, err = io.WriteString(w, plain)
		}
		if err == nil {
			err = w.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	b64 := base64.RawURLEncoding.EncodeToString
	good := func(name, text string, times int, to ...age.Recipient) ageVector {
		return ageVector{name, b64(seal(strings.Repeat(text, times), to...)), text, times}
	}
	const chunk = 64 << 10 // the size of the pieces the format seals one by one
	me := key.Recipient()
	small := seal("Test", me)
	// The header ends with a line that starts with "---"; after it come 16 bytes and the pieces.
	body := bytes.Index(small, []byte("\n---")) + 1
	body += bytes.IndexByte(small[body:], '\n') + 1
	changed := func(at int) []byte {
		b := bytes.Clone(small)
		b[at] ^= 1
		return b
	}
	long := seal(strings.Repeat("x", chunk+1), me)
	var text bytes.Buffer
	a := armor.NewWriter(&text)
	if _, err := a.Write(small); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	return ageVectors{
		About:    "Sealed files every platform must open or refuse with this test key, which is used nowhere else. The plain content of a good one is text, written times times. contracts/crypto-v1.md, section 3.",
		Identity: key.String(), Recipient: me.String(),
		Good: []ageVector{
			good("short text", "\u0985\u09ad\u09bf\u09af\u09be\u09a4\u09cd\u09b0\u09be", 1, me),
			good("empty file", "", 0, me),
			good("exactly one piece", "x", chunk, me),
			{"one byte more than one piece", b64(long), "x", chunk + 1},
			good("for this key and another", "Test", 1, other.Recipient(), me),
		},
		Bad: []ageVector{
			{Name: "nothing"},
			{Name: "not sealed", Sealed: b64([]byte("Test"))},
			{Name: "for another key", Sealed: b64(seal("Test", other.Recipient()))},
			{Name: "for a key of the older kind", Sealed: b64(seal("Test", classic.Recipient()))},
			{Name: "for a password", Sealed: b64(seal("Test", phrase))},
			{Name: "as text with a frame", Sealed: b64(text.Bytes())},
			{Name: "later version of the format", Sealed: b64(bytes.Replace(small, []byte("org/v1"), []byte("org/v2"), 1))},
			{Name: "wrapped key changed", Sealed: b64(changed(bytes.IndexByte(small, '>') + 30))},
			{Name: "check of the header changed", Sealed: b64(changed(body - 20))},
			{Name: "first bytes of the content changed", Sealed: b64(changed(body + 3))},
			{Name: "content changed", Sealed: b64(changed(body + 17))},
			{Name: "last byte changed", Sealed: b64(changed(len(small) - 1))},
			{Name: "last byte missing", Sealed: b64(small[:len(small)-1])},
			{Name: "content missing", Sealed: b64(small[:body])},
			{Name: "byte added", Sealed: b64(append(bytes.Clone(small), 0))},
			{Name: "last piece missing", Sealed: b64(long[:len(long)-17])},
		},
	}
}

func TestAgeVectors(t *testing.T) {
	var v ageVectors
	vectors(t, "age.json", func() any { return makeAgeVectors(t) }, &v)
	if len(v.Good) < 5 || len(v.Bad) < 15 {
		t.Fatalf("too few vectors: %d good, %d bad", len(v.Good), len(v.Bad))
	}
	key, err := crypto.ParseSealer(v.Identity)
	if err != nil || key.Recipient() != v.Recipient {
		t.Fatal("the two halves of the key do not fit", err)
	}
	open := func(x ageVector) ([]byte, error) {
		b, err := base64.RawURLEncoding.DecodeString(x.Sealed)
		if err != nil {
			t.Fatal(err)
		}
		src, err := crypto.Open(bytes.NewReader(b), key)
		if err != nil {
			return nil, err
		}
		return io.ReadAll(src)
	}
	for _, g := range v.Good {
		if b, err := open(g); err != nil || string(b) != strings.Repeat(g.Text, g.Times) {
			t.Errorf("%s: %d bytes, %v", g.Name, len(b), err)
		}
	}
	for _, b := range v.Bad {
		if _, err := open(b); err == nil {
			t.Errorf("%s: opened", b.Name)
		}
	}
}

func FuzzContent(f *testing.F) {
	v := makeContentVectors()
	for _, x := range append(v.Good, v.Bad...) {
		f.Add([]byte(x.Content))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := osp.ParseContent(b, v.Sealed)
		if err != nil {
			if !errors.Is(err, osp.ErrContent) {
				t.Fatal(err)
			}
			return
		}
		seen := map[string]bool{}
		for _, x := range c.Files {
			if x.Name == "" || x.Name[0] == '.' || strings.ContainsAny(x.Name, "/\\\x00\n") || strings.ContainsAny(x.Type, "\r\n") || seen[x.Name] ||
				x.Size < 0 || (x.From == "") == (x.Blob == "") || x.Blob != "" && x.Blob != v.Sealed[0].SHA && x.Blob != v.Sealed[1].SHA {
				t.Fatalf("accepted %+v", x)
			}
			seen[x.Name] = true
		}
		// What was accepted can be written and read again without a change.
		again, err := osp.ParseContent([]byte(jsonText(t, c)), v.Sealed)
		if err != nil || !reflect.DeepEqual(c.Files, again.Files) || c.Instance != again.Instance {
			t.Fatalf("%+v became %+v: %v", c, again, err)
		}
	})
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
