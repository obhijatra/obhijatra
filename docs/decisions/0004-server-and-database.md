<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0004 One Go program; encrypted SQLite or PostgreSQL

26 December 2026. Accepted.

**Decision.** The server is one static Go program (no C code) with the website inside. It stores data in an encrypted SQLite file by default, or in PostgreSQL 16 or newer (the server refuses to start on an older one). Both use the same SQL, written in the common subset, with a few helpers where they differ. One server holds one organisation. Only the standard library's HTTP router is used.

Changes queue: one write transaction runs at a time on both databases (on PostgreSQL through a lock that each takes first), so a rule such as "the last owner stays" cannot be beaten by two changes at once. A change that does not get its turn within 30 seconds is refused as busy, also when the reason is a dead connection to the database, and PostgreSQL is told to end a change whose program has fallen silent for a minute. Readers never wait for writers, only for a connection, and that no longer than 30 seconds either. A new connection that PostgreSQL does not answer is given up after 10 seconds, and on Linux one that was in use and from which nothing at all is heard any more after a minute. The one thing a page itself saves, once a minute, is that its session is in use; it waits a second for that at most, and opens even if it fails.

SQLite runs through `ncruces/go-sqlite3` (MIT) with its XTS layer, which encrypts every page of the file. On 50,000 records it was as fast as unencrypted SQLite for writing one record at a time and about a quarter slower for bulk loading.

**Why.** One file to copy, no separate database to install for a field office, small memory use, and the same program scales up with PostgreSQL. One organisation per server removes a whole class of "saw another organisation's data" mistakes.

**Turned down.**
- *A Node, Python or Java server:* more memory, more to install.
- *PostgreSQL only:* too much for a laptop in a field office.
- *`modernc.org/sqlite`:* good, but has no whole-file encryption.
- *Several organisations on one server:* run several servers instead; each is one small process.

**Limits.** XTS hides content but does not detect tampering by someone who can write to the disk; the audit chain, record signatures and content hashes cover that. On PostgreSQL, disk encryption is the operator's job; secrets are encrypted in the application on both.
