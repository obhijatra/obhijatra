// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/mail"
	"github.com/obhijatra/obhijatra/server/internal/mail/mailtest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

const publicAddress = "https://survey.example.org"

// mails sets up e-mail through a made-up mail server, as the owner does it on the page.
func (w *world) mails(owner *browser, change func(*mailtest.Server)) *mailtest.Server {
	w.t.Helper()
	m := mailtest.New(w.t, change)
	w.t.Cleanup(w.api.Mail.Stop)
	w.api.Mail.Roots = m.Roots
	w.api.Mail.Again = []time.Duration{time.Millisecond, time.Millisecond}
	testkit.Settings(w.t, w.s, func(n *site.Settings) { n.Name, n.URL = "Test Trust", publicAddress+"/" })
	owner.ok("PUT", "/api/v1/settings/mail", mailIn(m), nil)
	return m
}

func mailIn(m *mailtest.Server) MailIn {
	in := MailIn{Host: m.Host, Port: m.Port, Encryption: "starttls", User: m.User, Password: m.Password, From: "server@example.org"}
	if m.TLS {
		in.Encryption = "tls"
	}
	return in
}

// quiet waits until nothing is left to send, and then checks how many messages have arrived since the server started.
func (w *world) quiet(m *mailtest.Server, want int) {
	w.t.Helper()
	until(w.t, "the queue is empty", func() bool {
		messages, looks := w.api.Mail.Waiting()
		return messages+looks == 0
	})
	if got := m.Messages(); len(got) != want {
		w.t.Errorf("%d messages and not %d: %+v", len(got), want, got)
	}
}

// linkIn returns the token of the link in a message, and checks that it leads to this server.
func linkIn(t *testing.T, m mailtest.Message) string {
	t.Helper()
	for line := range strings.Lines(m.Text) {
		if token, ok := strings.CutPrefix(strings.TrimSpace(line), publicAddress+"/welcome#"); ok && token != "" {
			return token
		}
	}
	t.Fatalf("no link in %q", m.Text)
	return ""
}

func (w *world) account(email string) (a store.Account) {
	w.t.Helper()
	w.tx(func(t *store.Tx) (err error) {
		a, err = t.AccountByEmail(email)
		return err
	})
	return a
}

// nowhere checks that the database holds none of these words, in any form in which one can read them.
func (w *world) nowhere(words ...string) {
	w.t.Helper()
	for table, rows := range testkit.Rows(w.t, w.s.DB) {
		for _, row := range rows {
			for _, word := range words {
				if strings.Contains(row, word) {
					w.t.Errorf("%q lies in the table %s: %s", word, table, row)
				}
			}
		}
	}
}

func TestMailSettings(t *testing.T) {
	const page = "/api/v1/settings/mail"
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		other := w.as("Asha Paul", "people-manager", "")
		var out MailOut
		var me Me
		var status Status

		// Without e-mail nothing is offered, and nothing is missing.
		owner.ok("GET", page, nil, &out)
		owner.ok("GET", "/api/v1/me", nil, &me)
		w.browser().ok("GET", "/api/v1/status", nil, &status)
		if out.Set || out.Revision == "" || me.Site.Mail || status.Mail {
			t.Errorf("%+v, %v, %v", out, me.Site.Mail, status.Mail)
		}
		owner.fails("POST", page+"/trial", nil, "mail_off")
		w.browser().fails("POST", "/api/v1/forgotten", ForgottenIn{"rina.das@example.org"}, "mail_off")

		m := w.mails(owner, func(m *mailtest.Server) { m.User, m.Password = "sender", "a secret of the mail server" })
		// A way in by e-mail is offered once the server knows its own address.
		testkit.Settings(t, s, func(n *site.Settings) { n.URL = "" })
		w.browser().ok("GET", "/api/v1/status", nil, &status)
		if status.Mail {
			t.Error("links are offered that the server cannot write")
		}
		w.browser().fails("POST", "/api/v1/forgotten", ForgottenIn{"rina.das@example.org"}, "mail_no_address")
		testkit.Settings(t, s, func(n *site.Settings) { n.URL = publicAddress })
		owner.ok("GET", "/api/v1/me", nil, &me)
		w.browser().ok("GET", "/api/v1/status", nil, &status)
		if !me.Site.Mail || !status.Mail {
			t.Error("nobody learns that there is e-mail")
		}

		// Whoever may not change the server sees nothing of it, and the password is asked again.
		in := mailIn(m)
		in.Password, in.Name = "", "Survey"
		other.fails("GET", page, nil, "not_allowed")
		other.fails("PUT", page, in, "not_allowed")
		other.fails("DELETE", page, nil, "not_allowed")
		other.fails("POST", page+"/trial", nil, "not_allowed")
		c.Add(11 * time.Minute)
		owner.fails("PUT", page, in, "confirm_password")
		owner.fails("DELETE", page, nil, "confirm_password")
		owner.ok("POST", page+"/trial", nil, nil)
		owner.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)

		// The password stays when the field is empty, and no answer holds it.
		code, raw := owner.do("PUT", page, in)
		if code != 200 || strings.Contains(string(raw), "secret") {
			t.Errorf("%d %s", code, raw)
		}
		_, raw = owner.do("GET", page, nil)
		if err := json.Unmarshal(raw, &out); err != nil || strings.Contains(string(raw), "secret") {
			t.Errorf("%v %s", err, raw)
		}
		if !out.Set || !out.HasPassword || out.User != "sender" || out.Name != "Survey" || out.Address != publicAddress || out.SentAt == 0 || out.Failed != "" {
			t.Errorf("%+v", out)
		}
		w.nowhere("a secret of the mail server")
		if d := string(owner.logged("site.mail").Details); !strings.Contains(d, `"name"`) || strings.Contains(d, "Survey") {
			t.Error(d)
		}

		// What is wrong is said at its field.
		for _, x := range []struct {
			change func(*MailIn)
			code   string
		}{
			{func(in *MailIn) { in.Host = "smtp://mail.example.org" }, "host:mail_host"},
			{func(in *MailIn) { in.Host = "mail.example.org:25" }, "host:mail_host"},
			{func(in *MailIn) { in.Port = 0 }, "port:range"},
			{func(in *MailIn) { in.Encryption = "" }, "encryption:choice"},
			{func(in *MailIn) { in.Encryption, in.Host, in.User = "none", "mail.example.org", "" }, "encryption:mail_encrypt"},
			{func(in *MailIn) { in.Encryption = "none" }, "user:mail_user_plain"},
			{func(in *MailIn) { in.User, in.Password = "", "x" }, "user:required"},
			{func(in *MailIn) { in.Password = strings.Repeat("x", 1025) }, "password:length"},
			{func(in *MailIn) { in.From = "nobody" }, "from:email_invalid"},
			{func(in *MailIn) { in.From = "a@example.org>\r\nRCPT TO:<b@example.org" }, "from:email_invalid"},
			{func(in *MailIn) { in.Name = strings.Repeat("x", 101) }, "name:length"},
			// Somebody at a page that was left open must not get the password sent to a server of their own.
			{func(in *MailIn) { in.Host = "mail.example.com" }, "password:mail_password_again"},
		} {
			wrong := in
			x.change(&wrong)
			owner.fails("PUT", page, wrong, x.code)
		}

		owner.ok("DELETE", page, nil, nil)
		owner.logged("site.mail_off")
		out = MailOut{}
		owner.ok("GET", page, nil, &out)
		w.browser().ok("GET", "/api/v1/status", nil, &status)
		if out.Set || out.HasPassword || status.Mail {
			t.Errorf("%+v, %v", out, status.Mail)
		}
	})
}

func TestTrialMessage(t *testing.T) {
	const page = "/api/v1/settings/mail"
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, func(m *mailtest.Server) { m.TLS, m.User, m.Password = true, "sender", "guava" })
		trial := func() (out MailedOut) {
			t.Helper()
			c.Add(time.Minute) // keeps the speed limit out of the way
			owner.ok("POST", page+"/trial", nil, &out)
			return out
		}
		if out := trial(); !out.Sent || out.Why != "" {
			t.Errorf("%+v", out)
		}
		if got := m.Next(); got.To != "rina.das@example.org" || got.From != "server@example.org" || !got.Encrypted || !strings.Contains(got.Subject, "Test Trust") {
			t.Errorf("%+v", got)
		}
		owner.logged("site.mail_trial")

		// The mail server speaks for itself, except where it may have been told the password.
		m.Say("RCPT", "550 5.7.1 Relaying denied")
		if out := trial(); out.Sent || out.Why != "mail_relay" || !strings.Contains(out.Said, "Relaying denied") {
			t.Errorf("%+v", out)
		}
		m.Say("RCPT", "")
		in := mailIn(m)
		in.Password = "a guess"
		owner.ok("PUT", page, in, nil)
		if out := trial(); out.Sent || out.Why != "mail_login" || strings.Contains(out.Said, "guess") {
			t.Errorf("%+v", out)
		}
		var now MailOut
		if owner.ok("GET", page, nil, &now); now.Failed != "mail_login" || now.FailedAt <= now.SentAt {
			t.Errorf("%+v", now)
		}
		w.api.Mail.Roots = nil // now the certificate comes from nobody whom this computer knows
		if out := trial(); out.Sent || out.Why != "mail_certificate_authority" {
			t.Errorf("%+v", out)
		}
		m.Close()
		if out := trial(); out.Sent || out.Why != "mail_refused" {
			t.Errorf("%+v", out)
		}

		// Nobody rings at a mail server all day long with this.
		n := 0
		for owner.code("POST", page+"/trial", nil) == "" {
			if n++; n > 10 {
				t.Fatal("there is no limit")
			}
		}
		owner.fails("POST", page+"/trial", nil, "too_fast")
	})
}

func TestInvitationByEmail(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		p := testkit.Project(t, s, "Water")
		lead := w.as("Asha Paul", "supervisor", p)
		add := func(name, email, language string) (out Person) {
			t.Helper()
			owner.ok("POST", "/api/v1/people", PersonNew{Name: name, Email: email, Language: language}, &out)
			return out
		}
		mina, karim := add("মিনা রায়", "mina.roy@example.org", "bn"), add("Karim Ali", "karim.ali@example.org", "en")
		one, two := "/api/v1/people/"+mina.ID+"/link", "/api/v1/people/"+karim.ID+"/link"
		token := owner.link(one)
		c.Add(time.Minute)
		var out MailedOut
		if owner.ok("POST", one+"/mail", TokenIn{token}, &out); !out.Sent {
			t.Fatalf("%+v", out)
		}
		got := m.Next()
		if got.To != "mina.roy@example.org" || linkIn(t, got) != token || !strings.Contains(got.Text, mina.Name) || !strings.Contains(got.Header.Get("Content-Language"), "bn") {
			t.Errorf("%+v", got)
		}
		if e := owner.logged("account.link_mailed"); e.ObjectID != mina.ID || e.ActorName != "Rina Das" || strings.Contains(string(e.Details), token) {
			t.Errorf("%+v", e)
		}
		w.nowhere(token)

		// Only the link that was made for this person goes to them, and only while it works.
		owner.fails("POST", two+"/mail", TokenIn{token}, "code_invalid")
		owner.fails("POST", one+"/mail", TokenIn{"something else"}, "code_invalid")
		owner.fails("POST", one+"/mail", TokenIn{"https://elsewhere.example.com"}, "code_invalid")
		lead.fails("POST", one+"/mail", TokenIn{token}, "not_allowed")
		w.browser().fails("POST", one+"/mail", TokenIn{token}, "sign_in")
		// Nor does somebody send a link that they may not make, should they have got hold of one.
		rina := "/api/v1/people/" + w.account("rina.das@example.org").ID + "/link"
		w.as("Nasrin Akter", "people-manager", "").fails("POST", rina+"/mail", TokenIn{owner.link(rina)}, "not_allowed")
		w.browser().ok("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, nil)
		owner.fails("POST", one+"/mail", TokenIn{token}, "code_invalid")
		late := owner.link(two)
		c.Add(8 * 24 * time.Hour)
		owner = w.signInAgain("rina.das@example.org")
		owner.fails("POST", two+"/mail", TokenIn{late}, "code_invalid")
		w.quiet(m, 1) // a first password is no news to whoever chose it

		// When the mail server says no, the link can still be copied, and the log does not say that it went.
		m.Say("END", "554 5.7.1 looks like spam")
		token = owner.link(two)
		if owner.ok("POST", two+"/mail", TokenIn{token}, &out); out.Sent || out.Why != "mail_rejected" || !strings.Contains(out.Said, "spam") {
			t.Errorf("%+v", out)
		}
		if e := owner.logged("account.link_not_mailed"); e.ObjectID != karim.ID || !strings.Contains(string(e.Details), "mail_rejected") || strings.Contains(string(e.Details), "spam") {
			t.Errorf("%+v", e)
		}
		m.Say("END", "")
		w.browser().ok("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, nil)
		w.quiet(m, 1)
		// Nor does it say so when this server itself could not begin: here it cannot read the password it has saved.
		damage := func(to []byte) (was []byte) {
			if err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
				saved, err := mail.Saved(tx)
				was, saved.Secret = saved.Secret, to
				return errors.Join(err, tx.PutSetting("site.mail", saved, s.Clock.Ms()))
			}); err != nil {
				t.Fatal(err)
			}
			return was
		}
		was := damage([]byte("not what was saved"))
		token = owner.link(one)
		owner.fails("POST", one+"/mail", TokenIn{token}, "internal")
		if e := owner.logged("account.link_not_mailed"); e.ObjectID != mina.ID || !strings.Contains(string(e.Details), "internal") {
			t.Errorf("%+v", e)
		}
		damage(was)

		// In a project: those who look after its people, for its people.
		leads := w.as("Nadia Islam", "project-manager", p)
		var member Person
		leads.ok("POST", "/api/v1/projects/"+p+"/team", PersonNew{Name: "Habib Mia", Email: "habib.mia@example.org", Roles: []RoleIn{{Role: "collector"}}}, &member)
		team := "/api/v1/projects/" + p + "/team/"
		token = leads.link(team + member.ID + "/link")
		if leads.ok("POST", team+member.ID+"/link/mail", TokenIn{token}, &out); !out.Sent {
			t.Errorf("%+v", out)
		}
		if got := m.Next(); got.To != "habib.mia@example.org" || linkIn(t, got) != token {
			t.Errorf("%+v", got)
		}
		if e := owner.logged("account.link_mailed"); e.ObjectID != member.ID || e.Project != p || e.ActorName != "Nadia Islam" {
			t.Errorf("%+v", e)
		}
		leads.fails("POST", team+karim.ID+"/link/mail", TokenIn{token}, "not_found")
		lead = w.signInAgain("asha.paul@example.org")
		lead.fails("POST", team+member.ID+"/link/mail", TokenIn{token}, "not_allowed")
	})
}

// A lost answer, an impatient finger and a hanging mail server send one message, and only so many in an hour.
func TestOneMessageForOneLink(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		path := "/api/v1/people/" + mina.ID + "/link"
		token := owner.link(path)
		attempt, body := id.New(), `{"token":"`+token+`"}`
		for range 3 {
			if status, out := owner.again(attempt, "POST "+path+"/mail", asJSON, body); status != 200 || !strings.Contains(out, `"sent":true`) {
				t.Errorf("%d %s", status, out)
			}
		}
		w.quiet(m, 1)
		// Another message with the same link is a wish of its own. There are so many of them.
		n := 1
		for owner.code("POST", path+"/mail", TokenIn{token}) == "" {
			if n++; n > 10 {
				t.Fatal("there is no limit")
			}
		}
		if owner.fails("POST", path+"/mail", TokenIn{token}, "too_fast"); n != 5 {
			t.Errorf("%d messages", n)
		}
		w.quiet(m, n)
	})
}

// forget asks for a link for a new password, and checks that the answer is the one that everybody gets.
func (b *browser) forget(email string) {
	b.t.Helper()
	status, body := b.do("POST", "/api/v1/forgotten", ForgottenIn{email})
	if status != http.StatusNoContent || len(body) > 0 {
		b.t.Errorf("%s: %d %s", email, status, body)
	}
}

// reads returns whose link this is, or the code of why it does not work.
func (w *world) reads(token string) string {
	w.t.Helper()
	a, err := w.api.People.Invitation(w.t.Context(), token)
	if err != nil {
		return err.Error()
	}
	return a.Email
}

func TestForgottenPassword(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		testkit.Person(t, s, "Mina Roy", "", "")
		const email = "mina.roy@example.org"
		w.tx(func(tx *store.Tx) error {
			a, err := tx.AccountByEmail(email)
			a.Language = "bn"
			if err == nil {
				err = tx.UpdateAccount(a)
			}
			return err
		})
		inside := w.signInAgain(email)
		login := func(password string) string {
			t.Helper()
			return w.browser().code("POST", "/api/v1/login", LoginIn{Email: email, Password: password})
		}

		b := w.browser()
		b.forget("  Mina.Roy@Example.org ")
		got := m.Next()
		token := linkIn(t, got)
		if got.To != email || got.Header.Get("Content-Language") != "bn" || !strings.Contains(got.Subject, "পাসওয়ার্ড") {
			t.Errorf("%+v", got)
		}
		if e := owner.logged("account.forgot_link"); e.ObjectID != w.account(email).ID || e.IP == "" || e.ActorName == "Mina Roy" || strings.Contains(string(e.Details), "mina") {
			t.Errorf("%+v", e)
		}
		w.nowhere(token)
		// Until the link is used, nothing is different: whoever asked may be a stranger.
		if got := login(testkit.Password); got != "" {
			t.Errorf("%q", got)
		}
		inside.ok("GET", "/api/v1/me", nil, nil)
		if got := w.reads(token); got != email {
			t.Errorf("%q", got)
		}

		// It works once, the old password has ended, and every browser is signed out.
		b.ok("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, nil)
		b.ok("GET", "/api/v1/me", nil, nil)
		inside.fails("GET", "/api/v1/me", nil, "sign_in")
		b.fails("POST", "/api/v1/invitation/accept", AcceptIn{token, "eight green coconuts"}, "code_invalid")
		if old, now := login(testkit.Password), login(goodPassword); old != "login_failed" || now != "" {
			t.Errorf("%q, %q", old, now)
		}
		// Its owner hears of it, without a link.
		if got := m.Next(); got.To != email || strings.Contains(got.Text, "#") || !strings.Contains(got.Text, publicAddress) || got.Header.Get("Content-Language") != "bn" {
			t.Errorf("%+v", got)
		}

		// It works for an hour, and only the newest one.
		c.Add(time.Hour)
		b.forget(email)
		first := linkIn(t, m.Next())
		c.Add(time.Minute)
		b.forget(email)
		second := linkIn(t, m.Next())
		until(t, "the earlier link has ended", func() bool { return w.reads(first) == "code_invalid" })
		if got := w.reads(second); got != email {
			t.Errorf("%q", got)
		}
		c.Add(time.Hour + time.Second)
		if got := w.reads(second); got != "code_invalid" {
			t.Errorf("after an hour: %q", got)
		}
		b.fails("POST", "/api/v1/invitation/accept", AcceptIn{second, goodPassword}, "code_invalid")

		// A link from the people who look after the accounts goes on working, whatever a stranger asks for.
		owner = w.signInAgain("rina.das@example.org")
		made := owner.link("/api/v1/people/" + w.account(email).ID + "/link")
		b.forget(email)
		last := linkIn(t, m.Next())
		if one, other := w.reads(made), w.reads(last); one != email || other != email {
			t.Errorf("%q, %q", one, other)
		}
		b.ok("POST", "/api/v1/invitation/accept", AcceptIn{last, "eight green coconuts"}, nil)
		m.Next()
		if got := w.reads(made); got != "code_invalid" {
			t.Errorf("a link outlived the password that it was for: %q", got)
		}
		w.quiet(m, 6)
	})
}

// The link proves the mailbox and not the second step: whoever reads somebody's mail is not inside yet.
func TestForgottenPasswordKeepsTheSecondStep(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		var start SecondStepStart
		owner.ok("POST", "/api/v1/me/second-step", nil, &start)
		acc := w.account("rina.das@example.org")
		secret, err := s.Keys.DecryptSecret("accounts|totp_secret|"+acc.ID, acc.TOTPSecret)
		if err != nil {
			t.Fatal(err)
		}
		owner.ok("POST", "/api/v1/me/second-step/confirm", CodeIn{crypto.TOTPNow(secret, c.Now())}, nil)
		c.Add(time.Minute)

		b := w.browser()
		b.forget(acc.Email)
		b.fails("POST", "/api/v1/invitation/accept", AcceptIn{linkIn(t, m.Next()), goodPassword}, "second_step_needed")
		b.fails("GET", "/api/v1/me", nil, "sign_in")
		in := LoginIn{Email: acc.Email, Password: goodPassword}
		b.fails("POST", "/api/v1/login", in, "second_step_needed")
		in.Code = crypto.TOTPNow(secret, c.Now())
		b.ok("POST", "/api/v1/login", in, nil)
		m.Next() // word of the new password
		w.quiet(m, 2)
	})
}

// Whoever asks learns nothing: not whether somebody has an account, and not whether a message went.
func TestForgottenPasswordTellsNothing(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		for _, name := range []string{"Mina Roy", "Karim Ali", "Salma Khan", "Habib Mia"} {
			testkit.Person(t, s, name, "", "")
		}
		karim := w.account("karim.ali@example.org")
		owner.ok("PUT", "/api/v1/people/"+karim.ID, PersonIn{Name: karim.Name, Email: karim.Email, Language: "en", Status: "disabled"}, nil)
		owner.ok("POST", "/api/v1/people/"+w.account("salma.khan@example.org").ID+"/link", LinkIn{EndOld: true}, nil)
		owner.ok("POST", "/api/v1/people", PersonNew{Name: "Nadia Islam", Email: "nadia.islam@example.org", Language: "en"}, nil)

		// whole is the answer as it is on the line, except for the time.
		whole := func(email string) string {
			t.Helper()
			r, err := http.NewRequestWithContext(t.Context(), "POST", w.srv.URL+"/api/v1/forgotten", strings.NewReader(`{"email":"`+email+`"}`))
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("X-Obhijatra", "1")
			r.Header.Set("Content-Type", asJSON)
			r.Host = "elsewhere.example.com" // whoever asks may name any server here
			res, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			res.Header.Del("Date")
			return fmt.Sprint(res.Status, res.ContentLength, res.Header)
		}
		known := whole("mina.roy@example.org")
		if got := m.Next(); got.To != "mina.roy@example.org" || linkIn(t, got) == "" || strings.Contains(got.Raw, "elsewhere") {
			t.Errorf("%+v", got)
		}
		// Nobody, somebody switched off, one without a password yet, and one whose password an administrator ended.
		for _, email := range []string{"nobody@example.org", "karim.ali@example.org", "nadia.islam@example.org", "salma.khan@example.org"} {
			if got := whole(email); got != known {
				t.Errorf("%s: %s and not %s", email, got, known)
			}
		}
		w.quiet(m, 1)
		if strings.HasPrefix(known, "204") == false {
			t.Error(known)
		}

		// The mail server hangs, and nobody has to wait for that, nor sees it.
		m.Hang("MAIL")
		began := time.Now()
		b := w.browser()
		b.forget("habib.mia@example.org")
		if d := time.Since(began); d > testkit.Allowed(2*time.Second) {
			t.Errorf("the answer took %v", d)
		}
		until(t, "the message is on its way", func() bool { return m.Calls() == 2 })
		var out MailOut
		if owner.ok("GET", "/api/v1/settings/mail", nil, &out); out.Waiting != 1 {
			t.Errorf("%+v", out)
		}
	})
}

// Strangers who know an address can ask as often as they like. They fill no mailbox, sign nobody out and keep nobody
// from a new password.
func TestForgottenPasswordIsNoWeapon(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		testkit.Person(t, s, "Mina Roy", "", "")
		testkit.Person(t, s, "Karim Ali", "", "")
		const email = "mina.roy@example.org"
		inside := w.signInAgain(email)

		// From one network: so many, whoever they name, and then the same for everybody there.
		one := w.from("198.51.100.7")
		for i := range 10 {
			one.forget(fmt.Sprintf("nobody%d@example.org", i))
		}
		one.fails("POST", "/api/v1/forgotten", ForgottenIn{email}, "too_fast")
		one.fails("POST", "/api/v1/forgotten", ForgottenIn{"nobody@example.org"}, "too_fast")
		w.quiet(m, 0)

		// From many networks: three messages in an hour, and not one more. The newest link works, and goes on working for
		// as long as no other is made, so there is always one.
		flood := func(n int) {
			t.Helper()
			for i := range n {
				w.from(fmt.Sprintf("203.0.%d.%d", 113+i/250, i%250+1)).forget(email)
			}
		}
		newest := ""
		for range 3 {
			c.Add(time.Second)
			flood(1)
			before := newest
			newest = linkIn(t, m.Next())
			until(t, "the earlier link has ended", func() bool { return before == "" || w.reads(before) == "code_invalid" })
		}
		flood(60)
		w.quiet(m, 3)
		// Somebody else is not held up by that.
		w.from("192.0.2.1").forget("karim.ali@example.org")
		if got := m.Next(); got.To != "karim.ali@example.org" {
			t.Errorf("%+v", got)
		}
		c.Add(59 * time.Minute)
		flood(5)
		w.quiet(m, 4)
		if got := w.reads(newest); got != email {
			t.Errorf("the newest link: %q", got)
		}
		// The person has noticed nothing, except in the mailbox.
		inside.ok("GET", "/api/v1/me", nil, nil)
		c.Add(2 * time.Minute)
		flood(5)
		w.quiet(m, 7) // all at the same moment, so none of the three ends another

		// A clock that is set back does not stop it for years.
		c.Add(-48 * time.Hour)
		flood(5)
		w.quiet(m, 10)
		c.Add(48 * time.Hour)

		w.from("192.0.2.9").ok("POST", "/api/v1/login", LoginIn{Email: email, Password: testkit.Password}, nil)
	})
}

func TestWordOfANewPassword(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		mina := w.as("Mina Roy", "", "")
		mina.ok("POST", "/api/v1/me/password", PasswordIn{testkit.Password, goodPassword}, nil) // without e-mail it works as ever
		m := w.mails(owner, nil)
		mina.ok("POST", "/api/v1/me/password", PasswordIn{goodPassword, testkit.Password}, nil)
		if got := m.Next(); got.To != "mina.roy@example.org" || !strings.Contains(got.Text, "Mina Roy") || strings.Contains(got.Text, testkit.Password) {
			t.Errorf("%+v", got)
		}
		mina.fails("POST", "/api/v1/me/password", PasswordIn{"a guess", goodPassword}, "current:password_wrong")
		mina.fails("POST", "/api/v1/me/password", PasswordIn{testkit.Password, "short"}, "password:password_short")
		// By a link that an administrator has made, too.
		token := owner.link("/api/v1/people/" + w.account("mina.roy@example.org").ID + "/link")
		w.browser().ok("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, nil)
		m.Next()
		w.quiet(m, 2)
	})
}

// Many mail servers turn a sender whom they do not know away for the first minutes. Whoever asks again in the meantime
// gets the newer message first, and never an older one with a link that has ended.
func TestNoLateMessageWithADeadLink(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		w.api.Mail.Again = []time.Duration{300 * time.Millisecond, time.Second}
		testkit.Person(t, s, "Mina Roy", "", "")
		const email = "mina.roy@example.org"
		m.Say("RCPT", "451 4.7.1 come back later", "")
		w.browser().forget(email)
		until(t, "the first message was turned away", func() bool { return m.Calls() == 1 })
		c.Add(4 * time.Minute)
		w.browser().forget(email)
		token := linkIn(t, m.Next())
		w.quiet(m, 1)
		if got := w.reads(token); got != email || m.Calls() != 2 {
			t.Errorf("%q after %d calls", got, m.Calls())
		}
	})
}

// What never arrived ends nothing and is hardly counted: the earlier link goes on working, and once the mail server is
// put right there is another one.
func TestMessagesThatNeverWent(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		testkit.Person(t, s, "Mina Roy", "", "")
		const email = "mina.roy@example.org"
		forget := func() {
			t.Helper()
			c.Add(time.Minute)
			w.browser().forget(email)
			until(t, "the queue is empty", func() bool {
				messages, looks := w.api.Mail.Waiting()
				return messages+looks == 0
			})
		}
		forget()
		arrived := linkIn(t, m.Next())
		m.Say("MAIL", "554 5.7.0 your quota is used up")
		calls := m.Calls()
		for range 6 {
			forget()
		}
		// It is not asked without end: a stranger could go on with that.
		if n := m.Calls() - calls; n < 2 || n > 4 {
			t.Errorf("%d more calls in six minutes", n)
		}
		if got := w.reads(arrived); got != email {
			t.Errorf("the link that arrived: %q", got)
		}
		m.Say("MAIL", "")
		c.Add(5 * time.Minute)
		forget()
		newest := linkIn(t, m.Next())
		if old, now := w.reads(arrived), w.reads(newest); old != "code_invalid" || now != email {
			t.Errorf("%q, %q", old, now)
		}
		// A message that may have gone counts like one that did.
		c.Add(time.Hour)
		m.Leave("END")
		calls = m.Calls()
		for range 6 {
			forget()
		}
		if n := m.Calls() - calls; n != 9 {
			t.Errorf("%d calls for three messages with three tries each", n)
		}
	})
}

// Somebody who may change the settings of the site, and nothing else, must not become an owner with that: whoever names
// the mail server or the address of the server gets every link for a password.
func TestOnlyWhoMayDoEverythingSaysWhereLinksGo(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		const page = "/api/v1/settings/mail"
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		role := func(name string, can ...authz.Cap) string {
			t.Helper()
			var r RoleOut
			owner.ok("POST", "/api/v1/roles", RoleSave{Scope: "site", Name: name, Can: can}, &r)
			return r.ID
		}
		helper := w.as("Karim Ali", role("IT helper", authz.SiteManage), "")
		nearly := w.as("Nadia Islam", role("Nearly everything", slices.DeleteFunc(authz.Every(), func(c authz.Cap) bool { return c == authz.BackupManage })...), "")
		// An owner for a week could go on reading the links after that.
		sima, _ := testkit.Person(t, s, "Sima Sen", "", "")
		w.holds(sima.ID, authz.RoleOwner, "", authz.AllRows, c.Now().Add(7*24*time.Hour).UnixMilli())
		second := w.as("Mina Roy", role("Everything", authz.Every()...), "")

		thief := mailtest.New(t, nil)
		for name, x := range map[string]struct {
			who *browser
			may bool
		}{"helper": {helper, false}, "nearly everything": {nearly, false}, "for a week": {w.signIn(sima), false}, "every right": {second, true}, "owner": {owner, true}} {
			var me Me
			x.who.ok("GET", "/api/v1/me", nil, &me)
			if me.Whole != x.may {
				t.Errorf("%s: the page learns %v", name, me.Whole)
			}
			var now Settings
			x.who.ok("GET", "/api/v1/settings", nil, &now)
			other := now
			other.URL = "https://thief.example.com"
			if x.may {
				x.who.ok("PUT", "/api/v1/settings", other, &now)
				now.URL = publicAddress
				x.who.ok("PUT", "/api/v1/settings", now, nil)
				x.who.ok("PUT", page, mailIn(m), nil)
				continue
			}
			x.who.fails("PUT", page, mailIn(thief), "not_allowed")
			x.who.fails("DELETE", page, nil, "not_allowed")
			x.who.fails("PUT", "/api/v1/settings", other, "url:address_whole")
			other.URL = "" // then it is the one of a request
			x.who.fails("PUT", "/api/v1/settings", other, "url:address_whole")
			// The rest of the settings is theirs to change, and so is a look whether e-mail works.
			now.SessionHours++
			x.who.ok("PUT", "/api/v1/settings", now, nil)
			x.who.ok("GET", page, nil, nil)
			x.who.ok("POST", page+"/trial", nil, nil)
			m.Next()
		}

		w.browser().forget("rina.das@example.org")
		if got := m.Next(); got.To != "rina.das@example.org" || linkIn(t, got) == "" || thief.Calls() > 0 {
			t.Errorf("%+v, %d calls at the thief's", got, thief.Calls())
		}
	})
}

// Somebody else knows the password: it ends now, and not when its owner finds the time to choose another.
func TestEndThePasswordWithALink(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		water := testkit.Project(t, s, "Water")
		mina := w.as("Mina Roy", "project-manager", water)
		program, key := w.program(mina, water, authz.FormRead)
		others, _ := w.program(owner, water, authz.FormRead)
		acc := w.account("mina.roy@example.org")
		path := "/api/v1/people/" + acc.ID + "/link"
		login := LoginIn{Email: acc.Email, Password: testkit.Password}

		// Without the tick everything stays until the link is used.
		earlier := owner.link(path)
		mina.ok("GET", "/api/v1/me", nil, nil)
		program.ok("GET", "/api/v1/projects/"+water, nil, nil)
		w.browser().ok("POST", "/api/v1/login", login, nil)

		var l LinkOut
		owner.ok("POST", path, LinkIn{EndOld: true}, &l)
		_, token, _ := strings.Cut(l.URL, "#")
		mina.fails("GET", "/api/v1/me", nil, "sign_in")
		w.browser().fails("POST", "/api/v1/login", login, "login_failed")
		if got := w.reads(earlier); got != "code_invalid" {
			t.Errorf("%q", got)
		}
		// Whoever knows a password can make a key with it, so the keys end too. Those of others go on.
		program.fails("GET", "/api/v1/projects/"+water, nil, "api_key_invalid")
		others.ok("GET", "/api/v1/projects/"+water, nil, nil)
		if e := owner.logged("key.revoked"); e.ObjectID != key || e.ActorName != "Rina Das" {
			t.Errorf("%+v", e)
		}
		if e := owner.logged("account.password_ended"); e.ObjectID != acc.ID || e.ActorName != "Rina Das" {
			t.Errorf("%+v", e)
		}
		var p Person
		if owner.ok("GET", "/api/v1/people/"+acc.ID, nil, &p); p.CanSignIn {
			t.Error("the page says that they can sign in")
		}
		b := w.browser()
		b.ok("POST", "/api/v1/invitation/accept", AcceptIn{token, goodPassword}, nil)
		b.ok("GET", "/api/v1/me", nil, nil)

		// Nobody does it to themselves, and the server keeps somebody who can look after it.
		rina := w.account("rina.das@example.org")
		owner.fails("POST", "/api/v1/people/"+rina.ID+"/link", LinkIn{EndOld: true}, "own_password")
		owner.ok("GET", "/api/v1/me", nil, nil)
		managers := w.as("Asha Paul", "people-manager", "")
		managers.fails("POST", "/api/v1/people/"+rina.ID+"/link", LinkIn{EndOld: true}, "not_allowed")
		owner.ok("GET", "/api/v1/me", nil, nil)

		// For somebody who has none there is nothing to end.
		var fresh Person
		owner.ok("POST", "/api/v1/people", PersonNew{Name: "Karim Ali", Email: "karim.ali@example.org", Language: "en"}, &fresh)
		if owner.ok("POST", "/api/v1/people/"+fresh.ID+"/link", LinkIn{EndOld: true}, &l); l.Kind != "invite" {
			t.Errorf("%+v", l)
		}
		if e := owner.logged("account.password_ended"); e.ObjectID != acc.ID {
			t.Errorf("%+v", e)
		}
	})
}

// A link may have gone to the mailbox of a stranger because somebody mistyped the address. Putting that right ends it.
func TestAnotherAddressEndsTheLinks(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var p Person
		owner.ok("POST", "/api/v1/people", PersonNew{Name: "Mina Roy", Email: "mina.ray@example.org", Language: "en"}, &p)
		token := owner.link("/api/v1/people/" + p.ID + "/link")
		in := PersonIn{Name: "Mina Roi", Email: p.Email, Language: "en", Status: "active"}
		owner.ok("PUT", "/api/v1/people/"+p.ID, in, nil)
		if got := w.reads(token); got != "mina.ray@example.org" {
			t.Errorf("another name ended it: %q", got)
		}
		in.Email = "mina.roy@example.org"
		owner.ok("PUT", "/api/v1/people/"+p.ID, in, nil)
		if got := w.reads(token); got != "code_invalid" {
			t.Errorf("%q", got)
		}

		// A link after a forgotten password lies in the mailbox of the earlier address too.
		w.browser().ok("POST", "/api/v1/invitation/accept", AcceptIn{owner.link("/api/v1/people/" + p.ID + "/link"), goodPassword}, nil)
		m := w.mails(owner, nil)
		w.browser().forget(in.Email)
		token = linkIn(t, m.Next())
		in.Name = "Mina Roy"
		owner.ok("PUT", "/api/v1/people/"+p.ID, in, nil)
		if got := w.reads(token); got != in.Email {
			t.Errorf("another name ended it: %q", got)
		}
		in.Email = "mina@example.org"
		owner.ok("PUT", "/api/v1/people/"+p.ID, in, nil)
		if got := w.reads(token); got != "code_invalid" {
			t.Errorf("the link for a forgotten password: %q", got)
		}
	})
}

// An administrator often makes a link because an earlier one has got into the wrong hands. The page says that it ends.
func TestALinkEndsTheEarlierOnes(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		path := "/api/v1/people/" + mina.ID + "/link"
		earlier := owner.link(path)
		w.browser().forget(mina.Email)
		forgot := linkIn(t, m.Next())
		w.quiet(m, 1)
		if one, other := w.reads(earlier), w.reads(forgot); one != mina.Email || other != mina.Email {
			t.Errorf("%q, %q", one, other)
		}
		newest := owner.link(path)
		for _, token := range []string{earlier, forgot} {
			if got := w.reads(token); got != "code_invalid" {
				t.Errorf("an earlier link: %q", got)
			}
		}
		if got := w.reads(newest); got != mina.Email {
			t.Errorf("%q", got)
		}
	})
}

// Whoever has lost their password this way hears of it, has time to read that, and stays somebody whom the server knows.
func TestThePersonHearsThatThePasswordEnded(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		m := w.mails(owner, nil)
		mina, _ := testkit.Person(t, s, "Mina Roy", "", "")
		page := "/api/v1/people/" + mina.ID
		send := func(in LinkIn) (l LinkOut, got mailtest.Message) {
			t.Helper()
			owner.ok("POST", page+"/link", in, &l)
			_, token, _ := strings.Cut(l.URL, "#")
			var out MailedOut
			if owner.ok("POST", page+"/link/mail", TokenIn{token}, &out); !out.Sent {
				t.Errorf("%+v", out)
			}
			return l, m.Next()
		}
		ended := func() bool {
			t.Helper()
			var p Person
			owner.ok("GET", page, nil, &p)
			return p.PasswordEnded
		}
		tells := func(x mailtest.Message) bool { return strings.Contains(x.Text, "has ended your old password") }

		if _, got := send(LinkIn{}); tells(got) || ended() {
			t.Errorf("the password has not ended: %q", got.Text)
		}
		l, got := send(LinkIn{EndOld: true})
		if !tells(got) || l.Kind != "reset" || l.ExpiresAt != c.Now().Add(7*24*time.Hour).UnixMilli() || !ended() {
			t.Errorf("%+v: %q", l, got.Text)
		}
		c.Add(6 * 24 * time.Hour) // over a long weekend
		if got := w.reads(linkIn(t, got)); got != mina.Email {
			t.Errorf("%q", got)
		}
		c.Add(2 * 24 * time.Hour)
		owner = w.signInAgain("rina.das@example.org")
		l, got = send(LinkIn{})
		if !tells(got) || l.Kind != "reset" {
			t.Errorf("the next link, %s, is for somebody new: %q", l.Kind, got.Text)
		}
		owner.logged("account.reset_link")
		w.browser().ok("POST", "/api/v1/invitation/accept", AcceptIn{linkIn(t, got), goodPassword}, nil)
		if got := m.Next(); !strings.Contains(got.Subject, "was changed") || ended() {
			t.Errorf("%+v", got)
		}
		if l, got := send(LinkIn{}); tells(got) || l.ExpiresAt != c.Now().Add(24*time.Hour).UnixMilli() {
			t.Errorf("%+v: %q", l, got.Text)
		}
	})
}
