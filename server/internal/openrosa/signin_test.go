// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// everywhere lists every address that there is, and some that there are not.
func (o *office) everywhere() []string {
	v := "/forms/" + o.version.ID
	return []string{"GET /formList", "GET " + v + "/form.xml", "GET " + v + "/manifest", "GET " + v + "/files/logo.png", "GET " + v + "/rows/villages.csv?id=1",
		"HEAD /submission", "POST /submission", "GET /submission", "GET /", "GET /nothing", "DELETE /formList", "GET " + v}
}

func TestNothingIsThereWhileOtherAppsAreNotLetIn(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		a.formList() // so that the password is sent along
		o.letIn(false)
		for _, with := range []*app{a, o.appFor("nobody", "")} {
			for _, at := range o.everywhere() {
				method, path, _ := strings.Cut(at, " ")
				r := with.once(method, a.base+path, "", nil)
				if r.status != http.StatusNotFound || r.header.Get("WWW-Authenticate") != "" {
					t.Errorf("%s: %d %v", at, r.status, r.header)
				}
				if method != "HEAD" {
					with.gives(r, http.StatusNotFound, "does not let other survey apps in")
				}
			}
		}
		_, doc := record(answers{Name: "Rina"})
		a.gives(a.post(theRecord(doc)), http.StatusNotFound, "does not let")
		if o.records() != 0 {
			t.Error("a record was stored")
		}
		o.letIn(true)
		a.formList()
	})
}

func TestNobodyGetsInWithoutAPassword(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		for _, at := range o.everywhere() {
			method, path, _ := strings.Cut(at, " ")
			r := a.once(method, a.base+path, "", nil)
			if want := http.StatusUnauthorized; r.status != want && r.status != http.StatusNotFound {
				t.Errorf("%s: %d", at, r.status)
			} else if offers := r.header.Values("WWW-Authenticate"); r.status == want && (len(offers) != 1 || strings.Contains(offers[0], "stale")) {
				// Basic would show the password to everybody on the way here.
				t.Errorf("%s: %q", at, offers)
			}
		}
	})
}

// TestWhoeverGuessesLearnsNothing: the answers do not tell which user names exist.
func TestWhoeverGuessesLearnsNothing(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		phone, good := o.connect(o.karim)
		answer := func(username, password string) string {
			a := o.appFor(username, password)
			r := a.do("GET", a.base+"/formList", "", nil)
			a.gives(r, http.StatusUnauthorized, "not right")
			r.header.Del("Date")
			offer := r.header.Get("WWW-Authenticate")
			return fmt.Sprint(len(r.header), len(offer), string(r.body))
		}
		wrong := answer(phone.Username, "abcdefghjkmnpqrstuvwxyz2")
		for _, name := range []string{"karim-9999", "", "x", "Karim", strings.ToUpper(phone.Username), strings.Repeat("a", 300), "karim'--", "\u09b0"} {
			if got := answer(name, good.password); name != "" && got != wrong {
				t.Errorf("%q: %s, not %s", name, got, wrong)
			}
		}
	})
}

func TestAccessThatIsOver(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		list := func(a *app) reply { return a.do("GET", a.base+"/formList", "", nil) }
		access := openrosa.Access{Site: o.s}

		phone, a := o.connect(o.karim)
		_, other := o.connect(o.karim)
		a.formList()
		o.must(access.End(ctx, o.may(authz.DevicesManage), phone.ID, people.Origin{}))
		a.gives(list(a), http.StatusUnauthorized, "has ended")
		_, doc := record(answers{Name: "Rina"})
		a.gives(a.post(theRecord(doc)), http.StatusUnauthorized, "has ended")
		other.formList()

		made, password, err := access.Make(ctx, o.may(authz.DevicesManage), openrosa.Phone{Account: o.mina.ID, Name: "x", ExpiresAt: o.s.Clock.Ms() + time.Hour.Milliseconds()}, people.Origin{})
		o.must(err)
		b := o.appFor(made.Username, password)
		b.formList()
		o.clk.Add(time.Hour)
		b.gives(list(b), http.StatusUnauthorized, "has ended")

		// Somebody without a role has nothing to do, but their phone is still theirs.
		o.exec(`DELETE FROM grants WHERE account_id = ?`, o.karim.ID)
		if got := other.formList(); len(got) != 0 {
			t.Errorf("%+v", got)
		}
		other.gives(other.do("GET", other.base+"/forms/"+o.version.ID+"/form.xml", "", nil), http.StatusNotFound, "nothing here")
		other.gives(other.post(theRecord(doc)), http.StatusForbidden, "may not send")

		o.must(people.Service{Site: o.s}.Update(ctx, o.owner(), store.Account{ID: o.karim.ID, Name: o.karim.Name, Email: o.karim.Email, Language: "en", Status: "disabled"}, people.Origin{}))
		other.gives(list(other), http.StatusUnauthorized, "has ended")
		if o.records() != 0 {
			t.Error("a record was stored")
		}
	})
}

// owner returns somebody who may do everything.
func (o *office) owner() authz.Principal {
	_, p := testkit.Person(o.t, o.s, "Owner "+id.New(), authz.RoleOwner, "")
	return p
}

func TestDigestIsReadStrictly(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	a.formList()
	at := a.base + "/formList"
	signed := func(method, address string) string {
		r, _ := http.NewRequestWithContext(ctx, method, address, nil)
		a.authorise(r)
		return r.Header.Get("Authorization")
	}
	good := signed("GET", at)
	try := func(method, address string, authorization ...string) int {
		a.header["Authorization"] = authorization
		defer a.header.Del("Authorization")
		return a.once(method, address, "", nil).status
	}
	swap := func(old, new string) string {
		if !strings.Contains(good, old) {
			t.Fatalf("no %q in %q", old, good)
		}
		return strings.Replace(good, old, new, 1)
	}
	if got := try("GET", at, good); got != http.StatusOK {
		t.Fatalf("%d", got)
	}
	for name, h := range map[string][]string{
		"for another address":           {signed("GET", at+"?formID=x")},
		"for another method":            {signed("HEAD", at)},
		"another realm":                 {swap(`realm="Obhijatra"`, `realm="Other"`)},
		"another algorithm":             {swap("algorithm=MD5", "algorithm=SHA-256")},
		"another protection":            {swap("qop=auth", "qop=auth-int")},
		"the old way without qop":       {swap("qop=auth, ", "")},
		"without a count":               {swap("nc=00000001, ", "")},
		"a count that is none":          {swap("nc=00000001", "nc=1")},
		"something twice":               {good + `, username="x"`},
		"a hashed user name":            {good + `, userhash=true`},
		"without a comma":               {swap(", qop", " qop")},
		"a quote that stays open":       {good + `, opaque="`},
		"two at once":                   {good, good},
		"nothing in it":                 {"Digest "},
		"a name that nobody knows":      {"Bearer " + a.password},
		"a header that is far too long": {good + `, opaque="` + strings.Repeat("x", 5000) + `"`},
		"with a nonce of another place": {swap(a.challenge["nonce"], strings.Repeat("A", 32))},
		"with the password in the open": {"Basic " + base64.StdEncoding.EncodeToString([]byte(a.username+":"+a.password))},
	} {
		if got := try("GET", at, h...); got != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, got)
		}
	}
	// A proxy may have written the address in another way.
	if got := try("GET", a.base+"/formL%69st", good); got != http.StatusOK {
		t.Errorf("the same address written in another way: %d", got)
	}
}

func TestANonceGrowsOld(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		a.formList()
		o.clk.Add(4*time.Minute + 59*time.Second)
		a.formList()
		o.restart() // the server keeps no nonces, so it does not forget any
		a.base = o.srv.URL + "/openrosa"
		a.formList()
		if a.wanted != 1 {
			t.Errorf("asked for the password %d times", a.wanted)
		}
		o.clk.Add(time.Second)
		a.formList()
		if a.wanted != 2 || a.challenge["stale"] != "true" {
			t.Errorf("asked for the password %d times, %v", a.wanted, a.challenge)
		}

		// What an app sends may be large. It learns only afterwards that its nonce was too old, so that lasts
		// longer there.
		o.clk.Add(2*time.Hour - time.Second)
		_, doc := record(answers{Name: "Rina"})
		a.gives(a.post(theRecord(doc)), http.StatusCreated, "stored")
		if a.wanted != 2 {
			t.Errorf("asked for the password %d times", a.wanted)
		}
		o.clk.Add(time.Second)
		a.gives(a.post(theRecord(doc)), http.StatusCreated, "stored")
		if a.wanted != 3 || a.challenge["stale"] != "true" || o.records() != 1 {
			t.Errorf("asked for the password %d times, %v, %d records", a.wanted, a.challenge, o.records())
		}
		// Somebody who has an old nonce and no password is told nothing about the nonce.
		a.password = "abc"
		o.clk.Add(3 * time.Hour)
		if a.do("GET", a.base+"/formList", "", nil); a.challenge["stale"] != "" {
			t.Errorf("%v", a.challenge)
		}
	})
}

// TestTooManyWrongPasswords: a whole district can share one address, so whoever has the right password gets in from
// there, whatever a stranger next to them does.
func TestTooManyWrongPasswords(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	o.behindProxy()
	phone, good := o.connect(o.karim)
	from := func(password, ip string) *app {
		a := o.appFor(phone.Username, password)
		a.header.Set("X-Forwarded-For", ip)
		a.header.Set("X-Forwarded-Proto", "https")
		return a
	}
	try := func(password, ip string) reply {
		a := from(password, ip)
		return a.do("GET", a.base+"/formList", "", nil)
	}

	wrong := 0
	for ; wrong < 200; wrong++ { // everybody at the other end of one line has the same first half of the address
		if r := try("wrong", fmt.Sprintf("2001:db8:1:2::%x", wrong)); r.status == http.StatusTooManyRequests {
			if r.header.Get("Retry-After") == "" {
				t.Errorf("%v", r.header)
			}
			good.gives(r, http.StatusTooManyRequests, "too many wrong tries")
			break
		} else if r.status != http.StatusUnauthorized {
			t.Fatal(r.status)
		}
	}
	if wrong != 30 {
		t.Errorf("%d wrong tries were let through", wrong)
	}
	for range 3 {
		if r := try(good.password, "2001:db8:1:2:9::1"); r.status != http.StatusOK {
			t.Errorf("the right password from the same address: %d", r.status)
		}
	}
	if r := try("wrong", "2001:db8:1:2::1"); r.status != http.StatusTooManyRequests {
		t.Errorf("a wrong one after that: %d", r.status)
	}
	if r := try("wrong", "2001:db8:1:3::1"); r.status != http.StatusUnauthorized {
		t.Errorf("a wrong one from another address: %d", r.status)
	}
	c.Add(10 * time.Second)
	if a, b := try("wrong", "2001:db8:1:2::1"), try("wrong", "2001:db8:1:2::1"); a.status != http.StatusUnauthorized || b.status != http.StatusTooManyRequests {
		t.Errorf("after a while: %d, %d", a.status, b.status)
	}
}

func TestBasicOnlyOverHTTPS(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	basic := func(password string) int {
		a.header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(a.username+":"+password)))
		defer a.header.Del("Authorization")
		return a.once("GET", a.base+"/formList", "", nil).status
	}
	if got := basic(a.password); got != http.StatusUnauthorized {
		t.Errorf("over http: %d", got)
	}
	a.header.Set("X-Forwarded-Proto", "https")
	if got := basic(a.password); got != http.StatusUnauthorized {
		t.Errorf("somebody who says that it is https: %d", got)
	}
	o.behindProxy()
	if got := basic(a.password); got != http.StatusOK {
		t.Errorf("over https: %d", got)
	}
	if got := basic("x"); got != http.StatusUnauthorized {
		t.Errorf("a wrong password: %d", got)
	}
	r := a.once("GET", a.base+"/formList", "", nil)
	if got := r.header.Values("WWW-Authenticate"); len(got) != 2 || !strings.HasPrefix(got[0], "Digest ") || got[1] != `Basic realm="Obhijatra", charset="UTF-8"` {
		t.Errorf("%q", got)
	}
}

// TestAddresses: an app sends its password only to the computer it was set up with, so every address in an
// answer names that one.
func TestAddresses(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	local := strings.TrimPrefix(o.srv.URL, "http://")
	for name, x := range map[string]struct {
		proxy      bool
		host, set  string
		want       string
		encryption string
	}{
		"nothing is set":                   {want: "http://" + local},
		"another computer is set":          {set: "https://survey.example.org", want: "http://" + local},
		"a proxy":                          {proxy: true, host: "survey.example.org", encryption: "https", want: "https://survey.example.org"},
		"a proxy, and set":                 {proxy: true, host: "Survey.Example.org", encryption: "https", set: "https://survey.example.org/", want: "https://survey.example.org"},
		"the server has moved since":       {proxy: true, host: "old.example.org", encryption: "https", set: "https://new.example.org", want: "https://old.example.org"},
		"a proxy that hides the name":      {proxy: true, host: "localhost:8080", encryption: "https", set: "https://survey.example.org", want: "https://survey.example.org"},
		"a proxy that hides the port":      {proxy: true, host: "survey.example.org", encryption: "https", set: "https://survey.example.org:8443", want: "https://survey.example.org:8443"},
		"a proxy that hides the address":   {proxy: true, host: "127.0.0.1:8080", encryption: "https", set: "https://survey.example.org", want: "https://survey.example.org"},
		"no proxy, and somebody says so":   {host: "evil.example.org", encryption: "https", want: "http://evil.example.org"},
		"a port that only the office uses": {host: "192.168.1.5:8443", want: "http://192.168.1.5:8443"},
	} {
		t.Run(name, func(t *testing.T) {
			o.api.TrustProxy, o.apps.TrustProxy = false, false
			if x.proxy {
				o.behindProxy()
			}
			testkit.Settings(t, s, func(n *site.Settings) { n.URL = x.set })
			a.header = http.Header{}
			if x.host != "" {
				a.header.Set("Host", x.host)
			}
			if x.encryption != "" {
				a.header.Set("X-Forwarded-Proto", x.encryption)
				a.header.Set("X-Forwarded-For", "192.0.2.7")
			}
			a.challenge = nil
			f := a.formList()[0]
			if !strings.HasPrefix(f.DownloadURL, x.want+"/openrosa/forms/") || !strings.HasPrefix(f.ManifestURL, x.want+"/openrosa/forms/") {
				t.Errorf("%s and %s, want %s", f.DownloadURL, f.ManifestURL, x.want)
			}
			f.ManifestURL = a.base + strings.TrimPrefix(f.ManifestURL, x.want+"/openrosa")
			for _, m := range a.manifest(f) {
				if !strings.HasPrefix(m.DownloadURL, x.want+"/openrosa/forms/") || m.IntegrityURL != "" && !strings.HasPrefix(m.IntegrityURL, x.want+"/openrosa/forms/") {
					t.Errorf("%+v, want %s", m, x.want)
				}
			}
		})
	}
}
