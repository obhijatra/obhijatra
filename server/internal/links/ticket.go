// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package links

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// The server gives a visitor three kinds of paper to bring back: a pass, a sum to solve and a receipt for each
// file. It keeps none of them. A keyed hash shows that a paper is its own, and no paper says anything secret.

const (
	passLife = 30 * 24 * time.Hour
	// grace is how long somebody who has begun in time may still send.
	grace   = 24 * time.Hour
	sumLife = 30 * time.Minute
	// receiptLife is shorter than the time for which a file that nothing uses is kept (site.CleanFiles).
	receiptLife = 20 * time.Hour
	perSum      = 10
)

// pass says who opened which link when.
type pass struct {
	Link   string `json:"l"`
	Person string `json:"p,omitempty"`
	At     int64  `json:"t"`
	// Sum is the number of the sum with which it was earned.
	Sum string `json:"s,omitempty"`
}

// sum is a question against programs that fill in forms by themselves.
type sum struct {
	Link  string `json:"l"`
	A     int64  `json:"a"`
	B     int64  `json:"b"`
	ID    string `json:"i"`
	Until int64  `json:"u"`
}

// receipt says which file has arrived. For an end-to-end encrypted form the server cannot open it, and SHA is that
// of the sealed file.
type receipt struct {
	Link       string `json:"l"`
	Sealed     string `json:"b"`
	SealedSize int64  `json:"m"`
	SHA        string `json:"h"`
	Size       int64  `json:"n"`
	Until      int64  `json:"u"`
}

var b64 = base64.RawURLEncoding.Strict()

// paper writes v so that only this server can have written it. kind keeps one kind from passing for another.
func (s *Service) paper(kind string, v any) string {
	body, err := json.Marshal(v)
	if err != nil {
		panic(err) // these are our own types
	}
	text := b64.EncodeToString(body)
	return text + "." + b64.EncodeToString(mac(s.Site.Keys.MAC("public-papers"), kind+"."+text))
}

// readPaper is the reverse; ok is false for anything that this server has not written.
func (s *Service) readPaper(kind, paper string, into any) (ok bool) {
	text, tag, found := strings.Cut(paper, ".")
	sent, err := b64.DecodeString(tag)
	if !found || err != nil || !hmac.Equal(sent, mac(s.Site.Keys.MAC("public-papers"), kind+"."+text)) {
		return false
	}
	body, err := b64.DecodeString(text)
	return err == nil && json.Unmarshal(body, into) == nil
}

func (s *Service) newPass(l store.PublicLink, person, solved string) string {
	return s.paper("pass", pass{Link: l.ID, Person: person, At: s.Site.Clock.Ms(), Sum: solved})
}

// readPass returns the pass that a request shows, if it is for this link and person and still holds.
func (s *Service) readPass(v *visit, r *http.Request) (p pass, err error) {
	text := r.Header.Get("Obhijatra-Pass")
	now := s.Site.Clock.Ms()
	if !s.readPaper("pass", text, &p) || p.Link != v.link.ID || p.Person != v.person.ID || now-p.At > passLife.Milliseconds() || v.settings.Question && p.Sum == "" {
		return p, errPass
	}
	return p, nil
}

func (s *Service) newSum(l store.PublicLink) *sumOut {
	q := sum{Link: l.ID, A: digit(), B: digit(), ID: id.Token(12), Until: s.Site.Clock.Ms() + sumLife.Milliseconds()}
	return &sumOut{A: q.A, B: q.B, Ticket: s.paper("sum", q)}
}

// digit returns a number from 2 to 9.
func digit() int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(8))
	if err != nil {
		panic(err) // the system has no random numbers; nothing works then
	}
	return n.Int64() + 2
}

// solved checks an answer. A ticket counts once, right or wrong, so that nobody can try all numbers with it.
func (s *Service) solved(l store.PublicLink, ticket string, answer int64) (number string, ok bool) {
	var q sum
	if !s.readPaper("sum", ticket, &q) || q.Link != l.ID || s.Site.Clock.Ms() > q.Until {
		return "", false
	}
	first := false
	s.solve.Change(q.ID, func(used *bool) { first, *used = !*used, true })
	return q.ID, first && answer == q.A+q.B
}
