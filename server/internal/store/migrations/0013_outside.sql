-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- Forms by link (contracts/public-v1.md), phones with another survey app (contracts/openrosa-v1.md) and
-- webhooks (contracts/webhooks-v1.md). Nothing here may ever hold the network address or the browser of
-- somebody who answers by a link.

-- The first draft of this table kept the token in the open and was never used.
DROP TABLE public_links;
CREATE TABLE public_links (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  form_id TEXT NOT NULL REFERENCES forms (id),
  name TEXT NOT NULL,
  -- Of the token: a keyed hash to find the link by, and the token itself, encrypted, so that the website can
  -- show the link again. Both are null for links for single persons, whose tokens are in link_people.
  hash TEXT UNIQUE,
  token {blob},
  settings {json} NOT NULL,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'revoked')),
  -- How many records have come, also those that were deleted since: max_records counts them.
  records {int} NOT NULL DEFAULT 0,
  last_record_at {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL,
  created_by TEXT,
  updated_at {int} NOT NULL,
  revoked_at {int} NOT NULL DEFAULT 0
);
CREATE INDEX public_links_form ON public_links (form_id, id);
CREATE INDEX public_links_project ON public_links (project_id, id);

CREATE TABLE link_people (
  id TEXT PRIMARY KEY,
  link_id TEXT NOT NULL REFERENCES public_links (id),
  -- The row of the shared list: entities.key.
  row_key TEXT NOT NULL,
  hash TEXT NOT NULL UNIQUE,
  token {blob} NOT NULL,
  -- The record that came, empty until then.
  submission_id TEXT NOT NULL DEFAULT '',
  answered_at {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL
);
CREATE UNIQUE INDEX link_people_row ON link_people (link_id, row_key);
CREATE INDEX link_people_answered ON link_people (link_id, answered_at);
-- Which of them sent which record. link_people names only the last one: whoever may answer again has sent more.
CREATE TABLE link_answers (
  submission_id TEXT PRIMARY KEY,
  person_id TEXT NOT NULL REFERENCES link_people (id)
);

CREATE TABLE survey_apps (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  account_id TEXT NOT NULL REFERENCES accounts (id),
  name TEXT NOT NULL,
  username TEXT NOT NULL UNIQUE,
  -- What Digest needs to check the password, encrypted. Basic is checked against the same.
  secret {blob} NOT NULL,
  -- What the app says about itself: its name and version, and its own ID for the phone.
  app TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  created_at {int} NOT NULL,
  created_by TEXT,
  expires_at {int} NOT NULL DEFAULT 0,
  last_used_at {int} NOT NULL DEFAULT 0,
  revoked_at {int} NOT NULL DEFAULT 0
);
CREATE INDEX survey_apps_project ON survey_apps (project_id, id);
CREATE INDEX survey_apps_account ON survey_apps (account_id);

CREATE INDEX api_keys_account ON api_keys (account_id);

CREATE TABLE hooks (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  -- Null: all forms of the project.
  form_id TEXT REFERENCES forms (id),
  name TEXT NOT NULL,
  url TEXT NOT NULL,
  events {json} NOT NULL,
  settings {json} NOT NULL,
  -- Encrypted: headers that it sends along, and the secrets it signs with.
  headers {blob} NOT NULL,
  secrets {blob} NOT NULL,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'stopped')),
  -- Why the server has stopped it: "unreachable", "gone", or "restored" after a backup was put back.
  stopped_why TEXT NOT NULL DEFAULT '',
  -- How often in a row the other side could not be reached, and until when to leave it in peace.
  failures {int} NOT NULL DEFAULT 0,
  rest_until {int} NOT NULL DEFAULT 0,
  -- How many tries in a row were answered, but not with a yes.
  refused {int} NOT NULL DEFAULT 0,
  -- How many of its messages wait, and how many were not kept because too many waited.
  waiting {int} NOT NULL DEFAULT 0,
  missed {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL,
  created_by TEXT,
  updated_at {int} NOT NULL,
  last_ok_at {int} NOT NULL DEFAULT 0
);
CREATE INDEX hooks_project ON hooks (project_id, id);

CREATE TABLE hook_messages (
  id TEXT PRIMARY KEY,
  hook_id TEXT NOT NULL REFERENCES hooks (id),
  kind TEXT NOT NULL,
  -- The record that it is about, which can be gone by now; both are empty for a test.
  submission_id TEXT NOT NULL DEFAULT '',
  form_id TEXT NOT NULL DEFAULT '',
  rev {int} NOT NULL DEFAULT 0,
  state TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'done', 'failed')),
  attempts {int} NOT NULL DEFAULT 0,
  run_at {int} NOT NULL,
  -- A try that is on its way holds the message until then. If the server breaks off, it is sent again after that.
  held_until {int} NOT NULL DEFAULT 0,
  -- The last answer: its status (0: none came), the start of its text, how long it took, or what went wrong. The
  -- text comes from the other program and may repeat answers, so it goes when the record goes.
  status {int} NOT NULL DEFAULT 0,
  answer TEXT NOT NULL DEFAULT '',
  problem TEXT NOT NULL DEFAULT '',
  took_ms {int} NOT NULL DEFAULT 0,
  tried_at {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL,
  finished_at {int} NOT NULL DEFAULT 0
);
CREATE INDEX hook_messages_hook ON hook_messages (hook_id, id);
CREATE INDEX hook_messages_due ON hook_messages (hook_id, run_at) WHERE state = 'waiting';
CREATE INDEX hook_messages_held ON hook_messages (hook_id) WHERE held_until > 0;
CREATE INDEX hook_messages_finished ON hook_messages (finished_at) WHERE finished_at > 0;
CREATE INDEX hook_messages_submission ON hook_messages (submission_id);
