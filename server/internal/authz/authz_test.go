// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package authz

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Whoever makes a role must not take a right for a promise: one that no part of the server asks for says so.
func TestRightsWithoutAFeatureSaySo(t *testing.T) {
	source, err := os.ReadFile("catalogue.go")
	if err != nil {
		t.Fatal(err)
	}
	var used strings.Builder
	err = filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "catalogue.go") {
			return err
		}
		code, err := os.ReadFile(path)
		used.Write(code)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	names := map[Cap]string{}
	for _, m := range regexp.MustCompile(`(?m)^\t(\w+)\s+Cap = "([\w.]+)"`).FindAllSubmatch(source, -1) {
		names[Cap(m[2])] = string(m[1])
	}
	for language, note := range map[string]string{"en": "(not available yet)", "bn": "(এখনো চালু হয়নি)"} {
		file, err := os.ReadFile("../../../strings/people." + language + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var wording map[string]string
		if err := json.Unmarshal(file, &wording); err != nil {
			t.Fatal(err)
		}
		for _, c := range Catalogue {
			name := names[c.ID]
			if name == "" {
				t.Fatalf("%s has no constant", c.ID)
			}
			text := wording["cap_"+strings.ReplaceAll(string(c.ID), ".", "_")]
			works := regexp.MustCompile(`\bauthz\.` + name + `\b`).MatchString(used.String())
			if works == strings.HasSuffix(text, note) {
				t.Errorf("%s: %q, but the server asks for it: %v", c.ID, text, works)
			}
		}
	}
}

func with(role, project string, rows Rows) Principal {
	for _, r := range Builtin {
		if r.ID == role {
			return Principal{Kind: "account", Account: "me", Grants: []Grant{{Project: project, Role: role, Caps: r.Caps, Rows: rows}}}
		}
	}
	panic(role)
}

func TestCatalogueIsSound(t *testing.T) {
	for _, c := range Catalogue {
		for _, n := range c.Needs {
			if _, ok := byID[n]; !ok {
				t.Errorf("%s needs unknown %s", c.ID, n)
			}
		}
	}
	for _, r := range Builtin {
		for _, c := range r.Caps {
			if !Known(c, r.Scope) {
				t.Errorf("role %s holds %s, which does not fit its scope", r.ID, c)
			}
			for _, n := range byID[c].Needs {
				// Collectors do not browse forms on the website, so creating records needs only the project.
				if !slices.Contains(r.Caps, n) {
					t.Errorf("role %s holds %s without %s", r.ID, c, n)
				}
			}
		}
	}
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name    string
		p       Principal
		cap     Cap
		project string
		want    bool
	}{
		{"nobody", Principal{}, ProjectRead, "p1", false},
		{"owner anywhere", with(RoleOwner, "", AllRows), SubmissionRead, "p1", true},
		{"owner on the site", with(RoleOwner, "", AllRows), SiteManage, "", true},
		{"project role in its project", with("analyst", "p1", AllRows), SubmissionRead, "p1", true},
		{"project role elsewhere", with("analyst", "p1", AllRows), SubmissionRead, "p2", false},
		{"project role on the site", with("project-manager", "p1", AllRows), PeopleManage, "", false},
		{"project capability without a project", with(RoleOwner, "", AllRows), SubmissionRead, "", false},
		{"missing capability", with("collector", "p1", AllRows), SubmissionRead, "p1", false},
		{"people manager sees no data", with("people-manager", "", AllRows), ProjectRead, "p1", false},
		{"unknown capability", with(RoleOwner, "", AllRows), "nothing", "", false},
	}
	for _, c := range cases {
		s, err := Decide(c.p, c.cap, c.project)
		if (err == nil) != c.want || s.OK() != c.want {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

func TestNarrowing(t *testing.T) {
	p := with(RoleOwner, "", AllRows)
	p.Only = []Cap{FormRead}
	if Can(p, SubmissionRead, "p1") || !Can(p, FormRead, "p1") {
		t.Error("Only does not narrow")
	}
	p.OnlyProject = "p1"
	if Can(p, FormRead, "p2") || Can(p, SiteManage, "") {
		t.Error("OnlyProject does not narrow")
	}
	p.Only = []Cap{}
	if Can(p, FormRead, "p1") {
		t.Error("an empty list must allow nothing")
	}
}

func TestEverywhere(t *testing.T) {
	for name, c := range map[string]struct {
		p    Principal
		want bool
	}{
		"on the site":          {with(RoleOwner, "", AllRows), true},
		"in one project":       {with("project-manager", "p1", AllRows), false},
		"only their own":       {with(RoleOwner, "", Rows{Kind: "own"}), false},
		"without the right":    {with("people-manager", "", AllRows), false},
		"nobody in particular": {Principal{}, false},
	} {
		if got := Everywhere(c.p, SubmissionRead); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	narrow := with(RoleOwner, "", AllRows)
	narrow.OnlyProject = "p1"
	if Everywhere(narrow, SubmissionRead) {
		t.Error("whoever is limited to one project has nothing everywhere")
	}
}

func TestSeesNames(t *testing.T) {
	p := with("analyst", "p1", AllRows) // has no right to the team
	if !SeesNames(p, "p1") {
		t.Error("people are told who sent the records that they read")
	}
	p = with("data-manager", "p1", AllRows)
	p.Kind, p.Only = "apikey", []Cap{ProjectRead, FormRead, SubmissionRead}
	if SeesNames(p, "p1") {
		t.Error("a key gives away names although it does not say so")
	}
	p.Only = append(p.Only, TeamRead)
	if !SeesNames(p, "p1") || SeesNames(p, "p2") {
		t.Error("a key that may see the team sees it in its owner's project and nowhere else")
	}
}

func TestWithNeeds(t *testing.T) {
	got := WithNeeds([]Cap{SubmissionReview, ListRead, ListRead})
	if want := []Cap{ProjectRead, FormRead, SubmissionRead, SubmissionReview, ListRead}; !slices.Equal(got, want) {
		t.Errorf("%v, not %v", got, want)
	}
	if got := WithNeeds([]Cap{"nothing"}); !slices.Equal(got, []Cap{"nothing"}) {
		t.Errorf("an unknown one is there for the caller to refuse, not %v", got)
	}
	if got := WithNeeds(nil); len(got) != 0 {
		t.Error(got)
	}
}

func TestRows(t *testing.T) {
	own := Rows{Kind: "own"}
	match := Rows{Kind: "match", Field: "district", Property: "district"}
	p := with("supervisor", "p1", own)
	p.Grants = append(p.Grants, Grant{Project: "p1", Caps: []Cap{SubmissionRead}, Rows: match})
	s, _ := Decide(p, SubmissionRead, "p1")
	if len(s.Rows()) != 2 {
		t.Errorf("limits should add up: %v", s.Rows())
	}
	p.Grants = append(p.Grants, Grant{Project: "p1", Caps: []Cap{SubmissionRead}, Rows: AllRows})
	if s, _ = Decide(p, SubmissionRead, "p1"); len(s.Rows()) != 0 || !s.OK() {
		t.Errorf("an unlimited role should win: %v", s.Rows())
	}
	p.Grants = []Grant{{Project: "p1", Caps: []Cap{SubmissionRead}, Rows: Rows{Kind: "later-idea"}}}
	if s, _ = Decide(p, SubmissionRead, "p1"); len(s.Rows()) != 1 || s.Rows()[0].Kind != "none" {
		t.Errorf("an unknown limit must allow nothing: %v", s.Rows())
	}
}

func TestNobodyGivesMoreThanTheyHave(t *testing.T) {
	caps := func(role string) []Cap {
		for _, r := range Builtin {
			if r.ID == role {
				return r.Caps
			}
		}
		return nil
	}
	cases := []struct {
		name    string
		p       Principal
		project string
		role    string
		rows    Rows
		want    bool
	}{
		{"owner makes an owner", with(RoleOwner, "", AllRows), "", RoleOwner, AllRows, true},
		{"administrator makes an owner", with("administrator", "", AllRows), "", RoleOwner, AllRows, false},
		{"administrator makes an administrator", with("administrator", "", AllRows), "", "administrator", AllRows, true},
		{"people manager makes an administrator", with("people-manager", "", AllRows), "", "administrator", AllRows, false},
		{"people manager makes a people manager", with("people-manager", "", AllRows), "", "people-manager", AllRows, true},
		{"manager adds a collector", with("project-manager", "p1", AllRows), "p1", "collector", AllRows, true},
		{"manager adds to another project", with("project-manager", "p1", AllRows), "p2", "collector", AllRows, false},
		{"supervisor adds a collector", with("supervisor", "p1", AllRows), "p1", "collector", AllRows, false},
		{"limited manager gives an unlimited role", with("project-manager", "p1", Rows{Kind: "own"}), "p1", "analyst", AllRows, false},
		{"limited manager gives the same limit", with("project-manager", "p1", Rows{Kind: "own"}), "p1", "analyst", Rows{Kind: "own"}, true},
	}
	for _, c := range cases {
		if err := MayGrant(c.p, Grant{Project: c.project, Caps: caps(c.role), Rows: c.rows}, nil); (err == nil) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestLimitsAndEndDatesOfGifts(t *testing.T) {
	byDistrict := Rows{Kind: "match", Field: "district", Property: "district"}
	own := Rows{Kind: "own"}
	lives := func(d string) map[string]string { return map[string]string{"district": d} }
	with := func(role, project string, rows Rows, district string, until int64) Principal {
		p := with(role, project, rows)
		p.Properties = lives(district)
		p.Grants[0].ExpiresAt = until
		return p
	}
	gift := func(role, project string, rows Rows, until int64) Grant {
		g := with(role, project, rows, "", until).Grants[0]
		return g
	}
	dhaka := with("project-manager", "p1", byDistrict, "Dhaka", 0)
	cases := []struct {
		name  string
		p     Principal
		g     Grant
		to    map[string]string
		grant error
		cover error
	}{
		{"same value", dhaka, gift("analyst", "p1", byDistrict, 0), lives("Dhaka"), nil, nil},
		{"another value", dhaka, gift("analyst", "p1", byDistrict, 0), lives("Sylhet"), ErrDenied, ErrDenied},
		{"value in other letters", dhaka, gift("analyst", "p1", byDistrict, 0), lives("dhaka"), ErrDenied, ErrDenied},
		{"same value, typed in another way", with("project-manager", "p1", byDistrict, "ম\u09dfমনসিংহ", 0), gift("analyst", "p1", byDistrict, 0), lives("ম\u09af\u09bcমনসিংহ"), nil, nil},
		{"no value", dhaka, gift("analyst", "p1", byDistrict, 0), nil, ErrDenied, ErrDenied},
		{"no value on either side", with("project-manager", "p1", byDistrict, "", 0), gift("analyst", "p1", byDistrict, 0), lives(""), ErrDenied, ErrDenied},
		{"another rule", dhaka, gift("analyst", "p1", Rows{Kind: "match", Field: "home", Property: "district"}, 0), lives("Dhaka"), ErrDenied, ErrDenied},
		{"no limit", dhaka, gift("analyst", "p1", AllRows, 0), lives("Dhaka"), ErrDenied, ErrDenied},
		{"their own records are not mine", with("project-manager", "p1", own, "", 0), gift("analyst", "p1", own, 0), nil, nil, ErrDenied},
		{"unlimited covers any limit", with("project-manager", "p1", AllRows, "", 0), gift("analyst", "p1", byDistrict, 0), lives("Sylhet"), nil, nil},

		{"longer than mine", with("administrator", "", AllRows, "", 50), gift("administrator", "", AllRows, 0), nil, ErrOutlasts, ErrDenied},
		{"a little longer than mine", with("administrator", "", AllRows, "", 50), gift("administrator", "", AllRows, 51), nil, ErrOutlasts, ErrDenied},
		{"as long as mine", with("administrator", "", AllRows, "", 50), gift("administrator", "", AllRows, 50), nil, nil, nil},
		{"in a project, longer than mine", with("project-manager", "p1", AllRows, "", 50), gift("analyst", "p1", AllRows, 0), nil, ErrOutlasts, ErrDenied},
		{"a collector may stay", with("project-manager", "p1", AllRows, "", 50), gift("collector", "p1", AllRows, 0), nil, nil, nil},
		{"a viewer may stay, but I cannot be them", with("project-manager", "p1", AllRows, "", 50), gift("viewer", "p1", AllRows, 0), nil, nil, ErrDenied},

		{"a collector elsewhere", with("project-manager", "p1", AllRows, "", 0), gift("collector", "p2", AllRows, 0), nil, ErrDenied, ErrDenied},
		{"a collector of every project", with("people-manager", "", AllRows, "", 0), Grant{Caps: []Cap{ProjectRead, SubmissionCreate}, Rows: AllRows}, nil, ErrDenied, ErrDenied},
		{"a collector of a project I only see", with("viewer", "p1", AllRows, "", 0), gift("collector", "p1", AllRows, 0), nil, ErrDenied, nil},
	}
	for _, c := range cases {
		if err := MayGrant(c.p, c.g, c.to); err != c.grant {
			t.Errorf("%s: MayGrant: %v, want %v", c.name, err, c.grant)
		}
		if err := Covers(c.p, c.g, c.to); err != c.cover {
			t.Errorf("%s: Covers: %v, want %v", c.name, err, c.cover)
		}
	}

	// Two roles of one person: the longer one counts, and the shorter one does not get in its way.
	p := with("analyst", "p1", AllRows, "", 50)
	p.Grants = append(p.Grants, with("project-manager", "p1", AllRows, "", 80).Grants...)
	if err := MayGrant(p, gift("analyst", "p1", AllRows, 80), nil); err != nil {
		t.Error(err)
	}
	if Until(p, ProjectsCreate) != 0 || Until(with("project-creator", "", AllRows, "", 70), ProjectsCreate) != 70 {
		t.Error("Until is wrong")
	}
}

func TestSameRights(t *testing.T) {
	p := with("analyst", "p1", AllRows)
	p.Properties = map[string]string{"district": "Dhaka"}
	change := func(fn func(*Principal)) Principal {
		q := with("analyst", "p1", AllRows)
		q.Properties = map[string]string{"district": "Dhaka"}
		fn(&q)
		return q
	}
	elsewhere := with("viewer", "p2", AllRows).Grants[0]
	for name, c := range map[string]struct {
		now        Principal
		here, site bool
	}{
		"nothing":               {change(func(*Principal) {}), true, true},
		"their name":            {change(func(q *Principal) { q.Name = "Karim" }), true, true},
		"another person":        {change(func(q *Principal) { q.Account = "you" }), false, false},
		"their district":        {change(func(q *Principal) { q.Properties["district"] = "Sylhet" }), false, false},
		"fewer records":         {change(func(q *Principal) { q.Grants[0].Rows = Rows{Kind: "own"} }), false, false},
		"what the role can do":  {change(func(q *Principal) { q.Grants[0].Caps = q.Grants[0].Caps[1:] }), false, false},
		"how long it lasts":     {change(func(q *Principal) { q.Grants[0].ExpiresAt = 1 }), false, false},
		"no role any more":      {change(func(q *Principal) { q.Grants = nil }), false, false},
		"a role for the site":   {change(func(q *Principal) { q.Grants = append(q.Grants, with("auditor", "", AllRows).Grants...) }), false, false},
		"a role elsewhere":      {change(func(q *Principal) { q.Grants = append(q.Grants, elsewhere) }), true, false},
		"only some of it (key)": {change(func(q *Principal) { q.Only = []Cap{} }), false, false},
	} {
		if SameRights(p, c.now, "p1") != c.here || SameRights(p, c.now, "") != c.site {
			t.Errorf("%s changed: the same in the project %v, everywhere %v", name, SameRights(p, c.now, "p1"), SameRights(p, c.now, ""))
		}
	}
}
