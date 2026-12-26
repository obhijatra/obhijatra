// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

type listVector struct {
	Name    string
	Rows    []vectorRow
	Records []struct {
		Form, XML string
		Change    struct {
			Row, Label, Branch string
			Create, Update     bool
			Values             map[string]string
			Base, Trunk        int64
		}
	}
	File      []string
	Meanwhile []vectorRow
	Orders    [][]int
	Result    []vectorRow
}

type vectorRow struct {
	UUID, Label string
	Version     int64
	Data        map[string]string
	Conflict    bool
}

// TestListVectors takes up the records of contracts/vectors/lists.json, which the tests of the devices
// read too, and looks at what becomes of the list.
func TestListVectors(t *testing.T) {
	b, err := os.ReadFile("../../../contracts/vectors/lists.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct{ Cases []listVector }
	if err := json.Unmarshal(b, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Cases) == 0 {
		t.Fatal("no cases")
	}
	together(t, func(p *project) {
		n := 0
		for _, v := range vectors.Cases {
			for _, order := range v.Orders {
				n++
				if problem := p.follows(v, order, n); problem != "" {
					t.Errorf("%s, in the order %v: %s", v.Name, order, problem)
				}
			}
		}
	})
}

// follows plays one case in the n-th project.
func (p *project) follows(v listVector, order []int, n int) (problem string) {
	// Every case has the same IDs, but a server has each only once.
	const all = "-4000-8000-"
	mine := fmt.Sprintf("-4%03d-8000-", n)
	own := func(text string) string { return strings.ReplaceAll(text, all, mine) }
	p.project = testkit.Project(p.t, p.s, "Trees")
	_, p.collector = testkit.Person(p.t, p.s, fmt.Sprint("Karim Ali ", n), "collector", p.project)
	p.collector.Device = "phone"
	_, p.designer.Who = testkit.Person(p.t, p.s, fmt.Sprint("Rina Das ", n), "form-designer", p.project)
	versions := map[string]string{}
	for _, name := range []string{"entity-new.xml", "entity-change.xml"} {
		p.form = ""
		p.publish(testForm(p.t, "../../../../conformance/forms/"+name))
		versions[name] = p.version
	}
	var l store.List
	p.must(p.s.DB.Read(ctx, func(t *store.Tx) error {
		ls, err := t.Lists([]string{p.project}, false)
		l = ls[0]
		return err
	}))
	saves := func(rows []vectorRow, after int64) {
		var writes []store.EntityWrite
		for _, r := range rows {
			e := store.Entity{ID: own(r.UUID), Label: r.Label, Version: max(r.Version, after+1), Data: r.Data, CreatedAt: 1, UpdatedAt: 1}
			writes = append(writes, store.EntityWrite{Row: e, Step: store.EntityVersion{Action: "update", Source: "person", At: 1}, Was: after})
		}
		p.must(p.s.DB.Write(ctx, func(t *store.Tx) error { return t.SaveEntities(l, writes) }))
	}
	saves(v.Rows, 0)
	if len(v.Meanwhile) > 0 {
		saves(v.Meanwhile, v.Rows[0].Version)
	}
	for _, i := range order {
		r := v.Records[i]
		in := p.reads(versions[r.Form], own(r.XML))
		c := r.Change
		want := xform.EntityChange{List: "trees", ID: own(c.Row), Create: c.Create, Update: c.Update, Label: c.Label, Values: c.Values, Base: c.Base, Trunk: c.Trunk, Branch: own(c.Branch)}
		if got := in.Record.Entities; len(got) != 1 || fmt.Sprintf("%+v", got[0]) != fmt.Sprintf("%+v", want) {
			return fmt.Sprintf("record %d asks for %+v, want %+v", i, got, want)
		}
		p.arrives(versions[r.Form], own(r.XML))
	}
	var got []vectorRow
	p.must(p.s.DB.Read(ctx, func(t *store.Tx) error {
		return t.EachEntity(l, store.EveryRow(), store.EntityQuery{}, func(e store.Entity, _ store.EntityCursor) error {
			got = append(got, vectorRow{strings.ReplaceAll(e.ID, mine, all), e.Label, e.Version, e.Data, e.Conflict})
			return nil
		})
	}))
	slices.SortFunc(got, func(a, b vectorRow) int { return strings.Compare(a.UUID, b.UUID) })
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", v.Result) {
		return fmt.Sprintf("the list is %+v, want %+v", got, v.Result)
	}
	return ""
}
