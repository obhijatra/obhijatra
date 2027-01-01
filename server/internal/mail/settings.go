// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package mail sends the few messages of the server itself: links for a password, and word that a password
// was changed. Everything works without it. docs/decisions/0020-e-mail.md says why it is as it is.
package mail

import (
	"context"
	"errors"
	"net/mail"
	"net/netip"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// How the way to the mail server is encrypted.
const (
	TLS      = "tls"      // from the first byte, mostly on port 465
	StartTLS = "starttls" // after a few words, mostly on port 587
	Plain    = "none"     // only to a program on this computer
)

// Settings name the mail server through which this server sends. They are kept apart from site.Settings,
// which every page gets to see.
type Settings struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Encryption string `json:"encryption"`
	// User is empty for a mail server that asks for no name.
	User string `json:"user"`
	// From is the address that messages come from, and Name what stands beside it. Without one it is the name of
	// the organisation.
	From string `json:"from"`
	Name string `json:"name"`
	// Secret is the password, encrypted with the server's keys.
	Secret []byte `json:"secret,omitempty"`
}

// Set says whether there is a mail server at all.
func (s Settings) Set() bool { return s.Host != "" }

// Check reports the first thing wrong with the settings, as a field name and a reason.
func (s Settings) Check() (field, reason string) {
	switch {
	case !validHost(s.Host):
		return "host", "mail_host"
	case s.Port < 1 || s.Port > 65535:
		return "port", "range"
	case s.Encryption != TLS && s.Encryption != StartTLS && s.Encryption != Plain:
		return "encryption", "choice"
	case s.Encryption == Plain && !here(s.Host):
		return "encryption", "mail_encrypt"
	case s.Encryption == Plain && s.User != "":
		return "user", "mail_user_plain"
	case utf8.RuneCountInString(s.User) > 320:
		return "user", "length"
	case !validSender(s.From):
		return "from", "email_invalid"
	case utf8.RuneCountInString(s.Name) > 100:
		return "name", "length"
	}
	return "", ""
}

// here says whether host is this computer, written so that nobody else can answer under the name.
func here(host string) bool { return host == "127.0.0.1" || host == "::1" }

// validHost accepts a name or an IP address, and no scheme, path or port beside it.
func validHost(h string) bool {
	if a, err := netip.ParseAddr(h); err == nil {
		return a.Zone() == ""
	}
	if h == "" || len(h) > 253 {
		return false
	}
	for label := range strings.SplitSeq(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if c != '-' && c != '_' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
				return false
			}
		}
	}
	return true
}

func validSender(text string) bool {
	a, err := mail.ParseAddress(text)
	return err == nil && a.Address == text && len(text) <= 254 && strings.IndexFunc(text, unicode.IsSpace) < 0
}

const settingsKey = "site.mail"

// Saved reads the settings; they are empty when e-mail is not set up.
func Saved(t *store.Tx) (Settings, error) {
	var s Settings
	err := t.Setting(settingsKey, &s)
	return s, err
}

// secretAt is the place for which the password is encrypted. It names the host, so that whoever could change
// only the database cannot have the password sent to a computer of their own.
func secretAt(host string) string { return "settings|" + settingsKey + "|" + strings.ToLower(host) }

// ErrPassword means that the password has to be entered again. The one that is saved was for another mail
// server, and whoever may change the settings must not get to see it by naming a server of their own.
var ErrPassword = errors.New("mail_password_again")

// Save checks and keeps the settings n. An empty password keeps the one that is there. The audit log gets the names
// of the settings that differ, and none of their values.
func (s *Service) Save(ctx context.Context, who authz.Principal, n Settings, password, ip string) (Settings, error) {
	var err error
	n.Secret = nil
	if n.User != "" && password != "" {
		if n.Secret, err = s.Site.Keys.EncryptSecret(secretAt(n.Host), []byte(password)); err != nil {
			return n, err
		}
	}
	fresh := n.Secret
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		old, err := Saved(t)
		if err != nil {
			return err
		}
		n.Secret = fresh
		if n.User != "" && fresh == nil {
			if old.Secret == nil || !strings.EqualFold(old.Host, n.Host) {
				return ErrPassword
			}
			n.Secret = old.Secret
		}
		now := s.Site.Clock.Ms()
		if err := t.PutSetting(settingsKey, n, now); err != nil {
			return err
		}
		return audit.Append(t, now, who, audit.Event{Action: "site.mail", ObjectKind: "site", ObjectID: s.Site.ID, IP: ip,
			Details: map[string]any{"changed": changed(old, n)}})
	})
	return n, err
}

// changed names the settings that differ.
func changed(old, n Settings) []string {
	names := []string{}
	a, b := reflect.ValueOf(old), reflect.ValueOf(n)
	for i := range a.NumField() {
		if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
			name, _, _ := strings.Cut(a.Type().Field(i).Tag.Get("json"), ",")
			if name == "secret" {
				name = "password"
			}
			names = append(names, name)
		}
	}
	return names
}

// Remove switches e-mail off and forgets everything about the mail server, also the password.
func (s *Service) Remove(ctx context.Context, who authz.Principal, ip string) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		now := s.Site.Clock.Ms()
		if err := t.PutSetting(settingsKey, Settings{}, now); err != nil {
			return err
		}
		return audit.Append(t, now, who, audit.Event{Action: "site.mail_off", ObjectKind: "site", ObjectID: s.Site.ID, IP: ip})
	})
}
