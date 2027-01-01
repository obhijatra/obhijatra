// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// ListOut is a shared list. The counts are null for people whose role is limited to some rows.
type ListOut struct {
	ID         string             `json:"id"`
	Project    string             `json:"project"`
	Name       string             `json:"name"`
	Title      string             `json:"title"`
	Properties []string           `json:"properties"`
	Settings   store.ListSettings `json:"settings"`
	CreatedAt  int64              `json:"created_at"`
	Rows       *int64             `json:"rows"`
	Conflicts  *int64             `json:"conflicts"`
	Held       *int64             `json:"held"`
	// Due are the changes among those held that waited too long, so that a person has to decide.
	Due *int64 `json:"due"`
	// Forms are those that use the list. Filled only when a single list is asked for, by someone
	// who may see forms.
	Forms    []ListForm `json:"forms"`
	Revision string     `json:"revision"`
}

// ListName is what someone who designs forms needs to know about a list: enough to read it in a form
// and to write to it, and nothing about its rows, not even how many there are.
type ListName struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Title      string   `json:"title"`
	Properties []string `json:"properties"`
}

// ListForm is a form that uses a list: reads it, writes to it, or both.
type ListForm struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reads  bool   `json:"reads"`
	Writes bool   `json:"writes"`
}

// ListNew makes a list. The title may be empty.
type ListNew struct {
	Name       string             `json:"name"`
	Title      string             `json:"title"`
	Properties []string           `json:"properties"`
	Settings   store.ListSettings `json:"settings"`
}

// ListIn changes a list that still is as the page saw it.
type ListIn struct {
	Title    string             `json:"title"`
	Settings store.ListSettings `json:"settings"`
	Revision string             `json:"revision"`
}

// ListPropertiesIn adds properties to a list.
type ListPropertiesIn struct {
	Names []string `json:"names"`
}

// ListRow is a row of a list. Properties without a value are left out.
type ListRow struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Version   int64             `json:"version"`
	Data      map[string]string `json:"data"`
	Conflict  bool              `json:"conflict"`
	Owner     string            `json:"owner"`
	OwnerName string            `json:"owner_name"`
	CreatedAt int64             `json:"created_at"`
	UpdatedAt int64             `json:"updated_at"`
	DeletedAt int64             `json:"deleted_at"`
}

// ListRows is a page of rows. Next is given as "after" to get the page that follows; it is empty on
// the last page.
type ListRows struct {
	Rows []ListRow `json:"rows"`
	Next string    `json:"next"`
}

// ListRowNew makes a row.
type ListRowNew struct {
	ID    string            `json:"id,omitempty"`
	Label string            `json:"label"`
	Data  map[string]string `json:"data"`
	Owner string            `json:"owner,omitempty"`
}

// ListRowIn changes what it names of a row; everything else stays. Version is the version the
// person was looking at.
type ListRowIn struct {
	Version int64             `json:"version"`
	Label   *string           `json:"label,omitempty"`
	Data    map[string]string `json:"data,omitempty"`
}

// ListRowStep is a version of a row and what led to it. Parallel means that somebody else had
// changed other properties in the meantime.
type ListRowStep struct {
	Version    int64             `json:"version"`
	Action     string            `json:"action"`
	Source     string            `json:"source"`
	Label      string            `json:"label"`
	Data       map[string]string `json:"data"`
	Changed    []string          `json:"changed"`
	Clashes    []store.Clash     `json:"clashes"`
	Conflict   bool              `json:"conflict"`
	Parallel   bool              `json:"parallel"`
	Submission string            `json:"submission"`
	By         string            `json:"by"`
	ByName     string            `json:"by_name"`
	Owner      string            `json:"owner"`
	OwnerName  string            `json:"owner_name"`
	At         int64             `json:"at"`
}

// ListRowHistory is a page of versions, newest first.
type ListRowHistory struct {
	Steps []ListRowStep `json:"steps"`
	More  bool          `json:"more"`
}

// ListAssignIn gives rows to a person, or with an empty owner to nobody.
type ListAssignIn struct {
	Rows  []string `json:"rows"`
	Owner string   `json:"owner"`
}

// ListAssignOut says how many rows changed hands.
type ListAssignOut struct {
	Changed int `json:"changed"`
}

// ListHeld is a change from a record that waits. Reason is create, earlier, approval, deleted,
// exists, large or outside. Problem means that waiting longer will not help: a person has to apply it or drop it.
type ListHeld struct {
	ID      string            `json:"id"`
	Row     string            `json:"row"`
	Reason  string            `json:"reason"`
	Problem bool              `json:"problem"`
	Label   string            `json:"label"`
	Data    map[string]string `json:"data"`
	// RowLabel is what the row is called in the list, empty when it is not there.
	RowLabel   string `json:"row_label"`
	Submission string `json:"submission"`
	By         string `json:"by"`
	ByName     string `json:"by_name"`
	HeldAt     int64  `json:"held_at"`
	ExpiresAt  int64  `json:"expires_at"`
}

// ListHeldPage is a page of waiting changes, oldest first.
type ListHeldPage struct {
	Held []ListHeld `json:"held"`
	More bool       `json:"more"`
}

// ListHeldIn carries out a waiting change. Label is needed when the change makes a row and brings no
// label itself.
type ListHeldIn struct {
	Label string `json:"label,omitempty"`
}

// ListImportOut is what an import did, or in a dry run would do. Problems describes the first rows
// that were refused, and Preview, in a dry run, the first that make or change a row.
type ListImportOut struct {
	Applied   bool                `json:"applied"`
	Rows      int                 `json:"rows"`
	Created   int                 `json:"created"`
	Updated   int                 `json:"updated"`
	Unchanged int                 `json:"unchanged"`
	Refused   int                 `json:"refused"`
	Columns   []ListImportColumn  `json:"columns"`
	Problems  []ListImportProblem `json:"problems"`
	Preview   []ListImportRow     `json:"preview"`
}

// ListImportRow is what a row of the file would do. The label is named "label" among the changes.
type ListImportRow struct {
	Line    int                `json:"line"`
	New     bool               `json:"new"`
	Label   string             `json:"label"`
	Changes []ListImportChange `json:"changes"`
}

// ListImportChange is a value before and after; long ones are cut.
type ListImportChange struct {
	Property string `json:"property"`
	Before   string `json:"before"`
	After    string `json:"after"`
}

// ListImportColumn is a column of the file and what it is used for; use is empty when it is not.
type ListImportColumn struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Use   string `json:"use"`
}

// ListImportProblem is a row of the file that was refused.
type ListImportProblem struct {
	Line   int    `json:"line"`
	Code   string `json:"code"`
	Column string `json:"column"`
}

func init() {
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		if errors.Is(err, entities.ErrStopped) {
			return Problem{Status: http.StatusConflict, Code: entities.ErrStopped.Error()}, true
		}
		var r entities.Refused
		if !errors.As(err, &r) {
			return Problem{}, false
		}
		switch {
		case r.Field != "":
			return Invalid(r.Field, r.Code), true
		case r == entities.ErrOutsideRows:
			return Problem{Status: http.StatusForbidden, Code: r.Code}, true
		}
		return Problem{Status: http.StatusConflict, Code: r.Code}, true
	})
}

// ofList finds the project of the list in the {list} part of the address.
func ofList(t *store.Tx, r *http.Request) (string, error) {
	list := r.PathValue("list")
	if !id.Valid(list) {
		return "", store.ErrNotFound
	}
	l, err := t.List(list)
	return l.Project, err
}

// maxListFile is the largest file with rows that can be imported.
const maxListFile = 200 << 20

func (a *API) listRoutes() {
	lists := entities.Service{Site: a.Site}

	route(a, "GET /api/v1/projects/{project}/lists", Project(authz.ListRead, InPath).ForPrograms(Doc{Area: "lists", ID: "listLists",
		About: "The shared lists of a project."}), func(r *Req, _ None) (out []ListOut, err error) {
		out = []ListOut{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ls, err := t.Lists([]string{r.Project}, false)
			if err != nil {
				return err
			}
			out, err = listsOut(r, t, ls, a.Site.Clock.Ms())
			return err
		})
		return out, err
	})
	route(a, "GET /api/v1/projects/{project}/list-names", Project(authz.FormEdit, InPath), func(r *Req, _ None) (out []ListName, err error) {
		out = []ListName{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			ls, err := t.Lists([]string{r.Project}, false)
			for _, l := range ls {
				out = append(out, ListName{l.ID, l.Name, l.Title, l.Properties})
			}
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/projects/{project}/lists", Project(authz.ListManage, InPath), func(r *Req, in ListNew) (ListOut, error) {
		l, err := lists.CreateList(r.Ctx(), r.Scope, entities.ListNew{Name: in.Name, Title: in.Title, Properties: in.Properties, Settings: in.Settings}, r.Origin.IP)
		if err != nil {
			return ListOut{}, err
		}
		return a.oneList(r, lists, l.ID)
	})
	route(a, "GET /api/v1/lists/{list}", Project(authz.ListRead, ofList).ForPrograms(Doc{Area: "lists", ID: "getList",
		About: "One shared list."}), func(r *Req, _ None) (ListOut, error) {
		return a.oneList(r, lists, r.Path("list"))
	})
	route(a, "PUT /api/v1/lists/{list}", Project(authz.ListManage, ofList), func(r *Req, in ListIn) (ListOut, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			l, err := t.List(r.Path("list"))
			if err != nil {
				return "", err
			}
			rules, err := l.Rules()
			return listRevision(l.Title, rules), err
		})
		if err := lists.ChangeList(r.Ctx(), r.Scope, r.Path("list"), in.Title, in.Settings, r.Origin.IP); err != nil {
			return ListOut{}, err
		}
		return a.oneList(r, lists, r.Path("list"))
	})
	// Nobody can bring a list back, so this asks for the password again.
	route(a, "DELETE /api/v1/lists/{list}", Project(authz.ListManage, ofList).Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, lists.DeleteList(r.Ctx(), r.Scope, r.Path("list"), r.Origin.IP)
	})
	route(a, "POST /api/v1/lists/{list}/properties", Project(authz.ListManage, ofList), func(r *Req, in ListPropertiesIn) (ListOut, error) {
		if err := lists.AddProperties(r.Ctx(), r.Scope, r.Path("list"), in.Names, r.Origin.IP); err != nil {
			return ListOut{}, err
		}
		return a.oneList(r, lists, r.Path("list"))
	})
	// confirm=true takes the property away even if rows have values in it or forms write to it.
	route(a, "DELETE /api/v1/lists/{list}/properties/{property}", Project(authz.ListManage, ofList), func(r *Req, _ None) (None, error) {
		confirmed, err := listFlag(r, "confirm")
		if err != nil {
			return None{}, err
		}
		return None{}, lists.RemoveProperty(r.Ctx(), r.Scope, r.Path("list"), r.Path("property"), confirmed, r.Origin.IP)
	})

	a.listRowRoutes(lists)
	a.listFileRoutes(lists)
	a.listHeldRoutes(lists)
}

func (a *API) listRowRoutes(lists entities.Service) {
	route(a, "GET /api/v1/lists/{list}/rows", Project(authz.ListRead, ofList).ForPrograms(Doc{Area: "lists", ID: "listRows",
		About: "One page of the rows of a list. Give next of the answer as after for the page that follows. p. and the name of a property asks for rows with exactly this value, for example p.village=Hat.",
		Query: rowsWanted, Prefixes: []string{"p."}}), func(r *Req, _ None) (out ListRows, err error) {
		out.Rows = []ListRow{}
		q, err := listQuery(r)
		if err != nil {
			return out, err
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			rows, next, err := lists.Rows(t, r.Scope, r.Path("list"), q)
			for _, e := range rows {
				out.Rows = append(out.Rows, listRow(r, e))
			}
			out.Next = next
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/lists/{list}/rows", Project(authz.ListEdit, ofList).ForPrograms(Doc{Area: "lists", ID: "createRow",
		About: "Adds a row to a list."}), func(r *Req, in ListRowNew) (ListRow, error) {
		e, err := lists.CreateRow(r.Ctx(), r.Scope, r.Path("list"), entities.RowNew{ID: in.ID, Label: in.Label, Data: in.Data, Owner: in.Owner}, r.Origin.IP)
		return listRow(r, e), err
	})
	route(a, "GET /api/v1/lists/{list}/rows/{row}", Project(authz.ListRead, ofList).ForPrograms(Doc{Area: "lists", ID: "getRow",
		About: "One row of a list."}), func(r *Req, _ None) (out ListRow, err error) {
		row, err := listPath(r, "row")
		if err != nil {
			return out, err
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			e, err := lists.Row(t, r.Scope, r.Path("list"), row)
			out = listRow(r, e)
			return err
		})
		return out, err
	})
	type change func(*Req, string, entities.RowChange) (store.Entity, error)
	changes := func(fn change) func(*Req, ListRowIn) (ListRow, error) {
		return func(r *Req, in ListRowIn) (ListRow, error) {
			row, err := listPath(r, "row")
			if err != nil {
				return ListRow{}, err
			}
			e, err := fn(r, row, entities.RowChange{Version: in.Version, Label: in.Label, Data: in.Data})
			return listRow(r, e), err
		}
	}
	route(a, "PATCH /api/v1/lists/{list}/rows/{row}", Project(authz.ListEdit, ofList).ForPrograms(Doc{Area: "lists", ID: "changeRow",
		About: "Changes a row that still is as the program saw it, and is refused otherwise."}), changes(func(r *Req, row string, in entities.RowChange) (store.Entity, error) {
		return lists.ChangeRow(r.Ctx(), r.Scope, r.Path("list"), row, in, r.Origin.IP)
	}))
	route(a, "POST /api/v1/lists/{list}/rows/{row}/settle", Project(authz.ListEdit, ofList), changes(func(r *Req, row string, in entities.RowChange) (store.Entity, error) {
		return lists.SettleRow(r.Ctx(), r.Scope, r.Path("list"), row, in, r.Origin.IP)
	}))
	route(a, "DELETE /api/v1/lists/{list}/rows/{row}", Project(authz.ListEdit, ofList).ForPrograms(Doc{Area: "lists", ID: "deleteRow",
		About: "Deletes a row. People can bring it back on the website."}), func(r *Req, _ None) (None, error) {
		row, err := listPath(r, "row")
		if err != nil {
			return None{}, err
		}
		return None{}, lists.DeleteRow(r.Ctx(), r.Scope, r.Path("list"), row, r.Origin.IP)
	})
	route(a, "POST /api/v1/lists/{list}/rows/{row}/restore", Project(authz.ListEdit, ofList), func(r *Req, _ None) (ListRow, error) {
		row, err := listPath(r, "row")
		if err != nil {
			return ListRow{}, err
		}
		e, err := lists.RestoreRow(r.Ctx(), r.Scope, r.Path("list"), row, r.Origin.IP)
		return listRow(r, e), err
	})
	route(a, "GET /api/v1/lists/{list}/rows/{row}/history", Project(authz.ListRead, ofList), func(r *Req, _ None) (out ListRowHistory, err error) {
		out.Steps = []ListRowStep{}
		row, err := listPath(r, "row")
		if err != nil {
			return out, err
		}
		before, err := listNumber(r, "before", math.MaxInt32)
		if err != nil {
			return out, err
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			steps, more, err := lists.History(t, r.Scope, r.Path("list"), row, int64(before))
			for _, v := range steps {
				out.Steps = append(out.Steps, listRowStep(v))
			}
			out.More = more
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/lists/{list}/assign", Project(authz.ListEdit, ofList), func(r *Req, in ListAssignIn) (ListAssignOut, error) {
		n, err := lists.Assign(r.Ctx(), r.Scope, r.Path("list"), in.Rows, in.Owner, r.Origin.IP)
		return ListAssignOut{n}, err
	})
}

func (a *API) listFileRoutes(lists entities.Service) {
	formats := Param{Name: "format", About: "What kind of file it is. It must be given.", OneOf: []string{"csv", "geojson"}}
	route(a, "POST /api/v1/lists/{list}/import", Project(authz.ListEdit, ofList).ForPrograms(Doc{Area: "lists", ID: "importRows",
		About: "Makes and changes rows from a file, which is the body. The whole file is checked before the first row is saved. map. and the number of a column, from 0, says what the column holds if its heading does not: \"label\", the name of a property, or nothing to leave it out.",
		Query: []Param{formats,
			{Name: "key", About: "The property, or \"label\", that tells which row of the list a row of the file is about. Without it, the column name or __id does."},
			{Name: "dry_run", Type: "boolean", About: "Only says what would happen."},
			{Name: "skip_refused", Type: "boolean", About: "Saves the good rows of a file that has refused ones too. Otherwise nothing is saved then."}},
		Prefixes: []string{"map."}, Takes: []string{"text/csv", "application/geo+json"}}), func(r *Req, _ None) (ListImportOut, error) {
		o := entities.ImportOptions{Format: r.query("format"), Key: r.query("key"), Columns: map[int]string{}}
		var err1, err2 error
		o.DryRun, err1 = listFlag(r, "dry_run")
		o.SkipRefused, err2 = listFlag(r, "skip_refused")
		if err := errors.Join(err1, err2); err != nil {
			return ListImportOut{}, err
		}
		for n, holds := range r.queries("map.") {
			i, err := strconv.Atoi(n)
			if err != nil {
				return ListImportOut{}, Invalid("map."+n, "column_unknown")
			}
			o.Columns[i] = holds
		}
		if err := errors.Join(r.atMost(maxListFile), a.Site.Room()); err != nil {
			return ListImportOut{}, err
		}
		res, err := lists.Import(r.Ctx(), r.Scope, r.Path("list"), r.Body, o, r.Origin.IP)
		return listImportOut(res), err
	})
	raw(a, "GET /api/v1/lists/{list}/export", Project(authz.ListRead, ofList).ForPrograms(Doc{Area: "lists", ID: "exportRows",
		About: "All rows of a list, or those that are asked for as in a page of rows, also with p. and the name of a property, as a file.",
		Query: append([]Param{formats}, rowsWanted...), Prefixes: []string{"p."}, Sends: []string{"text/csv", "application/geo+json"}}), func(r *Req) error {
		q, err := listQuery(r)
		if err != nil {
			return err
		}
		f, err := lists.Export(r.Ctx(), r.Scope, r.Path("list"), q, r.query("format"), r.Origin.IP)
		if err != nil {
			return err
		}
		defer f.Close()
		h := r.W.Header()
		h.Set("Content-Type", f.Type)
		h.Set("Content-Length", strconv.FormatInt(f.Size, 10))
		h.Set("Content-Disposition", "attachment; filename*=UTF-8''"+escape(f.Name))
		if _, err := io.Copy(r.W, f); err != nil {
			// The length was promised, so the browser knows that the file is not complete.
			a.Site.Log.Debug("export cut short", "list", r.Path("list"), "error", err)
		}
		return nil
	})
}

func (a *API) listHeldRoutes(lists entities.Service) {
	route(a, "GET /api/v1/lists/{list}/held", Project(authz.ListRead, ofList), func(r *Req, _ None) (out ListHeldPage, err error) {
		out.Held = []ListHeld{}
		after := r.query("after")
		if after != "" && !id.Valid(after) {
			return out, Invalid("after", "cursor_invalid")
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			held, more, err := lists.Held(t, r.Scope, r.Path("list"), after)
			now := a.Site.Clock.Ms()
			for _, h := range held {
				out.Held = append(out.Held, ListHeld{h.ID, h.Row, h.Reason, h.ExpiresAt > 0 && h.ExpiresAt <= now, h.Label, h.Data, h.RowLabel,
					h.Submission, h.Account, h.Name, h.HeldAt, h.ExpiresAt})
			}
			out.More = more
			return err
		})
		return out, err
	})
	route(a, "POST /api/v1/lists/{list}/held/{held}/apply", Project(authz.ListEdit, ofList), func(r *Req, in ListHeldIn) (ListRow, error) {
		held, err := listPath(r, "held")
		if err != nil {
			return ListRow{}, err
		}
		e, err := lists.ApplyHeld(r.Ctx(), r.Scope, r.Path("list"), held, in.Label, r.Origin.IP)
		return listRow(r, e), err
	})
	route(a, "DELETE /api/v1/lists/{list}/held/{held}", Project(authz.ListEdit, ofList), func(r *Req, _ None) (None, error) {
		held, err := listPath(r, "held")
		if err != nil {
			return None{}, err
		}
		return None{}, lists.DropHeld(r.Ctx(), r.Scope, r.Path("list"), held, r.Origin.IP)
	})
}

func (a *API) oneList(r *Req, lists entities.Service, list string) (out ListOut, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		l, err := lists.List(t, r.Scope, list)
		if err != nil {
			return err
		}
		ls, err := listsOut(r, t, []store.List{l}, a.Site.Clock.Ms())
		if err != nil {
			return err
		}
		out = ls[0]
		if !authz.Can(r.Who, authz.FormRead, r.Project) {
			return nil
		}
		forms, err := lists.UsedBy(t, l)
		for _, f := range forms {
			out.Forms = append(out.Forms, ListForm{f.Form, f.Name, f.Reads, f.Writes != nil})
		}
		return err
	})
	return out, err
}

func listsOut(r *Req, t *store.Tx, ls []store.List, now int64) ([]ListOut, error) {
	out := []ListOut{}
	counts := map[string]store.ListCounts{}
	whole := store.ScopeRows(r.Scope).All()
	if whole {
		ids := make([]string, len(ls))
		for i, l := range ls {
			ids[i] = l.ID
		}
		var err error
		if counts, err = t.ListCounts(ids, now); err != nil {
			return nil, err
		}
	}
	for _, l := range ls {
		rules, err := l.Rules()
		if err != nil {
			return nil, err
		}
		o := ListOut{ID: l.ID, Project: l.Project, Name: l.Name, Title: l.Title, Properties: l.Properties, Settings: rules, CreatedAt: l.CreatedAt, Forms: []ListForm{}, Revision: listRevision(l.Title, rules)}
		if whole {
			c := counts[l.ID]
			o.Rows, o.Conflicts, o.Held, o.Due = &c.Rows, &c.Conflicts, &c.Held, &c.Due
		}
		out = append(out, o)
	}
	return out, nil
}

func listRow(r *Req, e store.Entity) ListRow {
	if !authz.SeesNames(r.Who, r.Project) {
		e.OwnerName = ""
	}
	return ListRow{e.ID, e.Label, e.Version, e.Data, e.Conflict, e.Owner, e.OwnerName, e.CreatedAt, e.UpdatedAt, e.DeletedAt}
}

func listRowStep(v store.EntityVersion) ListRowStep {
	return ListRowStep{v.Version, v.Action, v.Source, v.Label, v.Data, v.Changed, v.Clashes, v.Conflict,
		v.Source == "record" && v.Action == "update" && len(v.Clashes) == 0 && v.Parallel, v.Submission, v.Account, v.Name, v.Owner, v.OwnerName, v.At}
}

func listImportOut(res entities.ImportResult) ListImportOut {
	out := ListImportOut{res.Applied, res.Rows, res.Created, res.Updated, res.Unchanged, res.Refused, []ListImportColumn{}, []ListImportProblem{}, []ListImportRow{}}
	for _, c := range res.Columns {
		out.Columns = append(out.Columns, ListImportColumn(c))
	}
	for _, p := range res.Problems {
		out.Problems = append(out.Problems, ListImportProblem(p))
	}
	for _, p := range res.Preview {
		row := ListImportRow{p.Line, p.New, p.Label, []ListImportChange{}}
		for _, c := range p.Changes {
			row.Changes = append(row.Changes, ListImportChange(c))
		}
		out.Preview = append(out.Preview, row)
	}
	return out
}

// rowsWanted are the parameters that listQuery reads, next to p.<property>.
var rowsWanted = []Param{
	{Name: "q", About: "Words that are in the label or the properties, or the ID of a row."},
	{Name: "owner", About: "The ID of the person that rows are assigned to, or \"none\"."},
	{Name: "conflict", Type: "boolean", About: "Only rows that two people changed without seeing each other's change."},
	{Name: "deleted", Type: "boolean", About: "Deleted rows instead of the others."},
	{Name: "sort", About: "By label, which is usual, or the newest first.", OneOf: []string{"label", "newest"}},
	{Name: "after", About: "Where the page before ended: its next."},
	{Name: "limit", Type: "integer", About: "How many rows at most, from 1 to 200; usually 200."},
}

// listQuery reads which rows are wanted from the address.
func listQuery(r *Req) (entities.Query, error) {
	q := entities.Query{Text: r.query("q"), Owner: r.query("owner"), After: r.query("after"), Values: r.queries("p.")}
	var errs [3]error
	q.Conflict, errs[0] = listFlag(r, "conflict")
	q.Deleted, errs[1] = listFlag(r, "deleted")
	q.Limit, errs[2] = listNumber(r, "limit", entities.PageSize)
	if err := errors.Join(errs[:]...); err != nil {
		return q, err
	}
	switch r.query("sort") {
	case "", "label":
	case "newest":
		q.Newest = true
	default:
		return q, Invalid("sort", "choice")
	}
	return q, nil
}

func listFlag(r *Req, name string) (bool, error) {
	v := r.query(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, Invalid(name, "choice")
	}
	return b, nil
}

// listNumber reads a number from 1 to most, or 0 when there is none.
func listNumber(r *Req, name string, most int) (int, error) {
	v := r.query(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > most {
		return 0, Invalid(name, "range")
	}
	return n, nil
}

// listPath returns an ID from the address. Anything that is not an ID cannot be found.
func listPath(r *Req, name string) (string, error) {
	v := r.Path(name)
	if !id.Valid(v) {
		return "", store.ErrNotFound
	}
	return v, nil
}
