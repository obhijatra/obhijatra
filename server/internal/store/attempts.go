// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "errors"

// Attempt is what a page asks for under a name of its own. When it gets no answer it asks again under the
// same name, and what was done already is not done a second time.
type Attempt struct {
	Account string
	ID      string // made by the page
	Request string // a fingerprint of what is asked for
	Run     string // which request carries it out
	Answer  []byte // nil until the work is done
}

// BeginAttempt notes a in the transaction that begins its work, and returns a. When another request has
// begun it already, it returns what that one noted.
func (t *Tx) BeginAttempt(a Attempt, now int64) (Attempt, error) {
	if t.only {
		return a, nil // much is read, in parts, and each is checked: that changes nothing
	}
	was := a
	err := t.Row(`SELECT request, run, answer FROM attempts WHERE account_id = ? AND id = ?`,
		[]any{a.Account, a.ID}, &was.Request, &was.Run, &was.Answer)
	if errors.Is(err, ErrNotFound) {
		_, err = t.Exec(`INSERT INTO attempts (account_id, id, request, run, at) VALUES (?, ?, ?, ?, ?)`,
			a.Account, a.ID, a.Request, a.Run, now)
	}
	return was, err
}

// EndAttempt keeps the answer of a. An attempt that had nothing to change was not noted and needs none.
func (t *Tx) EndAttempt(a Attempt) error {
	_, err := t.Exec(`UPDATE attempts SET answer = ? WHERE account_id = ? AND id = ? AND run = ?`,
		a.Answer, a.Account, a.ID, a.Run)
	return err
}

// CleanAttempts removes attempts from before a time, and returns how many there were.
func (t *Tx) CleanAttempts(before int64) (int64, error) {
	return t.Exec(`DELETE FROM attempts WHERE at < ?`, before)
}
