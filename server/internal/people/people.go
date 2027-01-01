// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package people holds the rules about accounts: setting up, signing in, inviting, roles.
package people

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"net/mail"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/spelling"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Problems a person can do something about. The text is a code; the website has the wording.
var (
	ErrLogin         = errors.New("login_failed")
	ErrLocked        = errors.New("login_locked")
	ErrCodeNeeded    = errors.New("second_step_needed")
	ErrCodeWrong     = errors.New("second_step_wrong")
	ErrCodeInvalid   = errors.New("code_invalid")
	ErrAlreadySetUp  = errors.New("already_set_up")
	ErrLastOwner     = errors.New("last_owner")
	ErrOwnGrant      = errors.New("own_grant")
	ErrPasswordShort = errors.New("password_short")
	ErrPasswordWeak  = errors.New("password_common")
	ErrPasswordWrong = errors.New("password_wrong")
	ErrEmail         = errors.New("email_invalid")
	ErrName          = errors.New("name_invalid")
	ErrEmailTaken    = errors.New("email_taken")
	ErrRoleTaken     = errors.New("role_name_taken")
	ErrRole          = errors.New("role_invalid")
	ErrRoleInUse     = errors.New("role_in_use")
	ErrRoleGiven     = errors.New("role_already_given")
	ErrDisabled      = errors.New("account_disabled")
	ErrSecondStep    = errors.New("person_needs_second_step")
	ErrOwnPassword   = errors.New("own_password")
)

// PasswordMin is the shortest password accepted. Length matters more than symbols.
const PasswordMin = 10

const day = 24 * time.Hour

// Service applies the rules.
type Service struct {
	Site *site.Site
	// Changed hears of everybody whose password is another one now, after that was saved. It is not for a first
	// password. Nil means nobody.
	Changed func(store.Account)
}

// Origin says where a request came from, for the sign-in history and audit log.
type Origin struct {
	IP, UserAgent string
}

// Network is the part of the address that a visitor cannot change at will, for counting tries: a
// whole IPv4 address, or the /64 network of an IPv6 one, which is what a single connection gets.
func (o Origin) Network() string {
	a, err := netip.ParseAddr(o.IP)
	if err != nil {
		return o.IP
	}
	a = a.Unmap().WithZone("")
	if a.Is4() {
		return a.String()
	}
	n, err := a.Prefix(64)
	if err != nil {
		return o.IP
	}
	return n.String()
}

// Start opens a session for the person who proved who they are, inside the same transaction. If it
// fails, nothing of the sign-in is kept.
type Start func(t *store.Tx, a store.Account) error

func (s Service) hash(kind, code string) string {
	// Codes are short, so the hash is keyed: a copy of the database alone does not let anyone guess them.
	return hex.EncodeToString(mac(s.Site.Keys.MAC("codes"), kind+"|"+code))
}

// CleanEmail checks an e-mail address and puts it in the form it is stored in.
func CleanEmail(e string) (string, error) {
	e = strings.ToLower(strings.TrimSpace(e))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 || !strings.Contains(e, "@") {
		return "", ErrEmail
	}
	return e, nil
}

func cleanName(n string) (string, error) {
	// The same letter can be typed in two ways that look alike, and a search must find both.
	n = spelling.Kept(strings.Join(strings.Fields(n), " "))
	if n == "" || utf8.RuneCountInString(n) > 120 || !utf8.ValidString(n) {
		return "", ErrName
	}
	return n, nil
}

func checkPassword(p string, about ...string) error {
	// Characters are counted and never bytes: a Bangla letter or digit has three of those.
	switch n := utf8.RuneCountInString(p); {
	case n < PasswordMin:
		return ErrPasswordShort
	case n > 1024:
		return ErrPasswordWeak
	}
	l := strings.ToLower(p)
	first, _ := utf8.DecodeRuneInString(l)
	if strings.Trim(l, string(first)) == "" || common(l) {
		return ErrPasswordWeak
	}
	// The same letter can be typed in two ways that look alike. Fold also writes signs out at length, such as
	// three characters for a half, and an accent after the name melts into it: so p counts as it is, too.
	plain := func(s string) string { return strings.ToLower(norm.NFD.String(s)) }
	for _, a := range about {
		if at := strings.IndexByte(a, '@'); at > 0 {
			a = a[:at]
		}
		for _, read := range []func(string) string{store.Fold, plain} {
			l, a := read(p), read(a)
			if n := utf8.RuneCountInString(a); n >= 4 && utf8.RuneCountInString(l)-n < 6 && strings.Contains(l, a) {
				return ErrPasswordWeak
			}
		}
	}
	return nil
}

// SetupNeeded reports whether the server is new: nobody has ever had an account on it. A server that
// lost its owners is not new; the reset-link command is the way back in.
func (s Service) SetupNeeded(ctx context.Context) (bool, error) {
	used := false
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		used, err = t.AnyAccount()
		return err
	})
	return !used, err
}

// SetupCode makes the code that lets the first owner in. Only someone who can see the server's own
// screen or log can read it.
func (s Service) SetupCode(ctx context.Context) (string, error) {
	code := id.Code(10)
	now := s.Site.Clock.Ms()
	return code, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		return t.CreateCode(store.Code{Hash: s.hash("setup", code), Kind: "setup", CreatedAt: now, ExpiresAt: now + (7 * day).Milliseconds()})
	})
}

// Setup makes the first owner and names the organisation.
func (s Service) Setup(ctx context.Context, code, organisation, name, email, password, language string, from Origin, start Start) error {
	now := s.Site.Clock.Ms()
	a := store.Account{ID: id.New(), Language: language, Status: "active", CreatedAt: now}
	var err error
	if a.Name, err = cleanName(name); err != nil {
		return err
	}
	if a.Email, err = CleanEmail(email); err != nil {
		return err
	}
	if err := checkPassword(password, email, name, organisation); err != nil {
		return err
	}
	if organisation, err = cleanName(organisation); err != nil {
		return err
	}
	code = s.hash("setup", id.NormaliseCode(code))
	open := func(t *store.Tx) error {
		if used, err := t.AnyAccount(); err != nil {
			return err
		} else if used {
			return ErrAlreadySetUp
		}
		_, err := t.PeekCode(code, "setup", now)
		return codeErr(err)
	}
	// First without the password: strangers without a code must not make the server work.
	if err := s.Site.DB.Read(ctx, open); err != nil {
		return err
	}
	if a.PasswordHash, err = crypto.HashPassword(ctx, password); err != nil {
		return err
	}
	first := func(t *store.Tx) error {
		if err := open(t); err != nil {
			return err
		}
		if _, err := t.UseCode(code, "setup", now); err != nil {
			return codeErr(err)
		}
		if err := t.CreateAccount(a); err != nil {
			return taken(err)
		}
		if err := t.CreateGrant(store.Grant{ID: id.New(), Account: a.ID, Role: authz.RoleOwner, Rows: authz.AllRows, CreatedAt: now}); err != nil {
			return err
		}
		if err := audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "site.setup", ObjectKind: "account", ObjectID: a.ID, IP: from.IP}); err != nil {
			return err
		}
		if err := t.LoginOK(a.ID, now); err != nil {
			return err
		}
		return start(t, a)
	}
	return s.Site.SaveSettings(ctx, func(t *store.Tx, st site.Settings) (site.Settings, error) {
		st.Name = organisation
		return st, first(t)
	})
}

// Login checks an e-mail address, password and, when switched on, a code from an authenticator app
// or a recovery code, and opens a session with start. The same errors cover an unknown address and a
// wrong password, also after many tries.
func (s Service) Login(ctx context.Context, email, password, code string, from Origin, start Start) error {
	email = strings.ToLower(strings.TrimSpace(email))
	var a store.Account
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		a, err = t.AccountByEmail(email)
		return err
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if a.Status != "active" {
		a = store.Account{} // someone switched off is as unknown as someone who never was
	}
	everywhere, here := s.hash("login", email), s.hash("login-from", email+"|"+from.Network()+"|"+a.PasswordHash)
	now := s.Site.Clock.Ms()
	if a.LockedUntil > now || wrongTries.Get(here).until > now || a.ID == "" && wrongTries.Get(everywhere).until > now {
		return ErrLocked
	}
	ok, err := crypto.CheckPassword(ctx, a.PasswordHash, password)
	if err != nil {
		return err // not checked, so not counted
	}
	better := ""
	if ok && crypto.NeedsRehash(a.PasswordHash) {
		// If there is no time for it now, there will be at the next sign-in.
		better, _ = crypto.HashPassword(ctx, password)
	}

	// The password had to wait for its turn, and many tries can wait together. What counts is how
	// things stand now, so everything is read again. Whoever is locked out learns nothing.
	now = s.Site.Clock.Ms()
	if ok && wrongTries.Get(here).until > now || !ok && !countWrong(here, now, true) {
		return ErrLocked
	}
	if a.ID == "" {
		if !countWrong(everywhere, now, false) {
			return ErrLocked
		}
		return ErrLogin
	}
	var wrong error
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		wrong = nil
		cur, err := t.Account(a.ID)
		if err != nil {
			return err
		}
		switch {
		case cur.LockedUntil > now:
			return ErrLocked
		case cur.Status != "active" || cur.PasswordHash != a.PasswordHash:
			return ErrLogin
		case !ok:
			wrong = ErrLogin
		case cur.TOTPConfirmed > 0 && strings.TrimSpace(code) == "":
			return ErrCodeNeeded
		case cur.TOTPConfirmed > 0:
			if wrong = s.secondStep(t, cur, code, from); wrong != nil && !errors.Is(wrong, ErrCodeWrong) {
				return wrong
			}
		}
		if wrong != nil {
			return s.failed(t, cur, now, from)
		}
		if better != "" {
			if err := t.SetPassword(a.ID, better); err != nil {
				return err
			}
		}
		if err := t.LoginOK(a.ID, now); err != nil {
			return err
		}
		if err := audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "session.login", ObjectKind: "account", ObjectID: a.ID, IP: from.IP}); err != nil {
			return err
		}
		return start(t, cur)
	})
	switch {
	case err != nil:
		return err
	case errors.Is(wrong, ErrCodeWrong):
		countWrong(here, now, true)
	case wrong == nil:
		wrongTries.Forget(here)
	}
	return wrong
}

// failed counts a wrong password or code for the whole account, and locks it for a short while after
// too many. The lock never grows: a stranger who knows the address could otherwise keep the person out.
func (s Service) failed(t *store.Tx, a store.Account, now int64, from Origin) error {
	wait := waitAfter(a.FailedLogins+1, false)
	until := int64(0)
	if wait > 0 {
		until = now + wait.Milliseconds()
	}
	if err := t.LoginFailed(a.ID, until); err != nil {
		return err
	}
	return audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "session.login_failed", ObjectKind: "account", ObjectID: a.ID, IP: from.IP, Details: map[string]any{"locked": wait > 0}})
}

func (s Service) secondStep(t *store.Tx, a store.Account, code string, from Origin) error {
	secret, err := s.Site.Keys.DecryptSecret("accounts|totp_secret|"+a.ID, a.TOTPSecret)
	if err != nil {
		return err
	}
	if step, ok := crypto.CheckTOTP(secret, code, s.Site.Clock(), a.TOTPLastStep); ok {
		return t.SetTOTPStep(a.ID, step)
	}
	i := slices.Index(a.Recovery, s.hash("recovery|"+a.ID, id.NormaliseCode(code)))
	if i < 0 {
		return ErrCodeWrong
	}
	left := slices.Delete(a.Recovery, i, i+1)
	if err := t.SetRecovery(a.ID, left); err != nil {
		return err
	}
	return audit.Append(t, s.Site.Clock.Ms(), authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "account.recovery_code_used", ObjectKind: "account", ObjectID: a.ID, IP: from.IP, Details: map[string]any{"left": len(left)}})
}

// Confirm checks the password of someone who is signed in, before something that a stolen session
// alone must not be enough for.
func (s Service) Confirm(ctx context.Context, a store.Account, password, session string, from Origin) error {
	if err := s.samePassword(ctx, a, password, from); err != nil {
		return err
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		if err := t.ConfirmSession(session, now); err != nil {
			return err
		}
		return audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "session.confirmed", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
}

// samePassword checks a signed-in person's password and records a wrong one.
func (s Service) samePassword(ctx context.Context, a store.Account, password string, from Origin) error {
	ok, err := crypto.CheckPassword(ctx, a.PasswordHash, password)
	if ok || err != nil {
		return err
	}
	// Also when the session has just ended: that someone tried is what the log is for.
	err = s.Site.DB.Write(store.Unchecked(ctx), func(t *store.Tx) error {
		return audit.Append(t, s.Site.Clock.Ms(), authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "session.confirm_failed", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
	return cmp.Or(err, ErrPasswordWrong)
}

// StartSecondStep makes a new authenticator secret for the person. It counts only after a code from
// the app has been confirmed. Someone who already has a second step must switch that off first.
func (s Service) StartSecondStep(ctx context.Context, account string, from Origin) (secret []byte, err error) {
	secret = crypto.NewTOTPSecret()
	enc, err := s.Site.Keys.EncryptSecret("accounts|totp_secret|"+account, secret)
	if err != nil {
		return nil, err
	}
	return secret, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := t.Account(account)
		if err != nil {
			return err
		}
		if a.TOTPConfirmed > 0 {
			return store.ErrConflict
		}
		if err := t.SetTOTP(account, enc, 0, nil); err != nil {
			return err
		}
		return audit.Append(t, s.Site.Clock.Ms(), authz.Principal{Kind: "account", Account: account}, audit.Event{Action: "account.second_step_started", ObjectKind: "account", ObjectID: account, IP: from.IP})
	})
}

// ConfirmSecondStep switches the second step on and returns ten recovery codes, shown once.
func (s Service) ConfirmSecondStep(ctx context.Context, account, code string, from Origin) ([]string, error) {
	codes, hashes := make([]string, 10), make([]string, 10)
	for i := range codes {
		c := id.Code(10)
		codes[i], hashes[i] = c[:5]+"-"+c[5:], s.hash("recovery|"+account, c)
	}
	return codes, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := t.Account(account)
		if err != nil {
			return err
		}
		if a.TOTPSecret == nil || a.TOTPConfirmed > 0 {
			return ErrCodeWrong
		}
		secret, err := s.Site.Keys.DecryptSecret("accounts|totp_secret|"+account, a.TOTPSecret)
		if err != nil {
			return err
		}
		step, ok := crypto.CheckTOTP(secret, code, s.Site.Clock(), 0)
		if !ok {
			return ErrCodeWrong
		}
		now := s.Site.Clock.Ms()
		if err := t.SetTOTP(account, a.TOTPSecret, now, hashes); err != nil {
			return err
		}
		if err := t.SetTOTPStep(account, step); err != nil {
			return err
		}
		return audit.Append(t, now, authz.Principal{Kind: "account", Account: account}, audit.Event{Action: "account.second_step_on", ObjectKind: "account", ObjectID: account, IP: from.IP})
	})
}

// StopSecondStep switches the second step off.
func (s Service) StopSecondStep(ctx context.Context, who authz.Principal, account string, from Origin) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if who.Account != account {
			if _, err := t.Account(account); err != nil {
				return err
			}
			if err := s.MayActAs(t, who, account); err != nil {
				return err
			}
		}
		return s.stopSecondStep(t, who, account, from)
	})
}

func (s Service) stopSecondStep(t *store.Tx, who authz.Principal, account string, from Origin) error {
	if err := t.SetTOTP(account, nil, 0, nil); err != nil {
		return err
	}
	return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "account.second_step_off", ObjectKind: "account", ObjectID: account, IP: from.IP})
}

// ChangePassword lets a person choose a new password. Their other browsers are signed out, and codes
// and links for their account stop working.
func (s Service) ChangePassword(ctx context.Context, a store.Account, old, new, session string, from Origin) error {
	if err := s.samePassword(ctx, a, old, from); err != nil {
		return err
	}
	if err := checkPassword(new, a.Email, a.Name); err != nil {
		return err
	}
	h, err := crypto.HashPassword(ctx, new)
	if err != nil {
		return err
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if cur, err := t.Account(a.ID); err != nil {
			return err
		} else if cur.PasswordHash != a.PasswordHash {
			return ErrPasswordWrong // changed elsewhere in the meantime
		}
		if err := t.SetPassword(a.ID, h); err != nil {
			return err
		}
		if err := t.EndSessions(a.ID, session); err != nil {
			return err
		}
		if err := t.DeleteCodes(a.ID); err != nil {
			return err
		}
		s.tell(t, a)
		return audit.Append(t, s.Site.Clock.Ms(), authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "account.password_changed", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
}

// RoleGift is a role to give someone.
type RoleGift struct {
	Role      string
	Project   string
	Rows      authz.Rows
	ExpiresAt int64
}

// composed writes what is known about a person in one spelling, as the names of questions and the rows of
// shared lists are, which it is compared with. Of two names that become one, the last in order counts.
func composed(properties map[string]string) map[string]string {
	out := make(map[string]string, len(properties))
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		out[spelling.Kept(name)] = spelling.Kept(properties[name])
	}
	return out
}

// Add creates a person, optionally with roles. With an e-mail address they can later be invited to
// sign in to the website.
func (s Service) Add(ctx context.Context, who authz.Principal, name, email, language string, properties map[string]string, roles []RoleGift, from Origin) (store.Account, error) {
	a := store.Account{ID: id.New(), Language: language, Status: "active", Properties: composed(properties), CreatedAt: s.Site.Clock.Ms(), CreatedBy: who.Account}
	var err error
	if a.Name, err = cleanName(name); err != nil {
		return a, err
	}
	if strings.TrimSpace(email) != "" {
		if a.Email, err = CleanEmail(email); err != nil {
			return a, err
		}
	}
	return a, s.Site.DB.Write(ctx, func(t *store.Tx) error { return s.add(t, who, a, roles, from) })
}

func (s Service) add(t *store.Tx, who authz.Principal, a store.Account, roles []RoleGift, from Origin) error {
	if err := t.CreateAccount(a); err != nil {
		return taken(err)
	}
	created := audit.Event{Action: "account.created", ObjectKind: "account", ObjectID: a.ID, IP: from.IP}
	if len(roles) > 0 && !slices.ContainsFunc(roles, func(g RoleGift) bool { return g.Project != roles[0].Project }) {
		created.Project = roles[0].Project // whoever manages only that project sees it in their log
	}
	if err := audit.Append(t, a.CreatedAt, who, created); err != nil {
		return err
	}
	for _, g := range roles {
		if _, err := s.give(t, who, a.ID, g, from); err != nil {
			return err
		}
	}
	return nil
}

// Give gives a person a role.
func (s Service) Give(ctx context.Context, who authz.Principal, account string, g RoleGift, from Origin) (out store.Grant, err error) {
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		out, err = s.give(t, who, account, g, from)
		return err
	})
	return out, err
}

func (s Service) give(t *store.Tx, who authz.Principal, account string, g RoleGift, from Origin) (store.Grant, error) {
	now := s.Site.Clock.Ms()
	g.Rows.Field, g.Rows.Property = spelling.Kept(g.Rows.Field), spelling.Kept(g.Rows.Property)
	out := store.Grant{ID: id.New(), Account: account, Project: g.Project, Role: g.Role, Rows: g.Rows, ExpiresAt: g.ExpiresAt, CreatedAt: now, CreatedBy: who.Account}
	if account == who.Account && who.Kind != "system" {
		return out, ErrOwnGrant
	}
	r, err := t.Role(g.Role)
	if err != nil {
		return out, ErrRole
	}
	if (r.Scope == "site") != (g.Project == "") || !g.Rows.Valid() || g.Project == "" && g.Rows.Kind != "all" || g.ExpiresAt != 0 && g.ExpiresAt <= now {
		return out, ErrRole
	}
	if g.Project != "" {
		if _, err := t.Project(g.Project); err != nil {
			return out, err
		}
	}
	a, err := t.Account(account)
	if err != nil {
		return out, err
	}
	out.Caps = r.Caps
	if err := authz.MayGrant(who, out.Gives(), a.Properties); err != nil {
		return out, err
	}
	return out, s.saveGrant(t, who, out, from)
}

// saveGrant stores a role. A person has each role once in each place, so one that has ended makes room.
// One that still runs is not changed here: taking it away first is a decision of its own.
func (s Service) saveGrant(t *store.Tx, who authz.Principal, g store.Grant, from Origin) error {
	details := map[string]any{"role": g.Role, "rows": g.Rows, "expires_at": g.ExpiresAt}
	gs, err := t.Grants(g.Account, 0)
	if err != nil {
		return err
	}
	for _, old := range gs {
		if old.Role != g.Role || old.Project != g.Project {
			continue
		}
		if old.ExpiresAt == 0 || old.ExpiresAt > g.CreatedAt {
			return ErrRoleGiven
		}
		details["replaces_ended"] = old.ExpiresAt
		if err := t.DeleteGrant(old.ID); err != nil {
			return err
		}
	}
	if err := t.CreateGrant(g); err != nil {
		return err
	}
	if err := s.rightsChanged(t, g.Account); err != nil {
		return err
	}
	return audit.Append(t, g.CreatedAt, who, audit.Event{Action: "role.given", ObjectKind: "account", ObjectID: g.Account, Project: g.Project, IP: from.IP,
		Details: details})
}

// Starts makes whoever starts a project its manager, even if their site role covers no projects, for
// as long as they may start projects.
func (s Service) Starts(t *store.Tx, who authz.Principal, project string, from Origin) error {
	return s.saveGrant(t, who, store.Grant{ID: id.New(), Account: who.Account, Project: project, Role: "project-manager", Rows: authz.AllRows,
		ExpiresAt: authz.Until(who, authz.ProjectsCreate), CreatedAt: s.Site.Clock.Ms(), CreatedBy: who.Account}, from)
}

// Take takes a role away. Only someone who could give the role may take it, for however short a time.
func (s Service) Take(ctx context.Context, who authz.Principal, grant string, from Origin) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		g, err := t.Grant(grant)
		if err != nil {
			return err
		}
		if g.Account == who.Account {
			return ErrOwnGrant
		}
		a, err := t.Account(g.Account)
		if err != nil {
			return err
		}
		if err := authz.MayGrant(who, s.now(g.Gives()), a.Properties); err != nil {
			return err
		}
		if err := s.keepOwner(t, func() error { return t.DeleteGrant(grant) }); err != nil {
			return err
		}
		if err := s.rightsChanged(t, g.Account); err != nil {
			return err
		}
		return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "role.taken", ObjectKind: "account", ObjectID: g.Account, Project: g.Project, IP: from.IP, Details: map[string]any{"role": g.Role}})
	})
}

// now is a grant as if it ended at this moment, for questions where its end date does not matter.
func (s Service) now(g authz.Grant) authz.Grant {
	g.ExpiresAt = s.Site.Clock.Ms()
	return g
}

// keepOwner refuses a change that would leave the server without an owner who stays.
func (s Service) keepOwner(t *store.Tx, change func() error) error {
	before, err := t.ActiveOwners()
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := t.ActiveOwners()
	if err == nil && before > 0 && after == 0 {
		return ErrLastOwner
	}
	return err
}

func (s Service) rightsChanged(t *store.Tx, account string) error { return t.RightsChanged(account) }

// MayManage reports whether who may change this person's name, language and status: they manage
// people, and hold every site-wide right the person holds.
func (s Service) MayManage(t *store.Tx, who authz.Principal, account string) error {
	if _, err := authz.Decide(who, authz.PeopleManage, ""); err != nil {
		return err
	}
	a, gs, err := s.rights(t, account)
	if err != nil {
		return err
	}
	for _, g := range gs {
		if g.Project == "" {
			if err := authz.MayGrant(who, s.now(g), a.Properties); err != nil {
				return err
			}
		}
	}
	return nil
}

// rights returns a person and the roles they hold now, also when they are switched off.
func (s Service) rights(t *store.Tx, account string) (store.Account, []authz.Grant, error) {
	a, err := t.Account(account)
	if err != nil {
		return a, nil, err
	}
	gs, err := t.Grants(account, s.Site.Clock.Ms())
	out := make([]authz.Grant, len(gs))
	for i, g := range gs {
		out[i] = g.Gives()
	}
	return a, out, err
}

// MayActAs reports whether who already holds everything that this person has, for as long as the person
// does, so that signing in as them or connecting a phone of theirs would show who nothing new.
func (s Service) MayActAs(t *store.Tx, who authz.Principal, account string) error {
	a, gs, err := s.rights(t, account)
	if err != nil {
		return err
	}
	return covers(who, gs, a.Properties)
}

// mayMake decides who may make a password link (kind "invite" or "reset"; "forgot" is made in the name of
// the person) or a device code ("enrol") for a person. It is asked when one is made and again when it is
// used, which can be days later. Making one is the job of people managers, and of those who look after
// the team or its devices in a project where the person works now. Either one lets its holder act as that
// person.
func (s Service) mayMake(t *store.Tx, who authz.Principal, kind, account string) error {
	a, gs, err := s.rights(t, account)
	if err != nil {
		return err
	}
	manage := authz.TeamManage
	if kind == "enrol" {
		// People who only fill in forms are left out: many have no password, so they cannot add a second
		// step, and could otherwise never connect a phone.
		if s.NeedsSecondStep(a, gs) && !onlyCollects(gs) {
			return ErrSecondStep
		}
		manage = authz.DevicesManage
	}
	if who.Account == a.ID {
		return nil
	}
	works := func(g authz.Grant) bool { return g.Project != "" && authz.Can(who, manage, g.Project) }
	if !authz.Can(who, authz.PeopleManage, "") && !slices.ContainsFunc(gs, works) {
		return authz.ErrDenied
	}
	return covers(who, gs, a.Properties)
}

// NeedsSecondStep reports whether the settings ask a person with these roles to use an authenticator
// app, and they do not yet.
func (s Service) NeedsSecondStep(a store.Account, roles []authz.Grant) bool {
	if a.TOTPConfirmed > 0 {
		return false
	}
	switch s.Site.Settings().SecondStep {
	case "everyone":
		return true
	case "managers":
		return authz.HoldsSensitive(authz.Principal{Grants: roles})
	}
	return false
}

// covers checks that who holds everything these roles give someone with these properties. On a phone that
// is more than the roles say: whoever fills in forms there gets the rows of the shared lists that the
// forms use, without holding list.read. The limit of their role is about records, not about those rows, so
// who must be able to read all of them, even when both have the same limit. It counts wherever someone could
// act as another person, because whoever is signed in as them can make a device code for "their own" phone.
func covers(who authz.Principal, gs []authz.Grant, properties map[string]string) error {
	for _, g := range gs {
		if slices.Contains(g.Caps, authz.SubmissionCreate) {
			lists := authz.Grant{Project: g.Project, Caps: []authz.Cap{authz.ListRead}, Rows: authz.AllRows, ExpiresAt: g.ExpiresAt}
			if err := authz.Covers(who, lists, properties); err != nil {
				return err
			}
		}
		if err := authz.Covers(who, g, properties); err != nil {
			return err
		}
	}
	return nil
}

func onlyCollects(gs []authz.Grant) bool {
	return !slices.ContainsFunc(gs, func(g authz.Grant) bool { return !authz.OnlyCollects(g.Caps) })
}

// mayMove checks a change of address or properties, which both need the same as acting as the person.
// The address is where a new password would go. Properties decide which records a limited role shows, and
// can decide which rows of a shared list a phone gets.
func (s Service) mayMove(t *store.Tx, who authz.Principal, old, new store.Account) error {
	_, gs, err := s.rights(t, old.ID)
	if err != nil {
		return err
	}
	if new.Email == old.Email && maps.Equal(new.Properties, old.Properties) {
		return nil
	}
	if err := covers(who, gs, old.Properties); err != nil {
		return err
	}
	return covers(who, gs, new.Properties)
}

// Update changes a person's name, address, language, status or properties. Disabling someone signs
// them out everywhere at once and cancels their codes and links. Another address ends the links for a password:
// they may lie in the mailbox of the earlier one, which can be a stranger's after a mistake in typing.
func (s Service) Update(ctx context.Context, who authz.Principal, n store.Account, from Origin) error {
	var err error
	if n.Name, err = cleanName(n.Name); err != nil {
		return err
	}
	if n.Email != "" {
		if n.Email, err = CleanEmail(n.Email); err != nil {
			return err
		}
	}
	n.Properties = composed(n.Properties)
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		old, err := t.Account(n.ID)
		if err != nil {
			return err
		}
		if who.Account == n.ID {
			// People may change their own name and language, nothing that gives rights.
			n.Status, n.Properties, n.Email = old.Status, old.Properties, old.Email
		} else {
			if err := s.MayManage(t, who, n.ID); err != nil {
				return err
			}
			if err := s.mayMove(t, who, old, n); err != nil {
				return err
			}
		}
		if err := s.keepOwner(t, func() error { return taken(t.UpdateAccount(n)) }); err != nil {
			return err
		}
		if n.Status != "active" {
			if err := t.EndSessions(n.ID, ""); err != nil {
				return err
			}
			if err := t.DeleteCodes(n.ID); err != nil {
				return err
			}
		} else if n.Email != old.Email {
			if err := t.DeleteLinks(n.ID); err != nil {
				return err
			}
		}
		if err := s.rightsChanged(t, n.ID); err != nil {
			return err
		}
		return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "account.updated", ObjectKind: "account", ObjectID: n.ID, IP: from.IP,
			Details: map[string]any{"status": n.Status, "email_changed": n.Email != old.Email, "properties_changed": changed(old.Properties, n.Properties)}})
	})
}

// changed names the properties that differ, without their values.
func changed(old, new map[string]string) []string {
	names := []string{}
	for k, v := range new {
		if w, had := old[k]; !had || v != w {
			names = append(names, k)
		}
	}
	for k := range old {
		if _, has := new[k]; !has {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	return names
}

// Invite makes a single-use link for someone to choose a password ("invite" for the first time, "reset" for
// somebody who has or had one). With endOld the password that they have ends at once, and so does everything that
// somebody who knows it may have: every browser is signed out, and earlier codes and links stop working. Connected
// devices stay; they are disconnected on their own page.
func (s Service) Invite(ctx context.Context, who authz.Principal, account string, endOld bool, from Origin) (token, kind string, expires int64, err error) {
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := t.Account(account)
		if err != nil {
			return err
		}
		if endOld = endOld && a.PasswordHash != ""; endOld {
			if who.Account == a.ID {
				return ErrOwnPassword // they would lock themselves out, and have a page for a new one
			}
			if err := t.DeleteCodes(a.ID); err != nil {
				return err
			}
			a.PasswordHash, a.PasswordEndedAt = "", s.Site.Clock.Ms() // as it will be, for the link
		}
		if token, kind, expires, err = s.invite(t, who, a, from); err != nil || !endOld {
			return err
		}
		if err := s.keepOwner(t, func() error { return t.EndPassword(a.ID, a.PasswordEndedAt) }); err != nil {
			return err
		}
		if err := t.EndSessions(a.ID, ""); err != nil {
			return err
		}
		return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "account.password_ended", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
	return token, kind, expires, err
}

// invite makes the link. Earlier ones for this person end, whoever made them: a new one is often made because an
// earlier one has got into the wrong hands.
func (s Service) invite(t *store.Tx, who authz.Principal, a store.Account, from Origin) (token, kind string, expires int64, err error) {
	token, kind = id.Token(24), "invite"
	// Who has no password has no other way in than this link, and may be away for some days.
	life := 7 * day
	if a.PasswordHash != "" {
		kind, life = "reset", day
	} else if a.PasswordEndedAt > 0 {
		kind = "reset"
	}
	if err := s.mayMake(t, who, kind, a.ID); err != nil {
		return "", "", 0, err
	}
	if a.Status != "active" {
		return "", "", 0, ErrDisabled
	}
	if a.Email == "" {
		return "", "", 0, ErrEmail
	}
	if err := t.DeleteLinks(a.ID); err != nil {
		return "", "", 0, err
	}
	now := s.Site.Clock.Ms()
	expires = now + life.Milliseconds()
	if err := t.AddCode(store.Code{Hash: s.hash("password", token), Kind: kind, Account: a.ID, CreatedBy: who.Account, CreatedAt: now, ExpiresAt: expires}); err != nil {
		return "", "", 0, err
	}
	return token, kind, expires, audit.Append(t, now, who, audit.Event{Action: "account." + kind + "_link", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
}

// ResetLink is Invite for whoever runs the server, on its own machine. It is the way back in for an
// owner whom nobody else can help. With dropStep it also switches their second step off, for when the
// phone with the authenticator app and the recovery codes are both gone. asks reports whether the
// person has a second step that stays on.
func (s Service) ResetLink(ctx context.Context, email string, dropStep bool) (token string, expires int64, asks bool, err error) {
	if email, err = CleanEmail(email); err != nil {
		return "", 0, false, err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := t.AccountByEmail(email)
		if err != nil {
			return err
		}
		if token, _, expires, err = s.invite(t, authz.System, a, Origin{}); err != nil {
			return err
		}
		asks = a.TOTPConfirmed > 0 && !dropStep
		if !dropStep || a.TOTPConfirmed == 0 {
			return nil
		}
		return s.stopSecondStep(t, authz.System, a.ID, Origin{})
	})
	return token, expires, asks, err
}

// AddHere gives the person with this address a role for the whole server and makes a link for a password,
// for whoever runs the server, on its own machine. If nobody has the address, it adds them first, for
// which it needs their name.
func (s Service) AddHere(ctx context.Context, name, email, role string) (a store.Account, token string, expires int64, err error) {
	if email, err = CleanEmail(email); err != nil {
		return a, "", 0, err
	}
	gift := RoleGift{Role: role, Rows: authz.AllRows}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err = t.AccountByEmail(email)
		if errors.Is(err, store.ErrNotFound) {
			a = store.Account{ID: id.New(), Email: email, Language: s.Site.Settings().Languages[0], Status: "active", CreatedAt: s.Site.Clock.Ms()}
			if a.Name, err = cleanName(name); err == nil {
				err = s.add(t, authz.System, a, []RoleGift{gift}, Origin{})
			}
		} else if err == nil {
			_, err = s.give(t, authz.System, a.ID, gift, Origin{})
		}
		if err == nil {
			token, _, expires, err = s.invite(t, authz.System, a, Origin{})
		}
		return err
	})
	return a, token, expires, err
}

// Invitation tells the holder of a link whose account it is for.
func (s Service) Invitation(ctx context.Context, token string) (a store.Account, err error) {
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		_, a, err = s.peek(t, token, links...)
		return err
	})
	return a, err
}

// spend uses up a code and returns whose it is, and of which kind it was.
func (s Service) spend(t *store.Tx, hash string, kinds ...string) (a store.Account, kind string, err error) {
	for _, kind := range kinds {
		c, err := t.UseCode(hash, kind, s.Site.Clock.Ms())
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return a, kind, err
		}
		a, err = s.holder(t, c)
		return a, kind, err
	}
	return a, "", ErrCodeInvalid
}

// holder returns whose account a code opens. A code waits for days, so everything that allowed it is
// checked again: the person is active, and whoever made it is too and may still make one.
func (s Service) holder(t *store.Tx, c store.Code) (store.Account, error) {
	a, err := t.Account(c.Account)
	if err != nil {
		return a, err
	}
	if a.Status != "active" {
		return a, ErrCodeInvalid
	}
	maker := authz.System // without a name, it was made on the server's own machine
	if c.CreatedBy != "" {
		m, err := t.Account(c.CreatedBy)
		if err != nil {
			return a, err
		}
		if maker, err = t.Principal(m, s.Site.Clock.Ms()); err != nil {
			return a, err
		}
	}
	err = s.mayMake(t, maker, c.Kind, a.ID)
	if errors.Is(err, authz.ErrDenied) || errors.Is(err, ErrSecondStep) {
		return a, ErrCodeInvalid
	}
	return a, err
}

// Accept uses a link to set a password. Every other browser of that person is signed out, and other
// codes and links for their account stop working. The link proves the mailbox, not the second step:
// people who have one get ErrCodeNeeded and sign in normally with the new password.
func (s Service) Accept(ctx context.Context, token, password string, from Origin, start Start) error {
	a, err := s.Invitation(ctx, token)
	if err != nil {
		return err
	}
	if err := checkPassword(password, a.Email, a.Name); err != nil {
		return err
	}
	h, err := crypto.HashPassword(ctx, password)
	if err != nil {
		return err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		var kind string
		a, kind, err = s.spend(t, s.hash("password", token), links...)
		if err != nil {
			return err
		}
		if kind != "invite" {
			s.tell(t, a)
		}
		if err := t.SetPassword(a.ID, h); err != nil {
			return err
		}
		if err := t.EndSessions(a.ID, ""); err != nil {
			return err
		}
		if err := t.DeleteCodes(a.ID); err != nil {
			return err
		}
		now := s.Site.Clock.Ms()
		err := audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "account.password_set", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
		if err != nil || a.TOTPConfirmed > 0 {
			return err
		}
		if err := t.LoginOK(a.ID, now); err != nil {
			return err
		}
		return start(t, a)
	})
	if err == nil && a.TOTPConfirmed > 0 {
		return ErrCodeNeeded
	}
	return err
}

// EnrolCode makes a single-use code that connects one device to a person's account. The caller has asked
// for the password: a connected device is as good as a sign-in.
func (s Service) EnrolCode(ctx context.Context, who authz.Principal, account, project string, life time.Duration, from Origin) (code string, expires int64, err error) {
	code = id.Code(10)
	now := s.Site.Clock.Ms()
	expires = now + life.Milliseconds()
	return code, expires, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := t.Account(account)
		if err != nil {
			return err
		}
		if a.Status != "active" {
			return ErrDisabled
		}
		if err := s.mayMake(t, who, "enrol", account); err != nil {
			return err
		}
		if err := t.CreateCode(store.Code{Hash: s.EnrolHash(code), Kind: "enrol", Account: account, CreatedBy: who.Account, CreatedAt: now, ExpiresAt: expires}); err != nil {
			return err
		}
		return audit.Append(t, now, who, audit.Event{Action: "device.code_made", ObjectKind: "account", ObjectID: account, Project: project, IP: from.IP})
	})
}

// EnrolHash is the stored form of an enrolment code.
func (s Service) EnrolHash(code string) string { return s.hash("enrol", id.NormaliseCode(code)) }

// UseEnrolCode spends an enrolment code and returns whose device it connects. It is the only way to
// spend one, because it checks again that the code may still be used.
func (s Service) UseEnrolCode(t *store.Tx, code string) (store.Account, error) {
	a, _, err := s.spend(t, s.EnrolHash(code), "enrol")
	return a, err
}

// SaveRole creates or changes a role made by an administrator.
func (s Service) SaveRole(ctx context.Context, who authz.Principal, r store.Role, from Origin) (store.Role, error) {
	name, err := cleanName(r.Name)
	if err != nil {
		return r, err
	}
	r.Name = name
	if r.Scope != "site" && r.Scope != "project" || len(r.Caps) == 0 {
		return r, ErrRole
	}
	r.Caps = withNeeds(r.Caps)
	for _, c := range r.Caps {
		if !authz.Known(c, r.Scope) {
			return r, ErrRole
		}
	}
	now := s.Site.Clock.Ms()
	isNew := r.ID == ""
	if isNew {
		r.ID, r.CreatedAt = id.New(), now
	}
	return r, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		check := append([]authz.Cap{}, r.Caps...)
		var old store.Role
		if !isNew {
			var err error
			if old, err = t.Role(r.ID); err != nil {
				return err
			}
			if old.Builtin || old.Scope != r.Scope {
				return ErrRole
			}
			check = append(check, old.Caps...)
		}
		// Changing a role changes the rights of everyone who holds it, so the same limit applies.
		for _, c := range check {
			if !siteHolds(who, c) {
				return authz.ErrDenied
			}
		}
		if err := t.PutRole(r); errors.Is(err, store.ErrConflict) {
			return ErrRoleTaken
		} else if err != nil {
			return err
		}
		holders, err := t.RoleHolders(r.ID)
		if err != nil {
			return err
		}
		if slices.Contains(holders, who.Account) {
			return ErrOwnGrant
		}
		if len(holders) > 0 {
			// They may hold the role for ever, so what is new and sensitive must be held for ever too.
			lasting := authz.Lasting(who, 0)
			for _, c := range r.Caps {
				if authz.Sensitive(c) && !slices.Contains(old.Caps, c) && !siteHolds(lasting, c) {
					return authz.ErrDenied
				}
			}
		}
		for _, a := range holders {
			if err := s.rightsChanged(t, a); err != nil {
				return err
			}
		}
		return audit.Append(t, now, who, audit.Event{Action: "role.saved", ObjectKind: "role", ObjectID: r.ID, IP: from.IP, Details: map[string]any{"capabilities": r.Caps}})
	})
}

// DeleteRole removes a role that nobody holds.
func (s Service) DeleteRole(ctx context.Context, who authz.Principal, role string, from Origin) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		holders, err := t.RoleHolders(role)
		if err != nil {
			return err
		}
		if len(holders) > 0 {
			return ErrRoleInUse
		}
		if err := t.DeleteRole(role); err != nil {
			return err
		}
		return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "role.deleted", ObjectKind: "role", ObjectID: role, IP: from.IP})
	})
}

func siteHolds(p authz.Principal, c authz.Cap) bool {
	for _, g := range p.Grants {
		if g.Project == "" && slices.Contains(g.Caps, c) {
			return true
		}
	}
	return false
}

func withNeeds(caps []authz.Cap) []authz.Cap {
	have := map[authz.Cap]bool{}
	var add func(authz.Cap)
	add = func(c authz.Cap) {
		if have[c] {
			return
		}
		have[c] = true
		for _, i := range authz.Catalogue {
			if i.ID == c {
				for _, n := range i.Needs {
					add(n)
				}
			}
		}
	}
	for _, c := range caps {
		add(c)
	}
	var out []authz.Cap
	for _, i := range authz.Catalogue {
		if have[i.ID] {
			out = append(out, i.ID)
			delete(have, i.ID)
		}
	}
	for c := range have {
		out = append(out, c) // unknown; the caller refuses it
	}
	return out
}

func codeErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return ErrCodeInvalid
	}
	return err
}

func taken(err error) error {
	if errors.Is(err, store.ErrConflict) {
		return ErrEmailTaken
	}
	return err
}
