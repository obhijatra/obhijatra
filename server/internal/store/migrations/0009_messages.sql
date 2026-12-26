-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- A message is for everyone in its project, for those who had a role when it was sent, or for certain
-- people. The last two are written down one by one: who gets a role later is not meant.
ALTER TABLE messages ADD COLUMN audience TEXT NOT NULL DEFAULT 'everyone' CHECK (audience IN ('everyone', 'role', 'people'));
ALTER TABLE messages ADD COLUMN role_id TEXT;
CREATE TABLE message_people (
  message_id TEXT NOT NULL REFERENCES messages (id),
  account_id TEXT NOT NULL REFERENCES accounts (id),
  PRIMARY KEY (message_id, account_id)
);
INSERT INTO message_people (message_id, account_id) SELECT id, account_id FROM messages WHERE account_id IS NOT NULL;
UPDATE messages SET audience = 'people' WHERE account_id IS NOT NULL;
ALTER TABLE messages DROP COLUMN account_id;

-- Who has a message on a device, and since when.
CREATE TABLE message_receipts (
  message_id TEXT NOT NULL REFERENCES messages (id),
  account_id TEXT NOT NULL,
  at {int} NOT NULL,
  PRIMARY KEY (message_id, account_id)
);
