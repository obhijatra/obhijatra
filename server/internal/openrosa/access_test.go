// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// make connects a phone and returns only what went wrong.
func (o *office) makes(who authz.Principal, project string, p openrosa.Phone) error {
	o.t.Helper()
	sc, err := authz.Decide(who, authz.DevicesManage, project)
	if err != nil {
		return err
	}
	_, _, err = openrosa.Access{Site: o.s}.Make(ctx, sc, p, people.Origin{IP: "192.0.2.1"})
	return err
}

// TestWhoMayConnectAPhone: nobody gets to see more through the phone of somebody else than they see themselves.
func TestWhoMayConnectAPhone(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		north := authz.Rows{Kind: "match", Field: "district", Property: "district"}
		in := func(district string) map[string]string { return map[string]string{"district": district} }
		_, supervisor := testkit.Person(t, o.s, "Abdul Khan", "supervisor", o.project)
		_, limited := datatest.Limited(t, o.s, "Nila Sen", "supervisor", o.project, north, in("North"))
		northern, _ := datatest.Limited(t, o.s, "Nuru Mia", "collector", o.project, north, in("North"))
		manager, _ := testkit.Person(t, o.s, "Mina Das", "data-manager", o.project)
		boss := o.boss
		reader, analyst := testkit.Person(t, o.s, "Ana Lyst", "analyst", o.project)
		strange, _ := testkit.Person(t, o.s, "Lina Sen", "collector", testkit.Project(t, o.s, "Schools"))
		until := func(d time.Duration) int64 { return o.clk.Now().Add(d).UnixMilli() }
		brief := boss
		brief.Grants = []authz.Grant{boss.Grants[0]}
		brief.Grants[0].ExpiresAt = until(24 * time.Hour)

		for name, x := range map[string]struct {
			who   authz.Principal
			phone openrosa.Phone
			want  error
		}{
			"a manager for a collector":                  {boss, openrosa.Phone{Account: o.karim.ID, Name: "x"}, nil},
			"a supervisor for a collector":               {supervisor, openrosa.Phone{Account: o.karim.ID, Name: "x"}, nil},
			"for somebody who may do more, but not here": {supervisor, openrosa.Phone{Account: manager.ID, Name: "x"}, nil},
			"for themselves":                             {boss, openrosa.Phone{Account: boss.Account, Name: "x"}, nil},
			"for somebody outside one's district":        {limited, openrosa.Phone{Account: o.karim.ID, Name: "x"}, authz.ErrDenied},
			// The phone gets all rows of the lists that the forms read, whatever the limit of its person is.
			"for somebody in one's district":   {limited, openrosa.Phone{Account: northern.ID, Name: "x"}, authz.ErrDenied},
			"for longer than one's own role":   {brief, openrosa.Phone{Account: o.karim.ID, Name: "x"}, authz.ErrOutlasts},
			"until one's own role ends":        {brief, openrosa.Phone{Account: o.karim.ID, Name: "x", ExpiresAt: until(24 * time.Hour)}, nil},
			"until a time that is over":        {boss, openrosa.Phone{Account: o.karim.ID, Name: "x", ExpiresAt: until(0)}, openrosa.ErrPast},
			"without a name":                   {boss, openrosa.Phone{Account: o.karim.ID}, people.ErrName},
			"with a name that is far too long": {boss, openrosa.Phone{Account: o.karim.ID, Name: strings.Repeat("x", 121)}, people.ErrName},
			// It would show them no form, and not say why.
			"for somebody who only reads":      {boss, openrosa.Phone{Account: reader.ID, Name: "x"}, people.ErrNotCollecting},
			"for somebody without a role here": {boss, openrosa.Phone{Account: strange.ID, Name: "x"}, people.ErrNotCollecting},
			"for nobody":                       {boss, openrosa.Phone{Account: id.New(), Name: "x"}, store.ErrNotFound},
			"without the right to":             {analyst, openrosa.Phone{Account: o.karim.ID, Name: "x"}, authz.ErrDenied},
		} {
			if got := o.makes(x.who, o.project, x.phone); !errors.Is(got, x.want) {
				t.Errorf("%s: %v, want %v", name, got, x.want)
			}
		}

		o.switched(o.owner(), "disabled")
		if got := o.makes(boss, o.project, openrosa.Phone{Account: o.karim.ID, Name: "x"}); !errors.Is(got, people.ErrDisabled) {
			t.Errorf("for somebody who is switched off: %v", got)
		}
		testkit.Settings(t, o.s, func(n *site.Settings) { n.SecondStep = "managers" })
		if got := o.makes(boss, o.project, openrosa.Phone{Account: manager.ID, Name: "x"}); !errors.Is(got, people.ErrSecondStep) {
			t.Errorf("for somebody who still needs a second step: %v", got)
		}
		o.must(o.makes(boss, o.project, openrosa.Phone{Account: o.mina.ID, Name: "x"}))
		o.letIn(false)
		if got := o.makes(boss, o.project, openrosa.Phone{Account: o.mina.ID, Name: "x"}); !errors.Is(got, openrosa.ErrOff) {
			t.Errorf("while such apps are not let in: %v", got)
		}
	})
}

// TestWhoMayCutOffAPhone also holds while such apps are not let in: whoever closes the door wants to clean up.
func TestWhoMayCutOffAPhone(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		access := openrosa.Access{Site: o.s}
		phone, _ := o.connect(o.karim)
		_, neighbour := testkit.Person(t, o.s, "Neigh Bour", "project-manager", testkit.Project(t, o.s, "Schools"))
		_, limited := datatest.Limited(t, o.s, "Nila Sen", "supervisor", o.project, authz.Rows{Kind: "match", Field: "district", Property: "district"}, map[string]string{"district": "North"})
		end := func(who authz.Principal, project string) error {
			sc, err := authz.Decide(who, authz.DevicesManage, project)
			o.must(err)
			return access.End(ctx, sc, phone.ID, people.Origin{IP: "192.0.2.1"})
		}
		for name, got := range map[string]error{
			"somebody in another project":  end(neighbour, neighbour.Grants[0].Project),
			"somebody of another district": end(limited, o.project),
		} {
			if !errors.Is(got, store.ErrNotFound) {
				t.Errorf("%s: %v", name, got)
			}
		}
		if err := access.End(ctx, o.may(authz.TeamRead), phone.ID, people.Origin{}); !errors.Is(err, authz.ErrDenied) {
			t.Errorf("with another right: %v", err)
		}
		o.letIn(false)
		o.must(end(o.boss, o.project))
		o.must(end(o.boss, o.project))
		if n := o.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'survey_app.ended'`); n != 1 {
			t.Errorf("%d entries", n)
		}
	})
}

// TestWhatIsKeptOfAPassword: the database holds nothing with which somebody could sign in, and the log does not
// name the user name.
func TestWhatIsKeptOfAPassword(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		phone, a := o.connect(o.karim)
		_, doc := record(answers{Name: "Rina"})
		a.gives(a.post(theRecord(doc)), 201, "stored")
		for table, rows := range testkit.Rows(t, o.s.DB) {
			for _, row := range rows {
				if strings.Contains(row, a.password) || table != "survey_apps" && strings.Contains(row, a.username) {
					t.Errorf("%s: %s", table, row)
				}
			}
		}
		// What one server keeps for one phone opens for no other.
		other, _ := o.connect(o.mina)
		if bytes.Equal(other.Secret, phone.Secret) {
			t.Error("the same secret")
		}
		o.exec(`UPDATE survey_apps SET secret = ? WHERE id = ?`, other.Secret, phone.ID)
		if r := a.do("GET", a.base+"/formList", "", nil); r.status != 500 {
			t.Errorf("a secret that was moved: %d", r.status)
		}
		// The log says who sent the record, and through which phone.
		var kind, actor string
		o.read(func(t *store.Tx) error {
			return t.Row(`SELECT actor_kind, actor_id FROM audit_log WHERE action = 'submission.received'`, nil, &kind, &actor)
		})
		if kind != "survey_app" || actor != o.karim.ID && actor != phone.ID {
			t.Errorf("%s %s", kind, actor)
		}
	})
}
