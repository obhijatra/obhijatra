// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const goodManifest = `{"v":1,"site":"s","package":"01a2b0d2-ce7f-7361-a57c-5cfa134903df","kind":"submission","device":"d","account":"a","seq":41,"prev":"","iat":1798262400000,
	"form":"01a2b0d2-ce7f-7361-a57c-5cfa134903d0","version":"01a2b0d2-ce7f-7361-a57c-5cfa134903d1","instance":"uuid:1","replaces":"uuid:0","mode":"sealed",
	"content":{"sha256":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855","size":4312},
	"files":[{"sha256":"f3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855","size":484211}]}`

func TestGoodManifest(t *testing.T) {
	var m Manifest
	if err := strictJSON([]byte(goodManifest), &m); err != nil {
		t.Fatal(err)
	}
	if err := m.Check(); err != nil {
		t.Fatal(err)
	}
	if bs := m.blobs(); len(bs) != 2 || !bs[0].Content || bs[1].Content || bs[1].Size != 484211 {
		t.Fatalf("%+v", bs)
	}
}

func FuzzManifest(f *testing.F) {
	f.Add([]byte(goodManifest))
	f.Add([]byte(strings.Replace(goodManifest, "5cfa134903df", "../../x/903df", 1)))
	f.Add([]byte(strings.Replace(goodManifest, `"seq":41`, `"seq":-41`, 1)))
	f.Add([]byte(strings.Replace(goodManifest, `"size":484211`, `"size":9223372036854775807`, 1)))
	f.Add([]byte(strings.Replace(goodManifest, `"uuid:1"`, `"uuid:0"`, 1)))
	f.Add([]byte(`{"v":1,"v":1}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		var m Manifest
		if strictJSON(b, &m) != nil {
			return
		}
		if err := m.Check(); err != nil {
			if !errors.Is(err, errManifest) && !errors.Is(err, errTooLarge) {
				t.Fatal(err)
			}
			return
		}
		if !id.Valid(m.Package) || m.Instance == "" || store.CheckIDs(m.Instance) != nil || strings.ContainsAny(m.Instance, "\r\n\x00") {
			t.Fatalf("accepted %+v", m)
		}
		seen, total := map[string]bool{}, int64(0)
		for _, x := range m.blobs() {
			// These two become the name of a file on the server.
			if name := partPrefix + m.Package + "-" + x.SHA; filepath.Base(name) != name || seen[x.SHA] || x.Size < 1 {
				t.Fatalf("accepted %+v", x)
			}
			seen[x.SHA] = true
			total += x.Size
		}
		if total > maxContent+maxFiles*maxFile {
			t.Fatalf("accepted %d bytes", total)
		}
	})
}
