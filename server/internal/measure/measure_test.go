// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package measure holds the two parts of tools/ci/measure.py that need the inside of the server: filling it with
// very many invented records, and playing many phones. Without OBHIJATRA_MEASURE they only try themselves with a few.
package measure

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

//go:embed household.xml
var household string

// filled is what measure.py and the phones have to know about a server that was filled.
type filled struct {
	Project string   `json:"project"`
	Form    string   `json:"form"`
	Version string   `json:"version"`
	Codes   []string `json:"codes"` // each connects one phone
	Records int      `json:"records"`
	Seconds float64  `json:"seconds"`
}

var (
	ctx       = context.Background()
	districts = []string{"dhaka", "sylhet", "rangpur", "khulna", "barishal", "rajshahi", "chattogram", "mymensingh"}
	names     = []string{"Selina", "Karim", "Mina", "Rafiq", "Hasina", "Jamal", "Rokeya", "Babul", "Salma", "Nazrul"}
	families  = []string{"Khatun", "Ali", "Roy", "Das", "Begum", "Hossain", "Parvin", "Mondal"}
)

// record is one invented visit to a household, about 2 KB, as a phone writes it.
func record(r *rand.Rand, day time.Time) (instance, text string) {
	pick := func(from []string) string { return from[r.IntN(len(from))] }
	yesNo := func() string { return pick([]string{"yes", "no"}) }
	person := func() string { return pick(names) + " " + pick(families) }
	instance = "uuid:" + id.New()
	begin := day.Add(-time.Duration(20+r.IntN(40)) * time.Minute)
	var b strings.Builder
	fmt.Fprintf(&b, `<data xmlns:orx="http://openrosa.org/xforms" id="measured" version="1"><start>%s</start><end>%s</end><district>%s</district><village>Village %d</village><name>%s</name><phone>0100000%04d</phone>`,
		begin.Format("2006-01-02T15:04:05.000Z07:00"), day.Format("2006-01-02T15:04:05.000Z07:00"), pick(districts), r.IntN(400), person(), r.IntN(10000))
	fmt.Fprintf(&b, `<place>%.6f %.6f %d 5</place><home><rooms>%d</rooms><roof>%s</roof><water>%s</water><toilet>%s</toilet><power>%s</power></home>`,
		22+r.Float64()*4, 88.5+r.Float64()*3.5, r.IntN(30), 1+r.IntN(5), pick([]string{"tin", "straw", "concrete"}), yesNo(), yesNo(), yesNo())
	fmt.Fprintf(&b, `<money><income>%d</income><savings>%d</savings><loan>%s</loan><crops>%s</crops></money>`,
		4000+r.IntN(20000), r.IntN(9000), yesNo(), pick([]string{"rice", "rice jute", "rice fish", "jute", "fish"}))
	for range 1 + r.IntN(6) {
		fmt.Fprintf(&b, `<member><member_name>%s</member_name><age>%d</age><sex>%s</sex><school>%s</school></member>`, person(), r.IntN(85), pick([]string{"f", "m"}), yesNo())
	}
	fmt.Fprintf(&b, `<remarks>%s</remarks><orx:meta><orx:instanceID>%s</orx:instanceID><orx:instanceName>Visit %d</orx:instanceName></orx:meta></data>`,
		strings.Repeat("The well is far away and the road is bad in the rain. ", r.IntN(4)), instance, r.IntN(1_000_000))
	return instance, b.String()
}

// fill sets up a server with an owner, a published form and very many records of the last year.
func fill(t *testing.T, c site.Config, records, phones int) filled {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Add(-time.Minute)
	clk := &testkit.Clock{}
	clk.Add(time.Duration(now.AddDate(-1, 0, 0).UnixMilli()) * time.Millisecond)
	c.Clock, c.Log = clk.Now, slog.New(slog.NewTextHandler(io.Discard, nil))
	s, err := site.Open(ctx, c)
	must(err)
	defer s.Close()

	testkit.Settings(t, s, func(*site.Settings) {})
	_, owner := testkit.Person(t, s, "Selina Parvin", "owner", "")
	out := filled{Project: testkit.Project(t, s, "Household visits"), Records: records}
	var collectors []store.Account
	for i := range max(phones, 1) {
		a, _ := testkit.Person(t, s, fmt.Sprintf("Collector %d", i+1), "collector", out.Project)
		collectors = append(collectors, a)
	}
	who, by := owner, forms.By{Who: owner}
	fs, svc := forms.Service{Site: s}, data.New(s)
	sha, _, err := fs.Upload(ctx, out.Project, strings.NewReader(household), by)
	must(err)
	f, err := fs.Create(ctx, out.Project, "", forms.Draft{XForm: sha}, by)
	must(err)
	var draft store.FormVersion
	must(s.DB.Read(ctx, func(tx *store.Tx) (err error) { draft, err = tx.FormDraft(f.ID); return err }))
	v, err := fs.Publish(ctx, f.ID, forms.Publication{Draft: draft.UpdatedAt, AcceptWarnings: true, AcceptDangers: true}, by)
	must(err)
	out.Form, out.Version = f.ID, v.ID
	var schema *xform.Schema
	must(s.DB.Read(ctx, func(tx *store.Tx) (err error) { f, v, schema, err = fs.Version(tx, v.ID); return err }))

	r := rand.New(rand.NewPCG(1, 2))
	step := 365 * 24 * time.Hour / time.Duration(max(records, 1))
	begun, told := time.Now(), time.Now()
	const together = 250
	for done := 0; done < records; done += together {
		must(s.DB.Write(ctx, func(tx *store.Tx) error {
			for i := done; i < min(done+together, records); i++ {
				clk.Add(step)
				instance, text := record(r, clk.Now())
				read, err := schema.Read([]byte(text))
				if err != nil {
					return err
				}
				who.Account = collectors[i%len(collectors)].ID
				got, err := svc.Receive(tx, who, data.Incoming{Form: f, Version: v, Schema: schema, Instance: instance,
					XML: []byte(text), Record: read, Source: "device", Account: who.Account})
				if err != nil {
					return err
				}
				if got.Status != data.Accepted {
					return fmt.Errorf("a record was %s: %s", got.Status, got.Reason)
				}
			}
			return nil
		}))
		if time.Since(told) > 30*time.Second {
			told = time.Now()
			fmt.Printf("%d records after %.0f s\n", done+together, time.Since(begun).Seconds())
		}
	}
	out.Seconds = time.Since(begun).Seconds()
	clk.Add(now.Sub(clk.Now())) // the codes count from now on
	for i := range phones {
		code, _, err := people.Service{Site: s}.EnrolCode(ctx, owner, collectors[i].ID, out.Project, 24*time.Hour, people.Origin{})
		must(err)
		out.Codes = append(out.Codes, code)
	}
	return out
}

// send connects the phones and lets all of them send at once.
func send(t *testing.T, base string, f filled, each int) osptest.Stats {
	t.Helper()
	var phones []*osptest.Client
	for _, code := range f.Codes {
		c, err := osptest.Enrol(ctx, base, code, "", &http.Client{Timeout: 2 * time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		phones = append(phones, c)
	}
	stats, err := osptest.Load(ctx, phones, each, func(_ *osptest.Client, _ int) osptest.Record {
		instance, text := record(rand.New(rand.NewPCG(rand.Uint64(), 1)), time.Now())
		return osptest.Record{Form: f.Form, Version: f.Version, Instance: instance, XML: text}
	})
	if err != nil {
		t.Fatal(err)
	}
	return stats
}

func number(t *testing.T, name string) int {
	t.Helper()
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return n
}

// TestMeasure is one step of measure.py ("fill" or "send"), or a small rehearsal of both.
func TestMeasure(t *testing.T) {
	folder := os.Getenv("OBHIJATRA_MEASURE")
	note := filepath.Join(folder, "filled.json")
	config := site.Config{Data: filepath.Join(folder, "data"), KeyFile: filepath.Join(folder, "keys", "keys.json"), DatabaseURL: os.Getenv("OBHIJATRA_DATABASE")}
	switch os.Getenv("OBHIJATRA_MEASURE_STEP") {
	case "fill":
		b, err := json.Marshal(fill(t, config, number(t, "OBHIJATRA_MEASURE_RECORDS"), number(t, "OBHIJATRA_MEASURE_PHONES")))
		if err = cmp.Or(err, os.WriteFile(note, b, 0o600)); err != nil {
			t.Fatal(err)
		}
	case "send":
		var f filled
		b, err := os.ReadFile(note) //nolint:gosec // our own note
		if err = cmp.Or(err, json.Unmarshal(b, &f)); err != nil {
			t.Fatal(err)
		}
		s := send(t, os.Getenv("OBHIJATRA_MEASURE_SERVER"), f, number(t, "OBHIJATRA_MEASURE_EACH"))
		if b, err = json.Marshal(map[string]float64{"records": float64(s.Records), "seconds": s.Total.Seconds(), "half": s.Half.Seconds(), "most": s.Most.Seconds()}); err == nil {
			err = os.WriteFile(filepath.Join(folder, "sent.json"), b, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	default:
		folder := t.TempDir()
		config := site.Config{Data: filepath.Join(folder, "data"), KeyFile: filepath.Join(folder, "keys.json")}
		f := fill(t, config, 300, 3)
		config.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
		s, err := site.Open(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		phones := osp.New(s, forms.Service{Site: s}, data.New(s), entities.Service{Site: s})
		if err := phones.Start(ctx); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(httpapi.New(s).Handler(map[string]http.Handler{"/osp/": phones}))
		defer server.Close()
		if got := send(t, server.URL, f, 2); got.Records != 6 {
			t.Errorf("%d records were sent, want 6", got.Records)
		}
		var n int
		if err := s.DB.Read(ctx, func(tx *store.Tx) error {
			return tx.Row(`SELECT count(*) FROM submissions WHERE form_id = ?`, []any{f.Form}, &n)
		}); err != nil || n != 306 {
			t.Errorf("there are %d records (%v), want 306", n, err)
		}
	}
}
