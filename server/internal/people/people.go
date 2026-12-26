// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package people holds the rules about accounts: setting up, signing in, inviting, roles.
package people

import (
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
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
	ErrRole          = errors.New("role_invalid")
	ErrRoleInUse     = errors.New("role_in_use")
	ErrDisabled      = errors.New("account_disabled")
)

// PasswordMin is the shortest password accepted. Length matters more than symbols.
const PasswordMin = 10

const (
	loginTries = 10
	loginLock  = 15 * time.Minute
	day        = 24 * time.Hour
)

// Service applies the rules.
type Service struct{ Site *site.Site }

// Origin says where a request came from, for the sign-in history and audit log.
type Origin struct{ IP, UserAgent string }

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
	n = strings.Join(strings.Fields(n), " ")
	if n == "" || utf8.RuneCountInString(n) > 120 || !utf8.ValidString(n) {
		return "", ErrName
	}
	return n, nil
}

func checkPassword(p string, about ...string) error {
	if utf8.RuneCountInString(p) < PasswordMin {
		return ErrPasswordShort
	}
	if len(p) > 1024 {
		return ErrPasswordWeak
	}
	l := strings.ToLower(p)
	first, _ := utf8.DecodeRuneInString(l)
	if strings.Trim(l, string(first)) == "" || common(l) {
		return ErrPasswordWeak
	}
	for _, a := range about {
		a = strings.ToLower(a)
		if at := strings.IndexByte(a, '@'); at > 0 {
			a = a[:at]
		}
		if len(a) >= 4 && len(l)-len(a) < 6 && strings.Contains(l, a) {
			return ErrPasswordWeak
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
func (s Service) Setup(ctx context.Context, code, organisation, name, email, password, language string, from Origin) (store.Account, error) {
	a := store.Account{ID: id.New(), Language: language, Status: "active", CreatedAt: s.Site.Clock.Ms()}
	var err error
	if a.Name, err = cleanName(name); err != nil {
		return a, err
	}
	if a.Email, err = CleanEmail(email); err != nil {
		return a, err
	}
	if err := checkPassword(password, email, organisation); err != nil {
		return a, err
	}
	if a.PasswordHash, err = crypto.HashPassword(password); err != nil {
		return a, err
	}
	st := s.Site.Settings()
	if st.Name, err = cleanName(organisation); err != nil {
		return a, err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if used, err := t.AnyAccount(); err != nil {
			return err
		} else if used {
			return ErrAlreadySetUp
		}
		if _, err := t.UseCode(s.hash("setup", id.NormaliseCode(code)), "setup", a.CreatedAt); err != nil {
			return codeErr(err)
		}
		if err := t.CreateAccount(a); err != nil {
			return taken(err)
		}
		if err := t.CreateGrant(store.Grant{ID: id.New(), Account: a.ID, Role: authz.RoleOwner, Rows: authz.AllRows, CreatedAt: a.CreatedAt}); err != nil {
			return err
		}
		if err := s.Site.SaveSettings(t, st); err != nil {
			return err
		}
		return audit.Append(t, a.CreatedAt, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "site.setup", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
	if err == nil {
		s.Site.Applied(st)
	}
	return a, err
}

// Login checks an e-mail address, password and, when switched on, a code from an authenticator app
// or a recovery code. The same error covers an unknown address and a wrong password.
func (s Service) Login(ctx context.Context, email, password, code string, from Origin) (store.Account, error) {
	now := s.Site.Clock.Ms()
	var a store.Account
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		a, err = t.AccountByEmail(strings.ToLower(strings.TrimSpace(email)))
		return err
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return a, err
	}
	known := err == nil && a.Status == "active"
	if known && a.LockedUntil > now {
		return a, ErrLocked
	}
	if !known {
		a.PasswordHash = ""
	}
	if !crypto.CheckPassword(a.PasswordHash, password) || !known {
		if known {
			err := s.failed(ctx, a, now, from)
			return a, errors.Join(ErrLogin, err)
		}
		return a, ErrLogin
	}
	if a.TOTPConfirmed > 0 {
		if strings.TrimSpace(code) == "" {
			return a, ErrCodeNeeded
		}
		if err := s.secondStep(ctx, a, code); err != nil {
			if errors.Is(err, ErrCodeWrong) {
				err = errors.Join(err, s.failed(ctx, a, now, from))
			}
			return a, err
		}
	}
	return a, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.LoginOK(a.ID, now); err != nil {
			return err
		}
		return audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "session.login", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
}

func (s Service) failed(ctx context.Context, a store.Account, now int64, from Origin) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		// Counted here, not from the copy read earlier: many tries at once must not slip past the lock.
		cur, err := t.Account(a.ID)
		if err != nil {
			return err
		}
		until := int64(0)
		if n := cur.FailedLogins + 1; n >= loginTries && n%5 == 0 {
			// 15 minutes, then twice as long after every five more wrong tries, at most a day.
			until = now + min(loginLock<<min((n-loginTries)/5, 7), day).Milliseconds()
		}
		if err := t.LoginFailed(a.ID, max(until, cur.LockedUntil)); err != nil {
			return err
		}
		return audit.Append(t, now, authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "session.login_failed", ObjectKind: "account", ObjectID: a.ID, IP: from.IP, Details: map[string]any{"locked": until > 0}})
	})
}

func (s Service) secondStep(ctx context.Context, a store.Account, code string) error {
	secret, err := s.Site.Keys.DecryptSecret("accounts|totp_secret|"+a.ID, a.TOTPSecret)
	if err != nil {
		return err
	}
	if step, ok := crypto.CheckTOTP(secret, code, s.Site.Clock(), a.TOTPLastStep); ok {
		err := s.Site.DB.Write(ctx, func(t *store.Tx) error { return t.SetTOTPStep(a.ID, step) })
		if errors.Is(err, store.ErrNotFound) {
			return ErrCodeWrong
		}
		return err
	}
	h := s.hash("recovery|"+a.ID, id.NormaliseCode(code))
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		cur, err := t.Account(a.ID)
		if err != nil {
			return err
		}
		i := slices.Index(cur.Recovery, h)
		if i < 0 {
			return ErrCodeWrong
		}
		if err := audit.Append(t, s.Site.Clock.Ms(), authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "account.recovery_code_used", ObjectKind: "account", ObjectID: a.ID, Details: map[string]any{"left": len(cur.Recovery) - 1}}); err != nil {
			return err
		}
		return t.SetRecovery(a.ID, slices.Delete(cur.Recovery, i, i+1))
	})
}

// StartSecondStep makes a new authenticator secret for the person. It counts only after a code from
// the app has been confirmed.
func (s Service) StartSecondStep(ctx context.Context, account string) (secret []byte, err error) {
	secret = crypto.NewTOTPSecret()
	enc, err := s.Site.Keys.EncryptSecret("accounts|totp_secret|"+account, secret)
	if err != nil {
		return nil, err
	}
	return secret, s.Site.DB.Write(ctx, func(t *store.Tx) error { return t.SetTOTP(account, enc, 0, nil) })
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
		if err := t.SetTOTP(account, nil, 0, nil); err != nil {
			return err
		}
		return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "account.second_step_off", ObjectKind: "account", ObjectID: account, IP: from.IP})
	})
}

// ChangePassword lets a person choose a new password. Their other browsers are signed out, and codes
// and links for their account stop working.
func (s Service) ChangePassword(ctx context.Context, a store.Account, old, new, session string, from Origin) error {
	if !crypto.CheckPassword(a.PasswordHash, old) {
		return ErrPasswordWrong
	}
	if err := checkPassword(new, a.Email, a.Name); err != nil {
		return err
	}
	h, err := crypto.HashPassword(new)
	if err != nil {
		return err
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.SetPassword(a.ID, h); err != nil {
			return err
		}
		if err := t.EndSessions(a.ID, session); err != nil {
			return err
		}
		if err := t.DeleteCodes(a.ID); err != nil {
			return err
		}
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

// Add creates a person, optionally with roles. With an e-mail address they can later be invited to
// sign in to the website.
func (s Service) Add(ctx context.Context, who authz.Principal, name, email, language string, properties map[string]string, roles []RoleGift, from Origin) (store.Account, error) {
	a := store.Account{ID: id.New(), Language: language, Status: "active", Properties: properties, CreatedAt: s.Site.Clock.Ms(), CreatedBy: who.Account}
	var err error
	if a.Name, err = cleanName(name); err != nil {
		return a, err
	}
	if strings.TrimSpace(email) != "" {
		if a.Email, err = CleanEmail(email); err != nil {
			return a, err
		}
	}
	return a, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.CreateAccount(a); err != nil {
			return taken(err)
		}
		err := audit.Append(t, a.CreatedAt, who, audit.Event{Action: "account.created", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
		if err != nil {
			return err
		}
		for _, g := range roles {
			if _, err := s.give(t, who, a.ID, g, from); err != nil {
				return err
			}
		}
		return nil
	})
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

func (s Service) saveGrant(t *store.Tx, who authz.Principal, g store.Grant, from Origin) error {
	if err := t.CreateGrant(g); err != nil {
		return err
	}
	if err := s.rightsChanged(t, g.Account); err != nil {
		return err
	}
	return audit.Append(t, g.CreatedAt, who, audit.Event{Action: "role.given", ObjectKind: "account", ObjectID: g.Account, Project: g.Project, IP: from.IP,
		Details: map[string]any{"role": g.Role, "rows": g.Rows, "expires_at": g.ExpiresAt}})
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
		if err := authz.MayGrant(who, s.now(g), a.Properties); err != nil {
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
func (s Service) now(g store.Grant) authz.Grant {
	g.ExpiresAt = s.Site.Clock.Ms()
	return g.Gives()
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

func (s Service) rightsChanged(t *store.Tx, account string) error {
	if err := t.RightsChanged(account); err != nil {
		return err
	}
	return t.Changed("account", account, "", account)
}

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

func (s Service) rights(t *store.Tx, account string) (store.Account, []store.Grant, error) {
	a, err := t.Account(account)
	if err != nil {
		return a, nil, err
	}
	gs, err := t.Grants(account, s.Site.Clock.Ms())
	return a, gs, err
}

// MayActAs reports whether who may make a password link for this person, which amounts to signing in
// as them: who must already hold everything that would show, for as long as the person does.
func (s Service) MayActAs(t *store.Tx, who authz.Principal, account string) error {
	a, gs, err := s.rights(t, account)
	if err != nil {
		return err
	}
	return covers(who, gs, a.Properties)
}

// MayEnrol reports whether who may connect a device to this person's account. That is MayActAs, and
// also for people managers when the person only fills in forms: setting up phones is their job.
func (s Service) MayEnrol(t *store.Tx, who authz.Principal, account string) error {
	a, gs, err := s.rights(t, account)
	if err != nil {
		return err
	}
	if onlyCollects(gs) && authz.Can(who, authz.PeopleManage, "") {
		return nil
	}
	return covers(who, gs, a.Properties)
}

// OnlyCollects reports whether a person's rights are no more than filling in and sending forms.
func (s Service) OnlyCollects(ctx context.Context, account string) (yes bool, err error) {
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		_, gs, err := s.rights(t, account)
		yes = onlyCollects(gs)
		return err
	})
	return yes, err
}

func covers(who authz.Principal, gs []store.Grant, properties map[string]string) error {
	for _, g := range gs {
		if err := authz.Covers(who, g.Gives(), properties); err != nil {
			return err
		}
	}
	return nil
}

func onlyCollects(gs []store.Grant) bool {
	return !slices.ContainsFunc(gs, func(g store.Grant) bool { return !authz.OnlyCollects(g.Caps) })
}

// mayMove checks a change of address or properties. The address is where a new password would go, and
// properties decide which records a limited role shows, so both need more than managing people. The
// properties of someone who only fills in forms show nobody anything.
func (s Service) mayMove(t *store.Tx, who authz.Principal, old, new store.Account) error {
	gs, err := t.Grants(old.ID, s.Site.Clock.Ms())
	if err != nil {
		return err
	}
	if new.Email == old.Email && (maps.Equal(new.Properties, old.Properties) || onlyCollects(gs)) {
		return nil
	}
	if err := covers(who, gs, old.Properties); err != nil {
		return err
	}
	return covers(who, gs, new.Properties)
}

// Update changes a person's name, address, language, status or properties. Disabling someone signs
// them out everywhere at once and cancels their codes and links.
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

// Invite makes a single-use link for someone to choose a password ("invite" for the first time,
// "reset" later). The caller must already have checked PeopleManage, or TeamManage in one of the
// person's projects.
func (s Service) Invite(ctx context.Context, who authz.Principal, account string, from Origin) (token, kind string, expires int64, err error) {
	token = id.Token(24)
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := t.Account(account)
		if err != nil {
			return err
		}
		if err := s.MayActAs(t, who, account); err != nil {
			return err
		}
		if a.Status != "active" {
			return ErrDisabled
		}
		if a.Email == "" {
			return ErrEmail
		}
		kind = "invite"
		life := 7 * day
		if a.PasswordHash != "" {
			kind, life = "reset", day
		}
		now := s.Site.Clock.Ms()
		expires = now + life.Milliseconds()
		if err := t.CreateCode(store.Code{Hash: s.hash("password", token), Kind: kind, Account: account, CreatedBy: who.Account, CreatedAt: now, ExpiresAt: expires}); err != nil {
			return err
		}
		return audit.Append(t, now, who, audit.Event{Action: "account." + kind + "_link", ObjectKind: "account", ObjectID: account, IP: from.IP})
	})
	return token, kind, expires, err
}

// Invitation tells the holder of a link whose account it is for.
func (s Service) Invitation(ctx context.Context, token string) (a store.Account, err error) {
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		c, err := t.PeekCode(s.hash("password", token), "invite", now)
		if errors.Is(err, store.ErrNotFound) {
			c, err = t.PeekCode(s.hash("password", token), "reset", now)
		}
		if err != nil {
			return codeErr(err)
		}
		a, err = s.holder(t, c)
		return err
	})
	return a, err
}

// spend uses up a code and returns whose it is.
func (s Service) spend(t *store.Tx, hash string, kinds ...string) (store.Account, error) {
	for _, kind := range kinds {
		c, err := t.UseCode(hash, kind, s.Site.Clock.Ms())
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return store.Account{}, err
		}
		return s.holder(t, c)
	}
	return store.Account{}, ErrCodeInvalid
}

// holder returns whose account a code opens. A code waits for days, so everything that allowed it is
// checked again: the person is active, and so is whoever made it, who may still act as them. A code
// without a maker was made on the server's own machine.
func (s Service) holder(t *store.Tx, c store.Code) (store.Account, error) {
	a, err := t.Account(c.Account)
	if err != nil {
		return a, err
	}
	if a.Status != "active" {
		return a, ErrCodeInvalid
	}
	if c.CreatedBy == "" || c.CreatedBy == a.ID {
		return a, nil
	}
	m, err := t.Account(c.CreatedBy)
	if err != nil {
		return a, err
	}
	who, err := t.Principal(m, s.Site.Clock.Ms())
	if err != nil {
		return a, err
	}
	may := s.MayActAs
	if c.Kind == "enrol" {
		may = s.MayEnrol
	}
	err = may(t, who, a.ID)
	if m.Status != "active" || errors.Is(err, authz.ErrDenied) {
		return a, ErrCodeInvalid
	}
	return a, err
}

// Accept uses a link to set a password. Every other browser of that person is signed out, and other
// codes and links for their account stop working.
func (s Service) Accept(ctx context.Context, token, password string, from Origin) (store.Account, error) {
	a, err := s.Invitation(ctx, token)
	if err != nil {
		return a, err
	}
	if err := checkPassword(password, a.Email, a.Name); err != nil {
		return a, err
	}
	h, err := crypto.HashPassword(password)
	if err != nil {
		return a, err
	}
	return a, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		a, err := s.spend(t, s.hash("password", token), "invite", "reset")
		if err != nil {
			return err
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
		return audit.Append(t, s.Site.Clock.Ms(), authz.Principal{Kind: "account", Account: a.ID}, audit.Event{Action: "account.password_set", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
}

// EnrolCode makes a single-use code that connects one device to a person's account. The caller must
// already have checked DevicesManage in one of the person's projects, or PeopleManage.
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
		if who.Account != account {
			if err := s.MayEnrol(t, who, account); err != nil {
				return err
			}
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
	return s.spend(t, s.EnrolHash(code), "enrol")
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
		if err := t.PutRole(r); err != nil {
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
