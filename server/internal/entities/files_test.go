// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func (p *place) importFile(file string, o ImportOptions) (ImportResult, error) {
	if o.Format == "" {
		o.Format = "csv"
	}
	return p.Import(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, strings.NewReader(file), o, "")
}

// imports checks a dry run and then the import, which must report the same.
func (p *place) imports(file string, o ImportOptions, want string) ImportResult {
	p.Helper()
	o.DryRun = true
	seq := p.seq()
	dry, err := p.importFile(file, o)
	p.must(err)
	if dry.Applied || p.seq() != seq {
		p.Error("a dry run changed something")
	}
	o.DryRun = false
	res, err := p.importFile(file, o)
	p.must(err)
	if got := count(res); got != want || count(dry) != want {
		p.Errorf("%s, and %s in the dry run; want %s; %v", got, count(dry), want, res.Problems)
	}
	if res.Preview == nil || len(res.Preview) > 0 || len(dry.Preview) != min(MaxPreview, dry.Created+dry.Updated) {
		p.Errorf("previews of %d and %d rows", len(res.Preview), len(dry.Preview))
	}
	return res
}

// A dry run says what each row would change, by the names the person knows.
func TestImportPreview(t *testing.T) {
	each(t, func(p *place) {
		p.add("Rina", vals{"size": "1", "village": "Hat"}, "")
		res, err := p.importFile("label,size,village\nRina,2,\nSalma,"+strings.Repeat("ক", 250)+",Char\nRina,3,x\n", ImportOptions{Key: "label", DryRun: true})
		p.must(err)
		long := strings.Repeat("ক", 200) + "…"
		want := []ImportRow{
			{2, false, "Rina", []ImportChange{{"size", "1", "2"}, {"village", "Hat", ""}}},
			{3, true, "Salma", []ImportChange{{"label", "", "Salma"}, {"size", "", long}, {"village", "", "Char"}}},
		}
		if !reflect.DeepEqual(res.Preview, want) {
			t.Errorf("%+v", res.Preview)
		}
	})
}

func count(r ImportResult) string {
	return fmt.Sprintf("%d: %d+ %d~ %d= %d!", r.Rows, r.Created, r.Updated, r.Unchanged, r.Refused)
}

func (p *place) seq() (n int64) {
	p.Helper()
	p.read(func(t *store.Tx) error { return t.Row(`SELECT MAX(c.seq) FROM changes c`, nil, &n) })
	return n
}

func (p *place) export(who authz.Principal, format string, q Query) string {
	p.Helper()
	f, err := p.Export(ctx, p.may(who, authz.ListRead), p.list.ID, q, format, "")
	p.must(err)
	b, err := io.ReadAll(f)
	p.must(errors.Join(err, f.Close()))
	if int64(len(b)) != f.Size {
		p.Errorf("size %d, but %d bytes", f.Size, len(b))
	}
	return string(b)
}

func TestImportFormats(t *testing.T) {
	each(t, func(p *place) {
		for name, file := range map[string]string{
			"comma":        "label,village,size\nRina,\"Char, north\",4\nSalma,Hat,\n",
			"mark":         "\xEF\xBB\xBFlabel,village,size\nRina,\"Char, north\",4\nSalma,Hat,\n",
			"semicolon":    "label;village;size\r\nRina;Char, north;4\r\nSalma;Hat;\r\n",
			"tab":          "label\tvillage\tsize\nRina\tChar, north\t4\nSalma\tHat\t",
			"other_order":  "size,LABEL,Village,notes\n4,Rina,\"Char, north\",x\n,Salma,Hat,y\n,,,\n\n",
			"short_rows":   "label,village,size\nRina,\"Char, north\",4\nSalma,Hat\n",
			"quoted_heads": "\"label\",\"village\",\"size\"\n\"Rina\",\"Char, north\",\"4\"\nSalma,Hat,\n",
		} {
			p.list = p.newList(name, store.ListSettings{}, "village", "size")
			if res := p.imports(file, ImportOptions{}, "2: 2+ 0~ 0= 0!"); !res.Applied {
				t.Errorf("%s: not applied", name)
			}
			if got := p.rows(p.manager, Query{Values: vals{"village": "Char, north", "size": "4"}}); !slices.Equal(got, []string{"Rina"}) {
				t.Errorf("%s: %q", name, got)
			}
			if got := p.rows(p.manager, Query{Values: vals{"village": "Hat", "size": ""}}); !slices.Equal(got, []string{"Salma"}) {
				t.Errorf("%s: %q", name, got)
			}
		}
	})
}

func TestImportRefusesFiles(t *testing.T) {
	each(t, func(p *place) {
		for _, c := range []struct {
			file string
			o    ImportOptions
			want Refused
		}{
			{"", ImportOptions{}, Refused{"file", "file_empty"}},
			{"\xFF\xFEl\x00", ImportOptions{}, Refused{"file", "not_utf8"}},
			{"label,\xE9t\xE9\nx,y", ImportOptions{}, Refused{"file", "not_utf8"}},
			{"label,\"village\nx,y", ImportOptions{}, Refused{"file", "file_broken"}},
			{"label,size,Size\nx,1,2", ImportOptions{}, Refused{"map.2", "column_twice"}},
			{"label,size\nx,1", ImportOptions{Columns: map[int]string{2: "size"}}, Refused{"map.2", "column_unknown"}},
			{"label,size\nx,1", ImportOptions{Columns: map[int]string{1: "colour"}}, Refused{"map.1", "property_unknown"}},
			{"label,size\nx,1", ImportOptions{Key: "colour"}, Refused{"key", "property_unknown"}},
			{"label,size\nx,1", ImportOptions{Key: "phone"}, Refused{"key", "key_column_missing"}},
			{"label,size\nx,1", ImportOptions{Format: "xlsx"}, Refused{"format", "choice"}},
			{"{}", ImportOptions{Format: "geojson"}, Refused{"format", "geometry_missing"}},
			{"label\n" + strings.Repeat("a\n", MaxImport+1), ImportOptions{}, Refused{"file", "too_many_rows"}},
			{"label\n" + strings.Repeat("a\n", MaxImport+1), ImportOptions{Key: "label"}, Refused{"file", "too_many_rows"}},
		} {
			_, err := p.importFile(c.file, c.o)
			p.refused(err, c.want)
		}
		if got := p.rows(p.manager, Query{}); len(got) != 0 {
			t.Error(got)
		}
		left, err := os.ReadDir(p.Site.Blobs.Incoming())
		if err != nil || len(left) != 0 {
			t.Errorf("%d files left behind, %v", len(left), err)
		}
	})
}

func TestImportRefusesRows(t *testing.T) {
	each(t, func(p *place) {
		deleted := p.add("Gone", nil, "").ID
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, deleted, ""))
		changed := p.add("Changed", nil, "").ID
		twice := id.Random()
		file := strings.Join([]string{
			"__id,__version,label,size",
			",,Good,1",
			",,,2",
			"nonsense,,Bad,3",
			twice + ",,Once,4",
			twice + ",,Twice,5",
			deleted + ",,Gone,6",
			changed + ",7,Changed,8",
			",,\"Two\nlines\",9",
			",," + strings.Repeat("a", MaxLabel+1) + ",10",
			",,Bad,\x00",
			",,Many,11,12",
			",,Large," + strings.Repeat("a", MaxRow),
		}, "\n")
		res := p.imports(file, ImportOptions{}, "12: 3+ 0~ 0= 9!")
		want := []ImportProblem{
			{3, "label_missing", "label"}, {4, "id_invalid", "__id"}, {6, "twice_in_file", "__id"}, {7, "row_deleted", "__id"},
			{8, "row_changed", "__version"}, {11, "label_too_long", "label"}, {12, "text_invalid", "size"}, {13, "too_many_cells", ""}, {14, "row_too_large", ""},
		}
		if res.Applied || !slices.Equal(res.Problems, want) {
			t.Errorf("applied %v: %v", res.Applied, res.Problems)
		}
		if got := p.rows(p.manager, Query{}); len(got) != 1 {
			t.Error("part of a refused file was imported")
		}
		res = p.imports(file, ImportOptions{SkipRefused: true}, "12: 3+ 0~ 0= 9!")
		if got := p.rows(p.manager, Query{}); !res.Applied || !slices.Equal(got, []string{"Changed", "Good", "Once", "Two\nlines"}) {
			t.Error(got)
		}

		// A file that cannot be read to its end is refused as a whole, whatever was asked.
		for file, want := range map[string]ImportProblem{
			"label,size\nx,1\ny,\"2\n":                               {3, "file_broken", ""},
			"label,size\nx,1\ny,2\n" + strings.Repeat("a", 5*MaxRow): {4, "row_too_large", ""},
		} {
			res = p.imports(file, ImportOptions{SkipRefused: true}, count(ImportResult{Rows: want.Line - 2, Created: want.Line - 2, Refused: 1}))
			if res.Applied || res.Problems[0] != want {
				t.Errorf("%+v", res)
			}
		}
	})
}

func TestImportByKey(t *testing.T) {
	each(t, func(p *place) {
		rina := p.add("Rina", vals{"phone": "1", "size": "4", "village": "Char"}, "").ID
		p.add("Same", vals{"phone": "2"}, "")
		p.add("Same", vals{"phone": "2"}, "")
		file := "__id;phone;label;size\nignored;1;Rina;5\n;3;Salma;6\n;2;Same;1\n;;Nobody;1\n;3;Salma;7\n"
		res := p.imports(file, ImportOptions{Key: "phone", SkipRefused: true}, "5: 1+ 1~ 0= 3!")
		if want := []ImportProblem{{4, "key_ambiguous", "phone"}, {5, "key_missing", "phone"}, {6, "twice_in_file", "phone"}}; !slices.Equal(res.Problems, want) {
			t.Error(res.Problems)
		}
		p.is(rina, 2, false, vals{"phone": "1", "size": "5", "village": "Char"})
		if h := p.history(rina)[0]; h.Source != "import" || h.Name != "Mita Roy" || !slices.Equal(h.Changed, []string{"size"}) {
			t.Errorf("%+v", h)
		}
		p.imports("phone,label,size\n1,Rina,5\n3,Salma,6\n", ImportOptions{Key: "phone"}, "2: 0+ 0~ 2= 0!")
		// A column can be named by hand; by label an existing row is found too.
		p.imports("who,how many\nSalma,\nTuli,2\n", ImportOptions{Key: "label", Columns: map[int]string{0: "label", 1: "size"}}, "2: 1+ 1~ 0= 0!")
		if got := p.rows(p.manager, Query{Values: vals{"size": ""}}); !slices.Contains(got, "Salma") {
			t.Error("an empty cell did not clear the value")
		}
	})
}

// A key is the same word however it is typed: the row is changed and not made a second time.
func TestImportByAKeyTypedAnotherWay(t *testing.T) {
	each(t, func(p *place) {
		rows := []store.Entity{p.add("New", vals{"village": twoSigns}, ""), p.old("Old", vals{"village": "নীলফামার\u09a1\u09bc"})}
		file := "village,label,size\n%s,New,2\n%s,Old,3\n"
		p.imports(fmt.Sprintf(file, oneSign, "নীলফামার\u09dc"), ImportOptions{Key: "village"}, "2: 0+ 2~ 0= 0!")
		p.imports(fmt.Sprintf(file, twoSigns, "নীলফামার\u09a1\u09bc"), ImportOptions{Key: "village"}, "2: 0+ 0~ 2= 0!")
		p.is(rows[0].ID, 2, false, vals{"village": oneSign, "size": "2"})
		p.is(rows[1].ID, 2, false, vals{"village": "নীলফামার\u09dc", "size": "3"})

		res := p.imports("village,label\n"+twoSigns+",A\n"+oneSign+",B\n", ImportOptions{Key: "village", SkipRefused: true}, "2: 0+ 1~ 0= 1!")
		if want := []ImportProblem{{3, "twice_in_file", "village"}}; !slices.Equal(res.Problems, want) {
			t.Error(res.Problems)
		}
	})
}

// While an import is going on, a row from before gets another spelling of its key.
func TestAKeyTypedAnotherWayDuringAnImport(t *testing.T) {
	each(t, func(p *place) {
		row := p.old("Old", vals{"village": twoSigns})
		portions := 0
		ctx := store.Checked(ctx, func(t *store.Tx) (err error) {
			if portions++; portions == 1 {
				e := row
				e.Data = vals{"village": twoSigns, "phone": "1"}
				_, err = p.step(t, p.list, e, store.EntityVersion{Action: "update"})
			}
			return err
		})
		_, err := p.Import(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, strings.NewReader("village,label\n"+oneSign+",Same\n"), ImportOptions{Format: "csv", Key: "village"}, "")
		p.must(err)
		p.is(row.ID, 3, false, vals{"village": oneSign, "phone": "1"})
	})
}

// While an import is going on, phones and colleagues add rows, give rows a key, take it away, and delete
// rows. None of it may lead to a second row with a key of the file.
func TestListChangesDuringAnImportByKey(t *testing.T) {
	each(t, func(p *place) {
		edit := p.may(p.manager, authz.ListEdit)
		moved, gone, late := p.add("Moved", vals{"phone": "3"}, "").ID, p.add("Gone", vals{"phone": "4"}, "").ID, p.add("Late", nil, "").ID
		phone := id.Random()
		clock := p.Site.Clock
		meanwhile := sync.OnceFunc(func() {
			p.Site.Clock = clock
			p.problems(p.send("a", create(phone, "From a phone", vals{"phone": "1", "village": "Hat"})))
			p.problems(p.send("a", update(moved, 1, vals{"phone": "5"})))
			p.must(p.DeleteRow(ctx, edit, p.list.ID, gone, ""))
			_, err := p.ChangeRow(ctx, edit, p.list.ID, late, RowChange{Version: 1, Data: vals{"phone": "2"}}, "")
			p.must(err)
			p.add("One", vals{"phone": "6"}, "")
			p.add("Two", vals{"phone": "6"}, "")
		})
		// The clock is asked for the first time when the keys have been looked up.
		p.Site.Clock = func() time.Time { meanwhile(); return clock() }
		res, err := p.importFile("phone,label,size\n1,A,1\n2,B,2\n3,C,3\n4,D,4\n6,F,6\n", ImportOptions{Key: "phone"})
		p.must(err)
		if count(res) != "5: 2+ 2~ 0= 1!" || res.Problems[0] != (ImportProblem{6, "key_ambiguous", "phone"}) {
			t.Error(count(res), res.Problems)
		}
		p.is(phone, 2, false, vals{"phone": "1", "size": "1", "village": "Hat"})
		p.is(late, 3, false, vals{"phone": "2", "size": "2"})
		p.is(moved, 2, false, vals{"phone": "5"})
		if got := p.rows(p.manager, Query{}); !slices.Equal(got, []string{"A", "B", "C", "D", "Moved", "One", "Two"}) {
			t.Error(got)
		}
	})
}

// While a long import is going on, one row gives a key of the file away and another gets it, in either order
// and not at the same time. The line with the key is for the row that has it when its turn comes.
func TestKeyGoesToAnotherRowDuringAnImport(t *testing.T) {
	each(t, func(p *place) {
		loses, gives := p.add("Loses", vals{"phone": "a"}, ""), p.add("Gives", vals{"phone": "b"}, "")
		one, other := p.add("One", vals{"phone": "c"}, ""), p.add("Other", vals{"phone": "c"}, "")
		gains, gets := id.Random(), id.Random()
		// Everything before the last lines fills two portions.
		portions := 0
		ctx := store.Checked(ctx, func(t *store.Tx) (err error) {
			phone := func(e store.Entity, number string) {
				if err == nil {
					e.Data["phone"] = number
					_, err = p.step(t, p.list, e, store.EntityVersion{Action: "update"})
				}
			}
			switch portions++; portions {
			case 2:
				phone(loses, "7")
				phone(store.Entity{ID: gets, Label: "Gets", Data: vals{}}, "b")
			case 3:
				phone(store.Entity{ID: gains, Label: "Gains", Data: vals{}}, "a")
				phone(gives, "8")
				phone(other, "9")
			}
			return err
		})
		file := strings.Builder{}
		file.WriteString("phone,label,size\n")
		for i := range 2 * portionRows {
			fmt.Fprintf(&file, "new %d,New,1\n", i)
		}
		file.WriteString("a,A,5\nb,B,5\nc,C,5\n")
		res, err := p.Import(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, strings.NewReader(file.String()), ImportOptions{Format: "csv", Key: "phone", SkipRefused: true}, "")
		p.must(err)
		if got := count(res); got != "2003: 2000+ 3~ 0= 0!" || portions != 3 {
			t.Errorf("%s in %d portions, %v", got, portions, res.Problems)
		}
		p.is(gains, 2, false, vals{"phone": "a", "size": "5"})
		p.is(gets, 2, false, vals{"phone": "b", "size": "5"})
		p.is(one.ID, 2, false, vals{"phone": "c", "size": "5"})
	})
}

func TestTwoImportsOfOneFileByKey(t *testing.T) {
	each(t, func(p *place) {
		const rows = 2500
		var b strings.Builder
		b.WriteString("phone,label\n")
		for i := range rows {
			fmt.Fprintf(&b, "%d,Row %d\n", i+1, i+1)
		}
		var both sync.WaitGroup
		var created [2]int
		for i := range created {
			both.Go(func() {
				res, err := p.importFile(b.String(), ImportOptions{Key: "phone"})
				if err != nil || res.Refused > 0 {
					t.Error(count(res), err)
				}
				created[i] = res.Created
			})
		}
		both.Wait()
		var n int
		p.read(func(t *store.Tx) error {
			return t.EachEntityValue(p.list.ID, "phone", func(string, string) error { n++; return nil })
		})
		if n != rows || created[0]+created[1] != rows {
			t.Errorf("%d rows, made by %v; want %d", n, created, rows)
		}
	})
}

func TestImportManyRows(t *testing.T) {
	each(t, func(p *place) {
		var b strings.Builder
		b.WriteString("__id,label,size\n")
		first := id.Random()
		fmt.Fprintf(&b, "%s,Row 0,0\n", first)
		for i := 1; i < 2500; i++ {
			fmt.Fprintf(&b, "%s,Row %d,%d\n", id.Random(), i, i)
		}
		// A phone was faster than the office: its change waits for the row.
		p.send("a", update(first, 1, vals{"phone": "9"}))
		p.imports(b.String(), ImportOptions{}, "2500: 2500+ 0~ 0= 0!")
		p.is(first, 2, false, vals{"size": "0", "phone": "9"})
		p.imports(b.String(), ImportOptions{}, "2500: 0+ 0~ 2500= 0!")
		var logged int64
		p.read(func(t *store.Tx) error {
			return t.Row(`SELECT COUNT(*) FROM audit_log a WHERE a.action = 'list.imported'`, nil, &logged)
		})
		if logged != 1 {
			t.Errorf("%d entries in the audit log", logged)
		}
	})
}

// A list that was deleted, or that another project needs too, can be made again from its export. The rows keep
// their IDs, so that the records that name them still lead to them.
func TestImportIntoANewListKeepsTheIDs(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"phone": "1"}, "").ID
		file := "__id,label,phone\n" + row + ",Rina,1\n"
		p.must(p.DeleteList(ctx, p.may(p.manager, authz.ListManage), p.list.ID, ""))
		p.list = p.newList("households", store.ListSettings{}, "phone")
		p.imports(file, ImportOptions{}, "1: 1+ 0~ 0= 0!")
		p.problems(p.send("a", update(row, 1, vals{"phone": "2"})))
		p.is(row, 2, false, vals{"phone": "2"})
		first := p.list

		p.project = testkit.Project(t, p.Site, "Another project")
		_, p.manager = testkit.Person(t, p.Site, "Hasan Ali", "data-manager", p.project)
		p.list = p.newList("households", store.ListSettings{}, "phone")
		p.imports(file, ImportOptions{}, "1: 1+ 0~ 0= 0!")
		p.is(row, 1, false, vals{"phone": "1"})
		p.list = first
		p.is(row, 2, false, vals{"phone": "2"})
	})
}

func TestExportAndImportAgain(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("=Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		row := p.add("=1+1", vals{"village": "Char, \"north\"\nside", "phone": "+880 17", "size": "-5"}, kamal.Account)
		p.add("রিনা", vals{"village": "@x", "phone": "'=y", "size": "'plain;'=x\n\"@z\n-5"}, "")
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, p.add("Gone", nil, "").ID, ""))

		file := p.export(p.manager, "csv", Query{})
		if !strings.HasPrefix(file, "\uFEFF__id,label,village,phone,size,__version,__owner,__owner_name,__created_at,__created_by,__created_by_name,__updated_at\n"+
			row.ID+",'=1+1,\"Char, \"\"north\"\"\nside\",+880 17,-5,1,"+kamal.Account+",'=Kamal,2026-12-26T06:00:00Z,"+p.manager.Account+",Mita Roy,2026-12-26T06:00:00Z\n") ||
			!strings.Contains(file, ",রিনা,'@x,''=y,\"'plain;''=x\n'\"\"@z\n-5\",1,,,") || strings.Contains(file, "Gone") {
			t.Error(file)
		}
		p.imports(file, ImportOptions{}, "2: 0+ 0~ 2= 0!")
		p.imports(strings.Replace(file, "+880 17", "18", 1), ImportOptions{}, "2: 0+ 1~ 1= 0!")
		// The file is out of date now.
		p.imports(file, ImportOptions{}, "2: 0+ 0~ 1= 1!")

		if got := p.export(p.manager, "csv", Query{Text: "রিনা"}); strings.Count(got, "\n") != 4 { // the header, and a row with two breaks in it
			t.Error(got)
		}
		limited := p.person("Tuli", "analyst", authz.Rows{Kind: "own"}, nil)
		if got := p.export(limited, "csv", Query{}); strings.Count(got, "\n") != 1 {
			t.Error("an export ignores the limit of a role")
		}
		for format, want := range map[string]string{"xlsx": "choice", "geojson": "geometry_missing"} {
			_, err := p.Export(ctx, p.may(p.manager, authz.ListRead), p.list.ID, Query{}, format, "")
			p.refused(err, Refused{"format", want})
		}
		left, err := os.ReadDir(p.Site.Blobs.Incoming())
		if err != nil || len(left) != 0 {
			t.Errorf("%d files left behind, %v", len(left), err)
		}
	})
}

func TestGeoJSON(t *testing.T) {
	each(t, func(p *place) {
		p.must(p.AddProperties(ctx, p.may(p.manager, authz.ListManage), p.list.ID, []string{"geometry"}, ""))
		if got := p.export(p.manager, "geojson", Query{}); got != "{\"type\":\"FeatureCollection\",\"features\":[\n\n]}\n" {
			t.Errorf("%q", got)
		}
		well := p.add("Well", vals{"geometry": "23.81 90.41 8.5 4.2", "size": "2"}, "")
		p.add("Road", vals{"geometry": "23.8 90.4 0 0;23.9 90.5 0 0"}, "")
		p.add("Nowhere", vals{"geometry": "north of the school"}, "")
		file := p.export(p.manager, "geojson", Query{})
		for _, want := range []string{
			`{"type":"Feature","id":"` + well.ID + `","geometry":{"type":"Point","coordinates":[90.41,23.81,8.5]},"properties":{"label":"Well","size":"2"}}`,
			`"geometry":{"type":"LineString","coordinates":[[90.4,23.8],[90.5,23.9]]}`,
			`"geometry":null,"properties":{"geometry":"north of the school","label":"Nowhere"}`,
		} {
			if !strings.Contains(file, want) {
				t.Errorf("%s is not in %s", want, file)
			}
		}
		p.imports(file, ImportOptions{Format: "geojson"}, "3: 0+ 0~ 3= 0!")
		p.is(well.ID, 1, false, vals{"geometry": "23.81 90.41 8.5 4.2", "size": "2"})

		res := p.imports(`{"name":"wells","crs":{"x":[1]},"features":[
			{"id":7,"geometry":{"type":"Point","coordinates":[90.1,23.1]},"properties":{"title":"New","SIZE":3.0,"depth":12,"village":null,"phone":true}},
			{"geometry":{"type":"Polygon","coordinates":[[[90,23],[91,23],[91,24],[90,23]]]},"properties":{"label":"Field"}},
			{"geometry":{"type":"Polygon","coordinates":[[[90,23],[91,23],[91,24],[90,23]],[[1,1],[2,2],[3,3],[1,1]]]},"properties":{"label":"Hole"}},
			{"geometry":{"type":"Point","coordinates":[23.1,90.1]},"properties":{"label":"Turned round"}},
			{"geometry":{"type":"Point","coordinates":[190,3]},"properties":{"label":"Off the map"}},
			{"geometry":null,"properties":{"label":"No place"}},
			{"properties":null}
			],"more":1}`, ImportOptions{Format: "geojson", SkipRefused: true}, "7: 3+ 0~ 0= 4!")
		if want := []ImportProblem{{3, "geometry_unsupported", "geometry"}, {4, "geometry_unsupported", "geometry"}, {5, "geometry_unsupported", "geometry"}, {7, "label_missing", "label"}}; !slices.Equal(res.Problems, want) {
			t.Error(res.Problems)
		}
		if len(res.Columns) != 1 || res.Columns[0].Name != "depth" {
			t.Errorf("%+v", res.Columns)
		}
		if got := p.rows(p.manager, Query{Values: vals{"geometry": "23.1 90.1", "size": "3.0", "phone": "true"}}); !slices.Equal(got, []string{"New"}) {
			t.Error(got)
		}
		if got := p.rows(p.manager, Query{Values: vals{"geometry": "23 90;23 91;24 91;23 90"}}); !slices.Equal(got, []string{"Field"}) {
			t.Error(got)
		}

		for file, want := range map[string]string{"[]": "not_geojson", "{}": "not_geojson", `{"features":{}}`: "not_geojson", "": "not_geojson"} {
			_, err := p.importFile(file, ImportOptions{Format: "geojson"})
			p.refused(err, Refused{"file", want})
		}
		for _, file := range []string{`{"features":[{"properties":{"label":"x"}}`, `{"features":[{"properties":{"label":"x"}},7]}`, `{"features":[{"properties":{"label":"x"}},`} {
			res, err := p.importFile(file, ImportOptions{Format: "geojson"})
			if err != nil || res.Applied || res.Refused != 1 || res.Problems[0].Code != "file_broken" {
				t.Errorf("%s: %+v %v", file, res, err)
			}
		}
	})
}

func TestPlaces(t *testing.T) {
	for text, want := range map[string]string{
		"1 2":                      `Point [2,1]`,
		"1 2 0 0":                  `Point [2,1]`,
		" 1.5  -2.25 7 3; ":        `Point [-2.25,1.5,7]`,
		"0 0;0 1;1 1;0 0":          `Polygon [[[0,0],[1,0],[1,1],[0,0]]]`,
		"0 0;0 1;0 0":              `LineString [[0,0],[1,0],[0,0]]`,
		"":                         "",
		"1":                        "",
		"1 2 3 4 5":                "",
		"91 0":                     "",
		"0 181":                    "",
		"NaN 0":                    "",
		"1 2;north":                "",
		"1 2; ;3 4":                "",
		"1e400 0":                  "",
		"1 2 0 0 ; 3 4 0 0 ; 5 6 ": `LineString [[2,1],[4,3],[6,5]]`,
	} {
		got := ""
		if g := toGeoJSON(text); g != nil {
			got = g.Type + " " + string(g.Coordinates)
		}
		if got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

// Whatever is in a file, reading it ends with rows or a named problem.
func FuzzTables(f *testing.F) {
	l := store.List{Name: "x", Properties: []string{"size", GeometryProperty}}
	f.Add("label,size\nx,1\n")
	f.Add("\"a\";b\n\"x\ny\";'=1\n")
	f.Add(`{"features":[{"id":1,"geometry":{"type":"Point","coordinates":[1,2]},"properties":{"size":[1]}}]}`)
	f.Fuzz(func(t *testing.T, file string) {
		c, err := newCSV(strings.NewReader(file), l, nil)
		if err == nil {
			readAll(t, c, len(file))
		} else if _, ok := err.(Refused); !ok {
			t.Fatal(err)
		}
		g, err := newGeoJSON(strings.NewReader(file), l)
		if err == nil {
			readAll(t, g, len(file))
		} else if _, ok := err.(Refused); !ok {
			t.Fatal(err)
		}
	})
}

func readAll(t *testing.T, from table, most int) {
	for range most + 1 {
		_, err := from.next()
		var b broken
		if errors.Is(err, io.EOF) || errors.As(err, &b) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("reading does not end")
}
