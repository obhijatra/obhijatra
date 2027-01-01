// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"cmp"
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/mail"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// MailOut is the mail server through which this server sends. Its password never comes out.
type MailOut struct {
	// Set is false when e-mail is not set up. Most of the rest is then empty.
	Set         bool   `json:"set"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	User        string `json:"user"`
	HasPassword bool   `json:"has_password"`
	From        string `json:"from"`
	Name        string `json:"name"`
	// Address is the one of this server that stands in links. While it is empty, no links are sent.
	Address string `json:"address"`
	// SentAt and FailedAt are when a message went and when one did not, since the program was started, and
	// Failed is the code of why.
	SentAt   int64  `json:"sent_at"`
	FailedAt int64  `json:"failed_at"`
	Failed   string `json:"failed"`
	// Waiting is how many messages that nobody waits for are on their way, or until another try.
	Waiting  int    `json:"waiting"`
	Revision string `json:"revision"`
}

// MailIn sets up e-mail. Encryption is "tls", "starttls" or, for a program on this computer, "none". An empty
// password keeps the one that is there, as long as the host is the same.
type MailIn struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Encryption string `json:"encryption"`
	User       string `json:"user"`
	Password   string `json:"password"`
	From       string `json:"from"`
	Name       string `json:"name"`
	Revision   string `json:"revision"`
}

// ForgottenIn asks for a link for a new password.
type ForgottenIn struct {
	Email string `json:"email"`
}

// MailedOut says whether a message went. Why is the code of what was in the way, and Said what the mail server answered,
// in its own words, if it did; where its certificate was in the way, what this server found wrong with that. To ask
// again is a new attempt.
type MailedOut struct {
	Sent bool   `json:"sent"`
	Why  string `json:"why"`
	Said string `json:"said"`
}

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		switch {
		case errors.Is(err, mail.ErrOff), errors.Is(err, mail.ErrNoAddress):
			return Problem{Status: http.StatusConflict, Code: err.Error()}, true
		case errors.Is(err, mail.ErrPassword):
			return Invalid("password", "mail_password_again"), true
		}
		return Problem{}, false
	})
}

func (a *API) mailOut(n mail.Settings) MailOut {
	last := a.Mail.Last()
	waiting, _ := a.Mail.Waiting()
	return MailOut{n.Set(), n.Host, n.Port, n.Encryption, n.User, n.Secret != nil, n.From, n.Name, a.Site.Address(), last.SentAt, last.FailedAt, last.Failed, waiting, revisionOf(n)}
}

// sawMail lets r save only while the settings are as the page saw them.
func (r *Req) sawMail(revision string) {
	r.saw(revision, func(t *store.Tx) (string, error) {
		n, err := mail.Saved(t)
		return revisionOf(n), err
	})
}

// sendsMail says whether this server can send links.
func (a *API) sendsMail(ctx context.Context) (bool, error) {
	err := a.Site.DB.Read(ctx, a.Mail.Ready)
	if errors.Is(err, mail.ErrOff) || errors.Is(err, mail.ErrNoAddress) {
		return false, nil
	}
	return err == nil, err
}

// Whoever names the mail server can read every link that goes through it, and so become anybody on this server who asks
// for one. So that needs every right there is, as making a link for that person does (people.mayMake).
func (a *API) mailRoutes() {
	route(a, "GET /api/v1/settings/mail", Site(authz.SiteManage), func(r *Req, _ None) (MailOut, error) {
		n, err := a.Mail.Settings(r.Ctx())
		return a.mailOut(n), err
	})
	route(a, "PUT /api/v1/settings/mail", Site(authz.SiteManage).Whole().Confirmed(), func(r *Req, in MailIn) (MailOut, error) {
		n := mail.Settings{Host: strings.TrimSpace(in.Host), Port: in.Port, Encryption: in.Encryption, User: strings.TrimSpace(in.User),
			From: strings.TrimSpace(in.From), Name: strings.TrimSpace(in.Name)}
		f, why := n.Check()
		switch {
		case f != "":
			return MailOut{}, Invalid(f, why)
		case n.User == "" && in.Password != "":
			return MailOut{}, Invalid("user", "required")
		case utf8.RuneCountInString(in.Password) > 1024:
			return MailOut{}, Invalid("password", "length")
		}
		r.sawMail(in.Revision)
		n, err := a.Mail.Save(r.Ctx(), r.Who, n, in.Password, r.Origin.IP)
		return a.mailOut(n), err
	})
	route(a, "DELETE /api/v1/settings/mail", Site(authz.SiteManage).Whole().Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, a.Mail.Remove(r.Ctx(), r.Who, r.Origin.IP)
	})
	// To whoever asks, and nobody else: this is no way to write to others.
	route(a, "POST /api/v1/settings/mail/trial", Site(authz.SiteManage), func(r *Req, _ None) (MailedOut, error) {
		if !a.limit.allow("mail-trial|"+r.Account.ID, 5, 1.0/30) {
			return MailedOut{}, Problem{Status: 429, Code: "too_fast"}
		}
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			if n, err := mail.Saved(t); err != nil || !n.Set() {
				return cmp.Or(err, mail.ErrOff)
			}
			return audit.Append(t, a.Site.Clock.Ms(), r.Who, audit.Event{Action: "site.mail_trial", ObjectKind: "site", ObjectID: a.Site.ID, IP: r.Origin.IP})
		})
		if err != nil {
			return MailedOut{}, err
		}
		return a.mailNow(r, mail.Letter{About: mail.Trial, To: r.Account.Email, Name: r.Account.Name, Language: r.Account.Language})
	})
	// The answer is the same whether anybody has this address or not, and it comes before the server looks.
	route(a, "POST /api/v1/forgotten", Public(), func(r *Req, in ForgottenIn) (None, error) {
		if !a.limit.allow("forgotten|"+r.Origin.Network(), 10, 1.0/30) {
			return None{}, Problem{Status: 429, Code: "too_fast"}
		}
		email, err := people.CleanEmail(in.Email)
		if err != nil {
			return None{}, err
		}
		if err := a.Site.DB.Read(r.Ctx(), a.Mail.Ready); err != nil {
			return None{}, err
		}
		from := r.Origin
		a.Mail.Later(func(ctx context.Context) (*mail.Letter, error) {
			// Not while the answer is on its way, nor at a time that can be guessed: a link that is made keeps the
			// server busy for a moment, which whoever asked could measure.
			select {
			case <-time.After(50*time.Millisecond + rand.N(200*time.Millisecond)):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			l, err := a.People.Forgotten(ctx, email, from)
			if err != nil || l == nil {
				return nil, err
			}
			letter := a.linkLetter(mail.Forgot, l.To, l.Token)
			letter.Works = func(ctx context.Context) (bool, error) { return a.People.Works(ctx, l.Token) }
			letter.Done = func(ctx context.Context, how mail.How) error {
				if how == mail.Perhaps {
					return nil // it counts, and the one before goes on working
				}
				return a.People.ForgottenSent(ctx, l, how == mail.Gone)
			}
			return letter, nil
		})
		return None{}, nil
	})
}

// linkLetter is a letter with a link for a password. Its address is the one that the server knows for itself, never the
// one of a request: whoever asks could name a server of their own there, and get the link when it is opened.
func (a *API) linkLetter(about string, to store.Account, token string) *mail.Letter {
	return &mail.Letter{About: about, To: to.Email, Name: to.Name, Language: to.Language, Link: a.Site.Address() + welcome + token}
}

// mailNow sends a letter while somebody waits for it. That it did not go is an answer too.
func (a *API) mailNow(r *Req, l mail.Letter) (MailedOut, error) {
	err := a.Mail.Send(r.Ctx(), l)
	var f *mail.Failure
	switch {
	case errors.As(err, &f):
		return MailedOut{Why: f.Why.Error(), Said: f.Said}, nil
	case errors.Is(err, mail.ErrOff), errors.Is(err, mail.ErrNoAddress):
		return MailedOut{Why: err.Error()}, nil // since a moment ago
	}
	return MailedOut{Sent: err == nil}, err
}

// mailLink sends a link that is on the screen of whoever made it to the person whom it is for. The log has that
// before the message goes: a message cannot be taken back when it cannot be written down.
func (a *API) mailLink(r *Req, in TokenIn) (out MailedOut, err error) {
	person := r.Path("person")
	if !a.limit.allow("mail-link|"+person, 5, 1.0/120) {
		return out, Problem{Status: 429, Code: "too_fast"}
	}
	var to store.Account
	var about string
	err = a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
		if err := a.Mail.Ready(t); err != nil {
			return err
		}
		to, about, err = a.People.SendLink(t, r.Who, person, r.Project, in.Token, r.Origin)
		return err
	})
	if err != nil {
		return out, err
	}
	if about == mail.Reset && to.PasswordHash == "" {
		about = mail.Ended // whoever gets it has to hear why they cannot sign in any more
	}
	out, err = a.mailNow(r, *a.linkLetter(about, to, in.Token))
	if out.Sent {
		return out, nil
	}
	why := out.Why
	if err != nil {
		why = "internal" // it did not even come to the mail server
	}
	return out, errors.Join(err, a.People.LinkNotSent(r.Ctx(), person, r.Project, why))
}

// passwordChanged tells somebody that their password is another one now, if this server sends e-mail.
func (a *API) passwordChanged(acc store.Account) {
	if acc.Email == "" {
		return
	}
	a.Mail.Tell(func(ctx context.Context) (*mail.Letter, error) {
		if sends, err := a.sendsMail(ctx); err != nil || !sends {
			return nil, err
		}
		return &mail.Letter{About: mail.Changed, To: acc.Email, Name: acc.Name, Language: acc.Language}, nil
	})
}
