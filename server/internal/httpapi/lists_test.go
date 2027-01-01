// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// limited signs someone in whose role covers only some rows.
func (w *world) limited(name, role, project string, rows authz.Rows, properties map[string]string) (*browser, string) {
	w.t.Helper()
	acc, _ := testkit.Person(w.t, w.s, name, "", "")
	err := w.s.DB.Write(context.Background(), func(t *store.Tx) error {
		if err := t.MustChange(`UPDATE accounts SET properties = `+t.Kind().JSONParam()+` WHERE id = ?`, store.JSON(properties), acc.ID); err != nil {
			return err
		}
		return t.CreateGrant(store.Grant{ID: id.New(), Account: acc.ID, Project: project, Role: role, Rows: rows, CreatedAt: 1})
	})
	if err != nil {
		w.t.Fatal(err)
	}
	b := w.browser()
	b.ok("POST", "/api/v1/login", LoginIn{Email: acc.Email, Password: testkit.Password}, nil)
	return b, acc.ID
}

// upload sends a file as it is.
func (b *browser) upload(path, file string, out any) int {
	b.t.Helper()
	r, err := http.NewRequestWithContext(context.Background(), "POST", b.base+path, strings.NewReader(file))
	if err != nil {
		b.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", "text/csv")
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	if out != nil && json.Unmarshal(body, out) != nil {
		b.t.Fatalf("%d %s", res.StatusCode, body)
	}
	return res.StatusCode
}

func TestLists(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		lists := "/api/v1/projects/" + project + "/lists"
		b.fails("POST", lists, ListNew{Name: "my list"}, "name:list_name_invalid")
		var l ListOut
		b.ok("POST", lists, ListNew{Name: "households", Title: "Households", Properties: []string{"village"}}, &l)
		if l.Settings != (store.ListSettings{Access: "all", Conflicts: "newest"}) || l.Rows == nil || *l.Rows != 0 || l.Forms == nil {
			t.Errorf("%+v", l)
		}
		b.fails("POST", lists, ListNew{Name: "households"}, "name:list_name_taken")
		list := "/api/v1/lists/" + l.ID
		b.ok("POST", list+"/properties", ListPropertiesIn{[]string{"size", "ঠিকানা"}}, &l)
		b.fails("POST", list+"/properties", ListPropertiesIn{[]string{"label"}}, "properties:property_name_reserved")
		b.ok("PUT", list, ListIn{Title: "Homes", Settings: store.ListSettings{Access: "match", Property: "village", PersonProperty: "area", Approval: true, Conflicts: "review"}}, &l)
		if l.Title != "Homes" || !l.Settings.Approval || len(l.Properties) != 3 {
			t.Errorf("%+v", l)
		}
		b.ok("PUT", list, ListIn{Title: "Homes", Settings: store.ListSettings{Access: "both", Property: "village", PersonProperty: "area", Several: true, Conflicts: "review"}}, &l)
		if l.Settings != (store.ListSettings{Access: "both", Property: "village", PersonProperty: "area", Several: true, Conflicts: "review"}) {
			t.Errorf("%+v", l.Settings)
		}
		b.fails("PUT", list, ListIn{Title: ""}, "title:title_invalid")

		var row ListRow
		b.ok("POST", list+"/rows", ListRowNew{Label: "Rina", Data: map[string]string{"village": "Hat", "ঠিকানা": "১২"}}, &row)
		b.fails("DELETE", list+"/properties/"+url.PathEscape("ঠিকানা"), nil, "property_in_use")
		b.fails("DELETE", list+"/properties/"+url.PathEscape("ঠিকানা")+"?confirm=perhaps", nil, "confirm:choice")
		b.ok("DELETE", list+"/properties/"+url.PathEscape("ঠিকানা")+"?confirm=true", nil, nil)
		b.fails("DELETE", list+"/properties/village?confirm=true", nil, "property_decides_access")
		b.ok("GET", list, nil, &l)
		if *l.Rows != 1 || !slices.Equal(l.Properties, []string{"village", "size"}) {
			t.Errorf("%+v", l)
		}
		var all []ListOut
		b.ok("GET", lists, nil, &all)
		if len(all) != 1 || *all[0].Rows != 1 || *all[0].Held != 0 || *all[0].Conflicts != 0 {
			t.Errorf("%+v", all)
		}
		b.ok("DELETE", list, nil, nil)
		b.fails("GET", list, nil, "not_found")
		b.fails("GET", "/api/v1/lists/nonsense", nil, "not_found")
		b.ok("GET", lists, nil, &all)
		if len(all) != 0 {
			t.Errorf("%+v", all)
		}
	})
}

func TestListRows(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		kamal, _ := testkit.Person(t, s, "Kamal", "collector", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "households", Properties: []string{"village", "size"}}, &l)
		list := "/api/v1/lists/" + l.ID
		rows := list + "/rows"
		var row, again ListRow
		b.ok("POST", rows, ListRowNew{Label: "Rina", Data: map[string]string{"village": "Hat"}, Owner: kamal.ID}, &row)
		if row.Version != 1 || row.OwnerName != "Kamal" || row.Data["village"] != "Hat" || row.CreatedAt != c.Now().UnixMilli() {
			t.Errorf("%+v", row)
		}
		b.fails("POST", rows, ListRowNew{ID: row.ID, Label: "Rina"}, "row_exists")
		b.fails("POST", rows, ListRowNew{Label: "Rina", Data: map[string]string{"x": "y"}}, "data.x:property_unknown")

		one := rows + "/" + row.ID
		row = ListRow{}
		b.ok("PATCH", one, ListRowIn{Version: 1, Data: map[string]string{"size": "4", "village": ""}}, &row)
		if row.Version != 2 || row.Label != "Rina" || row.Data["size"] != "4" || len(row.Data) != 1 {
			t.Errorf("%+v", row)
		}
		if status, _ := b.do("PATCH", one, ListRowIn{Version: 1, Data: map[string]string{"size": "5"}}); status != http.StatusConflict {
			t.Errorf("an old version was changed: %d", status)
		}
		b.fails("PATCH", one, ListRowIn{Version: 1, Data: map[string]string{"size": "5"}}, "row_changed")
		b.fails("PATCH", rows+"/"+id.New(), ListRowIn{Version: 1}, "not_found")
		b.fails("PATCH", rows+"/nonsense", ListRowIn{Version: 1}, "not_found")
		b.ok("GET", one, nil, &again)
		if store.JSON(again) != store.JSON(row) {
			t.Errorf("%+v, then %+v", row, again)
		}

		b.ok("DELETE", one, nil, nil)
		b.fails("DELETE", one, nil, "row_deleted")
		var page ListRows
		b.ok("GET", rows+"?deleted=true", nil, &page)
		if len(page.Rows) != 1 || page.Rows[0].DeletedAt == 0 {
			t.Errorf("%+v", page)
		}
		b.ok("POST", one+"/restore", nil, &row)
		var n ListAssignOut
		b.ok("POST", list+"/assign", ListAssignIn{Rows: []string{row.ID}}, &n)
		if n.Changed != 1 {
			t.Errorf("%+v", n)
		}
		b.fails("POST", list+"/assign", ListAssignIn{Rows: []string{row.ID}, Owner: "x"}, "owner:person_invalid")

		var h ListRowHistory
		b.ok("GET", one+"/history", nil, &h)
		if len(h.Steps) != 5 || h.More || h.Steps[0].Action != "assign" || h.Steps[4].OwnerName != "Kamal" || h.Steps[4].Clashes == nil || h.Steps[3].ByName != "Mita Roy" {
			t.Errorf("%+v", h)
		}
		b.ok("GET", one+"/history?before=3", nil, &h)
		if len(h.Steps) != 2 {
			t.Errorf("%+v", h)
		}
		b.fails("GET", one+"/history?before=0", nil, "before:range")

		b.ok("POST", rows, ListRowNew{Label: "Salma", Data: map[string]string{"village": "Hat", "size": "4"}}, nil)
		for query, want := range map[string]int{"": 2, "?q=salma": 1, "?p.village=Hat": 1, "?p.size=4&q=rina": 1, "?owner=none": 2, "?conflict=true": 0, "?sort=newest": 2} {
			b.ok("GET", rows+query, nil, &page)
			if len(page.Rows) != want || page.Next != "" {
				t.Errorf("%s: %+v", query, page)
			}
		}
		b.ok("GET", rows+"?limit=1", nil, &page)
		first := page.Rows[0].ID
		b.ok("GET", rows+"?limit=1&after="+url.QueryEscape(page.Next), nil, &page)
		if len(page.Rows) != 1 || page.Rows[0].ID == first || page.Next != "" {
			t.Errorf("%+v", page)
		}
		for query, want := range map[string]string{"limit=201": "limit:range", "limit=x": "limit:range", "sort=size": "sort:choice", "p.x=1": "p.x:property_unknown", "after=x": "after:cursor_invalid", "deleted=x": "deleted:choice"} {
			b.fails("GET", rows+"?"+query, nil, want)
		}
	})
}

func TestListFiles(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "গ্রাম", Properties: []string{"code", "size"}}, &l)
		list := "/api/v1/lists/" + l.ID
		file := "code;who;size\n1;Hat;10\n2;;20\n3;Char;30\n"
		var res ListImportOut
		if status := b.upload(list+"/import?format=csv&dry_run=true&key=code&map.1=label", file, &res); status != 200 || res.Applied || res.Created != 2 || res.Refused != 1 ||
			len(res.Preview) != 2 || res.Preview[1].Label != "Char" || !slices.Equal(res.Problems, []ListImportProblem{{3, "label_missing", "label"}}) || !slices.Equal(res.Columns, []ListImportColumn{{0, "code", "code"}, {1, "who", "label"}, {2, "size", "size"}}) {
			t.Errorf("%d %+v", status, res)
		}
		if status := b.upload(list+"/import?format=csv&key=code&map.1=label&skip_refused=true", file, &res); status != 200 || !res.Applied || res.Created != 2 {
			t.Errorf("%d %+v", status, res)
		}
		for query, want := range map[string]string{"format=x": "choice", "format=csv&map.x=label": "column_unknown", "format=csv&dry_run=x": "choice", "format=csv&key=x": "property_unknown", "": "choice"} {
			var p Problem
			if status := b.upload(list+"/import?"+query, file, &p); status != 422 || !slices.Contains(mapValues(p.Fields), want) {
				t.Errorf("%s: %d %+v", query, status, p)
			}
		}

		r, _ := http.NewRequestWithContext(context.Background(), "GET", b.base+list+"/export?format=csv&p.code=3", nil)
		out, err := b.c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(out.Body)
		_ = out.Body.Close()
		if err != nil || out.StatusCode != 200 || strings.Count(string(body), "\n") != 2 || !strings.Contains(string(body), ",Char,3,30,1,") {
			t.Errorf("%d %s %v", out.StatusCode, body, err)
		}
		for name, want := range map[string]string{"Content-Type": "text/csv; charset=utf-8", "Content-Disposition": "attachment; filename*=UTF-8''" + url.PathEscape("গ্রাম.csv"), "X-Content-Type-Options": "nosniff"} {
			if got := out.Header.Get(name); got != want {
				t.Errorf("%s: %s", name, got)
			}
		}
		b.fails("GET", list+"/export?format=geojson", nil, "format:geometry_missing")
		b.fails("GET", list+"/export", nil, "format:choice")
	})
}

func mapValues(m map[string]string) (out []string) {
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestWaitingChangesAndConflicts(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		collector, _ := testkit.Person(t, s, "Kamal", "collector", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "households", Properties: []string{"size", "phone"}}, &l)
		list := "/api/v1/lists/" + l.ID
		send := func(device string, change xform.EntityChange, want ...string) {
			t.Helper()
			change.List = "households"
			err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
				problems, err := entities.Service{Site: s}.Apply(tx, project, []xform.EntityChange{change}, entities.Source{Submission: id.New(), Rev: 1, Account: collector.ID, Device: device, At: 1})
				if !slices.Equal(problems, want) {
					t.Errorf("%v, want %v", problems, want)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		row := id.Random()
		send("a", xform.EntityChange{ID: row, Update: true, Base: 1, Label: "Rina", Values: map[string]string{"size": "4"}})
		send("a", xform.EntityChange{ID: id.Random(), Update: true, Base: 1})
		var held ListHeldPage
		b.ok("GET", list+"/held", nil, &held)
		if len(held.Held) != 2 || held.More || held.Held[0].Reason != "create" || held.Held[0].Problem || held.Held[0].ByName != "Kamal" {
			t.Fatalf("%+v", held)
		}
		c.Add(entities.HoldFor + time.Minute)
		b.ok("POST", "/api/v1/login", LoginIn{Email: "mita.roy@example.org", Password: testkit.Password}, nil)
		b.ok("GET", list+"/held", nil, &held)
		if !held.Held[0].Problem || held.Held[0].RowLabel != "" {
			t.Errorf("%+v", held)
		}
		if b.ok("GET", list, nil, &l); *l.Held != 2 || *l.Due != 2 {
			t.Errorf("%d wait, %d of them for a person", *l.Held, *l.Due)
		}
		mine, other := held.Held[0], held.Held[1]
		if mine.Row != row {
			mine, other = other, mine
		}
		var out ListRow
		b.ok("POST", list+"/held/"+mine.ID+"/apply", ListHeldIn{}, &out)
		if out.ID != row || out.Version != 1 || out.Data["size"] != "4" {
			t.Errorf("%+v", out)
		}
		b.fails("POST", list+"/held/"+mine.ID+"/apply", ListHeldIn{}, "not_found")
		b.fails("POST", list+"/held/"+other.ID+"/apply", ListHeldIn{}, "label:label_missing")
		b.ok("DELETE", list+"/held/"+other.ID, nil, nil)
		b.fails("DELETE", list+"/held/"+other.ID, nil, "not_found")
		b.fails("GET", list+"/held?after=x", nil, "after:cursor_invalid")

		send("a", xform.EntityChange{ID: row, Update: true, Base: 1, Values: map[string]string{"size": "5"}})
		send("b", xform.EntityChange{ID: row, Update: true, Base: 1, Values: map[string]string{"phone": "7"}})
		var h ListRowHistory
		b.ok("GET", list+"/rows/"+row+"/history", nil, &h)
		if !h.Steps[0].Parallel || h.Steps[1].Parallel || h.Steps[0].Conflict {
			t.Errorf("%+v", h)
		}
		send("c", xform.EntityChange{ID: row, Update: true, Base: 1, Values: map[string]string{"size": "6"}})
		b.ok("GET", list, nil, &l)
		var page ListRows
		b.ok("GET", list+"/rows?conflict=true", nil, &page)
		if *l.Conflicts != 1 || len(page.Rows) != 1 || page.Rows[0].Data["size"] != "6" {
			t.Fatalf("%+v %+v", l, page)
		}
		b.ok("GET", list+"/rows/"+row+"/history", nil, &h)
		if !slices.Equal(h.Steps[0].Clashes, []store.Clash{{Property: "size", Stored: "5", Arrived: "6"}}) {
			t.Errorf("%+v", h.Steps[0])
		}
		b.fails("POST", list+"/rows/"+row+"/settle", ListRowIn{Version: 1}, "row_changed")
		b.ok("POST", list+"/rows/"+row+"/settle", ListRowIn{Version: page.Rows[0].Version, Data: map[string]string{"size": "5"}}, &out)
		if out.Conflict || out.Data["size"] != "5" {
			t.Errorf("%+v", out)
		}

		// Waiting does not help with these, so a person is asked at once.
		waits := func(reason, label string) ListHeld {
			t.Helper()
			b.ok("GET", list+"/held", nil, &held)
			if len(held.Held) != 1 || held.Held[0].Reason != reason || !held.Held[0].Problem || held.Held[0].RowLabel != label {
				t.Fatalf("%+v, want one with the reason %s", held, reason)
			}
			return held.Held[0]
		}
		row = id.Random()
		send("a", xform.EntityChange{ID: row, Create: true, Label: "Hasan", Values: map[string]string{"size": "3", "phone": "7"}})
		send("d", xform.EntityChange{ID: row, Create: true, Label: "Salma", Values: map[string]string{"size": "8"}}, "row_exists:households")
		b.ok("POST", list+"/held/"+waits("exists", "Hasan").ID+"/apply", ListHeldIn{}, &out)
		if out.Label != "Salma" || out.Data["size"] != "8" || out.Data["phone"] != "7" {
			t.Errorf("%+v", out)
		}
		send("e", xform.EntityChange{ID: row, Update: true, Base: out.Version, Values: map[string]string{"phone": strings.Repeat("1", entities.MaxRow)}}, "row_too_large:households")
		large := waits("large", "Salma")
		b.fails("POST", list+"/held/"+large.ID+"/apply", ListHeldIn{}, "row_too_large")
		b.ok("DELETE", list+"/held/"+large.ID, nil, nil)
		b.ok("DELETE", list+"/rows/"+row, nil, nil)
		send("f", xform.EntityChange{ID: row, Update: true, Base: out.Version, Values: map[string]string{"size": "9"}}, "row_deleted:households")
		gone := waits("deleted", "Salma")
		b.fails("POST", list+"/held/"+gone.ID+"/apply", ListHeldIn{}, "row_deleted")
		b.ok("POST", list+"/rows/"+row+"/restore", nil, nil)
		b.ok("POST", list+"/held/"+gone.ID+"/apply", ListHeldIn{}, &out)
		if out.Data["size"] != "9" {
			t.Errorf("%+v", out)
		}
	})
}

// Every route, called by everyone who might try.
func TestListPermissions(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		boss := w.as("Mita Roy", "data-manager", project)
		own, ownID := w.limited("Own Rows", "data-manager", project, authz.Rows{Kind: "own"}, map[string]string{})
		match, _ := w.limited("Some Rows", "data-manager", project, authz.Rows{Kind: "match", Field: "village", Property: "area"}, map[string]string{"area": "Hat"})
		people := map[string]*browser{
			"boss": boss, "own": own, "match": match,
			"supervisor": w.as("Super Visor", "supervisor", project),
			"analyst":    w.as("Ana Lyst", "analyst", project),
			"designer":   w.as("De Signer", "form-designer", project),
			"collector":  w.as("Col Lector", "collector", project),
			"host":       w.as("Live Host", "live-host", project),
			"viewer":     w.as("View Er", "viewer", project),
		}
		const (
			manage  = "boss"
			edit    = "boss supervisor"
			read    = "boss supervisor analyst"
			limited = " own match"
		)
		for _, r := range []struct {
			method, path string
			in           any
			may          string
		}{
			{"GET", "/api/v1/projects/{project}/lists", nil, read + limited},
			{"GET", "/api/v1/projects/{project}/list-names", nil, "designer"},
			{"POST", "/api/v1/projects/{project}/lists", ListNew{Name: "new"}, manage},
			{"GET", "/api/v1/lists/{list}", nil, read + limited},
			{"PUT", "/api/v1/lists/{list}", ListIn{Title: "New"}, manage},
			{"DELETE", "/api/v1/lists/{list}", nil, manage},
			{"POST", "/api/v1/lists/{list}/properties", ListPropertiesIn{[]string{"new"}}, manage},
			{"DELETE", "/api/v1/lists/{list}/properties/size", nil, manage},
			{"GET", "/api/v1/lists/{list}/rows", nil, read + limited},
			{"POST", "/api/v1/lists/{list}/rows", ListRowNew{Label: "New", Data: map[string]string{"village": "Hat"}}, edit + limited},
			{"GET", "/api/v1/lists/{list}/rows/{mine}", nil, read + limited},
			{"GET", "/api/v1/lists/{list}/rows/{theirs}", nil, read},
			{"PATCH", "/api/v1/lists/{list}/rows/{mine}", ListRowIn{Version: 1, Data: map[string]string{"size": "9"}}, edit + limited},
			{"PATCH", "/api/v1/lists/{list}/rows/{theirs}", ListRowIn{Version: 1, Data: map[string]string{"size": "9"}}, edit},
			{"DELETE", "/api/v1/lists/{list}/rows/{mine}", nil, edit + limited},
			{"DELETE", "/api/v1/lists/{list}/rows/{theirs}", nil, edit},
			{"POST", "/api/v1/lists/{list}/rows/{mine}/restore", nil, edit + limited},
			{"POST", "/api/v1/lists/{list}/rows/{theirs}/restore", nil, edit},
			{"POST", "/api/v1/lists/{list}/rows/{mine}/settle", ListRowIn{Version: 1}, edit + limited},
			{"POST", "/api/v1/lists/{list}/rows/{theirs}/settle", ListRowIn{Version: 1}, edit},
			{"GET", "/api/v1/lists/{list}/rows/{mine}/history", nil, read + limited},
			{"GET", "/api/v1/lists/{list}/rows/{theirs}/history", nil, read},
			{"POST", "/api/v1/lists/{list}/assign", ListAssignIn{Rows: []string{id.New()}}, edit + limited},
			{"POST", "/api/v1/lists/{list}/import?format=csv&dry_run=true", nil, edit},
			{"GET", "/api/v1/lists/{list}/export?format=csv", nil, read + limited},
			{"GET", "/api/v1/lists/{list}/held", nil, read},
			{"POST", "/api/v1/lists/{list}/held/{held}/apply", ListHeldIn{}, edit},
			{"DELETE", "/api/v1/lists/{list}/held/{held}", nil, edit},
		} {
			for name, b := range people {
				c.Add(time.Second)
				// A list of their own for every call, so that no call spoils the next.
				l, mine, theirs, held := permissionList(t, s, project, ownID)
				path := strings.NewReplacer("{project}", project, "{list}", l, "{mine}", mine, "{theirs}", theirs, "{held}", held).Replace(r.path)
				var status int
				var body []byte
				if strings.Contains(path, "/import?") {
					status = b.upload(path, "label\nx\n", nil)
				} else {
					status, body = b.do(r.method, path, r.in)
				}
				if may := slices.Contains(strings.Fields(r.may), name); may != (status < 300) || !may && status != 403 && status != 404 {
					t.Errorf("%s %s as %s: %d %s", r.method, r.path, name, status, body)
				}
			}
			if err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
				_, err := tx.Exec(`UPDATE lists SET deleted_at = 1 WHERE deleted_at IS NULL`)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}

		// Someone with limited rows gets them everywhere, and nothing about the others.
		l, mine, _, _ := permissionList(t, s, project, ownID)
		// A designer sees what a form needs, and nothing that tells about rows.
		var names []map[string]any
		people["designer"].ok("GET", "/api/v1/projects/"+project+"/list-names", nil, &names)
		if len(names) != 1 || names[0]["id"] != l || names[0]["title"] != "L" || fmt.Sprint(names[0]["properties"]) != "[village size]" || len(names[0]) != 4 {
			t.Errorf("a designer sees %v", names)
		}
		for _, b := range []*browser{own, match} {
			var page ListRows
			b.ok("GET", "/api/v1/lists/"+l+"/rows", nil, &page)
			var out ListOut
			b.ok("GET", "/api/v1/lists/"+l, nil, &out)
			_, file := b.do("GET", "/api/v1/lists/"+l+"/export?format=csv", nil)
			if len(page.Rows) != 1 || page.Rows[0].ID != mine || out.Rows != nil || out.Held != nil || strings.Contains(string(file), "Theirs") || !strings.Contains(string(file), "Mine") {
				t.Errorf("%+v %+v %s", page, out, file)
			}
		}
		own.fails("PATCH", "/api/v1/lists/"+l+"/rows/"+mine, ListRowIn{Version: 1, Data: map[string]string{"x": ""}}, "data.x:property_unknown")
		match.fails("PATCH", "/api/v1/lists/"+l+"/rows/"+mine, ListRowIn{Version: 1, Data: map[string]string{"village": "Char"}}, "outside_rows")
	})
}

// permissionList makes a list with a row that belongs to a person and is in the village Hat, a row
// that is neither, and a change that waits.
func permissionList(t *testing.T, s *site.Site, project, owner string) (list, mine, theirs, held string) {
	t.Helper()
	l := store.List{ID: id.New(), Project: project, Name: "l" + id.New(), Title: "L", Properties: []string{"village", "size"}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
	row := func(label, village, owner string) store.EntityWrite {
		return store.EntityWrite{Row: store.Entity{ID: id.New(), Label: label, Version: 1, Data: map[string]string{"village": village}, Owner: owner, CreatedAt: 1, UpdatedAt: 1},
			Step: store.EntityVersion{Action: "create", Source: "person", At: 1}}
	}
	rows := []store.EntityWrite{row("Mine", "Hat", owner), row("Theirs", "Char", "")}
	held = id.New()
	err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
		if err := tx.CreateList(l); err != nil {
			return err
		}
		if err := tx.SaveEntities(l, rows); err != nil {
			return err
		}
		return tx.AddEntityChange(store.EntityChange{ID: held, List: l.ID, Row: id.New(), State: store.ChangeWaiting, Reason: "create", Update: true, Base: 1, Label: "Held", Data: map[string]string{}, HeldAt: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	return l.ID, rows[0].Row.ID, rows[1].Row.ID, held
}

// A long import is saved in portions, and each is checked. If the person loses the right in the middle,
// what is there stays, and they and the audit log are told that it is not everything.
func TestAnImportThatHasToStopSaysSo(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		l, _, _, _ := permissionList(t, s, project, "")
		_, who := testkit.Person(t, s, "Mita Roy", "data-manager", project)
		may, err := authz.Decide(who, authz.ListEdit, project)
		if err != nil {
			t.Fatal(err)
		}
		var file strings.Builder
		file.WriteString("label\n")
		for i := range 2500 {
			fmt.Fprintf(&file, "Row %d\n", i)
		}
		saved := 0
		ctx := store.Checked(t.Context(), func(*store.Tx) error {
			if saved++; saved > 2 {
				return authz.ErrDenied
			}
			return nil
		})
		_, err = entities.Service{Site: s}.Import(ctx, may, l, strings.NewReader(file.String()), entities.ImportOptions{Format: "csv"}, "")
		if p := problemFor(err); p.Code != "import_stopped" || p.Status != http.StatusConflict {
			t.Errorf("%+v from %v", p, err)
		}
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var list ListOut
		owner.ok("GET", "/api/v1/lists/"+l, nil, &list)
		if *list.Rows != 2002 {
			t.Errorf("%d rows", *list.Rows)
		}
		if e := strings.ReplaceAll(string(owner.logged("list.import_stopped").Details), " ", ""); !strings.Contains(e, `"created":2000`) {
			t.Errorf("the audit log says %s", e)
		}

		// Refused before the first portion, nothing is there, and the answer is the plain reason.
		saved = 2
		_, err = entities.Service{Site: s}.Import(ctx, may, l, strings.NewReader(file.String()), entities.ImportOptions{Format: "csv"}, "")
		if p := problemFor(err); p.Code != "not_allowed" {
			t.Errorf("%+v from %v", p, err)
		}
	})
}
