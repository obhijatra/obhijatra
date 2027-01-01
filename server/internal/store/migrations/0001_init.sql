-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
--
-- {json}, {blob} and {int} become the right column type for SQLite or PostgreSQL.
-- Times are milliseconds since 1970 UTC. Yes/no values are 0 or 1.

CREATE TABLE counters (name TEXT PRIMARY KEY, value {int} NOT NULL);

CREATE TABLE settings (key TEXT PRIMARY KEY, value {json} NOT NULL, updated_at {int} NOT NULL);

CREATE TABLE site_keys (
  kid TEXT PRIMARY KEY,
  purpose TEXT NOT NULL CHECK (purpose IN ('sign', 'seal')),
  public TEXT NOT NULL,
  secret {blob} NOT NULL,
  created_at {int} NOT NULL,
  retired_at {int}
);

-- People. Someone with an e-mail address can sign in to the website; anyone can have devices.
CREATE TABLE accounts (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  email TEXT,
  password_hash TEXT,
  password_ended_at {int},
  totp_secret {blob},
  totp_confirmed_at {int},
  totp_last_step {int} NOT NULL DEFAULT 0,
  recovery_codes {json},
  language TEXT NOT NULL DEFAULT 'en',
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('invited', 'active', 'disabled')),
  properties {json} NOT NULL,
  perm_version {int} NOT NULL DEFAULT 1,
  failed_logins {int} NOT NULL DEFAULT 0,
  locked_until {int},
  created_at {int} NOT NULL,
  created_by TEXT,
  last_login_at {int}
);
CREATE UNIQUE INDEX accounts_email ON accounts (email) WHERE email IS NOT NULL;

CREATE TABLE roles (
  id TEXT PRIMARY KEY,
  scope TEXT NOT NULL CHECK (scope IN ('site', 'project')),
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  capabilities {json} NOT NULL,
  builtin {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL
);
-- Only among own roles: a later version may bring a ready-made role whose name is already in use.
CREATE UNIQUE INDEX roles_own_name ON roles (scope, name) WHERE builtin = 0;

CREATE TABLE projects (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  colour TEXT NOT NULL DEFAULT 'teal',
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  settings {json} NOT NULL,
  created_at {int} NOT NULL,
  created_by TEXT,
  deleted_at {int}
);

-- A role given to a person, for the whole site (project_id is null) or one project.
CREATE TABLE grants (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts (id),
  project_id TEXT REFERENCES projects (id),
  role_id TEXT NOT NULL REFERENCES roles (id),
  row_scope {json} NOT NULL,
  expires_at {int},
  created_at {int} NOT NULL,
  created_by TEXT
);
CREATE INDEX grants_account ON grants (account_id);
CREATE INDEX grants_project ON grants (project_id);
CREATE UNIQUE INDEX grants_one ON grants (account_id, COALESCE(project_id, ''), role_id);

CREATE TABLE sessions (
  id_hash TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts (id),
  created_at {int} NOT NULL,
  last_seen_at {int} NOT NULL,
  expires_at {int} NOT NULL,
  confirmed_at {int} NOT NULL,
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT ''
);
CREATE INDEX sessions_account ON sessions (account_id);

-- Single-use codes and links: invitations, password resets by somebody who manages people, those after a forgotten
-- password, device enrolment. Only hashes are kept.
CREATE TABLE one_time_codes (
  hash TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('setup', 'invite', 'reset', 'forgot', 'enrol')),
  account_id TEXT REFERENCES accounts (id),
  created_by TEXT,
  created_at {int} NOT NULL,
  expires_at {int} NOT NULL,
  used_at {int}
);
CREATE INDEX one_time_codes_account ON one_time_codes (account_id);

CREATE TABLE api_keys (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts (id),
  name TEXT NOT NULL,
  hash TEXT NOT NULL UNIQUE,
  hint TEXT NOT NULL,
  capabilities {json} NOT NULL,
  project_id TEXT REFERENCES projects (id),
  created_at {int} NOT NULL,
  expires_at {int},
  last_used_at {int},
  revoked_at {int}
);

CREATE TABLE devices (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts (id),
  platform TEXT NOT NULL,
  model TEXT NOT NULL DEFAULT '',
  os TEXT NOT NULL DEFAULT '',
  app TEXT NOT NULL DEFAULT '',
  request_kid TEXT NOT NULL UNIQUE,
  request_jwk {json} NOT NULL,
  record_kid TEXT NOT NULL UNIQUE,
  record_jwk {json} NOT NULL,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
  enrolled_at {int} NOT NULL,
  last_seen_at {int},
  checkin {json},
  chain_seq {int} NOT NULL DEFAULT 0,
  chain_hash TEXT NOT NULL DEFAULT '',
  chain_gaps {int} NOT NULL DEFAULT 0,
  revoked_at {int}
);
CREATE INDEX devices_account ON devices (account_id);

CREATE TABLE device_commands (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL REFERENCES devices (id),
  type TEXT NOT NULL,
  payload {json} NOT NULL,
  created_at {int} NOT NULL,
  created_by TEXT,
  delivered_at {int},
  finished_at {int},
  result TEXT
);
CREATE INDEX device_commands_device ON device_commands (device_id);

-- Files on disk, named by the hash of their plain content.
CREATE TABLE blobs (sha256 TEXT PRIMARY KEY, size {int} NOT NULL, created_at {int} NOT NULL);

CREATE TABLE forms (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  xml_form_id TEXT NOT NULL,
  name TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'open', 'closing', 'closed')),
  access TEXT NOT NULL DEFAULT 'project' CHECK (access IN ('project', 'listed')),
  current_version_id TEXT,
  settings {json} NOT NULL,
  encryption {json} NOT NULL,
  created_at {int} NOT NULL,
  created_by TEXT,
  updated_at {int} NOT NULL,
  deleted_at {int}
);
CREATE UNIQUE INDEX forms_xml_id ON forms (project_id, xml_form_id) WHERE deleted_at IS NULL;

CREATE TABLE form_access (
  form_id TEXT NOT NULL REFERENCES forms (id),
  account_id TEXT NOT NULL REFERENCES accounts (id),
  PRIMARY KEY (form_id, account_id)
);
CREATE INDEX form_access_account ON form_access (account_id);

CREATE TABLE form_versions (
  id TEXT PRIMARY KEY,
  form_id TEXT NOT NULL REFERENCES forms (id),
  version TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('draft', 'published')),
  title TEXT NOT NULL,
  xform_sha256 TEXT NOT NULL,
  xform_size {int} NOT NULL,
  source_sha256 TEXT,
  source_name TEXT,
  -- TEXT, because JSONB on PostgreSQL loses the order of columns and the exact numbers.
  workbook TEXT,
  -- 1 while the workbook of a draft is newer than its XForm, because no form can be made of it yet.
  unfinished {int} NOT NULL DEFAULT 0 CHECK (unfinished = 0 OR state = 'draft'),
  schema {json} NOT NULL,
  converter {json} NOT NULL,
  notes TEXT NOT NULL DEFAULT '',
  created_at {int} NOT NULL,
  created_by TEXT,
  updated_at {int} NOT NULL,
  updated_by TEXT,
  published_at {int},
  published_by TEXT
);
CREATE UNIQUE INDEX form_versions_name ON form_versions (form_id, version) WHERE state = 'published';
CREATE UNIQUE INDEX form_versions_draft ON form_versions (form_id) WHERE state = 'draft';

CREATE TABLE form_files (
  version_id TEXT NOT NULL REFERENCES form_versions (id),
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  sha256 TEXT,
  size {int},
  list_id TEXT,
  PRIMARY KEY (version_id, name)
);
CREATE INDEX form_files_sha ON form_files (sha256);

CREATE TABLE submissions (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  form_id TEXT NOT NULL REFERENCES forms (id),
  version_id TEXT NOT NULL REFERENCES form_versions (id),
  root_instance TEXT NOT NULL,
  current_instance TEXT NOT NULL,
  rev {int} NOT NULL,
  account_id TEXT,
  device_id TEXT,
  link_id TEXT,
  source TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  data {json},
  review TEXT NOT NULL DEFAULT 'received' CHECK (review IN ('received', 'has_issues', 'approved', 'rejected')),
  mode TEXT NOT NULL DEFAULT 'sealed' CHECK (mode IN ('sealed', 'e2ee')),
  quarantine TEXT,
  conflict {int} NOT NULL DEFAULT 0,
  files_missing {int} NOT NULL DEFAULT 0,
  completed_at {int},
  received_at {int} NOT NULL,
  updated_at {int} NOT NULL,
  deleted_at {int}
);
CREATE INDEX submissions_form ON submissions (form_id, received_at, id);
CREATE INDEX submissions_account ON submissions (account_id);
CREATE INDEX submissions_version ON submissions (version_id);
CREATE INDEX submissions_project ON submissions (project_id, received_at) WHERE deleted_at IS NULL;

CREATE TABLE submission_revisions (
  submission_id TEXT NOT NULL REFERENCES submissions (id),
  rev {int} NOT NULL,
  form_id TEXT NOT NULL,
  instance_id TEXT NOT NULL,
  replaces TEXT,
  version_id TEXT NOT NULL,
  -- Whether the server can read the content. submissions.mode is that of the present revision.
  mode TEXT NOT NULL DEFAULT 'sealed' CHECK (mode IN ('sealed', 'e2ee')),
  content {blob} NOT NULL,
  content_sha256 TEXT NOT NULL,
  data {json},
  flags {json} NOT NULL,
  source TEXT NOT NULL,
  account_id TEXT,
  device_id TEXT,
  package_id TEXT,
  note TEXT NOT NULL DEFAULT '',
  conflict {int} NOT NULL DEFAULT 0,
  -- 1 for a record whose instance ID was here already: it came from somebody else, or one of the two is
  -- end-to-end encrypted and cannot be compared. Both are kept for a person (same_instance in
  -- contracts/osp-v1.md).
  duplicate {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL,
  PRIMARY KEY (submission_id, rev)
);
CREATE UNIQUE INDEX submission_revisions_instance ON submission_revisions (form_id, instance_id) WHERE duplicate = 0;

CREATE TABLE submission_files (
  submission_id TEXT NOT NULL REFERENCES submissions (id),
  rev {int} NOT NULL,
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  size {int} NOT NULL,
  sha256 TEXT NOT NULL,
  PRIMARY KEY (submission_id, rev, name)
);
CREATE INDEX submission_files_sha ON submission_files (sha256);

CREATE TABLE submission_events (
  id TEXT PRIMARY KEY,
  submission_id TEXT NOT NULL REFERENCES submissions (id),
  kind TEXT NOT NULL,
  account_id TEXT,
  data {json} NOT NULL,
  at {int} NOT NULL
);
CREATE INDEX submission_events_submission ON submission_events (submission_id, at);

-- Signed packages from devices, kept as proof with their receipts.
CREATE TABLE packages (
  id TEXT NOT NULL,
  device_id TEXT NOT NULL,
  account_id TEXT NOT NULL,
  form_id TEXT NOT NULL,
  instance_id TEXT NOT NULL,
  manifest TEXT NOT NULL,
  manifest_sha256 TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('incomplete', 'complete', 'rejected')),
  receipt TEXT,
  created_at {int} NOT NULL,
  updated_at {int} NOT NULL,
  -- The device chooses the ID, so it counts only together with the device.
  PRIMARY KEY (device_id, id)
);
CREATE INDEX packages_device ON packages (device_id, created_at);
CREATE INDEX packages_state ON packages (state, updated_at);

CREATE TABLE package_blobs (
  device_id TEXT NOT NULL,
  package_id TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  size {int} NOT NULL,
  have {int} NOT NULL DEFAULT 0,
  is_content {int} NOT NULL DEFAULT 0,
  PRIMARY KEY (device_id, package_id, sha256),
  FOREIGN KEY (device_id, package_id) REFERENCES packages (device_id, id)
);
CREATE INDEX package_blobs_sha ON package_blobs (sha256);
CREATE INDEX package_blobs_have ON package_blobs (device_id, have) WHERE have > 0;

-- Shared lists of people, places and things, used and updated by forms.
CREATE TABLE lists (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  name TEXT NOT NULL,
  title TEXT NOT NULL,
  properties {json} NOT NULL,
  settings {json} NOT NULL,
  created_at {int} NOT NULL,
  created_by TEXT,
  deleted_at {int}
);
CREATE UNIQUE INDEX lists_name ON lists (project_id, name) WHERE deleted_at IS NULL;

-- entity_id is the row's ID in forms and records. Files and forms bring it along, so another list may have
-- the same; id is the server's own. In one list there are no two; see entities_row.
CREATE TABLE entities (
  id TEXT PRIMARY KEY,
  list_id TEXT NOT NULL REFERENCES lists (id),
  entity_id TEXT NOT NULL,
  label TEXT NOT NULL,
  version {int} NOT NULL,
  data {json} NOT NULL,
  conflict {int} NOT NULL DEFAULT 0,
  owner_id TEXT,
  created_at {int} NOT NULL,
  updated_at {int} NOT NULL,
  deleted_at {int}
);

CREATE TABLE entity_versions (
  entity TEXT NOT NULL REFERENCES entities (id),
  version {int} NOT NULL,
  base_version {int},
  label TEXT NOT NULL,
  data {json} NOT NULL,
  changed {json} NOT NULL,
  conflict {int} NOT NULL DEFAULT 0,
  source TEXT NOT NULL,
  submission_id TEXT,
  account_id TEXT,
  device_id TEXT,
  at {int} NOT NULL,
  PRIMARY KEY (entity, version)
);

CREATE TABLE messages (
  id TEXT PRIMARY KEY,
  project_id TEXT REFERENCES projects (id),
  account_id TEXT,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  created_at {int} NOT NULL,
  created_by TEXT
);

-- The newest change to each object devices can see. seq only grows, without gaps.
CREATE TABLE changes (
  kind TEXT NOT NULL,
  object_id TEXT NOT NULL,
  project_id TEXT NOT NULL DEFAULT '',
  account_id TEXT NOT NULL DEFAULT '',
  op TEXT NOT NULL CHECK (op IN ('put', 'delete')),
  seq {int} NOT NULL,
  PRIMARY KEY (kind, object_id)
);
CREATE UNIQUE INDEX changes_seq ON changes (seq);

-- Each entry holds the hash of the one before it, so removing or changing one shows.
CREATE TABLE audit_log (
  seq {int} PRIMARY KEY,
  at {int} NOT NULL,
  actor_kind TEXT NOT NULL,
  actor_id TEXT NOT NULL,
  action TEXT NOT NULL,
  object_kind TEXT NOT NULL DEFAULT '',
  object_id TEXT NOT NULL DEFAULT '',
  project_id TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL,
  ip TEXT NOT NULL DEFAULT '',
  prev_hash TEXT NOT NULL,
  hash TEXT NOT NULL
);
CREATE INDEX audit_log_at ON audit_log (at);
CREATE INDEX audit_log_object ON audit_log (object_id, seq);
CREATE INDEX audit_log_actor ON audit_log (actor_id, seq);
CREATE INDEX audit_log_project ON audit_log (project_id, seq);

CREATE TABLE jobs (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  unique_key TEXT UNIQUE,
  payload {json} NOT NULL,
  state TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'running', 'done', 'failed')),
  run_at {int} NOT NULL,
  lease_until {int},
  attempts {int} NOT NULL DEFAULT 0,
  last_error TEXT,
  created_at {int} NOT NULL,
  finished_at {int}
);
CREATE INDEX jobs_due ON jobs (state, run_at);

CREATE TABLE public_links (
  id TEXT PRIMARY KEY,
  form_id TEXT NOT NULL REFERENCES forms (id),
  token TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  settings {json} NOT NULL,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
  created_at {int} NOT NULL,
  created_by TEXT,
  revoked_at {int}
);
CREATE INDEX public_links_form ON public_links (form_id);
