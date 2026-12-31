<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Backup format, version 1

One file that holds everything a server needs to come back on an empty computer. The server writes it (`server/internal/backup`); every later version of the server can read it. Encryption is that of [`crypto-v1.md`](crypto-v1.md): the age v1 file format with post-quantum hybrid recipients.

## The file

A ZIP file without compression (method 0), called `obhijatra-YYYY-MM-DD-HHMM.zip` by the clock of the server; `-before-update` follows the time in a backup of that kind, and a number if the name is taken. In this order:

| Entry | Who can read it | What it holds |
|---|---|---|
| `READ ME FIRST.txt` | everyone | What this is and how to put it back, in English and Bangla |
| `backup.json` | everyone | See below |
| `code.age` | whoever has the backup code | The secret key that belongs to the code. Only if a code is chosen |
| `keys.age` | the holder of the code or of the organisation's key | The server's key file. Only if a code or key is chosen |
| `data.tar.age` | the same, and the server's key file | The data |

`backup.json`:

| Field | Meaning |
|---|---|
| `format` | `obhijatra-backup/1`. A reader refuses any other |
| `site` | The server's ID |
| `place` | A random mark of the data folder that the backup was made from. Two servers with the same data, such as one that was put back on a second computer, have the same `site` and different marks, and neither removes the backups of the other |
| `made_at` | When, in milliseconds since 1970 UTC |
| `version` | The version of Obhijatra that the data was last used with |
| `kind` | `scheduled`, `manual` or `before-update` |
| `files` | Whether photos and all other files are in it. Before an update only the database is copied |
| `lock` | What opens it besides the server's key file: `code`, `key` or empty |
| `locked_since` | When that code or key was chosen |
| `fingerprint` | Of the organisation's key, if there is one |

Every text in it is at most 100 printable ASCII characters long; a reader refuses others, because it shows them to people.

Anyone can change `backup.json`, so nothing depends on it: the same fields are in `data.tar.age` once more, and a reader refuses a backup where the two differ.

## What opens it

- **The server's key file.** The server derives one more key pair from its key file: HKDF-SHA-256 of the master key, without salt, with the info `obhijatra/backup/v1`, 32 bytes long, is the secret half of an age hybrid identity. `data.tar.age` is always encrypted to it, so that the server can check its own backups, and so that somebody who kept a copy of the key file needs nothing else.
- **A backup code.** The server makes a new hybrid key pair, and 24 random characters from an alphabet of 32 (120 bits), shown in 6 groups of 4. It encrypts the secret key with the code (age's scrypt recipient, work factor 2^14; the code cannot be guessed, whatever the work) and keeps the result with the public key. The code itself is stored nowhere. `data.tar.age` and `keys.age` are encrypted to the public key, and `code.age` is the encrypted secret key. So every backup can be made without anybody typing the code.
- **The organisation's own key** (`age1pq1…`) in place of a code. The server never has the secret half.

A new code or key counts for the backups made from then on. Older ones keep what they had. It does not shut out somebody who had both an older code and an older backup: with these they have the server's key file, and that opens every later backup of the same server.

The public key is never shown: whoever knows it could make a file that opens with the code and looks like a backup. For the same reason an organisation keeps the public half of its own key to itself.

## The data

A tar file with these entries, in this order:

| Entry | Content |
|---|---|
| `about.json` | The fields of `backup.json`; `database` (`sqlite` or `postgresql`); `steps`, the numbers of the migrations that had been carried out; `tables`, for each table its name and the names of its columns, in the order of the values in a row |
| `rows/<table>/<number>.jsonl.gz` | The rows of a table, one JSON list for each row, in parts of about 4 MB before compression. A value is `null`, a whole number, a text, or `{"b": "<base64>"}` for bytes and for text that is not UTF-8 |
| `certificates/<name>` | The website's certificates, as they are on the disk: encrypted with the key file |
| `files/<sha256>` | Each stored file, decrypted. Its name is the SHA-256 of its content |
| `end.json` | How many rows each table has and how many files there are; which files the server itself had lost (`missing`), and which it found damaged or could not read (`damaged`), with the names of the first 1,000 |

All rows come from one read transaction, so they fit together. Files follow after it. A stored file never changes; one that was deleted in between belonged to something that is gone.

## Checks

A reader must

- refuse entries of the ZIP file or the tar file that are not regular files, and any that is longer than the backup itself;
- read each encrypted entry to its end, and use nothing of it for good before that: only then is it known to be whole;
- refuse the backup if `end.json` is missing or its numbers do not fit what was read;
- compute the SHA-256 of every file and compare it with the name. A file named in `damaged` may differ and is left out;
- accept only the tables and columns that the migrations in `steps` make;
- refuse a key file that does not open the settings in the data;
- check the chain of the audit log, and say so if it is broken. That alone is no reason to refuse.

The server reads every backup back in this way before it gives it its final name, from the disk and not from the memory of the computer where the system allows that. It also compares `code.age` with what it keeps for the code. It cannot open `keys.age`, which is only for the holder of the code or key, and looks only whether it is as it was written. If there is room it puts all rows into a new database once.

## After it is put back

The tables are made with the migrations in `steps`, filled, and then brought up to date. After that the same happens as with `obhijatra after-restore`: devices fetch everything again and send once more what they still have, sessions and unused links end, and versions of shared lists go on with numbers that no device has seen.

A backup of one kind of database can be put back into the other. A `before-update` backup is put back over the data folder it came from, whose files are still there.
