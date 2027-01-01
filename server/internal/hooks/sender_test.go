// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// world is a project with a form, somebody who sends records and somebody who looks after webhooks.
type world struct {
	t         *testing.T
	s         *site.Site
	clk       *testkit.Clock
	h         *Service
	project   string
	form      store.Form
	version   store.FormVersion
	schema    *xform.Schema
	collector authz.Principal
	manager   authz.Principal
}

func newWorld(t *testing.T, s *site.Site, c *testkit.Clock) *world {
	w := &world{t: t, s: s, clk: c, h: opened(t, s), schema: datatest.Household()}
	w.h.Records.Read = datatest.ReadJSON
	w.fill("পরিষ্কার পানি & more", "Karim Ali", "Mina Roy")
	return w
}

// fill makes the project with its people.
func (w *world) fill(project, collector, manager string) {
	w.project = testkit.Project(w.t, w.s, project)
	w.form = datatest.Form(w.t, w.s, w.project, "household", "")
	w.version = datatest.Version(w.t, w.s, w.form, w.schema)
	_, w.collector = testkit.Person(w.t, w.s, collector, "collector", w.project)
	_, w.manager = testkit.Person(w.t, w.s, manager, "project-manager", w.project)
}

func each(t *testing.T, fn func(*world)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(newWorld(t, s, c)) })
}

func (w *world) may(c authz.Cap) authz.Scope {
	w.t.Helper()
	sc, err := authz.Decide(w.manager, c, w.project)
	if err != nil {
		w.t.Fatal(err)
	}
	return sc
}

func (w *world) ok(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// draft is a webhook that tells a receiver everything.
func draft(r *receiver) Draft {
	return Draft{Name: "Office", URL: r.at(inside, "/in"), Events: data.HookKinds, Settings: Settings{Answers: AnswersAll}}
}

func (w *world) make(d Draft) (hook, secret string) {
	w.t.Helper()
	h, secret, err := w.h.Make(ctx, w.may(authz.HooksManage), d, "")
	w.ok(err)
	return h.ID, secret
}

func (w *world) record(instance, answers string) string {
	w.t.Helper()
	out := datatest.Receive(w.t, w.h.Records, w.collector, datatest.Incoming(w.collector, w.form, w.version, w.schema, datatest.Record(instance, "", answers)))
	if out.Status != "accepted" {
		w.t.Fatalf("%+v", out)
	}
	return out.Submission
}

func (w *world) get(hook string) (h store.Hook) {
	w.t.Helper()
	w.ok(w.s.DB.Read(ctx, func(t *store.Tx) (err error) { h, err = t.Hook(hook); return err }))
	return h
}

// messages lists what a webhook has to say or has said, the oldest first.
func (w *world) messages(hook string) (ms []store.HookMessage) {
	w.t.Helper()
	w.ok(w.s.DB.Read(ctx, func(t *store.Tx) (err error) { ms, err = t.HookMessages(hook, "", "", 1000); return err }))
	slices.Reverse(ms)
	return ms
}

// states counts them.
func (w *world) states(hook string) string {
	w.t.Helper()
	n := map[string]int{}
	for _, m := range w.messages(hook) {
		n[m.State]++
	}
	if h := w.get(hook); h.Waiting != int64(n[store.MessageWaiting]) {
		w.t.Errorf("%d wait, the webhook says %d", n[store.MessageWaiting], h.Waiting)
	}
	return fmt.Sprintf("%d waiting %d done %d failed", n[store.MessageWaiting], n[store.MessageDone], n[store.MessageFailed])
}

// once sends what is due now, one after the other, and returns how many that were.
func (w *world) once() int {
	w.t.Helper()
	ms, _, err := w.h.due(ctx, atOnce)
	w.ok(err)
	for _, m := range ms {
		w.h.try(ctx, m)
	}
	return len(ms)
}

// all sends until nothing is due.
func (w *world) all() (n int) {
	w.t.Helper()
	for {
		more := w.once()
		if n += more; more == 0 {
			return n
		}
	}
}

// run lets the sender work until the test ends, and returns how to end it sooner.
func (w *world) run(h *Service) (stop func()) {
	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Run(c)
	}()
	stop = func() {
		cancel()
		<-done
	}
	w.t.Cleanup(stop)
	return stop
}

// until waits for something that the sender does.
func (w *world) until(what string, fn func() bool) {
	w.t.Helper()
	for end := time.Now().Add(testkit.Allowed(20 * time.Second)); !fn(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			w.t.Fatal("waited in vain for: " + what)
		}
	}
}

// log lists the actions in the audit log that are about webhooks.
func (w *world) log() string {
	w.t.Helper()
	var out []string
	w.ok(w.s.DB.Read(ctx, func(t *store.Tx) error {
		return t.Rows(`SELECT action FROM audit_log WHERE action LIKE 'hook.%' ORDER BY seq`, nil, func(scan func(...any) error) error {
			var a string
			err := scan(&a)
			out = append(out, strings.TrimPrefix(a, "hook."))
			return err
		})
	}))
	return strings.Join(out, " ")
}

func want(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
		t.Errorf("%s:\n%s\nwant\n%s", what, g, w)
	}
}

// say puts values next to each other with a space between.
func say(values ...any) string { return strings.TrimSuffix(fmt.Sprintln(values...), "\n") }

// plain writes JSON with its keys in order and without spaces.
func plain(text string) string {
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return err.Error() + ": " + text
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// From a phone to another program, with the sender running.
func TestARecordArrives(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		hook, secret := w.make(draft(r))
		w.run(w.h)
		id := w.record("uuid:1", `{"name":"রিনা <দাস>","visit":{"age":41},"member":[{"name":"Ali"}]}`)
		w.until("the message", func() bool { return w.get(hook).Waiting == 0 })
		m := r.messages()[0]
		now := w.clk.Now().UnixMilli()
		want(w.t, "what came", plain(m.body), plain(fmt.Sprintf(`{"type": "record.received", "timestamp": "2026-12-26T06:00:00.000Z", "data": {
			"project": {"id": %[1]q, "name": "পরিষ্কার পানি & more"},
			"form": {"id": %[2]q, "xml_form_id": "household", "name": "household", "version": "1"},
			"record": {"id": %[3]q, "instance": "uuid:1", "rev": 1, "title": "Visit uuid:1", "review": "received", "source": "device",
				"received_at": %[4]d, "updated_at": %[4]d, "completed_at": %[4]d,
				"answers": {"name": "রিনা <দাস>", "visit": {"age": 41}, "member": [{"name": "Ali"}]}}}}`, w.project, w.form.ID, id, now)))
		if strings.Contains(m.body, "\n") || !strings.Contains(m.body, "& more") {
			w.t.Errorf("written in a strange way: %s", m.body)
		}
		kept := w.messages(hook)[0]
		want(w.t, "signature", m.header.Get("Webhook-Signature"), signature(w.t, secret, kept.ID, m.header.Get("Webhook-Timestamp"), m.body))
		want(w.t, "message ID", m.header.Get("Webhook-Id"), kept.ID)
		want(w.t, "what is kept", say(kept.State, kept.Attempts, kept.Status, kept.HeldUntil, kept.FinishedAt == now, kept.Submission == id, w.get(hook).LastOKAt == now), "done 1 204 0 true true true")

		// The next one wakes it again.
		w.record("uuid:2", `{}`)
		w.until("the second", func() bool { return len(r.messages()) == 2 })
	})
}

// What is sent is made when it is sent, and says no more than the webhook may say.
func TestWhatAMessageSays(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		d := draft(r)
		all, _ := w.make(d)
		d.Settings = Settings{Answers: AnswersNone, Fields: []string{"name"}}
		none, _ := w.make(d)
		d.Settings, d.Form = Settings{Answers: AnswersChosen, Fields: []string{"visit", "member/name"}}, w.form.ID
		chosen, _ := w.make(d)

		const answers = `{"member":[{"age":3,"name":"Ali"},{"age":4}],"name":"Rina","visit":{"age":41,"water":"yes"}}`
		one := w.record("uuid:1", answers)
		// says sends the next message of a webhook and returns what it says about the record, without what is always there.
		says := func(hook string) string {
			w.t.Helper()
			n := len(r.messages())
			w.ok(w.s.DB.Write(ctx, func(t *store.Tx) error {
				_, err := t.SendHookMessagesAgain(hook, w.messages(hook)[0].ID, 0, 1)
				return err
			}))
			ms := w.messages(hook)
			w.h.try(ctx, ms[0])
			got := r.messages()
			if len(got) != n+1 {
				w.t.Fatalf("%d messages", len(got)-n)
			}
			var b struct {
				Data struct {
					Form   map[string]any
					Record map[string]any
				}
			}
			w.ok(json.Unmarshal([]byte(got[n].body), &b))
			if b.Data.Record["id"] != one || b.Data.Form["id"] != w.form.ID {
				w.t.Errorf("about something else: %s", got[n].body)
			}
			for _, k := range []string{"id", "instance", "received_at", "updated_at", "completed_at", "source"} {
				delete(b.Data.Record, k)
			}
			if len(b.Data.Form) != 4 {
				b.Data.Record["form"] = len(b.Data.Form)
			}
			return store.JSON(b.Data.Record)
		}
		w.all()
		want(w.t, "all", says(all), `{"answers":`+answers+`,"rev":1,"review":"received","title":"Visit uuid:1"}`)
		want(w.t, "none", says(none), `{"rev":1,"review":"received"}`)
		want(w.t, "chosen", says(chosen), `{"answers":{"member":[{"name":"Ali"},{}],"visit":{"age":41,"water":"yes"}},"rev":1,"review":"received"}`)

		// In the bin: the program hears that it is there, and no answers.
		remove := w.may(authz.SubmissionDelete)
		if _, err := w.h.Records.Delete(ctx, remove, w.form.ID, []string{one}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		at := w.clk.Now().UnixMilli()
		for _, hook := range []string{all, none, chosen} {
			want(w.t, "in the bin", says(hook), fmt.Sprintf(`{"deleted_at":%d,"rev":1,"review":"received"}`, at))
		}
		if _, err := w.h.Records.Purge(ctx, remove, w.form.ID, []string{one}, data.Origin{}); err != nil {
			w.t.Fatal(err)
		}
		for _, hook := range []string{all, none, chosen} {
			want(w.t, "gone for good", says(hook), `{"form":1}`)
		}
	})
}

func TestARecordThatTheServerCannotRead(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		w.make(draft(r))
		in := datatest.Incoming(w.collector, w.form, w.version, w.schema, datatest.Record("uuid:1", "", `{}`))
		in.XML, in.Record, in.Schema, in.Content = nil, nil, nil, []byte("sealed")
		datatest.Receive(w.t, w.h.Records, w.collector, in)
		w.all()
		if b := r.messages()[0].body; !strings.Contains(b, `"sealed":true`) || strings.Contains(b, "answers") || strings.Contains(b, "title") {
			w.t.Error(b)
		}
	})
}

// A program that answers by repeating what it got must not make the server keep a record that was deleted.
func TestAnAnswerAboutARecordThatIsGone(t *testing.T) {
	each(t, func(w *world) {
		var one string
		r := receive(w.t, func(rw http.ResponseWriter, q *http.Request) {
			remove := w.may(authz.SubmissionDelete)
			_, err := w.h.Records.Delete(ctx, remove, w.form.ID, []string{one}, data.Origin{})
			_, err2 := w.h.Records.Purge(ctx, remove, w.form.ID, []string{one}, data.Origin{})
			if err = errors.Join(err, err2); err != nil {
				w.t.Error(err)
			}
			status(200, "You said: Rina")(rw, q)
		})
		hook, _ := w.make(draft(r))
		one = w.record("uuid:1", `{"name":"Rina"}`)
		w.once()
		if m := w.messages(hook)[0]; m.State != store.MessageDone || m.Answer != "" {
			w.t.Errorf("%+v", m)
		}
		r.answers(status(200, "You said: Asha"))
		w.record("uuid:2", `{"name":"Asha"}`)
		w.all()
		ms := w.messages(hook)
		want(w.t, "a record that is there", ms[len(ms)-1].Answer, "You said: Asha")
	})
}

// The server can break off after a message was sent and before that was noted. Then it is sent a second time, with
// the same ID, and never forgotten.
func TestACrashBetweenSendingAndNoting(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		hook, _ := w.make(draft(r))
		w.record("uuid:1", `{}`)
		first, _, err := w.h.due(ctx, atOnce)
		if err != nil || len(first) != 1 {
			w.t.Fatal(first, err)
		}
		if got, err := w.h.send(ctx, first[0]); err != nil || got.status != 204 {
			w.t.Fatal(got, err)
		}
		// Here it stops. Another one comes up.
		w.h = opened(w.t, w.s)
		want(w.t, "at once", w.once(), 0)
		w.clk.Add(hold - time.Millisecond)
		want(w.t, "while it may still be on its way", w.once(), 0)
		w.clk.Add(time.Millisecond)
		second, _, err := w.h.due(ctx, atOnce)
		if err != nil || len(second) != 1 {
			w.t.Fatal(second, err)
		}
		// The first was only very slow. What it has to tell does not count any more.
		w.ok(w.h.note(ctx, first[0], result{status: 500}))
		if m := w.messages(hook)[0]; m.Attempts != 0 || m.HeldUntil != second[0].HeldUntil || w.get(hook).Failures != 0 {
			w.t.Errorf("the late note counted: %+v", m)
		}
		w.h.try(ctx, second[0])
		want(w.t, "in the end", w.states(hook), "0 waiting 1 done 0 failed")
		got := r.messages()
		if len(got) != 2 || got[0].header.Get("Webhook-Id") != got[1].header.Get("Webhook-Id") {
			w.t.Errorf("%d messages arrived", len(got))
		}
		want(w.t, "afterwards", w.all(), 0)
	})
}

// A server that is told to stop does not wait for a slow program, and does not count that as a try.
func TestStoppingWhileAMessageIsOnItsWay(t *testing.T) {
	each(t, func(w *world) {
		arrived := make(chan struct{}, 10)
		r := receive(w.t, func(_ http.ResponseWriter, q *http.Request) {
			arrived <- struct{}{}
			<-q.Context().Done()
		})
		hook, _ := w.make(draft(r))
		w.h.patience = time.Hour
		stop := w.run(w.h)
		w.record("uuid:1", `{}`)
		<-arrived
		stop()
		if m := w.messages(hook)[0]; m.State != store.MessageWaiting || m.Attempts != 0 || w.get(hook).Failures != 0 {
			w.t.Errorf("%+v", m)
		}
		r.answers(nil)
		w.clk.Add(hold)
		w.run(w.h)
		w.until("the message again", func() bool { return w.get(hook).Waiting == 0 })
	})
}

func TestTenFailures(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, status(503, "not now"))
		hook, _ := w.make(draft(r))
		for i := range 5 {
			w.record(fmt.Sprint("uuid:", i), `{}`)
		}
		for try := 1; try <= int(Tries); try++ {
			// Only the first time two go at once; after that one finds out whether the other side is back.
			n := w.once()
			if try == 1 && n != 2 || try > 1 && n != 1 {
				w.t.Fatalf("try %d: %d messages", try, n)
			}
			if try < int(Tries) {
				want(w.t, "it rests", w.once(), 0)
				h := w.get(hook)
				if h.Status != store.HookActive || h.Failures != int64(try) {
					w.t.Fatalf("after try %d: %+v", try, h)
				}
				w.clk.Add(time.Duration(h.RestUntil-w.clk.Now().UnixMilli()) * time.Millisecond)
			}
		}
		h := w.get(hook)
		want(w.t, "stopped", say(h.Status, h.StoppedWhy), "stopped unreachable")
		want(w.t, "the log", w.log(), "made stopped")
		want(w.t, "nothing is lost", w.states(hook), "5 waiting 0 done 0 failed")
		w.clk.Add(100 * 24 * time.Hour)
		w.record("uuid:new", `{}`)
		want(w.t, "while it is stopped", w.once(), 0)

		r.answers(nil)
		w.ok(w.h.Resume(ctx, w.may(authz.HooksManage), hook, ""))
		want(w.t, "sent when a person lets it go on", w.all(), 6)
		want(w.t, "in the end", w.states(hook), "0 waiting 6 done 0 failed")
		want(w.t, "the log", w.log(), "made stopped resumed")
	})
}

func TestTheOtherSideSaysGone(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, status(410, "moved away"))
		hook, _ := w.make(draft(r))
		w.record("uuid:1", `{}`)
		w.record("uuid:2", `{}`)
		w.all()
		h := w.get(hook)
		want(w.t, "stopped", say(h.Status, h.StoppedWhy, w.states(hook)), "stopped gone 2 waiting 0 done 0 failed")
		want(w.t, "the log", w.log(), "made stopped")
	})
}

// A message that the other side refuses goes on alone; those after it arrive in the meantime.
func TestOneMessageThatIsRefused(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, func(rw http.ResponseWriter, q *http.Request) { status(422, "no")(rw, q) })
		hook, _ := w.make(draft(r))
		w.record("uuid:1", `{}`)
		want(w.t, "the first", w.all(), 1)
		r.answers(nil)
		w.record("uuid:2", `{}`)
		want(w.t, "the second", w.all(), 1)
		want(w.t, "so far", w.states(hook), "1 waiting 1 done 0 failed")
		r.answers(status(422, "no"))
		for range Tries - 1 {
			w.clk.Add(27 * time.Hour)
			want(w.t, "again", w.all(), 1)
		}
		want(w.t, "after ten tries", w.states(hook), "0 waiting 1 done 1 failed")
		m := w.messages(hook)[0]
		want(w.t, "what is kept", say(m.Status, m.Answer, m.Attempts), "422 no 10")
		want(w.t, "the webhook", w.get(hook).Status, "active")

		// A person sends it again: with the same ID, and ten new tries.
		r.answers(nil)
		manage := w.may(authz.HooksManage)
		n, err := w.h.Again(ctx, manage, hook, "", "")
		want(w.t, "sent again", say(n, err, w.all(), w.states(hook)), "1 <nil> 1 0 waiting 2 done 0 failed")
		got := r.messages()
		want(w.t, "its ID", got[len(got)-1].header.Get("Webhook-Id"), m.ID)
		n, err = w.h.Again(ctx, manage, hook, "", "")
		want(w.t, "nothing has failed", say(n, err), "0 <nil>")
		n, err = w.h.Again(ctx, manage, hook, m.ID, "")
		want(w.t, "one that arrived, because somebody asks for it", say(n, err), "1 <nil>")
		_, err = w.h.Again(ctx, manage, hook, m.ID, "")
		want(w.t, "one that waits", err, ErrNotFinished)
		_, err = w.h.Again(ctx, manage, hook, "nothing", "")
		want(w.t, "one that is not there", errors.Is(err, store.ErrNotFound), true)
		want(w.t, "the log", w.log(), "made again again")
	})
}

// Somebody has to see that nothing arrives, also when the other side answers every time.
func TestOneThatRefusesEverything(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, status(401, "who are you"))
		hook, _ := w.make(draft(r))
		for i := range 3 {
			w.record(fmt.Sprint("uuid:", i), `{}`)
		}
		want(w.t, "tries", say(w.all(), w.get(hook).Refused, w.get(hook).Failures, w.get(hook).Status), "3 3 0 active")
		r.answers(nil)
		if _, err := w.h.Test(ctx, w.may(authz.HooksManage), hook, ""); err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "once it is let in", say(w.get(hook).Refused, w.all(), w.states(hook)), "0 3 0 waiting 4 done 0 failed")
	})
}

// Slow programs of one project leave room for those of the others, however many they are.
func TestAProjectTakesOnlyItsShare(t *testing.T) {
	each(t, func(w *world) {
		let := make(chan struct{})
		slow := receive(w.t, func(_ http.ResponseWriter, q *http.Request) {
			select {
			case <-let:
			case <-q.Context().Done():
			}
		})
		quick := receive(w.t, nil)
		w.h.patience = time.Hour
		var all []string
		for range atOnce {
			hook, _ := w.make(draft(slow))
			all = append(all, hook)
		}
		for i := range 3 {
			w.record(fmt.Sprint("uuid:", i), `{}`)
		}
		other := *w
		other.fill("Neighbour", "Rina Das", "Asha Sen")
		hook, _ := other.make(draft(quick))
		other.record("uuid:other", `{}`)
		w.run(w.h)
		w.until("the other project", func() bool { return other.get(hook).Waiting == 0 })
		ms, _, err := w.h.due(ctx, atOnce)
		w.ok(err)
		want(w.t, "more of the slow ones", len(ms), 0)
		w.until("those on their way", func() bool { return len(slow.messages()) == atOnceProject })
		close(let)
		w.until("the slow ones", func() bool {
			return !slices.ContainsFunc(all, func(h string) bool { return w.get(h).Waiting != 0 })
		})
	})
}

// A program that answers and then goes on for ever does not keep its place.
func TestAnAnswerWithoutEnd(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, func(rw http.ResponseWriter, q *http.Request) {
			rw.WriteHeader(200)
			rw.(http.Flusher).Flush()
			<-q.Context().Done()
		})
		w.h.patience, w.h.textWait = time.Hour, 50*time.Millisecond
		hook, _ := w.make(draft(r))
		for i := range 4 {
			w.record(fmt.Sprint("uuid:", i), `{}`)
		}
		w.run(w.h)
		w.until("all of them", func() bool { return w.get(hook).Waiting == 0 })
		want(w.t, "what became of them", w.states(hook), "0 waiting 4 done 0 failed")
	})
}

// A slow program takes only its own share.
func TestASlowProgramDoesNotHoldUpTheOthers(t *testing.T) {
	each(t, func(w *world) {
		let := make(chan struct{})
		var mu sync.Mutex
		now, most := 0, 0
		slow := receive(w.t, func(_ http.ResponseWriter, q *http.Request) {
			mu.Lock()
			now++
			most = max(most, now)
			mu.Unlock()
			select {
			case <-let:
			case <-q.Context().Done():
			}
			mu.Lock()
			now--
			mu.Unlock()
		})
		quick := receive(w.t, nil)
		w.h.patience = time.Hour
		one, _ := w.make(draft(slow))
		two, _ := w.make(draft(quick))
		for i := range 10 {
			w.record(fmt.Sprint("uuid:", i), `{}`)
		}
		w.run(w.h)
		w.until("the quick one", func() bool { return w.get(two).Waiting == 0 })
		want(w.t, "the slow one", w.states(one), "10 waiting 0 done 0 failed")
		close(let)
		w.until("the slow one", func() bool { return w.get(one).Waiting == 0 })
		want(w.t, "at once", most, atOnceEach)
		want(w.t, "all of them", say(len(slow.messages()), len(quick.messages())), "10 10")
	})
}

// Two processes with one database, as when a new server comes up before the old one is gone.
func TestTwoSendersAtOnce(t *testing.T) {
	each(t, func(w *world) {
		var mu sync.Mutex
		under, most := 0, 0
		r := receive(w.t, func(rw http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			under++
			most = max(most, under)
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			under--
			mu.Unlock()
			rw.WriteHeader(200)
		})
		hook, _ := w.make(draft(r))
		const n = 40
		for i := range n {
			w.record(fmt.Sprint("uuid:", i), `{}`)
		}
		other := opened(w.t, w.s)
		if w.s.DB.Kind() == store.Postgres {
			other = opened(w.t, neighbour(w.t, w.s))
		}
		// Both look at the same moment, again and again.
		var senders sync.WaitGroup
		for _, h := range []*Service{w.h, other} {
			for range 3 {
				senders.Go(func() {
					for end := time.Now().Add(testkit.Allowed(20 * time.Second)); time.Now().Before(end); {
						ms, _, err := h.due(ctx, atOnce)
						if err != nil {
							w.t.Error(err)
							return
						}
						for _, m := range ms {
							h.try(ctx, m)
						}
						if len(ms) == 0 && w.get(hook).Waiting == 0 {
							return
						}
					}
				})
			}
		}
		senders.Wait()
		want(w.t, "in the end", w.states(hook), fmt.Sprintf("0 waiting %d done 0 failed", n))
		seen := map[string]bool{}
		for _, m := range r.messages() {
			seen[m.header.Get("Webhook-Id")] = true
		}
		want(w.t, "each once", say(len(r.messages()), len(seen)), say(n, n))
		if most > atOnceEach {
			w.t.Errorf("%d of one webhook at once", most)
		}
	})
}

// neighbour is a second process that uses the same data.
func neighbour(t *testing.T, s *site.Site) *site.Site {
	t.Helper()
	other, err := site.Open(ctx, s.Config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	return other
}

func TestPausing(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		hook, _ := w.make(draft(r))
		manage := w.may(authz.HooksManage)
		w.ok(w.h.Pause(ctx, manage, hook, ""))
		w.ok(w.h.Pause(ctx, manage, hook, "")) // says nothing new
		w.record("uuid:1", `{}`)
		want(w.t, "paused", say(w.all(), w.states(hook)), "0 1 waiting 0 done 0 failed")
		w.ok(w.h.Resume(ctx, manage, hook, ""))
		w.ok(w.h.Resume(ctx, manage, hook, ""))
		want(w.t, "going on", say(w.all(), w.states(hook)), "1 0 waiting 1 done 0 failed")
		want(w.t, "the log", w.log(), "made paused resumed")

		w.record("uuid:2", `{}`)
		ms, _, err := w.h.due(ctx, atOnce)
		w.ok(err)
		w.ok(w.h.Delete(ctx, manage, hook, ""))
		w.h.try(ctx, ms[0]) // it was deleted while this was on its way
		w.ok(w.h.note(ctx, ms[0], result{status: 200}))
		rows := testkit.Rows(w.t, w.s.DB)
		want(w.t, "left after deleting", say(len(rows["hooks"]), len(rows["hook_messages"]), len(r.messages())), "0 0 1")
	})
}

// A message that cannot be made is a mistake of this server. It is tried again and given up like any other, and the
// webhook goes on.
func TestAMessageThatCannotBeMade(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		hook, _ := w.make(draft(r))
		w.record("uuid:1", `{}`)
		broken := w.get(hook)
		good := broken.Secrets
		broken.Secrets = []byte("nothing that can be opened")
		save := func() { w.ok(w.s.DB.Write(ctx, func(t *store.Tx) error { return t.UpdateHook(broken) })) }
		save()
		w.all()
		m, h := w.messages(hook)[0], w.get(hook)
		want(w.t, "the message", say(m.State, m.Attempts, m.Problem), "waiting 1 hook_mistake")
		want(w.t, "the webhook", say(h.Status, h.Failures), "active 0")
		broken.Secrets = good
		save()
		w.clk.Add(time.Minute)
		want(w.t, "once it is repaired", say(w.all(), w.states(hook)), "1 0 waiting 1 done 0 failed")
	})
}

func TestTheTestMessage(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, status(500, "broken"))
		hook, secret := w.make(draft(r))
		manage := w.may(authz.HooksManage)
		w.ok(w.h.Pause(ctx, manage, hook, ""))
		m, err := w.h.Test(ctx, manage, hook, "")
		w.ok(err)
		want(w.t, "no luck", say(m.State, m.Status, m.Answer, w.get(hook).Failures), "failed 500 broken 0")
		got := r.messages()[0]
		want(w.t, "what it says", got.body, fmt.Sprintf(`{"type":"test","timestamp":"2026-12-26T06:00:00.000Z","data":{"project":{"id":%q,"name":"পরিষ্কার পানি & more"}}}`, w.project))
		want(w.t, "its signature", got.header.Get("Webhook-Signature"), signature(w.t, secret, m.ID, got.header.Get("Webhook-Timestamp"), got.body))
		if n, err := w.h.Again(ctx, manage, hook, "", ""); n != 0 || err != nil {
			w.t.Errorf("a test was sent again: %d %v", n, err)
		}
		if _, err := w.h.Again(ctx, manage, hook, m.ID, ""); !errors.Is(err, store.ErrNotFound) {
			w.t.Errorf("a test was sent again: %v", err)
		}

		// The other side is out of reach. Somebody repairs it and tries: then nobody has to wait for the next knock.
		w.ok(w.h.Resume(ctx, manage, hook, ""))
		w.record("uuid:1", `{}`)
		w.all()
		want(w.t, "it rests", say(w.get(hook).Failures, w.all()), "1 0")
		r.answers(nil)
		m, err = w.h.Test(ctx, manage, hook, "")
		w.ok(err)
		h := w.get(hook)
		want(w.t, "it works", say(m.State, m.Status, h.Failures, h.RestUntil, h.LastOKAt == m.TriedAt), "done 204 0 0 true")
		want(w.t, "what waited goes now", say(w.all(), w.states(hook)), "1 0 waiting 2 done 1 failed")
		want(w.t, "the log", w.log(), "made paused tested resumed tested")
	})
}

// What was sent or has failed is forgotten after 30 days; what waits is not.
func TestOldMessages(t *testing.T) {
	each(t, func(w *world) {
		r := receive(w.t, nil)
		hook, _ := w.make(draft(r))
		clean := func(n int) {
			w.t.Helper()
			got, err := w.h.Clean(ctx)
			want(w.t, "forgotten", say(got, err), say(n, nil))
		}
		w.record("uuid:1", `{}`)
		w.all()
		w.ok(w.h.Pause(ctx, w.may(authz.HooksManage), hook, ""))
		w.record("uuid:2", `{}`)
		clean(0)
		w.clk.Add(keeps)
		clean(0)
		w.clk.Add(time.Millisecond)
		clean(1)
		clean(0)
		want(w.t, "left", w.states(hook), "1 waiting 0 done 0 failed")
	})
}
