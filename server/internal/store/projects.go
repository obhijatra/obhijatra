// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
)

// Project holds forms, lists, data and the people working on them.
type Project struct {
	ID          string
	Name        string
	Description string
	Colour      string
	Status      string
	Settings    json.RawMessage
	CreatedAt   int64
	CreatedBy   string
	// Counts, filled only by CountProjects.
	Forms       int64
	Submissions int64
	LastAt      int64
}

// CreateProject adds a project.
func (t *Tx) CreateProject(p Project) error {
	if len(p.Settings) == 0 {
		p.Settings = json.RawMessage(`{}`)
	}
	_, err := t.Exec(`INSERT INTO projects (id, name, description, colour, settings, created_at, created_by)
		VALUES (?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?)`, p.ID, p.Name, p.Description, p.Colour, string(p.Settings), p.CreatedAt, null(p.CreatedBy))
	return err
}

const projectCols = `p.id, p.name, p.description, p.colour, p.status, p.settings, p.created_at, COALESCE(p.created_by, '')`

func scanProject(scan func(...any) error) (Project, error) {
	var p Project
	var settings string
	err := scan(&p.ID, &p.Name, &p.Description, &p.Colour, &p.Status, &settings, &p.CreatedAt, &p.CreatedBy)
	p.Settings = json.RawMessage(settings)
	return p, wrap(err)
}

// Projects lists the projects with the given IDs, or all of them, without their counts.
func (t *Tx) Projects(ids []string, all bool) ([]Project, error) {
	out := []Project{}
	q, args := `SELECT `+projectCols+` FROM projects p WHERE p.deleted_at IS NULL`, []any(nil)
	if !all {
		if len(ids) == 0 {
			return out, nil
		}
		q += ` AND p.id IN (` + In(len(ids)) + `)`
		args = Args(ids)
	}
	err := t.Rows(q+` ORDER BY p.status, `+t.kind.Composed("p.name")+`, p.id`, args, func(scan func(...any) error) error {
		p, err := scanProject(scan)
		out = append(out, p)
		return err
	})
	return out, err
}

// Project returns one project, without its counts. Every request in a project asks for it, so it
// reads nothing but that one row.
func (t *Tx) Project(id string) (Project, error) {
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT `+projectCols+` FROM projects p WHERE p.id = ? AND p.deleted_at IS NULL`), id)
	return scanProject(row.Scan)
}

// CountProjects fills in the counts of the given projects. The time it takes grows with the number
// of records, so call it only where people see the counts.
func (t *Tx) CountProjects(ps []Project) error {
	if len(ps) == 0 {
		return nil
	}
	at, ids := map[string]*Project{}, make([]any, len(ps))
	for i := range ps {
		at[ps[i].ID], ids[i] = &ps[i], ps[i].ID
	}
	err := t.Rows(`SELECT project_id, COUNT(*) FROM forms WHERE deleted_at IS NULL AND project_id IN (`+In(len(ids))+`) GROUP BY project_id`,
		ids, func(scan func(...any) error) error {
			var id string
			var forms int64
			err := scan(&id, &forms)
			if p := at[id]; p != nil {
				p.Forms = forms
			}
			return err
		})
	if err != nil {
		return err
	}
	return t.Rows(`SELECT f.project_id, COUNT(*), MAX(s.received_at) FROM forms f JOIN submissions s ON s.form_id = f.id
		WHERE f.deleted_at IS NULL AND `+counts+` AND f.project_id IN (`+In(len(ids))+`) GROUP BY f.project_id`,
		ids, func(scan func(...any) error) error {
			var id string
			var records, last int64
			err := scan(&id, &records, &last)
			if p := at[id]; p != nil {
				p.Submissions, p.LastAt = records, last
			}
			return err
		})
}

// UpdateProject saves a project's name, description, colour, status and settings.
func (t *Tx) UpdateProject(p Project) error {
	return t.MustChange(`UPDATE projects SET name = ?, description = ?, colour = ?, status = ?, settings = `+t.kind.JSONParam()+` WHERE id = ? AND deleted_at IS NULL`,
		p.Name, p.Description, p.Colour, p.Status, string(p.Settings), p.ID)
}
