-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- Files uploaded for the forms of a project. A draft may name only files uploaded to its own
-- project. A file stays listed here until it is removed from the disk.
CREATE TABLE form_uploads (
  project_id TEXT NOT NULL REFERENCES projects (id),
  sha256 TEXT NOT NULL,
  size {int} NOT NULL,
  used_at {int} NOT NULL,
  created_by TEXT,
  PRIMARY KEY (project_id, sha256)
);
CREATE INDEX form_uploads_sha ON form_uploads (sha256);
CREATE INDEX form_uploads_used ON form_uploads (used_at);

-- Finding out whether anything still refers to a stored file.
CREATE INDEX form_versions_xform ON form_versions (xform_sha256);
CREATE INDEX form_versions_source ON form_versions (source_sha256);

-- Counting the records of a form without reading them.
CREATE INDEX submissions_counted ON submissions (form_id, received_at) WHERE deleted_at IS NULL;
