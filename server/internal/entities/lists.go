// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// ListNew describes a list to make by hand.
type ListNew struct {
	Name       string
	Title      string
	Properties []string
	Settings   store.ListSettings
}

// List returns a list of the project the scope is for.
func (s Service) List(t *store.Tx, may authz.Scope, list string) (store.List, error) {
	l, err := t.List(list)
	if err == nil && (!may.OK() || l.Project != may.Project()) {
		err = store.ErrNotFound
	}
	return l, err
}

// CreateList makes an empty list.
func (s Service) CreateList(ctx context.Context, may authz.Scope, in ListNew, ip string) (store.List, error) {
	in.Name = composed(in.Name)
	l := store.List{ID: id.New(), Project: may.Project(), Name: in.Name, CreatedAt: s.Site.Clock.Ms(), CreatedBy: may.Who().Account}
	err := everyRow(may)
	if err != nil {
		return l, err
	}
	if err := CheckListName(in.Name); err != nil {
		return l, err
	}
	if in.Title == "" {
		in.Title = in.Name
	}
	if l.Title, err = cleanTitle(in.Title); err != nil {
		return l, err
	}
	if l.Properties, err = addProperties(nil, in.Properties); err != nil {
		return l, err
	}
	if l.Settings, err = checkSettings(l, in.Settings); err != nil {
		return l, err
	}
	return l, s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.LockLists(); err != nil {
			return err
		}
		if _, other, err := listNamed(t, l.Project, l.Name); err != nil {
			return err
		} else if other {
			return Refused{"name", "list_name_taken"}
		}
		return s.addList(t, may.Who(), l, ip)
	})
}

// listNamed finds a list by its exact name. taken reports that the name is used, whether in this
// spelling or with other capitals: files that differ only in capitals are one file on some phones.
func listNamed(t *store.Tx, project, name string) (l store.List, taken bool, err error) {
	ls, err := t.Lists([]string{project}, false)
	for _, x := range ls {
		if x.Name == name {
			return x, true, err
		}
		taken = taken || strings.EqualFold(x.Name, name)
	}
	return l, taken, err
}

func (s Service) addList(t *store.Tx, who authz.Principal, l store.List, ip string) error {
	if err := t.CreateList(l); err != nil {
		return err
	}
	if err := t.Changed("list", l.ID, l.Project, ""); err != nil {
		return err
	}
	return s.log(t, who, l, "list.created", ip, map[string]any{"name": l.Name, "properties": len(l.Properties)})
}

func (s Service) log(t *store.Tx, who authz.Principal, l store.List, action, ip string, details map[string]any) error {
	return audit.Append(t, s.Site.Clock.Ms(), who, audit.Event{Action: action, ObjectKind: "list", ObjectID: l.ID, Project: l.Project, IP: ip, Details: details})
}

// EnsureList makes sure that a project has a list with at least these properties, as publishing a
// form does for every list the form writes to. who is the person who publishes the form.
func (s Service) EnsureList(t *store.Tx, who authz.Principal, project, name string, properties []string, ip string) (store.List, error) {
	if err := t.LockLists(); err != nil {
		return store.List{}, err
	}
	l, err := planList(t, project, name, properties)
	if err != nil {
		return l, err
	}
	if l.ID != "" {
		return s.extend(t, who, l, properties, ip)
	}
	l.ID, l.CreatedAt, l.CreatedBy = id.New(), s.Site.Clock.Ms(), who.Account
	if l.Settings, err = checkSettings(l, store.DefaultListSettings()); err != nil {
		return l, err
	}
	return l, s.addList(t, who, l, ip)
}

// CheckList says what EnsureList would refuse, without changing anything.
func CheckList(t *store.Tx, project, name string, properties []string) error {
	_, err := planList(t, project, name, properties)
	return err
}

// planList returns the list with this name as it is, or a new one with these properties and no ID.
func planList(t *store.Tx, project, name string, properties []string) (store.List, error) {
	if err := CheckListName(name); err != nil {
		return store.List{}, err
	}
	l, taken, err := listNamed(t, project, name)
	if err != nil {
		return l, err
	}
	if l.ID == "" && taken {
		return l, Refused{"name", "list_name_taken"}
	}
	all, err := addProperties(l.Properties, properties)
	if l.ID == "" {
		l = store.List{Project: project, Name: name, Title: name, Properties: all}
	}
	return l, err
}

// AddProperties gives a list more properties.
func (s Service) AddProperties(ctx context.Context, may authz.Scope, list string, names []string, ip string) error {
	return s.manage(ctx, may, list, func(t *store.Tx, l store.List) error {
		_, err := s.extend(t, may.Who(), l, names, ip)
		return err
	})
}

func (s Service) extend(t *store.Tx, who authz.Principal, l store.List, names []string, ip string) (store.List, error) {
	have := len(l.Properties)
	var err error
	if l.Properties, err = addProperties(l.Properties, names); err != nil || len(l.Properties) == have {
		return l, err
	}
	if err := t.UpdateList(l); err != nil {
		return l, err
	}
	if err := s.bringBack(t, l); err != nil {
		return l, err
	}
	if err := t.Changed("list", l.ID, l.Project, ""); err != nil {
		return l, err
	}
	return l, s.log(t, who, l, "list.properties_added", ip, map[string]any{"properties": l.Properties[have:]})
}

// bringBack makes values that were hidden with a property findable again and sends them to devices.
func (s Service) bringBack(t *store.Tx, l store.List) error {
	removed, err := t.RemovedProperties(l.ID)
	if err != nil {
		return err
	}
	still := slices.DeleteFunc(slices.Clone(removed), func(p string) bool { return slices.Contains(l.Properties, p) })
	if len(still) == len(removed) {
		return nil
	}
	if err := t.SetRemovedProperties(l.ID, still); err != nil {
		return err
	}
	if err := t.RefreshRows(l); err != nil {
		return err
	}
	return s.AccessChanged(t, l.Project)
}

// RemoveProperty takes a property away. When rows have values in it, or a form writes to it, the
// person must have confirmed. The values stay in the history of the rows, and come back if a
// property with this name is added again.
func (s Service) RemoveProperty(ctx context.Context, may authz.Scope, list, name string, confirmed bool, ip string) error {
	name = composed(name)
	return s.manage(ctx, may, list, func(t *store.Tx, l store.List) error {
		i := slices.Index(l.Properties, name)
		if i < 0 {
			return store.ErrNotFound
		}
		rules, err := l.Rules()
		if err != nil {
			return err
		}
		if rules.Property == name {
			return Refused{Code: "property_decides_access"}
		}
		rows, err := t.EntitiesWithValue(l.ID, name)
		if err != nil {
			return err
		}
		if !confirmed {
			forms, err := s.UsedBy(t, l)
			if err != nil {
				return err
			}
			if rows > 0 || slices.ContainsFunc(forms, func(f FormUse) bool { return slices.Contains(f.Writes, name) }) {
				return ErrPropertyInUse
			}
		}
		l.Properties = slices.Delete(l.Properties, i, i+1)
		if err := t.UpdateList(l); err != nil {
			return err
		}
		removed, err := t.RemovedProperties(l.ID)
		if err != nil {
			return err
		}
		if err := t.SetRemovedProperties(l.ID, append(removed, name)); err != nil {
			return err
		}
		if rows > 0 {
			if err := t.RefreshRows(l); err != nil {
				return err
			}
		}
		if err := t.Changed("list", l.ID, l.Project, ""); err != nil {
			return err
		}
		return s.log(t, may.Who(), l, "list.property_removed", ip, map[string]any{"property": name, "rows": rows})
	})
}

// FormUse says how a form uses a list.
type FormUse struct {
	Form   string
	Name   string
	Reads  bool     // has it as an attachment
	Writes []string // properties it writes; nil when it writes none and makes no rows
}

// UsedBy lists the forms whose current or draft version reads a list or writes to it.
func (s Service) UsedBy(t *store.Tx, l store.List) ([]FormUse, error) {
	forms, err := t.FormLists(l.Project)
	if err != nil {
		return nil, err
	}
	out := []FormUse{}
	for _, f := range forms {
		u := FormUse{Form: f.Form, Name: f.Name, Reads: slices.Contains(f.Reads, l.ID)}
		var rules []xform.EntityRule
		if err := json.Unmarshal(f.Writes, &rules); err != nil {
			return nil, err
		}
		for _, r := range rules {
			if r.List == l.Name {
				u.Writes = slices.AppendSeq(append([]string{}, u.Writes...), maps.Keys(r.SaveTo))
			}
		}
		if !u.Reads && u.Writes == nil {
			continue
		}
		slices.Sort(u.Writes)
		if i := slices.IndexFunc(out, func(o FormUse) bool { return o.Form == u.Form }); i >= 0 {
			// The draft of a form beside its published version.
			out[i].Reads = out[i].Reads || u.Reads
			out[i].Writes = append(out[i].Writes, u.Writes...)
			continue
		}
		out = append(out, u)
	}
	return out, nil
}

// ChangeList gives a list another title and other settings.
func (s Service) ChangeList(ctx context.Context, may authz.Scope, list, title string, settings store.ListSettings, ip string) error {
	title, err := cleanTitle(title)
	if err != nil {
		return err
	}
	return s.manage(ctx, may, list, func(t *store.Tx, l store.List) error {
		old, err := l.Rules()
		if err != nil {
			return err
		}
		l.Title = title
		if l.Settings, err = checkSettings(l, settings); err != nil {
			return err
		}
		now, err := l.Rules()
		if err != nil {
			return err
		}
		if err := t.UpdateList(l); err != nil {
			return err
		}
		if now.Property != old.Property || now.Several != old.Several {
			if err := t.RefreshMatch(l); err != nil {
				return err
			}
		}
		if now.Access != old.Access || now.Property != old.Property || now.PersonProperty != old.PersonProperty || now.Several != old.Several {
			if err := s.AccessChanged(t, l.Project); err != nil {
				return err
			}
		}
		if err := t.Changed("list", l.ID, l.Project, ""); err != nil {
			return err
		}
		return s.log(t, may.Who(), l, "list.updated", ip, map[string]any{"settings": now})
	})
}

func checkSettings(l store.List, in store.ListSettings) (json.RawMessage, error) {
	d := store.DefaultListSettings()
	if in.Access == "" {
		in.Access = d.Access
	}
	if in.Conflicts == "" {
		in.Conflicts = d.Conflicts
	}
	if !slices.Contains([]string{"newest", "review"}, in.Conflicts) {
		return nil, Refused{"conflicts", "choice"}
	}
	switch in.Access {
	case "match", "both":
		in.Property = composed(in.Property)
		if !slices.Contains(l.Properties, in.Property) {
			return nil, Refused{"property", "property_unknown"}
		}
		in.PersonProperty = composed(strings.TrimSpace(in.PersonProperty))
		if in.PersonProperty == "" || utf8.RuneCountInString(in.PersonProperty) > MaxName || !isText(in.PersonProperty) {
			return nil, Refused{"person_property", "required"}
		}
	case "all", "owner":
		in.Property, in.PersonProperty, in.Several = "", "", false
	default:
		return nil, Refused{"access", "choice"}
	}
	return json.RawMessage(store.JSON(in)), nil
}

// AccessChanged makes the devices of a project's people ask again for everything they may see. Call
// it when rows become visible or invisible to people without the rows themselves changing, for
// example when a form starts to use a list that already has rows.
func (s Service) AccessChanged(t *store.Tx, project string) error {
	return t.ProjectRightsChanged(project)
}

// DeleteList takes away a list that no form uses and whose people have no links of their own. Devices drop it and
// all its rows.
func (s Service) DeleteList(ctx context.Context, may authz.Scope, list, ip string) error {
	return s.manage(ctx, may, list, func(t *store.Tx, l store.List) error {
		forms, err := s.UsedBy(t, l)
		if err != nil {
			return err
		}
		if len(forms) > 0 {
			return ErrListInUse
		}
		if has, err := t.ListHasLinks(l); err != nil {
			return err
		} else if has {
			return ErrListHasLinks
		}
		dropped, submissions, err := t.DropChangesTo(l.ID)
		if err != nil {
			return err
		}
		if err := t.DeleteList(l.ID, s.Site.Clock.Ms()); err != nil {
			return err
		}
		for _, submission := range submissions {
			if err := s.tell(t, submission); err != nil {
				return err
			}
		}
		if err := t.Removed("list", l.ID, l.Project, ""); err != nil {
			return err
		}
		if err := s.AccessChanged(t, l.Project); err != nil {
			return err
		}
		return s.log(t, may.Who(), l, "list.deleted", ip, map[string]any{"name": l.Name, "changes_dropped": dropped})
	})
}

// manage runs fn on a list, alone, for someone whose role covers the whole list.
func (s Service) manage(ctx context.Context, may authz.Scope, list string, fn func(*store.Tx, store.List) error) error {
	if err := everyRow(may); err != nil {
		return err
	}
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.LockLists(); err != nil {
			return err
		}
		l, err := s.List(t, may, list)
		if err != nil {
			return err
		}
		return fn(t, l)
	})
}
