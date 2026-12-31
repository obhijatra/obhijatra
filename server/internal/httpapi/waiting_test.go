// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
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
				backup.SaveLock(t, backup.Lock{Kind: "key", Since: now}, now, backup.Asked{By: authz.System}, w.s.ID),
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

// Whoever looks after the server hears that browsers will soon refuse its certificate, and nobody else does.
func TestTheCertificateEndsSoon(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	owner, auditor := w.as("Own Er", authz.RoleOwner, ""), w.as("Audi Tor", "auditor", "")
	told := func(b *browser) []WaitingOut {
		var out []WaitingOut
		b.ok("GET", "/api/v1/waiting", nil, &out)
		return out
	}
	var out ServerOut
	if owner.ok("GET", "/api/v1/server", nil, &out); len(told(owner)) != 0 || out.Certificate != nil || out.Office != nil {
		t.Errorf("nothing here encrypts: %+v", out)
	}
	is := CertificateOut{Until: c.Now().Add(48 * time.Hour).UnixMilli()}
	w.api.Certificate = func() CertificateOut { return is }
	office := OfficeOut{Page: "http://192.168.1.10", Name: "Obhijatra 192.168.1.10", Fingerprint: "AA:BB", Elsewhere: true}
	w.api.Office = func() OfficeOut { return office }
	if got := told(owner); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	is.Late = true
	if got := told(owner); !slices.Equal(got, []WaitingOut{{Kind: "certificate", Count: is.Until}}) {
		t.Errorf("%+v", got)
	}
	if got := told(auditor); len(got) != 0 {
		t.Errorf("somebody hears it who can do nothing about it: %+v", got)
	}
	if owner.ok("GET", "/api/v1/server", nil, &out); out.Certificate == nil || *out.Certificate != is || out.Office == nil || *out.Office != office {
		t.Errorf("%+v", out)
	}
}

// Whoever looks after the server hears that its disk is getting full, and nobody else does.
func TestDiskGettingFull(t *testing.T) {
	eachRecords(t, func(w *records) {
		free := int64(0)
		w.s.Config.KeepFree, w.s.Free = 2e9, func(string) (int64, error) { return free, nil }
		owner, manager := w.as("Own Er", authz.RoleOwner, ""), w.as("Man Ager", "project-manager", w.project)
		for bytes, want := range map[int64]string{4e9: "", 4e9 - 1: "disk_low", 2e9: "disk_low", 2e9 - 1: "disk_full", 0: "disk_full"} {
			free = bytes
			var out []WaitingOut
			owner.ok("GET", "/api/v1/waiting", nil, &out)
			got := slices.DeleteFunc(out, func(x WaitingOut) bool { return x.Project != "" || x.Kind == "backup_none" })
			if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || got[0] != (WaitingOut{Kind: want, Count: bytes})) {
				w.t.Errorf("with %d bytes free: %+v, want %q", bytes, got, want)
			}
			manager.ok("GET", "/api/v1/waiting", nil, &out)
			if slices.ContainsFunc(out, func(x WaitingOut) bool { return x.Project == "" }) {
				w.t.Errorf("a project manager is told: %+v", out)
			}
		}
	})
}

// On a disk that is nearly full nobody can add files or import lists. The work of the office goes on.
func TestOfficeWorksOnWithAFullDisk(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.as("Own Er", authz.RoleOwner, "")
		var list ListOut
		b.ok("POST", "/api/v1/projects/"+w.project+"/lists", ListNew{Name: "homes", Title: "Homes"}, &list)
		full := true
		w.s.Config.KeepFree, w.s.Free = 100, func(string) (int64, error) {
			if full {
				return 99, nil
			}
			return 100, nil
		}
		importing := "/api/v1/lists/" + list.ID + "/import?format=csv"
		send := func(path, body string) (*http.Response, Problem) {
			w.t.Helper()
			res := b.stream("POST", path, strings.NewReader(body))
			var p Problem
			if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
				w.t.Fatal(err)
			}
			return res, p
		}
		for path, body := range map[string]string{importing: "label\nMithu\n", "/api/v1/projects/" + w.project + "/uploads": "a picture"} {
			if res, p := send(path, body); res.StatusCode != 503 || p.Code != "disk_full" || res.Header.Get("Retry-After") != "600" {
				w.t.Errorf("%s: %d %+v %v", path, res.StatusCode, p, res.Header)
			}
		}
		// Signing in, reviewing, correcting answers and adding a row need little room.
		w.as("Super Visor", "supervisor", w.project).ok("POST", recordAt(w.b, "/review"), RecordReviewIn{Revision: 1, State: "approved"}, nil)
		b.ok("POST", "/api/v1/lists/"+list.ID+"/rows", ListRowNew{Label: "Ratan"}, nil)
		b.ok("POST", "/api/v1/projects/"+w.project+"/messages", MessageNew{To: "everyone", Body: "Hello"}, nil)

		full = false
		if status := b.upload(importing, "label\nMithu\n", nil); status != 200 {
			w.t.Error(status)
		}
		b.formFile(w.project, "a picture")
	})
}
