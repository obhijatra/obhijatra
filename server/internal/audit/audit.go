// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package audit writes the log of sensitive actions. Every entry holds the hash of the one before.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Event is something worth recording. Details must never hold answers, passwords, codes or keys.
type Event struct {
	Action     string
	ObjectKind string
	ObjectID   string
	Project    string
	Details    map[string]any
	IP         string
}

// Append records an event in the transaction of the action it describes, so neither exists without
// the other.
func Append(t *store.Tx, at int64, who authz.Principal, e Event) error {
	seq, err := t.Next("audit")
	if err != nil {
		return err
	}
	prev := ""
	if seq > 1 {
		if err := t.Row(`SELECT hash FROM audit_log WHERE seq = ?`, []any{seq - 1}, &prev); err != nil {
			return fmt.Errorf("audit log: entry %d: %w", seq-1, err)
		}
	}
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	details, err := json.Marshal(e.Details)
	if err != nil {
		return err
	}
	actor := who.Account
	switch who.Kind {
	case "device":
		actor = who.Device
	case "apikey", "survey_app", "link":
		actor = who.Via
	}
	r := Entry{seq, at, who.Kind, actor, e.Action, e.ObjectKind, e.ObjectID, e.Project, string(details), e.IP, prev, ""}
	r.Hash = r.sum()
	_, err = t.Exec(`INSERT INTO audit_log (seq, at, actor_kind, actor_id, action, object_kind, object_id, project_id, details, ip, prev_hash, hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Seq, r.At, r.ActorKind, r.ActorID, r.Action, r.ObjectKind, r.ObjectID, r.Project, r.Details, r.IP, r.Prev, r.Hash)
	return err
}

// Entry is one line of the log.
type Entry struct {
	Seq        int64  `json:"seq"`
	At         int64  `json:"at"`
	ActorKind  string `json:"actor_kind"`
	ActorID    string `json:"actor_id"`
	Action     string `json:"action"`
	ObjectKind string `json:"object_kind"`
	ObjectID   string `json:"object_id"`
	Project    string `json:"project"`
	Details    string `json:"details"`
	IP         string `json:"ip"`
	Prev       string `json:"-"`
	Hash       string `json:"hash"`
}

func (e Entry) sum() string {
	h := sha256.New()
	for _, f := range []string{"obhijatra-audit/1", strconv.FormatInt(e.Seq, 10), strconv.FormatInt(e.At, 10), e.ActorKind,
		e.ActorID, e.Action, e.ObjectKind, e.ObjectID, e.Project, e.Details, e.IP, e.Prev} {
		// The length first, so that moving text between fields changes the hash.
		h.Write([]byte(strconv.Itoa(len(f)) + ":" + f + ";"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ErrBroken means the log was changed outside Obhijatra.
var ErrBroken = errors.New("the audit log has been changed")

// Verify reads the whole log and checks every link. It returns how many entries are sound.
func Verify(t *store.Tx) (int64, error) {
	var n int64
	prev := ""
	err := t.Rows(`SELECT seq, at, actor_kind, actor_id, action, object_kind, object_id, project_id, details, ip, prev_hash, hash
		FROM audit_log ORDER BY seq`, nil, func(scan func(...any) error) error {
		var e Entry
		if err := scan(&e.Seq, &e.At, &e.ActorKind, &e.ActorID, &e.Action, &e.ObjectKind, &e.ObjectID, &e.Project, &e.Details, &e.IP, &e.Prev, &e.Hash); err != nil {
			return err
		}
		if e.Seq != n+1 || e.Prev != prev || e.Hash != e.sum() {
			return fmt.Errorf("%w at entry %d", ErrBroken, n+1)
		}
		n, prev = n+1, e.Hash
		return nil
	})
	if err != nil {
		return n, err
	}
	var next int64
	if err := t.Row(`SELECT COALESCE(MAX(value), 0) FROM counters WHERE name = 'audit'`, nil, &next); err != nil {
		return n, err
	}
	if next != n {
		return n, fmt.Errorf("%w: %d entries are missing at the end", ErrBroken, next-n)
	}
	return n, nil
}

// Query selects entries for display.
type Query struct {
	Before  int64
	Action  string
	Actor   string
	Object  string
	Project string
	Limit   int
}

// List returns entries, newest first, with the names of the people and projects they mention.
func List(t *store.Tx, q Query) ([]Entry, map[string]string, error) {
	where, args := "1 = 1", []any{}
	add := func(cond string, v any) { where += " AND " + cond; args = append(args, v) }
	if q.Before > 0 {
		add("seq < ?", q.Before)
	}
	if q.Action != "" {
		add("action = ?", q.Action)
	}
	if q.Actor != "" {
		add("actor_id = ?", q.Actor)
	}
	if q.Object != "" {
		add("object_id = ?", q.Object)
	}
	if q.Project != "" {
		add("project_id = ?", q.Project)
	}
	args = append(args, q.Limit)
	out := []Entry{}
	ids := map[string]bool{}
	err := t.Rows(`SELECT seq, at, actor_kind, actor_id, action, object_kind, object_id, project_id, details, ip, hash
		FROM audit_log WHERE `+where+` ORDER BY seq DESC LIMIT ?`, args, func(scan func(...any) error) error {
		var e Entry
		err := scan(&e.Seq, &e.At, &e.ActorKind, &e.ActorID, &e.Action, &e.ObjectKind, &e.ObjectID, &e.Project, &e.Details, &e.IP, &e.Hash)
		out = append(out, e)
		ids[e.ActorID], ids[e.ObjectID], ids[e.Project] = true, true, true
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	names := map[string]string{}
	for v := range ids {
		if v == "" {
			continue
		}
		var n string
		err := t.Row(`SELECT name FROM accounts WHERE id = ? UNION ALL SELECT name FROM projects WHERE id = ?
			UNION ALL SELECT name FROM forms WHERE id = ? UNION ALL SELECT name FROM roles WHERE id = ?
			UNION ALL SELECT k.name || ' (' || a.name || ')' FROM api_keys k JOIN accounts a ON a.id = k.account_id WHERE k.id = ?
			UNION ALL SELECT p.name || ' (' || a.name || ')' FROM survey_apps p JOIN accounts a ON a.id = p.account_id WHERE p.id = ?
			UNION ALL SELECT name FROM public_links WHERE id = ? UNION ALL SELECT name FROM hooks WHERE id = ?`, []any{v, v, v, v, v, v, v, v}, &n)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, nil, err
		}
		names[v] = n
	}
	return out, names, nil
}
