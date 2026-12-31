-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- Live sessions: contracts/live-v1.md. What participants give is kept under a random ID. Never add a column
-- for a network address, a browser, or anything else that leads from there to a person.
CREATE TABLE live_sessions (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects (id),
  name TEXT NOT NULL,
  place TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('draft', 'open', 'ended')),
  code TEXT NOT NULL,
  passcode {blob},
  names TEXT NOT NULL CHECK (names IN ('off', 'optional', 'asked', 'needed')),
  min_shown {int} NOT NULL,
  language TEXT NOT NULL,
  theme TEXT NOT NULL,
  opens_at {int} NOT NULL,
  closes_at {int} NOT NULL,
  links {json} NOT NULL,
  blocked {json} NOT NULL,
  keep_days {int} NOT NULL,
  focus TEXT NOT NULL DEFAULT '',
  notice TEXT NOT NULL DEFAULT '',
  notice_until {int} NOT NULL DEFAULT 0,
  created_at {int} NOT NULL,
  created_by TEXT,
  ended_at {int} NOT NULL DEFAULT 0,
  -- How many had joined, once they are deleted.
  joined {int} NOT NULL DEFAULT 0,
  -- When single answers were deleted and only totals stayed.
  cleared_at {int} NOT NULL DEFAULT 0
);
CREATE INDEX live_sessions_project ON live_sessions (project_id, id);
CREATE UNIQUE INDEX live_sessions_code ON live_sessions (code) WHERE state <> 'ended';
CREATE INDEX live_sessions_any_code ON live_sessions (code);

CREATE TABLE live_interactions (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES live_sessions (id),
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  picture TEXT NOT NULL,
  content {json} NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('draft', 'live', 'locked', 'closed')),
  shown {int} NOT NULL,
  position {int} NOT NULL,
  -- Where a quiz or survey is, what is revealed and what a host points at.
  step {json} NOT NULL,
  -- When it stopped taking answers.
  stopped_at {int} NOT NULL DEFAULT 0,
  -- Words that a host has taken out of a word cloud.
  left_out {json} NOT NULL,
  -- The totals, once the single answers are deleted.
  kept {json}
);
CREATE INDEX live_interactions_session ON live_interactions (session_id, position);

CREATE TABLE live_people (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES live_sessions (id),
  token TEXT NOT NULL,
  name TEXT NOT NULL,
  -- They have given a name, now or before. What they wrote without it is theirs in no file, also when the name is gone.
  named {int} NOT NULL DEFAULT 0,
  seq {int} NOT NULL DEFAULT 0,
  event TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX live_people_token ON live_people (session_id, token);

-- One answer of a participant to an interaction, or to a question of a quiz (part). value is NULL after the
-- participant has taken it back. seq and event tell which of two is newer.
CREATE TABLE live_answers (
  interaction_id TEXT NOT NULL REFERENCES live_interactions (id),
  part TEXT NOT NULL,
  person_id TEXT NOT NULL REFERENCES live_people (id),
  value {json},
  seq {int} NOT NULL,
  event TEXT NOT NULL,
  used {int} NOT NULL,
  is_right {int} NOT NULL,
  points {int} NOT NULL,
  PRIMARY KEY (interaction_id, part, person_id)
);
CREATE INDEX live_answers_person ON live_answers (person_id);

-- Entries that others can see, and replies to them (parent_id). person_id is NULL for what a host wrote. An
-- entry that was removed stays as "gone" without its text, so that it does not come back when it is sent again.
CREATE TABLE live_items (
  id TEXT PRIMARY KEY,
  interaction_id TEXT NOT NULL REFERENCES live_interactions (id),
  -- Looked at when a transaction ends: a backup is put back row by row, and a reply may come before its entry.
  parent_id TEXT REFERENCES live_items (id) DEFERRABLE INITIALLY DEFERRED,
  person_id TEXT REFERENCES live_people (id),
  text TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('waiting', 'shown', 'answered', 'dismissed', 'gone')),
  label TEXT NOT NULL DEFAULT '',
  in_group TEXT NOT NULL DEFAULT '',
  -- The name that stands beside it, for those who want one there. A host has seen it where hosts look first,
  -- so a later name of the same person does not take its place by itself.
  name TEXT NOT NULL DEFAULT '',
  private {int} NOT NULL DEFAULT 0,
  star {int} NOT NULL DEFAULT 0,
  -- A blocked word is in it.
  held {int} NOT NULL DEFAULT 0,
  at {int} NOT NULL,
  shown_at {int} NOT NULL DEFAULT 0,
  seq {int} NOT NULL DEFAULT 0,
  event TEXT NOT NULL DEFAULT '',
  up {int} NOT NULL DEFAULT 0,
  down {int} NOT NULL DEFAULT 0,
  thumb {int} NOT NULL DEFAULT 0,
  heart {int} NOT NULL DEFAULT 0,
  laugh {int} NOT NULL DEFAULT 0,
  wow {int} NOT NULL DEFAULT 0,
  clap {int} NOT NULL DEFAULT 0
);
CREATE INDEX live_items_interaction ON live_items (interaction_id, at);
CREATE INDEX live_items_parent ON live_items (parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX live_items_person ON live_items (person_id) WHERE person_id IS NOT NULL;

-- The vote and the reaction of a participant about an item; the sums are in live_items.
CREATE TABLE live_votes (
  item_id TEXT NOT NULL REFERENCES live_items (id),
  person_id TEXT NOT NULL REFERENCES live_people (id),
  vote {int} NOT NULL,
  reaction TEXT NOT NULL,
  seq {int} NOT NULL,
  event TEXT NOT NULL,
  PRIMARY KEY (item_id, person_id)
);
CREATE INDEX live_votes_person ON live_votes (person_id);

CREATE TABLE live_screens (
  token TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES live_sessions (id),
  created_at {int} NOT NULL
);
CREATE INDEX live_screens_session ON live_screens (session_id);

CREATE TABLE live_pictures (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES live_sessions (id),
  sha256 TEXT NOT NULL,
  type TEXT NOT NULL,
  created_at {int} NOT NULL
);
CREATE INDEX live_pictures_session ON live_pictures (session_id);
CREATE INDEX live_pictures_sha ON live_pictures (sha256);
