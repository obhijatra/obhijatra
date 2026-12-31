// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package osptest is a small device that speaks the sync protocol over real HTTP. Tests use it to
// play a phone, and Load to play many. It checks everything a real app has to check.
package osptest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
)

// Client is one enrolled device.
type Client struct {
	Base    string
	HTTP    *http.Client
	Request *crypto.Signer
	Record  *crypto.Signer
	Device  string
	Account string
	Name    string
	Site    Site
	// Now is the device's own clock, in milliseconds.
	Now func() int64

	mu    sync.Mutex
	nonce string
	seq   int64
	prev  string
}

// Site is the server's signed description of itself.
type Site struct {
	V    int        `json:"v"`
	ID   string     `json:"id"`
	Name string     `json:"name"`
	URL  string     `json:"url"`
	JWK  crypto.JWK `json:"jwk"`
	Seal []string   `json:"seal"`
	IAT  int64      `json:"iat"`
	// NextJWK is the key the server is changing to. The device trusts it as well.
	NextJWK *crypto.JWK `json:"next_jwk"`
}

// verify checks a message of the server with the keys the device trusts, and reports whether it was the
// next one that signed it.
func (s Site) verify(message, kind string, out any) (next bool, err error) {
	if err = crypto.Verify(message, kind, s.JWK, out); err == nil || s.NextJWK == nil {
		return false, err
	}
	err = crypto.Verify(message, kind, *s.NextJWK, out)
	return err == nil, err
}

// Problem is an error answer of the server.
type Problem struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Have   int64  `json:"have"`
	Header http.Header
}

func (p Problem) Error() string { return strconv.Itoa(p.Status) + " " + p.Code }

// Code returns the code of a Problem, or "" for any other error.
func Code(err error) string {
	var p Problem
	if errors.As(err, &p) {
		return p.Code
	}
	return ""
}

// New makes a device with fresh keys that is not enrolled yet.
func New(base string, h *http.Client) (*Client, error) {
	c := &Client{Base: strings.TrimRight(base, "/"), HTTP: h, Now: func() int64 { return time.Now().UnixMilli() }}
	var err1, err2 error
	c.Request, err1 = crypto.NewSigner()
	c.Record, err2 = crypto.NewSigner()
	return c, errors.Join(err1, err2)
}

// Enrol connects a new device with a code. fingerprint comes from the link; empty when the code was typed.
func Enrol(ctx context.Context, base, code, fingerprint string, h *http.Client) (*Client, error) {
	c, err := New(base, h)
	if err != nil {
		return nil, err
	}
	return c, c.Enrol(ctx, code, fingerprint)
}

// Enrol connects this device: it asks the server who it is, seals the code to that server, and checks
// that the answer is about its own keys. It can be repeated when the answer was lost.
func (c *Client) Enrol(ctx context.Context, code, fingerprint string) error {
	if err := c.Meet(ctx, fingerprint); err != nil {
		return err
	}
	body, err := c.SealEnrolment(code)
	if err != nil {
		return err
	}
	return c.FinishEnrolment(ctx, body)
}

// FinishEnrolment sends a sealed enrolment and reads the answer.
func (c *Client) FinishEnrolment(ctx context.Context, body []byte) error {
	res, err := c.Do(ctx, http.MethodPost, "/osp/v1/enrol", body, nil)
	if err != nil {
		return err
	}
	var out struct {
		Enrolled string `json:"enrolled"`
	}
	if err := json.Unmarshal(res.Body, &out); err != nil {
		return err
	}
	return c.ReadEnrolled(out.Enrolled, res.J)
}

// Meet reads the server's description of itself and keeps its key.
func (c *Client) Meet(ctx context.Context, fingerprint string) error {
	res, err := c.send(ctx, http.MethodGet, "/osp/v1/site", nil, nil, "")
	if err != nil {
		return err
	}
	var out struct {
		Site string `json:"site"`
	}
	if err := json.Unmarshal(res.Body, &out); err != nil {
		return err
	}
	c.Site, err = ReadSite(out.Site, fingerprint)
	return err
}

// SealEnrolment makes the body of an enrolment.
func (c *Client) SealEnrolment(code string) ([]byte, error) {
	signed, err := c.Record.Sign(crypto.KindEnrol, map[string]any{
		"v": 1, "site": c.Site.ID, "code": code, "request_kid": c.Request.KID(), "record_jwk": c.Record.JWK(),
	})
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(map[string]any{
		"code": code, "request_jwk": c.Request.JWK(), "enrolment": signed,
		"device": map[string]string{"platform": "web", "os": "Test OS 1", "app": "0.1.0", "model": "Test phone"},
	})
	if err != nil {
		return nil, err
	}
	return Seal(plain, c.Site.Seal)
}

// Seal wraps the plain body of an enrolment.
func Seal(plain []byte, recipients []string) ([]byte, error) {
	sealed, err := crypto.Seal(plain, recipients...)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]string{"sealed": base64.RawURLEncoding.EncodeToString(sealed)})
}

// ReadEnrolled checks the answer to enrolment request j, which must be about this device's own keys.
func (c *Client) ReadEnrolled(message, j string) error {
	var e struct {
		V       int    `json:"v"`
		Site    string `json:"site"`
		J       string `json:"j"`
		Device  string `json:"device"`
		Account struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"account"`
		RequestKID string `json:"request_kid"`
		RecordKID  string `json:"record_kid"`
	}
	if err := crypto.Verify(message, crypto.KindEnrolled, c.Site.JWK, &e); err != nil {
		return err
	}
	if e.V != 1 || e.Site != c.Site.ID || e.J != j || e.RequestKID != c.Request.KID() || e.RecordKID != c.Record.KID() || e.Device == "" {
		return errors.New("the server did not connect this device")
	}
	c.Device, c.Account, c.Name = e.Device, e.Account.ID, e.Account.Name
	return nil
}

// ReadSite checks a site descriptor with the key inside it, which must be the one of the fingerprint.
func ReadSite(message, fingerprint string) (Site, error) {
	parts := strings.Split(message, ".")
	if len(parts) != 3 {
		return Site{}, crypto.ErrSignature
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Site{}, err
	}
	var claimed Site
	if err := json.Unmarshal(b, &claimed); err != nil {
		return Site{}, err
	}
	if fingerprint != "" && claimed.JWK.Thumbprint() != fingerprint {
		return Site{}, errors.New("this is another server")
	}
	var s Site
	if err := crypto.Verify(message, crypto.KindSite, claimed.JWK, &s); err != nil {
		return Site{}, err
	}
	if s.V != 1 || len(s.Seal) == 0 {
		return Site{}, errors.New("the description of the server is not complete")
	}
	return s, nil
}

// Reply is a successful answer.
type Reply struct {
	Status int
	Header http.Header
	Body   []byte
	// J is the number of the request that was answered.
	J string
}

// Hello asks the server who it is and takes a nonce from it.
func (c *Client) Hello(ctx context.Context) (map[string]any, error) {
	res, err := c.send(ctx, http.MethodGet, "/osp/v1/hello", nil, nil, "")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal(res.Body, &out)
}

// Do sends a signed request. When the nonce is no longer good it tries once more with a new one.
func (c *Client) Do(ctx context.Context, method, path string, body []byte, header http.Header) (Reply, error) {
	for try := 0; ; try++ {
		if c.takeNonce() == "" {
			if _, err := c.Hello(ctx); err != nil {
				return Reply{}, err
			}
		}
		j := id.Token(16)
		signed, err := c.Sign(method, path, j, body)
		if err != nil {
			return Reply{}, err
		}
		h := header.Clone()
		if h == nil {
			h = http.Header{}
		}
		h.Set("Obhijatra-Request", signed)
		res, err := c.send(ctx, method, path, body, h, j)
		if Code(err) == "nonce_expired" && try == 0 {
			continue
		}
		return res, err
	}
}

// Sign makes the signature of a request with the newest nonce.
func (c *Client) Sign(method, path, j string, body []byte) (string, error) {
	claims := map[string]any{"s": c.Site.ID, "m": method, "u": path, "n": c.takeNonce(), "j": j, "t": c.Now()}
	if len(body) > 0 {
		claims["b"] = crypto.Hash64(body)
	}
	return c.Request.Sign(crypto.KindRequest, claims)
}

func (c *Client) takeNonce() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nonce
}

func (c *Client) send(ctx context.Context, method, path string, body []byte, h http.Header, j string) (Reply, error) {
	r, err := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	if h != nil {
		r.Header = h
	}
	res, err := c.HTTP.Do(r)
	if err != nil {
		return Reply{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return Reply{}, err
	}
	if n := res.Header.Get("Obhijatra-Nonce"); n != "" {
		c.mu.Lock()
		c.nonce = n
		c.mu.Unlock()
	}
	if res.StatusCode >= 300 {
		p := Problem{Header: res.Header}
		if err := json.Unmarshal(b, &p); err != nil {
			return Reply{}, fmt.Errorf("answer %d is not a problem document", res.StatusCode)
		}
		return Reply{}, p
	}
	return Reply{res.StatusCode, res.Header, b, j}, nil
}

// Page is one page of a pull.
type Page struct {
	V      int    `json:"v"`
	Site   string `json:"site"`
	Device string `json:"device"`
	Reset  bool   `json:"reset"`
	More   bool   `json:"more"`
	Cursor string `json:"cursor"`
	Time   int64  `json:"time"`
	Items  []Item `json:"items"`
}

// Item is one object of a page.
type Item struct {
	Kind string          `json:"kind"`
	ID   string          `json:"id"`
	Op   string          `json:"op"`
	Data json.RawMessage `json:"data"`
}

// Pull asks for one page and checks its signature. limit 0 leaves the choice to the server.
func (c *Client) Pull(ctx context.Context, cursor string, limit int) (Page, error) {
	q := url.Values{}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/osp/v1/pull"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	res, err := c.Do(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return Page{}, err
	}
	p, err := c.ReadPage(res.Header.Get("Obhijatra-Page"), res.Body, res.J)
	if err != nil {
		return p, err
	}
	for _, i := range p.Items {
		if i.Kind == "site" {
			if err := c.learn(i.Data); err != nil {
				return p, err
			}
		}
	}
	return p, nil
}

// learn takes in what the server says about itself, if a key the device trusts has signed it.
func (c *Client) learn(data []byte) error {
	var item struct{ Descriptor string }
	if err := json.Unmarshal(data, &item); err != nil {
		return err
	}
	var s Site
	if _, err := c.Site.verify(item.Descriptor, crypto.KindSite, &s); err != nil {
		return err
	}
	// The key it names must be the one that signed it.
	if err := crypto.Verify(item.Descriptor, crypto.KindSite, s.JWK, &Site{}); err != nil {
		return err
	}
	if s.IAT >= c.Site.IAT {
		c.Site = s
	}
	return nil
}

// ReadPage checks a page that answers request j.
func (c *Client) ReadPage(message string, body []byte, j string) (Page, error) {
	var sig struct {
		SHA256 string `json:"sha256"`
		J      string `json:"j"`
		Device string `json:"device"`
	}
	next, err := c.Site.verify(message, crypto.KindPage, &sig)
	if err != nil {
		return Page{}, err
	}
	if sig.SHA256 != crypto.Hex(body) || sig.J != j || sig.Device != c.Device {
		return Page{}, errors.New("the page is not the answer to this request")
	}
	var p Page
	if err := json.Unmarshal(body, &p); err != nil {
		return Page{}, err
	}
	if p.V != 1 || p.Site != c.Site.ID || p.Device != c.Device {
		return Page{}, errors.New("the page is for another device")
	}
	if next {
		// From its first page on, the new key is the only one.
		c.Site.JWK, c.Site.NextJWK = *c.Site.NextJWK, nil
	}
	return p, nil
}

// Copy is what a device holds of the server's objects, by "kind/id".
type Copy struct {
	Cursor  string
	Objects map[string]json.RawMessage
	// Pages and Resets count what was applied.
	Pages, Resets int

	resetting bool
	kept      map[string]bool
}

// Apply does what an app does with a page.
func (o *Copy) Apply(p Page) error {
	if o.Objects == nil {
		o.Objects = map[string]json.RawMessage{}
	}
	if p.Reset {
		o.resetting, o.kept = true, map[string]bool{}
		o.Resets++
	}
	seen := map[string]bool{}
	for _, i := range p.Items {
		k := i.Kind + "/" + i.ID
		if seen[k] {
			return fmt.Errorf("%s is twice on one page", k)
		}
		seen[k] = true
		switch i.Op {
		case "put":
			if len(i.Data) == 0 {
				return fmt.Errorf("%s has no data", k)
			}
			o.Objects[k] = i.Data
			if o.resetting {
				o.kept[k] = true
			}
		case "delete":
			o.drop(k)
			if i.Kind == "list" {
				if err := o.dropRows(i.ID); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("%s: unknown operation %q", k, i.Op)
		}
	}
	if o.resetting && !p.More {
		for k := range o.Objects {
			if !o.kept[k] {
				delete(o.Objects, k)
			}
		}
		o.resetting = false
	}
	o.Cursor = p.Cursor
	o.Pages++
	return nil
}

func (o *Copy) drop(k string) {
	delete(o.Objects, k)
	delete(o.kept, k)
}

func (o *Copy) dropRows(list string) error {
	for k, v := range o.Objects {
		if !strings.HasPrefix(k, "entity/") {
			continue
		}
		var row struct{ List string }
		if err := json.Unmarshal(v, &row); err != nil {
			return err
		}
		if row.List == list {
			o.drop(k)
		}
	}
	return nil
}

// Sync pulls until the server has nothing more.
func (c *Client) Sync(ctx context.Context, o *Copy, limit int) error {
	for range 100_000 {
		p, err := c.Pull(ctx, o.Cursor, limit)
		if err != nil {
			return err
		}
		if err := o.Apply(p); err != nil {
			return err
		}
		if !p.More {
			return nil
		}
	}
	return errors.New("the server never comes to an end")
}

// Blob downloads a file of a form from a position to its end.
func (c *Client) Blob(ctx context.Context, sha string, from int64) ([]byte, error) {
	var h http.Header
	if from > 0 {
		h = http.Header{"Range": {fmt.Sprintf("bytes=%d-", from)}}
	}
	res, err := c.Do(ctx, http.MethodGet, "/osp/v1/blobs/"+sha, nil, h)
	return res.Body, err
}

// CheckIn sends the device's report about itself.
func (c *Client) CheckIn(ctx context.Context, report any) error {
	b, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = c.Do(ctx, http.MethodPost, "/osp/v1/checkin", b, nil)
	return err
}
