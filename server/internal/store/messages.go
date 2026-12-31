// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"errors"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// Message is a note from the office to the people of a project.
type Message struct {
	ID      string
	Project string
	// Audience is "everyone" in the project, "role" or "people".
	Audience string
	// Role is whose people it was sent to, for the audience "role".
	Role      string
	Title     string
	Body      string
	CreatedAt int64
	CreatedBy string
	// SenderName is filled when reading.
	SenderName string
	// People counts those it is for, and Received those who have it. Names are the first few of an
	// audience of certain people. All three are filled by Messages and Message.
	People   int64
	Received int64
	Names    []string
}

// messageNames is how many names a message carries.
const messageNames = 3

const messageQuery = `SELECT m.id, COALESCE(m.project_id, ''), m.audience, COALESCE(m.role_id, ''), m.title, m.body, m.created_at, COALESCE(m.created_by, ''), COALESCE(b.name, '')
	FROM messages m LEFT JOIN accounts b ON b.id = m.created_by WHERE `

// inTeamOf is a condition on accounts a: in the team of the project of message m at a time.
const inTeamOf = `(a.status = 'active' AND EXISTS (SELECT 1 FROM grants g WHERE g.account_id = a.id AND g.project_id = m.project_id AND (g.expires_at IS NULL OR g.expires_at > ?)))`

// messageFor is a condition on messages m: for everyone, or for one person.
const messageFor = `(m.audience = 'everyone' OR EXISTS (SELECT 1 FROM message_people p WHERE p.message_id = m.id AND p.account_id = ?))`

// CreateMessage saves a message, and for an audience other than everyone the people it is for.
func (t *Tx) CreateMessage(m Message, people []string) error {
	_, err := t.Exec(`INSERT INTO messages (id, project_id, audience, role_id, title, body, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Project, m.Audience, null(m.Role), m.Title, m.Body, m.CreatedAt, null(m.CreatedBy))
	if err != nil {
		return err
	}
	for _, p := range people {
		if _, err := t.Exec(`INSERT INTO message_people (message_id, account_id) VALUES (?, ?)`, m.ID, p); err != nil {
			return err
		}
	}
	return nil
}

// Message returns one message, without looking at rights. now decides who is in the team.
func (t *Tx) Message(id string, now int64) (Message, error) {
	return oneMessage(t.messages(now, "", nil, `m.id = ?`, id))
}

// MessageIn returns one message if the scope allows it; the same rules as Messages.
func (t *Tx) MessageIn(s authz.Scope, id string, now int64) (Message, error) {
	if !s.OK() {
		return Message{}, ErrNotFound
	}
	seen, args := t.messagesSeen(s)
	near, more := t.receiversSeen(s)
	return oneMessage(t.messages(now, near, more, seen+` AND m.id = ?`, append(args, id)...))
}

func oneMessage(ms []Message, err error) (Message, error) {
	if err == nil && len(ms) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Message{}, err
	}
	return ms[0], nil
}

// Messages lists the messages the scope allows, newest first, from before the one with ID before
// (empty = from the newest). A row limit narrows them to those for everyone, those the person asking
// sent, and those to at least one of the people whose devices they see.
func (t *Tx) Messages(s authz.Scope, before string, limit int, now int64) ([]Message, error) {
	if !s.OK() || s.Project() == "" {
		return nil, authz.ErrDenied
	}
	q, args := t.messagesSeen(s)
	if before != "" {
		q += ` AND m.id < ?`
		args = append(args, before)
	}
	near, more := t.receiversSeen(s)
	return t.messages(now, near, more, q+` ORDER BY m.id DESC LIMIT ?`, append(args, limit)...)
}

// messagesSeen is a condition on messages m: those the scope allows.
func (t *Tx) messagesSeen(s authz.Scope) (string, []any) {
	q, args := `m.project_id = ?`, []any{s.Project()}
	if near, more := t.peopleLimit(s); near != "" {
		q += ` AND (m.audience = 'everyone' OR m.created_by = ? OR EXISTS (SELECT 1 FROM message_people p JOIN accounts a ON a.id = p.account_id
			WHERE p.message_id = m.id AND ` + near + `))`
		args = append(append(args, s.Who().Account), more...)
	}
	return q, args
}

// receiversSeen is a condition on messages m and accounts a: which receivers are named. It begins
// with AND, or is empty when that is everyone.
func (t *Tx) receiversSeen(s authz.Scope) (string, []any) {
	near, more := t.peopleLimit(s)
	if near == "" {
		return "", nil
	}
	return ` AND (m.created_by = ? OR ` + near + `)`, append([]any{s.Who().Account}, more...)
}

// messages reads messages and fills in the counts, and the names of the receivers that near allows.
func (t *Tx) messages(now int64, near string, nearArgs []any, rest string, args ...any) ([]Message, error) {
	out := []Message{}
	at := map[string]int{}
	err := t.Rows(messageQuery+rest, args, func(scan func(...any) error) error {
		var m Message
		err := scan(&m.ID, &m.Project, &m.Audience, &m.Role, &m.Title, &m.Body, &m.CreatedAt, &m.CreatedBy, &m.SenderName)
		at[m.ID] = len(out)
		out = append(out, m)
		return err
	})
	if err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]string, len(out))
	for i, m := range out {
		ids[i] = m.ID
	}
	in := ` IN (` + In(len(ids)) + `)`
	count := func(set func(*Message, int64), q string, args ...any) error {
		return t.Rows(q, args, func(scan func(...any) error) error {
			var id string
			var n int64
			err := scan(&id, &n)
			set(&out[at[id]], n)
			return err
		})
	}
	return out, errors.Join(
		// Everyone is the team, and whoever got the message without being in it: an administrator with a
		// device, or somebody who has left.
		count(func(m *Message, n int64) { m.People += n }, `SELECT m.id, COUNT(*) FROM messages m JOIN accounts a ON `+inTeamOf+`
			WHERE m.audience = 'everyone' AND m.id`+in+` GROUP BY m.id`, append([]any{now}, Args(ids)...)...),
		count(func(m *Message, n int64) { m.People += n }, `SELECT r.message_id, COUNT(*) FROM message_receipts r JOIN messages m ON m.id = r.message_id
			WHERE m.audience = 'everyone' AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = r.account_id AND `+inTeamOf+`) AND m.id`+in+` GROUP BY r.message_id`, append([]any{now}, Args(ids)...)...),
		count(func(m *Message, n int64) { m.People += n }, `SELECT p.message_id, COUNT(*) FROM message_people p WHERE p.message_id`+in+` GROUP BY p.message_id`, Args(ids)...),
		count(func(m *Message, n int64) { m.Received = n }, `SELECT r.message_id, COUNT(*) FROM message_receipts r WHERE r.message_id`+in+` GROUP BY r.message_id`, Args(ids)...),
		t.Rows(`SELECT x.message_id, x.name FROM (SELECT p.message_id, a.name, ROW_NUMBER() OVER (PARTITION BY p.message_id ORDER BY `+t.kind.Composed("a.name")+`, a.id) AS n
			FROM message_people p JOIN accounts a ON a.id = p.account_id JOIN messages m ON m.id = p.message_id WHERE m.audience = 'people' AND m.id`+in+near+`) x
			WHERE x.n <= ? ORDER BY x.message_id, x.n`, append(append(Args(ids), nearArgs...), messageNames), func(scan func(...any) error) error {
			var id, name string
			err := scan(&id, &name)
			m := &out[at[id]]
			m.Names = append(m.Names, name)
			return err
		}),
	)
}

// Receiver is somebody a message is for. ReceivedAt is 0 until a device of theirs has it.
type Receiver struct {
	Account    string
	Name       string
	ReceivedAt int64
	// Devices counts their connected devices: without one, nothing can arrive.
	Devices int64
}

// Receivers lists the people a message is for, by name. A row limit narrows them to those it covers,
// except for the person who sent the message.
func (t *Tx) Receivers(s authz.Scope, m Message, now int64) ([]Receiver, error) {
	who, args := `EXISTS (SELECT 1 FROM message_people p WHERE p.message_id = m.id AND p.account_id = a.id)`, []any{m.ID}
	if m.Audience == "everyone" {
		who, args = `(`+inTeamOf+` OR r.at IS NOT NULL)`, []any{m.ID, now}
	}
	if !s.OK() {
		return nil, authz.ErrDenied
	}
	near, more := t.receiversSeen(s)
	out := []Receiver{}
	err := t.Rows(`SELECT a.id, a.name, COALESCE(r.at, 0), (SELECT COUNT(*) FROM devices d WHERE d.account_id = a.id AND d.status = 'active')
		FROM messages m JOIN accounts a ON m.id = ? LEFT JOIN message_receipts r ON r.message_id = m.id AND r.account_id = a.id
		WHERE `+who+near+` ORDER BY `+t.kind.Composed("a.name")+`, a.id`, append(args, more...), func(scan func(...any) error) error {
		var r Receiver
		err := scan(&r.Account, &r.Name, &r.ReceivedAt, &r.Devices)
		out = append(out, r)
		return err
	})
	return out, err
}

// WithRole lists the people who have a role in a project now.
func (t *Tx) WithRole(project, role string, now int64) ([]string, error) {
	var out []string
	err := t.Rows(`SELECT DISTINCT g.account_id FROM grants g JOIN accounts a ON a.id = g.account_id
		WHERE g.project_id = ? AND g.role_id = ? AND (g.expires_at IS NULL OR g.expires_at > ?) AND a.status = 'active' ORDER BY g.account_id`,
		[]any{project, role, now}, func(scan func(...any) error) error {
			var id string
			err := scan(&id)
			out = append(out, id)
			return err
		})
	return out, err
}

// DeleteMessage removes a message.
func (t *Tx) DeleteMessage(id string) error {
	for _, table := range []string{"message_people", "message_receipts"} {
		if _, err := t.Exec(`DELETE FROM `+table+` WHERE message_id = ?`, id); err != nil {
			return err
		}
	}
	return t.MustChange(`DELETE FROM messages WHERE id = ?`, id)
}

// NewlyReceived lists the messages sent after a time that a device of this person has, because it has
// taken in every change up to seq, and that are not noted as received yet.
func (t *Tx) NewlyReceived(r Reach, seq, since int64) ([]string, error) {
	cond, args := r.inProjects("COALESCE(m.project_id, '')")
	args = append([]any{seq, since}, args...)
	var out []string
	err := t.Rows(`SELECT m.id FROM messages m JOIN changes c ON c.kind = 'message' AND c.object_id = m.id
		WHERE c.seq <= ? AND m.created_at > ? AND `+cond+` AND `+messageFor+`
		AND NOT EXISTS (SELECT 1 FROM message_receipts r WHERE r.message_id = m.id AND r.account_id = ?)`,
		append(args, r.Account, r.Account), func(scan func(...any) error) error {
			var id string
			err := scan(&id)
			out = append(out, id)
			return err
		})
	return out, err
}

// MessageReceived notes that a person has a message on a device. A message deleted meanwhile has no
// place for the note any more.
func (t *Tx) MessageReceived(message, account string, at int64) error {
	_, err := t.Exec(`INSERT INTO message_receipts (message_id, account_id, at) SELECT id, ?, ? FROM messages WHERE id = ? ON CONFLICT DO NOTHING`, account, at, message)
	return err
}
