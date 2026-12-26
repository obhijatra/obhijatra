// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func photo(fill string, size int) osptest.File {
	return osptest.File{Name: "photo " + fill + ".jpg", Type: "image/jpeg", Data: []byte(strings.Repeat(fill, size/len(fill)))}
}

// incoming lists what lies in the folder for incoming files.
func (w *world) incoming() []string {
	w.t.Helper()
	fs, err := filepath.Glob(filepath.Join(w.s.Blobs.Incoming(), "*"))
	if err != nil {
		w.t.Fatal(err)
	}
	return fs
}

func (w *world) offer(c *osptest.Client, inline bool, p osptest.Package) osptest.Result {
	w.t.Helper()
	rs, err := c.Offer(ctx, inline, p)
	if err != nil {
		w.t.Fatal(err)
	}
	return rs[0]
}

func (w *world) stored(sha string) []byte {
	w.t.Helper()
	f, err := w.s.Blobs.Open(sha)
	if err != nil {
		w.t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func TestSendRecords(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		small := w.pack(c, w.record("Rina"))
		r := w.push(c, small, "accepted")
		if r.Package != small.Manifest.Package || r.Instance != small.Instance || r.At == 0 {
			t.Fatalf("%+v", r)
		}
		in := w.records.last.Load()
		if in.Form.ID != w.form || in.Version.ID != w.version || in.Account != w.person.ID || in.Device != c.Device || in.Source != "device" ||
			in.Package != r.Package || in.Quarantine != "" || in.Record.Data["name"] != "Rina" || !strings.Contains(string(in.XML), small.Instance) || in.CompletedAt != small.IAT {
			t.Fatalf("%+v", in)
		}

		// With files, in parts, and an empty one.
		photos := []osptest.File{photo("a", 300<<10), photo("b", 70<<10), {Name: "\u099b\u09ac\u09bf.jpg", Type: "", Data: nil}}
		big := w.pack(c, w.record("Karim", photos...))
		w.push(c, big, "accepted")
		in = w.records.last.Load()
		if len(in.Files) != 3 || in.Files[2].Name != "\u099b\u09ac\u09bf.jpg" || in.Files[2].Type != "application/octet-stream" || in.Files[2].Size != 0 {
			t.Fatalf("%+v", in.Files)
		}
		for i, f := range photos {
			if in.Files[i].SHA != crypto.Hex(f.Data) || !bytes.Equal(w.stored(in.Files[i].SHA), f.Data) {
				t.Fatal("a photo was not stored as sent")
			}
		}
		if n := w.count(`SELECT COUNT(*) FROM blobs`); n != 3 {
			t.Fatalf("%d files noted", n)
		}
		if left := w.incoming(); len(left) != 0 {
			t.Fatal("left behind:", left)
		}
		if n := w.count(`SELECT COUNT(*) FROM package_blobs`); n != 0 {
			t.Fatal("notes about files are left")
		}

		// The record is now one of the person's own, and only theirs.
		var o, other osptest.Copy
		w.sync(c, &o)
		w.sync(w.device(w.otherPerson("Mina").ID), &other)
		if first(&o, "submission/") == "" || first(&other, "submission/") != "" {
			t.Fatal("a device got the wrong records")
		}
	})
}

func TestReceiptsAreStable(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		good := w.pack(c, w.record("Rina", photo("a", 1000)))
		w.push(c, good, "accepted")
		bad := w.record("Rina")
		bad.Form = id.New()
		refused := w.pack(c, bad)
		w.push(c, refused, "rejected unknown_form")
		one, err := c.Offer(ctx, false, good, refused)
		if err != nil {
			t.Fatal(err)
		}
		w.clk.Add(time.Hour)
		w.restart()
		c.Base = w.srv.URL
		two, err := c.Offer(ctx, true, good, refused)
		if err != nil {
			t.Fatal(err)
		}
		for i := range one {
			if one[i].State != "complete" || one[i].Receipt == "" || one[i].Receipt != two[i].Receipt {
				t.Fatalf("receipt %d changed", i)
			}
		}
		// Uploading to a finished package gives the receipt too: that answer may have been lost.
		sha := good.Files[0].SHA
		up, err := c.Upload(ctx, good.Manifest.Package, sha, 0, good.Sealed[sha])
		if err != nil || up.State != "complete" || up.Receipt != one[0].Receipt {
			t.Fatalf("%+v %v", up, err)
		}
		if n := w.count(`SELECT COUNT(*) FROM submissions`); n != 1 {
			t.Fatalf("%d records", n)
		}
		// A receipt from the time of an earlier signing key says the same under the present one.
		was, err := crypto.NewSigner()
		if err != nil {
			t.Fatal(err)
		}
		before, err := c.ReadReceipt(good, one[0].Receipt)
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.Split(one[0].Receipt, ".")
		contents, err := b64.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		old, err := was.Sign(crypto.KindReceipt, json.RawMessage(contents))
		if err != nil {
			t.Fatal(err)
		}
		w.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE packages SET receipt = ? WHERE id = ?`, old, good.Manifest.Package)
		})
		if two, err = c.Offer(ctx, true, good); err != nil {
			t.Fatal(err)
		}
		if up, err = c.Upload(ctx, good.Manifest.Package, sha, 0, good.Sealed[sha]); err != nil {
			t.Fatal(err)
		}
		for _, message := range []string{two[0].Receipt, up.Receipt} {
			if now, err := c.ReadReceipt(good, message); err != nil || now != before {
				t.Fatalf("%+v %v", now, err)
			}
		}
		// The same record in a new package is known, and one that differs is not taken.
		again := w.record("Rina")
		again.Instance, again.XML = good.Instance, visit(good.Instance, "Rina")
		w.push(c, w.pack(c, again), "duplicate")
		again.XML = visit(good.Instance, "Someone else")
		w.push(c, w.pack(c, again), "rejected hash_conflict")
	})
}

func TestUploadInParts(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		p := w.pack(c, w.record("Rina", photo("a", 50_000)))
		sha := p.Files[0].SHA
		b := p.Sealed[sha]
		res := w.offer(c, true, p)
		if res.State != "incomplete" || len(res.Missing) != 1 || res.Missing[0].SHA != sha || res.Missing[0].Have != 0 || res.Missing[0].Size != int64(len(b)) {
			t.Fatalf("%+v", res)
		}
		// Asking again changes nothing.
		if again := w.offer(c, false, p); len(again.Missing) != 1 {
			t.Fatalf("%+v", again)
		}
		pkg := p.Manifest.Package
		up, err := c.Upload(ctx, pkg, sha, 0, b[:10_000])
		if err != nil || up.Have != 10_000 || up.State != "incomplete" {
			t.Fatalf("%+v %v", up, err)
		}
		_, err = c.Upload(ctx, pkg, sha, 0, b[:10_000])
		var pr osptest.Problem
		if !errors.As(err, &pr) || pr.Status != 409 || pr.Code != "wrong_offset" || pr.Have != 10_000 {
			t.Fatal(err)
		}
		_, err = c.Upload(ctx, pkg, sha, 20_000, b[20_000:])
		wantCode(t, err, "wrong_offset")
		_, err = c.Upload(ctx, pkg, sha, 10_000, append(bytes.Clone(b[10_000:]), 'x'))
		wantCode(t, err, "too_long")
		_, err = c.Upload(ctx, pkg, sha, -1, b)
		wantCode(t, err, "offset_invalid")
		_, err = c.Upload(ctx, pkg, strings.Repeat("0", 64), 0, b)
		wantCode(t, err, "not_found")
		_, err = c.Upload(ctx, id.New(), sha, 0, b)
		wantCode(t, err, "not_found")
		_, err = c.Upload(ctx, "x", "..%2F..%2Fkeys.json", 0, b)
		wantCode(t, err, "not_found")
		_, err = w.device(w.person.ID).Upload(ctx, pkg, sha, 10_000, b[10_000:])
		wantCode(t, err, "not_found") // the package of another device

		if m := w.offer(c, true, p).Missing; len(m) != 1 || m[0].Have != 10_000 {
			t.Fatalf("%+v", m)
		}
		// Bytes that are not what was signed are thrown away as a whole.
		wrong := bytes.Clone(b[10_000:])
		wrong[5] ^= 1
		if up, err = c.Upload(ctx, pkg, sha, 10_000, wrong); err != nil || up.Have != 0 || up.State != "incomplete" {
			t.Fatalf("%+v %v", up, err)
		}
		// After a restart it goes on where it was.
		if _, err = c.Upload(ctx, pkg, sha, 0, b[:30_000]); err != nil {
			t.Fatal(err)
		}
		w.restart()
		c.Base = w.srv.URL
		if m := w.offer(c, false, p).Missing; len(m) != 1 || m[0].Have != 30_000 {
			t.Fatalf("%+v", m)
		}
		w.push(c, p, "accepted")

		// A device may first ask what is missing before it sends any file.
		q := w.pack(c, w.record("Karim", photo("c", 5000)))
		if m := w.offer(c, false, q).Missing; len(m) != 2 || m[0].SHA != q.Content.SHA {
			t.Fatalf("%+v", m)
		}
		w.push(c, q, "accepted")
	})
}

func TestNothingReadableOnDisk(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.device(w.person.ID)
	const answer = "Jorina Begum of Purbo Para"
	p := w.pack(c, w.record(answer, osptest.File{Name: "note.txt", Type: "text/plain", Data: []byte(strings.Repeat(answer, 5000))}))
	seen := 0
	look := func() {
		seen++
		err := filepath.WalkDir(s.Config.Data, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(path)
			if err == nil && bytes.Contains(b, []byte(answer)) {
				t.Errorf("answers can be read in %s", path)
			}
			return err
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	w.osp.SetStep(func(string) error { look(); return nil })
	w.push(c, p, "accepted")
	look()
	if seen < 5 {
		t.Fatal("too few places looked at")
	}
}

func TestLostParts(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		p := w.pack(c, w.record("Rina", photo("a", 20_000), photo("b", 20_000)))
		pkg, a, b := p.Manifest.Package, p.Files[0].SHA, p.Files[1].SHA
		w.offer(c, true, p)
		if _, err := c.Upload(ctx, pkg, a, 0, p.Sealed[a]); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(w.osp.PartPath(p.Key(), a), 5000); err != nil {
			t.Fatal(err)
		}
		if m := w.offer(c, false, p).Missing; len(m) != 2 || m[0].Have != 0 || m[1].Have != 0 {
			t.Fatalf("%+v", m)
		}
		if _, err := c.Upload(ctx, pkg, a, 0, p.Sealed[a][:9000]); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(w.osp.PartPath(p.Key(), a)); err != nil {
			t.Fatal(err)
		}
		_, err := c.Upload(ctx, pkg, a, 9000, p.Sealed[a][9000:])
		wantCode(t, err, "wrong_offset")
		if _, err := c.Upload(ctx, pkg, a, 0, p.Sealed[a]); err != nil {
			t.Fatal(err)
		}
		// The disk changes bytes after they were checked. That is no reason to refuse the record.
		f, err := os.OpenFile(w.osp.PartPath(p.Key(), a), os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteAt([]byte("damage"), 10_000); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		up, err := c.Upload(ctx, pkg, b, 0, p.Sealed[b])
		if err != nil || up.State != "incomplete" {
			t.Fatalf("%+v %v", up, err)
		}
		if m := w.offer(c, false, p).Missing; len(m) != 1 || m[0].SHA != a {
			t.Fatalf("%+v", m)
		}
		w.push(c, p, "accepted")
	})
}

func TestConcurrentUploads(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		p := w.pack(c, w.record("Rina", photo("a", 60_000), photo("b", 60_000), photo("c", 60_000)))
		w.offer(c, true, p)
		var wg sync.WaitGroup
		var mu sync.Mutex
		receipts := map[string]int{}
		// Three impatient senders push the same files at once.
		for n := range 3 {
			wg.Go(func() {
				for _, f := range p.Files {
					b := p.Sealed[f.SHA]
					at := int64(0)
					for at < f.Size {
						up, err := c.Upload(ctx, p.Manifest.Package, f.SHA, at, b[at:min(f.Size, at+int64(7000+n*1000))])
						var pr osptest.Problem
						switch {
						case errors.As(err, &pr) && pr.Code == "wrong_offset":
							at = pr.Have
							continue
						case osptest.Code(err) == "too_fast":
							time.Sleep(10 * time.Millisecond)
							continue
						case err != nil:
							t.Error(err)
							return
						}
						at = up.Have
						if up.State == "complete" {
							mu.Lock()
							receipts[up.Receipt]++
							mu.Unlock()
							return
						}
					}
				}
			})
		}
		wg.Wait()
		w.push(c, p, "accepted")
		if len(receipts) != 1 {
			t.Fatalf("%d different receipts", len(receipts))
		}
		if n := w.count(`SELECT COUNT(*) FROM submissions`); n != 1 {
			t.Fatalf("%d records", n)
		}
	})
}

// resign changes a package's manifest and signs it again.
func resign(t *testing.T, c *osptest.Client, p osptest.Package, change func(m *osp.Manifest)) osptest.Package {
	t.Helper()
	change(&p.Manifest)
	var err error
	if p.Message, err = c.Record.Sign(crypto.KindPackage, p.Manifest); err != nil {
		t.Fatal(err)
	}
	p.SHA = hashOf(t, p.Message)
	return p
}

func hashOf(t *testing.T, message string) string {
	t.Helper()
	sha, err := crypto.MessageHash(message)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func TestRefusedManifests(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		_, elsewhere := w.addForm(w.project, "other")
		for name, x := range map[string]struct {
			change func(m *osp.Manifest)
			reason string
		}{
			"another site":     {func(m *osp.Manifest) { m.Site = id.New() }, "bad_manifest"},
			"another device":   {func(m *osp.Manifest) { m.Device = id.New() }, "bad_manifest"},
			"another person":   {func(m *osp.Manifest) { m.Account = id.New() }, "bad_manifest"},
			"unknown kind":     {func(m *osp.Manifest) { m.Kind = "x" }, "bad_manifest"},
			"unknown mode":     {func(m *osp.Manifest) { m.Mode = "plain" }, "bad_manifest"},
			"later version":    {func(m *osp.Manifest) { m.V = 2 }, "bad_manifest"},
			"package not a ID": {func(m *osp.Manifest) { m.Package = "../x" }, "bad_manifest"},
			"no number":        {func(m *osp.Manifest) { m.Seq = 0 }, "bad_manifest"},
			"no record ID":     {func(m *osp.Manifest) { m.Instance = "" }, "bad_manifest"},
			"replaces itself":  {func(m *osp.Manifest) { m.Replaces = m.Instance }, "bad_manifest"},
			"bad hash":         {func(m *osp.Manifest) { m.Content.SHA = "x" }, "bad_manifest"},
			"no content":       {func(m *osp.Manifest) { m.Content.Size = 0 }, "bad_manifest"},
			"file twice":       {func(m *osp.Manifest) { m.Files = []osp.Ref{m.Content} }, "bad_manifest"},
			"large content":    {func(m *osp.Manifest) { m.Content.Size = 20<<20 + 1 }, "too_large"},
			"large file":       {func(m *osp.Manifest) { m.Files = []osp.Ref{{SHA: strings.Repeat("0", 64), Size: 500<<20 + 1}} }, "too_large"},
			"many files": {func(m *osp.Manifest) {
				for range 501 {
					m.Files = append(m.Files, osp.Ref{SHA: crypto.Hex([]byte(id.New())), Size: 1})
				}
			}, "too_large"},
			"long list": {func(m *osp.Manifest) {
				for range 3000 {
					m.Files = append(m.Files, osp.Ref{SHA: crypto.Hex([]byte(id.New())), Size: 1})
				}
			}, "too_large"},
			"large together": {func(m *osp.Manifest) {
				for range 21 {
					m.Files = append(m.Files, osp.Ref{SHA: crypto.Hex([]byte(id.New())), Size: 500 << 20})
				}
			}, "too_large"},
			"unknown form":            {func(m *osp.Manifest) { m.Form = id.New() }, "unknown_form"},
			"unknown version":         {func(m *osp.Manifest) { m.Version = id.New() }, "unknown_form"},
			"version of another form": {func(m *osp.Manifest) { m.Version = elsewhere }, "unknown_form"},
		} {
			p := resign(t, c, w.pack(c, w.record("Rina")), x.change)
			r, err := c.Push(ctx, p, 1<<20)
			if err != nil || r.Status != "rejected" || r.Reason != x.reason {
				t.Errorf("%s: %+v %v", name, r, err)
			}
		}
		// Signed with the wrong key, or not at all: refused under its own name, and not stored.
		p := w.pack(c, w.record("Rina"))
		thief := w.stranger()
		q := p
		var err error
		if q.Message, err = thief.Record.Sign(crypto.KindPackage, p.Manifest); err != nil {
			t.Fatal(err)
		}
		q.SHA = hashOf(t, q.Message)
		if r := w.push(c, q, "rejected bad_signature"); r.Package != p.Manifest.Package || r.Instance != "" {
			t.Fatalf("%+v", r)
		}
		// What is no signed message has neither a name nor a hash, and its receipt says so.
		junk := p
		junk.Message = "x"
		var r osptest.Receipt
		if err := crypto.Verify(w.offer(c, true, junk).Receipt, crypto.KindReceipt, c.Site.JWK, &r); err != nil {
			t.Fatal(err)
		}
		if r.Status != "rejected" || r.Reason != "bad_signature" || r.Package != "" || r.Manifest != "" {
			t.Fatalf("%+v", r)
		}
		w.push(c, p, "accepted")

		// A device can use a package ID once.
		taken := resign(t, c, w.pack(c, w.record("Karim")), func(m *osp.Manifest) { m.Package = p.Manifest.Package })
		w.push(c, taken, "rejected hash_conflict")
		w.push(c, p, "accepted")
	})
}

// TestTwoDevicesWithOnePackageID: a package ID counts only together with its device. Nobody can take a
// package's place, or read or end it, by using its ID first.
func TestTwoDevicesWithOnePackageID(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		a, b := w.device(w.person.ID), w.device(w.otherPerson("Mina").ID)
		p := w.pack(a, w.record("Rina", photo("a", 20_000)))
		q := w.pack(b, w.record("Karim", photo("b", 30_000)))
		q = resign(t, b, q, func(m *osp.Manifest) { m.Package = p.Manifest.Package })
		// Even the sealed file can be the same one.
		same := p.Files[0].SHA
		q.Sealed[same] = p.Sealed[same]
		q = resign(t, b, q, func(m *osp.Manifest) { m.Files = append(m.Files, p.Files[0]) })

		w.offer(a, true, p)
		w.offer(b, true, q)
		if up, err := a.Upload(ctx, p.Manifest.Package, same, 0, p.Sealed[same][:9000]); err != nil || up.Have != 9000 {
			t.Fatal(up, err)
		}
		if up, err := b.Upload(ctx, q.Manifest.Package, same, 0, q.Sealed[same][:5000]); err != nil || up.Have != 5000 {
			t.Fatal(up, err)
		}
		if m := w.offer(a, false, p).Missing; len(m) != 1 || m[0].Have != 9000 {
			t.Fatalf("%+v", m)
		}
		// One of the two goes on, and the other is cleaned up without touching it.
		w.clk.Add(20 * 24 * time.Hour)
		if _, err := a.Upload(ctx, p.Manifest.Package, same, 9000, p.Sealed[same][9000:10_000]); err != nil {
			t.Fatal(err)
		}
		w.clk.Add(11 * 24 * time.Hour)
		if err := w.osp.Clean(ctx); err != nil {
			t.Fatal(err)
		}
		if m := w.offer(a, false, p).Missing; len(m) != 1 || m[0].Have != 10_000 {
			t.Fatalf("%+v", m)
		}
		for _, x := range w.offer(b, false, q).Missing {
			if x.Have != 0 {
				t.Fatalf("%+v", x)
			}
		}
		one := w.push(a, p, "accepted")
		if n := w.count(`SELECT COUNT(*) FROM packages WHERE state = 'incomplete'`); n != 1 {
			t.Fatal("the other device's package ended too")
		}
		// The second record is on its way with a file that names nothing in its content.
		if two := w.push(b, q, "rejected bad_content"); two.Device != b.Device || one.Device != a.Device {
			t.Fatal(one, two)
		}
		w.push(b, resign(t, b, w.pack(b, w.record("Karim")), func(m *osp.Manifest) { m.Package = w.pack(a, w.record("X")).Manifest.Package }), "accepted")
	})
}

func TestRefusedContent(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		// sealed makes a package around any plain content document.
		sealed := func(plain string, keys ...string) osptest.Package {
			t.Helper()
			p := w.pack(c, w.record("Rina"))
			b, err := crypto.Seal([]byte(plain), keys...)
			if err != nil {
				t.Fatal(err)
			}
			sha := crypto.Hex(b)
			p.Sealed = map[string][]byte{sha: b}
			return resign(t, c, p, func(m *osp.Manifest) { m.Content = osp.Ref{SHA: sha, Size: int64(len(b))} })
		}
		w.push(c, sealed("not JSON", c.Site.Seal...), "rejected bad_content")
		w.push(c, sealed(`{"format":"obhijatra-content/2","instance":"x","files":[]}`, c.Site.Seal...), "rejected bad_content")
		stranger, err := crypto.NewSealer()
		if err != nil {
			t.Fatal(err)
		}
		w.push(c, sealed(`{}`, stranger.Recipient()), "rejected cannot_open")

		junk := []byte("this was never sealed")
		p := w.pack(c, w.record("Rina"))
		p.Sealed = map[string][]byte{crypto.Hex(junk): junk}
		p = resign(t, c, p, func(m *osp.Manifest) { m.Content = osp.Ref{SHA: crypto.Hex(junk), Size: int64(len(junk))} })
		w.push(c, p, "rejected cannot_open")

		// Files: sealed to someone else, cut short, and not the ones the content names.
		withFile := func(b []byte, about osp.ContentFile) osptest.Package {
			t.Helper()
			sha := crypto.Hex(b)
			about.Name, about.Type, about.Blob = "a.jpg", "image/jpeg", sha
			i := instance()
			doc := osp.Content{Format: "obhijatra-content/1", Instance: visit(i, "Rina"), Files: []osp.ContentFile{about}}
			p := sealed(store.JSON(doc), c.Site.Seal...)
			p.Sealed[sha] = b
			return resign(t, c, p, func(m *osp.Manifest) { m.Instance, m.Files = i, []osp.Ref{{SHA: sha, Size: int64(len(b))}} })
		}
		plain := bytes.Repeat([]byte("x"), 100_000)
		about := osp.ContentFile{Size: int64(len(plain)), SHA: crypto.Hex(plain)}
		good, err := crypto.Seal(plain, c.Site.Seal...)
		if err != nil {
			t.Fatal(err)
		}
		foreign, err := crypto.Seal(plain, stranger.Recipient())
		if err != nil {
			t.Fatal(err)
		}
		before := w.count(`SELECT COUNT(*) FROM blobs`)
		w.push(c, withFile(foreign, about), "rejected cannot_open")
		w.push(c, withFile(good[:len(good)-1000], about), "rejected cannot_open")
		w.push(c, withFile(good, osp.ContentFile{Size: 99_999, SHA: about.SHA}), "rejected bad_content")
		w.push(c, withFile(good, osp.ContentFile{Size: 100_001, SHA: about.SHA}), "rejected bad_content")
		w.push(c, withFile(good, osp.ContentFile{Size: about.Size, SHA: crypto.Hex([]byte("y"))}), "rejected bad_content")
		if n := w.count(`SELECT COUNT(*) FROM blobs`); n != before || len(w.incoming()) != 0 {
			t.Fatal("something of a refused package was kept")
		}
		if _, err := w.s.Blobs.Open(about.SHA); err == nil {
			t.Fatal("a file of a refused package was kept")
		}
		w.push(c, withFile(good, about), "accepted")
	})
}

func TestQuarantine(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		// The record is not the one the manifest names. It is kept with what the manifest says.
		for name, xml := range map[string]string{
			"another record":  visit("uuid:other", "Rina"),
			"another form":    strings.Replace(visit("X", "Rina"), "household", "school", 1),
			"another version": strings.Replace(visit("X", "Rina"), `version="1"`, `version="2"`, 1),
			"not XML":         "Rina",
		} {
			r := w.record("Rina")
			r.XML = strings.Replace(xml, ">X<", ">"+r.Instance+"<", 1)
			w.push(c, w.pack(c, r), "quarantined bad_record")
			in := w.records.last.Load()
			if string(in.XML) != r.XML || in.Record == nil || in.Record.Instance != r.Instance || len(in.Record.Data) != 0 {
				t.Fatalf("%s: %+v", name, in)
			}
		}
		// A correction names the record it replaces, in both places.
		r := w.record("Rina")
		r.Replaces = instance()
		w.push(c, w.pack(c, r), "quarantined bad_record")
		r = w.record("Rina")
		r.Replaces = instance()
		r.XML = strings.Replace(r.XML, "</meta>", "<deprecatedID>"+r.Replaces+"</deprecatedID></meta>", 1)
		w.push(c, w.pack(c, r), "accepted")
		if in := w.records.last.Load(); in.Replaces != r.Replaces {
			t.Fatalf("%+v", in)
		}
	})
}

func TestRightsAtSending(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		waiting := w.pack(c, w.record("Rina", photo("a", 1000)))
		w.offer(c, true, waiting)

		w.exec(`UPDATE forms SET access = 'listed' WHERE id = ?`, w.form)
		w.push(c, waiting, "quarantined access_lost")
		w.exec(`UPDATE forms SET access = 'project' WHERE id = ?`, w.form)
		w.push(c, w.pack(c, w.record("Rina")), "accepted")

		_, owner := testkit.Person(t, w.s, "Rina Das", authz.RoleOwner, "")
		svc := people.Service{Site: w.s}
		var gs []store.Grant
		w.write(func(t *store.Tx) (err error) { gs, err = t.Grants(w.person.ID, 0); return err })
		if err := svc.Take(ctx, owner, gs[0].ID, people.Origin{}); err != nil {
			t.Fatal(err)
		}
		w.push(c, w.pack(c, w.record("Rina")), "quarantined access_lost")

		// Someone who never was in the project cannot fill its quarantine.
		stranger, _ := testkit.Person(t, w.s, "Mina", "collector", testkit.Project(t, w.s, "Schools"))
		d := w.device(stranger.ID)
		w.push(d, w.pack(d, w.record("Mina")), "rejected not_allowed")

		// A role that ran out counts like one that was taken.
		late, _ := testkit.Person(t, w.s, "Karim", "collector", w.project)
		e := w.device(late.ID)
		w.exec(`UPDATE grants SET expires_at = 1 WHERE account_id = ?`, late.ID)
		w.push(e, w.pack(e, w.record("Karim")), "quarantined access_lost")
	})
}

func TestEndToEndEncrypted(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		key, err := crypto.NewSealer()
		if err != nil {
			t.Fatal(err)
		}
		c := w.device(w.person.ID)
		r := w.record("Rina", photo("a", 10_000))
		r.Keys = []string{key.Recipient()}
		w.push(c, w.pack(c, r), "quarantined unexpected_encryption")

		w.exec(`UPDATE forms SET encryption = '{"mode":"e2ee"}' WHERE id = ?`, w.form)
		r = w.record("Rina", photo("a", 10_000))
		r.Keys = []string{key.Recipient()}
		p := w.pack(c, r)
		w.push(c, p, "accepted")
		in := w.records.last.Load()
		if in.Record != nil || in.XML != nil || !bytes.Equal(in.Content, p.Sealed[p.Content.SHA]) || len(in.Files) != 1 || in.Files[0].Name != p.Files[0].SHA {
			t.Fatalf("%+v", in)
		}
		// Whoever has the key can open everything, and find the files by the names in the content.
		open := func(b []byte) []byte {
			t.Helper()
			src, err := crypto.Open(bytes.NewReader(b), key)
			if err != nil {
				t.Fatal(err)
			}
			b, err = io.ReadAll(src)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		doc, err := osp.ParseContent(open(in.Content), p.Files)
		if err != nil || doc.Instance != r.XML {
			t.Fatal(err)
		}
		if got := open(w.stored(doc.Files[0].Blob)); !bytes.Equal(got, r.Files[0].Data) {
			t.Fatal("the photo is not what was sent")
		}
	})
}

func TestBatches(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		good, late := w.pack(c, w.record("Rina")), w.pack(c, w.record("Karim", photo("a", 1000)))
		bad := w.record("X")
		bad.Form = id.New()
		wrong, last := w.pack(c, bad), w.pack(c, w.record("Mina"))
		rs, err := c.Offer(ctx, true, good, late, wrong, last)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []string{"complete", "incomplete", "complete", "complete"} {
			if rs[i].State != want {
				t.Fatalf("package %d is %+v", i, rs[i])
			}
		}
		if n := w.count(`SELECT COUNT(*) FROM submissions`); n != 2 {
			t.Fatalf("%d records", n)
		}

		// One that cannot be stored now does not hold up the others, and works later.
		w.records.fail.Store(true)
		p := w.pack(c, w.record("Rina"))
		rs, err = c.Offer(ctx, true, p, last)
		if err != nil || rs[0].State != "failed" || rs[0].Code != "internal" || rs[0].Receipt != "" || rs[1].State != "complete" {
			t.Fatalf("%+v %v", rs, err)
		}
		w.records.fail.Store(false)
		w.push(c, p, "accepted")

		many := make([]osptest.Package, 51)
		_, err = c.Offer(ctx, false, many...)
		wantCode(t, err, "json_invalid")
		_, err = c.Offer(ctx, false)
		wantCode(t, err, "json_invalid")
	})
}

func TestChain(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		state := func(seq, gaps, breaks int64) {
			t.Helper()
			var d store.Device
			w.write(func(t *store.Tx) (err error) { d, err = t.Device(c.Device); return err })
			if d.ChainSeq != seq || d.ChainGaps != gaps || d.ChainBreaks != breaks {
				t.Fatalf("chain is at %d with %d gaps and %d breaks, want %d, %d, %d", d.ChainSeq, d.ChainGaps, d.ChainBreaks, seq, gaps, breaks)
			}
		}
		var ps []osptest.Package
		for range 5 {
			ps = append(ps, w.pack(c, w.record("Rina")))
		}
		w.push(c, ps[0], "accepted")
		state(1, 0, 0)
		w.push(c, ps[3], "accepted")
		state(4, 2, 0)
		w.push(c, ps[2], "accepted")
		w.push(c, ps[2], "accepted")
		state(4, 1, 0)
		w.push(c, ps[1], "accepted")
		w.push(c, ps[4], "accepted")
		state(5, 0, 0)
		// A copy of the device's data goes on from an older state.
		w.push(c, resign(t, c, w.pack(c, w.record("Rina")), func(m *osp.Manifest) { m.Seq, m.Prev = 5, ps[3].SHA }), "accepted")
		state(5, 0, 1)
		w.push(c, resign(t, c, w.pack(c, w.record("Rina")), func(m *osp.Manifest) { m.Seq, m.Prev = 6, ps[0].SHA }), "accepted")
		state(6, 0, 2)
	})
}

// TestCrashes stops the server at every step of storing a package. Sending again must always end
// in one record with one receipt, and with nothing left behind.
func TestCrashes(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		crash := errors.New("the power went off")
		tried := map[string]bool{}
		for _, inline := range []bool{true, false} {
			for n := 0; ; n++ {
				p := w.pack(c, w.record("Rina", photo("a", 9000), photo("b", 9000)))
				if inline {
					p = w.pack(c, w.record("Rina"))
				}
				records := w.count(`SELECT COUNT(*) FROM submissions`)
				at, name := 0, ""
				w.osp.SetStep(func(step string) error {
					if at++; at == n+1 {
						name = step
						return crash
					}
					return nil
				})
				_, _ = c.Push(ctx, p, 5000) // this one is meant to break off
				w.restart()
				c.Base = w.srv.URL
				r := w.push(c, p, "accepted")
				if r.Instance != p.Instance {
					t.Fatalf("%+v", r)
				}
				if got := w.count(`SELECT COUNT(*) FROM submissions`); got != records+1 {
					t.Fatalf("crash at step %d (%s): %d records instead of 1", n, name, got-records)
				}
				if got := w.count(`SELECT COUNT(*) FROM packages WHERE state = 'incomplete'`); got != 0 {
					t.Fatalf("crash at step %d (%s): the package is not finished", n, name)
				}
				if name == "" { // no crash any more: every step was tried
					break
				}
				tried[name] = true
			}
		}
		for _, step := range []string{"content saved", "part written", "file stored", "unpacked", "received", "settled"} {
			if !tried[step] {
				t.Errorf("no crash at %q", step)
			}
		}
		// What a crash between the last commit and the tidying up leaves goes with the clean-up.
		w.clk.Add(time.Since(w.clk.Now()) + 48*time.Hour)
		if err := w.osp.Clean(ctx); err != nil {
			t.Fatal(err)
		}
		if left := w.incoming(); len(left) != 0 {
			t.Fatal("left behind:", left)
		}
	})
}

func TestPackageLimits(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.device(w.person.ID)
	w.write(func(t *store.Tx) error {
		for range 5000 {
			if _, err := t.Exec(`INSERT INTO packages (id, device_id, account_id, form_id, instance_id, manifest, manifest_sha256, state, created_at, updated_at)
				VALUES (?, ?, ?, ?, 'x', 'x', ?, 'incomplete', 1, 1)`, id.New(), c.Device, w.person.ID, w.form, id.New()); err != nil {
				return err
			}
		}
		return nil
	})
	if r := w.offer(c, true, w.pack(c, w.record("Rina"))); r.State != "failed" || r.Code != "too_many_open" {
		t.Fatalf("%+v", r)
	}
}

func TestLoad(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		var cs []*osptest.Client
		for range 4 {
			cs = append(cs, w.device(w.person.ID))
		}
		st, err := osptest.Load(ctx, cs, 5, func(_ *osptest.Client, n int) osptest.Record {
			return w.record("Rina", photo("a", 1000*(n+1)))
		})
		if err != nil || st.Records != 20 || st.Half == 0 || st.Most < st.Half || st.Total < st.Most {
			t.Fatalf("%+v %v", st, err)
		}
		if n := w.count(`SELECT COUNT(*) FROM submissions`); n != 20 {
			t.Fatalf("%d records", n)
		}
	})
}
