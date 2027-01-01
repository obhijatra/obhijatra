// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"maps"
	"mime"
	"net"
	"net/mail"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/mail/mailtest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var update = flag.Bool("update", false, "write the copy of the wording")

// TestWords: the copy of the wording in this folder is that of strings/.
func TestWords(t *testing.T) {
	all := map[string]map[string]string{}
	for _, language := range []string{"en", "bn"} {
		b, err := os.ReadFile("../../../strings/email." + language + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var in map[string]string
		if err := json.Unmarshal(b, &in); err != nil {
			t.Fatal(err)
		}
		all[language] = in
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(all); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile("words.json", b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(b.Bytes(), wordsJSON) {
		t.Fatal("server/internal/mail/words.json is out of date: run go test ./internal/mail -run TestWords -update")
	}
	for language, in := range all {
		for _, about := range []string{Invite, Reset, Ended, Forgot, Changed, Trial} {
			l := Letter{About: about, Name: "Mina Roy", Language: language}
			if about != Changed && about != Trial {
				l.Link = "https://survey.example.org/welcome#abc"
			}
			subject, text := l.text("Test Trust", "https://survey.example.org")
			for _, s := range []string{subject, text} {
				if strings.ContainsAny(s, "{}\x00") || strings.Contains(s, "\n\n\n") || !strings.Contains(s, "Test Trust") {
					t.Errorf("%s in %s: %q", about, language, s)
				}
			}
			if !strings.Contains(text, "\n\n"+l.Link) || !strings.Contains(text, in["footer"]) {
				t.Errorf("%s in %s: %q", about, language, text)
			}
		}
	}
}

// TestLetterHeaders: whatever stands in a name, it makes no header of its own, and it arrives as it was.
func TestLetterHeaders(t *testing.T) {
	long := strings.Repeat("ক্ষ্যাপাটে ", 12)
	for _, name := range []string{"Mina Roy", "মিনা রায়", strings.TrimSpace(long), `Mi"na, <Roy>`, "র\u200d্যাব", "=?utf-8?q?x?= =?utf-8?q?y?=",
		"Mina\r\nBcc: all@example.org\r\n\r\nHello", "Mina\u2028\u202eRoy\x07"} {
		l := Letter{About: Invite, To: "mina@example.org", Name: name, Language: "bn", Link: "https://survey.example.org/welcome#abc",
			id: "1", at: time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC)}
		b, err := l.write("server@example.org", name, name, "https://survey.example.org")
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(string(b), "\r\n"), "\r\n") {
			if len(line) > 200 || strings.ContainsAny(line, "\r\n") || strings.IndexFunc(line, func(r rune) bool { return r > 126 || r < 32 }) >= 0 {
				t.Errorf("a line of %d characters: %q", len(line), line)
			}
		}
		m, err := mail.ReadMessage(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"Auto-Submitted", "Content-Language", "Content-Transfer-Encoding", "Content-Type", "Date", "From", "Message-Id", "Mime-Version", "Subject", "To"}
		if got := slices.Sorted(maps.Keys(m.Header)); !slices.Equal(got, want) {
			t.Errorf("%q makes the headers %v", name, got)
		}
		to, err := m.Header.AddressList("To")
		clean := strings.ReplaceAll(oneLine(name), "=?", "= ?")
		if err != nil || len(to) != 1 || to[0].Address != "mina@example.org" || to[0].Name != clean {
			t.Errorf("%q: to %v, %v", name, to, err)
		}
		subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
		if err != nil || !strings.Contains(subject, strings.ReplaceAll(harmless(name), "=?", "= ?")) {
			t.Errorf("%q: subject %q, %v", name, subject, err)
		}
		if at, err := m.Header.Date(); err != nil || at.Unix() != time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC).Unix() {
			t.Errorf("date %v, %v", at, err)
		}
	}
	if oneLine("র\u200d্যাব") != "র\u200d্যাব" {
		t.Error("the character that joins Bangla letters got lost")
	}
}

func TestNoLinksInNames(t *testing.T) {
	for name, want := range map[string]string{
		"Test Trust":   "Test Trust",
		"Dr. A.K. Roy": "Dr. A. K. Roy",
		"মো. রহিম":     "মো. রহিম",
		"Version 2.0":  "Version 2.0",
		"Your link: https://thief.example.com/w#abc": "Your link: https: thief. example. com/w#abc",
		"HTTPS: //thief.example.com":                 "HTTPS: thief. example. com",
		"www.thief。example．com":                      "www. thief. example. com",
		"thief.\u200dexample.\u200dcom":              "thief. \u200dexample. \u200dcom",
		"a.b.c.d":                                    "a. b. c. d",
	} {
		if got := harmless(name); got != want {
			t.Errorf("%q becomes %q and not %q", name, got, want)
		}
	}
	l := Letter{About: Forgot, To: "mina@example.org", Name: "Mina https://x.example.net", Language: "en", Link: "https://survey.example.org/welcome#abc"}
	subject, body := l.text("Look at https://thief.example.com/welcome#abc", "https://survey.example.org")
	if n := strings.Count(subject+body, "://"); n != strings.Count(body, "https://survey.example.org") || strings.Contains(subject+body, "example.com") {
		t.Errorf("%s\n%s", subject, body)
	}
}

// with is a service whose settings lead to the made-up mail server.
func with(t *testing.T, s *site.Site, m *mailtest.Server, encryption string) *Service {
	t.Helper()
	testkit.Settings(t, s, func(n *site.Settings) { n.Name, n.URL = "Test Trust", "https://survey.example.org" })
	svc := New(s)
	t.Cleanup(svc.Stop)
	svc.Roots = m.Roots
	n := Settings{Host: m.Host, Port: m.Port, Encryption: encryption, User: m.User, From: "server@example.org"}
	if f, why := n.Check(); f != "" {
		t.Fatal(f, why)
	}
	if _, err := svc.Save(t.Context(), authz.System, n, m.Password, ""); err != nil {
		t.Fatal(err)
	}
	return svc
}

var letter = Letter{About: Reset, To: "mina@example.org", Name: "মিনা রায়", Language: "bn", Link: "https://survey.example.org/welcome#abc"}

func TestSend(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		for name, x := range map[string]struct {
			encryption string
			server     func(*mailtest.Server)
		}{
			"tls with PLAIN": {TLS, func(m *mailtest.Server) {
				m.TLS, m.User, m.Password = true, "server", "পাসওয়ার্ড one"
			}},
			"tls with LOGIN": {TLS, func(m *mailtest.Server) {
				m.TLS, m.User, m.Password, m.Ways = true, "server", "পাসওয়ার্ড one", "XOAUTH2 LOGIN"
			}},
			"starttls":       {StartTLS, func(m *mailtest.Server) { m.User, m.Password = "server", "secret" }},
			"without a name": {StartTLS, func(*mailtest.Server) {}},
			"this computer":  {Plain, func(m *mailtest.Server) { m.Bare = true }},
			"says little":    {StartTLS, func(m *mailtest.Server) { m.Hangs = "QUIT" }},
		} {
			t.Run(name, func(t *testing.T) {
				m := mailtest.New(t, x.server)
				svc := with(t, s, m, x.encryption)
				if err := svc.Send(t.Context(), letter); err != nil {
					t.Fatal(err, m.Heard())
				}
				got := m.Next()
				if got.From != "server@example.org" || got.To != "mina@example.org" || got.Encrypted != (x.encryption != Plain) {
					t.Errorf("%+v", got)
				}
				if !strings.Contains(got.Text, "\n\nhttps://survey.example.org/welcome#abc\n\n") || !strings.HasPrefix(got.Text, "প্রিয় মিনা রায়,") || !strings.Contains(got.Subject, "Test Trust") {
					t.Errorf("%q: %q", got.Subject, got.Text)
				}
				if h := got.Header.Get("From"); h != `"Test Trust" <server@example.org>` {
					t.Error(h)
				}
				if !strings.HasPrefix(m.Heard(), "EHLO survey.example.org") {
					t.Error(m.Heard())
				}
				if l := svc.Last(); l.SentAt == 0 || l.FailedAt != 0 {
					t.Errorf("%+v", l)
				}
			})
		}
	})
}

func TestWhatGoesWrong(t *testing.T) {
	s, _ := testkit.Open(t, "")
	signIn := func(m *mailtest.Server) { m.User, m.Password = "server", "a secret" }
	says := func(command string, text ...string) func(*mailtest.Server) {
		return func(m *mailtest.Server) { signIn(m); m.Says[command] = text }
	}
	as := func(user, command, text string) func(*mailtest.Server) {
		return func(m *mailtest.Server) { m.User, m.Password, m.Says[command] = user, "a secret", []string{text} }
	}
	stranger := func(command string, text ...string) func(*mailtest.Server) {
		return func(m *mailtest.Server) { m.Says[command] = text }
	}
	for name, x := range map[string]struct {
		server     func(*mailtest.Server)
		encryption string
		settings   func(*Settings)
		want       error
		lasting    bool
		said       string
	}{
		"no such host":            {settings: func(n *Settings) { n.Host = "mail.invalid" }, want: ErrNoHost},
		"nobody at the port":      {settings: func(n *Settings) { n.Port = closedPort(t) }, want: ErrRefused},
		"greets with a no":        {server: says("HELLO", "554 5.7.1 we do not know you"), want: ErrRejected, lasting: true, said: "554 5.7.1 we do not know you"},
		"too busy":                {server: says("HELLO", "421 4.3.2 come back\x07 later"), want: ErrLater, said: "421 4.3.2 come back later"},
		"no encryption offered":   {server: func(m *mailtest.Server) { m.Bare = true }, want: ErrEncryption, lasting: true},
		"refuses to encrypt":      {server: says("STARTTLS", "502 5.5.1 no"), want: ErrRejected, lasting: true, said: "502 5.5.1 no"},
		"tls where there is none": {encryption: TLS, want: ErrEncryption},
		"only old encryption":     {server: func(m *mailtest.Server) { m.TLS, m.Newest = true, tls.VersionTLS11 }, encryption: TLS, want: ErrEncryption},
		"certificate of others":   {server: func(m *mailtest.Server) { m.TLS = true }, encryption: TLS, settings: func(n *Settings) { n.Host = "strangers" }, want: ErrAuthority, said: "x509: certificate signed by unknown authority"},
		"the same, starttls":      {settings: func(n *Settings) { n.Host = "strangers" }, want: ErrAuthority, said: "x509: certificate signed by unknown authority"},
		"another name":            {server: func(m *mailtest.Server) { m.Names = []string{"mail.example.com"} }, want: ErrCertificate, said: "x509: cannot validate certificate for 127.0.0.1 because it doesn't contain any IP SANs"},
		"certificate run out":     {server: func(m *mailtest.Server) { m.Old = true }, want: ErrCertificateDate, said: "x509: certificate has expired or is not yet valid: ..."},
		"wrong password":          {server: signIn, settings: func(n *Settings) { n.User = "somebody" }, want: ErrLogin, lasting: true, said: "535 5.7.8"},
		"cannot sign in now":      {server: says("AUTH", "454 4.7.0 not now"), want: ErrLater, said: "454 4.7.0 not now"},
		"says what to do instead": {server: says("AUTH", "535 5.7.139 Authentication unsuccessful, signing in with a password is switched off here"), want: ErrLogin, lasting: true, said: "535 5.7.139 Authentication unsuccessful, signing in with a password is switched off here"},
		"repeats the name":        {server: says("AUTH", "535 5.7.8 no such user: SERVER"), want: ErrLogin, lasting: true, said: "535 5.7.8"},
		"repeats the password":    {server: says("AUTH", "535 you said a secret"), want: ErrLogin, lasting: true, said: "535"},
		"repeats it as it came":   {server: says("AUTH", "535 5.7.8 bad: "+base64.StdEncoding.EncodeToString([]byte("\x00server\x00a secret"))), want: ErrLogin, lasting: true, said: "535 5.7.8"},
		"repeats a part of that":  {server: says("AUTH", "535 5.7.8 bad: <"+base64.StdEncoding.EncodeToString([]byte("a secret"))[:7]+">"), want: ErrLogin, lasting: true, said: "535 5.7.8"},
		"repeats it as a value":   {server: says("AUTH", "535 5.7.8 pass=secret-x is wrong"), want: ErrLogin, lasting: true, said: "535 5.7.8"},
		"names it to the sender":  {server: as("login-7731", "MAIL", "553 5.7.1 <server@example.org>: not owned by user login-7731"), settings: func(n *Settings) { n.User = "login-7731" }, want: ErrSender, lasting: true, said: "553 5.7.1"},
		"without its end":         {server: as("login-7731@example.org", "MAIL", "553 5.7.1 <server@example.org>: not owned by user login-7731"), settings: func(n *Settings) { n.User = "login-7731@example.org" }, want: ErrSender, lasting: true, said: "553 5.7.1"},
		"with another end":        {server: as("server@mailhost.example", "MAIL", "553 5.7.1 <server@example.org>: not owned by user server@mailhost.example"), settings: func(n *Settings) { n.User = "server@mailhost.example" }, want: ErrSender, lasting: true, said: "553 5.7.1"},
		"a part of another word":  {server: says("AUTH", "535 5.7.8 For more information, go to example.org"), settings: func(n *Settings) { n.User = "info@example.com" }, want: ErrLogin, lasting: true, said: "535 5.7.8 For more information, go to example.org"},
		"a word of its own":       {server: says("AUTH", "535 5.7.8 No such user: info."), settings: func(n *Settings) { n.User = "info@example.com" }, want: ErrLogin, lasting: true, said: "535 5.7.8"},
		"names the sender":        {server: says("MAIL", "553 5.7.1 <server@example.org>: not owned by you"), want: ErrSender, lasting: true, said: "553 5.7.1 <server@example.org>: not owned by you"},
		"another way to sign in":  {server: func(m *mailtest.Server) { signIn(m); m.Ways = "XOAUTH2 CRAM-MD5" }, want: ErrNoLogin, lasting: true},
		"sign in first":           {server: signIn, settings: func(n *Settings) { n.User = "" }, want: ErrWantsLogin, lasting: true, said: "530 5.7.0 sign in first"},
		"once more, in vain":      {server: says("MAIL", "530 5.7.0 sign in first"), want: ErrLogin, lasting: true, said: "530 5.7.0 sign in first"},
		"no relay for strangers":  {server: stranger("RCPT", "554 5.7.1 <x>: Relay access denied"), want: ErrWantsLogin, lasting: true, said: "554 5.7.1 <x>: Relay access denied"},
		"as if it were for now":   {server: stranger("RCPT", "454 4.7.1 <x>: Relay access denied"), want: ErrWantsLogin, said: "454 4.7.1 <x>: Relay access denied"},
		"blocked as a stranger":   {server: stranger("RCPT", "550 5.7.1 Client host rejected: Access denied"), want: ErrWantsLogin, lasting: true, said: "550 5.7.1 Client host rejected: Access denied"},
		"no strangers as sender":  {server: stranger("MAIL", "550 5.7.57 Client was not authenticated to send mail"), want: ErrWantsLogin, lasting: true, said: "550 5.7.57 Client was not authenticated to send mail"},
		"nobody, for a stranger":  {server: stranger("RCPT", "550 5.1.1 nobody here"), want: ErrReceiver, lasting: true, said: "550 5.1.1 nobody here"},
		"rubbish of a stranger":   {server: stranger("END", "550 5.7.26 failed authentication checks"), want: ErrRejected, lasting: true, said: "550 5.7.26 failed authentication checks"},
		"no relay with a name":    {server: says("RCPT", "550 5.7.1 Relaying denied"), want: ErrRelay, lasting: true, said: "550 5.7.1 Relaying denied"},
		"encrypt first": {server: func(m *mailtest.Server) {
			m.Bare = true
			m.Says["MAIL"] = []string{"530 5.7.0 Must issue a STARTTLS command first"}
		}, encryption: Plain, want: ErrEncryption, lasting: true, said: "530 5.7.0 Must issue a STARTTLS command first"},
		"sender refused":        {server: says("MAIL", "553 5.1.8 not your address"), want: ErrSender, lasting: true, said: "553 5.1.8 not your address"},
		"sender refused later":  {server: says("RCPT", "554 5.7.1 <x>: Sender address rejected"), want: ErrSender, lasting: true, said: "554 5.7.1 <x>: Sender address rejected"},
		"sender refused last":   {server: says("END", "550 5.1.7 unknown"), want: ErrSender, lasting: true, said: "550 5.1.7 unknown"},
		"receiver refused":      {server: says("RCPT", "550 5.1.1 nobody here"), want: ErrReceiver, lasting: true, said: "550 5.1.1 nobody here"},
		"greylisted":            {server: says("RCPT", "451 4.7.1 try again in five minutes"), want: ErrLater, said: "451 4.7.1 try again in five minutes"},
		"no message wanted":     {server: says("DATA", "554 5.5.1 no"), want: ErrRejected, lasting: true, said: "554 5.5.1 no"},
		"looks like rubbish":    {server: says("END", "554 5.7.1 rubbish"), want: ErrRejected, lasting: true, said: "554 5.7.1 rubbish"},
		"cuts the line at once": {server: func(m *mailtest.Server) { m.Leaves = "HELLO" }, want: ErrCutOff},
		"cuts it in the middle": {server: func(m *mailtest.Server) { m.Leaves = "DATA" }, want: ErrCutOff},
		"cuts it at the end":    {server: func(m *mailtest.Server) { m.Leaves = "END" }, want: ErrCutOff},
		"talks nonsense":        {server: says("HELLO", "HTTP/1.1 400 Bad Request"), want: ErrCutOff},
		"talks without end":     {server: says("EHLO", strings.Repeat("250-more and more\n", 50_000)+"250 end"), want: ErrCutOff},
		"talks about other things": {server: says("RCPT", "354 go on"), want: ErrCutOff,
			said: "354 go on"},
	} {
		t.Run(name, func(t *testing.T) {
			m := mailtest.New(t, x.server)
			svc := with(t, s, m, StartTLS)
			n, err := svc.Settings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if x.encryption != "" {
				n.Encryption = x.encryption
			}
			if x.settings != nil {
				x.settings(&n)
			}
			if n.Host == "strangers" {
				n.Host, svc.Roots = m.Host, nil // what this computer trusts
			}
			password := ""
			if n.User != "" {
				password = "a secret"
			}
			if _, err := svc.Save(t.Context(), authz.System, n, password, ""); err != nil {
				t.Fatal(err)
			}
			err = svc.Send(t.Context(), letter)
			var f *Failure
			if !errors.Is(err, x.want) || !errors.As(err, &f) || f.Lasting != x.lasting {
				t.Fatalf("got %#v (%v), want %v %v %q", f, err, x.want, x.lasting, x.said)
			}
			if start, open := strings.CutSuffix(x.said, "..."); f.Said != x.said && !(open && strings.HasPrefix(f.Said, start)) {
				t.Errorf("it said %q and not %q", f.Said, x.said)
			}
			if perhaps := m.Leaves == "DATA" || m.Leaves == "END"; f.Perhaps != perhaps {
				t.Errorf("the message may have gone: %v", f.Perhaps)
			}
			if l := svc.Last(); l.Failed != x.want.Error() || l.FailedAt == 0 {
				t.Errorf("%+v", l)
			}
			if len(m.Messages()) > 0 {
				t.Error("a message went all the same")
			}
			if strings.Contains(f.Error(), "a secret") {
				t.Error("the password comes back:", f)
			}
		})
	}
}

func closedPort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// TestAMailServerThatHangs: the time limit holds at every step.
func TestAMailServerThatHangs(t *testing.T) {
	for _, step := range []string{"HELLO", "EHLO", "STARTTLS", "AUTH", "MAIL", "RCPT", "DATA", "END"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			m := mailtest.New(t, func(m *mailtest.Server) { m.User, m.Password, m.Hangs = "server", "a secret", step })
			c := call{to: Settings{Host: m.Host, Port: m.Port, Encryption: StartTLS, User: "server", From: "server@example.org"}, password: "a secret",
				roots: m.Roots, hello: "localhost", receiver: "mina@example.org", content: []byte("Subject: x\r\n\r\nx\r\n")}
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			began := time.Now()
			if err := c.do(ctx); !errors.Is(err, ErrTimeout) {
				t.Errorf("got %v", err)
			}
			if d := time.Since(began); d > testkit.Allowed(3*time.Second) {
				t.Errorf("it took %v", d)
			}
		})
	}
	t.Run("a port that expects encryption at once", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.TLS = true })
		c := call{to: Settings{Host: m.Host, Port: m.Port, Encryption: StartTLS}, roots: m.Roots, hello: "localhost"}
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		if err := c.do(ctx); !errors.Is(err, ErrTimeout) {
			t.Errorf("got %v", err)
		}
	})
}

// TestNothingWithoutEncryption: neither the password nor the message leaves this computer where others can read it.
func TestNothingWithoutEncryption(t *testing.T) {
	secret := base64.StdEncoding.EncodeToString([]byte("\x00server\x00a secret"))
	for name, change := range map[string]func(*mailtest.Server){
		"the offer is hidden":     func(m *mailtest.Server) { m.Bare = true },
		"a wrong certificate":     func(m *mailtest.Server) {},
		"a no to the encryption":  func(m *mailtest.Server) { m.Says["STARTTLS"] = []string{"454 4.7.0 not now"} },
		"a yes without a meaning": func(m *mailtest.Server) { m.Says["STARTTLS"] = []string{"220 go ahead\n250 ok\n250 ok"} },
	} {
		t.Run(name, func(t *testing.T) {
			m := mailtest.New(t, func(m *mailtest.Server) { m.User, m.Password = "server", "a secret"; change(m) })
			c := call{to: Settings{Host: m.Host, Port: m.Port, Encryption: StartTLS, User: "server", From: "server@example.org"}, password: "a secret",
				hello: "localhost", receiver: "mina@example.org", content: []byte("Subject: x\r\n\r\nx\r\n")}
			if err := c.do(t.Context()); err == nil {
				t.Error("the message went")
			}
			if h := m.Heard(); strings.Contains(h, "AUTH") || strings.Contains(h, secret) || strings.Contains(h, "MAIL") {
				t.Errorf("this was there to read:\n%s", h)
			}
		})
	}
	// Even if the settings were to say so.
	m := mailtest.New(t, func(m *mailtest.Server) { m.User, m.Password, m.Bare = "server", "a secret", true })
	c := call{to: Settings{Host: m.Host, Port: m.Port, Encryption: Plain, User: "server", From: "server@example.org"}, password: "a secret", hello: "localhost", receiver: "mina@example.org"}
	if err := c.do(t.Context()); err == nil || strings.Contains(m.Heard(), secret) {
		t.Error(err, m.Heard())
	}
}

func TestSettingsCheck(t *testing.T) {
	good := Settings{Host: "mail.example.org", Port: 587, Encryption: StartTLS, User: "server", From: "server@example.org", Name: "Test Trust"}
	if f, why := good.Check(); f != "" {
		t.Fatal(f, why)
	}
	for want, changes := range map[string][]func(*Settings){
		"host:mail_host": {func(s *Settings) { s.Host = "" }, func(s *Settings) { s.Host = "https://mail.example.org" }, func(s *Settings) { s.Host = "mail.example.org:587" },
			func(s *Settings) { s.Host = "mail example" }, func(s *Settings) { s.Host = "mail..org" }, func(s *Settings) { s.Host = "me@mail.example.org" },
			func(s *Settings) { s.Host = "mail.example.org\r\nQUIT" }, func(s *Settings) { s.Host = "fe80::1%eth0" }},
		"port:range":              {func(s *Settings) { s.Port = 0 }, func(s *Settings) { s.Port = 65536 }},
		"encryption:choice":       {func(s *Settings) { s.Encryption = "" }, func(s *Settings) { s.Encryption = "TLS" }},
		"encryption:mail_encrypt": {func(s *Settings) { s.Encryption, s.User = Plain, "" }, func(s *Settings) { s.Encryption, s.User, s.Host = Plain, "", "localhost" }, func(s *Settings) { s.Encryption, s.User, s.Host = Plain, "", "127.0.0.2" }},
		"user:mail_user_plain":    {func(s *Settings) { s.Encryption, s.Host = Plain, "127.0.0.1" }, func(s *Settings) { s.Encryption, s.Host = Plain, "::1" }},
		"user:length":             {func(s *Settings) { s.User = strings.Repeat("x", 321) }},
		"from:email_invalid": {func(s *Settings) { s.From = "" }, func(s *Settings) { s.From = "server" }, func(s *Settings) { s.From = "Server <server@example.org>" },
			func(s *Settings) { s.From = "server@example.org\r\nRCPT TO:<all@example.org>" }, func(s *Settings) { s.From = "a b@example.org" }, func(s *Settings) { s.From = "a@example.org, b@example.org" }},
		"name:length": {func(s *Settings) { s.Name = strings.Repeat("ক", 101) }},
		"":            {func(s *Settings) { s.Host = "192.0.2.7" }, func(s *Settings) { s.Host = "2001:db8::7" }, func(s *Settings) { s.Encryption, s.Host, s.User = Plain, "::1", "" }, func(s *Settings) { s.From = "Server@Example.org" }},
	} {
		for i, change := range changes {
			n := good
			change(&n)
			f, why := n.Check()
			if got := strings.Trim(f+":"+why, ":"); got != want {
				t.Errorf("%q %d: got %q for %+v", want, i, got, n)
			}
		}
	}
}

// TestThePasswordOfTheMailServer: it lies encrypted in the database, for one host only, and nobody gets it by
// naming another one.
func TestThePasswordOfTheMailServer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.User, m.Password = "server", "a secret" })
		thief := mailtest.New(t, func(m *mailtest.Server) { m.User, m.Password = "server", "a secret" })
		svc := with(t, s, m, StartTLS)
		kept := func(tx *store.Tx) (v string, err error) {
			return v, tx.Row(`SELECT value FROM settings WHERE key = 'site.mail'`, nil, &v)
		}
		if err := s.DB.Read(t.Context(), func(tx *store.Tx) error {
			v, err := kept(tx)
			if strings.Contains(v, "a secret") || strings.Contains(v, base64.StdEncoding.EncodeToString([]byte("a secret"))) {
				t.Error("the password can be read:", v)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		n, err := svc.Settings(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		save := func(change func(*Settings), password string) error {
			to := n
			change(&to)
			_, err := svc.Save(t.Context(), authz.System, to, password, "")
			return err
		}
		// Without a new password the old one stays, also when the port was wrong.
		if err := save(func(n *Settings) { n.Name = "Somebody" }, ""); err != nil {
			t.Fatal(err)
		}
		if err := svc.Send(t.Context(), letter); err != nil || m.Next().Header.Get("From") != `"Somebody" <server@example.org>` {
			t.Fatal(err)
		}
		if err := save(func(n *Settings) { n.Host = "mail.example.org" }, ""); !errors.Is(err, ErrPassword) {
			t.Errorf("another host gets the password: %v", err)
		}
		// Not either by going through settings without a name.
		if err := save(func(n *Settings) { n.User = "" }, ""); err != nil {
			t.Fatal(err)
		}
		if err := save(func(*Settings) {}, ""); !errors.Is(err, ErrPassword) {
			t.Errorf("the password is still there: %v", err)
		}
		if err := save(func(*Settings) {}, "a secret"); err != nil {
			t.Fatal(err)
		}
		// Whoever changes the database by hand.
		if err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
			to, err := Saved(tx)
			to.Host, to.Port = "localhost", thief.Port
			return errors.Join(err, tx.PutSetting(settingsKey, to, 1))
		}); err != nil {
			t.Fatal(err)
		}
		svc.Roots = thief.Roots
		if err := svc.Send(t.Context(), letter); err == nil || thief.Calls() > 0 {
			t.Error("the password went to another host")
		}
		if err := svc.Remove(t.Context(), authz.System, ""); err != nil {
			t.Fatal(err)
		}
		if err := svc.Send(t.Context(), letter); !errors.Is(err, ErrOff) {
			t.Error(err)
		}
		var logged []string
		if err := s.DB.Read(t.Context(), func(tx *store.Tx) error {
			if v, err := kept(tx); err != nil || strings.Contains(v, "secret") || strings.Contains(v, "server") {
				t.Errorf("something is left: %s, %v", v, err)
			}
			return tx.Rows(`SELECT action, details FROM audit_log WHERE action LIKE 'site.mail%' ORDER BY seq`, nil, func(scan func(...any) error) error {
				var a, d string
				err := scan(&a, &d)
				logged = append(logged, a+" "+d)
				return err
			})
		}); err != nil {
			t.Fatal(err)
		}
		if want := []string{`site.mail {"changed":["host","port","encryption","user","from","password"]}`, `site.mail {"changed":["name"]}`, `site.mail {"changed":["user","name","password"]}`,
			`site.mail {"changed":["user","password"]}`, `site.mail_off {}`}; !slices.Equal(logged, want) {
			t.Errorf("the log says\n%s", strings.Join(logged, "\n"))
		}
	})
}

func TestLinksNeedAnAddress(t *testing.T) {
	s, _ := testkit.Open(t, "")
	m := mailtest.New(t, nil)
	svc := New(s)
	t.Cleanup(svc.Stop)
	if err := s.DB.Read(t.Context(), svc.Ready); !errors.Is(err, ErrOff) {
		t.Error(err)
	}
	svc = with(t, s, m, StartTLS)
	if err := s.DB.Read(t.Context(), svc.Ready); err != nil {
		t.Error(err)
	}
	testkit.Settings(t, s, func(n *site.Settings) { n.URL = "" })
	if err := s.DB.Read(t.Context(), svc.Ready); !errors.Is(err, ErrNoAddress) {
		t.Error(err)
	}
	if err := svc.Send(t.Context(), letter); !errors.Is(err, ErrNoAddress) {
		t.Error(err)
	}
	// Whether the mail server works can be found out before that.
	if err := svc.Send(t.Context(), Letter{About: Trial, To: "rina@example.org", Name: "Rina Das", Language: "en"}); err != nil {
		t.Error(err)
	}
	if got := m.Next(); got.Subject != "A trial message from Test Trust" || !strings.HasPrefix(m.Heard(), "EHLO localhost") {
		t.Errorf("%+v", got)
	}
}

// TestLater: a message from the queue gets three tries, and no more than that.
func TestLater(t *testing.T) {
	s, clock := testkit.Open(t, "")
	send := func(l *Letter) func(context.Context) (*Letter, error) {
		return func(context.Context) (*Letter, error) { return l, nil }
	}
	quick := []time.Duration{time.Millisecond, time.Millisecond}
	quiet := func(t *testing.T, svc *Service) {
		t.Helper()
		for range 1000 {
			if messages, looks := svc.Waiting(); messages+looks == 0 {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("it goes on")
	}
	t.Run("the third try", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.Says["RCPT"] = []string{"451 later", "451 later", ""} })
		svc := with(t, s, m, StartTLS)
		svc.Again = quick
		svc.Later(send(&letter))
		if got := m.Next(); got.To != letter.To {
			t.Errorf("%+v", got)
		}
		quiet(t, svc)
		if m.Calls() != 3 || svc.Last().Failed != "mail_later" || svc.Last().SentAt == 0 {
			t.Error(m.Calls(), svc.Last())
		}
	})
	t.Run("no fourth one", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.Leaves = "MAIL" })
		svc := with(t, s, m, StartTLS)
		svc.Again = quick
		svc.Later(send(&letter))
		quiet(t, svc)
		if m.Calls() != 3 {
			t.Error(m.Calls())
		}
	})
	t.Run("not after a clear no", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.User, m.Password = "server", "another" })
		svc := with(t, s, m, StartTLS)
		if _, err := svc.Save(t.Context(), authz.System, mustSettings(t, svc), "wrong", ""); err != nil {
			t.Fatal(err)
		}
		svc.Again = quick
		svc.Later(send(&letter))
		quiet(t, svc)
		if m.Calls() != 1 {
			t.Error(m.Calls())
		}
	})
	t.Run("nothing to send", func(t *testing.T) {
		m := mailtest.New(t, nil)
		svc := with(t, s, m, StartTLS)
		svc.Later(send(nil))
		svc.Later(func(context.Context) (*Letter, error) { return &letter, errors.New("no") })
		quiet(t, svc)
		if m.Calls() != 0 {
			t.Error(m.Calls())
		}
	})
	t.Run("the queue is full, and the program stops", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.Hangs = "HELLO" })
		svc := with(t, s, m, StartTLS)
		var log bytes.Buffer
		usual := s.Log
		s.Log = slog.New(slog.NewTextHandler(&log, nil))
		defer func() { s.Log = usual }()
		began := time.Now()
		calls := func(want int) {
			t.Helper()
			for m.Calls() < want && time.Since(began) < 10*time.Second {
				time.Sleep(time.Millisecond)
			}
			time.Sleep(50 * time.Millisecond)
			if n := m.Calls(); n != want {
				t.Errorf("%d calls at once and not %d", n, want)
			}
		}
		var dropped atomic.Int32
		l := letter
		l.Done = func(_ context.Context, how How) error {
			if how != Lost {
				t.Error("it ended as", how)
			}
			dropped.Add(1)
			return nil
		}
		for range queued * 3 {
			svc.Later(send(&l))
		}
		calls(together)
		if messages, looks := svc.Waiting(); messages != queued || looks != 0 || dropped.Load() != queued*2 {
			t.Error(messages, looks, dropped.Load())
		}
		// Word of a changed password does not wait behind them.
		svc.Tell(send(&letter))
		calls(together + 1)
		svc.Stop()
		svc.Later(send(&letter)) // is no more than dropped
		messages, looks := svc.Waiting()
		if d := time.Since(began); d > 15*time.Second || messages+looks != 0 {
			t.Errorf("stopping took %v, and %d wait", d, messages+looks)
		}
		if n := strings.Count(log.String(), "too many messages"); n != 1 {
			t.Errorf("the log says %d times that there were too many", n)
		}
	})
	t.Run("the link ends while the letter waits", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.Says["RCPT"] = []string{"451 later", ""} })
		svc := with(t, s, m, StartTLS)
		svc.Again = quick
		asked, ended := 0, make(chan How, 1)
		l := letter
		l.Works = func(context.Context) (bool, error) { asked++; return asked == 1, nil }
		l.Done = func(_ context.Context, how How) error { ended <- how; return nil }
		svc.Later(send(&l))
		if how := <-ended; how != Lost {
			t.Error(how)
		}
		quiet(t, svc)
		if n := len(m.Messages()); n != 0 || m.Calls() != 1 {
			t.Errorf("%d messages in %d calls", n, m.Calls())
		}
	})
	t.Run("a letter is as old as its first try", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.Says["RCPT"] = []string{"451 later", ""} })
		svc := with(t, s, m, StartTLS)
		svc.Again = quick
		began, ended := clock.Now(), make(chan How, 1)
		l := letter
		l.Works = func(context.Context) (bool, error) { clock.Add(5 * time.Minute); return true, nil }
		l.Done = func(_ context.Context, how How) error { ended <- how; return nil }
		svc.Later(send(&l))
		if how := <-ended; how != Gone {
			t.Error(how)
		}
		if at, err := m.Next().Header.Date(); err != nil || at.Unix() != began.Unix() {
			t.Errorf("its date is %v and not %v (%v)", at, began, err)
		}
	})
	t.Run("nobody knows whether it went", func(t *testing.T) {
		m := mailtest.New(t, func(m *mailtest.Server) { m.Leaves = "END" })
		svc := with(t, s, m, StartTLS)
		svc.Again = quick
		ended := make(chan How, 1)
		l := letter
		l.Done = func(_ context.Context, how How) error { ended <- how; return nil }
		svc.Later(send(&l))
		if how := <-ended; how != Perhaps {
			t.Error(how)
		}
	})
}

// TestStrangersTakeNoPlaces: however many ask for what comes to nothing, real letters go out.
func TestStrangersTakeNoPlaces(t *testing.T) {
	s, _ := testkit.Open(t, "")
	m := mailtest.New(t, nil)
	svc := with(t, s, m, StartTLS)
	over := make(chan struct{})
	defer close(over)
	nothing := func(ctx context.Context) (*Letter, error) {
		select {
		case <-over:
		case <-ctx.Done():
		}
		return nil, nil
	}
	some := func(context.Context) (*Letter, error) { return &letter, nil }
	for range 5 * queued {
		svc.Later(nothing)
	}
	svc.Later(some)
	m.Next()
	for range looked {
		svc.Later(nothing)
	}
	if messages, looks := svc.Waiting(); looks != looked {
		t.Errorf("%d messages and %d looks", messages, looks)
	}
	svc.Tell(some)
	m.Next()
}

func mustSettings(t *testing.T, svc *Service) Settings {
	t.Helper()
	n, err := svc.Settings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestThePersonLeaves: a message that is on its way goes on when the page is closed.
func TestThePersonLeaves(t *testing.T) {
	s, _ := testkit.Open(t, "")
	m := mailtest.New(t, nil)
	svc := with(t, s, m, StartTLS)
	ctx, leave := context.WithCancel(t.Context())
	leave()
	if err := svc.Send(ctx, letter); err != nil {
		t.Fatal(err)
	}
	m.Next()
}
