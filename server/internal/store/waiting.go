// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "github.com/obhijatra/obhijatra/server/internal/authz"

// FormWaiting says how many records of a form need a decision: those put aside, and those that two
// people changed without knowing of each other.
type FormWaiting struct {
	ID, Name         string
	Aside, Conflicts int64
}

// RecordsWaiting finds the forms of a project with records that need a decision, as far as every one of
// the given permission checks allows seeing them.
func (t *Tx) RecordsWaiting(project string, may ...authz.Scope) ([]FormWaiting, error) {
	seen, args := t.kind.visible(may)
	count := `(SELECT COUNT(*) FROM submissions s WHERE s.form_id = f.id AND s.deleted_at IS NULL AND ` + seen + ` AND `
	out := []FormWaiting{}
	err := t.Rows(`SELECT * FROM (SELECT f.id, f.name, `+count+`s.quarantine IS NOT NULL) AS aside, `+count+`s.quarantine IS NULL AND s.conflict = 1) AS conflicts
		FROM forms f WHERE f.project_id = ? AND f.current_version_id IS NOT NULL AND `+liveForm+`) x WHERE aside + conflicts > 0 ORDER BY `+t.kind.Composed("x.name")+`, x.id`,
		append(append(append([]any(nil), args...), args...), project), func(scan func(...any) error) error {
			var f FormWaiting
			err := scan(&f.ID, &f.Name, &f.Aside, &f.Conflicts)
			out = append(out, f)
			return err
		})
	return out, err
}

// ListWaiting says how much in a list needs a decision.
type ListWaiting struct {
	ID, Title string
	Count     int64
}

// ListsWaiting finds the lists of a project with rows in conflict or with changes that waited too long.
func (t *Tx) ListsWaiting(project string, now int64) ([]ListWaiting, error) {
	out := []ListWaiting{}
	err := t.Rows(`SELECT * FROM (SELECT l.id, l.title, (SELECT COUNT(*) FROM entities e WHERE e.list_id = l.id AND e.conflict = 1 AND e.deleted_at IS NULL)
			+ (SELECT COUNT(*) FROM entity_changes h WHERE h.list_id = l.id AND `+heldShown+` AND `+heldUntil+` <= ?) AS n
		FROM lists l WHERE l.project_id = ? AND l.deleted_at IS NULL) x WHERE n > 0 ORDER BY `+t.kind.Composed("x.title")+`, x.id`,
		[]any{now, project}, func(scan func(...any) error) error {
			var l ListWaiting
			err := scan(&l.ID, &l.Title, &l.Count)
			out = append(out, l)
			return err
		})
	return out, err
}
