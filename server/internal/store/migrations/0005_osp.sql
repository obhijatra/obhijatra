-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- The code a device was connected with, so that an enrolment whose answer got lost can be answered again.
ALTER TABLE devices ADD COLUMN enrol_hash TEXT NOT NULL DEFAULT '';
-- The device's clock minus the server's, in milliseconds.
ALTER TABLE devices ADD COLUMN clock_skew {int} NOT NULL DEFAULT 0;
-- How often a number of the device's chain was used twice or did not follow the one before it.
ALTER TABLE devices ADD COLUMN chain_breaks {int} NOT NULL DEFAULT 0;

-- The host under which the server was reached when the device was connected. A browser stays with it.
ALTER TABLE devices ADD COLUMN host TEXT NOT NULL DEFAULT '';
-- The key in site_keys that the server signs with for this device: the newest one it is known to trust.
ALTER TABLE devices ADD COLUMN sign_kid TEXT NOT NULL DEFAULT '';

-- Set for a revoked device whose records must not be taken any more, for example a stolen phone.
ALTER TABLE devices ADD COLUMN refuse_records {int} NOT NULL DEFAULT 0;

-- The place of a package in its device's chain.
ALTER TABLE packages ADD COLUMN seq {int} NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN prev TEXT NOT NULL DEFAULT '';
CREATE INDEX packages_chain ON packages (device_id, seq);

-- A person's own records in a fixed order, for devices that start from the beginning.
CREATE INDEX submissions_own ON submissions (account_id, id);
-- The same for the rows of a shared list. Without it every page would sort the whole list.
CREATE INDEX entities_pull ON entities (list_id, id);
-- To find a row by its ID in the list. Keep it the last index that begins with list_id: while there are few rows,
-- PostgreSQL takes all of those to be as good for that and chooses the newest, and it can keep to its choice for a
-- while after the list has grown.
CREATE UNIQUE INDEX entities_row ON entities (list_id, entity_id);

-- To find the records that came with an instance ID that was here already. They are few.
CREATE INDEX submission_revisions_duplicate ON submission_revisions (form_id, instance_id) WHERE duplicate = 1;
-- To find the edits that arrived before the record they change. They are few too: any other edit has the
-- number 2 or more.
CREATE INDEX submission_revisions_replaces ON submission_revisions (form_id, replaces) WHERE replaces IS NOT NULL AND rev = 1;

-- Files that an edit names and did not bring, because an earlier revision had them, and that are not
-- here. The hash is that of the plain content.
CREATE TABLE submission_files_wanted (
  submission_id TEXT NOT NULL REFERENCES submissions (id),
  rev {int} NOT NULL,
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  size {int} NOT NULL,
  sha256 TEXT NOT NULL,
  from_instance TEXT NOT NULL,
  PRIMARY KEY (submission_id, rev, name)
);

-- Which change was the newest at a time, so that old notes about removed objects can be cleared away.
CREATE TABLE change_marks (at {int} PRIMARY KEY, seq {int} NOT NULL);

-- Every start of the server, in order, with the newest change at that time. A device's cursor names one of
-- them. If the database does not know it, the database was put back from a backup.
CREATE TABLE server_starts (id TEXT PRIMARY KEY, n {int} NOT NULL UNIQUE, seq {int} NOT NULL);
