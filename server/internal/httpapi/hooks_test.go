// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/hooks"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func hookAt(h store.Hook) string { return "/api/v1/hooks/" + h.ID }

// addHook adds a webhook that reaches nobody: messages must not go to this computer.
func (w *world) addHook(project string) store.Hook {
	w.t.Helper()
	may, err := authz.Decide(authz.System, authz.HooksManage, project)
	if err != nil {
		w.t.Fatal(err)
	}
	d := hooks.Draft{Name: "Office", URL: "https://8.8.8.8/in", Events: data.HookKinds, Settings: hooks.Settings{Answers: hooks.AnswersAll}}
	h, _, err := w.api.Hooks.Make(context.Background(), may, d, "")
	if err != nil {
		w.t.Fatal(err)
	}
	h.URL = "https://127.0.0.1/in"
	w.tx(func(t *store.Tx) error { return t.UpdateHook(h) })
	return h
}

func (w *world) addHookMessage(h store.Hook, state, answer string) string {
	w.t.Helper()
	m := store.HookMessage{ID: id.New(), Hook: h.ID, Kind: data.HookReceived, Submission: id.New(), State: state, Attempts: 1, Status: 400, Answer: answer, CreatedAt: 1}
	if state != store.MessageWaiting {
		m.FinishedAt = w.clk.Now().UnixMilli()
	}
	w.tx(func(t *store.Tx) error { return t.AddHookMessage(m) })
	return m.ID
}

// From the page where somebody makes a webhook to the program that hears of a record.
func TestAWebhookFromStartToEnd(t *testing.T) {
	eachRecords(t, func(w *records) {
		type message struct{ password, signature, body string }
		got := make(chan message, 10)
		other := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			got <- message{r.Header.Get("X-Password"), r.Header.Get("Webhook-Signature"), string(b)}
			_, _ = io.WriteString(rw, "thank you")
		}))
		t := w.t
		t.Cleanup(other.Close)
		mina := w.as("Mina Roy", "project-manager", w.project)
		all := "/api/v1/projects/" + w.project + "/hooks"
		password := "open sesame"
		in := HookNew{Name: "Office", URL: other.URL + "/in", Events: []string{data.HookReceived, data.HookReviewed}, Answers: "all", Headers: []HookHeader{{"X-Password", &password}}}
		mina.fails("POST", all, in, "url:hook_inside")
		testkit.Settings(t, w.s, func(n *site.Settings) { n.Outside.HookHosts = []string{"127.0.0.1"} })
		var made HookMade
		mina.ok("POST", all, in, &made)
		if h := made.Hook; !strings.HasPrefix(made.Secret, "whsec_") || h.Project != w.project || h.URL != in.URL || h.Status != "active" || !slices.Equal(h.Headers, []string{"X-Password"}) || h.Answers != "all" {
			t.Errorf("%+v", h)
		}

		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); w.api.Hooks.Run(ctx) }()
		t.Cleanup(func() { stop(); <-done })
		one := w.send(w.karim, "new", `{"name":"Shirin"}`)
		select {
		case m := <-got:
			if m.password != password || !strings.HasPrefix(m.signature, "v1,") || !strings.Contains(m.body, `"Shirin"`) || !strings.Contains(m.body, one) {
				t.Errorf("%+v", m)
			}
		case <-time.After(testkit.Allowed(20 * time.Second)):
			t.Fatal("no message came")
		}

		var page HookMessages
		for end := time.Now().Add(testkit.Allowed(10 * time.Second)); ; time.Sleep(5 * time.Millisecond) {
			mina.ok("GET", hookAt(store.Hook{ID: made.Hook.ID})+"/messages?state=done", nil, &page)
			if len(page.Messages) > 0 || time.Now().After(end) {
				break
			}
		}
		if len(page.Messages) != 1 || page.More {
			t.Fatalf("%+v", page)
		}
		if m := page.Messages[0]; m.Record != one || m.Form != w.form.ID || m.Kind != data.HookReceived || m.Status != 200 || m.Answer != "thank you" || m.Attempts != 1 || m.Next != 0 || m.Rev != 1 {
			t.Errorf("%+v", m)
		}
		var test HookMessage
		mina.ok("POST", hookAt(store.Hook{ID: made.Hook.ID})+"/test", nil, &test)
		if m := <-got; test.Kind != "test" || test.State != "done" || test.Record != "" || !strings.Contains(m.body, `"type":"test"`) {
			t.Errorf("%+v %+v", test, m)
		}
	})
}

func TestLookingAfterWebhooks(t *testing.T) {
	eachRecords(t, func(w *records) {
		t := w.t
		mina := w.as("Mina Roy", "project-manager", w.project)
		all := "/api/v1/projects/" + w.project + "/hooks"
		h := w.addHook(w.project)
		at := hookAt(h)
		var list HooksOut
		mina.ok("GET", all, nil, &list)
		if len(list.Hooks) != 1 || list.Hooks[0].ID != h.ID || list.Most != hooks.Max || !list.MayAnswers || list.Hooks[0].Headers == nil || list.Hooks[0].Fields == nil {
			t.Errorf("%+v", list)
		}

		// Two people with the same page open.
		open := list.Hooks[0]
		in := HookIn{HookNew{Name: "Ministry", URL: "https://8.8.8.8/other", Form: w.form.ID, Events: []string{data.HookDeleted}, Answers: "chosen", Fields: []string{"visit/age"}}, open.Revision}
		var now HookOut
		mina.ok("PUT", at, in, &now)
		if now.Name != "Ministry" || now.Form != w.form.ID || !slices.Equal(now.Fields, in.Fields) || !slices.Equal(now.Events, in.Events) || now.Revision == open.Revision {
			t.Errorf("%+v", now)
		}
		in.Name = "Another"
		mina.fails("PUT", at, in, "changed_meanwhile")

		// How it goes does not get in the way of somebody who is changing it.
		mina.ok("POST", at+"/pause", nil, &now)
		if now.Status != "paused" {
			t.Errorf("%+v", now)
		}
		var secret HookSecret
		mina.ok("POST", at+"/secret", nil, &secret)
		in.Revision = now.Revision
		mina.ok("PUT", at, in, &now)
		if now.Status != "paused" || now.OldSecretUntil != w.clk.Now().Add(24*time.Hour).UnixMilli() || !strings.HasPrefix(secret.Secret, "whsec_") {
			t.Errorf("%+v", now)
		}
		mina.ok("POST", at+"/resume", nil, &now)
		if now.Status != "active" {
			t.Errorf("%+v", now)
		}
		mina.ok("DELETE", at, nil, nil)
		mina.fails("GET", at, nil, "not_found")
		mina.ok("GET", all, nil, &list)
		if len(list.Hooks) != 0 {
			t.Errorf("%+v", list)
		}
		owner := w.as("Asha Sen", authz.RoleOwner, "")
		for _, action := range []string{"hook.made", "hook.updated", "hook.paused", "hook.secret", "hook.resumed", "hook.deleted"} {
			if e := owner.logged(action); e.Project != w.project || e.ObjectID != h.ID || strings.Contains(string(e.Details), "/other") {
				t.Errorf("%s: %+v", action, e)
			}
		}

		for range hooks.Max {
			w.addHook(w.project)
		}
		mina.fails("POST", all, HookNew{Name: "X", URL: "https://8.8.8.8", Events: data.HookKinds, Answers: "none"}, "too_many_hooks")
	})
}

func TestTheMessagesOfAWebhook(t *testing.T) {
	eachRecords(t, func(w *records) {
		t := w.t
		mina := w.as("Mina Roy", "project-manager", w.project)
		h := w.addHook(w.project)
		at := hookAt(h) + "/messages"
		var ids []string
		for i := range hookMessagesPage + 3 {
			ids = append(ids, w.addHookMessage(h, store.MessageFailed, fmt.Sprint("no ", i)))
		}
		waits := w.addHookMessage(h, store.MessageWaiting, "")
		var page, next HookMessages
		mina.ok("GET", at, nil, &page)
		if len(page.Messages) != hookMessagesPage || !page.More || page.Messages[0].ID != waits {
			t.Fatalf("%d messages, more %v", len(page.Messages), page.More)
		}
		mina.ok("GET", at+"?before="+page.Messages[hookMessagesPage-1].ID, nil, &next)
		if len(next.Messages) != 4 || next.More || next.Messages[3].ID != ids[0] || next.Messages[3].Answer != "no 0" {
			t.Errorf("%+v", next)
		}
		mina.ok("GET", at+"?state=waiting", nil, &page)
		if len(page.Messages) != 1 || page.Messages[0].ID != waits {
			t.Errorf("%+v", page)
		}
		mina.ok("GET", at+"?state=done", nil, &page)
		if len(page.Messages) != 0 || page.Messages == nil {
			t.Errorf("%+v", page)
		}
		mina.fails("GET", at+"?state=lost", nil, "state:choice")
		mina.fails("GET", at+"?before=x", nil, "before:cursor_invalid")

		var n HookAgain
		mina.fails("POST", at+"/"+waits+"/again", nil, "hook_message_waits")
		mina.fails("POST", at+"/"+id.New()+"/again", nil, "not_found")
		other := w.addHook(w.project)
		mina.fails("POST", hookAt(other)+"/messages/"+ids[0]+"/again", nil, "not_found")
		mina.ok("POST", at+"/"+ids[0]+"/again", nil, &n)
		if n.Messages != 1 {
			t.Errorf("%d are sent again", n.Messages)
		}
		mina.ok("POST", at+"/again", nil, &n)
		if n.Messages != int64(len(ids)-1) {
			t.Errorf("%d are sent again", n.Messages)
		}

		// Nobody can use this server to knock at another one all day.
		for range 5 {
			var m HookMessage
			mina.ok("POST", hookAt(other)+"/test", nil, &m)
			if m.State != "failed" || m.Problem != "hook_inside" {
				t.Errorf("%+v", m)
			}
		}
		mina.fails("POST", hookAt(other)+"/test", nil, "too_fast")
	})
}

// Who may look after webhooks but not read and export all records neither sends answers away nor finds them in what
// another program said.
func TestWebhooksWithoutTheRightToAnswers(t *testing.T) {
	eachRecords(t, func(w *records) {
		t := w.t
		tuli := w.limited("Tuli Sen", "project-manager")
		all := "/api/v1/projects/" + w.project + "/hooks"
		h := w.addHook(w.project)
		w.addHookMessage(h, store.MessageFailed, "You said: Rina, 41")
		w.addHookMessage(h, store.MessageFailed, "")
		var list HooksOut
		tuli.ok("GET", all, nil, &list)
		if list.MayAnswers {
			t.Error("may send answers")
		}
		in := HookNew{Name: "Mine", URL: "https://8.8.8.8", Events: data.HookKinds, Answers: "all"}
		tuli.fails("POST", all, in, "answers:hook_answers")
		in.Form, in.Answers, in.Fields = w.form.ID, "chosen", []string{"name"}
		tuli.fails("POST", all, in, "answers:hook_answers")
		in.Answers = "none"
		tuli.ok("POST", all, in, nil)

		var page HookMessages
		tuli.ok("GET", hookAt(h)+"/messages", nil, &page)
		if m := page.Messages; m[1].Answer != "" || !m[1].Hidden || m[0].Hidden {
			t.Errorf("%+v", m)
		}
		if status, body := tuli.do("GET", hookAt(h)+"/messages", nil); status != 200 || strings.Contains(string(body), "Rina") {
			t.Errorf("%d %s", status, body)
		}
		w.as("Mina Roy", "project-manager", w.project).ok("GET", hookAt(h)+"/messages", nil, &page)
		if m := page.Messages; m[1].Answer != "You said: Rina, 41" || m[1].Hidden {
			t.Errorf("%+v", m)
		}
		// An analyst reads and exports everything, and still has nothing to do with webhooks.
		w.as("Asha Sen", "analyst", w.project).fails("GET", all, nil, "not_allowed")
	})
}
