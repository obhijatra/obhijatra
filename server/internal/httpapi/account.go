// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Status is what the sign-in page needs before anyone has signed in.
type Status struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	SetupNeeded bool     `json:"setup_needed"`
	Languages   []string `json:"languages"`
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
	Can  []authz.Cap `json:"can"`
	Site MeSite      `json:"site"`
}

// MeSite is what every signed-in person may know about the server.
type MeSite struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Fingerprint string   `json:"fingerprint"`
	Version     string   `json:"version"`
	Languages   []string `json:"languages"`
}

// MeIn changes the person's own name and language.
type MeIn struct {
	Name     string `json:"name"`
	Language string `json:"language"`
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
		s := a.Site.Settings()
		return Status{s.Name, site.Version, need, s.Languages}, err
	})
	route(a, "POST /api/v1/setup", Public(), func(r *Req, in SetupIn) (Me, error) {
		if !a.limit.allow("code|"+r.Origin.IP, 5, 1.0/20) {
			return Me{}, Problem{Status: 429, Code: "too_fast"}
		}
		acc, err := a.People.Setup(r.Ctx(), in.Code, in.Organisation, in.Name, in.Email, in.Password, a.language(in.Language), r.Origin)
		if err != nil {
			return Me{}, err
		}
		return a.startSession(r, acc)
	})
	route(a, "POST /api/v1/login", Public(), func(r *Req, in LoginIn) (Me, error) {
		if !a.limit.allow("login|"+r.Origin.IP, 20, 1.0/6) {
			return Me{}, Problem{Status: 429, Code: "too_fast"}
		}
		acc, err := a.People.Login(r.Ctx(), in.Email, in.Password, in.Code, r.Origin)
		if err != nil {
			return Me{}, err
		}
		return a.startSession(r, acc)
	})
	route(a, "POST /api/v1/logout", SignedIn(), func(r *Req, _ None) (None, error) {
		http.SetCookie(r.W, &http.Cookie{Name: a.cookieName(r.Request), Path: "/", MaxAge: -1, HttpOnly: true, Secure: secure(r.Request), SameSite: http.SameSiteStrictMode})
		return None{}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error { return t.EndSession(r.Session.Hash) })
	})
	route(a, "GET /api/v1/me", SignedIn(), func(r *Req, _ None) (Me, error) { return a.me(r), nil })
	route(a, "PATCH /api/v1/me", SignedIn(), func(r *Req, in MeIn) (Me, error) {
		r.Account.Name, r.Account.Language = in.Name, a.language(in.Language)
		if err := a.People.Update(r.Ctx(), r.Who, r.Account, r.Origin); err != nil {
			return Me{}, err
		}
		return a.me(r), nil
	})
	route(a, "POST /api/v1/me/password", SignedIn(), func(r *Req, in PasswordIn) (None, error) {
		if !a.limit.allow("password|"+r.Account.ID, 5, 1.0/30) {
			return None{}, Problem{Status: 429, Code: "too_fast"}
		}
		return None{}, a.People.ChangePassword(r.Ctx(), r.Account, in.Current, in.Password, r.Session.Hash, r.Origin)
	})
	route(a, "POST /api/v1/me/confirm", SignedIn(), func(r *Req, in ConfirmIn) (None, error) {
		if !a.limit.allow("password|"+r.Account.ID, 5, 1.0/30) {
			return None{}, Problem{Status: 429, Code: "too_fast"}
		}
		if !crypto.CheckPassword(r.Account.PasswordHash, in.Password) {
			return None{}, Invalid("password", "password_wrong")
		}
		return None{}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error { return t.ConfirmSession(r.Session.Hash, a.Site.Clock.Ms()) })
	})
	route(a, "POST /api/v1/me/second-step", SignedIn().Confirmed(), func(r *Req, _ None) (SecondStepStart, error) {
		if r.Account.TOTPConfirmed > 0 {
			return SecondStepStart{}, store.ErrConflict
		}
		secret, err := a.People.StartSecondStep(r.Ctx(), r.Account.ID)
		text := crypto.TOTPText(secret)
		label := escape(a.Site.Settings().Name + ":" + r.Account.Email)
		return SecondStepStart{text, "otpauth://totp/" + label + "?secret=" + text + "&issuer=" + escape(a.Site.Settings().Name)}, err
	})
	route(a, "POST /api/v1/me/second-step/confirm", SignedIn(), func(r *Req, in CodeIn) (RecoveryCodes, error) {
		if !a.limit.allow("password|"+r.Account.ID, 5, 1.0/30) {
			return RecoveryCodes{}, Problem{Status: 429, Code: "too_fast"}
		}
		codes, err := a.People.ConfirmSecondStep(r.Ctx(), r.Account.ID, in.Code, r.Origin)
		return RecoveryCodes{codes}, err
	})
	route(a, "DELETE /api/v1/me/second-step", SignedIn().Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, a.People.StopSecondStep(r.Ctx(), r.Who, r.Account.ID, r.Origin)
	})
	route(a, "GET /api/v1/me/sessions", SignedIn(), func(r *Req, _ None) (out []SessionOut, err error) {
		out = []SessionOut{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ss, err := t.Sessions(r.Account.ID)
			for _, s := range ss {
				out = append(out, SessionOut{s.Hash[:16], s.Hash == r.Session.Hash, s.CreatedAt, s.LastSeenAt, s.IP, s.UserAgent})
			}
			return err
		})
		return out, err
	})
	route(a, "DELETE /api/v1/me/sessions/{session}", SignedIn(), func(r *Req, _ None) (None, error) {
		return None{}, a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			if r.Path("session") == "others" {
				return t.EndSessions(r.Account.ID, r.Session.Hash)
			}
			ss, err := t.Sessions(r.Account.ID)
			if err != nil {
				return err
			}
			for _, s := range ss {
				if s.Hash[:16] == r.Path("session") {
					return t.EndSession(s.Hash)
				}
			}
			return store.ErrNotFound
		})
	})
	route(a, "POST /api/v1/invitation", Public(), func(r *Req, in TokenIn) (InvitationOut, error) {
		if !a.limit.allow("code|"+r.Origin.IP, 10, 1.0/10) {
			return InvitationOut{}, Problem{Status: 429, Code: "too_fast"}
		}
		acc, err := a.People.Invitation(r.Ctx(), in.Token)
		return InvitationOut{acc.Name, acc.Email, a.Site.Settings().Name}, err
	})
	route(a, "POST /api/v1/invitation/accept", Public(), func(r *Req, in AcceptIn) (Me, error) {
		if !a.limit.allow("code|"+r.Origin.IP, 10, 1.0/10) {
			return Me{}, Problem{Status: 429, Code: "too_fast"}
		}
		acc, err := a.People.Accept(r.Ctx(), in.Token, in.Password, r.Origin)
		if err != nil {
			return Me{}, err
		}
		if acc.TOTPConfirmed > 0 {
			// The link proves the mailbox, not the second step: they sign in normally.
			return Me{}, Problem{Status: 401, Code: "second_step_needed"}
		}
		return a.startSession(r, acc)
	})
}

func (a *API) startSession(r *Req, acc store.Account) (Me, error) {
	token := id.Token(32)
	now := a.Site.Clock.Ms()
	life := time.Duration(a.Site.Settings().SessionHours) * time.Hour
	s := store.Session{Hash: sessionHash(token), Account: acc.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now + life.Milliseconds(), ConfirmedAt: now, IP: r.Origin.IP, UserAgent: r.Origin.UserAgent}
	err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) (err error) {
		if err = t.CreateSession(s); err != nil {
			return err
		}
		if r.Account, err = t.Account(acc.ID); err != nil {
			return err
		}
		r.Who, err = t.Principal(r.Account, now)
		return err
	})
	if err != nil {
		return Me{}, err
	}
	http.SetCookie(r.W, &http.Cookie{Name: a.cookieName(r.Request), Value: token, Path: "/", MaxAge: int(life.Seconds()), HttpOnly: true, Secure: secure(r.Request), SameSite: http.SameSiteStrictMode})
	return a.me(r), nil
}

func (a *API) me(r *Req) Me {
	st := a.Site.Settings()
	return Me{r.Account.ID, r.Account.Name, r.Account.Email, r.Account.Language, r.Account.TOTPConfirmed > 0, a.mustAddSecondStep(r), authz.Caps(r.Who, ""),
		MeSite{a.Site.ID, st.Name, a.publicURL(r.Request), a.Site.Signer().KID(), site.Version, st.Languages}}
}

// mustAddSecondStep is true for a person whom the settings ask to use an authenticator app and who
// does not yet. Until they do, they can only use the routes about their own account.
func (a *API) mustAddSecondStep(r *Req) bool {
	if r.Account.TOTPConfirmed > 0 {
		return false
	}
	switch a.Site.Settings().SecondStep {
	case "everyone":
		return true
	case "managers":
		return len(authz.Caps(r.Who, "")) > 0
	}
	return false
}

func (a *API) publicURL(r *http.Request) string {
	if u := a.Site.Settings().URL; u != "" {
		return strings.TrimRight(u, "/")
	}
	if u := a.Site.Config.PublicURL; u != "" {
		return strings.TrimRight(u, "/")
	}
	if secure(r) {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func (a *API) language(l string) string {
	ls := a.Site.Settings().Languages
	if slices.Contains(ls, l) {
		return l
	}
	return ls[0]
}
