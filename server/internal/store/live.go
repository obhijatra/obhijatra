// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// LiveSession is one event with polls, quizzes and questions (contracts/live-v1.md).
type LiveSession struct {
	ID      string
	Project string
	Name    string
	Place   string
	State   string // draft, open or ended
	Code    string
	// Passcode is encrypted; empty when there is none.
	Passcode    []byte
	Names       string // off, optional, asked or needed
	MinShown    int64
	Language    string
	Theme       string
	OpensAt     int64
	ClosesAt    int64
	Links       json.RawMessage
	Blocked     json.RawMessage
	KeepDays    int64
	Focus       string
	Notice      string
	NoticeUntil int64
	CreatedAt   int64
	CreatedBy   string
	EndedAt     int64
	// ClearedAt is when single answers were deleted, and Joined how many participants there had been.
	ClearedAt, Joined int64
	// Figures are those of LiveFigures from then on.
	Figures json.RawMessage
	// People and Interactions count those of a session in a list.
	People, Interactions int64
}

// LiveInteraction is one poll, quiz, survey, word cloud, idea board, or the questions of the audience.
type LiveInteraction struct {
	ID        string
	Session   string
	Kind      string
	Title     string
	Picture   string
	Content   json.RawMessage
	State     string // draft, live, locked or closed
	Shown     bool   // the results, to participants
	Position  int64
	Step      json.RawMessage
	StoppedAt int64
	LeftOut   json.RawMessage
	// Kept holds the totals once the single answers are deleted.
	Kept json.RawMessage
}

// LivePerson is a participant.
type LivePerson struct {
	ID      string
	Session string
	Token   string // its MAC
	Name    string
	Named   bool // has had a name, now or before
	Seq     int64
	Event   string
}

// LiveAnswer is what one participant said. Value is nil after they have taken it back.
type LiveAnswer struct {
	Interaction string
	Part        string
	Person      string
	Value       json.RawMessage
	Seq         int64
	Event       string
	Used        int64
	Right       bool
	Points      int64
}

// LiveItem is an entry that others can see, or a reply to one.
type LiveItem struct {
	ID          string
	Interaction string
	Parent      string
	Person      string // empty for a host
	Name        string // what stands beside it, if its author wanted that
	Text        string
	State       string // waiting, shown, answered, dismissed or gone
	Label       string
	Group       string
	Private     bool
	Star        bool
	Held        bool
	At          int64
	ShownAt     int64
	Seq         int64
	Event       string
	Up          int64
	Down        int64
	Reactions   map[string]int64
}

// LiveReactions are the reactions there are, which are also columns of live_items.
var LiveReactions = []string{"thumb", "heart", "laugh", "wow", "clap"}

// LiveVote is the vote and the reaction of a participant about an item.
type LiveVote struct {
	Item     string
	Person   string
	Vote     int64
	Reaction string
	Seq      int64
	Event    string
}

// LivePicture is a picture of a session.
type LivePicture struct {
	ID        string
	Session   string
	SHA       string
	Type      string
	CreatedAt int64
}

const liveSessionCols = `s.id, s.project_id, s.name, s.place, s.state, s.code, s.passcode, s.names, s.min_shown, s.language, s.theme, s.opens_at, s.closes_at,
	s.links, s.blocked, s.keep_days, s.focus, s.notice, s.notice_until, s.created_at, COALESCE(s.created_by, ''), s.ended_at, s.cleared_at, s.joined, COALESCE(CAST(s.figures AS TEXT), '')`

func scanLiveSession(scan func(...any) error, more ...any) (LiveSession, error) {
	var s LiveSession
	var links, blocked, figures string
	err := scan(append([]any{&s.ID, &s.Project, &s.Name, &s.Place, &s.State, &s.Code, &s.Passcode, &s.Names, &s.MinShown, &s.Language, &s.Theme, &s.OpensAt, &s.ClosesAt,
		&links, &blocked, &s.KeepDays, &s.Focus, &s.Notice, &s.NoticeUntil, &s.CreatedAt, &s.CreatedBy, &s.EndedAt, &s.ClearedAt, &s.Joined, &figures}, more...)...)
	s.Links, s.Blocked, s.Figures = json.RawMessage(links), json.RawMessage(blocked), json.RawMessage(figures)
	return s, err
}

// LiveSessions lists the sessions of a project, newest first, from before the one with ID before.
func (t *Tx) LiveSessions(may authz.Scope, before string, limit int) ([]LiveSession, error) {
	if !may.OK() || may.Project() == "" {
		return nil, authz.ErrDenied
	}
	q, args := `s.project_id = ?`, []any{may.Project()}
	if before != "" {
		q, args = q+` AND s.id < ?`, append(args, before)
	}
	out := []LiveSession{}
	err := t.Rows(`SELECT `+liveSessionCols+`, (SELECT COUNT(*) FROM live_people p WHERE p.session_id = s.id), (SELECT COUNT(*) FROM live_interactions i WHERE i.session_id = s.id)
		FROM live_sessions s WHERE `+q+` ORDER BY s.id DESC LIMIT ?`, append(args, limit), func(scan func(...any) error) error {
		var people, interactions int64
		s, err := scanLiveSession(scan, &people, &interactions)
		s.People, s.Interactions = people+s.Joined, interactions
		out = append(out, s)
		return err
	})
	return out, err
}

// LiveSessionCounted is LiveSession with People and Interactions.
func (t *Tx) LiveSessionCounted(id string) (LiveSession, error) {
	s, err := t.LiveSession(id)
	if err == nil {
		err = t.Row(`SELECT (SELECT COUNT(*) FROM live_people WHERE session_id = ?), (SELECT COUNT(*) FROM live_interactions WHERE session_id = ?)`, []any{id, id}, &s.People, &s.Interactions)
		s.People += s.Joined
	}
	return s, err
}

// LiveSession returns one session, without looking at rights.
func (t *Tx) LiveSession(id string) (s LiveSession, err error) {
	return t.oneLiveSession(`SELECT `+liveSessionCols+` FROM live_sessions s WHERE s.id = ?`, id)
}

// LiveSessionWithCode returns the session that has a code now, or the one that had it last.
func (t *Tx) LiveSessionWithCode(code string) (LiveSession, error) {
	return t.oneLiveSession(`SELECT `+liveSessionCols+` FROM live_sessions s JOIN projects p ON p.id = s.project_id
		WHERE s.code = ? AND s.state <> 'draft' AND p.status = 'active' AND p.deleted_at IS NULL
		ORDER BY CASE s.state WHEN 'open' THEN 0 ELSE 1 END, s.ended_at DESC, s.id DESC LIMIT 1`, code)
}

func (t *Tx) oneLiveSession(q string, args ...any) (s LiveSession, err error) {
	found := false
	err = t.Rows(q, args, func(scan func(...any) error) error {
		found = true
		s, err = scanLiveSession(scan)
		return err
	})
	if err == nil && !found {
		err = ErrNotFound
	}
	return s, err
}

// LiveProject returns the project of a session.
func (t *Tx) LiveProject(session string) (project string, err error) {
	return project, t.Row(`SELECT project_id FROM live_sessions WHERE id = ?`, []any{session}, &project)
}

// CreateLiveSession saves a new session. A code that is in use gives ErrConflict.
func (t *Tx) CreateLiveSession(s LiveSession) error {
	json := t.kind.JSONParam()
	_, err := t.Exec(`INSERT INTO live_sessions (id, project_id, name, place, state, code, passcode, names, min_shown, language, theme, opens_at, closes_at, links, blocked, keep_days, created_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, `+json+`, `+json+`, ?, ?, ?)`, s.ID, s.Project, s.Name, s.Place, s.State, s.Code, s.Passcode, s.Names, s.MinShown,
		s.Language, s.Theme, s.OpensAt, s.ClosesAt, string(s.Links), string(s.Blocked), s.KeepDays, s.CreatedAt, null(s.CreatedBy))
	return err
}

// PutLiveSession saves everything about a session that can change.
func (t *Tx) PutLiveSession(s LiveSession) error {
	json := t.kind.JSONParam()
	return t.MustChange(`UPDATE live_sessions SET name = ?, place = ?, state = ?, code = ?, passcode = ?, names = ?, min_shown = ?, language = ?, theme = ?, opens_at = ?, closes_at = ?,
		links = `+json+`, blocked = `+json+`, keep_days = ?, focus = ?, notice = ?, notice_until = ?, ended_at = ?, cleared_at = ?, joined = ?, figures = `+json+` WHERE id = ?`,
		s.Name, s.Place, s.State, s.Code, s.Passcode, s.Names, s.MinShown, s.Language, s.Theme, s.OpensAt, s.ClosesAt,
		string(s.Links), string(s.Blocked), s.KeepDays, s.Focus, s.Notice, s.NoticeUntil, s.EndedAt, s.ClearedAt, s.Joined, nullJSON(s.Figures), s.ID)
}

// LiveCodeTaken reports whether another session that has not ended has a code.
func (t *Tx) LiveCodeTaken(code, except string) (bool, error) {
	return t.exists(`SELECT 1 FROM live_sessions WHERE code = ? AND state <> 'ended' AND id <> ?`, code, except)
}

// DeleteLiveSession removes a session with everything in it.
func (t *Tx) DeleteLiveSession(id string) error {
	if err := t.deleteLiveAnswers(id, "", true); err != nil {
		return err
	}
	for _, table := range []string{"live_shares", "live_screens", "live_pictures", "live_people", "live_interactions"} {
		if _, err := t.Exec(`DELETE FROM `+table+` WHERE session_id = ?`, id); err != nil {
			return err
		}
	}
	return t.MustChange(`DELETE FROM live_sessions WHERE id = ?`, id)
}

const liveInteractionCols = `i.id, i.session_id, i.kind, i.title, i.picture, i.content, i.state, i.shown, i.position, i.step, i.stopped_at, i.left_out, i.kept`

func scanLiveInteraction(scan func(...any) error) (LiveInteraction, error) {
	var i LiveInteraction
	var content, step, left string
	var kept *string
	var shown int
	err := scan(&i.ID, &i.Session, &i.Kind, &i.Title, &i.Picture, &content, &i.State, &shown, &i.Position, &step, &i.StoppedAt, &left, &kept)
	i.Content, i.Step, i.LeftOut, i.Shown = json.RawMessage(content), json.RawMessage(step), json.RawMessage(left), shown != 0
	if kept != nil {
		i.Kept = json.RawMessage(*kept)
	}
	return i, err
}

// LiveInteractions lists the interactions of a session in their order.
func (t *Tx) LiveInteractions(session string) ([]LiveInteraction, error) {
	out := []LiveInteraction{}
	err := t.Rows(`SELECT `+liveInteractionCols+` FROM live_interactions i WHERE i.session_id = ? ORDER BY i.position, i.id`, []any{session}, func(scan func(...any) error) error {
		i, err := scanLiveInteraction(scan)
		out = append(out, i)
		return err
	})
	return out, err
}

// LiveInteraction returns one interaction of a session.
func (t *Tx) LiveInteraction(session, id string) (out LiveInteraction, err error) {
	found := false
	err = t.Rows(`SELECT `+liveInteractionCols+` FROM live_interactions i WHERE i.session_id = ? AND i.id = ?`, []any{session, id}, func(scan func(...any) error) error {
		found = true
		out, err = scanLiveInteraction(scan)
		return err
	})
	if err == nil && !found {
		err = ErrNotFound
	}
	return out, err
}

// CreateLiveInteraction saves a new interaction.
func (t *Tx) CreateLiveInteraction(i LiveInteraction) error {
	json := t.kind.JSONParam()
	_, err := t.Exec(`INSERT INTO live_interactions (id, session_id, kind, title, picture, content, state, shown, position, step, left_out)
		VALUES (?, ?, ?, ?, ?, `+json+`, ?, ?, ?, `+json+`, `+json+`)`, i.ID, i.Session, i.Kind, i.Title, i.Picture, string(i.Content), i.State, flag(i.Shown), i.Position, string(i.Step), string(i.LeftOut))
	return err
}

// PutLiveInteraction saves everything about an interaction except its kind.
func (t *Tx) PutLiveInteraction(i LiveInteraction) error {
	json := t.kind.JSONParam()
	var kept any
	if i.Kept != nil {
		kept = string(i.Kept)
	}
	return t.MustChange(`UPDATE live_interactions SET title = ?, picture = ?, content = `+json+`, state = ?, shown = ?, position = ?, step = `+json+`, stopped_at = ?, left_out = `+json+`, kept = `+json+`
		WHERE id = ?`, i.Title, i.Picture, string(i.Content), i.State, flag(i.Shown), i.Position, string(i.Step), i.StoppedAt, string(i.LeftOut), kept, i.ID)
}

// DeleteLiveInteraction removes an interaction with its answers.
func (t *Tx) DeleteLiveInteraction(session, id string) error {
	if err := t.deleteLiveAnswers(session, id, true); err != nil {
		return err
	}
	return t.MustChange(`DELETE FROM live_interactions WHERE session_id = ? AND id = ?`, session, id)
}

// ClearLiveAnswers deletes what participants gave to one interaction, or with an empty interaction to all
// of a session.
func (t *Tx) ClearLiveAnswers(session, interaction string) error {
	return t.deleteLiveAnswers(session, interaction, false)
}

func (t *Tx) deleteLiveAnswers(session, interaction string, forGood bool) error {
	of, args := `interaction_id IN (SELECT id FROM live_interactions WHERE session_id = ?)`, []any{session}
	if interaction != "" {
		of, args = `interaction_id IN (SELECT id FROM live_interactions WHERE session_id = ? AND id = ?)`, []any{session, interaction}
	}
	// What a page sends again after the answers were cleared must not come back, so what was sent stays known.
	answers := `UPDATE live_answers SET value = NULL, used = 0, is_right = 0, points = 0 WHERE value IS NOT NULL AND ` + of
	if forGood {
		answers = `DELETE FROM live_answers WHERE ` + of
	}
	for _, q := range []string{
		answers,
		`DELETE FROM live_votes WHERE item_id IN (SELECT id FROM live_items WHERE ` + of + `)`,
	} {
		if _, err := t.Exec(q, args...); err != nil {
			return err
		}
	}
	if !forGood {
		_, err := t.Exec(`UPDATE live_items SET state = 'gone', text = '', name = '', label = '', in_group = '' WHERE state <> 'gone' AND `+of, args...)
		return err
	}
	for _, which := range []string{` AND parent_id IS NOT NULL`, ``} {
		if _, err := t.Exec(`DELETE FROM live_items WHERE `+of+which, args...); err != nil {
			return err
		}
	}
	return nil
}

// LiveFigures says in numbers what the participants of a session have done. Active are those who have answered,
// written or voted, and Entries are texts and ideas. What was removed does not count.
type LiveFigures struct {
	Joined    int64 `json:"joined"`
	Active    int64 `json:"active"`
	Answers   int64 `json:"answers"`
	Entries   int64 `json:"entries"`
	Questions int64 `json:"questions"`
	Replies   int64 `json:"replies"`
	Votes     int64 `json:"votes"`
	Reactions int64 `json:"reactions"`
}

// LiveFigures counts what is still there of a session.
func (t *Tx) LiveFigures(session string) (f LiveFigures, err error) {
	return f, errors.Join(
		t.Row(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN EXISTS (SELECT 1 FROM live_answers a WHERE a.person_id = p.id AND a.value IS NOT NULL)
			OR EXISTS (SELECT 1 FROM live_items m WHERE m.person_id = p.id AND m.state <> 'gone')
			OR EXISTS (SELECT 1 FROM live_votes v WHERE v.person_id = p.id AND (v.vote <> 0 OR v.reaction <> '')) THEN 1 ELSE 0 END), 0)
			FROM live_people p WHERE p.session_id = ?`, []any{session}, &f.Joined, &f.Active),
		t.Row(`SELECT COUNT(*) FROM live_answers a JOIN live_interactions i ON i.id = a.interaction_id WHERE i.session_id = ? AND a.value IS NOT NULL`, []any{session}, &f.Answers),
		t.Row(`SELECT COALESCE(SUM(CASE WHEN m.parent_id IS NULL AND i.kind <> 'questions' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN m.parent_id IS NULL AND i.kind = 'questions' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN m.parent_id IS NOT NULL AND m.person_id IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(m.up + m.down), 0), COALESCE(SUM(m.thumb + m.heart + m.laugh + m.wow + m.clap), 0)
			FROM live_items m JOIN live_interactions i ON i.id = m.interaction_id WHERE i.session_id = ? AND m.state <> 'gone'`, []any{session}, &f.Entries, &f.Questions, &f.Replies, &f.Votes, &f.Reactions))
}

// ForgetLivePeople deletes all single answers, entries and participants of a session. Its totals must have
// been kept before.
func (t *Tx) ForgetLivePeople(session string) error {
	if err := t.deleteLiveAnswers(session, "", true); err != nil {
		return err
	}
	_, err := t.Exec(`DELETE FROM live_people WHERE session_id = ?`, session)
	return err
}

// attended is true for a session s that anybody has joined, also when they are deleted by now.
const attended = `(s.joined > 0 OR EXISTS (SELECT 1 FROM live_people p WHERE p.session_id = s.id))`

// SessionsSince returns how many live sessions people may have answered in at a time or after it, in every project. No
// answer says when it was given, except those that others can read; so a session counts that was made or has ended since
// then, or is open.
func (t *Tx) SessionsSince(at int64) (n int, err error) {
	return n, t.Row(`SELECT COUNT(*) FROM live_sessions s WHERE (s.created_at >= ? OR s.ended_at >= ? OR s.state = 'open') AND `+attended, []any{at, at}, &n)
}

// LiveSessionsToEnd lists open sessions whose time was over before now.
func (t *Tx) LiveSessionsToEnd(now int64) ([]string, error) {
	return t.liveIDs(`SELECT id FROM live_sessions WHERE state = 'open' AND closes_at > 0 AND closes_at <= ? ORDER BY id`, now)
}

// LiveSessionsToClear lists sessions whose single answers have been kept long enough.
func (t *Tx) LiveSessionsToClear(now int64) ([]string, error) {
	return t.liveIDs(`SELECT id FROM live_sessions WHERE state = 'ended' AND cleared_at = 0 AND ended_at + keep_days * 86400000 <= ? ORDER BY id`, now)
}

func (t *Tx) liveIDs(q string, args ...any) ([]string, error) {
	var out []string
	err := t.Rows(q, args, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

const livePersonCols = `p.id, p.session_id, p.token, p.name, p.named, p.seq, p.event`

// LivePeople lists the participants of a session.
func (t *Tx) LivePeople(session string) ([]LivePerson, error) {
	out := []LivePerson{}
	err := t.Rows(`SELECT `+livePersonCols+` FROM live_people p WHERE p.session_id = ? ORDER BY p.id`, []any{session}, func(scan func(...any) error) error {
		var p LivePerson
		err := scan(&p.ID, &p.Session, &p.Token, &p.Name, &p.Named, &p.Seq, &p.Event)
		out = append(out, p)
		return err
	})
	return out, err
}

// CreateLivePerson saves a participant. It reports false when one with this token is there already.
func (t *Tx) CreateLivePerson(p LivePerson) (bool, error) {
	n, err := t.Exec(`INSERT INTO live_people (id, session_id, token, name, named) VALUES (?, ?, ?, ?, ?) ON CONFLICT (session_id, token) DO NOTHING`, p.ID, p.Session, p.Token, p.Name, flag(p.Name != ""))
	return n > 0, err
}

// after is true when the row to insert is newer than the one that is there.
func after(table string) string {
	return fmt.Sprintf(`(%[1]s.seq < excluded.seq OR (%[1]s.seq = excluded.seq AND %[1]s.event < excluded.event))`, table)
}

// NameLivePerson gives a participant another name, if this event is newer than the last one.
func (t *Tx) NameLivePerson(p LivePerson) (bool, error) {
	n, err := t.Exec(`UPDATE live_people SET name = ?, named = CASE WHEN named = 1 THEN 1 ELSE ? END, seq = ?, event = ? WHERE id = ? AND (seq < ? OR (seq = ? AND event < ?))`, p.Name, flag(p.Name != ""), p.Seq, p.Event, p.ID, p.Seq, p.Seq, p.Event)
	return n > 0, err
}

// UnnameLivePerson takes the name of a participant away, whatever they send later under a lower number.
func (t *Tx) UnnameLivePerson(id string) error {
	if err := t.MustChange(`UPDATE live_people SET name = '' WHERE id = ?`, id); err != nil {
		return err
	}
	return t.NameLiveItems(id, "", nil)
}

// UnnameLivePeople takes the names of all participants of a session away.
func (t *Tx) UnnameLivePeople(session string) error {
	if _, err := t.Exec(`UPDATE live_items SET name = '' WHERE name <> '' AND interaction_id IN (SELECT id FROM live_interactions WHERE session_id = ?)`, session); err != nil {
		return err
	}
	_, err := t.Exec(`UPDATE live_people SET name = '' WHERE session_id = ? AND name <> ''`, session)
	return err
}

// NameLiveItems puts another name beside what a participant has written with one. In the interactions keep an
// entry that others can see keeps the name it has, unless the new one is empty.
func (t *Tx) NameLiveItems(person, name string, keep []string) error {
	q, args := `UPDATE live_items SET name = ? WHERE person_id = ? AND name <> ''`, []any{name, person}
	if name != "" && len(keep) > 0 {
		q, args = q+` AND (state NOT IN ('shown', 'answered') OR interaction_id NOT IN (`+In(len(keep))+`))`, append(args, Args(keep)...)
	}
	_, err := t.Exec(q, args...)
	return err
}

// IdleLivePeople lists the participants of a session who have given nothing yet.
func (t *Tx) IdleLivePeople(session string) ([]string, error) {
	return t.liveIDs(`SELECT p.id FROM live_people p WHERE p.session_id = ? AND NOT EXISTS (SELECT 1 FROM live_answers a WHERE a.person_id = p.id)
		AND NOT EXISTS (SELECT 1 FROM live_items m WHERE m.person_id = p.id) AND NOT EXISTS (SELECT 1 FROM live_votes v WHERE v.person_id = p.id) ORDER BY p.id`, session)
}

// DeleteLivePerson removes a participant who has given nothing.
func (t *Tx) DeleteLivePerson(id string) error {
	return t.MustChange(`DELETE FROM live_people WHERE id = ?`, id)
}

// LivePersonWith returns the participant with a token.
func (t *Tx) LivePersonWith(session, token string) (p LivePerson, err error) {
	return p, t.Row(`SELECT `+livePersonCols+` FROM live_people p WHERE p.session_id = ? AND p.token = ?`, []any{session, token}, &p.ID, &p.Session, &p.Token, &p.Name, &p.Named, &p.Seq, &p.Event)
}

// LiveNameOf returns the name of a participant, and the event with which they last gave one. A host may have taken it
// away since.
func (t *Tx) LiveNameOf(person string) (name, event string, err error) {
	return name, event, t.Row(`SELECT name, event FROM live_people WHERE id = ?`, []any{person}, &name, &event)
}

// PutLiveAnswer saves an answer if it is newer than the one that is there, and reports whether it did.
func (t *Tx) PutLiveAnswer(a LiveAnswer) (bool, error) {
	n, err := t.Exec(`INSERT INTO live_answers (interaction_id, part, person_id, value, seq, event, used, is_right, points) VALUES (?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?)
		ON CONFLICT (interaction_id, part, person_id) DO UPDATE SET value = excluded.value, seq = excluded.seq, event = excluded.event, used = excluded.used,
		is_right = excluded.is_right, points = excluded.points WHERE `+after("live_answers"),
		a.Interaction, a.Part, a.Person, nullJSON(a.Value), a.Seq, a.Event, a.Used, flag(a.Right), a.Points)
	return n > 0, err
}

func nullJSON(v json.RawMessage) any {
	if len(v) == 0 {
		return nil
	}
	return string(v)
}

const liveAnswerCols = `a.interaction_id, a.part, a.person_id, a.value, a.seq, a.event, a.used, a.is_right, a.points`

func (t *Tx) liveAnswers(where string, args ...any) ([]LiveAnswer, error) {
	out := []LiveAnswer{}
	err := t.Rows(`SELECT `+liveAnswerCols+` FROM live_answers a `+where, args, func(scan func(...any) error) error {
		var a LiveAnswer
		var value *string
		var right int
		err := scan(&a.Interaction, &a.Part, &a.Person, &value, &a.Seq, &a.Event, &a.Used, &right, &a.Points)
		if value != nil {
			a.Value = json.RawMessage(*value)
		}
		a.Right = right != 0
		out = append(out, a)
		return err
	})
	return out, err
}

// LiveAnswerOf returns the answer of one participant, or ErrNotFound.
func (t *Tx) LiveAnswerOf(interaction, part, person string) (LiveAnswer, error) {
	as, err := t.liveAnswers(`WHERE a.interaction_id = ? AND a.part = ? AND a.person_id = ?`, interaction, part, person)
	if err == nil && len(as) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return LiveAnswer{}, err
	}
	return as[0], nil
}

// LiveAnswers lists the answers to an interaction, or to one question of a quiz. Those that were taken back
// are left out.
func (t *Tx) LiveAnswers(interaction, part string) ([]LiveAnswer, error) {
	return t.liveAnswers(`WHERE a.interaction_id = ? AND a.part = ? AND a.value IS NOT NULL ORDER BY a.person_id`, interaction, part)
}

// LiveAnswersOf lists what one participant has answered.
func (t *Tx) LiveAnswersOf(person string) ([]LiveAnswer, error) {
	return t.liveAnswers(`WHERE a.person_id = ? AND a.value IS NOT NULL ORDER BY a.interaction_id, a.part`, person)
}

// HasLiveAnswers reports whether anybody has given something to an interaction.
func (t *Tx) HasLiveAnswers(interaction string) (bool, error) {
	yes, err := t.exists(`SELECT 1 FROM live_answers WHERE interaction_id = ? AND value IS NOT NULL`, interaction)
	if yes || err != nil {
		return yes, err
	}
	return t.exists(`SELECT 1 FROM live_items WHERE interaction_id = ? AND state <> 'gone' AND person_id IS NOT NULL`, interaction)
}

// LiveStanding is what one participant has reached in a quiz.
type LiveStanding struct {
	Person   string
	Points   int64
	Right    int64
	Answered int64
	// Used is the time for the right answers, which decides between equal points.
	Used int64
}

// LiveStandings adds up the questions of a quiz, best first. Those with equal points and time share a place, and stand
// there in another order in each quiz: in the same one, somebody without a name could be found again in the next quiz.
func (t *Tx) LiveStandings(interaction string, parts []string) ([]LiveStanding, error) {
	out := []LiveStanding{}
	if len(parts) == 0 {
		return out, nil
	}
	err := t.Rows(`SELECT person_id, SUM(points), SUM(is_right), COUNT(*), SUM(is_right * used) FROM live_answers
		WHERE interaction_id = ? AND value IS NOT NULL AND part IN (`+In(len(parts))+`) GROUP BY person_id`,
		append([]any{interaction}, Args(parts)...), func(scan func(...any) error) error {
			var s LiveStanding
			err := scan(&s.Person, &s.Points, &s.Right, &s.Answered, &s.Used)
			out = append(out, s)
			return err
		})
	spot := make(map[string][]byte, len(out))
	for _, s := range out {
		sum := sha256.Sum256([]byte(interaction + s.Person))
		spot[s.Person] = sum[:]
	}
	slices.SortFunc(out, func(a, b LiveStanding) int {
		return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(a.Used, b.Used), bytes.Compare(spot[a.Person], spot[b.Person]))
	})
	return out, err
}

const liveItemCols = `m.id, m.interaction_id, COALESCE(m.parent_id, ''), COALESCE(m.person_id, ''), m.name, m.text, m.state, m.label, m.in_group, m.private, m.star, m.held,
	m.at, m.shown_at, m.seq, m.event, m.up, m.down, m.thumb, m.heart, m.laugh, m.wow, m.clap`

func (t *Tx) liveItems(where string, args ...any) ([]LiveItem, error) {
	out := []LiveItem{}
	err := t.Rows(`SELECT `+liveItemCols+` FROM live_items m `+where, args, func(scan func(...any) error) error {
		var m LiveItem
		var private, star, held int
		n := make([]int64, len(LiveReactions))
		err := scan(&m.ID, &m.Interaction, &m.Parent, &m.Person, &m.Name, &m.Text, &m.State, &m.Label, &m.Group, &private, &star, &held,
			&m.At, &m.ShownAt, &m.Seq, &m.Event, &m.Up, &m.Down, &n[0], &n[1], &n[2], &n[3], &n[4])
		m.Private, m.Star, m.Held = private != 0, star != 0, held != 0
		m.Reactions = map[string]int64{}
		for i, r := range LiveReactions {
			if n[i] > 0 {
				m.Reactions[r] = n[i]
			}
		}
		out = append(out, m)
		return err
	})
	return out, err
}

// LiveItemQuery says which entries of an interaction to list, and in which order.
type LiveItemQuery struct {
	Interaction string
	States      []string
	// Group and Label are what a host has sorted it into, or its writer: one of them, or empty for all.
	Group, Label string
	Star         bool
	// Replies also finds entries in any other state, except gone, with a reply in one of these.
	Replies bool
	// Sort is new, old or liked. Answered questions come after all others.
	Sort          string
	Limit, Offset int
}

// LiveItems lists entries, without the replies to them.
func (t *Tx) LiveItems(q LiveItemQuery) ([]LiveItem, error) {
	in := `state IN (` + In(len(q.States)) + `)`
	where, args := `WHERE m.interaction_id = ? AND m.parent_id IS NULL AND `, append([]any{q.Interaction}, Args(q.States)...)
	if q.Replies {
		where += `(m.` + in + ` OR m.state <> 'gone' AND EXISTS (SELECT 1 FROM live_items r WHERE r.parent_id = m.id AND r.` + in + `))`
		args = append(args, Args(q.States)...)
	} else {
		where += `m.` + in
	}
	if q.Group != "" {
		where, args = where+` AND m.in_group = ?`, append(args, q.Group)
	}
	if q.Label != "" {
		where, args = where+` AND m.label = ?`, append(args, q.Label)
	}
	if q.Star {
		where += ` AND m.star = 1`
	}
	order := map[string]string{
		"new":   `m.at DESC, m.id DESC`,
		"old":   `m.at, m.id`,
		"liked": `m.up - m.down + m.thumb + m.heart + m.laugh + m.wow + m.clap DESC, m.at, m.id`,
	}[cmp.Or(q.Sort, "new")]
	if order == "" {
		return nil, fmt.Errorf("no order %q", q.Sort)
	}
	return t.liveItems(where+` ORDER BY CASE m.state WHEN 'answered' THEN 1 ELSE 0 END, `+order+` LIMIT ? OFFSET ?`, append(args, q.Limit, q.Offset)...)
}

// LiveReplies lists the replies to some entries, oldest first.
func (t *Tx) LiveReplies(items []string) ([]LiveItem, error) {
	if len(items) == 0 {
		return nil, nil
	}
	return t.liveItems(`WHERE m.parent_id IN (`+In(len(items))+`) AND m.state <> 'gone' ORDER BY m.at, m.id`, Args(items)...)
}

// LiveItem returns one entry or reply of a session, also one that is gone.
func (t *Tx) LiveItem(session, id string) (LiveItem, error) {
	ms, err := t.liveItems(`JOIN live_interactions i ON i.id = m.interaction_id WHERE i.session_id = ? AND m.id = ?`, session, id)
	if err == nil && len(ms) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return LiveItem{}, err
	}
	return ms[0], nil
}

// LiveItemsOf lists what one participant has written, newest first.
func (t *Tx) LiveItemsOf(person string) ([]LiveItem, error) {
	return t.liveItems(`WHERE m.person_id = ? AND m.state <> 'gone' ORDER BY m.at DESC, m.id DESC`, person)
}

// CountLiveItems returns how many entries an interaction has now, and how many it ever had, without replies.
func (t *Tx) CountLiveItems(interaction string) (now, ever int64, err error) {
	return now, ever, t.Row(`SELECT COALESCE(SUM(CASE WHEN state <> 'gone' THEN 1 ELSE 0 END), 0), COUNT(*) FROM live_items
		WHERE interaction_id = ? AND parent_id IS NULL`, []any{interaction}, &now, &ever)
}

// CountLiveItemsOf is CountLiveItems for what one participant wrote.
func (t *Tx) CountLiveItemsOf(interaction, person string) (now, ever int64, err error) {
	return now, ever, t.Row(`SELECT COALESCE(SUM(CASE WHEN state <> 'gone' THEN 1 ELSE 0 END), 0), COUNT(*) FROM live_items
		WHERE person_id = ? AND interaction_id = ? AND parent_id IS NULL`, []any{person, interaction}, &now, &ever)
}

// CountLiveReplies returns how many replies one participant has written in an interaction.
func (t *Tx) CountLiveReplies(interaction, person string) (n int64, err error) {
	return n, t.Row(`SELECT COUNT(*) FROM live_items WHERE interaction_id = ? AND person_id = ? AND parent_id IS NOT NULL`, []any{interaction, person}, &n)
}

// LiveItemTotals are the counts for an interaction whose answers are entries.
type LiveItemTotals struct{ People, Shown, Waiting, Dismissed int64 }

// LiveItemTotals counts the entries of an interaction. Waiting includes replies.
func (t *Tx) LiveItemTotals(interaction string) (n LiveItemTotals, err error) {
	return n, t.Row(`SELECT COUNT(DISTINCT CASE WHEN parent_id IS NULL THEN person_id END),
		COALESCE(SUM(CASE WHEN parent_id IS NULL AND state IN ('shown', 'answered') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN state = 'waiting' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN parent_id IS NULL AND state = 'dismissed' THEN 1 ELSE 0 END), 0)
		FROM live_items WHERE interaction_id = ? AND state <> 'gone'`, []any{interaction}, &n.People, &n.Shown, &n.Waiting, &n.Dismissed)
}

// CreateLiveItem saves an entry or a reply. It reports false when one with this ID is there already.
func (t *Tx) CreateLiveItem(m LiveItem) (bool, error) {
	n, err := t.Exec(`INSERT INTO live_items (id, interaction_id, parent_id, person_id, text, state, label, in_group, name, private, held, at, shown_at, seq, event)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`, m.ID, m.Interaction, null(m.Parent), null(m.Person), m.Text, m.State, m.Label, m.Group,
		m.Name, flag(m.Private), flag(m.Held), m.At, m.ShownAt, m.Seq, m.Event)
	return n > 0, err
}

// PutLiveItem saves what can change about an entry, except its votes.
func (t *Tx) PutLiveItem(m LiveItem) error {
	return t.MustChange(`UPDATE live_items SET name = ?, text = ?, state = ?, label = ?, in_group = ?, star = ?, held = ?, shown_at = ?, seq = ?, event = ? WHERE id = ?`,
		m.Name, m.Text, m.State, m.Label, m.Group, flag(m.Star), flag(m.Held), m.ShownAt, m.Seq, m.Event, m.ID)
}

// DropLiveReplies removes the replies to an entry that is removed.
func (t *Tx) DropLiveReplies(item string) error {
	_, err := t.Exec(`UPDATE live_items SET state = 'gone', text = '', name = '' WHERE parent_id = ? AND state <> 'gone'`, item)
	return err
}

// PutLiveVote saves a vote or a reaction if it is newer than the one that is there, moves the sums along, and
// reports whether it did.
func (t *Tx) PutLiveVote(v LiveVote) (bool, error) {
	var was LiveVote
	err := t.Row(`SELECT vote, reaction FROM live_votes WHERE item_id = ? AND person_id = ?`, []any{v.Item, v.Person}, &was.Vote, &was.Reaction)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	n, err := t.Exec(`INSERT INTO live_votes (item_id, person_id, vote, reaction, seq, event) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (item_id, person_id) DO UPDATE SET vote = excluded.vote, reaction = excluded.reaction, seq = excluded.seq, event = excluded.event WHERE `+after("live_votes"),
		v.Item, v.Person, v.Vote, v.Reaction, v.Seq, v.Event)
	if err != nil || n == 0 {
		return false, err
	}
	move := map[string]int64{}
	count := func(v LiveVote, by int64) {
		switch {
		case v.Vote > 0:
			move["up"] += by
		case v.Vote < 0:
			move["down"] += by
		}
		if v.Reaction != "" {
			move[v.Reaction] += by
		}
	}
	count(was, -1)
	count(v, 1)
	for _, column := range append([]string{"up", "down"}, LiveReactions...) {
		if by := move[column]; by != 0 {
			if _, err := t.Exec(`UPDATE live_items SET `+column+` = `+column+` + ? WHERE id = ?`, by, v.Item); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

// LiveVoteOf returns the event that made the vote of a participant about an item, or ErrNotFound.
func (t *Tx) LiveVoteOf(item, person string) (v LiveVote, err error) {
	v = LiveVote{Item: item, Person: person}
	return v, t.Row(`SELECT vote, reaction, seq, event FROM live_votes WHERE item_id = ? AND person_id = ?`, []any{item, person}, &v.Vote, &v.Reaction, &v.Seq, &v.Event)
}

// LiveVotesOf lists the votes and reactions of one participant.
func (t *Tx) LiveVotesOf(person string) ([]LiveVote, error) {
	out := []LiveVote{}
	err := t.Rows(`SELECT item_id, vote, reaction FROM live_votes WHERE person_id = ? AND (vote <> 0 OR reaction <> '') ORDER BY item_id`, []any{person}, func(scan func(...any) error) error {
		v := LiveVote{Person: person}
		err := scan(&v.Item, &v.Vote, &v.Reaction)
		out = append(out, v)
		return err
	})
	return out, err
}

// LiveScreens lists the tokens of the pages for the wall of a session.
func (t *Tx) LiveScreens(session string) ([]string, error) {
	return t.liveIDs(`SELECT token FROM live_screens WHERE session_id = ? ORDER BY token`, session)
}

// CreateLiveScreen saves the token of a page for the wall.
func (t *Tx) CreateLiveScreen(token, session string, at int64) error {
	_, err := t.Exec(`INSERT INTO live_screens (token, session_id, created_at) VALUES (?, ?, ?)`, token, session, at)
	return err
}

// LiveShare lets whoever has it read results. Token is only the MAC of what stands in the link, and Polls is
// empty for all of them.
type LiveShare struct {
	ID        string   `json:"id"`
	Session   string   `json:"-"`
	Token     string   `json:"-"`
	Polls     []string `json:"polls"`
	CreatedAt int64    `json:"created_at"`
	EndsAt    int64    `json:"ends_at"`
}

// LiveShares lists the links of a session that still work, the newest first.
func (t *Tx) LiveShares(session string, now int64) ([]LiveShare, error) {
	out := []LiveShare{}
	err := t.Rows(`SELECT id, session_id, token, polls, created_at, ends_at FROM live_shares WHERE session_id = ? AND ends_at > ? ORDER BY created_at DESC, id`, []any{session, now}, func(scan func(...any) error) error {
		var l LiveShare
		var polls string
		if err := scan(&l.ID, &l.Session, &l.Token, &polls, &l.CreatedAt, &l.EndsAt); err != nil {
			return err
		}
		out = append(out, l)
		return json.Unmarshal([]byte(polls), &out[len(out)-1].Polls)
	})
	return out, err
}

// CreateLiveShare saves a link.
func (t *Tx) CreateLiveShare(l LiveShare) error {
	_, err := t.Exec(`INSERT INTO live_shares (id, session_id, token, polls, created_at, ends_at) VALUES (?, ?, ?, `+t.kind.JSONParam()+`, ?, ?)`, l.ID, l.Session, l.Token, JSON(l.Polls), l.CreatedAt, l.EndsAt)
	return err
}

// DeleteLiveShare ends a link of a session.
func (t *Tx) DeleteLiveShare(session, id string) error {
	return t.MustChange(`DELETE FROM live_shares WHERE session_id = ? AND id = ?`, session, id)
}

// LiveSharesOver reports whether there are links that have ended.
func (t *Tx) LiveSharesOver(now int64) (bool, error) {
	return t.exists(`SELECT 1 FROM live_shares WHERE ends_at <= ?`, now)
}

// DeleteLiveSharesOver forgets the links that have ended.
func (t *Tx) DeleteLiveSharesOver(now int64) error {
	_, err := t.Exec(`DELETE FROM live_shares WHERE ends_at <= ?`, now)
	return err
}

// CreateLivePicture notes a picture of a session. Its content must be stored already.
func (t *Tx) CreateLivePicture(p LivePicture) error {
	_, err := t.Exec(`INSERT INTO live_pictures (id, session_id, sha256, type, created_at) VALUES (?, ?, ?, ?, ?)`, p.ID, p.Session, p.SHA, p.Type, p.CreatedAt)
	return err
}

// LivePictures lists the pictures of a session.
func (t *Tx) LivePictures(session string) ([]LivePicture, error) {
	return t.livePictures(`session_id = ? ORDER BY id`, session)
}

// LivePicture returns one picture, unless its session is a draft or its project is not in use.
func (t *Tx) LivePicture(id string) (LivePicture, error) {
	ps, err := t.livePictures(`id = ?`, id)
	if err == nil && len(ps) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return LivePicture{}, err
	}
	return ps[0], nil
}

func (t *Tx) livePictures(where string, args ...any) ([]LivePicture, error) {
	var out []LivePicture
	err := t.Rows(`SELECT id, session_id, sha256, type, created_at FROM live_pictures WHERE `+where, args, func(scan func(...any) error) error {
		var p LivePicture
		err := scan(&p.ID, &p.Session, &p.SHA, &p.Type, &p.CreatedAt)
		out = append(out, p)
		return err
	})
	return out, err
}
