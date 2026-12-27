-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- When a stored file was last found to be used by nothing. It is empty for files in use.
ALTER TABLE blobs ADD COLUMN unused_since {int};
CREATE INDEX blobs_unused ON blobs (unused_since) WHERE unused_since IS NOT NULL;

-- A device that changes a row several times before it can send them says from which version of this
-- server it started (trunk_version) and gives its run of changes an ID (branch_id).
ALTER TABLE entity_versions ADD COLUMN branch_id TEXT;
