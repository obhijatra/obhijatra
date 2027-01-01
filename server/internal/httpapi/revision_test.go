// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// whole is a thing that a page saves with everything about it, and two different ways to change it.
type whole struct {
	name, path, get string
	first, second   func(revision string) any
}

func (w *world) wholes(b *browser) []whole {
	w.t.Helper()
	p := testkit.Project(w.t, w.s, "Water")
	karim, _ := testkit.Person(w.t, w.s, "Karim Ali", "collector", p)
	mina, _ := testkit.Person(w.t, w.s, "Mina Roy", "collector", p)
	person := func(status, language string) func(string) any {
		return func(r string) any {
			return PersonIn{Name: "Karim Ali", Email: karim.Email, Language: language, Status: status, Revision: r}
		}
	}
	project := func(colour, about string) func(string) any {
		return func(r string) any {
			return ProjectIn{Name: "Water", Colour: colour, Description: about, Status: "active", Revision: r}
		}
	}
	role := store.Role{ID: id.New(), Scope: "project", Name: "Helper", Caps: []authz.Cap{authz.FormRead}, CreatedAt: 1}
	list := store.List{ID: id.New(), Project: p, Name: "homes", Title: "Homes", Properties: []string{"village"}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
	w.tx(func(t *store.Tx) error {
		if err := t.PutRole(role); err != nil {
			return err
		}
		return t.CreateList(list)
	})
	can := func(caps ...authz.Cap) func(string) any {
		return func(r string) any { return RoleSave{Scope: "project", Name: "Helper", Can: caps, Revision: r} }
	}
	rules := func(title string, approval bool) func(string) any {
		return func(r string) any {
			return ListIn{Title: title, Settings: store.ListSettings{Access: "all", Conflicts: "newest", Approval: approval}, Revision: r}
		}
	}
	settings := func(hours, pin int) func(string) any {
		return func(r string) any {
			st := Settings{Settings: w.s.Settings(), Revision: r}
			st.Name, st.SessionHours, st.Policy.PINMin = "Test Trust", hours, pin
			return st
		}
	}
	mail := func(port int, name string) func(string) any {
		return func(r string) any {
			return MailIn{Host: "127.0.0.1", Port: port, Encryption: "none", From: "server@example.org", Name: name, Revision: r}
		}
	}
	var form, sealed FormOut
	for i, f := range []*FormOut{&form, &sealed} {
		text := strings.Replace(small("1", "int"), "a/b", []string{"first", "second"}[i], 1)
		b.ok("POST", "/api/v1/projects/"+p+"/forms", FormNew{Draft: FormDraftIn{XForm: b.formFile(p, text)}}, f)
	}
	set := func(name string, days int) func(string) any {
		return func(r string) any {
			return FormIn{Name: name, Status: "draft", Access: "project", Settings: FormSettings{KeepSentDays: days}, Revision: r}
		}
	}
	listed := func(people ...string) func(string) any {
		return func(r string) any { return FormPeopleIn{"listed", people, r} }
	}
	first, second := w.keyHolder(), w.keyHolder()
	keys := func(recipients ...string) func(string) any {
		return func(r string) any {
			return FormEncryptionIn{Mode: "e2ee", Recipients: recipients, Holders: []string{"Asha", "Mina"}[:len(recipients)], Revision: r}
		}
	}
	at := func(f FormOut) string { return "/api/v1/forms/" + f.ID }
	return []whole{
		{"a person", "/api/v1/people/" + karim.ID, "", person("disabled", ""), person("active", "bn")},
		{"a project", "/api/v1/projects/" + p, "", project("rose", ""), project("", "Wells and pumps")},
		{"a role", "/api/v1/roles/" + role.ID, "/api/v1/roles", can(authz.ProjectRead), can(authz.FormRead, authz.ListRead)},
		{"a list", "/api/v1/lists/" + list.ID, "", rules("Homes", true), rules("Households", false)},
		{"the settings", "/api/v1/settings", "", settings(20, 6), settings(12, 8)},
		{"the mail server", "/api/v1/settings/mail", "", mail(25, ""), mail(26, "Test Trust")},
		{"a form", at(form), "", set("Visit", 0), set("Home visit", 3)},
		{"people of a form", at(form) + "/people", "", listed(karim.ID), listed(mina.ID)},
		{"key holders", at(sealed) + "/encryption", at(sealed), keys(first), keys(first, second)},
	}
}

func (w *world) keyHolder() string {
	w.t.Helper()
	key, err := crypto.NewSealer()
	if err != nil {
		w.t.Fatal(err)
	}
	return key.Recipient()
}

// seen returns the revision of a thing as a page gets to know it.
func (b *browser) seen(x whole) string {
	b.t.Helper()
	var in struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(b.opened(x.path, []byte(`{"revision":""}`)), &in); err != nil || in.Revision == "" {
		b.t.Fatalf("%s has no revision", x.name)
	}
	return in.Revision
}

// Two people have the same page open. What the first one saves must not be undone by the second, whose
// page still shows how it was.
func TestAPageThatWasOpenedEarlierOverwritesNothing(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		one, other := w.as("Rina Das", authz.RoleOwner, ""), w.as("Asha Paul", authz.RoleOwner, "")
		for _, x := range w.wholes(one) {
			t.Run(x.name, func(t *testing.T) {
				before := other.seen(x)
				var saved struct{ Revision string }
				one.ok("PUT", x.path, x.first(one.seen(x)), &saved)
				now := one.seen(x)
				if now == before || now != saved.Revision {
					t.Errorf("before %q, saved %q, then %q", before, saved.Revision, now)
				}
				for _, stale := range []string{before, "unknown"} {
					other.fails("PUT", x.path, x.second(stale), "changed_meanwhile")
				}
				if got := one.seen(x); got != now {
					t.Error("a refused change was saved")
				}
				other.ok("PUT", x.path, x.second(now), nil)
			})
		}
	})
}

// Somebody takes a name off the list while a colleague opens the form to everybody. A page that said "Saved"
// now would still show that only those on the list get it.
func TestTheListOfAFormIsNotSavedPastItsAccess(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		b := w.as("Rina Das", authz.RoleOwner, "")
		for _, x := range w.wholes(b) {
			if x.name != "people of a form" {
				continue
			}
			b.ok("PUT", x.path, x.first(b.seen(x)), nil)
			before := b.seen(x)
			form := whole{path: strings.TrimSuffix(x.path, "/people")}
			b.ok("PUT", form.path, FormIn{Name: "Visit", Status: "draft", Access: "project", Revision: b.seen(form)}, nil)
			b.fails("PUT", x.path, x.second(before), "changed_meanwhile")
			var now FormPeopleOut
			if b.ok("GET", x.path, nil, &now); now.Access != "project" || len(now.People) != 1 {
				t.Errorf("%+v", now)
			}
		}
	})
}

// They press Save at the same moment: one of them wins, and the others are told.
func TestOfSeveralSavesAtOnceOneIsKept(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		b := newWorld(t, s, c).as("Rina Das", authz.RoleOwner, "")
		p := testkit.Project(t, s, "Water")
		seen := b.seen(whole{path: "/api/v1/projects/" + p})
		var kept, told atomic.Int32
		var wg sync.WaitGroup
		for i := range 6 {
			wg.Go(func() {
				switch b.code("PUT", "/api/v1/projects/"+p, ProjectIn{Name: fmt.Sprint("Water ", i), Colour: "teal", Status: "active", Revision: seen}) {
				case "":
					kept.Add(1)
				case "changed_meanwhile":
					told.Add(1)
				}
			})
		}
		wg.Wait()
		if kept.Load() != 1 || told.Load() != 5 {
			t.Errorf("%d were kept and %d told", kept.Load(), told.Load())
		}
	})
}

// A page of a person is not out of date because they were given a role or signed in.
func TestOnlyWhatIsSavedMakesAPageOld(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		x := whole{path: "/api/v1/people/" + karim.ID}
		seen := owner.seen(x)
		owner.ok("POST", x.path+"/roles", RoleIn{Role: "auditor"}, nil)
		w.signIn(karim)
		owner.ok("PUT", x.path, PersonIn{Name: "Karim Uddin", Email: karim.Email, Status: "active", Revision: seen}, nil)
	})
}

// The page of one's own account changes one thing and sends only that one.
func TestMyNameAndMyLanguageAreSavedApart(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		b := w.signIn(karim)
		var me Me
		b.ok("PATCH", "/api/v1/me", MeIn{Language: new("bn")}, &me)
		if me.Name != "Karim Ali" || me.Language != "bn" {
			t.Errorf("%+v", me)
		}
		b.ok("PATCH", "/api/v1/me", MeIn{Name: new("Karim Uddin")}, &me)
		if me.Name != "Karim Uddin" || me.Language != "bn" {
			t.Errorf("%+v", me)
		}
		// An administrator corrects the name while the choice of a language is on its way.
		h := w.hold(b, "PATCH /api/v1/me", MeIn{Language: new("en")})
		owner.ok("PUT", "/api/v1/people/"+karim.ID, PersonIn{Name: "Karim Ahmed", Email: karim.Email, Language: "bn", Status: "active"}, nil)
		if got := h.finish(); got != "changed_meanwhile" {
			t.Errorf("%q", got)
		}
		b.ok("GET", "/api/v1/me", nil, &me)
		if me.Name != "Karim Ahmed" {
			t.Errorf("the old name came back: %+v", me)
		}
	})
}
