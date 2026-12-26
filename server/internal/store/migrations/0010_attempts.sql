-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

-- What a page has asked for and may ask for again, because the answer can get lost on the way. The answer
-- is encrypted, and empty until the work is done. Kept for a day.
CREATE TABLE attempts (
  account_id TEXT NOT NULL REFERENCES accounts (id),
  id TEXT NOT NULL,
  request TEXT NOT NULL,
  run TEXT NOT NULL,
  answer {blob},
  at {int} NOT NULL,
  PRIMARY KEY (account_id, id)
);
