// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osptest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Record is a filled-in form that is ready to be sent.
type Record struct {
	Form     string
	Version  string
	Instance string
	Replaces string
	XML      string
	Files    []File
	// Keys seals the record to these recipients instead of the server (end-to-end encryption).
	Keys []string
}

// File is an attachment of a record. With From, the instance of an earlier revision that brought the
// same file, it is only named and not sent again.
type File struct {
	Name string
	Type string
	Data []byte
	From string
}

// Package is a sealed and signed record.
type Package struct {
	osp.Manifest
	Message string
	// SHA is the hash of the message, which its receipt names.
	SHA string
	// Sealed holds the sealed content and files by hash.
	Sealed map[string][]byte
}

// Key is the name of the package on the server.
func (p Package) Key() store.PackageKey {
	return store.PackageKey{Device: p.Device, ID: p.Manifest.Package}
}

// Pack seals a record, signs its manifest and moves the device's chain on.
func (c *Client) Pack(r Record) (Package, error) {
	mode, keys := "sealed", c.Site.Seal
	if len(r.Keys) > 0 {
		mode, keys = "e2ee", r.Keys
	}
	p := Package{Sealed: map[string][]byte{}, Manifest: osp.Manifest{
		V: 1, Site: c.Site.ID, Package: id.New(), Kind: "submission", Device: c.Device, Account: c.Account, IAT: c.Now(),
		Form: r.Form, Version: r.Version, Instance: r.Instance, Replaces: r.Replaces, Mode: mode, Files: []osp.Ref{},
	}}
	content := osp.Content{Format: "obhijatra-content/1", Instance: r.XML, Files: []osp.ContentFile{}, Client: map[string]any{"app": "test", "version": "0.1.0"}}
	for _, f := range r.Files {
		c := osp.ContentFile{Name: f.Name, Type: f.Type, Size: int64(len(f.Data)), SHA: crypto.Hex(f.Data), From: f.From}
		if f.From == "" {
			ref, err := p.seal(f.Data, keys)
			if err != nil {
				return p, err
			}
			p.Files, c.Blob = append(p.Files, ref), ref.SHA
		}
		content.Files = append(content.Files, c)
	}
	b, err := json.Marshal(content)
	if err != nil {
		return p, err
	}
	if p.Content, err = p.seal(b, keys); err != nil {
		return p, err
	}
	return p, c.Number(&p)
}

func (p *Package) seal(b []byte, keys []string) (osp.Ref, error) {
	sealed, err := crypto.Seal(b, keys...)
	if err != nil {
		return osp.Ref{}, err
	}
	sha := crypto.Hex(sealed)
	p.Sealed[sha] = sealed
	return osp.Ref{SHA: sha, Size: int64(len(sealed))}, nil
}

// Number gives the manifest the next number of the chain and signs it.
func (c *Client) Number(p *Package) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	p.Seq, p.Prev = c.seq, c.prev
	var err error
	if p.Message, err = c.Record.Sign(crypto.KindPackage, p.Manifest); err != nil {
		return err
	}
	if p.SHA, err = crypto.MessageHash(p.Message); err != nil {
		return err
	}
	c.prev = p.SHA
	return nil
}

// Result is the server's answer about one package.
type Result struct {
	Package string    `json:"package"`
	State   string    `json:"state"`
	Receipt string    `json:"receipt"`
	Missing []Missing `json:"missing"`
	Code    string    `json:"code"`
}

// Missing is a file the server still needs.
type Missing struct {
	SHA  string `json:"sha256"`
	Size int64  `json:"size"`
	Have int64  `json:"have"`
}

// Offer sends manifests, with contents up to 512 KiB when inline is set.
func (c *Client) Offer(ctx context.Context, inline bool, ps ...Package) ([]Result, error) {
	type one struct {
		Manifest string `json:"manifest"`
		Content  string `json:"content,omitempty"`
	}
	var in struct {
		Packages []one `json:"packages"`
	}
	for _, p := range ps {
		o := one{Manifest: p.Message}
		if b := p.Sealed[p.Content.SHA]; inline && len(b) <= 512<<10 {
			o.Content = base64.RawURLEncoding.EncodeToString(b)
		}
		in.Packages = append(in.Packages, o)
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	res, err := c.Do(ctx, http.MethodPost, "/osp/v1/packages", b, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Results []Result `json:"results"`
	}
	if err := json.Unmarshal(res.Body, &out); err != nil {
		return nil, err
	}
	if len(out.Results) != len(ps) {
		return nil, fmt.Errorf("%d answers for %d packages", len(out.Results), len(ps))
	}
	return out.Results, nil
}

// Uploaded is the server's answer to a part of a file.
type Uploaded struct {
	Have    int64  `json:"have"`
	State   string `json:"state"`
	Receipt string `json:"receipt"`
}

// Upload sends a part of a file.
func (c *Client) Upload(ctx context.Context, pkg, sha string, offset int64, part []byte) (Uploaded, error) {
	h := http.Header{"Upload-Offset": {strconv.FormatInt(offset, 10)}}
	res, err := c.Do(ctx, http.MethodPatch, "/osp/v1/packages/"+pkg+"/blobs/"+sha, part, h)
	if err != nil {
		return Uploaded{}, err
	}
	var out Uploaded
	return out, json.Unmarshal(res.Body, &out)
}

// Receipt is the server's signed last word about a package.
type Receipt struct {
	V        int    `json:"v"`
	Site     string `json:"site"`
	Device   string `json:"device"`
	Package  string `json:"package"`
	Manifest string `json:"manifest"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
	Instance string `json:"instance"`
	At       int64  `json:"at"`
}

// ReadReceipt checks a receipt for a package.
func (c *Client) ReadReceipt(p Package, message string) (Receipt, error) {
	var r Receipt
	if _, err := c.Site.verify(message, crypto.KindReceipt, &r); err != nil {
		return r, err
	}
	if r.V != 1 || r.Site != c.Site.ID || r.Device != c.Device || r.Package != p.Manifest.Package || r.Manifest != p.SHA {
		return r, errors.New("the receipt is for something else")
	}
	return r, nil
}

// Push sends a package with all its files, in parts of the given size, and returns the receipt.
func (c *Client) Push(ctx context.Context, p Package, part int) (Receipt, error) {
	for range 10 {
		rs, err := c.Offer(ctx, true, p)
		if err != nil {
			return Receipt{}, err
		}
		if rs[0].State == "complete" {
			return c.ReadReceipt(p, rs[0].Receipt)
		}
		if rs[0].State != "incomplete" {
			return Receipt{}, fmt.Errorf("package is %s: %s", rs[0].State, rs[0].Code)
		}
		for _, m := range rs[0].Missing {
			b := p.Sealed[m.SHA]
			for at := m.Have; at < m.Size; {
				up, err := c.Upload(ctx, p.Manifest.Package, m.SHA, at, b[at:min(m.Size, at+int64(part))])
				if err != nil {
					return Receipt{}, err
				}
				if up.State == "complete" {
					return c.ReadReceipt(p, up.Receipt)
				}
				if up.Have <= at {
					break
				}
				at = up.Have
			}
		}
	}
	return Receipt{}, errors.New("the server is never satisfied")
}

// Stats are the results of Load.
type Stats struct {
	Records int
	Total   time.Duration
	// Half and Most are the times within which 50% and 95% of the records had their receipt.
	Half, Most time.Duration
}

// Load lets every device send records at the same time, each device one after the other.
func Load(ctx context.Context, devices []*Client, each int, next func(c *Client, n int) Record) (Stats, error) {
	var mu sync.Mutex
	var times []time.Duration
	var errs []error
	start := time.Now()
	var wg sync.WaitGroup
	for _, c := range devices {
		wg.Go(func() {
			for n := range each {
				begin := time.Now()
				p, err := c.Pack(next(c, n))
				if err == nil {
					var r Receipt
					if r, err = c.Push(ctx, p, 1<<20); err == nil && r.Status != "accepted" {
						err = fmt.Errorf("record was %s: %s", r.Status, r.Reason)
					}
				}
				mu.Lock()
				times, errs = append(times, time.Since(begin)), append(errs, err)
				mu.Unlock()
				if err != nil {
					return
				}
			}
		})
	}
	wg.Wait()
	slices.Sort(times)
	s := Stats{Records: len(times), Total: time.Since(start)}
	if len(times) > 0 {
		s.Half, s.Most = times[len(times)/2], times[len(times)*95/100]
	}
	return s, errors.Join(errs...)
}
