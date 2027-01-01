// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !race

package httpapi

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestLongListsAreFast fills a list with 50,000 rows and asks for pages of it over HTTP. The race
// detector slows everything down many times over, so this file is not part of tests that use it.
func TestLongListsAreFast(t *testing.T) {
	if testing.Short() {
		t.Skip("fills a list with 50,000 rows")
	}
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Mine")
		b := w.as("Mita Roy", "data-manager", project)
		var l ListOut
		b.ok("POST", "/api/v1/projects/"+project+"/lists", ListNew{Name: "households", Properties: []string{"code", "village", "phone", "size"}}, &l)
		list := "/api/v1/lists/" + l.ID
		const rows = 50_000
		var file strings.Builder
		file.WriteString("code,label,village,phone,size\n")
		for i := range rows {
			fmt.Fprintf(&file, "H%05d,পরিবার %d,গ্রাম %d,017%08d,%d\n", i, i*7919%rows, i%200, i*31, i%9)
		}
		start := time.Now()
		var res ListImportOut
		if status := b.upload(list+"/import?format=csv&key=code", file.String(), &res); status != 200 || res.Created != rows {
			t.Fatalf("%d %+v", status, res)
		}
		t.Logf("import of %d rows: %v", rows, time.Since(start).Round(time.Millisecond))

		// A season's records that nobody has reviewed yet, each with a new row, and some changes that came
		// before their row.
		const waiting = 20_000
		err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
			for i := range waiting {
				h := store.EntityChange{ID: id.New(), List: l.ID, Row: id.Random(), State: store.ChangeWaiting, Reason: "approval", Create: true, Label: "New", Data: map[string]string{"size": "1"}, HeldAt: 1}
				if i%10 == 0 {
					h.Reason, h.Create, h.Update, h.Base, h.Branch, h.ExpiresAt = "create", false, true, 1, id.Random(), 1
				}
				if err := tx.AddEntityChange(h); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		var page ListRows
		b.ok("GET", list+"/rows?q=49999&limit=1", nil, &page)
		middle := page.Rows[0]
		limited, _ := w.limited("Some Rows", "data-manager", project, authz.Rows{Kind: "match", Field: "village", Property: "area"}, map[string]string{"area": "গ্রাম 7"})
		b.ok("GET", list+"/rows?limit=200", nil, &page)
		for range 20 {
			c.Add(time.Second)
			b.ok("GET", list+"/rows?limit=200&after="+page.Next, nil, &page)
		}
		// most is what a person may have to wait, with some room for a busy machine. Pages have to be
		// quick; looking for something rare means going through the whole list.
		const pages, searches = 50 * time.Millisecond, 250 * time.Millisecond
		for _, q := range []struct {
			name, path string
			who        *browser
			rows       int
			most       time.Duration
		}{
			{"first page", list + "/rows?limit=50", b, 50, pages},
			{"a page of 200", list + "/rows?limit=200", b, 200, pages},
			{"page 21", list + "/rows?limit=200&after=" + page.Next, b, 200, pages},
			{"newest first", list + "/rows?limit=50&sort=newest", b, 50, pages},
			{"a common word", list + "/rows?limit=50&q=" + url.QueryEscape("পরিবার"), b, 50, pages},
			{"rows of nobody", list + "/rows?limit=50&owner=none", b, 50, pages},
			{"conflicts", list + "/rows?limit=50&conflict=true", b, 0, pages},
			{"deleted rows", list + "/rows?limit=50&deleted=true", b, 0, pages},
			{"one row by its ID", list + "/rows?q=" + middle.ID, b, 1, pages},
			{"history", list + "/rows/" + middle.ID + "/history", b, -1, pages},
			{"changes that wait", list + "/held", b, -1, pages},
			{"a rare word", list + "/rows?limit=50&q=H49999", b, 1, searches},
			{"a word that is not there", list + "/rows?limit=50&q=nothing", b, 0, searches},
			{"rows with a value", list + "/rows?limit=50&p.code=H49999", b, 1, searches},
			{"first page of a limited role", list + "/rows?limit=50", limited, 50, searches},
			{"the lists with their counts", "/api/v1/projects/" + project + "/lists", b, -1, searches},
		} {
			best := time.Hour
			for range 7 {
				c.Add(time.Second)
				page = ListRows{}
				start := time.Now()
				status, body := q.who.do("GET", q.path, nil)
				best = min(best, time.Since(start))
				if status != 200 {
					t.Fatalf("%s: %d %s", q.name, status, body)
				}
				if got := strings.Count(string(body), `"deleted_at":0`); q.rows >= 0 && got != q.rows {
					t.Fatalf("%s: %d rows, want %d", q.name, got, q.rows)
				}
			}
			t.Logf("%-30s %v", q.name, best.Round(10*time.Microsecond))
			if best > q.most {
				t.Errorf("%s took %v, want at most %v", q.name, best, q.most)
			}
		}

		// While every row is brought up to date, nobody else can save anything, and they give up after 30
		// seconds. It takes 1 to 3 seconds on a machine that is not busy with other tests as well.
		const most = 20 * time.Second
		for _, q := range []struct {
			name, method, path string
			in                 any
		}{
			{"a column decides who gets a row", "PUT", list, ListIn{Title: "Households", Settings: store.ListSettings{Access: "match", Property: "village", PersonProperty: "area"}}},
			{"it can hold several values", "PUT", list, ListIn{Title: "Households", Settings: store.ListSettings{Access: "both", Property: "village", PersonProperty: "area", Several: true}}},
			{"a column is removed", "DELETE", list + "/properties/phone?confirm=true", nil},
			{"a column comes back", "POST", list + "/properties", ListPropertiesIn{Names: []string{"phone"}}},
		} {
			c.Add(time.Second)
			start := time.Now()
			b.ok(q.method, q.path, q.in, nil)
			took := time.Since(start)
			t.Logf("%-30s %v", q.name, took.Round(time.Millisecond))
			if took > most {
				t.Errorf("%s took %v, want at most %v", q.name, took, most)
			}
		}
	})
}
