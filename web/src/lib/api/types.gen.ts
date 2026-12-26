// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
// Generated from server/internal/httpapi. Do not edit: change the Go types, then run
// go test ./internal/httpapi -run TestTypeScript -update

export type Cap =
  | 'site.manage'
  | 'people.read'
  | 'people.manage'
  | 'roles.manage'
  | 'projects.create'
  | 'audit.read'
  | 'backup.manage'
  | 'servers.manage'
  | 'project.read'
  | 'project.manage'
  | 'team.read'
  | 'team.manage'
  | 'devices.manage'
  | 'form.read'
  | 'form.edit'
  | 'form.publish'
  | 'form.delete'
  | 'links.manage'
  | 'submission.create'
  | 'submission.read'
  | 'submission.edit'
  | 'submission.review'
  | 'submission.delete'
  | 'submission.export'
  | 'submission.summary'
  | 'list.read'
  | 'list.edit'
  | 'list.manage'
  | 'message.send'
  | 'hooks.manage'
  | 'live.host'
  | 'live.results'
  | 'apikey.create';

export interface AcceptIn {
  token: string;
  password: string;
}

export interface AuditCheck {
  ok: boolean;
  entries: number;
  problem: string;
}

export interface AuditEntry {
  seq: number;
  at: number;
  actor_kind: string;
  actor_id: string;
  actor_name: string;
  action: string;
  object_kind: string;
  object_id: string;
  object_name: string;
  project: string;
  details: unknown;
  ip: string;
}

export interface AuditPage {
  entries: AuditEntry[];
  before: number;
}

export interface CodeIn {
  code: string;
}

export interface ConfirmIn {
  password: string;
}

export interface EnrolIn {
  hours: number;
}

export interface EnrolOut {
  code: string;
  url: string;
  expires_at: number;
}

export interface Info {
  id: Cap;
  scope: string;
  group: string;
  sensitive: boolean;
  needs?: Cap[];
}

export interface InvitationOut {
  name: string;
  email: string;
  site: string;
}

export interface LinkOut {
  kind: string;
  url: string;
  expires_at: number;
}

export interface LoginIn {
  email: string;
  password: string;
  code?: string;
}

export interface Me {
  id: string;
  name: string;
  email: string;
  language: string;
  second_step: boolean;
  must_add_second_step: boolean;
  can: Cap[];
  site: MeSite;
}

export interface MeIn {
  name: string;
  language: string;
}

export interface MeSite {
  id: string;
  name: string;
  url: string;
  fingerprint: string;
  version: string;
  languages: string[];
}

export interface PasswordIn {
  current: string;
  password: string;
}

export interface Person {
  id: string;
  name: string;
  email: string;
  language: string;
  status: string;
  can_sign_in: boolean;
  second_step: boolean;
  properties: Record<string, string>;
  roles: PersonRole[];
  devices: number;
  created_at: number;
  last_login_at: number;
}

export interface PersonIn {
  name: string;
  email: string;
  language: string;
  status: string;
  properties: Record<string, string>;
}

export interface PersonNew {
  name: string;
  email: string;
  language: string;
  properties: Record<string, string>;
  roles: RoleIn[];
}

export interface PersonRole {
  id: string;
  role: string;
  project: string;
  rows: Rows;
  expires_at: number;
}

export interface Policy {
  pin_min: number;
  lock_after_s: number;
  max_offline_days: number;
  media_network: string;
  min_app: string;
}

export interface ProjectIn {
  name: string;
  description: string;
  colour: string;
  status?: string;
}

export interface ProjectOut {
  id: string;
  name: string;
  description: string;
  colour: string;
  status: string;
  created_at: number;
  forms: number;
  submissions: number;
  last_at: number;
  can: Cap[];
}

export interface RecoveryCodes {
  codes: string[];
}

export interface RoleIn {
  role: string;
  rows: Rows;
  expires_at?: number;
}

export interface RoleOut {
  id: string;
  scope: string;
  name: string;
  description: string;
  can: Cap[];
  builtin: boolean;
}

export interface RoleSave {
  scope: string;
  name: string;
  description: string;
  can: Cap[];
}

export interface RolesOut {
  roles: RoleOut[];
  catalogue: Info[];
}

export interface Rows {
  kind: string;
  field?: string;
  property?: string;
}

export interface SecondStepStart {
  secret: string;
  uri: string;
}

export interface SessionOut {
  id: string;
  current: boolean;
  created_at: number;
  last_seen_at: number;
  ip: string;
  user_agent: string;
}

export interface Settings {
  name: string;
  url: string;
  languages: string[];
  second_step: string;
  session_idle_minutes: number;
  session_hours: number;
  policy: Policy;
}

export interface SetupIn {
  code: string;
  organisation: string;
  name: string;
  email: string;
  password: string;
  language: string;
}

export interface Status {
  name: string;
  version: string;
  setup_needed: boolean;
  languages: string[];
}

export interface TokenIn {
  token: string;
}

export interface Routes {
  'DELETE /api/v1/me/second-step': { in: void; out: void };
  'DELETE /api/v1/me/sessions/{session}': { in: void; out: void };
  'DELETE /api/v1/people/{person}/roles/{grant}': { in: void; out: void };
  'DELETE /api/v1/people/{person}/second-step': { in: void; out: void };
  'DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}': { in: void; out: void };
  'DELETE /api/v1/roles/{role}': { in: void; out: void };
  'GET /api/v1/audit': { in: void; out: AuditPage };
  'GET /api/v1/me': { in: void; out: Me };
  'GET /api/v1/me/sessions': { in: void; out: SessionOut[] };
  'GET /api/v1/people': { in: void; out: Person[] };
  'GET /api/v1/people/{person}': { in: void; out: Person };
  'GET /api/v1/projects': { in: void; out: ProjectOut[] };
  'GET /api/v1/projects/{project}': { in: void; out: ProjectOut };
  'GET /api/v1/projects/{project}/team': { in: void; out: Person[] };
  'GET /api/v1/roles': { in: void; out: RolesOut };
  'GET /api/v1/settings': { in: void; out: Settings };
  'GET /api/v1/status': { in: void; out: Status };
  'PATCH /api/v1/me': { in: MeIn; out: Me };
  'POST /api/v1/audit/check': { in: void; out: AuditCheck };
  'POST /api/v1/invitation': { in: TokenIn; out: InvitationOut };
  'POST /api/v1/invitation/accept': { in: AcceptIn; out: Me };
  'POST /api/v1/login': { in: LoginIn; out: Me };
  'POST /api/v1/logout': { in: void; out: void };
  'POST /api/v1/me/confirm': { in: ConfirmIn; out: void };
  'POST /api/v1/me/enrolment': { in: EnrolIn; out: EnrolOut };
  'POST /api/v1/me/password': { in: PasswordIn; out: void };
  'POST /api/v1/me/second-step': { in: void; out: SecondStepStart };
  'POST /api/v1/me/second-step/confirm': { in: CodeIn; out: RecoveryCodes };
  'POST /api/v1/people': { in: PersonNew; out: Person };
  'POST /api/v1/people/{person}/enrolment': { in: EnrolIn; out: EnrolOut };
  'POST /api/v1/people/{person}/link': { in: void; out: LinkOut };
  'POST /api/v1/people/{person}/roles': { in: RoleIn; out: Person };
  'POST /api/v1/projects': { in: ProjectIn; out: ProjectOut };
  'POST /api/v1/projects/{project}/team': { in: PersonNew; out: Person };
  'POST /api/v1/projects/{project}/team/{person}/enrolment': { in: EnrolIn; out: EnrolOut };
  'POST /api/v1/projects/{project}/team/{person}/link': { in: void; out: LinkOut };
  'POST /api/v1/projects/{project}/team/{person}/roles': { in: RoleIn; out: Person };
  'POST /api/v1/roles': { in: RoleSave; out: RoleOut };
  'POST /api/v1/setup': { in: SetupIn; out: Me };
  'PUT /api/v1/people/{person}': { in: PersonIn; out: Person };
  'PUT /api/v1/projects/{project}': { in: ProjectIn; out: ProjectOut };
  'PUT /api/v1/roles/{role}': { in: RoleSave; out: RoleOut };
  'PUT /api/v1/settings': { in: Settings; out: Settings };
}
