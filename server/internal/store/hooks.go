// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
)

// States of a webhook. The server stops one itself, and a person lets it go on.
const (
	HookActive  = "active"
	HookPaused  = "paused"
	HookStopped = "stopped"

	// HookRestored is why the server stopped all webhooks after the database was put back from a backup.
	HookRestored = "restored"
)

// Hook tells another program about records (contracts/webhooks-v1.md). What its settings mean is for package hooks
// to say; Headers and Secrets are encrypted.
type Hook struct {
	ID      string
	Project string
	// Form is empty for all forms of the project.
	Form     string
	Name     string
	URL      string
	Events   []string
	Settings json.RawMessage
	Headers  []byte
	Secrets  []byte
	Status   string
	// StoppedWhy is for one that the server stopped: "unreachable", "gone", or HookRestored.
	StoppedWhy string
	// Failures is how often in a row the other side could not be reached, and RestUntil when to knock again.
	Failures  int64
	RestUntil int64
	// Refused is how many tries in a row were answered, but not with a yes.
	Refused int64
	// Waiting is how many of its messages wait, and Missed how many were not kept because too many waited.
	Waiting   int64
	Missed    int64
	CreatedAt int64
	CreatedBy string
	UpdatedAt int64
	LastOKAt  int64
}

// States of a message.
const (
	MessageWaiting = "waiting"
	MessageDone    = "done"
	MessageFailed  = "failed"
)

// HookMessage is something that a webhook has to say. It names the record and holds nothing of it: what is sent is
// made when it is sent.
type HookMessage struct {
	ID         string
	Hook       string
	Kind       string
	Submission string
	Form       string
	Rev        int64
	State      string
	Attempts   int64
	RunAt      int64
	HeldUntil  int64
	// Status, Answer, Problem and Took are about the last try. Status is 0 when no answer came.
	Status     int64
	Answer     string
	Problem    string
	Took       int64
	TriedAt    int64
	CreatedAt  int64
	FinishedAt int64
}

const hookCols = `h.id, h.project_id, COALESCE(h.form_id, ''), h.name, h.url, h.events, h.settings, h.headers, h.secrets, h.status, h.stopped_why,
	h.failures, h.rest_until, h.refused, h.waiting, h.missed, h.created_at, COALESCE(h.created_by, ''), h.updated_at, h.last_ok_at`

func (t *Tx) hooks(rest string, args ...any) ([]Hook, error) {
	out := []Hook{}
	err := t.Rows(`SELECT `+hookCols+` FROM hooks h WHERE `+rest, args, func(scan func(...any) error) error {
		var h Hook
		var events, settings string
		err := scan(&h.ID, &h.Project, &h.Form, &h.Name, &h.URL, &events, &settings, &h.Headers, &h.Secrets, &h.Status, &h.StoppedWhy,
			&h.Failures, &h.RestUntil, &h.Refused, &h.Waiting, &h.Missed, &h.CreatedAt, &h.CreatedBy, &h.UpdatedAt, &h.LastOKAt)
		if err != nil {
			return err
		}
		h.Settings = json.RawMessage(settings)
		err = json.Unmarshal([]byte(events), &h.Events)
		out = append(out, h)
		return err
	})
	return out, err
}

// Hook returns a webhook.
func (t *Tx) Hook(id string) (Hook, error) {
	hs, err := t.hooks(`h.id = ?`, id)
	if err == nil && len(hs) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Hook{}, err
	}
	return hs[0], nil
}

// Hooks lists the webhooks of a project, the oldest first.
func (t *Tx) Hooks(project string) ([]Hook, error) {
	return t.hooks(`h.project_id = ? ORDER BY h.id`, project)
}

// HooksWithWork lists the webhooks, of all projects, that are going and have something to say.
func (t *Tx) HooksWithWork() ([]Hook, error) {
	return t.hooks(`h.status = 'active' AND h.waiting > 0 ORDER BY h.id`)
}

// CreateHook adds a webhook.
func (t *Tx) CreateHook(h Hook) error {
	_, err := t.Exec(`INSERT INTO hooks (id, project_id, form_id, name, url, events, settings, headers, secrets, status, created_at, created_by, updated_at)
		VALUES (?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?, ?)`,
		h.ID, h.Project, null(h.Form), h.Name, h.URL, JSON(h.Events), string(h.Settings), h.Headers, h.Secrets, h.Status, h.CreatedAt, null(h.CreatedBy), h.UpdatedAt)
	return err
}

// UpdateHook saves what people choose: everything but how it goes, which SetHookState saves.
func (t *Tx) UpdateHook(h Hook) error {
	return t.MustChange(`UPDATE hooks SET form_id = ?, name = ?, url = ?, events = `+t.kind.JSONParam()+`, settings = `+t.kind.JSONParam()+`, headers = ?, secrets = ?, updated_at = ?
		WHERE id = ?`, null(h.Form), h.Name, h.URL, JSON(h.Events), string(h.Settings), h.Headers, h.Secrets, h.UpdatedAt, h.ID)
}

// SetHookState saves how a webhook goes: its status, its failures, and when it last worked.
func (t *Tx) SetHookState(h Hook) error {
	return t.MustChange(`UPDATE hooks SET status = ?, stopped_why = ?, failures = ?, rest_until = ?, refused = ?, missed = ?, last_ok_at = ? WHERE id = ?`,
		h.Status, h.StoppedWhy, h.Failures, h.RestUntil, h.Refused, h.Missed, h.LastOKAt, h.ID)
}

// StopHooks stops every webhook that is going, and returns how many those were. Their messages go on waiting.
func (t *Tx) StopHooks(why string) (int64, error) {
	return t.Exec(`UPDATE hooks SET status = 'stopped', stopped_why = ? WHERE status = 'active'`, why)
}

// DeleteHook removes a webhook with its messages.
func (t *Tx) DeleteHook(id string) error {
	if _, err := t.Exec(`DELETE FROM hook_messages WHERE hook_id = ?`, id); err != nil {
		return err
	}
	return t.MustChange(`DELETE FROM hooks WHERE id = ?`, id)
}

// HookNews is a webhook that may want to hear about a record.
type HookNews struct {
	Hook    string
	Events  []string
	Waiting int64
	// Form and Rev are those of the record.
	Form string
	Rev  int64
}

// HooksAbout lists the webhooks that are for a record, unless it is held back. With no webhook in its project this
// costs two looks into an index.
func (t *Tx) HooksAbout(submission string) ([]HookNews, error) {
	var out []HookNews
	err := t.Rows(`SELECT h.id, h.events, h.waiting, s.form_id, s.rev FROM submissions s JOIN hooks h ON h.project_id = s.project_id
		WHERE s.id = ? AND s.quarantine IS NULL AND (h.form_id IS NULL OR h.form_id = s.form_id) ORDER BY h.id`, []any{submission}, func(scan func(...any) error) error {
		var n HookNews
		var events string
		if err := scan(&n.Hook, &events, &n.Waiting, &n.Form, &n.Rev); err != nil {
			return err
		}
		out = append(out, n)
		return json.Unmarshal([]byte(events), &out[len(out)-1].Events)
	})
	return out, err
}

// AddHookMessage adds a message, which waits or, if it is a test, is finished already.
func (t *Tx) AddHookMessage(m HookMessage) error {
	_, err := t.Exec(`INSERT INTO hook_messages (id, hook_id, kind, submission_id, form_id, rev, state, attempts, run_at, status, answer, problem, took_ms, tried_at, created_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Hook, m.Kind, m.Submission, m.Form, m.Rev, m.State, m.Attempts, m.RunAt, m.Status, m.Answer, m.Problem, m.Took, m.TriedAt, m.CreatedAt, m.FinishedAt)
	if err != nil || m.State != MessageWaiting {
		return err
	}
	return t.hookWaits(m.Hook, 1)
}

func (t *Tx) hookWaits(hook string, more int64) error {
	return t.MustChange(`UPDATE hooks SET waiting = waiting + ? WHERE id = ?`, more, hook)
}

// HookMissed counts a message that was not kept.
func (t *Tx) HookMissed(hook string) error {
	return t.MustChange(`UPDATE hooks SET missed = missed + 1 WHERE id = ?`, hook)
}

const hookMessageCols = `m.id, m.hook_id, m.kind, m.submission_id, m.form_id, m.rev, m.state, m.attempts, m.run_at, m.held_until, m.status, m.answer, m.problem,
	m.took_ms, m.tried_at, m.created_at, m.finished_at`

func (t *Tx) hookMessages(rest string, args ...any) ([]HookMessage, error) {
	out := []HookMessage{}
	err := t.Rows(`SELECT `+hookMessageCols+` FROM hook_messages m WHERE `+rest, args, func(scan func(...any) error) error {
		var m HookMessage
		err := scan(&m.ID, &m.Hook, &m.Kind, &m.Submission, &m.Form, &m.Rev, &m.State, &m.Attempts, &m.RunAt, &m.HeldUntil, &m.Status, &m.Answer, &m.Problem,
			&m.Took, &m.TriedAt, &m.CreatedAt, &m.FinishedAt)
		out = append(out, m)
		return err
	})
	return out, err
}

// HookMessage returns a message of a webhook.
func (t *Tx) HookMessage(hook, id string) (HookMessage, error) {
	ms, err := t.hookMessages(`m.id = ? AND m.hook_id = ?`, id, hook)
	if err == nil && len(ms) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return HookMessage{}, err
	}
	return ms[0], nil
}

// HookMessages lists messages of a webhook, the newest first. state and before, the ID that the page before ended
// with, may be empty.
func (t *Tx) HookMessages(hook, state, before string, limit int) ([]HookMessage, error) {
	where, args := `m.hook_id = ?`, []any{hook}
	if state != "" {
		where, args = where+` AND m.state = ?`, append(args, state)
	}
	if before != "" {
		where, args = where+` AND m.id < ?`, append(args, before)
	}
	return t.hookMessages(where+` ORDER BY m.id DESC LIMIT ?`, append(args, limit)...)
}

// HookMessagesDue lists messages that can be sent now, the one that has waited longest first.
func (t *Tx) HookMessagesDue(hook string, now int64, limit int) ([]HookMessage, error) {
	return t.hookMessages(`m.hook_id = ? AND m.state = 'waiting' AND m.run_at <= ? AND m.held_until <= ? ORDER BY m.run_at, m.id LIMIT ?`, hook, now, now, limit)
}

// NextHookMessage returns when a message of a webhook can be sent that nobody holds, or 0 if there is none.
func (t *Tx) NextHookMessage(hook string, now int64) (int64, error) {
	ms, err := t.hookMessages(`m.hook_id = ? AND m.state = 'waiting' AND m.held_until <= ? ORDER BY m.run_at LIMIT 1`, hook, now)
	if err != nil || len(ms) == 0 {
		return 0, err
	}
	return ms[0].RunAt, nil
}

// HookMessagesHeld counts, for each webhook that has any, the messages that are on their way.
func (t *Tx) HookMessagesHeld(now int64) (map[string]int, error) {
	out := map[string]int{}
	err := t.Rows(`SELECT hook_id, COUNT(*) FROM hook_messages WHERE held_until > 0 AND held_until > ? GROUP BY hook_id`, []any{now}, func(scan func(...any) error) error {
		var hook string
		var n int
		err := scan(&hook, &n)
		out[hook] = n
		return err
	})
	return out, err
}

// HoldHookMessage keeps others from sending a message until then.
func (t *Tx) HoldHookMessage(id string, until int64) error {
	return t.MustChange(`UPDATE hook_messages SET held_until = ? WHERE id = ?`, until, id)
}

// HookMessageTried saves what became of a try. m.HeldUntil is what HoldHookMessage was told: if somebody else has
// taken the message over since, or it is gone, nothing is saved and the answer is false.
func (t *Tx) HookMessageTried(m HookMessage) (bool, error) {
	n, err := t.Exec(`UPDATE hook_messages SET state = ?, attempts = ?, run_at = ?, held_until = 0, status = ?, answer = ?, problem = ?, took_ms = ?, tried_at = ?, finished_at = ?
		WHERE id = ? AND state = 'waiting' AND held_until = ?`, m.State, m.Attempts, m.RunAt, m.Status, m.Answer, m.Problem, m.Took, m.TriedAt, m.FinishedAt, m.ID, m.HeldUntil)
	if err != nil || n == 0 || m.State == MessageWaiting {
		return n > 0, err
	}
	return true, t.hookWaits(m.Hook, -1)
}

// SendHookMessagesAgain makes messages that have failed, or the one with this ID whatever became of it, wait once
// more. It returns how many; the oldest come first if there are more than most.
func (t *Tx) SendHookMessagesAgain(hook, id string, now int64, most int64) (int64, error) {
	which, args := `state = 'failed'`, []any{hook}
	if id != "" {
		which, args = `state <> 'waiting' AND id = ?`, append(args, id)
	}
	n, err := t.Exec(`UPDATE hook_messages SET state = 'waiting', attempts = 0, run_at = ?, finished_at = 0
		WHERE id IN (SELECT id FROM hook_messages WHERE hook_id = ? AND kind <> 'test' AND `+which+` ORDER BY id LIMIT ?)`, append(append([]any{now}, args...), most)...)
	if err != nil || n == 0 {
		return n, err
	}
	return n, t.hookWaits(hook, n)
}

// WakeHookMessages makes all waiting messages of a webhook due now.
func (t *Tx) WakeHookMessages(hook string, now int64) error {
	_, err := t.Exec(`UPDATE hook_messages SET run_at = ? WHERE hook_id = ? AND state = 'waiting' AND run_at > ?`, now, hook, now)
	return err
}

// CleanHookMessages forgets messages that were finished before then, at most so many.
func (t *Tx) CleanHookMessages(before int64, most int) (int64, error) {
	return t.Exec(`DELETE FROM hook_messages WHERE id IN (SELECT id FROM hook_messages WHERE finished_at > 0 AND finished_at < ? ORDER BY finished_at LIMIT ?)`, before, most)
}

// forgetHookAnswers removes what other programs have answered about a record: they may have repeated parts of it.
func (t *Tx) forgetHookAnswers(submission string) error {
	_, err := t.Exec(`UPDATE hook_messages SET answer = '' WHERE submission_id = ? AND answer <> ''`, submission)
	return err
}

// dropFormHooks removes the webhooks that are only for one form, and what others were answered about its records.
func (t *Tx) dropFormHooks(form string) error {
	for _, q := range []string{
		`DELETE FROM hook_messages WHERE hook_id IN (SELECT id FROM hooks WHERE form_id = ?)`,
		`DELETE FROM hooks WHERE form_id = ?`,
		`UPDATE hook_messages SET answer = '' WHERE form_id = ? AND answer <> ''`,
	} {
		if _, err := t.Exec(q, form); err != nil {
			return err
		}
	}
	return nil
}
