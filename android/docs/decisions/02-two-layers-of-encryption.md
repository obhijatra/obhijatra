<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 02. The file and the values in it are encrypted with different keys

26 December 2026

**Decision.** Each person has one SQLCipher database. Its key is random and wrapped by a key in Android's key store; no PIN is needed to open the file. Every value that only the person may read (answers, names, titles, forms, list rows, notes of the office) is encrypted once more with the person's data key, AES-256-GCM, before it is stored. The data key is wrapped with the PIN and a second key from the key store, as [`crypto-v1.md`](../../../contracts/crypto-v1.md) says in section 4.

**Why.** Finished records must be sent while the store is locked, in the background, and the sender must keep the record, its place in the chain of packages and its state in one transaction. A database opened with the PIN's key could not do that; two databases could not share a transaction. With two layers the sender sees only what it needs: sealed packages, sizes, times. Someone who copies the phone's memory sees not even that.

**Turned down.** One database opened with the PIN's key and a second one for sending: a crash between the two could lose or double a record. No encryption of the file: the times and forms of a person's work would lie open on the phone.

**Price.** Values cannot be searched by SQL. Lists are read block by block, as in the web app.
