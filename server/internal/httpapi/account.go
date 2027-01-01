// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Status is what the sign-in page needs before anyone has signed in.
type Status struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	SetupNeeded bool     `json:"setup_needed"`
	Languages   []string `json:"languages"`
	// Mail says that this server sends e-mail, so a link for a forgotten password can be asked for.
	Mail bool `json:"mail"`
}

// SetupIn sets up a new server.
type SetupIn struct {
	Code         string `json:"code"`
	Organisation string `json:"organisation"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	Language     string `json:"language"`
}

// LoginIn signs a person in. Code is from an authenticator app, or a recovery code.
type LoginIn struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Code     string `json:"code,omitempty"`
}

// Me describes the signed-in person.
type Me struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Language string `json:"language"`
	// SecondStep is on when an authenticator app is in use.
	SecondStep bool `json:"second_step"`
	// MustAddSecondStep means the server's settings ask this person to switch it on.
	MustAddSecondStep bool `json:"must_add_second_step"`
	// Can lists what the person may do on the whole site.
	Can []authz.Cap `json:"can"`
	// Whole means everything, for good, as authz.Whole says: only then may they change the address and the mail server.
	Whole bool   `json:"whole"`
	Site  MeSite `json:"site"`
}

// MeSite is what every signed-in person may know about the server.
type MeSite struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Fingerprint string   `json:"fingerprint"`
	Version     string   `json:"version"`
	Languages   []string `json:"languages"`
	// LiveNames is what a new live session starts with; with LiveNamesFixed its hosts cannot choose otherwise.
	LiveNames      string `json:"live_names"`
	LiveNamesFixed bool   `json:"live_names_fixed"`
	// Spelled is site.Site.Spelled.
	Spelled bool `json:"spelled"`
	// CertificatePage is where phones and computers get the certificate of a server in an office without internet,
	// or empty.
	CertificatePage string `json:"certificate_page"`
	// Mail says that this server sends e-mail, such as a link for a password to the person it is for.
	Mail bool `json:"mail"`
}

// MeIn changes the person's own name or language, or both. What it leaves out stays.
type MeIn struct {
	Name     *string `json:"name,omitempty"`
	Language *string `json:"language,omitempty"`
}

// PasswordIn changes the person's password.
type PasswordIn struct {
	Current  string `json:"current"`
	Password string `json:"password"`
}

// ConfirmIn repeats the password before a sensitive action.
type ConfirmIn struct {
	Password string `json:"password"`
}

// SecondStepStart holds the secret to put into an authenticator app.
type SecondStepStart struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

// CodeIn carries a six-digit code.
type CodeIn struct {
	Code string `json:"code"`
}

// RecoveryCodes are shown once.
type RecoveryCodes struct {
	Codes []string `json:"codes"`
}

// SessionOut is one signed-in browser.
type SessionOut struct {
	ID         string `json:"id"`
	Current    bool   `json:"current"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
}

// InvitationOut tells the holder of a link who it is for.
type InvitationOut struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Site  string `json:"site"`
}

// AcceptIn sets a password with a link.
type AcceptIn struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// TokenIn carries a link's token in the body, so that it stays out of logs.
type TokenIn struct {
	Token string `json:"token"`
}

func (a *API) accountRoutes() {
	route(a, "GET /api/v1/status", Public(), func(r *Req, _ None) (Status, error) {
		need, err := a.People.SetupNeeded(r.Ctx())
		if err != nil {
			return Status{}, err
		}
		sends, err := a.sendsMail(r.Ctx())
		s := a.Site.Settings()
		return Status{s.Name, site.Version, need, s.Languages, sends}, err
	})
	route(a, "POST /api/v1/setup", Public(), func(r *Req, in SetupIn) (Me, error) {
		if !a.limit.allow("code|"+r.Origin.Network(), 5, 1.0/20) {
			return Me{}, Problem{Status: 429, Code: "too_fast"}
		}
		return a.signIn(r, func(start people.Start) error {
			return a.People.Setup(r.Ctx(), in.Code, in.Organisation, in.Name, in.Email, in.Password, a.language(in.Language), r.Origin, start)
		})
	})
	route(a, "POST /api/v1/login", Public(), func(r *Req, in LoginIn) (Me, error) {
		if !a.limit.allow("login|"+r.Origin.Network(), 20, 1.0/6) {
			return Me{}, Problem{Status: 429, Code: "too_fast"}
		}
		return a.signIn(r, func(start people.Start) error {
			return a.People.Login(r.Ctx(), in.Email, in.Password, in.Code, r.Origin, start)
		})
	})
	route(a, "POST /api/v1/logout", SignedIn().BeforeSecondStep(), func(r *Req, _ None) (None, error) {
		http.SetCookie(r.W, &http.Cookie{Name: a.cookieName(r.Request), Path: "/", MaxAge: -1, HttpOnly: true, Secure: secure(r.Request), SameSite: http.SameSiteStrictMode})
		return None{}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			if err := t.EndSession(r.Session.Hash); err != nil {
				return err
			}
			return a.logSelf(t, r, "session.logout", nil)
		})
	})
	route(a, "GET /api/v1/me", SignedIn().BeforeSecondStep(), func(r *Req, _ None) (Me, error) { return a.me(r) })
	route(a, "PATCH /api/v1/me", SignedIn().BeforeSecondStep(), func(r *Req, in MeIn) (Me, error) {
		// Somebody who manages people can change the name too, also while this request is on its way.
		r.saw(personRevision(r.Account), func(t *store.Tx) (string, error) {
			acc, err := t.Account(r.Account.ID)
			return personRevision(acc), err
		})
		if in.Name != nil {
			r.Account.Name = *in.Name
		}
		if in.Language != nil {
			r.Account.Language = a.language(*in.Language)
		}
		if err := a.People.Update(r.Ctx(), r.Who, r.Account, r.Origin); err != nil {
			return Me{}, err
		}
		return a.me(r)
	})
	route(a, "POST /api/v1/me/password", SignedIn().BeforeSecondStep(), func(r *Req, in PasswordIn) (None, error) {
		if !a.limit.allow("password|"+r.Account.ID, 5, 1.0/30) {
			return None{}, Problem{Status: 429, Code: "too_fast"}
		}
		return None{}, a.People.ChangePassword(r.Ctx(), r.Account, in.Current, in.Password, r.Session.Hash, r.Origin)
	})
	route(a, "POST /api/v1/me/confirm", SignedIn().BeforeSecondStep(), func(r *Req, in ConfirmIn) (None, error) {
		if !a.limit.allow("password|"+r.Account.ID, 5, 1.0/30) {
			return None{}, Problem{Status: 429, Code: "too_fast"}
		}
		err := a.People.Confirm(r.Ctx(), r.Account, in.Password, r.Session.Hash, r.Origin)
		if errors.Is(err, people.ErrPasswordWrong) {
			return None{}, Invalid("password", "password_wrong")
		}
		return None{}, err
	})
	route(a, "POST /api/v1/me/second-step", SignedIn().BeforeSecondStep().Confirmed(), func(r *Req, _ None) (SecondStepStart, error) {
		secret, err := a.People.StartSecondStep(r.Ctx(), r.Account.ID, r.Origin)
		text := crypto.TOTPText(secret)
		label := escape(a.Site.Settings().Name + ":" + r.Account.Email)
		return SecondStepStart{text, "otpauth://totp/" + label + "?secret=" + text + "&issuer=" + escape(a.Site.Settings().Name)}, err
	})
	route(a, "POST /api/v1/me/second-step/confirm", SignedIn().BeforeSecondStep(), func(r *Req, in CodeIn) (RecoveryCodes, error) {
		if !a.limit.allow("password|"+r.Account.ID, 5, 1.0/30) {
			return RecoveryCodes{}, Problem{Status: 429, Code: "too_fast"}
		}
		codes, err := a.People.ConfirmSecondStep(r.Ctx(), r.Account.ID, in.Code, r.Origin)
		return RecoveryCodes{codes}, err
	})
	route(a, "DELETE /api/v1/me/second-step", SignedIn().BeforeSecondStep().Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, a.People.StopSecondStep(r.Ctx(), r.Who, r.Account.ID, r.Origin)
	})
	route(a, "GET /api/v1/me/sessions", SignedIn().BeforeSecondStep(), func(r *Req, _ None) (out []SessionOut, err error) {
		out = []SessionOut{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ss, err := t.Sessions(r.Account.ID, a.Site.Clock.Ms(), a.idle())
			for _, s := range ss {
				out = append(out, SessionOut{s.Hash[:16], s.Hash == r.Session.Hash, s.CreatedAt, s.LastSeenAt, s.IP, s.UserAgent})
			}
			return err
		})
		return out, err
	})
	route(a, "DELETE /api/v1/me/sessions/{session}", SignedIn().BeforeSecondStep(), func(r *Req, _ None) (None, error) {
		return None{}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			if r.Path("session") == "others" {
				if err := t.EndSessions(r.Account.ID, r.Session.Hash); err != nil {
					return err
				}
				return a.logSelf(t, r, "session.ended", map[string]any{"which": "others"})
			}
			ss, err := t.Sessions(r.Account.ID, a.Site.Clock.Ms(), a.idle())
			if err != nil {
				return err
			}
			for _, s := range ss {
				if s.Hash[:16] == r.Path("session") {
					if err := t.EndSession(s.Hash); err != nil {
						return err
					}
					return a.logSelf(t, r, "session.ended", map[string]any{"which": "one"})
				}
			}
			return store.ErrNotFound
		})
	})
	route(a, "POST /api/v1/invitation", Public(), func(r *Req, in TokenIn) (InvitationOut, error) {
		if !a.limit.allow("code|"+r.Origin.Network(), 10, 1.0/10) {
			return InvitationOut{}, Problem{Status: 429, Code: "too_fast"}
		}
		acc, err := a.People.Invitation(r.Ctx(), in.Token)
		return InvitationOut{acc.Name, acc.Email, a.Site.Settings().Name}, err
	})
	route(a, "POST /api/v1/invitation/accept", Public(), func(r *Req, in AcceptIn) (Me, error) {
		if !a.limit.allow("code|"+r.Origin.Network(), 10, 1.0/10) {
			return Me{}, Problem{Status: 429, Code: "too_fast"}
		}
		return a.signIn(r, func(start people.Start) error {
			return a.People.Accept(r.Ctx(), in.Token, in.Password, r.Origin, start)
		})
	})
}

// logSelf records something a person did to their own account.
func (a *API) logSelf(t *store.Tx, r *Req, action string, details map[string]any) error {
	return audit.Append(t, a.Site.Clock.Ms(), r.Who, audit.Event{Action: action, ObjectKind: "account", ObjectID: r.Account.ID, IP: r.Origin.IP, Details: details})
}

// signIn runs prove, which opens the session in the transaction in which it finds out who this is,
// and then hands the browser its cookie.
func (a *API) signIn(r *Req, prove func(people.Start) error) (Me, error) {
	token := id.Token(32)
	life := time.Duration(a.Site.Settings().SessionHours) * time.Hour
	err := prove(func(t *store.Tx, acc store.Account) (err error) {
		now := a.Site.Clock.Ms()
		err = t.CreateSession(store.Session{Hash: sessionHash(token), Account: acc.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now + life.Milliseconds(), ConfirmedAt: now, IP: r.Origin.IP, UserAgent: r.Origin.UserAgent})
		if err != nil {
			return err
		}
		r.Account = acc
		r.Who, err = t.Principal(acc, now)
		return err
	})
	if err != nil {
		return Me{}, err
	}
	http.SetCookie(r.W, &http.Cookie{Name: a.cookieName(r.Request), Value: token, Path: "/", MaxAge: int(life.Seconds()), HttpOnly: true, Secure: secure(r.Request), SameSite: http.SameSiteStrictMode})
	return a.me(r)
}

func (a *API) me(r *Req) (Me, error) {
	keys, err := a.Site.ReadSignKeys(r.Ctx())
	if err != nil {
		return Me{}, err
	}
	sends, err := a.sendsMail(r.Ctx())
	if err != nil {
		return Me{}, err
	}
	st, page := a.Site.Settings(), ""
	if a.Office != nil {
		page = a.Office().Page
	}
	return Me{r.Account.ID, r.Account.Name, r.Account.Email, r.Account.Language, r.Account.TOTPConfirmed > 0, a.mustAddSecondStep(r), authz.Caps(r.Who, ""), authz.Whole(r.Who),
		MeSite{a.Site.ID, st.Name, a.publicURL(r.Request), keys.Current.KID(), site.Version, st.Languages, st.LiveNames, st.LiveNamesFixed, a.Site.Spelled, page, sends}}, nil
}

// mustAddSecondStep is true for a person whom the settings ask to use an authenticator app and who
// does not yet. Until they do, they can only use the routes marked BeforeSecondStep.
func (a *API) mustAddSecondStep(r *Req) bool {
	return a.People.NeedsSecondStep(r.Account, r.Who.Grants)
}

// publicURL is the address for links shown to the person who sent r. Where none is set, that is the one
// they are using. Never sign it: see Descriptor.
func (a *API) publicURL(r *http.Request) string {
	if u := a.Site.Address(); u != "" {
		return u
	}
	if secure(r) {
		return "https://" + r.Host
	}
	return PlainAddress(r.Host)
}

// PlainAddress is the address of a server without https. Browsers and the app allow that only to this same
// computer, and the app only under the name localhost.
func PlainAddress(host string) string {
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]") // no port
	}
	if ip := net.ParseIP(name); ip == nil || !ip.IsLoopback() {
		return "http://" + host
	}
	return strings.TrimSuffix("http://localhost:"+port, ":")
}

func (a *API) language(l string) string {
	ls := a.Site.Settings().Languages
	if slices.Contains(ls, l) {
		return l
	}
	return ls[0]
}
