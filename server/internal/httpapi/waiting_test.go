// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestWhatWaits: the overview tells each person what they can decide, and nothing about the rest.
func TestWhatWaits(t *testing.T) {
	eachRecords(t, func(w *records) {
		other := testkit.Project(w.t, w.s, "Other")
		w.send(w.karim, "c", `{"name":"Mithu","district":"Rangpur"}`)
		held := w.send(w.rina, "d", `{"name":"Ratan","district":"Dhaka"}`)
		gone := w.send(w.rina, "e", `{"name":"Shila","district":"Dhaka"}`)
		karim := w.addDevice(w.karim.Account, "Phone")
		w.addDevice(w.rina.Account, "Phone")
		lead, _ := testkit.Person(w.t, w.s, "Lead Person", "supervisor", w.project)
		again := func() *browser { // sessions end within the time that passes here
			b := w.browser()
			b.ok("POST", "/api/v1/login", LoginIn{Email: lead.Email, Password: testkit.Password}, nil)
			return b
		}
		again().ok("POST", "/api/v1/projects/"+w.project+"/messages", MessageNew{To: "people", People: []string{w.karim.Account, w.rina.Account}, Body: "Tomorrow we meet at the school at ten, please bring the lists of all villages.\nThank you"}, nil)
		list := store.List{ID: id.New(), Project: w.project, Name: "homes", Title: "Homes", Properties: []string{}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
		now := w.clk.Now().UnixMilli()
		w.write(func(t *store.Tx) error {
			row := func(clash bool) store.EntityWrite {
				return store.EntityWrite{Row: store.Entity{ID: id.New(), Label: "Home", Version: 1, Data: map[string]string{}, Conflict: clash, CreatedAt: 1, UpdatedAt: 1},
					Step: store.EntityVersion{Action: "create", Source: "person", At: 1}}
			}
			change := func(until int64) store.EntityChange {
				return store.EntityChange{ID: id.New(), List: list.ID, Row: id.New(), State: store.ChangeWaiting, Reason: "earlier", Update: true, Base: 1, Data: map[string]string{}, HeldAt: 1, ExpiresAt: until}
			}
			return errors.Join(
				t.SetConflict(w.a, true, now), t.SetConflict(w.b, true, now),
				t.SetQuarantine(held, "device_revoked", now),
				t.SetConflict(gone, true, now), t.SetDeleted(gone, now, now),
				t.CreateList(list), t.SaveEntities(list, []store.EntityWrite{row(true), row(false)}),
				t.AddEntityChange(change(now)), t.AddEntityChange(change(now+int64(time.Hour/time.Millisecond)*24*30)),
				t.CheckIn(karim, "0.0.9", "", store.Checkin{At: now, FreeBytes: 5 << 20}),
			)
		})
		w.clk.Add(25 * time.Hour)
		waits := func(b *browser) []string {
			var out []WaitingOut
			b.ok("GET", "/api/v1/waiting", nil, &out)
			got := []string{}
			for _, x := range out {
				if x.Project != w.project {
					w.t.Errorf("another project: %+v", x)
				}
				got = append(got, fmt.Sprint(x.Kind, " ", x.Name, " ", x.Count))
			}
			return got
		}
		all := []string{"aside household 1", "conflicts household 2", "devices  1", "list Homes 2"}
		for name, x := range map[string]struct {
			b    *browser
			want []string
		}{
			"owner":           {w.as("Own Er", authz.RoleOwner, ""), all},
			"supervisor":      {w.as("Super Visor", "supervisor", w.project), all},
			"the sender":      {again(), append(slices.Clone(all), "message Tomorrow we meet at the school at ten, please bring the… 2")},
			"data manager":    {w.as("Mina Roy", "data-manager", w.project), []string{all[0], all[1], all[3]}},
			"form designer":   {w.as("De Signer", "form-designer", w.project), []string{}},
			"collector":       {w.as("Col Lector", "collector", w.project), []string{}},
			"neighbour":       {w.as("Neigh Bour", "project-manager", other), []string{}},
			"nobody":          {w.as("No Body", "", ""), []string{}},
			"only of Rangpur": {w.limited("Limited Person", "data-manager"), []string{"conflicts household 1"}},
		} {
			if got := waits(x.b); !slices.Equal(got, x.want) {
				w.t.Errorf("%s: %q, want %q", name, got, x.want)
			}
		}
	})
}
