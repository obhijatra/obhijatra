// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

const middle = 0.5 // the chance that makes a pause neither longer nor shorter

func TestThePausesBetweenTries(t *testing.T) {
	want := []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 24 * time.Hour}
	for i, w := range want {
		n, ms := int64(i+1), w.Milliseconds()
		if got := pause(n, middle); got != ms {
			t.Errorf("after try %d: %d ms, want %d", n, got, ms)
		}
		if low, high := pause(n, 0), pause(n, 1); low != ms-ms/10 || high != ms+ms/10 {
			t.Errorf("after try %d: from %d to %d ms", n, low, high)
		}
	}
	if Tries != 10 {
		t.Errorf("%d tries", Tries)
	}
}

// One message that the other side does not want does not hold up the others.
func TestAMessageThatNobodyWants(t *testing.T) {
	h, m := store.Hook{Status: store.HookActive, Failures: 3, RestUntil: 5}, store.HookMessage{State: store.MessageWaiting}
	now := int64(1000)
	for try := int64(1); try <= Tries; try++ {
		after(&h, &m, result{status: 400, answer: "no", took: 7 * time.Millisecond}, now, middle)
		if h.Status != store.HookActive || h.Failures != 0 || h.RestUntil != 0 || h.LastOKAt != 0 {
			t.Fatalf("try %d: the webhook is %+v", try, h)
		}
		if m.Attempts != try || m.Status != 400 || m.Answer != "no" || m.Took != 7 || m.TriedAt != now {
			t.Fatalf("try %d: %+v", try, m)
		}
		if try < Tries {
			if m.State != store.MessageWaiting || m.RunAt != now+pauses[try-1].Milliseconds() || m.FinishedAt != 0 {
				t.Fatalf("try %d: %+v", try, m)
			}
			now = m.RunAt
		}
	}
	if m.State != store.MessageFailed || m.FinishedAt != now {
		t.Errorf("in the end: %+v", m)
	}
}

func TestWhatAnAnswerMeans(t *testing.T) {
	for _, x := range []struct {
		r           result
		ok, resting bool
	}{
		{result{status: 200}, true, false}, {result{status: 202}, true, false}, {result{status: 204}, true, false}, {result{status: 299}, true, false},
		{result{status: 301}, false, false}, {result{status: 302}, false, false}, {result{status: 304}, false, false}, {result{status: 400}, false, false},
		{result{status: 401}, false, false}, {result{status: 404}, false, false}, {result{status: 413}, false, false}, {result{status: 999}, false, false},
		{result{status: 408}, false, true}, {result{status: 429}, false, true}, {result{status: 500}, false, true}, {result{status: 503}, false, true}, {result{status: 599}, false, true},
		{result{problem: noTime}, false, true}, {result{problem: noConnection}, false, true}, {result{problem: "hook_name"}, false, true}, {result{problem: "hook_inside"}, false, true},
		{result{problem: noCertificate}, false, true}, {result{problem: noAuthorities}, false, true},
		{result{problem: ownMistake}, false, false}, // nobody else can help that
	} {
		h, m := store.Hook{Status: store.HookActive}, store.HookMessage{State: store.MessageWaiting}
		after(&h, &m, x.r, 1000, middle)
		if done := m.State == store.MessageDone; done != x.ok || done != (m.FinishedAt == 1000) || done != (h.LastOKAt == 1000) {
			t.Errorf("%+v: %+v", x.r, m)
		}
		if refused := x.r.status != 0 && !x.ok && !x.resting; (h.Refused == 1) != refused {
			t.Errorf("%+v: %+v", x.r, h)
		}
		if (h.RestUntil == 11_000) != x.resting || (h.Failures == 1) != x.resting || m.Problem != x.r.problem {
			t.Errorf("%+v: %+v", x.r, h)
		}
	}
}

// When nobody is there, one message after the other finds that out, and the whole webhook rests in between.
func TestTheOtherSideIsOutOfReach(t *testing.T) {
	h := store.Hook{Status: store.HookActive, LastOKAt: 1}
	now := int64(1000)
	for try := int64(1); try < Tries; try++ {
		m := store.HookMessage{State: store.MessageWaiting}
		after(&h, &m, result{problem: noConnection}, now, middle)
		if h.Status != store.HookActive || h.Failures != try || h.RestUntil != now+pauses[try-1].Milliseconds() {
			t.Fatalf("after %d: %+v", try, h)
		}
		// A second one was on its way at the same time.
		was := h
		if after(&h, &m, result{status: 503}, now+5, middle); h.Failures != was.Failures || h.RestUntil != was.RestUntil {
			t.Fatalf("after %d, counted twice: %+v", try, h)
		}
		now = h.RestUntil
	}
	back := h
	after(&back, &store.HookMessage{}, result{status: 200}, now, middle)
	if back.Status != store.HookActive || back.Failures != 0 || back.RestUntil != 0 || back.LastOKAt != now {
		t.Errorf("it is back: %+v", back)
	}
	m := store.HookMessage{State: store.MessageWaiting}
	after(&h, &m, result{problem: noConnection}, now, middle)
	if h.Status != store.HookStopped || h.StoppedWhy != Unreachable || h.Failures != 0 || h.RestUntil != 0 {
		t.Errorf("after ten in a row: %+v", h)
	}
	if m.State != store.MessageWaiting {
		t.Errorf("its message waits for a person: %+v", m)
	}
}

func TestGone(t *testing.T) {
	h, m := store.Hook{Status: store.HookActive}, store.HookMessage{State: store.MessageWaiting}
	after(&h, &m, result{status: 410}, 1000, middle)
	if h.Status != store.HookStopped || h.StoppedWhy != Gone || m.State != store.MessageWaiting {
		t.Errorf("%+v %+v", h, m)
	}
	// Somebody pressed "pause" while the message was on its way.
	h = store.Hook{Status: store.HookPaused}
	if after(&h, &m, result{status: 410}, 1000, middle); h.Status != store.HookPaused || h.StoppedWhy != "" {
		t.Errorf("%+v", h)
	}
}
