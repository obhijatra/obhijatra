// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// addKey gives someone a key that nobody knows.
func (w *world) addKey(person string) string {
	w.t.Helper()
	k := store.APIKey{ID: id.New(), Account: person, Name: "Old", Hash: id.New(), Hint: "abcd", Caps: []authz.Cap{authz.ProjectRead}, CreatedAt: 1, ExpiresAt: w.clk.Now().AddDate(0, 1, 0).UnixMilli()}
	w.tx(func(t *store.Tx) error { return t.CreateAPIKey(k) })
	return k.ID
}

// wants is a request for a key that lasts a month.
func (w *world) wants(project string, caps ...authz.Cap) KeyNew {
	return KeyNew{Name: "Dashboard", Capabilities: caps, Project: project, ExpiresAt: w.clk.Now().AddDate(0, 1, 0).UnixMilli()}
}

// program makes a key as the person at b, and returns the program that has it, and the key's ID.
func (w *world) program(b *browser, project string, caps ...authz.Cap) (*browser, string) {
	w.t.Helper()
	var made KeyMade
	b.ok("POST", "/api/v1/keys", w.wants(project, caps...), &made)
	return w.withKey(made.Secret), made.Key.ID
}

func (w *world) withKey(key string) *browser {
	return &browser{t: w.t, base: w.srv.URL, c: &http.Client{}, key: key}
}

// everyKeyCap is what a key can name at most.
func (w *world) everyKeyCap() []authz.Cap { return w.api.programCaps() }

func TestMakingAKey(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		water, fire := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Fire")
		mina := w.as("Mina Roy", "project-manager", water)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		viewer := w.as("Tuli Sen", "analyst", water)

		var made KeyMade
		in := w.wants(water, authz.SubmissionReview)
		in.Name = "  Our   dashboard "
		mina.ok("POST", "/api/v1/keys", in, &made)
		secret, isKey := strings.CutPrefix(made.Secret, "obk_")
		if b, err := base64.RawURLEncoding.DecodeString(secret); !isKey || err != nil || len(b) != 32 {
			t.Errorf("the key has another shape: %v", err)
		}
		if k := made.Key; k.Name != "Our dashboard" || k.Hint != made.Secret[len(made.Secret)-4:] || k.Project != water || k.ExpiresAt != in.ExpiresAt ||
			!slices.Equal(k.Capabilities, []authz.Cap{authz.ProjectRead, authz.FormRead, authz.SubmissionRead, authz.SubmissionReview}) {
			t.Errorf("%+v", k)
		}
		var mine KeysOut
		mina.ok("GET", "/api/v1/keys", nil, &mine)
		if len(mine.Keys) != 1 || mine.Keys[0].ID != made.Key.ID || !slices.Contains(mine.Can, authz.TeamRead) || slices.Contains(mine.Can, authz.SubmissionDelete) {
			t.Errorf("%+v", mine)
		}

		// Nothing keeps the key itself: not the database, nor the audit log.
		for table, rows := range testkit.Rows(t, s.DB) {
			for _, row := range rows {
				if strings.Contains(row, secret) {
					t.Errorf("the key lies in the table %s", table)
				}
			}
		}
		e := owner.logged("key.made")
		if !strings.Contains(string(e.Details), "Our dashboard") || !strings.Contains(string(e.Details), "submission.review") || e.Project != water || e.ObjectID != made.Key.ID {
			t.Errorf("%+v", e)
		}

		year := c.Now().Add(people.KeyLasts)
		for name, bad := range map[string]struct {
			b    *browser
			in   KeyNew
			code string
		}{
			"no name":                   {mina, KeyNew{Capabilities: in.Capabilities, Project: water, ExpiresAt: in.ExpiresAt}, "name:name_invalid"},
			"no rights":                 {mina, w.wants(water), "capabilities:key_rights"},
			"no such right":             {mina, w.wants(water, "nothing"), "capabilities:key_rights"},
			"no right for programs":     {mina, w.wants(water, authz.SubmissionDelete), "capabilities:key_rights"},
			"a right to make more keys": {mina, w.wants(water, authz.APIKeyCreate), "capabilities:key_rights"},
			"without an end":            {mina, KeyNew{Name: "X", Capabilities: in.Capabilities, Project: water}, "expires_at:key_end"},
			"ended already":             {mina, KeyNew{Name: "X", Capabilities: in.Capabilities, Project: water, ExpiresAt: c.Now().UnixMilli()}, "expires_at:key_end"},
			"longer than a year":        {mina, KeyNew{Name: "X", Capabilities: in.Capabilities, Project: water, ExpiresAt: year.Add(time.Second).UnixMilli()}, "expires_at:key_end"},
			"for every project":         {mina, w.wants("", authz.FormRead), "not_allowed"},
			"for another project":       {mina, w.wants(fire, authz.FormRead), "not_found"},
			"for no project":            {mina, w.wants(id.New(), authz.FormRead), "not_found"},
			"for no project, by owner":  {owner, w.wants(id.New(), authz.FormRead), "not_found"},
			"by who may not make keys":  {viewer, w.wants(water, authz.FormRead), "not_allowed"},
		} {
			t.Run(name, func(t *testing.T) {
				if got := bad.b.code("POST", "/api/v1/keys", bad.in); got != bad.code {
					t.Errorf("%q, want %q", got, bad.code)
				}
			})
		}
		last := w.wants("", authz.ListEdit)
		last.ExpiresAt = year.UnixMilli()
		owner.ok("POST", "/api/v1/keys", last, nil)

		c.Add(11 * time.Minute)
		mina.fails("POST", "/api/v1/keys", w.wants(water, authz.FormRead), "confirm_password")
	})
}

// A key names only what its owner holds, so whoever holds a right for a while or for some rows gives no more.
func TestAKeyNamesOnlyWhatItsOwnerHolds(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	x := store.Role{ID: id.New(), Scope: "project", Name: "Lists for programs", Caps: []authz.Cap{authz.ProjectRead, authz.ListRead, authz.APIKeyCreate}, CreatedAt: 1}
	w.tx(func(t *store.Tx) error { return t.PutRole(x) })
	b := w.as("Mina Roy", x.ID, p)
	b.fails("POST", "/api/v1/keys", w.wants(p, authz.ListEdit), "not_allowed")
	b.ok("POST", "/api/v1/keys", w.wants(p, authz.ListRead), nil)
}

func TestHowManyKeys(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	acc, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	b := w.signIn(acc)
	var last string
	for range people.KeysMax {
		last = w.addKey(acc.ID)
	}
	b.fails("POST", "/api/v1/keys", w.wants("", authz.FormRead), "too_many_keys")
	b.ok("DELETE", "/api/v1/keys/"+last, nil, nil)
	b.ok("POST", "/api/v1/keys", w.wants("", authz.FormRead), nil)
	b.fails("POST", "/api/v1/keys", w.wants("", authz.FormRead), "too_many_keys")
	// Those that have ended make room.
	c.Add(40 * 24 * time.Hour)
	b = w.signIn(acc)
	b.ok("POST", "/api/v1/keys", w.wants("", authz.FormRead), nil)
}

func TestLookingAfterKeys(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		acc, _ := testkit.Person(t, s, "Mina Roy", "project-manager", p)
		mina, other := w.signIn(acc), w.as("Karim Ali", "project-manager", p)
		admin, reader := w.as("Ad Min", "administrator", ""), w.as("Aud Itor", "auditor", "")
		first, one := w.program(mina, p, authz.FormRead)
		_, two := w.program(mina, p, authz.FormRead)
		at := "/api/v1/people/" + acc.ID + "/keys"

		first.ok("GET", "/api/v1/projects/"+p, nil, nil)
		var all KeysOut
		admin.ok("GET", at, nil, &all)
		if len(all.Keys) != 2 || all.Keys[0].ID != two || all.Keys[0].LastUsedAt != 0 || all.Keys[1].LastUsedAt != c.Now().UnixMilli() {
			t.Errorf("%+v", all)
		}
		reader.fails("GET", at, nil, "not_allowed")
		admin.fails("GET", "/api/v1/people/"+id.New()+"/keys", nil, "not_found")

		// Nobody else's, not even with the same role, and nobody is told that there is such a key.
		other.fails("DELETE", "/api/v1/keys/"+one, nil, "not_found")
		mina.fails("DELETE", "/api/v1/keys/"+id.New(), nil, "not_found")
		mina.fails("DELETE", "/api/v1/keys/x", nil, "not_found")
		first.ok("GET", "/api/v1/projects/"+p, nil, nil)

		mina.ok("DELETE", "/api/v1/keys/"+one, nil, nil)
		first.fails("GET", "/api/v1/projects/"+p, nil, "api_key_invalid")
		mina.fails("DELETE", "/api/v1/keys/"+one, nil, "not_found")
		admin.ok("DELETE", "/api/v1/keys/"+two, nil, nil)
		if e := w.as("Rina Das", authz.RoleOwner, "").logged("key.revoked"); e.ObjectID != two || !strings.Contains(string(e.Details), acc.ID) {
			t.Errorf("%+v", e)
		}
		mina.ok("GET", "/api/v1/keys", nil, &all)
		if len(all.Keys) != 0 {
			t.Errorf("%+v", all)
		}
	})
}

// Whatever a person can do, a program with their key can only use the routes that say so.
func TestAKeyOpensOnlyWhatIsForPrograms(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		mine, other := testkit.Project(t, s, "Mine"), testkit.Project(t, s, "Other")
		everywhere, _ := w.program(w.as("Rina Das", authz.RoleOwner, ""), "", w.everyKeyCap()...)
		elsewhere, _ := w.program(w.as("Mina Roy", "project-manager", other), other, w.everyKeyCap()...)
		unknown := w.withKey(people.KeyPrefix + strings.Repeat("A", 43))
		programs := 0
		w.each(mine, func(r routeInfo, method, path string, body any) {
			if r.access.program != nil {
				programs++
				if got := everywhere.code(method, path, body); got == "not_for_programs" || got == "api_key_invalid" {
					t.Errorf("%s: %q", r.pattern, got)
				}
				if r.access.project != nil {
					elsewhere.fails(method, path, body, "not_found")
				}
			} else {
				everywhere.fails(method, path, body, "not_for_programs")
			}
			unknown.fails(method, path, body, "api_key_invalid")
		})
		if programs != 25 {
			t.Errorf("%d routes are for programs; add new ones on purpose, and take none away", programs)
		}
	})
}

// What a key names and what its owner may do both limit it, and each route asks for what it needs.
func TestAKeyDoesOnlyWhatItNames(t *testing.T) {
	eachRecords(t, func(w *records) {
		owner := w.as("Mina Roy", "project-manager", w.project)
		names := map[authz.Cap][]string{}
		for _, r := range w.api.routes {
			if r.access.program != nil && r.access.cap != "" {
				names[r.access.cap] = append(names[r.access.cap], r.pattern)
			}
		}
		for c := range names {
			named := authz.WithNeeds([]authz.Cap{c})
			b, _ := w.program(owner, w.project, c)
			for asks, routes := range names {
				for _, pattern := range routes {
					method, path, _ := strings.Cut(pattern, " ")
					path = strings.NewReplacer("{project}", w.project, "{form}", w.form.ID, "{submission}", w.a).Replace(path)
					if strings.Contains(path, "{list}") {
						continue // of these there is none here; see TestAProgramWorksWithLists
					}
					w.clk.Add(time.Second)
					path = pathPart.ReplaceAllString(path, "1")
					got := b.code(method, path, map[string]any{})
					if allowed := slices.Contains(named, asks); allowed == (got == "not_allowed") {
						t := w.t
						t.Errorf("a key for %s at %s: %q", c, pattern, got)
					}
				}
			}
		}
	})
}

// A key is only as good as its owner is now.
func TestAKeyEndsWithTheRightsOfItsOwner(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		water, fire := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Fire")
		at := "/api/v1/projects/" + water
		make := func(name, role string, until int64) (person, grant string, b *browser) {
			acc, _ := testkit.Person(t, s, name, "", "")
			grant = w.holds(acc.ID, role, water, authz.AllRows, until)
			b, _ = w.program(w.signIn(acc), water, authz.SubmissionRead)
			b.ok("GET", at, nil, nil)
			return acc.ID, grant, b
		}

		person, _, b := make("Karim Ali", "project-manager", 0)
		w.tx(func(t *store.Tx) error {
			a, err := t.Account(person)
			a.Status = "disabled"
			return errorsOr(err, func() error { return t.UpdateAccount(a) })
		})
		b.fails("GET", at, nil, "api_key_invalid")
		b.fails("GET", "/api/v1/projects", nil, "api_key_invalid")

		_, grant, b := make("Mina Roy", "project-manager", 0)
		w.tx(func(t *store.Tx) error { return t.DeleteGrant(grant) })
		b.fails("GET", at, nil, "api_key_invalid")

		_, _, b = make("Temp Orary", "project-manager", c.Now().Add(time.Hour).UnixMilli())
		c.Add(2 * time.Hour)
		b.fails("GET", at, nil, "api_key_invalid")

		// They may still read records, but not have keys.
		person, grant, b = make("Tuli Sen", "project-manager", 0)
		w.tx(func(t *store.Tx) error { return t.DeleteGrant(grant) })
		w.holds(person, "analyst", water, authz.AllRows, 0)
		b.fails("GET", at, nil, "api_key_invalid")

		// They may still have keys, but not read records.
		x := store.Role{ID: id.New(), Scope: "project", Name: "Keys for lists", Caps: []authz.Cap{authz.ProjectRead, authz.FormRead, authz.ListRead, authz.APIKeyCreate}, CreatedAt: 1}
		w.tx(func(t *store.Tx) error { return t.PutRole(x) })
		person, grant, b = make("Rafi Khan", "project-manager", 0)
		form := addForm(w, water)
		b.ok("POST", "/api/v1/forms/"+form+"/submissions/query", RecordQueryIn{}, nil)
		w.tx(func(t *store.Tx) error { return t.DeleteGrant(grant) })
		w.holds(person, x.ID, water, authz.AllRows, 0)
		b.fails("POST", "/api/v1/forms/"+form+"/submissions/query", RecordQueryIn{}, "not_allowed")
		b.ok("GET", at+"/forms", nil, nil)

		// A key for every project follows its owner from one to another.
		acc, _ := testkit.Person(t, s, "Ad Min", "", "")
		grant = w.holds(acc.ID, "administrator", "", authz.AllRows, 0)
		b, _ = w.program(w.signIn(acc), "", authz.FormRead)
		projects := func() (names []string) {
			var out []ProjectOut
			b.ok("GET", "/api/v1/projects", nil, &out)
			for _, p := range out {
				names = append(names, p.Name)
			}
			return names
		}
		if got := projects(); !slices.Equal(got, []string{"Fire", "Water"}) {
			t.Errorf("%v", got)
		}
		w.tx(func(t *store.Tx) error { return t.DeleteGrant(grant) })
		b.fails("GET", "/api/v1/projects", nil, "api_key_invalid")
		w.holds(acc.ID, "project-manager", fire, authz.AllRows, 0)
		w.holds(acc.ID, "analyst", water, authz.AllRows, 0) // without the right to have keys
		if got := projects(); !slices.Equal(got, []string{"Fire"}) {
			t.Errorf("%v", got)
		}
		b.ok("GET", "/api/v1/projects/"+fire, nil, nil)
		b.fails("GET", at, nil, "api_key_invalid")

		c.Add(40 * 24 * time.Hour)
		b.fails("GET", "/api/v1/projects/"+fire, nil, "api_key_invalid")
	})
}

func errorsOr(err error, next func() error) error {
	if err != nil {
		return err
	}
	return next()
}

// addForm adds a form without records.
func addForm(w *world, project string) string {
	w.t.Helper()
	b := w.as("Form Maker "+id.New(), "form-designer", project)
	var f FormOut
	b.ok("POST", "/api/v1/projects/"+project+"/forms", FormNew{Name: "Visit", Draft: FormDraftIn{XForm: b.formFile(project, small("1", "string"))}}, &f)
	b.ok("POST", "/api/v1/forms/"+f.ID+"/publish", PublishIn{Base: f.Draft.SavedAt, AcceptWarnings: true}, nil)
	return f.ID
}

// A key stands on its own: the cookies of the same request are nobody's.
func TestWhatComesWithAKey(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	water, fire := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Fire")
	owner := w.as("Rina Das", authz.RoleOwner, "")
	b, key := w.program(owner, water, authz.ListRead)
	secret := b.key
	b.c = owner.c
	b.ok("GET", "/api/v1/projects/"+water, nil, nil)
	b.fails("GET", "/api/v1/projects/"+fire, nil, "not_found")
	b.fails("GET", "/api/v1/me", nil, "not_for_programs")
	b.fails("POST", "/api/v1/keys", w.wants(water, authz.ListRead), "not_for_programs")
	for _, bad := range []string{"x", "obk_", secret + "A", secret[:len(secret)-1], secret[4:], strings.ToUpper(secret), "obk_" + strings.Repeat("é", 43)} {
		b.key = bad
		b.fails("GET", "/api/v1/projects/"+water, nil, "api_key_invalid")
	}
	b.key = ""
	for _, header := range []string{"Basic " + base64.StdEncoding.EncodeToString([]byte("rina:"+secret)), secret, "Bearer", "Link " + secret} {
		if res, body := b.get("/api/v1/projects/"+water, map[string]string{"Authorization": header}); res.StatusCode != 401 || !strings.Contains(body, "api_key_invalid") {
			t.Errorf("%d %s", res.StatusCode, body)
		}
	}
	// The word before it can be written in any way, as HTTP says.
	if res, body := b.get("/api/v1/projects/"+water, map[string]string{"Authorization": "bearer " + secret}); res.StatusCode != 200 {
		t.Errorf("%d %s", res.StatusCode, body)
	}

	// The second step of its owner is asked for when they sign in to make a key, not from the program.
	testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = "everyone" })
	b.key = secret
	b.ok("GET", "/api/v1/projects/"+water, nil, nil)
	b.key = ""
	b.fails("GET", "/api/v1/projects/"+water, nil, "second_step_required")

	var used int64
	c.Add(30 * time.Second)
	b.key = secret
	b.ok("GET", "/api/v1/projects/"+water, nil, nil)
	w.tx(func(t *store.Tx) error {
		k, err := t.APIKey(key)
		used = k.LastUsedAt
		return err
	})
	if c.Now().UnixMilli()-used != 30_000 {
		t.Error("the last use is noted more than once a minute")
	}
	c.Add(31 * time.Second)
	b.ok("GET", "/api/v1/projects/"+water, nil, nil)
	w.tx(func(t *store.Tx) error {
		k, err := t.APIKey(key)
		used = k.LastUsedAt
		return err
	})
	if c.Now().UnixMilli() != used {
		t.Error("the last use is not noted")
	}
}

func TestSpeedLimitOfAKey(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	owner := w.as("Rina Das", authz.RoleOwner, "")
	fast, _ := w.program(owner, p, authz.ListRead)
	other, _ := w.program(owner, p, authz.ListRead)
	c.Add(time.Minute)
	for i := range keyBurst {
		if code := fast.code("GET", "/api/v1/projects/"+p, nil); code != "" {
			t.Fatalf("request %d: %q", i, code)
		}
	}
	res, body := fast.get("/api/v1/projects/"+p, nil)
	if res.StatusCode != 429 || res.Header.Get("Retry-After") != fmt.Sprint(keyWait) || !strings.Contains(body, "too_fast") {
		t.Errorf("%d %s %s", res.StatusCode, res.Header.Get("Retry-After"), body)
	}
	other.ok("GET", "/api/v1/projects/"+p, nil, nil)
	owner.ok("GET", "/api/v1/projects/"+p, nil, nil)
	c.Add(keyWait * time.Second)
	fast.ok("GET", "/api/v1/projects/"+p, nil, nil)
}

// The names of colleagues are nobody's business outside, unless whoever made the key says so.
func TestAKeyDoesNotTellNames(t *testing.T) {
	eachRecords(t, func(w *records) {
		t := w.t
		owner := w.as("Mina Roy", "project-manager", w.project)
		w.addListRow("schools", w.karim.Account)
		owner.ok("POST", recordAt(w.a, "/review"), RecordReviewIn{Revision: 1, State: "approved", Note: "Good."}, nil)
		// Whoever keeps the secret part of the organisation's own key has a name too.
		err := w.s.DB.Write(context.Background(), func(tx *store.Tx) error {
			f, err := tx.Form(w.form.ID)
			if err != nil {
				return err
			}
			f.Encryption.Holders = []string{"Rina Das (head office)"}
			return tx.UpdateForm(f)
		})
		if err != nil {
			t.Fatal(err)
		}
		read := func(b *browser) (all string) {
			ask := func(method, path string, in any) {
				t.Helper()
				w.clk.Add(time.Second)
				status, body := b.do(method, path, in)
				if status != 200 {
					t.Errorf("%s %s: %d %s", method, path, status, body)
				}
				all += string(body) + "\n"
			}
			ask("POST", w.of("/submissions/query"), RecordQueryIn{Records: data.RecordSelection{Search: "Karim"}, Count: true})
			ask("POST", w.of("/submissions/query"), RecordQueryIn{Fields: []string{"district"}})
			ask("GET", recordAt(w.a, ""), nil)
			ask("GET", w.of(""), nil)
			ask("GET", "/api/v1/projects/"+w.project+"/forms", nil)
			ask("POST", w.of("/submissions/summary"), RecordSummaryIn{})
			for _, format := range []string{"json", "ndjson", "csv"} {
				var out ExportOut
				b.ok("POST", w.of("/exports"), ExportIn{Format: format, System: true}, &out)
				ask("GET", w.of("/exports/"+out.ID), nil)
			}
			var lists []ListOut
			b.ok("GET", "/api/v1/projects/"+w.project+"/lists", nil, &lists)
			at := "/api/v1/lists/" + lists[0].ID
			ask("GET", at+"/rows", nil)
			ask("GET", at+"/export?format=csv", nil)
			return all
		}
		caps := []authz.Cap{authz.SubmissionExport, authz.SubmissionSummary, authz.ListRead}
		without, _ := w.program(owner, w.project, caps...)
		all := read(without)
		for _, name := range []string{"Karim", "Rina", "Mina"} {
			if strings.Contains(all, name) {
				t.Errorf("a key without the right to see the team is told of %s: %s", name, all)
			}
		}
		if !strings.Contains(all, w.karim.Account) {
			t.Error("without a name there is still an ID, to tell people apart")
		}
		without.fails("POST", w.of("/submissions/query"), RecordQueryIn{Sort: "@collector"}, "sort:unknown_field")

		with, _ := w.program(owner, w.project, append(caps, authz.TeamRead)...)
		for name, all := range map[string]string{"the key": read(with), "the person": read(owner)} {
			for _, want := range []string{`"total":1`, `"collector":"Karim Ali"`, `"name":"Mina Roy"`, `"owner_name":"Karim Ali"`, `"holders":["Rina Das (head office)"]`, "Rina Das", ",Karim Ali,"} {
				if !strings.Contains(all, want) {
					t.Errorf("%s with every right is not told %s", name, want)
				}
			}
		}
		with.ok("POST", w.of("/submissions/query"), RecordQueryIn{Sort: "@collector"}, nil)
	})
}

// addListRow makes a list with one row that somebody has made and that belongs to them.
func (w *records) addListRow(name, owner string) string {
	w.t.Helper()
	l := store.List{ID: id.New(), Project: w.project, Name: name, Title: name, Properties: []string{"village"}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
	e := store.Entity{ID: id.New(), Label: "Hat School", Version: 1, Data: map[string]string{"village": "Hat"}, Owner: owner, CreatedBy: owner, CreatedAt: 1, UpdatedAt: 1}
	w.tx(func(t *store.Tx) error {
		if err := t.CreateList(l); err != nil {
			return err
		}
		return t.SaveEntities(l, []store.EntityWrite{{Row: e, Step: store.EntityVersion{Action: "create", Source: "person", At: 1}}})
	})
	return l.ID
}

// What a program changes counts as done by the key, and nothing is saved once the key has ended.
func TestAProgramChanges(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		owner := w.signIn(rina)
		b, key := w.program(owner, w.project, w.everyKeyCap()...)
		b.ok("GET", "/api/v1/projects", nil, nil) // notes the first use, which would wait for its turn below
		var routes []string
		for _, route := range w.inOrder() {
			if w.access(route).program != nil && route != "GET /api/v1/lists/{list}/export" {
				routes = append(routes, route)
			}
		}
		if len(routes) != 6 {
			t.Errorf("programs change something at %d routes: %v", len(routes), routes)
		}
		undo := func(change func(*store.Tx) error) {
			w.late(b, routes, "api_key_invalid", change)
		}
		undo(func(tx *store.Tx) error { return tx.RevokeAPIKey(key, 1) })
		w.tx(func(tx *store.Tx) error {
			_, err := tx.Exec(`UPDATE api_keys SET revoked_at = NULL WHERE id = ?`, key)
			return err
		})
		undo(func(tx *store.Tx) error {
			a, err := tx.Account(rina.ID)
			a.Status = "disabled"
			return errorsOr(err, func() error { return tx.UpdateAccount(a) })
		})
		w.tx(func(tx *store.Tx) error {
			a, err := tx.Account(rina.ID)
			a.Status = "active"
			return errorsOr(err, func() error { return tx.UpdateAccount(a) })
		})

		for _, route := range routes {
			c.Add(time.Second)
			method, _, _ := strings.Cut(route, " ")
			if got := b.try(method, w.examples[route]); got != "" {
				t.Errorf("%s: %q", route, got)
			}
		}
		if e := owner.logged("submission.reviewed"); e.ActorKind != "apikey" || e.ActorID != key || e.ActorName != "Dashboard (Rina Roy)" {
			t.Errorf("%+v", e)
		}
	})
}

// Two programs of one person, and the person, do not get what another one has asked for.
func TestProgramsAreToldApart(t *testing.T) {
	eachRecords(t, func(w *records) {
		owner := w.as("Mina Roy", "project-manager", w.project)
		one, _ := w.program(owner, w.project, authz.SubmissionExport)
		two, _ := w.program(owner, w.project, authz.SubmissionExport)
		var out ExportOut
		one.ok("POST", w.of("/exports"), ExportIn{Format: "json"}, &out)
		for _, b := range []*browser{two, owner} {
			if res, _ := b.get(w.of("/exports/"+out.ID), nil); res.StatusCode != http.StatusNotFound {
				w.t.Errorf("somebody else's export: %d", res.StatusCode)
			}
		}
		if res, body := one.get(w.of("/exports/"+out.ID), nil); res.StatusCode != 200 || !strings.Contains(body, "Rangpur") {
			w.t.Errorf("%d %s", res.StatusCode, body)
		}

		// Nor does a second try of one count as a second try of the other.
		list := w.addListRow("schools", "")
		a, _ := w.program(owner, w.project, authz.ListEdit)
		b, _ := w.program(owner, w.project, authz.ListEdit)
		attempt := id.Random()
		add := func(b *browser) (int, string) {
			r, err := http.NewRequestWithContext(context.Background(), "POST", b.base+"/api/v1/lists/"+list+"/rows", strings.NewReader(`{"label":"New","data":{}}`))
			if err != nil {
				w.t.Fatal(err)
			}
			b.introduce(r)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Obhijatra-Attempt", attempt)
			res, err := b.c.Do(r)
			if err != nil {
				w.t.Fatal(err)
			}
			_ = res.Body.Close()
			return res.StatusCode, res.Header.Get("X-Obhijatra-Repeated")
		}
		for i, want := range []struct {
			b        *browser
			status   int
			repeated string
		}{{a, 200, ""}, {a, 200, "1"}, {b, 409, ""}, {owner, 409, ""}} {
			if status, repeated := add(want.b); status != want.status || repeated != want.repeated {
				w.t.Errorf("%d: %d %q", i, status, repeated)
			}
		}
	})
}
