// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func (w *world) write(fn func(t *store.Tx) error) {
	w.t.Helper()
	if err := w.s.DB.Write(context.Background(), fn); err != nil {
		w.t.Fatal(err)
	}
}

// addDevice connects a device without going through the sync protocol, which has tests of its own.
func (w *world) addDevice(account, model string) string {
	w.t.Helper()
	time.Sleep(2 * time.Millisecond) // IDs made in the same millisecond have no order
	d := id.New()
	w.write(func(t *store.Tx) error {
		return t.CreateDevice(store.Device{ID: d, Account: account, Platform: "android", Model: model, RequestKID: "r" + d, RequestJWK: []byte("{}"),
			RecordKID: "s" + d, RecordJWK: []byte("{}"), EnrolledAt: w.clk.Now().UnixMilli()})
	})
	return d
}

func deviceIDs(p DevicePage) []string {
	out := []string{}
	for _, d := range p.Devices {
		out = append(out, d.ID)
	}
	return out
}

func TestDevices(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		water, schools := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		helper := w.as("Help Desk", "people-manager", "")
		manager := w.as("Mina Roy", "project-manager", water)
		supervisor := w.as("Abdul Khan", "supervisor", water)
		karim := w.as("Karim Ali", "collector", water)
		var me, boss Me
		karim.ok("GET", "/api/v1/me", nil, &me)
		owner.ok("GET", "/api/v1/me", nil, &boss)
		other, _ := testkit.Person(t, s, "Élodie Ñandú জ\u09df", "collector", schools)

		a, b := w.addDevice(me.ID, "Phone A"), w.addDevice(me.ID, "Phone B")
		x, top := w.addDevice(other.ID, "Phone X"), w.addDevice(boss.ID, "Phone Top")
		w.write(func(t *store.Tx) error {
			return t.CheckIn(a, "0.2.0", "Android 13", store.Checkin{At: 5, Unsent: 3, OldestUnsent: 2, Drafts: 1, FreeBytes: 9})
		})

		var mine []DeviceOut
		karim.ok("GET", "/api/v1/me/devices", nil, &mine)
		if len(mine) != 2 || mine[0].ID != b || mine[1].Report.Unsent != 3 || mine[1].App != "0.2.0" || mine[1].PersonName != "Karim Ali" || mine[1].Commands == nil {
			t.Fatalf("%+v", mine)
		}
		karim.fails("DELETE", "/api/v1/me/devices/"+x, nil, "not_found")
		karim.fails("GET", "/api/v1/projects/"+water+"/devices", nil, "not_allowed")
		karim.fails("GET", "/api/v1/devices", nil, "not_allowed")

		var page DevicePage
		in := "/api/v1/projects/" + water + "/devices"
		manager.ok("GET", in, nil, &page)
		if got := deviceIDs(page); !slices.Equal(got, []string{b, a}) || page.Before != "" {
			t.Fatal(got)
		}
		manager.fails("GET", "/api/v1/projects/"+schools+"/devices", nil, "not_found")
		manager.fails("GET", "/api/v1/devices", nil, "not_allowed")
		helper.ok("GET", "/api/v1/devices", nil, &page)
		if got := deviceIDs(page); !slices.Equal(got, []string{top, x, b, a}) {
			t.Fatal(got)
		}
		helper.ok("GET", "/api/v1/devices?person="+me.ID+"&status=active&before="+b, nil, &page)
		if got := deviceIDs(page); !slices.Equal(got, []string{a}) {
			t.Fatal(got)
		}
		for query, want := range map[string][]string{"q=karim": {b, a}, "q=phone+x": {x}, "q=%25": {}, "q=nobody": {}, "q=" + url.QueryEscape("ñANDÚ"): {x}, "q=" + url.QueryEscape("e\u0301lodie"): {x}, "q=" + url.QueryEscape("জ\u09af\u09bc"): {x}, "q=" + url.QueryEscape("জ\u09af"): {x}, "q=phone&person=" + me.ID: {b, a}} {
			if helper.ok("GET", "/api/v1/devices?"+query, nil, &page); !slices.Equal(deviceIDs(page), want) {
				t.Errorf("%s: %v, want %v", query, deviceIDs(page), want)
			}
		}
		helper.fails("GET", "/api/v1/devices?attention=perhaps", nil, "attention:choice")
		var single DeviceOut
		if manager.ok("GET", in+"/"+a, nil, &single); single.ID != a || single.Report.Unsent != 3 || single.PersonName != "Karim Ali" {
			t.Fatalf("%+v", single)
		}
		manager.fails("GET", in+"/"+x, nil, "not_found")
		karim.fails("GET", in+"/"+a, nil, "not_allowed")
		karim.fails("GET", "/api/v1/devices/"+a, nil, "not_allowed")
		helper.ok("GET", "/api/v1/devices/"+x, nil, &single)
		helper.fails("GET", "/api/v1/devices/"+id.New(), nil, "not_found")

		manager.ok("GET", in+"?person="+me.ID, nil, &page)
		if got := deviceIDs(page); !slices.Equal(got, []string{b, a}) {
			t.Fatal(got)
		}
		manager.ok("GET", in+"?person="+other.ID, nil, &page)
		if len(page.Devices) != 0 {
			t.Fatal("devices of someone who is not in the project")
		}

		// An order can wipe a phone, so the password is asked for again.
		c.Add(11 * time.Minute)
		supervisor.fails("POST", in+"/"+a+"/commands", CommandIn{Type: "wipe"}, "confirm_password")
		for _, p := range []*browser{supervisor, helper, manager} {
			p.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)
		}
		var cmd DeviceCommand
		supervisor.ok("POST", in+"/"+a+"/commands", CommandIn{Type: "resend", Since: 7}, &cmd)
		if cmd.ID == "" || cmd.Type != "resend" || cmd.CreatedAt == 0 || cmd.FinishedAt != 0 {
			t.Fatalf("%+v", cmd)
		}
		supervisor.fails("POST", in+"/"+a+"/commands", CommandIn{Type: "explode"}, "type:choice")
		supervisor.fails("POST", in+"/"+a+"/commands", CommandIn{Type: "wipe", Records: "hold"}, "type:choice")
		supervisor.fails("POST", in+"/"+x+"/commands", CommandIn{Type: "lock"}, "not_found")
		supervisor.fails("POST", in+"/"+id.New()+"/commands", CommandIn{Type: "lock"}, "not_found")
		helper.fails("POST", "/api/v1/devices/"+top+"/commands", CommandIn{Type: "wipe"}, "not_allowed")
		helper.fails("DELETE", "/api/v1/devices/"+top, nil, "not_allowed")
		for range 6 {
			helper.ok("POST", "/api/v1/devices/"+a+"/commands", CommandIn{Type: "lock"}, nil)
		}
		manager.ok("GET", in, nil, &page)
		if cs := page.Devices[1].Commands; len(cs) != 5 || cs[0].Result != "" || cs[1].Result != "replaced" {
			t.Fatalf("%+v", cs)
		}

		supervisor.ok("DELETE", in+"/"+a, nil, nil)
		karim.ok("DELETE", "/api/v1/me/devices/"+b, nil, nil)
		supervisor.fails("POST", in+"/"+a+"/commands", CommandIn{Type: "lock"}, "device_revoked")
		karim.ok("GET", "/api/v1/me/devices", nil, &mine)
		if mine[0].Status != "revoked" || mine[1].Status != "revoked" || mine[1].RevokedAt == 0 || mine[1].RefuseRecords {
			t.Fatalf("%+v", mine)
		}

		// The phone turns out to be stolen: it is told to delete everything, and nothing more is
		// taken from it. That can be taken back.
		if supervisor.ok("POST", in+"/"+a+"/commands", CommandIn{Type: "wipe", Records: "drop"}, &cmd); cmd.Records != "drop" {
			t.Fatalf("%+v", cmd)
		}
		supervisor.fails("DELETE", in+"/"+a+"?refuse_records=perhaps", nil, "refuse_records:choice")
		for _, refuse := range []bool{true, false} {
			supervisor.ok("DELETE", fmt.Sprintf("%s/%s?refuse_records=%v", in, a, refuse), nil, nil)
			karim.ok("GET", "/api/v1/me/devices", nil, &mine)
			if mine[1].RefuseRecords != refuse {
				t.Fatalf("%+v", mine[1])
			}
			// The order that waits says the same about its records.
			if o := mine[1].Commands[0]; o.Type != "wipe" || o.Result != "" || o.Records != map[bool]string{true: "drop", false: "send"}[refuse] {
				t.Fatalf("%+v", o)
			}
		}
		helper.ok("DELETE", "/api/v1/devices/"+x+"?refuse_records=true", nil, nil)
		helper.ok("GET", "/api/v1/devices?person="+other.ID, nil, &page)
		if !page.Devices[0].RefuseRecords {
			t.Fatalf("%+v", page.Devices[0])
		}
		var changes []string
		w.write(func(t *store.Tx) error {
			return t.Rows(`SELECT details FROM audit_log WHERE action = 'device.late_records' ORDER BY seq`, nil, func(scan func(...any) error) error {
				var d string
				err := scan(&d)
				changes = append(changes, d)
				return err
			})
		})
		if len(changes) != 2 || !strings.Contains(changes[0], `"refuse_records":true`) || !strings.Contains(changes[1], a) {
			t.Fatal(changes)
		}

		var check AuditCheck
		owner.ok("POST", "/api/v1/audit/check", nil, &check)
		if !check.OK {
			t.Fatalf("%+v", check)
		}
	})
}

// TestDeviceProblems checks that the list says which devices need a person to look at them.
func TestDeviceProblems(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		lead := w.as("Mina Roy", "project-manager", p)
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		d := w.addDevice(karim.ID, "Phone")
		problems := func(want ...string) {
			t.Helper()
			var page DevicePage
			lead.ok("GET", "/api/v1/projects/"+p+"/devices", nil, &page)
			if got := page.Devices[0].Problems; !slices.Equal(got, want) {
				t.Fatalf("%q, want %q", got, want)
			}
			lead.ok("GET", "/api/v1/projects/"+p+"/devices?attention=true", nil, &page)
			if len(page.Devices) != min(1, len(want)) {
				t.Fatalf("%d devices with a problem", len(page.Devices))
			}
		}
		problems([]string{}...)
		now, day := c.Now().UnixMilli(), (24 * time.Hour).Milliseconds()
		w.write(func(t *store.Tx) error {
			return errors.Join(
				t.CheckIn(d, "0.0.9", "", store.Checkin{At: now, Unsent: 3, OldestUnsent: now - 8*day, FreeBytes: 5 << 20}),
				t.TouchDevice(d, now, -3*day),
				t.CreatePackage(store.Package{ID: id.New(), Device: d, Account: karim.ID, Form: id.New(), Instance: "x", Manifest: "x", ManifestSHA: "x", Seq: 3, CreatedAt: now}, nil),
			)
		})
		problems("records_missing", "clock_wrong", "low_space", "app_old") // the oldest record waits 5 days by the phone's clock
		w.write(func(t *store.Tx) error { return t.TouchDevice(d, now, 0) })
		problems("unsent_long", "records_missing", "low_space", "app_old")
		c.Add(31 * 24 * time.Hour)
		lead = w.as("Abdul Khan", "project-manager", p) // the other session has ended
		problems("unsent_long", "records_missing", "not_seen", "low_space", "app_old")
		lead.ok("DELETE", "/api/v1/projects/"+p+"/devices/"+d, nil, nil)
		problems("unsent_long", "records_missing") // only its records matter now
	})
}

// TestBrowsersAtTheOldAddress: a browser cannot follow the server to another address, so an office must see
// which ones still hold something there. A phone app only learns the new address.
func TestBrowsersAtTheOldAddress(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		lead, owner := w.as("Mina Roy", "project-manager", p), w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		var log bytes.Buffer
		s.Log = slog.New(slog.NewTextHandler(&log, nil))
		ids := map[string]string{}
		for _, d := range []struct{ name, platform, host string }{
			{"browser", "web", "old.example.org"}, {"phone", "android", "old.example.org"}, {"nobody knows", "web", ""}, {"new", "web", "new.example.org"},
		} {
			ids[d.name] = w.addDevice(karim.ID, d.name)
			w.write(func(t *store.Tx) error {
				return errors.Join(t.MustChange(`UPDATE devices SET platform = ?, host = ? WHERE id = ?`, d.platform, d.host, ids[d.name]),
					t.CheckIn(ids[d.name], "0.1.0", "", store.Checkin{At: c.Now().UnixMilli(), Drafts: 1}))
			})
		}
		// holds lists the devices with this problem, and says whether the operator is told when the
		// settings are saved.
		holds := func(want ...string) {
			t.Helper()
			var page DevicePage
			lead.ok("GET", "/api/v1/projects/"+p+"/devices", nil, &page)
			var got []string
			for _, d := range page.Devices {
				if slices.Contains(d.Problems, "old_address") {
					got = append(got, d.Model)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("%q, want %q", got, want)
			}
			log.Reset()
			owner.ok("PUT", "/api/v1/settings", Settings{Settings: s.Settings()}, nil)
			if told := strings.Contains(log.String(), "address=old.example.org") && strings.Contains(log.String(), "browsers=1"); told != (len(want) > 0) {
				t.Fatalf("the log says %q", log.String())
			}
		}
		checkin := func(r store.Checkin) {
			r.At = c.Now().UnixMilli()
			w.write(func(t *store.Tx) error { return t.CheckIn(ids["browser"], "", "", r) })
		}
		set := func(url string) {
			testkit.Settings(t, s, func(n *site.Settings) { n.Name, n.URL = "Test Trust", url })
		}
		set("")
		holds()
		set("https://old.example.org")
		w.write(func(t *store.Tx) error { return t.RevokeDevice(ids["new"], 1) })
		holds()
		set("https://new.example.org")
		holds("browser")
		checkin(store.Checkin{})
		holds()
		checkin(store.Checkin{Unsent: 1})
		holds("browser")
		// Cut off, it still sends what it had finished, unless nothing more is taken from it.
		w.write(func(t *store.Tx) error { return t.RevokeDevice(ids["browser"], 1) })
		holds("browser")
		w.write(func(t *store.Tx) error { return t.RefuseRecords(ids["browser"], true) })
		holds()
		w.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE devices SET status = 'active', refuse_records = 0 WHERE id = ?`, ids["browser"])
		})
		checkin(store.Checkin{})
		c.Add(8 * 24 * time.Hour)
		lead, owner = w.as("Abdul Khan", "project-manager", p), w.as("Nila", authz.RoleOwner, "") // the sessions have ended
		holds("browser")
	})
}

// TestDevicesWithinRowLimits checks that someone who sees part of a project's people sees only the
// devices of those.
func TestDevicesWithinRowLimits(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		north, _ := testkit.Person(t, s, "Karim", "collector", p)
		south, _ := testkit.Person(t, s, "Nila", "collector", p)
		lead := w.as("Lead", "supervisor", p)
		var me Me
		lead.ok("GET", "/api/v1/me", nil, &me)
		a, b, own := w.addDevice(north.ID, "A"), w.addDevice(south.ID, "B"), w.addDevice(me.ID, "Own")
		set := func(account, area string) {
			w.write(func(t *store.Tx) error {
				return t.MustChange(`UPDATE accounts SET properties = `+t.Kind().JSONParam()+` WHERE id = ?`, store.JSON(map[string]string{"area": area}), account)
			})
		}
		limit := func(rows authz.Rows) {
			w.write(func(t *store.Tx) error {
				return t.MustChange(`UPDATE grants SET row_scope = `+t.Kind().JSONParam()+` WHERE account_id = ?`, store.JSON(rows), me.ID)
			})
		}
		sees := func(want ...string) {
			t.Helper()
			var page DevicePage
			lead.ok("GET", "/api/v1/projects/"+p+"/devices", nil, &page)
			if got := deviceIDs(page); !slices.Equal(got, want) {
				t.Fatalf("sees %v, want %v", got, want)
			}
		}
		set(north.ID, "north")
		set(south.ID, "south")
		sees(own, b, a)
		limit(authz.Rows{Kind: "own"})
		sees(own)
		limit(authz.Rows{Kind: "match", Field: "area", Property: "area"})
		sees() // the lead has no area yet
		set(me.ID, "north")
		sees(own, a)
		set(north.ID, "ম\u09dfমনসিংহ")
		set(me.ID, "ম\u09af\u09bcমনসিংহ") // the same word, typed in another way
		sees(own, a)
		lead.fails("DELETE", "/api/v1/projects/"+p+"/devices/"+b, nil, "not_found")
		lead.ok("DELETE", "/api/v1/projects/"+p+"/devices/"+a, nil, nil)
	})
}

func TestDevicePages(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	owner := w.as("Rina Das", authz.RoleOwner, "")
	var me Me
	owner.ok("GET", "/api/v1/me", nil, &me)
	for i := range 230 {
		w.addDevice(me.ID, fmt.Sprint(i))
	}
	seen, before := map[string]bool{}, ""
	for n := range 3 {
		var page DevicePage
		owner.ok("GET", "/api/v1/devices?before="+before, nil, &page)
		for _, d := range page.Devices {
			seen[d.ID] = true
		}
		if before = page.Before; (before == "") != (n == 2) {
			t.Fatalf("page %d ends at %q", n, before)
		}
	}
	if len(seen) != 230 {
		t.Fatalf("%d devices listed", len(seen))
	}
}
