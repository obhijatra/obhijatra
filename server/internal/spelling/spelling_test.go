// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package spelling_test

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"golang.org/x/text/encoding"
	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/spelling"
)

type example struct{ Name, Typed, Kept string }

// examples reads contracts/vectors/spelling.json, which the tests of the website and of the converter read too.
func examples(t *testing.T) (out struct{ Text, XML, GeoJSON []example }) {
	t.Helper()
	b, err := os.ReadFile("../../../contracts/vectors/spelling.json")
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil || len(out.Text) == 0 || len(out.XML) == 0 || len(out.GeoJSON) == 0 {
		t.Fatal("no examples", err)
	}
	return out
}

func TestTextIsKeptInOneForm(t *testing.T) {
	for _, e := range examples(t).Text {
		for _, typed := range []string{e.Typed, e.Kept, norm.NFD.String(e.Typed)} {
			if got := spelling.Kept(typed); got != e.Kept {
				t.Errorf("%s: %+q is kept as %+q, want %+q", e.Name, typed, got, e.Kept)
			}
		}
	}
}

// A file is read in portions, whose ends can lie within a letter or a code.
func TestFilesAreKeptInOneForm(t *testing.T) {
	all := examples(t)
	for kind, c := range map[string]struct {
		read     func(io.Reader) io.Reader
		examples []example
	}{"text": {spelling.Reader, all.Text}, "xml": {spelling.XML, all.XML}, "geojson": {spelling.GeoJSON, all.GeoJSON}} {
		var typed, kept strings.Builder
		for _, e := range c.examples {
			for _, r := range []io.Reader{strings.NewReader(e.Typed), iotest.OneByteReader(strings.NewReader(e.Typed)), strings.NewReader(e.Kept)} {
				if got, err := io.ReadAll(c.read(r)); err != nil || string(got) != e.Kept {
					t.Errorf("%s, %s: %+q, want %+q, %v", kind, e.Name, got, e.Kept, err)
				}
			}
			typed.WriteString(e.Typed)
			kept.WriteString(e.Kept)
		}
		for before := range 13 {
			start := strings.Repeat("ক", 4096/3-20) + strings.Repeat("x", before)
			got, err := io.ReadAll(c.read(strings.NewReader(start + strings.Repeat(typed.String(), 40))))
			if want := start + strings.Repeat(kept.String(), 40); err != nil || string(got) != want {
				t.Errorf("%s after %d bytes: %d bytes, want %d, %v", kind, len(start), len(got), len(want), err)
			}
		}
	}
}

func TestWhatIsNoTextIsRefused(t *testing.T) {
	for _, read := range []func(io.Reader) io.Reader{spelling.Reader, spelling.XML, spelling.GeoJSON} {
		if _, err := io.ReadAll(read(strings.NewReader("ab\xff"))); !errors.Is(err, encoding.ErrInvalidUTF8) {
			t.Error(err)
		}
	}
}
