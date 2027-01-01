// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"net/http"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Why the server has stopped a webhook.
const (
	Unreachable = "unreachable"
	Gone        = "gone"
)

// pauses are how long to wait after the first try, the second, and so on (contracts/webhooks-v1.md, section 4).
var pauses = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 24 * time.Hour}

// Tries is how often a message is sent before it counts as failed, and how often in a row the other side can be out
// of reach before its webhook is stopped.
var Tries = int64(len(pauses) + 1)

// pause returns how many milliseconds to wait after so many tries. chance, from 0 to 1, makes it up to a tenth
// shorter or longer, so that what failed together does not come back together.
func pause(tries int64, chance float64) int64 {
	p := pauses[min(max(tries, 1), int64(len(pauses)))-1].Milliseconds()
	return p + int64(float64(p)*(chance-0.5)/5)
}

// result is what became of one try.
type result struct {
	status  int // 0: no answer came
	answer  string
	problem string // a code for why no answer came
	took    time.Duration
}

func (r result) ok() bool { return r.status >= 200 && r.status < 300 }

// unreachable tells a side that is out of order from one that does not want this message.
func (r result) unreachable() bool {
	return r.status == 0 && r.problem != ownMistake || r.status == http.StatusRequestTimeout || r.status == http.StatusTooManyRequests || r.status >= 500 && r.status < 600
}

// after notes in a message and its webhook what became of a try, and decides when and whether to go on.
func after(h *store.Hook, m *store.HookMessage, r result, now int64, chance float64) {
	m.Attempts++
	m.Status, m.Answer, m.Problem, m.Took, m.TriedAt = int64(r.status), r.answer, r.problem, r.took.Milliseconds(), now
	switch {
	case r.ok():
		m.State, m.FinishedAt = store.MessageDone, now
	case m.Attempts >= Tries:
		m.State, m.FinishedAt = store.MessageFailed, now
	default:
		m.RunAt = now + pause(m.Attempts, chance)
	}

	switch {
	case r.status == http.StatusGone:
		stop(h, Gone)
	case !r.unreachable():
		h.Failures, h.RestUntil = 0, 0
		switch {
		case r.ok():
			h.Refused, h.LastOKAt = 0, now
		case r.status != 0:
			h.Refused++ // it goes on, because this may be about the one message; but somebody should know
		}
	case h.RestUntil > now:
		// Two that were on their way together have found out the same thing.
	default:
		if h.Failures++; h.Failures >= Tries {
			stop(h, Unreachable)
			return
		}
		h.RestUntil = now + pause(h.Failures, chance)
	}
}

// stop ends the sending until a person lets it go on. One that a person has paused stays as it is.
func stop(h *store.Hook, why string) {
	h.Failures, h.RestUntil = 0, 0
	if h.Status == store.HookActive {
		h.Status, h.StoppedWhy = store.HookStopped, why
	}
}
