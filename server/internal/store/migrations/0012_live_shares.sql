-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- Links with which people who were not there read the results of a live session, until they end
-- (contracts/live-v1.md, section 5). token is a MAC, so nobody can make a link from what stands here.
CREATE TABLE live_shares (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES live_sessions (id),
  token TEXT NOT NULL UNIQUE,
  polls {json} NOT NULL,
  created_at {int} NOT NULL,
  ends_at {int} NOT NULL
);
CREATE INDEX live_shares_session ON live_shares (session_id);

-- What the people of a session had done, in numbers, once they are deleted.
ALTER TABLE live_sessions ADD COLUMN figures {json};
