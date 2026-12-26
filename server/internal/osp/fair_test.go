// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// One device, by mistake or on purpose, must not keep the server from its work for the others.

// packNames packs a record whose content names one sealed file several times.
func (w *world) packNames(c *osptest.Client, plain []byte, about ...osp.ContentFile) osptest.Package {
	w.t.Helper()
	file, err := crypto.Seal(plain, c.Site.Seal...)
	if err != nil {
		w.t.Fatal(err)
	}
	i, blob := instance(), osp.Ref{SHA: crypto.Hex(file), Size: int64(len(file))}
	doc := osp.Content{Format: "obhijatra-content/1", Instance: visit(i, "Rina"), Files: about}
	for n := range doc.Files {
		doc.Files[n].Name, doc.Files[n].Blob = fmt.Sprintf("photo %d.jpg", n), blob.SHA
	}
	content, err := crypto.Seal([]byte(store.JSON(doc)), c.Site.Seal...)
	if err != nil {
		w.t.Fatal(err)
	}
	p := w.pack(c, w.record("Rina"))
	p.Sealed = map[string][]byte{blob.SHA: file, crypto.Hex(content): content}
	return resign(w.t, c, p, func(m *osp.Manifest) {
		m.Instance, m.Files, m.Content = i, []osp.Ref{blob}, osp.Ref{SHA: crypto.Hex(content), Size: int64(len(content))}
	})
}

func TestOneFileUnderManyNamesIsOpenedOnce(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.device(w.person.ID)
	plain := bytes.Repeat([]byte("x"), 100_000)
	right := osp.ContentFile{Size: int64(len(plain)), SHA: crypto.Hex(plain)}
	opened := 0
	w.osp.SetStep(func(step string) error {
		if step == "file stored" {
			opened++
		}
		return nil
	})
	names := make([]osp.ContentFile, 500)
	for i := range names {
		names[i] = right
	}
	w.push(c, w.packNames(c, plain, names...), "accepted")
	if in := w.records.last.Load(); opened != 1 || len(in.Files) != 500 || in.Files[499].SHA != right.SHA {
		t.Fatalf("opened %d times for %d files", opened, len(in.Files))
	}
	w.push(c, w.packNames(c, plain, right, osp.ContentFile{Size: right.Size, SHA: crypto.Hex([]byte("y"))}), "rejected bad_content")
	w.push(c, w.packNames(c, plain, right, osp.ContentFile{Size: right.Size - 1, SHA: right.SHA}), "rejected bad_content")
}

func TestOneDeviceOpensOnePackageAtATime(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	greedy, other := w.device(w.person.ID), w.device(w.person.ID)
	hold := make(chan struct{})
	var opening atomic.Int32
	w.osp.SetReader(func(s *xform.Schema, xml []byte) (*xform.Record, error) {
		if bytes.Contains(xml, []byte("Slow")) {
			opening.Add(1)
			<-hold
		}
		return readRecord(s, xml)
	})
	var all sync.WaitGroup
	for range max(2, runtime.NumCPU()) + 1 {
		p := w.pack(greedy, w.record("Slow"))
		all.Go(func() {
			if rs, err := greedy.Offer(ctx, true, p); err != nil || rs[0].State != "complete" {
				t.Errorf("%+v %v", rs, err)
			}
		})
	}
	// One that gives up while it waits its turn is told so, and stands in nobody's way.
	brief, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	defer stop()
	if _, err := greedy.Offer(brief, true, w.pack(greedy, w.record("Slow"))); !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
	soon, end := context.WithTimeout(ctx, 20*time.Second)
	defer end()
	if r, err := other.Push(soon, w.pack(other, w.record("Rina")), 100<<10); err != nil || r.Status != "accepted" {
		t.Errorf("another device waits for the greedy one: %+v %v", r, err)
	}
	if n := opening.Load(); n != 1 {
		t.Errorf("%d packages of one device are being opened", n)
	}
	close(hold)
	all.Wait()
}

func TestPackageThatTakesTooLongWaitsLongerEachTime(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.device(w.person.ID)
	p := w.pack(c, w.record("Rina", photo("a", 9000)))
	sha := p.Files[0].SHA
	w.offer(c, true, p)
	// ask sends the last part, or asks what became of the package, and returns after how long to come back.
	ask := func(offset int64) time.Duration {
		t.Helper()
		_, err := c.Upload(ctx, p.Manifest.Package, sha, offset, p.Sealed[sha][offset:])
		wantCode(t, err, "busy")
		var refused osptest.Problem
		if !errors.As(err, &refused) || refused.Status != http.StatusServiceUnavailable {
			t.Fatal(err)
		}
		after, err := time.ParseDuration(refused.Header.Get("Retry-After") + "s")
		if err != nil {
			t.Fatal(err)
		}
		if r := w.offer(c, false, p); r.State != "failed" || r.Code != "busy" {
			t.Fatalf("%+v", r)
		}
		return after
	}
	w.osp.SetFinishTime(time.Nanosecond)
	if d := ask(0); d != 30*time.Minute {
		t.Fatal(d)
	}
	tries := 0
	w.osp.SetReader(func(s *xform.Schema, xml []byte) (*xform.Record, error) { tries++; return readRecord(s, xml) })
	whole := int64(len(p.Sealed[sha]))
	w.clk.Add(31 * time.Minute)
	if d := ask(whole); d != time.Hour {
		t.Fatal("the second pause is", d)
	}
	w.osp.SetFinishTime(time.Minute)
	w.clk.Add(31 * time.Minute)
	if d := ask(whole); d > 30*time.Minute || tries != 0 {
		t.Fatal("tried again at once:", d, tries)
	}
	// Meanwhile the device's other packages go on.
	w.push(c, w.pack(c, w.record("Karim")), "accepted")
	w.clk.Add(30 * time.Minute)
	w.push(c, p, "accepted")
}

// On a disk that is nearly full nothing more is taken in, so that the database can always write. Devices
// keep what they have, and hear when to come back.
func TestNothingIsTakenInOnAFullDisk(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		early, half := w.pack(c, w.record("Early")), w.pack(c, w.record("Half", photo("a", 50_000)))
		w.push(c, early, "accepted")
		w.offer(c, true, half)
		sha := half.Files[0].SHA
		if _, err := c.Upload(ctx, half.Manifest.Package, sha, 0, half.Sealed[sha][:20_000]); err != nil {
			t.Fatal(err)
		}
		before := w.incoming()

		// until is how often the server may ask before the disk is full.
		until := 0
		w.s.Config.KeepFree, w.s.Free = 1000, func(string) (int64, error) {
			until--
			if until < 0 {
				return 999, nil
			}
			return 1000, nil
		}
		wait := func(err error) {
			t.Helper()
			var p osptest.Problem
			if !errors.As(err, &p) || p.Status != http.StatusServiceUnavailable || p.Code != "busy" || p.Header.Get("Retry-After") != "600" {
				t.Fatal(err)
			}
		}
		late := w.pack(c, w.record("Late"))
		_, err := c.Offer(ctx, true, late)
		wait(err)
		_, err = c.Upload(ctx, half.Manifest.Package, sha, 20_000, half.Sealed[sha][20_000:])
		wait(err)
		if after := w.incoming(); !slices.Equal(after, before) {
			t.Fatal(after)
		}
		// What is here already has its receipt, and the device still hears what is new.
		rs, err := c.Offer(ctx, true, late, early)
		if err != nil || rs[0].State != "failed" || rs[0].Code != "busy" || rs[1].State != "complete" {
			t.Fatalf("%+v %v", rs, err)
		}
		var o osptest.Copy
		w.sync(c, &o)
		if err := c.CheckIn(ctx, map[string]any{"unsent": 2}); err != nil {
			t.Fatal(err)
		}

		// It can also become full while a package is being opened. At some point there was room enough.
		tries := 0
		for ; ; tries++ {
			until = tries
			r, err := c.Push(ctx, half, 100_000)
			if err == nil && r.Status == "accepted" {
				break
			}
			wait(err)
		}
		if tries < 3 { // for both looks at the part, and for the opened file
			t.Fatalf("the server asked only %d times", tries)
		}
		until = 100
		w.push(c, late, "accepted")
		if left := w.incoming(); len(left) != 0 {
			t.Fatal(left)
		}
	})
}

// What a device has begun to send and not finished takes room on the disk, so there is an end to it. The package
// of which most is here does not count: it can always be finished, and does not hold up the others until then.
func TestBytesOfUnfinishedPackages(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, other := w.device(w.person.ID), w.device(w.person.ID)
		begin := func(name, content string) osptest.Package {
			p := w.pack(c, w.record(name, photo(content, 50_000)))
			w.offer(c, true, p)
			return p
		}
		large, second, third := begin("Rina", "a"), begin("Karim", "b"), begin("Mina", "c")
		// holds makes the server think that so much has arrived of a package, in a film beside its photo.
		holds := func(p osptest.Package, n int64) {
			w.exec(`UPDATE package_blobs SET have = 0 WHERE device_id = ? AND package_id = ?`, c.Device, p.Manifest.Package)
			w.exec(`INSERT INTO package_blobs (device_id, package_id, sha256, size, have) VALUES (?, ?, 'film', ?, ?)
				ON CONFLICT (device_id, package_id, sha256) DO UPDATE SET have = excluded.have`, c.Device, p.Manifest.Package, 11<<30, n)
		}
		// send uploads the beginning of the photo and returns the code of the answer.
		send := func(p osptest.Package) string {
			sha := p.Files[0].SHA
			_, err := c.Upload(ctx, p.Manifest.Package, sha, 0, p.Sealed[sha][:10_000])
			var refused osptest.Problem
			if err != nil && !errors.As(err, &refused) {
				t.Fatal(err)
			}
			if refused.Code == "too_many_open" && (refused.Status != http.StatusTooManyRequests || refused.Header.Get("Retry-After") != "600") {
				t.Fatal(err)
			}
			return refused.Code
		}
		is := func(what, got, want string) {
			t.Helper()
			if got != want {
				t.Fatalf("%s: %q, want %q", what, got, want)
			}
		}
		for _, most := range []int64{10 << 30, 1 << 30} { // the second for a device that was cut off
			holds(third, 0)
			holds(large, most+1)
			holds(second, most-9_999)
			is("too much beside the largest", send(third), "too_many_open")
			is("the largest", send(large), "")
			holds(second, most-10_000)
			is("just enough", send(third), "")
			w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, c.Device)
		}
		w.exec(`UPDATE devices SET status = 'active' WHERE id = ?`, c.Device)
		holds(large, 10<<30+1)
		holds(second, 10<<30)
		if r := w.offer(c, true, w.pack(c, w.record("Rina", photo("d", 5000)))); r.State != "failed" || r.Code != "too_many_open" {
			t.Fatalf("%+v", r)
		}
		w.push(other, w.pack(other, w.record("Rina", photo("e", 5000))), "accepted")

		// Behind a long film the other records of a device that was cut off still arrive.
		holds(second, 0)
		w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, c.Device)
		w.push(c, w.pack(c, w.record("Tuli", photo("f", 50_000))), "quarantined device_revoked")
	})
}

// A database that has no turn to give says nothing about the package, which is sent again soon.
func TestPackageThatMeetsABusyDatabase(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		p, q := w.pack(c, w.record("Rina")), w.pack(c, w.record("Karim", photo("a", 5000)))
		w.offer(c, true, q)
		w.osp.SetStep(func(step string) error {
			if step == "received" {
				return fmt.Errorf("wait to write: %w", store.ErrBusy)
			}
			return nil
		})
		if r := w.offer(c, true, p); r.State != "failed" || r.Code != "busy" {
			t.Fatalf("%+v", r)
		}
		sha := q.Files[0].SHA
		_, err := c.Upload(ctx, q.Manifest.Package, sha, 0, q.Sealed[sha])
		var refused osptest.Problem
		if !errors.As(err, &refused) || refused.Status != http.StatusServiceUnavailable || refused.Code != "busy" || refused.Header.Get("Retry-After") != "60" {
			t.Fatal(err)
		}
		w.osp.SetStep(func(string) error { return nil })
		w.push(c, p, "accepted")
		w.push(c, q, "accepted")
	})
}
