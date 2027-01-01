// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestNamesAndValuesOfHeaders(t *testing.T) {
	for _, good := range []string{"X-Password", "authorization", "x-api-key", "Cookie", "a", "x_1.y~z"} {
		if !goodHeaderName(strings.ToLower(good)) {
			t.Errorf("%s is refused", good)
		}
	}
	for _, bad := range []string{"", "host", "Connection", "Keep-Alive", "TE", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length", "Content-Type", "User-Agent", "Expect", "Accept-Encoding",
		"Proxy-Authorization", "webhook-id", "Webhook-Signature", "webhook-anything", "X-Forwarded-For", "Forwarded", "Via", "a b", "a:", "a\r\nb", "é", "নাম", "a\x00", strings.Repeat("a", 101)} {
		if goodHeaderName(strings.ToLower(bad)) {
			t.Errorf("%q is allowed", bad)
		}
	}
	for _, good := range []string{"x", "Bearer abc def", "!~", strings.Repeat("a", 2000)} {
		if !goodHeaderValue(good) {
			t.Errorf("%.20q is refused", good)
		}
	}
	for _, bad := range []string{"", " ", " a", "a ", "a\r\nHost: b", "a\nb", "a\tb", "a\x00", "é", "পাসওয়ার্ড", strings.Repeat("a", 2001)} {
		if goodHeaderValue(bad) {
			t.Errorf("%.20q is allowed", bad)
		}
	}
}

func text(s string) *string { return &s }

func TestWhatAWebhookCanBe(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		elsewhere := datatest.Form(w.t, w.s, testkit.Project(w.t, w.s, "Neighbour"), "other", "")
		for name, x := range map[string]struct {
			change func(*Draft)
			want   string
		}{
			"as it is":              {func(*Draft) {}, "<nil>"},
			"no name":               {func(d *Draft) { d.Name = "  " }, "name: name_invalid"},
			"a long name":           {func(d *Draft) { d.Name = strings.Repeat("ক", 121) }, "name: name_invalid"},
			"nothing to tell":       {func(d *Draft) { d.Events = nil }, "events: required"},
			"something else":        {func(d *Draft) { d.Events = []string{"record.received", "test"} }, "events: choice"},
			"no address":            {func(d *Draft) { d.URL = "" }, "url: hook_address"},
			"inside":                {func(d *Draft) { d.URL = "https://10.0.0.1" }, "url: hook_inside"},
			"some answers":          {func(d *Draft) { d.Answers = "some" }, "answers: choice"},
			"questions, all forms":  {func(d *Draft) { d.Settings = Settings{AnswersChosen, []string{"name"}} }, "answers: hook_one_form"},
			"no questions":          {func(d *Draft) { d.Form, d.Settings = w.form.ID, Settings{AnswersChosen, nil} }, "fields: required"},
			"no such question":      {func(d *Draft) { d.Form, d.Settings = w.form.ID, Settings{AnswersChosen, []string{"name", "nothing"}} }, "fields: unknown_field"},
			"no such form":          {func(d *Draft) { d.Form = "nothing" }, "form: choice"},
			"a form of a neighbour": {func(d *Draft) { d.Form = elsewhere.ID }, "form: choice"},
			"six headers": {func(d *Draft) {
				for i := range 6 {
					d.Headers = append(d.Headers, HeaderDraft{fmt.Sprint("x", i), text("v")})
				}
			}, "headers: too_many"},
			"a header twice":         {func(d *Draft) { d.Headers = []HeaderDraft{{"X-A", text("v")}, {"x-a", text("v")}} }, "headers: hook_header"},
			"a header of ours":       {func(d *Draft) { d.Headers = []HeaderDraft{{"Webhook-Id", text("v")}} }, "headers: hook_header"},
			"a bad value":            {func(d *Draft) { d.Headers = []HeaderDraft{{"X-A", text("a\r\nb: c")}} }, "headers: hook_header_value"},
			"a header without value": {func(d *Draft) { d.Headers = []HeaderDraft{{"X-A", nil}} }, "headers: hook_header_again"},
		} {
			d := draft(r)
			x.change(&d)
			h, secret, err := w.h.Make(ctx, w.may(authz.HooksManage), d, "")
			if got := fmt.Sprint(err); got != x.want {
				w.t.Errorf("%s: %s, want %s", name, got, x.want)
			}
			if err == nil && (!strings.HasPrefix(secret, "whsec_") || w.get(h.ID).Status != store.HookActive) {
				w.t.Errorf("%s: %+v", name, w.get(h.ID))
			}
		}
		for range Max - 1 {
			w.make(draft(r))
		}
		_, _, err := w.h.Make(ctx, w.may(authz.HooksManage), draft(r), "")
		want(w.t, "one too many", err, ErrTooMany)
	})
}

// A webhook that sends answers is an export without end, so it takes the rights for one. Looking after webhooks
// alone is not enough.
func TestWhoMaySendAnswers(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		_, some := datatest.Limited(w.t, w.s, "Rina Das", "project-manager", w.project, authz.Rows{Kind: "own"}, nil)
		if MaySendAnswers(some, w.project) || !MaySendAnswers(w.manager, w.project) || MaySendAnswers(w.collector, w.project) || MaySendAnswers(w.manager, "another") {
			w.t.Error("the rights are wrong")
		}
		may, err := authz.Decide(some, authz.HooksManage, w.project)
		w.ok(err)
		_, _, err = w.h.Make(ctx, may, draft(r), "")
		want(w.t, "all answers", err, Refused{"answers", "hook_answers"})
		d := draft(r)
		d.Answers = AnswersNone
		h, _, err := w.h.Make(ctx, may, d, "")
		w.ok(err)
		want(w.t, "more than they may", w.h.Change(ctx, may, h.ID, draft(r), ""), Refused{"answers", "hook_answers"})
		want(w.t, "what they may", w.h.Change(ctx, may, h.ID, d, ""), nil)
		w.ok(second(w.h.NewSecret(ctx, may, h.ID, "")))

		// One that somebody else has made, and that sends more than they may see: they can stop it and have a look,
		// but not set it going, have anything sent again, or learn what it signs with.
		full, _ := w.make(draft(r))
		w.record("uuid:1", `{}`)
		w.ok(w.h.Pause(ctx, may, full, ""))
		want(w.t, "set it going", w.h.Resume(ctx, may, full, ""), ErrAnswers)
		want(w.t, "a new secret", second(w.h.NewSecret(ctx, may, full, "")), ErrAnswers)
		want(w.t, "all again", second(w.h.Again(ctx, may, full, "", "")), ErrAnswers)
		want(w.t, "one again", second(w.h.Again(ctx, may, full, w.messages(full)[0].ID, "")), ErrAnswers)
		w.ok(second(w.h.Test(ctx, may, full, "")))
		want(w.t, "a test holds no answers", len(r.messages()), 1)
		w.ok(w.h.Delete(ctx, may, full, ""))

		// Another right, or another project, opens nothing.
		wrong := w.may(authz.SubmissionRead)
		_, _, err = w.h.Make(ctx, wrong, d, "")
		want(w.t, "with another right", err, authz.ErrDenied)
		want(w.t, "with another right", w.h.Delete(ctx, wrong, h.ID, ""), authz.ErrDenied)
		_, neighbour := testkit.Person(w.t, w.s, "Asha Sen", "project-manager", testkit.Project(w.t, w.s, "Neighbour"))
		theirs, err := authz.Decide(neighbour, authz.HooksManage, neighbour.Grants[0].Project)
		w.ok(err)
		for name, err := range map[string]error{
			"change": w.h.Change(ctx, theirs, h.ID, d, ""), "pause": w.h.Pause(ctx, theirs, h.ID, ""), "resume": w.h.Resume(ctx, theirs, h.ID, ""), "delete": w.h.Delete(ctx, theirs, h.ID, ""),
			"secret": second(w.h.NewSecret(ctx, theirs, h.ID, "")), "again": second(w.h.Again(ctx, theirs, h.ID, "", "")), "test": second(w.h.Test(ctx, theirs, h.ID, "")),
		} {
			if !errors.Is(err, store.ErrNotFound) {
				w.t.Errorf("%s by a neighbour: %v", name, err)
			}
		}
		if n := len(r.messages()); n != 1 {
			w.t.Errorf("%d messages were sent besides the test", n-1)
		}
	})
}

func second[T any](_ T, err error) error { return err }

// Nobody finds out what was typed into a header by giving the webhook another address.
func TestChangingAWebhook(t *testing.T) {
	each(t, func(w *world) {
		r, other := receive(w.t, nil), receive(w.t, nil)
		manage := w.may(authz.HooksManage)
		d := draft(r)
		d.Headers = []HeaderDraft{{"X-Password", text("open sesame")}, {"X-Team", text("water")}}
		hook, _ := w.make(d)
		sends := func() string {
			w.t.Helper()
			if _, err := w.h.Test(ctx, manage, hook, ""); err != nil {
				w.t.Fatal(err)
			}
			ms := r.messages()
			return say(ms[len(ms)-1].header.Values("X-Password"), ms[len(ms)-1].header.Values("X-Team"))
		}
		want(w.t, "at first", sends(), "[open sesame] [water]")
		d.Name, d.Headers = " New  name ", []HeaderDraft{{"x-password", nil}, {"X-Team", text("rice")}}
		w.ok(w.h.Change(ctx, manage, hook, d, ""))
		want(w.t, "one kept, one new", sends(), "[open sesame] [rice]")
		want(w.t, "the name", w.get(hook).Name, "New name")
		for _, address := range []string{other.at(inside, "/in"), r.at(inside, "/in?x"), r.at(inside, "/")} {
			d.URL = address
			want(w.t, address, w.h.Change(ctx, manage, hook, d, ""), Refused{"headers", "hook_header_again"})
		}
		d.URL = r.at(inside, "/in")
		d.Headers = nil
		w.ok(w.h.Change(ctx, manage, hook, d, ""))
		want(w.t, "none", sends(), "[] []")
		d.Headers = []HeaderDraft{{"X-Password", nil}}
		want(w.t, "one that was taken away", w.h.Change(ctx, manage, hook, d, ""), Refused{"headers", "hook_header_again"})

		// The failures of the old address do not count against the new one.
		r.answers(status(500, ""))
		w.record("uuid:1", `{}`)
		w.all()
		want(w.t, "it rests", say(w.get(hook).Failures, w.get(hook).RestUntil > 0), "1 true")
		d.Headers, d.Name = nil, "Third name"
		w.ok(w.h.Change(ctx, manage, hook, d, ""))
		want(w.t, "another name", w.get(hook).Failures, 1)
		want(w.t, "tried again at once", say(w.all(), w.get(hook).Failures, w.get(hook).RestUntil > 0), "1 2 true")
		d.URL = other.at(inside, "/in")
		w.ok(w.h.Change(ctx, manage, hook, d, ""))
		want(w.t, "another address", say(w.get(hook).Failures, w.get(hook).RestUntil), "0 0")
		want(w.t, "what waited goes there", say(w.all(), len(other.messages())), "1 1")

		// One that was refused goes at once as well, when somebody has put right what it is about.
		other.answers(status(403, "no password"))
		w.record("uuid:2", `{}`)
		want(w.t, "refused", say(w.all(), w.all(), w.get(hook).Refused), "1 0 1")
		other.answers(nil)
		d.Headers = []HeaderDraft{{"X-Password", text("open sesame")}}
		w.ok(w.h.Change(ctx, manage, hook, d, ""))
		want(w.t, "after the change", say(w.all(), w.states(hook), w.get(hook).Refused), "1 0 waiting 5 done 0 failed 0") // three of them are tests
	})
}

func TestANewSecret(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		manage := w.may(authz.HooksManage)
		hook, first := w.make(draft(r))
		was := w.get(hook).UpdatedAt
		renew := func() string {
			w.t.Helper()
			k, err := w.h.NewSecret(ctx, manage, hook, "")
			w.ok(err)
			return k
		}
		// signed says with which of these secrets a message is signed.
		signed := func(secrets ...string) string {
			w.t.Helper()
			if _, err := w.h.Test(ctx, manage, hook, ""); err != nil {
				w.t.Fatal(err)
			}
			ms := r.messages()
			m := ms[len(ms)-1]
			all := strings.Split(m.header.Get("Webhook-Signature"), " ")
			out := []any{len(all)}
			for _, k := range secrets {
				out = append(out, slices.Index(all, signature(w.t, k, m.header.Get("Webhook-Id"), m.header.Get("Webhook-Timestamp"), m.body)))
			}
			return say(out...)
		}
		old := func() int64 {
			w.t.Helper()
			_, until, err := w.h.Hidden(w.get(hook))
			w.ok(err)
			return until
		}
		want(w.t, "one secret", say(signed(first), old()), "1 0 0")
		w.clk.Add(time.Hour)
		next := renew()
		want(w.t, "both", signed(next, first), "2 0 1")
		want(w.t, "until", old(), w.clk.Now().Add(24*time.Hour).UnixMilli())
		w.clk.Add(24*time.Hour - time.Millisecond)
		want(w.t, "to the last moment", signed(next, first), "2 0 1")
		w.clk.Add(time.Millisecond)
		want(w.t, "only the new one", say(signed(next, first), old()), "1 0 -1 0")
		third := renew()
		fourth := renew()
		want(w.t, "two in a row", signed(fourth, third, next, first), "3 0 1 2 -1")
		for range secretsMost {
			renew()
		}
		want(w.t, "many in a row", signed(fourth), "5 -1")
		if first == next || third == fourth {
			w.t.Error("a secret was given twice")
		}
		want(w.t, "a page that is open stays right", w.get(hook).UpdatedAt, was)
		want(w.t, "the log", strings.ReplaceAll(w.log(), " tested", ""), "made"+strings.Repeat(" secret", 3+secretsMost))
	})
}

// Secrets, header values and the path of the address are in no table and no log in a form that can be read.
func TestWhatIsKeptSecret(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		manage := w.may(authz.HooksManage)
		d := draft(r)
		d.URL = r.at(inside, "/hidden-path?token=hidden-token")
		d.Headers = []HeaderDraft{{"X-Password", text("open-sesame")}}
		hook, first := w.make(d)
		next, err := w.h.NewSecret(ctx, manage, hook, "")
		w.ok(err)
		w.ok(w.h.Change(ctx, manage, hook, d, ""))
		w.record("uuid:1", `{"name":"Rina"}`)
		w.all()
		names, _, err := w.h.Hidden(w.get(hook))
		want(w.t, "the names of its headers", say(names, err), "[X-Password] <nil>")
		for table, rows := range testkit.Rows(w.t, w.s.DB) {
			all := strings.Join(rows, "\n")
			for _, hidden := range []string{"open-sesame", first, first[6:], next, next[6:]} {
				if strings.Contains(all, hidden) {
					w.t.Errorf("table %s has a secret", table)
				}
			}
			if table != "hooks" && (strings.Contains(all, "hidden-path") || strings.Contains(all, "hidden-token")) {
				w.t.Errorf("table %s has the whole address", table)
			}
			if table == "hook_messages" && strings.Contains(all, "Rina") {
				w.t.Error("a message keeps answers")
			}
		}
		want(w.t, "all kinds", len(data.HookKinds), 5)
	})
}
