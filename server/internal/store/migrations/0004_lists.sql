-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
--
-- Shared lists: finding rows, telling apart who changed what, and changes that have to wait.

-- sort is the start of the label in folded letters. search is the label and the values in folded
-- letters, cut to what fits in an index; search_full has all of it when search was cut.
-- match_value is the start of the value of the property that decides who gets a row.
ALTER TABLE entities ADD COLUMN sort TEXT NOT NULL DEFAULT '';
ALTER TABLE entities ADD COLUMN search TEXT NOT NULL DEFAULT '';
ALTER TABLE entities ADD COLUMN search_cut {int} NOT NULL DEFAULT 0;
ALTER TABLE entities ADD COLUMN search_full TEXT;
ALTER TABLE entities ADD COLUMN match_value TEXT;
ALTER TABLE entities ADD COLUMN created_by TEXT;
-- Looking for a word reads this index from end to end, which is many times faster than the table.
CREATE INDEX entities_sort ON entities (list_id, sort, id, search_cut, search) WHERE deleted_at IS NULL;
CREATE INDEX entities_updated ON entities (list_id, updated_at, id) WHERE deleted_at IS NULL;
CREATE INDEX entities_deleted ON entities (list_id, updated_at, id) WHERE deleted_at IS NOT NULL;
CREATE INDEX entities_conflict ON entities (list_id, sort, id) WHERE conflict = 1 AND deleted_at IS NULL;
CREATE INDEX entities_owner ON entities (list_id, owner_id, sort, id) WHERE owner_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX entities_match ON entities (list_id, match_value, sort, id) WHERE match_value IS NOT NULL AND deleted_at IS NULL;

-- The single values of that property in lists in which it can hold several, as far as it counts
-- (severalLetters in lists.go).
CREATE TABLE entity_words (
  list_id TEXT NOT NULL REFERENCES lists (id),
  word TEXT NOT NULL,
  entity TEXT NOT NULL REFERENCES entities (id),
  PRIMARY KEY (list_id, word, entity)
);
CREATE INDEX entity_words_entity ON entity_words (entity);

-- trunk_version is the newest version from the server that the device had seen. It differs from
-- base_version when a device made several changes one after another without internet.
ALTER TABLE entity_versions ADD COLUMN action TEXT NOT NULL DEFAULT 'update';
ALTER TABLE entity_versions ADD COLUMN trunk_version {int};
ALTER TABLE entity_versions ADD COLUMN clashes {json};
ALTER TABLE entity_versions ADD COLUMN owner_id TEXT;

-- Properties taken away while rows still had values in them. The values come back with the property.
ALTER TABLE lists ADD COLUMN removed {json};

-- What records ask for in the rows of lists: every change of every revision, whatever became of it.
-- Later changes from the same device are judged by the earlier ones, also by those that were dropped.
--
-- state is 'waiting', 'done' (carried out; version is the one it made), 'dropped', or 'passed' (another
-- revision of the record has changed the row before, so that nothing was done; mostly this is an edit).
-- reason says why a change waits: 'create' (the row has not arrived), 'earlier' (the change before it
-- has not arrived), 'approval' (the record must be approved first), 'record' (a person has to decide
-- about the record or the revision), 'deleted', 'exists' or 'large' (the row was deleted, was there
-- before, or would hold too much), or 'outside' (whoever sent it may not change this row, or may no
-- longer). A dropped change keeps 'record' when the record was refused, and has 'replaced' when another
-- revision took its place.
-- again is set when a revision to which this one goes back names the row too: a device does not show such a
-- change as its own. An earlier revision to which it does not go back makes no difference, also when the same
-- device made it. touched names the properties in which a change that is done differed from what the device showed;
-- forms often send back values that nobody touched. A change that made the row touches all that it names,
-- and so does one with a gap before it, which a person did not want to wait for, as far as the device may
-- have changed the property in the gap. In one that was passed it names those in which it differed from
-- the earlier revision.
CREATE TABLE entity_changes (
  id TEXT PRIMARY KEY,
  list_id TEXT NOT NULL REFERENCES lists (id),
  entity_id TEXT NOT NULL,
  submission_id TEXT,
  rev {int} NOT NULL,
  again {int} NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('waiting', 'done', 'dropped', 'passed')),
  reason TEXT NOT NULL CHECK (reason IN ('', 'create', 'earlier', 'approval', 'record', 'deleted', 'exists', 'large', 'outside', 'replaced')),
  may_create {int} NOT NULL,
  may_update {int} NOT NULL,
  base_version {int} NOT NULL,
  trunk_version {int} NOT NULL,
  branch_id TEXT,
  label TEXT NOT NULL,
  data {json} NOT NULL,
  account_id TEXT,
  device_id TEXT,
  made_at {int} NOT NULL,
  held_at {int} NOT NULL,
  expires_at {int},
  version {int},
  touched {json} NOT NULL
);
-- Everybody else waits while the changes of a record are carried out, so what is looked for then is found
-- without going through all that was ever asked for in the row, or by the record.
CREATE INDEX entity_changes_row ON entity_changes (list_id, entity_id, branch_id, base_version, state, again);
CREATE INDEX entity_changes_record ON entity_changes (submission_id, entity_id, list_id, rev);
CREATE INDEX entity_changes_waiting ON entity_changes (list_id, id) WHERE state = 'waiting';
CREATE INDEX entity_changes_row_waiting ON entity_changes (list_id, entity_id, base_version, id) WHERE state = 'waiting';
CREATE INDEX entity_changes_record_waiting ON entity_changes (submission_id, reason) WHERE state = 'waiting';
CREATE INDEX entity_changes_makes ON entity_changes (list_id, entity_id) WHERE may_create = 1;

-- Revisions of records whose changes to lists have been read, so that doing it again changes nothing.
CREATE TABLE entity_records (submission_id TEXT NOT NULL, rev {int} NOT NULL, problems {json} NOT NULL, at {int} NOT NULL, PRIMARY KEY (submission_id, rev));

CREATE INDEX form_files_list ON form_files (list_id) WHERE list_id IS NOT NULL;

CREATE INDEX messages_project ON messages (project_id, id);
