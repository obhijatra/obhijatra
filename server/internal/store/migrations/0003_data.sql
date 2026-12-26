-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- What lists normally show: records that are neither deleted nor held back. A record's answers can
-- be far longer than the rest of its row, so counting and grouping must not have to read the row.
CREATE INDEX submissions_live ON submissions (form_id, received_at, id, review, account_id)
  WHERE deleted_at IS NULL AND quarantine IS NULL;
CREATE INDEX submissions_live_updated ON submissions (form_id, updated_at, id)
  WHERE deleted_at IS NULL AND quarantine IS NULL;
CREATE INDEX submissions_live_completed ON submissions (form_id, completed_at, id)
  WHERE deleted_at IS NULL AND quarantine IS NULL;
CREATE INDEX submissions_live_account ON submissions (form_id, account_id, received_at, id)
  WHERE deleted_at IS NULL AND quarantine IS NULL;

-- The exceptions people look for. These stay small.
CREATE INDEX submissions_quarantined ON submissions (form_id, received_at, id) WHERE quarantine IS NOT NULL;
CREATE INDEX submissions_conflicts ON submissions (form_id, received_at, id) WHERE conflict = 1;
CREATE INDEX submissions_deleted ON submissions (form_id, received_at, id) WHERE deleted_at IS NOT NULL;

-- Several things can happen to a record in one millisecond; n keeps them in order.
ALTER TABLE submission_events ADD COLUMN n {int} NOT NULL DEFAULT 0;

-- Records deleted for good. A device that sends one again must not bring it back.
CREATE TABLE submission_tombstones (
  form_id TEXT NOT NULL,
  instance_id TEXT NOT NULL,
  -- What the record said, as its hash: other answers under the same ID are not what was deleted.
  content_sha256 TEXT NOT NULL,
  at {int} NOT NULL,
  PRIMARY KEY (form_id, instance_id, content_sha256)
);
