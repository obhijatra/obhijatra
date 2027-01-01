// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package authz is the one place that decides who may do what (docs/decisions/0008-roles.md).
package authz

// Cap is one thing a person may be allowed to do.
type Cap string

// Site capabilities concern the whole server. Project capabilities apply in the projects a role is
// given for, or in every project when the role is given for the whole site.
const (
	SiteManage     Cap = "site.manage"
	PeopleRead     Cap = "people.read"
	PeopleManage   Cap = "people.manage"
	RolesManage    Cap = "roles.manage"
	ProjectsCreate Cap = "projects.create"
	AuditRead      Cap = "audit.read"
	BackupManage   Cap = "backup.manage"
	ServersManage  Cap = "servers.manage"

	ProjectRead   Cap = "project.read"
	ProjectManage Cap = "project.manage"
	TeamRead      Cap = "team.read"
	TeamManage    Cap = "team.manage"
	DevicesManage Cap = "devices.manage"

	FormRead    Cap = "form.read"
	FormEdit    Cap = "form.edit"
	FormPublish Cap = "form.publish"
	FormDelete  Cap = "form.delete"
	LinksManage Cap = "links.manage"

	SubmissionCreate  Cap = "submission.create"
	SubmissionRead    Cap = "submission.read"
	SubmissionEdit    Cap = "submission.edit"
	SubmissionReview  Cap = "submission.review"
	SubmissionDelete  Cap = "submission.delete"
	SubmissionExport  Cap = "submission.export"
	SubmissionSummary Cap = "submission.summary"

	ListRead   Cap = "list.read"
	ListEdit   Cap = "list.edit"
	ListManage Cap = "list.manage"

	MessageSend  Cap = "message.send"
	HooksManage  Cap = "hooks.manage"
	LiveHost     Cap = "live.host"
	LiveLead     Cap = "live.lead"
	LiveResults  Cap = "live.results"
	APIKeyCreate Cap = "apikey.create"
)

// Info describes a capability for the role editor.
type Info struct {
	ID    Cap    `json:"id"`
	Scope string `json:"scope"`
	// Group collects capabilities under one heading in the role editor.
	Group string `json:"group"`
	// Sensitive capabilities reveal or destroy data, or change who has access.
	Sensitive bool `json:"sensitive"`
	// Needs lists capabilities that this one is useless without.
	Needs []Cap `json:"needs,omitempty"`
}

// Catalogue lists every capability. The website's wording for each is strings key "cap.<id>".
var Catalogue = []Info{
	{SiteManage, "site", "site", true, nil},
	{PeopleRead, "site", "people", false, nil},
	{PeopleManage, "site", "people", true, []Cap{PeopleRead}},
	{RolesManage, "site", "people", true, []Cap{PeopleRead}},
	{ProjectsCreate, "site", "site", false, nil},
	{AuditRead, "site", "site", true, nil},
	{BackupManage, "site", "site", true, nil},
	{ServersManage, "site", "site", true, nil},

	{ProjectRead, "project", "project", false, nil},
	{ProjectManage, "project", "project", true, []Cap{ProjectRead}},
	{TeamRead, "project", "team", false, []Cap{ProjectRead}},
	{TeamManage, "project", "team", true, []Cap{TeamRead}},
	{DevicesManage, "project", "team", true, []Cap{TeamRead}},

	{FormRead, "project", "forms", false, []Cap{ProjectRead}},
	{FormEdit, "project", "forms", false, []Cap{FormRead}},
	{FormPublish, "project", "forms", true, []Cap{FormEdit}},
	{FormDelete, "project", "forms", true, []Cap{FormRead}},
	{LinksManage, "project", "forms", true, []Cap{FormRead}},

	{SubmissionCreate, "project", "data", false, []Cap{ProjectRead}},
	{SubmissionRead, "project", "data", true, []Cap{FormRead}},
	{SubmissionEdit, "project", "data", true, []Cap{SubmissionRead}},
	{SubmissionReview, "project", "data", false, []Cap{SubmissionRead}},
	{SubmissionDelete, "project", "data", true, []Cap{SubmissionRead}},
	{SubmissionExport, "project", "data", true, []Cap{SubmissionRead}},
	{SubmissionSummary, "project", "data", false, []Cap{FormRead}},

	{ListRead, "project", "lists", true, []Cap{ProjectRead}},
	{ListEdit, "project", "lists", true, []Cap{ListRead}},
	{ListManage, "project", "lists", true, []Cap{ListRead}},

	{MessageSend, "project", "team", false, []Cap{TeamRead}},
	{HooksManage, "project", "project", true, []Cap{ProjectRead}},
	{LiveHost, "project", "live", false, []Cap{LiveLead}},
	{LiveLead, "project", "live", false, []Cap{LiveResults}},
	{LiveResults, "project", "live", true, []Cap{ProjectRead}},
	{APIKeyCreate, "project", "project", true, []Cap{ProjectRead}},
}

var byID = func() map[Cap]Info {
	m := make(map[Cap]Info, len(Catalogue))
	for _, c := range Catalogue {
		m[c.ID] = c
	}
	return m
}()

// Known reports whether c is in the catalogue and belongs to the given scope ("site" roles may hold
// project capabilities; they then apply in every project).
func Known(c Cap, scope string) bool {
	i, ok := byID[c]
	return ok && (scope == "site" || i.Scope == "project")
}

// Sensitive reports whether c reveals or destroys data, or changes who has access.
func Sensitive(c Cap) bool { return byID[c].Sensitive }

// Role is a ready-made role. Its name in the website is strings key "role.<id>".
type Role struct {
	ID    string
	Scope string
	Name  string
	About string
	Caps  []Cap
}

// Every returns all capabilities.
func Every() []Cap {
	out := make([]Cap, len(Catalogue))
	for i, c := range Catalogue {
		out[i] = c.ID
	}
	return out
}

func everyProject() []Cap {
	var out []Cap
	for _, c := range Catalogue {
		if c.Scope == "project" {
			out = append(out, c.ID)
		}
	}
	return out
}

// RoleOwner is the role of the person who set the server up. At least one active owner must remain.
const RoleOwner = "owner"

// Builtin roles are written to the database at start-up and cannot be edited, only copied.
var Builtin = []Role{
	{RoleOwner, "site", "Owner", "Everything, including the settings and other owners.", Every()},
	{"administrator", "site", "Administrator", "Manages people, roles and every project.", append([]Cap{PeopleRead, PeopleManage, RolesManage, ProjectsCreate, AuditRead}, everyProject()...)},
	{"people-manager", "site", "People manager", "Adds and removes people. Sees no data, and cannot connect the phones of people who work in projects.", []Cap{PeopleRead, PeopleManage}},
	{"auditor", "site", "Auditor", "Reads the audit log. Sees no data.", []Cap{AuditRead, PeopleRead}},
	{"project-creator", "site", "Project creator", "May start new projects and manages those.", []Cap{ProjectsCreate}},

	{"project-manager", "project", "Project manager", "Runs the project: team, forms, data and devices.", everyProject()},
	{"form-designer", "project", "Form designer", "Makes, tests and publishes forms. Sees no answers.", []Cap{ProjectRead, FormRead, FormEdit, FormPublish, SubmissionSummary, LiveHost, LiveLead, LiveResults}},
	{"data-manager", "project", "Data manager", "Checks, corrects and exports data and manages lists.", []Cap{ProjectRead, TeamRead, FormRead, SubmissionCreate, SubmissionRead, SubmissionEdit, SubmissionReview, SubmissionDelete, SubmissionExport, SubmissionSummary, ListRead, ListEdit, ListManage}},
	{"supervisor", "project", "Supervisor", "Looks after collectors: their devices, records and messages.", []Cap{ProjectRead, TeamRead, DevicesManage, MessageSend, FormRead, SubmissionCreate, SubmissionRead, SubmissionReview, SubmissionSummary, ListRead, ListEdit}},
	{"analyst", "project", "Analyst", "Reads and exports data. Changes nothing.", []Cap{ProjectRead, FormRead, SubmissionRead, SubmissionExport, SubmissionSummary, ListRead, LiveResults}},
	{"viewer", "project", "Summary viewer", "Sees totals and charts, never single records.", []Cap{ProjectRead, FormRead, SubmissionSummary}},
	{"collector", "project", "Collector", "Fills in and sends forms.", []Cap{ProjectRead, SubmissionCreate}},
	{"live-host", "project", "Live session host", "Runs polls, quizzes and audience questions.", []Cap{ProjectRead, LiveHost, LiveLead, LiveResults}},
	{"live-helper", "project", "Live session helper", "Leads live sessions and looks after the texts of the audience. Makes and deletes none.", []Cap{ProjectRead, LiveLead, LiveResults}},
}
