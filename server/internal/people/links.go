// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/recent"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Three kinds of links let somebody choose a password: "invite" for the first one, "reset" from somebody who manages
// people, and "forgot" after the page for a forgotten password.

// Anybody can say that a password is forgotten, also a stranger who knows the address. So a link made for that
// lives as long as it takes until the next one can be asked for: when no more are made, the newest one that has
// arrived still works, and nobody can keep a person from a new password by asking in their name.
const (
	forgotLife = time.Hour
	forgotMost = 3
	// forgotLost is how long one counts whose message never went. It fills no mailbox, but each costs the mail
	// server and the audit log something, and a stranger can go on asking for as long as the mail server says no.
	forgotLost = 5 * time.Minute
)

// forgots holds when the last links of a person were made, the oldest first. A key is a keyed hash of their ID.
var forgots = recent.New[[forgotMost]int64](20_000)

// mayForget counts one more link for an account, or reports false when there were enough within the hour.
func mayForget(key string, now int64) (ok bool) {
	forgots.Change(key, func(at *[forgotMost]int64) {
		// The clock may have been set back.
		if ok = at[0] == 0 || now-at[0] >= forgotLife.Milliseconds() || now < at[0]; ok {
			copy(at[:], at[1:])
			at[forgotMost-1] = now
		}
	})
	return ok
}

// neverWent lets the link of an account that was counted at this time count for a short while only.
func neverWent(key string, at int64) {
	forgots.Change(key, func(all *[forgotMost]int64) {
		if i := slices.Index(all[:], at); i >= 0 {
			all[i] = max(1, at-(forgotLife-forgotLost).Milliseconds())
			slices.Sort(all[:])
		}
	})
}

// ForgottenLink is a link that somebody has asked for on the page for a forgotten password, on its way to them.
type ForgottenLink struct {
	To    store.Account
	Token string
	at    int64
}

// Forgotten makes a link for the person with this address, who has said, or somebody in their place, that they do not
// know their password any more. It returns nil if no message is to be sent: nobody has the address, the account is
// switched off, or there were three messages within an hour. The same goes for somebody who never had a password or
// whose password an administrator has ended: whether they may come in is for others to decide.
//
// Whoever asked must learn nothing of this, also not from how long it takes. Links that somebody who manages
// people has made go on working, or a stranger could end them. Earlier ones of this kind work until ForgottenSent: if
// the new message never goes, the person still has the one that came before.
func (s Service) Forgotten(ctx context.Context, email string, from Origin) (*ForgottenLink, error) {
	var a store.Account
	waits := func(t *store.Tx) (bool, error) {
		found, err := t.AccountByEmail(email)
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		a = found
		return err == nil && a.Status == "active" && a.PasswordHash != "", err
	}
	known := false
	err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		known, err = waits(t)
		return err
	})
	now := s.Site.Clock.Ms()
	if err != nil || !known || !mayForget(s.hash("forgot", a.ID), now) {
		return nil, err
	}
	token := id.Token(24)
	err = s.Site.DB.Write(ctx, func(t *store.Tx) (err error) {
		if known, err = waits(t); err != nil || !known {
			return err
		}
		if err := t.AddCode(store.Code{Hash: s.hash("password", token), Kind: "forgot", Account: a.ID, CreatedBy: a.ID, CreatedAt: now, ExpiresAt: now + forgotLife.Milliseconds()}); err != nil {
			return err
		}
		// Nobody knows yet who it was.
		return audit.Append(t, now, authz.System, audit.Event{Action: "account.forgot_link", ObjectKind: "account", ObjectID: a.ID, IP: from.IP})
	})
	if err != nil || !known {
		return nil, err
	}
	return &ForgottenLink{a, token, now}, nil
}

// ForgottenSent says how the message with the link ended. Once the mail server has it, the links in earlier messages
// stop working. If it never went, it hardly counts among the three in an hour.
func (s Service) ForgottenSent(ctx context.Context, l *ForgottenLink, sent bool) error {
	if !sent {
		neverWent(s.hash("forgot", l.To.ID), l.at)
		return nil
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error { return t.DeleteOlderCodes(s.hash("password", l.Token)) })
}

// Works says whether somebody can still choose a password with this link.
func (s Service) Works(ctx context.Context, token string) (bool, error) {
	_, err := s.Invitation(ctx, token)
	if errors.Is(err, ErrCodeInvalid) {
		return false, nil
	}
	return err == nil, err
}

// links are the kinds of links with which somebody chooses a password.
var links = []string{"invite", "reset", "forgot"}

// peek finds the unused link with this token, if it is of one of these kinds, and whose it is.
func (s Service) peek(t *store.Tx, token string, kinds ...string) (store.Code, store.Account, error) {
	for _, kind := range kinds {
		c, err := t.PeekCode(s.hash("password", token), kind, s.Site.Clock.Ms())
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return c, store.Account{}, err
		}
		a, err := s.holder(t, c)
		return c, a, err
	}
	return store.Code{}, store.Account{}, ErrCodeInvalid
}

// SendLink notes that who sends the person a link by e-mail that who has in front of them, and returns to whom and of which
// kind it is. It must be one that can still be used, for this person, and who somebody who may make one.
func (s Service) SendLink(t *store.Tx, who authz.Principal, account, project, token string, from Origin) (a store.Account, kind string, err error) {
	c, a, err := s.peek(t, token, "invite", "reset")
	if err != nil {
		return a, "", err
	}
	if a.ID != account {
		return a, "", ErrCodeInvalid
	}
	if err := s.mayMake(t, who, c.Kind, account); err != nil {
		return a, "", err
	}
	return a, c.Kind, audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: "account.link_mailed", ObjectKind: "account", ObjectID: account, Project: project, IP: from.IP, Details: map[string]any{"kind": c.Kind}})
}

// LinkNotSent notes that the message of SendLink did not go after all.
func (s Service) LinkNotSent(ctx context.Context, account, project, why string) error {
	// Unchecked, and also when the page was closed: otherwise the log would go on saying that it went.
	ctx = store.Unchecked(context.WithoutCancel(ctx))
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		return audit.Append(t, s.Site.Clock.Ms(), authz.System, audit.Event{Action: "account.link_not_mailed", ObjectKind: "account", ObjectID: account, Project: project, Details: map[string]any{"why": why}})
	})
}

// tell lets Changed hear of a once t is saved.
func (s Service) tell(t *store.Tx, a store.Account) {
	if s.Changed != nil {
		t.After(func(context.Context) { s.Changed(a) })
	}
}
