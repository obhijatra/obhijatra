// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package hooks tells other programs what happens to records (contracts/webhooks-v1.md). Package data leaves the
// messages in the transaction in which something happens; this one looks after the webhooks and sends the messages.
package hooks

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Service looks after webhooks.
type Service struct {
	Site    *site.Site
	Records data.Service
	// Lookup finds the addresses of a computer by its name.
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)

	trust              *tls.Config // whom to believe who they are; nil is the usual
	patience, textWait time.Duration
	// cards returns the addresses of this computer, and authorities says whether it knows anybody who vouches for
	// the certificates of others.
	cards       func() ([]net.Addr, error)
	authorities func() bool
}

// New returns a service for a site.
func New(s *site.Site) *Service {
	return &Service{Site: s, Records: data.New(s), Lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}, patience: patience, textWait: textWait, cards: net.InterfaceAddrs, authorities: hasAuthorities}
}

// Refused says what is wrong with something that a person has typed.
type Refused struct{ Field, Why string }

func (r Refused) Error() string { return r.Field + ": " + r.Why }

var (
	// ErrTooMany means that the project has as many webhooks as it can have.
	ErrTooMany = errors.New("too_many_hooks")
	// ErrAnswers means that the webhook sends answers, and this person may not have them sent away.
	ErrAnswers = errors.New("hook_answers")
	// ErrNotFinished means that a message is still waiting, so there is no need to send it again.
	ErrNotFinished = errors.New("hook_message_waits")
)

// Max is how many webhooks a project can have. Each of them costs a little with every record.
const Max = 20

// How much of the answers a webhook sends.
const (
	AnswersAll    = "all"
	AnswersChosen = "chosen"
	AnswersNone   = "none"
)

// Settings say what a webhook sends of a record.
type Settings struct {
	Answers string `json:"answers"`
	// Fields are the chosen questions, groups and repeats.
	Fields []string `json:"fields"`
}

// ReadSettings returns the settings of a webhook.
func ReadSettings(h store.Hook) (Settings, error) {
	var s Settings
	err := json.Unmarshal(h.Settings, &s)
	return s, err
}

// Header is sent along with each message, for example a password that the other program asks for.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

const (
	headersMax     = 5
	headerNameMax  = 100
	headerValueMax = 2000
)

// Draft is what somebody wants a webhook to be.
type Draft struct {
	Name string
	URL  string
	// Form is empty for all forms of the project.
	Form   string
	Events []string
	Settings
	Headers []HeaderDraft
}

// HeaderDraft is a header. Without a value it keeps the one that it has: nobody is shown a value, so the page
// cannot send it back.
type HeaderDraft struct {
	Name  string
	Value *string
}

// check puts a draft in order, and says what is wrong with it.
func (d *Draft) check() (*url.URL, error) {
	d.Name = strings.Join(strings.Fields(d.Name), " ")
	if d.Name == "" || utf8.RuneCountInString(d.Name) > 120 {
		return nil, Refused{"name", "name_invalid"}
	}
	d.Events = slices.Compact(slices.Sorted(slices.Values(d.Events)))
	if len(d.Events) == 0 {
		return nil, Refused{"events", "required"}
	}
	if slices.ContainsFunc(d.Events, func(e string) bool { return !slices.Contains(data.HookKinds, e) }) {
		return nil, Refused{"events", "choice"}
	}
	switch {
	case !slices.Contains([]string{AnswersAll, AnswersChosen, AnswersNone}, d.Answers):
		return nil, Refused{"answers", "choice"}
	case d.Answers != AnswersChosen:
		d.Fields = []string{}
	case d.Form == "":
		return nil, Refused{"answers", "hook_one_form"}
	case len(d.Fields) == 0:
		return nil, Refused{"fields", "required"}
	}
	if len(d.Headers) > headersMax {
		return nil, Refused{"headers", "too_many"}
	}
	seen := map[string]bool{}
	for _, h := range d.Headers {
		low := strings.ToLower(h.Name)
		if !goodHeaderName(low) || seen[low] {
			return nil, Refused{"headers", "hook_header"}
		}
		if seen[low] = true; h.Value != nil && !goodHeaderValue(*h.Value) {
			return nil, Refused{"headers", "hook_header_value"}
		}
	}
	return readAddress(d.URL)
}

// ownHeaders are those that say how the message is carried, or who sent it. The server writes them itself; with
// some of them, the other side could be made to see two messages in one.
var ownHeaders = []string{"host", "connection", "keep-alive", "te", "trailer", "upgrade", "expect", "user-agent", "accept-encoding", "forwarded", "via"}

func goodHeaderName(low string) bool {
	if low == "" || len(low) > headerNameMax || slices.Contains(ownHeaders, low) {
		return false
	}
	for _, p := range []string{"content-", "transfer-", "proxy-", "webhook-", "x-forwarded-"} {
		if strings.HasPrefix(low, p) {
			return false
		}
	}
	return !strings.ContainsFunc(low, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r))
	})
}

func goodHeaderValue(v string) bool {
	return v != "" && len(v) <= headerValueMax && v == strings.TrimSpace(v) && !strings.ContainsFunc(v, func(r rune) bool { return r < ' ' || r > '~' })
}

// Make adds a webhook and returns its secret, which nobody can see again.
func (s *Service) Make(ctx context.Context, may authz.Scope, d Draft, ip string) (store.Hook, string, error) {
	u, err := d.check()
	if err == nil {
		err = s.mayGoTo(ctx, u)
	}
	if err != nil {
		return store.Hook{}, "", err
	}
	key, err := newSecret()
	if err != nil {
		return store.Hook{}, "", err
	}
	now := s.Site.Clock.Ms()
	h := store.Hook{ID: id.New(), Project: may.Project(), Status: store.HookActive, CreatedAt: now, CreatedBy: may.Who().Account}
	if h.Secrets, err = s.lock(h.ID, "secrets", []secret{key}); err != nil {
		return store.Hook{}, "", err
	}
	err = s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if may.Cap() != authz.HooksManage {
			return authz.ErrDenied
		}
		if all, err := t.Hooks(h.Project); err != nil || len(all) >= Max {
			if err == nil {
				err = ErrTooMany
			}
			return err
		}
		if err := s.take(t, may, &h, d, u, now); err != nil {
			return err
		}
		if err := t.CreateHook(h); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.made", said(d, u), ip)
	})
	return h, key.text(), err
}

// take puts what a draft says into a webhook.
func (s *Service) take(t *store.Tx, may authz.Scope, h *store.Hook, d Draft, u *url.URL, now int64) error {
	if d.Answers != AnswersNone && !MaySendAnswers(may.Who(), h.Project) {
		return Refused{"answers", "hook_answers"}
	}
	if d.Form != "" {
		f, err := t.Form(d.Form)
		if errors.Is(err, store.ErrNotFound) || err == nil && f.Project != h.Project {
			return Refused{"form", "choice"}
		}
		if err != nil {
			return err
		}
	}
	if d.Answers == AnswersChosen {
		sh, err := s.Records.Shape(t, d.Form)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(d.Fields, func(p string) bool { _, ok := sh.Field(p); return !ok }) {
			return Refused{"fields", "unknown_field"}
		}
	}
	headers, err := s.headers(*h, d, u)
	if err != nil {
		return err
	}
	if h.Headers, err = s.lock(h.ID, "headers", headers); err != nil {
		return err
	}
	h.Name, h.URL, h.Form, h.Events, h.UpdatedAt = d.Name, u.String(), d.Form, d.Events, now
	h.Settings = json.RawMessage(store.JSON(d.Settings))
	return nil
}

// headers joins the headers of a draft with the values that the webhook has. To another address they do not go
// unless somebody types them again: otherwise whoever may change the address could find out what they are.
func (s *Service) headers(was store.Hook, d Draft, to *url.URL) ([]Header, error) {
	var had []Header
	if was.URL == to.String() {
		if err := s.unlock(was.ID, "headers", was.Headers, &had); err != nil {
			return nil, err
		}
	}
	out := []Header{}
	for _, h := range d.Headers {
		if h.Value != nil {
			out = append(out, Header{h.Name, *h.Value})
			continue
		}
		i := slices.IndexFunc(had, func(o Header) bool { return strings.EqualFold(o.Name, h.Name) })
		if i < 0 {
			return nil, Refused{"headers", "hook_header_again"}
		}
		out = append(out, Header{h.Name, had[i].Value})
	}
	return out, nil
}

// MaySendAnswers reports whether somebody may make a webhook that sends answers away. That is the same as an
// export of all records that goes on for ever, so it takes the rights for one.
func MaySendAnswers(who authz.Principal, project string) bool {
	for _, c := range []authz.Cap{authz.SubmissionRead, authz.SubmissionExport} {
		may, err := authz.Decide(who, c, project)
		if err != nil || !store.ScopeRows(may).All() {
			return false
		}
	}
	return true
}

// maySend makes sure that nobody has answers sent away who may not see them all, also by a webhook that somebody
// else has made. Everybody who looks after webhooks may stop one.
func maySend(may authz.Scope, h store.Hook) error {
	set, err := ReadSettings(h)
	if err == nil && set.Answers != AnswersNone && !MaySendAnswers(may.Who(), h.Project) {
		err = ErrAnswers
	}
	return err
}

// said is what the audit log keeps of a webhook. The path of an address can hold a password of the other program.
func said(d Draft, u *url.URL) map[string]any {
	return map[string]any{"name": d.Name, "host": u.Host, "events": d.Events, "answers": d.Answers, "fields": len(d.Fields), "headers": len(d.Headers)}
}

// Change saves a webhook as a whole.
func (s *Service) Change(ctx context.Context, may authz.Scope, hook string, d Draft, ip string) error {
	u, err := d.check()
	if err == nil {
		err = s.mayGoTo(ctx, u)
	}
	if err != nil {
		return err
	}
	return s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, now int64) error {
		was := h.URL
		if err := s.take(t, may, &h, d, u, now); err != nil {
			return err
		}
		if err := t.UpdateHook(h); err != nil {
			return err
		}
		if h.URL != was {
			// The new one is not to blame for what the old one did.
			h.Failures, h.RestUntil, h.Refused = 0, 0, 0
			if err := t.SetHookState(h); err != nil {
				return err
			}
		}
		// What was refused before may arrive now, and nobody wants to wait a day to see that.
		if err := t.WakeHookMessages(h.ID, now); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.updated", said(d, u), ip)
	})
}

// edit runs fn on a webhook of the project that may is about, and lets the sender look again.
func (s *Service) edit(ctx context.Context, may authz.Scope, hook string, fn func(t *store.Tx, h store.Hook, now int64) error) error {
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		h, err := Get(t, may, hook)
		if err != nil {
			return err
		}
		t.After(func(context.Context) { s.Site.WakeHooks() })
		return fn(t, h, s.Site.Clock.Ms())
	})
}

// Get returns a webhook of the project that may is about.
func Get(t *store.Tx, may authz.Scope, hook string) (store.Hook, error) {
	if may.Cap() != authz.HooksManage {
		return store.Hook{}, authz.ErrDenied
	}
	h, err := t.Hook(hook)
	if err == nil && h.Project != may.Project() {
		err = store.ErrNotFound
	}
	return h, err
}

func (s *Service) log(t *store.Tx, who authz.Principal, h store.Hook, action string, details map[string]any, ip string) error {
	if details == nil {
		details = map[string]any{"name": h.Name}
	}
	return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: action, ObjectKind: "hook", ObjectID: h.ID, Project: h.Project, Details: details, IP: ip})
}

// Pause keeps the messages of a webhook back until Resume.
func (s *Service) Pause(ctx context.Context, may authz.Scope, hook, ip string) error {
	return s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, _ int64) error {
		if h.Status != store.HookActive {
			return nil
		}
		h.Status = store.HookPaused
		if err := t.SetHookState(h); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.paused", nil, ip)
	})
}

// Resume lets a webhook go on, whoever has stopped it. Everything that waits is sent now.
func (s *Service) Resume(ctx context.Context, may authz.Scope, hook, ip string) error {
	return s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, now int64) error {
		if h.Status == store.HookActive {
			return nil
		}
		if err := maySend(may, h); err != nil {
			return err
		}
		details := map[string]any{"name": h.Name, "waiting": h.Waiting, "missed": h.Missed}
		h.Status, h.StoppedWhy, h.Failures, h.RestUntil, h.Refused, h.Missed = store.HookActive, "", 0, 0, 0, 0
		if err := errors.Join(t.SetHookState(h), t.WakeHookMessages(h.ID, now)); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.resumed", details, ip)
	})
}

// Delete removes a webhook with all its messages, also those that wait.
func (s *Service) Delete(ctx context.Context, may authz.Scope, hook, ip string) error {
	return s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, _ int64) error {
		if err := t.DeleteHook(h.ID); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.deleted", nil, ip)
	})
}

// secretsMost is how many secrets of a webhook can sign at once.
const secretsMost = 5

// NewSecret gives a webhook another secret. The one before signs beside it for a day, so that the other program
// can be told without missing anything. That holds for each: somebody who asks twice, because the first answer was
// lost, must not take away the one that the other program knows.
func (s *Service) NewSecret(ctx context.Context, may authz.Scope, hook, ip string) (string, error) {
	key, err := newSecret()
	if err != nil {
		return "", err
	}
	return key.text(), s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, now int64) error {
		// Whoever knows the secret can make up messages with answers, for a program that believes them.
		if err := maySend(may, h); err != nil {
			return err
		}
		var had []secret
		if err := s.unlock(h.ID, "secrets", h.Secrets, &had); err != nil {
			return err
		}
		keys := []secret{key}
		for _, k := range had {
			if k.Until == 0 {
				k.Until = now + secretKeeps.Milliseconds()
			}
			if k.Until > now && len(keys) < secretsMost {
				keys = append(keys, k)
			}
		}
		if h.Secrets, err = s.lock(h.ID, "secrets", keys); err != nil {
			return err
		}
		if err := t.UpdateHook(h); err != nil {
			return err
		}
		return s.log(t, may.Who(), h, "hook.secret", nil, ip)
	})
}

// Again sends a finished message once more, or with message "" all that have failed. It returns how many.
func (s *Service) Again(ctx context.Context, may authz.Scope, hook, message, ip string) (n int64, err error) {
	err = s.edit(ctx, may, hook, func(t *store.Tx, h store.Hook, now int64) error {
		if err := maySend(may, h); err != nil {
			return err
		}
		if message != "" {
			if m, err := t.HookMessage(h.ID, message); err != nil || m.Kind == KindTest {
				return errors.Join(err, store.ErrNotFound)
			} else if m.State == store.MessageWaiting {
				return ErrNotFinished
			}
		}
		if n, err = t.SendHookMessagesAgain(h.ID, message, now, max(data.MaxHookWaiting-h.Waiting, 0)); err != nil || n == 0 {
			return err
		}
		return s.log(t, may.Who(), h, "hook.again", map[string]any{"name": h.Name, "messages": n}, ip)
	})
	return n, err
}

// Hidden is what may be told of the encrypted parts of a webhook: what its headers are called, and until when a
// secret before the present one still counts, or 0.
func (s *Service) Hidden(h store.Hook) (headers []string, old int64, err error) {
	var had []Header
	var keys []secret
	headers = []string{}
	err = errors.Join(s.unlock(h.ID, "headers", h.Headers, &had), s.unlock(h.ID, "secrets", h.Secrets, &keys))
	for _, x := range had {
		headers = append(headers, x.Name)
	}
	for _, k := range keys {
		if k.Until > s.Site.Clock.Ms() {
			old = max(old, k.Until)
		}
	}
	return headers, old, err
}

// keeps is how long finished messages are kept, and portion how many are forgotten in one transaction.
const (
	keeps   = 30 * 24 * time.Hour
	portion = 1000
)

// Clean forgets messages that were sent, or have failed, a month ago.
func (s *Service) Clean(ctx context.Context) (int, error) {
	all := 0
	for {
		var n int64
		err := s.Site.DB.Write(ctx, func(t *store.Tx) (err error) {
			n, err = t.CleanHookMessages(s.Site.Clock.Ms()-keeps.Milliseconds(), portion)
			return err
		})
		if all += int(n); err != nil || n < portion {
			return all, err
		}
	}
}

func newSecret() (secret, error) {
	k := secret{Key: make([]byte, 32)}
	_, err := rand.Read(k.Key)
	return k, err
}

func (s *Service) lock(hook, column string, v any) ([]byte, error) {
	return s.Site.Keys.EncryptSecret("hooks|"+column+"|"+hook, []byte(store.JSON(v)))
}

func (s *Service) unlock(hook, column string, sealed []byte, v any) error {
	b, err := s.Site.Keys.DecryptSecret("hooks|"+column+"|"+hook, sealed)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
