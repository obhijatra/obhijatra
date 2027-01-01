// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Settings are the settings of the server as a page saw them.
type Settings struct {
	site.Settings
	Revision string `json:"revision"`
}

func settingsOut(s site.Settings) Settings { return Settings{s, revisionOf(s)} }

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	Seq        int64           `json:"seq"`
	At         int64           `json:"at"`
	ActorKind  string          `json:"actor_kind"`
	ActorID    string          `json:"actor_id"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	ObjectKind string          `json:"object_kind"`
	ObjectID   string          `json:"object_id"`
	ObjectName string          `json:"object_name"`
	Project    string          `json:"project"`
	Details    json.RawMessage `json:"details"`
	IP         string          `json:"ip"`
}

// AuditPage is part of the audit log, newest first. Before is the cursor for the next page; 0 at the end.
type AuditPage struct {
	Entries []AuditEntry `json:"entries"`
	Before  int64        `json:"before"`
}

// AuditCheck is the outcome of checking the whole log.
type AuditCheck struct {
	OK      bool   `json:"ok"`
	Entries int64  `json:"entries"`
	Problem string `json:"problem"`
}

// settingsChange says for the audit log which settings differ, and from what to what for those that
// protect the server and its devices. The values of others are left out: they may be anything.
func settingsChange(old, new site.Settings) map[string]any {
	before, after := flatten(old), flatten(new)
	changed, from, to := []string{}, map[string]any{}, map[string]any{}
	for k, v := range after {
		if reflect.DeepEqual(before[k], v) {
			continue
		}
		changed = append(changed, k)
		if k == "second_step" || strings.HasPrefix(k, "session_") || strings.HasPrefix(k, "policy.") || strings.HasPrefix(k, "outside.") {
			from[k], to[k] = before[k], v
		}
	}
	slices.Sort(changed)
	return map[string]any{"changed": changed, "from": from, "to": to}
}

// flatten returns the settings by their JSON names, with those inside another as "policy.<name>".
func flatten(s site.Settings) map[string]any {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	for _, group := range []string{"policy", "outside"} {
		inside, _ := out[group].(map[string]any)
		delete(out, group)
		for k, v := range inside {
			out[group+"."+k] = v
		}
	}
	return out
}

func (a *API) siteRoutes() {
	route(a, "GET /api/v1/settings", Site(authz.SiteManage), func(_ *Req, _ None) (Settings, error) {
		return settingsOut(a.Site.Settings()), nil
	})
	route(a, "PUT /api/v1/settings", Site(authz.SiteManage).Confirmed(), func(r *Req, in Settings) (Settings, error) {
		if f, why := in.Check(); f != "" {
			return in, Invalid(f, why)
		}
		err := a.Site.SaveSettings(r.Ctx(), func(t *store.Tx, old site.Settings) (site.Settings, error) {
			if revisionOf(old) != in.Revision {
				return old, errChanged
			}
			// Links for a password begin with it, and phones move to it.
			if in.URL != old.URL && !authz.Whole(r.Who) {
				return old, Invalid("url", "address_whole")
			}
			return in.Settings, audit.Append(t, a.Site.Clock.Ms(), r.Who, audit.Event{Action: "site.settings", ObjectKind: "site", ObjectID: a.Site.ID, IP: r.Origin.IP, Details: settingsChange(old, in.Settings)})
		})
		if err == nil {
			osp.TellOfOldAddress(r.Ctx(), a.Site)
		}
		return settingsOut(in.Settings), err
	})
	asked := func(r *Req) audit.Query {
		// Cut, because an export notes them in the log. Everything that is really there is shorter.
		get := func(name string) string { return truncate(r.query(name), 100) }
		return audit.Query{Action: get("action"), Actor: get("actor"), Object: get("object"), Project: get("project")}
	}
	route(a, "GET /api/v1/audit", Site(authz.AuditRead), func(r *Req, _ None) (out AuditPage, err error) {
		out.Entries = []AuditEntry{}
		q := asked(r)
		q.Before, _ = strconv.ParseInt(r.query("before"), 10, 64)
		q.Limit = 100
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			es, names, err := audit.List(t, q)
			for _, e := range es {
				out.Entries = append(out.Entries, AuditEntry{e.Seq, e.At, e.ActorKind, e.ActorID, names[e.ActorID], e.Action, e.ObjectKind, e.ObjectID, names[e.ObjectID], e.Project, json.RawMessage(e.Details), e.IP})
			}
			if len(es) == 100 {
				out.Before = es[99].Seq
			}
			return err
		})
		return out, err
	})
	// The same choice of entries as in the page, as one file.
	raw(a, "GET /api/v1/audit/export", Site(authz.AuditRead), func(r *Req) error {
		attachment(r.W, "audit-log.csv", "text/csv; charset=utf-8")
		if r.Method == http.MethodHead {
			return nil
		}
		q := asked(r)
		err := a.Site.DB.Write(r.Ctx(), func(t *store.Tx) error {
			details := map[string]any{}
			for name, v := range map[string]string{"action": q.Action, "actor": q.Actor, "object": q.Object} {
				if v != "" {
					details[name] = v
				}
			}
			return audit.Append(t, a.Site.Clock.Ms(), r.Who, audit.Event{Action: "audit.exported", Project: q.Project, IP: r.Origin.IP, Details: details})
		})
		if err != nil {
			return err
		}
		return audit.WriteCSV(r.Ctx(), a.Site.DB, r.W, q)
	})
	route(a, "POST /api/v1/audit/check", Site(authz.AuditRead), func(r *Req, _ None) (out AuditCheck, err error) {
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			n, err := audit.Verify(t)
			out = AuditCheck{OK: err == nil, Entries: n}
			if err != nil {
				out.Problem = err.Error()
			}
			return nil
		})
		return out, err
	})
}
