// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package mail

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"time"
)

// What a letter can be about.
const (
	Invite  = "invite"  // somebody is to choose their first password
	Reset   = "reset"   // an administrator has made a link for a new one
	Ended   = "ended"   // the same, and the old password works no more
	Forgot  = "forgot"  // somebody has said that the password is forgotten
	Changed = "changed" // the password is another one now
	Trial   = "trial"   // an administrator looks whether e-mail works
)

// Letter is one message to one person.
type Letter struct {
	// About is one of the above.
	About string
	// To is the address, Name and Language are those of the person.
	To, Name, Language string
	// Link is where the person chooses a password.
	Link string

	// Works, for a letter in a queue, says whether the link can still be used. It is asked before each try: while the
	// letter waited, the person may have got a newer one. Nil means yes.
	Works func(context.Context) (bool, error)
	// Done, for a letter in a queue, hears what became of it, unless the program stops first. It may be nil.
	Done func(context.Context, How) error

	// id and at are the same in each try.
	id string
	at time.Time
}

// The wording of strings/email.*.json. Go can embed only what lies in its own folders, so this is a copy, which
// TestWords compares and, with -update, writes anew.
//
//go:embed words.json
var wordsJSON []byte

var words = sync.OnceValue(func() map[string]map[string]string {
	var out map[string]map[string]string
	if err := json.Unmarshal(wordsJSON, &out); err != nil {
		panic(err)
	}
	return out
})

// text is the subject and the body of l, in the language of the person.
func (l Letter) text(site, address string) (subject, body string) {
	in := words()[l.Language]
	if in == nil {
		in = words()["en"]
	}
	// All at once, so that nothing in a name is taken for a place to fill in.
	fill := strings.NewReplacer("{name}", harmless(l.Name), "{site}", harmless(site), "{address}", address)
	parts := []string{in["hello"], in[l.About+"_text"]}
	if l.Link != "" {
		parts = append(parts, "\x00", in[l.About+"_rules"])
	}
	if s := in[l.About+"_unexpected"]; s != "" {
		parts = append(parts, s)
	}
	parts = append(parts, in["footer"])
	for i, p := range parts {
		if p == "\x00" {
			parts[i] = l.Link
			continue
		}
		parts[i] = fill.Replace(p)
	}
	return fill.Replace(in[l.About+"_subject"]), strings.Join(parts, "\n\n") + "\n"
}

var (
	scheme = regexp.MustCompile(`:\s*/\s*/`)
	dotted = regexp.MustCompile(`([^\s.])[.\x{3002}\x{FF0E}\x{FF61}]([\x{200C}\x{200D}]*\pL)`)
)

// harmless is a name in which no mail program finds a link. Whoever gives a name to the organisation or to a person
// could otherwise write one of their own above the real one, in a letter that truly comes from this server.
func harmless(name string) string {
	name = scheme.ReplaceAllString(oneLine(name), ": ")
	for next := ""; next != name; {
		next, name = name, dotted.ReplaceAllString(name, "$1. $2")
	}
	return name
}

// write makes the message as a mail server takes it. from and name are the sender.
func (l Letter) write(from, name, site, address string) ([]byte, error) {
	subject, text := l.text(site, address)
	language := "en"
	if words()[l.Language] != nil {
		language = l.Language
	}
	_, domain, _ := strings.Cut(from, "@")
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", person(name, from)},
		{"To", person(l.Name, l.To)},
		{"Subject", word(subject)},
		{"Date", l.at.UTC().Format("Mon, 02 Jan 2006 15:04:05 -0700")},
		{"Message-ID", "<" + l.id + "@" + oneLine(domain) + ">"},
		{"Auto-Submitted", "auto-generated"}, // so that nobody's "I am away" comes back
		{"Content-Language", language},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	if _, err := q.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := q.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// word encodes text for a header. Long ones become several encoded words, each on a line of its own: a line of
// a message may have 998 characters, and a name in Bangla gets longer than that.
func word(s string) string {
	s = strings.ReplaceAll(oneLine(s), "=?", "= ?") // that is how an encoded word begins
	return fold(mime.QEncoding.Encode("utf-8", s))
}

func person(name, address string) string {
	name = strings.ReplaceAll(oneLine(name), "=?", "= ?")
	return fold((&mail.Address{Name: name, Address: address}).String())
}

func fold(s string) string { return strings.ReplaceAll(s, "?= =?", "?=\r\n =?") }
