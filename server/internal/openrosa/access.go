// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Path is what comes after the server's address for these apps.
const Path = "/openrosa"

// Problems a person can do something about. The text is a code; the website has the wording.
var (
	// ErrOff means that an administrator has not let other survey apps in.
	ErrOff = errors.New("survey_apps_off")
	// ErrPast means that the access would have ended before it began.
	ErrPast = errors.New("the end is not in the future")
)

// Access holds the rules about phones with other survey apps: who may connect one for whom, and until when.
type Access struct{ Site *site.Site }

// Phone is one to connect.
type Phone struct {
	// Account is the person in whose name it sends records.
	Account string
	// Name is what the office calls it.
	Name string
	// ExpiresAt is when its access ends by itself, 0 for never.
	ExpiresAt int64
}

const (
	passwordLetters = 24
	// letters leaves out those that look like others: i, l and 1, o and 0. All are small, because a phone's
	// keyboard has to be switched for capital letters.
	letters = "abcdefghjkmnpqrstuvwxyz23456789"
)

// Make gives a phone access to the project of the scope, and returns its password. The server keeps only what
// it needs to check that. The caller has asked for the maker's own password again.
func (a Access) Make(ctx context.Context, sc authz.Scope, p Phone, from people.Origin) (made store.SurveyApp, password string, err error) {
	if sc.Cap() != authz.DevicesManage || sc.Project() == "" {
		return made, "", authz.ErrDenied
	}
	if !a.Site.Settings().Outside.SurveyApps {
		return made, "", ErrOff
	}
	name, err := people.CleanName(p.Name)
	if err != nil {
		return made, "", err
	}
	now := a.Site.Clock.Ms()
	if p.ExpiresAt != 0 && p.ExpiresAt <= now {
		return made, "", ErrPast
	}
	password = random(passwordLetters)
	err = a.Site.DB.Write(ctx, func(t *store.Tx) error {
		person, err := t.Account(p.Account)
		if err != nil {
			return err
		}
		// Whoever looks after some people only could not see this phone again, nor end its access.
		if within, err := t.WithinLimit(sc, person.ID); err != nil {
			return err
		} else if !within {
			return authz.ErrDenied
		}
		if err := (people.Service{Site: a.Site}).MayConnectApp(t, sc.Who(), person.ID, sc.Project(), p.ExpiresAt); err != nil {
			return err
		}
		made = store.SurveyApp{ID: id.New(), Project: sc.Project(), Account: person.ID, AccountName: person.Name, Name: name,
			CreatedAt: now, CreatedBy: sc.Who().Account, ExpiresAt: p.ExpiresAt}
		if made.Username, err = freeUsername(t, person.Name); err != nil {
			return err
		}
		if made.Secret, err = a.Site.Keys.EncryptSecret(secretPlace(made.ID), []byte(secretOf(made.Username, password))); err != nil {
			return err
		}
		if err := t.CreateSurveyApp(made); err != nil {
			return err
		}
		return a.log(t, now, sc, "survey_app.made", made, from)
	})
	if err != nil {
		return store.SurveyApp{}, "", err
	}
	return made, password, nil
}

// End cuts a phone off at once and for good. One that has been cut off before stays so.
func (a Access) End(ctx context.Context, sc authz.Scope, app string, from people.Origin) error {
	if sc.Cap() != authz.DevicesManage || sc.Project() == "" {
		return authz.ErrDenied
	}
	return a.Site.DB.Write(ctx, func(t *store.Tx) error {
		s, err := t.SurveyApp(app)
		if err != nil {
			return err
		}
		within, err := t.WithinLimit(sc, s.Account)
		if err == nil && (!within || s.Project != sc.Project()) {
			err = store.ErrNotFound
		}
		if err != nil || s.RevokedAt != 0 {
			return err
		}
		now := a.Site.Clock.Ms()
		if err := t.EndSurveyApp(app, now); err != nil {
			return err
		}
		return a.log(t, now, sc, "survey_app.ended", s, from)
	})
}

func (a Access) log(t *store.Tx, now int64, sc authz.Scope, action string, s store.SurveyApp, from people.Origin) error {
	return audit.Append(t, now, sc.Who(), audit.Event{Action: action, ObjectKind: "survey_app", ObjectID: s.ID, Project: s.Project, IP: from.IP,
		Details: map[string]any{"person": s.Account}})
}

// secretPlace says where a secret belongs, so that it opens nowhere else.
func secretPlace(app string) string { return "survey_apps|secret|" + app }

// freeUsername makes a name that is easy to type and that nobody has.
func freeUsername(t *store.Tx, person string) (string, error) {
	for {
		name := usernameFor(person)
		_, err := t.SurveyAppByUser(name)
		if errors.Is(err, store.ErrNotFound) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// usernameFor begins with the person's first name, as far as every keyboard has its letters.
func usernameFor(person string) string {
	first, _, _ := strings.Cut(strings.ToLower(person), " ")
	first = strings.Map(func(r rune) rune {
		if r < 'a' || r > 'z' {
			return -1
		}
		return r
	}, first)
	if len(first) < 2 {
		first = "phone"
	}
	return first[:min(len(first), 12)] + "-" + random(4)
}

// maybeUsername reports whether the server could have made this name, so that nothing else is looked up.
func maybeUsername(s string) bool {
	return s != "" && len(s) <= 20 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

// random returns n letters, each as likely as any other.
func random(n int) string {
	const fair = 256 - 256%len(letters)
	out := make([]byte, 0, n)
	for b := make([]byte, 2*n); len(out) < n; {
		if _, err := rand.Read(b); err != nil {
			panic("no secure random source: " + err.Error())
		}
		for _, v := range b {
			if int(v) < fair && len(out) < n {
				out = append(out, letters[int(v)%len(letters)])
			}
		}
	}
	return string(out)
}

// Setup is the text of the QR code with which ODK Collect sets itself up: its own settings as JSON, packed
// with zlib and written as base64. It holds the password.
func Setup(address, username, password, project string) (string, error) {
	type general struct {
		Protocol   string `json:"protocol"`
		ServerURL  string `json:"server_url"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		UpdateMode string `json:"form_update_mode"`
		AutoSend   string `json:"autosend"`
	}
	said, err := json.Marshal(struct {
		General general  `json:"general"`
		Admin   struct{} `json:"admin"`
		Project struct {
			Name string `json:"name"`
		} `json:"project"`
	}{
		General: general{"odk_default", address, username, password, "match_exactly", "wifi_and_cellular"},
		Project: struct {
			Name string `json:"name"`
		}{project},
	})
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	if _, err := z.Write(said); err != nil {
		return "", err
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b.Bytes()), nil
}
