// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
	"fmt"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// Account is a person.
type Account struct {
	ID           string
	Name         string
	Email        string
	PasswordHash string
	// PasswordEndedAt is when somebody ended the password that this person had, until they have chosen another one.
	PasswordEndedAt int64
	TOTPSecret      []byte
	TOTPConfirmed   int64
	TOTPLastStep    int64
	Recovery        []string
	Language        string
	Status          string
	Properties      map[string]string
	PermVersion     int64
	FailedLogins    int64
	LockedUntil     int64
	CreatedAt       int64
	CreatedBy       string
	LastLoginAt     int64
}

const accountCols = `a.id, a.name, COALESCE(a.email, ''), COALESCE(a.password_hash, ''), COALESCE(a.password_ended_at, 0), a.totp_secret,
	COALESCE(a.totp_confirmed_at, 0), a.totp_last_step, COALESCE(a.recovery_codes, '[]'), a.language, a.status, a.properties,
	a.perm_version, a.failed_logins, COALESCE(a.locked_until, 0), a.created_at, COALESCE(a.created_by, ''), COALESCE(a.last_login_at, 0)`

func scanAccount(scan func(...any) error) (Account, error) {
	var a Account
	var props, rec string
	err := scan(&a.ID, &a.Name, &a.Email, &a.PasswordHash, &a.PasswordEndedAt, &a.TOTPSecret, &a.TOTPConfirmed, &a.TOTPLastStep, &rec,
		&a.Language, &a.Status, &props, &a.PermVersion, &a.FailedLogins, &a.LockedUntil, &a.CreatedAt, &a.CreatedBy, &a.LastLoginAt)
	if err != nil {
		return a, wrap(err)
	}
	if err := json.Unmarshal([]byte(rec), &a.Recovery); err != nil {
		return a, err
	}
	return a, json.Unmarshal([]byte(props), &a.Properties)
}

// CreateAccount adds a person. A taken e-mail address gives ErrConflict.
func (t *Tx) CreateAccount(a Account) error {
	_, err := t.Exec(`INSERT INTO accounts (id, name, email, password_hash, language, status, properties, created_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?)`,
		a.ID, a.Name, null(a.Email), null(a.PasswordHash), a.Language, a.Status, JSON(orEmpty(a.Properties)), a.CreatedAt, null(a.CreatedBy))
	return err
}

// Account returns a person by ID.
func (t *Tx) Account(id string) (Account, error) { return t.oneAccount(`a.id = ?`, id) }

// AccountByEmail returns a person by e-mail address (already in lower case).
func (t *Tx) AccountByEmail(email string) (Account, error) { return t.oneAccount(`a.email = ?`, email) }

func (t *Tx) oneAccount(where string, arg any) (Account, error) {
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT `+accountCols+` FROM accounts a WHERE `+where), arg)
	return scanAccount(row.Scan)
}

// inProject picks the people with a grant in a project. With EXISTS in place of IN, SQLite would go
// through all grants of the project again for each person.
const inProject = ` WHERE a.id IN (SELECT g.account_id FROM grants g WHERE g.project_id = ?)`

// Accounts lists people, optionally only those with a grant in a project, by name.
func (t *Tx) Accounts(project string) ([]Account, error) {
	q, args := `SELECT `+accountCols+` FROM accounts a`, []any(nil)
	if project != "" {
		q += inProject
		args = []any{project}
	}
	out := []Account{}
	err := t.Rows(q+` ORDER BY `+t.kind.Composed("a.name")+`, a.id`, args, func(scan func(...any) error) error {
		a, err := scanAccount(scan)
		out = append(out, a)
		return err
	})
	return out, err
}

// UpdateAccount saves the fields an administrator or the person may change.
func (t *Tx) UpdateAccount(a Account) error {
	return t.MustChange(`UPDATE accounts SET name = ?, email = ?, language = ?, status = ?, properties = `+t.kind.JSONParam()+` WHERE id = ?`,
		a.Name, null(a.Email), a.Language, a.Status, JSON(orEmpty(a.Properties)), a.ID)
}

// SetPassword replaces the password hash and clears failed attempts.
func (t *Tx) SetPassword(id, hash string) error {
	return t.MustChange(`UPDATE accounts SET password_hash = ?, password_ended_at = NULL, failed_logins = 0, locked_until = NULL WHERE id = ?`, hash, id)
}

// EndPassword leaves a person without a password. Only a link lets them choose one again.
func (t *Tx) EndPassword(id string, at int64) error {
	return t.MustChange(`UPDATE accounts SET password_hash = NULL, password_ended_at = ?, failed_logins = 0, locked_until = NULL WHERE id = ?`, at, id)
}

// SetTOTP saves the state of the second sign-in step.
func (t *Tx) SetTOTP(id string, secret []byte, confirmedAt int64, recovery []string) error {
	var s any
	if secret != nil {
		s = secret
	}
	return t.MustChange(`UPDATE accounts SET totp_secret = ?, totp_confirmed_at = ?, totp_last_step = 0, recovery_codes = `+t.kind.JSONParam()+` WHERE id = ?`,
		s, nullInt(confirmedAt), JSON(recovery), id)
}

// SetTOTPStep remembers the newest code used, so that it cannot be used again.
func (t *Tx) SetTOTPStep(id string, step int64) error {
	return t.MustChange(`UPDATE accounts SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?`, step, id, step)
}

// SetRecovery replaces the remaining recovery codes (hashes).
func (t *Tx) SetRecovery(id string, hashes []string) error {
	return t.MustChange(`UPDATE accounts SET recovery_codes = `+t.kind.JSONParam()+` WHERE id = ?`, JSON(hashes), id)
}

// LoginFailed counts a wrong password and locks the account until the given time (0 = not locked).
func (t *Tx) LoginFailed(id string, lockedUntil int64) error {
	return t.MustChange(`UPDATE accounts SET failed_logins = failed_logins + 1, locked_until = ? WHERE id = ?`, nullInt(lockedUntil), id)
}

// LoginOK clears failed attempts and notes the time.
func (t *Tx) LoginOK(id string, at int64) error {
	return t.MustChange(`UPDATE accounts SET failed_logins = 0, locked_until = NULL, last_login_at = ? WHERE id = ?`, at, id)
}

// RightsChanged makes every device of a person ask again for everything it may see. It belongs in the
// transaction of every change to what a person may do.
func (t *Tx) RightsChanged(account string) error {
	if err := t.MustChange(`UPDATE accounts SET perm_version = perm_version + 1 WHERE id = ?`, account); err != nil {
		return err
	}
	return t.Changed("account", account, "", account)
}

// Session is a signed-in browser.
type Session struct {
	Hash        string
	Account     string
	CreatedAt   int64
	LastSeenAt  int64
	ExpiresAt   int64
	ConfirmedAt int64
	IP          string
	UserAgent   string
}

// CreateSession saves a session, and removes those of the same person whose time is up: most people
// close the browser without signing out. Sessions that only lie idle stay, because an administrator
// can allow a longer idle time.
func (t *Tx) CreateSession(s Session) error {
	if _, err := t.Exec(`DELETE FROM sessions WHERE account_id = ? AND expires_at <= ?`, s.Account, s.CreatedAt); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO sessions (id_hash, account_id, created_at, last_seen_at, expires_at, confirmed_at, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, s.Hash, s.Account, s.CreatedAt, s.LastSeenAt, s.ExpiresAt, s.ConfirmedAt, s.IP, s.UserAgent)
	return err
}

// Session returns a session by the hash of its ID.
func (t *Tx) Session(hash string) (Session, error) {
	s := Session{Hash: hash}
	err := t.Row(`SELECT account_id, created_at, last_seen_at, expires_at, confirmed_at, ip, user_agent FROM sessions WHERE id_hash = ?`,
		[]any{hash}, &s.Account, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.ConfirmedAt, &s.IP, &s.UserAgent)
	return s, err
}

// Sessions lists the sessions with which a person is signed in at this moment, newest first. idle is
// after how many milliseconds without use a session ends.
func (t *Tx) Sessions(account string, now, idle int64) ([]Session, error) {
	out := []Session{}
	err := t.Rows(`SELECT id_hash, created_at, last_seen_at, expires_at, confirmed_at, ip, user_agent FROM sessions
		WHERE account_id = ? AND expires_at > ? AND last_seen_at > ? ORDER BY last_seen_at DESC`,
		[]any{account, now, now - idle}, func(scan func(...any) error) error {
			s := Session{Account: account}
			err := scan(&s.Hash, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.ConfirmedAt, &s.IP, &s.UserAgent)
			out = append(out, s)
			return err
		})
	return out, err
}

// TouchSession notes that a session was used.
func (t *Tx) TouchSession(hash string, at int64) error {
	_, err := t.Exec(`UPDATE sessions SET last_seen_at = ? WHERE id_hash = ?`, at, hash)
	return err
}

// ConfirmSession notes that the person entered their password again.
func (t *Tx) ConfirmSession(hash string, at int64) error {
	return t.MustChange(`UPDATE sessions SET confirmed_at = ? WHERE id_hash = ?`, at, hash)
}

// EndSession removes one session.
func (t *Tx) EndSession(hash string) error {
	_, err := t.Exec(`DELETE FROM sessions WHERE id_hash = ?`, hash)
	return err
}

// EndSessions removes a person's sessions except one (which may be empty).
func (t *Tx) EndSessions(account, except string) error {
	_, err := t.Exec(`DELETE FROM sessions WHERE account_id = ? AND id_hash <> ?`, account, except)
	return err
}

// Code is a single-use code or link. Only its hash is stored.
type Code struct {
	Hash      string
	Kind      string
	Account   string
	CreatedBy string
	CreatedAt int64
	ExpiresAt int64
}

// CreateCode saves a code and cancels unused earlier codes of the same kind for the same person.
func (t *Tx) CreateCode(c Code) error {
	if _, err := t.Exec(`DELETE FROM one_time_codes WHERE kind = ? AND COALESCE(account_id, '') = ? AND used_at IS NULL`, c.Kind, c.Account); err != nil {
		return err
	}
	return t.AddCode(c)
}

// AddCode saves a code beside the earlier ones of its kind, which go on working until DeleteOlderCodes.
func (t *Tx) AddCode(c Code) error {
	_, err := t.Exec(`INSERT INTO one_time_codes (hash, kind, account_id, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		c.Hash, c.Kind, null(c.Account), null(c.CreatedBy), c.CreatedAt, c.ExpiresAt)
	return err
}

// UseCode spends a code. A wrong, used or expired code gives ErrNotFound, without saying which.
func (t *Tx) UseCode(hash, kind string, now int64) (Code, error) {
	c := Code{Hash: hash, Kind: kind}
	err := t.Row(`UPDATE one_time_codes SET used_at = ? WHERE hash = ? AND kind = ? AND used_at IS NULL AND expires_at > ?
		RETURNING COALESCE(account_id, ''), COALESCE(created_by, ''), created_at, expires_at`,
		[]any{now, hash, kind, now}, &c.Account, &c.CreatedBy, &c.CreatedAt, &c.ExpiresAt)
	return c, err
}

// PeekCode returns an unused, unexpired code without spending it.
func (t *Tx) PeekCode(hash, kind string, now int64) (Code, error) {
	c := Code{Hash: hash, Kind: kind}
	err := t.Row(`SELECT COALESCE(account_id, ''), COALESCE(created_by, ''), created_at, expires_at FROM one_time_codes
		WHERE hash = ? AND kind = ? AND used_at IS NULL AND expires_at > ?`, []any{hash, kind, now},
		&c.Account, &c.CreatedBy, &c.CreatedAt, &c.ExpiresAt)
	return c, err
}

// DeleteOlderCodes cancels the unused codes of the same kind for the same person that were made before this one, as
// long as it can still be used itself.
func (t *Tx) DeleteOlderCodes(hash string) error {
	_, err := t.Exec(`DELETE FROM one_time_codes WHERE used_at IS NULL AND EXISTS (SELECT 1 FROM one_time_codes n WHERE n.hash = ? AND n.used_at IS NULL
		AND n.kind = one_time_codes.kind AND n.account_id = one_time_codes.account_id AND n.created_at > one_time_codes.created_at)`, hash)
	return err
}

// DeleteCodes cancels a person's unused codes and links of every kind.
func (t *Tx) DeleteCodes(account string) error {
	_, err := t.Exec(`DELETE FROM one_time_codes WHERE account_id = ? AND used_at IS NULL`, account)
	return err
}

// DeleteLinks cancels a person's unused links for a password, and leaves codes for their devices.
func (t *Tx) DeleteLinks(account string) error {
	_, err := t.Exec(`DELETE FROM one_time_codes WHERE account_id = ? AND used_at IS NULL AND kind IN ('invite', 'reset', 'forgot')`, account)
	return err
}

// CancelEnrolCodes cancels every unused code for connecting a device, and returns the names of the people
// whose code could still have been used.
func (t *Tx) CancelEnrolCodes(now int64) ([]string, error) {
	var names []string
	err := t.Rows(`SELECT a.name FROM one_time_codes c JOIN accounts a ON a.id = c.account_id
		WHERE c.kind = 'enrol' AND c.used_at IS NULL AND c.expires_at > ? ORDER BY `+t.kind.Composed("a.name")+`, a.id`, []any{now}, func(scan func(...any) error) error {
		var name string
		err := scan(&name)
		names = append(names, name)
		return err
	})
	if err != nil {
		return nil, err
	}
	_, err = t.Exec(`DELETE FROM one_time_codes WHERE kind = 'enrol' AND used_at IS NULL`)
	return names, err
}

// EndAccess signs everyone out, cancels every code and link that was not used, and ends every link to results of live
// sessions.
func (t *Tx) EndAccess() error {
	if _, err := t.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	if _, err := t.Exec(`DELETE FROM live_shares`); err != nil {
		return err
	}
	_, err := t.Exec(`DELETE FROM one_time_codes WHERE used_at IS NULL`)
	return err
}

// CleanAccess removes sessions that have ended or were last used before a time, and codes that were
// spent or are too old. None of them lets anyone in any more. It returns how many there were.
func (t *Tx) CleanAccess(now, idleSince int64) (int64, error) {
	sessions, err := t.Exec(`DELETE FROM sessions WHERE expires_at <= ? OR last_seen_at <= ?`, now, idleSince)
	if err != nil {
		return 0, err
	}
	codes, err := t.Exec(`DELETE FROM one_time_codes WHERE expires_at <= ? OR used_at IS NOT NULL`, now)
	return sessions + codes, err
}

// Role is a named set of capabilities.
type Role struct {
	ID          string
	Scope       string
	Name        string
	Description string
	Caps        []authz.Cap
	Builtin     bool
	CreatedAt   int64
}

// PutRole creates or replaces a role. A role made by an administrator with a name already in use
// gives ErrConflict. A ready-made role always gets in, even if an own role has its name, because the
// server must start after an upgrade; that own role keeps its name.
func (t *Tx) PutRole(r Role) error {
	if !r.Builtin {
		var taken int
		if err := t.Row(`SELECT COUNT(*) FROM roles b WHERE b.scope = ? AND b.name = ? AND b.builtin = 1
			AND NOT EXISTS (SELECT 1 FROM roles own WHERE own.id = ? AND own.name = b.name)`, []any{r.Scope, r.Name, r.ID}, &taken); err != nil {
			return err
		}
		if taken > 0 {
			return fmt.Errorf("%w: a ready-made role has this name", ErrConflict)
		}
	}
	_, err := t.Exec(`INSERT INTO roles (id, scope, name, description, capabilities, builtin, created_at)
		VALUES (?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description, capabilities = excluded.capabilities`,
		r.ID, r.Scope, r.Name, r.Description, JSON(r.Caps), flag(r.Builtin), r.CreatedAt)
	return err
}

// Roles lists all roles: ready-made first, then by name.
func (t *Tx) Roles() ([]Role, error) {
	out := []Role{}
	err := t.Rows(`SELECT id, scope, name, description, capabilities, builtin, created_at FROM roles ORDER BY scope DESC, builtin DESC, created_at, name`, nil,
		func(scan func(...any) error) error {
			r, err := scanRole(scan)
			out = append(out, r)
			return err
		})
	return out, err
}

// Role returns one role.
func (t *Tx) Role(id string) (Role, error) {
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT id, scope, name, description, capabilities, builtin, created_at FROM roles WHERE id = ?`), id)
	return scanRole(row.Scan)
}

func scanRole(scan func(...any) error) (Role, error) {
	var r Role
	var caps string
	if err := scan(&r.ID, &r.Scope, &r.Name, &r.Description, &caps, &r.Builtin, &r.CreatedAt); err != nil {
		return r, wrap(err)
	}
	return r, json.Unmarshal([]byte(caps), &r.Caps)
}

// RoleHolders lists the people who hold a role.
func (t *Tx) RoleHolders(role string) ([]string, error) {
	var out []string
	err := t.Rows(`SELECT DISTINCT account_id FROM grants WHERE role_id = ?`, []any{role}, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// DeleteRole removes a role nobody holds.
func (t *Tx) DeleteRole(id string) error {
	return t.MustChange(`DELETE FROM roles WHERE id = ? AND builtin = 0`, id)
}

// Grant is a role given to a person.
type Grant struct {
	ID        string
	Account   string
	Project   string
	Role      string
	Rows      authz.Rows
	ExpiresAt int64
	CreatedAt int64
	CreatedBy string
	// Caps is filled when reading.
	Caps []authz.Cap
}

// Gives returns the grant as the permission check sees it.
func (g Grant) Gives() authz.Grant {
	return authz.Grant{Project: g.Project, Role: g.Role, Caps: g.Caps, Rows: g.Rows, ExpiresAt: g.ExpiresAt}
}

// CreateGrant gives a role. Giving the same role twice in the same place is ErrConflict.
func (t *Tx) CreateGrant(g Grant) error {
	_, err := t.Exec(`INSERT INTO grants (id, account_id, project_id, role_id, row_scope, expires_at, created_at, created_by)
		VALUES (?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?)`,
		g.ID, g.Account, null(g.Project), g.Role, JSON(g.Rows), nullInt(g.ExpiresAt), g.CreatedAt, null(g.CreatedBy))
	return err
}

// Grants lists a person's roles; expired ones are included only when now is 0.
func (t *Tx) Grants(account string, now int64) ([]Grant, error) {
	return t.grants(`g.account_id = ? AND (g.expires_at IS NULL OR g.expires_at > ?)
		AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.id = g.project_id AND p.deleted_at IS NOT NULL)`, account, now)
}

// ProjectGrants lists the roles given in one project.
func (t *Tx) ProjectGrants(project string) ([]Grant, error) {
	return t.grants(`g.project_id = ?`, project)
}

// SiteGrants lists the roles given for the whole site.
func (t *Tx) SiteGrants() ([]Grant, error) { return t.grants(`g.project_id IS NULL`) }

// Grant returns one grant.
func (t *Tx) Grant(id string) (Grant, error) {
	g, err := t.grants(`g.id = ?`, id)
	if err == nil && len(g) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Grant{}, err
	}
	return g[0], nil
}

func (t *Tx) grants(where string, args ...any) ([]Grant, error) {
	out := []Grant{}
	err := t.Rows(`SELECT g.id, g.account_id, COALESCE(g.project_id, ''), g.role_id, g.row_scope, COALESCE(g.expires_at, 0), g.created_at, COALESCE(g.created_by, ''), r.capabilities
		FROM grants g JOIN roles r ON r.id = g.role_id WHERE `+where+` ORDER BY g.created_at, g.id`, args,
		func(scan func(...any) error) error {
			var g Grant
			var rows, caps string
			if err := scan(&g.ID, &g.Account, &g.Project, &g.Role, &rows, &g.ExpiresAt, &g.CreatedAt, &g.CreatedBy, &caps); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(rows), &g.Rows); err != nil {
				return err
			}
			out = append(out, g)
			return json.Unmarshal([]byte(caps), &out[len(out)-1].Caps)
		})
	return out, err
}

// DeleteGrant takes a role away.
func (t *Tx) DeleteGrant(id string) error {
	return t.MustChange(`DELETE FROM grants WHERE id = ?`, id)
}

// ActiveOwners counts the people who can sign in and hold the owner role without an end date.
func (t *Tx) ActiveOwners() (int, error) {
	var n int
	err := t.Row(`SELECT COUNT(DISTINCT a.id) FROM accounts a JOIN grants g ON g.account_id = a.id
		WHERE g.role_id = ? AND g.project_id IS NULL AND g.expires_at IS NULL
		AND a.status = 'active' AND a.password_hash IS NOT NULL AND a.email IS NOT NULL`, []any{authz.RoleOwner}, &n)
	return n, err
}

// AnyAccount reports whether anyone has ever had an account here. Accounts are never deleted.
func (t *Tx) AnyAccount() (bool, error) {
	var n int
	err := t.Row(`SELECT COUNT(*) FROM (SELECT 1 FROM accounts LIMIT 1) one`, nil, &n)
	return n > 0, err
}

// Principal builds the permission view of a person from their grants.
func (t *Tx) Principal(a Account, now int64) (authz.Principal, error) {
	p := authz.Principal{Kind: "account", Account: a.ID, Name: a.Name, Properties: a.Properties}
	if a.Status != "active" {
		return p, nil
	}
	gs, err := t.Grants(a.ID, now)
	for _, g := range gs {
		p.Grants = append(p.Grants, g.Gives())
	}
	return p, err
}
