// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestMessagesOverHTTP(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project, other := testkit.Project(t, s, "Mine"), testkit.Project(t, s, "Other")
		kamal, _ := testkit.Person(t, s, "Kamal", "collector", project)
		path := "/api/v1/projects/" + project + "/messages"
		b := w.as("Super Visor", "supervisor", project)
		var one, all, role MessageOut
		collector := "collector"
		b.ok("POST", path, MessageNew{To: "everyone", Title: "Today", Body: "Come at ten."}, &all)
		b.ok("POST", path, MessageNew{To: "people", People: []string{kamal.ID}, Body: "Well done."}, &one)
		b.ok("POST", path, MessageNew{To: "role", Role: collector, Body: "Well done."}, &role)
		if !slices.Equal(one.Names, []string{"Kamal"}) || one.FromName != "Super Visor" || one.At != c.Now().UnixMilli() || all.To != "everyone" || all.Title != "Today" || role.Role != collector || role.People != 1 {
			t.Errorf("%+v %+v %+v", one, all, role)
		}
		b.fails("POST", path, MessageNew{To: "everyone", Body: " "}, "body:message_length")
		b.fails("POST", path, MessageNew{To: "everyone", Body: "x", Title: strings.Repeat("a", 121)}, "title:title_invalid")
		b.fails("POST", path, MessageNew{Body: "x"}, "to:not_available")
		b.fails("POST", path, MessageNew{To: "people", Body: "x"}, "people:required")
		b.fails("POST", path, MessageNew{To: "people", Body: "x", People: []string{id.New()}}, "people:person_invalid")
		b.fails("POST", path, MessageNew{To: "role", Body: "x", Role: "analyst"}, "role:role_empty")
		var detail MessageDetail
		b.ok("GET", path+"/"+one.ID, nil, &detail)
		if detail.Message.Body != "Well done." || len(detail.Receivers) != 1 || detail.Receivers[0] != (ReceiverOut{ID: kamal.ID, Name: "Kamal"}) {
			t.Errorf("%+v", detail)
		}
		b.fails("GET", path+"/x", nil, "not_found")
		b.fails("GET", path+"?before=x", nil, "before:cursor_invalid")
		var page MessagePage
		b.ok("GET", path, nil, &page)
		if len(page.Messages) != 3 || page.More {
			t.Errorf("%+v", page)
		}
		b.ok("DELETE", path+"/"+one.ID, nil, nil)
		b.fails("DELETE", path+"/"+one.ID, nil, "not_found")
		b.fails("DELETE", path+"/x", nil, "not_found")

		// A supervisor of two projects cannot reach into one through the other.
		neighbour := w.as("Neigh Bour", "supervisor", other)
		neighbour.fails("DELETE", "/api/v1/projects/"+other+"/messages/"+all.ID, nil, "not_found")
		neighbour.fails("GET", "/api/v1/projects/"+other+"/messages/"+all.ID, nil, "not_found")

		for _, role := range []string{"project-manager", "supervisor", "data-manager", "analyst", "form-designer", "collector", "viewer", "live-host"} {
			b := w.as("As "+role, role, project)
			may := slices.Contains([]string{"project-manager", "supervisor"}, role)
			var sent MessageOut
			c.Add(time.Minute) // within the limit of requests for a stranger's address
			for _, call := range []struct {
				method, path string
				in           any
			}{{"GET", path, nil}, {"POST", path, MessageNew{To: "everyone", Body: "x"}}, {"GET", path + "/" + all.ID, nil}, {"DELETE", path + "/" + all.ID, nil}} {
				if !may {
					b.fails(call.method, call.path, call.in, "not_allowed")
				} else if call.method != "DELETE" {
					b.ok(call.method, call.path, call.in, nil)
				}
			}
			if may {
				b.ok("POST", path, MessageNew{To: "everyone", Body: "x"}, &sent)
				b.ok("DELETE", path+"/"+sent.ID, nil, nil)
			}
		}
	})
}

// TestMessagesWithinRowLimits checks that a supervisor of one district neither reads nor sends nor
// takes back messages for another.
func TestMessagesWithinRowLimits(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		project := testkit.Project(t, s, "Water")
		dhaka, _ := testkit.Person(t, s, "Karim", "collector", project)
		sylhet, _ := testkit.Person(t, s, "Nila", "collector", project)
		lead, _ := testkit.Person(t, s, "Lead", "", "")
		w.lives(dhaka.ID, "Dhaka")
		w.lives(sylhet.ID, "Sylhet")
		w.lives(lead.ID, "Dhaka")
		w.holds(lead.ID, "supervisor", project, byDistrict, 0)
		path := "/api/v1/projects/" + project + "/messages"
		manager, b := w.as("Mina", "project-manager", project), w.signIn(lead)

		to := func(body string, people ...string) MessageNew {
			return MessageNew{To: "people", People: people, Body: body}
		}
		var all, near, both, far, mine MessageOut
		manager.ok("POST", path, MessageNew{To: "everyone", Body: "for all"}, &all)
		manager.ok("POST", path, to("for Karim", dhaka.ID), &near)
		manager.ok("POST", path, to("for both", dhaka.ID, sylhet.ID), &both)
		manager.ok("POST", path, to("for Nila", sylhet.ID), &far)

		b.fails("POST", path, MessageNew{To: "everyone", Body: "x"}, "to:person_needed")
		b.fails("POST", path, MessageNew{To: "role", Role: "collector", Body: "x"}, "to:person_needed")
		b.fails("POST", path, to("x", dhaka.ID, sylhet.ID), "people:person_outside")
		b.ok("POST", path, to("from me", dhaka.ID), &mine)
		// Of a message to people of two districts, the names of the other one stay hidden.
		var detail MessageDetail
		b.ok("GET", path+"/"+both.ID, nil, &detail)
		if m := detail.Message; m.People != 2 || !slices.Equal(m.Names, []string{"Karim"}) || len(detail.Receivers) != 1 || detail.Receivers[0].ID != dhaka.ID {
			t.Errorf("%+v", detail)
		}
		b.fails("GET", path+"/"+far.ID, nil, "not_found")
		// Karim moves away. What was sent to him before stays readable for the one who sent it.
		sees := func(want ...string) {
			t.Helper()
			var page MessagePage
			b.ok("GET", path, nil, &page)
			got := []string{}
			for _, m := range page.Messages {
				got = append(got, m.ID)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("sees %v, want %v", got, want)
			}
		}
		sees(mine.ID, both.ID, near.ID, all.ID)
		b.fails("DELETE", path+"/"+far.ID, nil, "not_found")
		b.fails("DELETE", path+"/"+both.ID, nil, "not_allowed")
		b.fails("DELETE", path+"/"+all.ID, nil, "not_allowed")
		w.lives(dhaka.ID, "Khulna")
		sees(mine.ID, all.ID)
		b.ok("GET", path+"/"+mine.ID, nil, &detail)
		if len(detail.Receivers) != 1 {
			t.Errorf("%+v", detail)
		}
		b.fails("DELETE", path+"/"+near.ID, nil, "not_found")
		b.ok("DELETE", path+"/"+mine.ID, nil, nil)
		w.lives(dhaka.ID, "Dhaka")
		b.ok("DELETE", path+"/"+near.ID, nil, nil)

		// Without a district of their own nobody is covered, not those without one either.
		w.lives(lead.ID, "")
		w.lives(dhaka.ID, "")
		sees(all.ID)
		b.fails("POST", path, to("x", dhaka.ID), "people:person_outside")
	})
}
