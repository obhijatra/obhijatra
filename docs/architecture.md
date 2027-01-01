<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Obhijatra architecture

Obhijatra (অভিযাত্রা) collects data with forms, on phones and in browsers, mostly without internet, and keeps that data in step with a server the organisation runs itself. It also runs live polls, quizzes and audience questions while people are together.

This file says how the parts fit together, also those that are still to come: they are marked *(not built yet)*, and nobody should plan on them today. What works, and how it was checked, is in [`progress.md`](progress.md) and [`../tracker/`](../tracker/). The reasons are in [`decisions/`](decisions/). The exact formats between the parts are in [`../contracts/`](../contracts/).

## The parts

| Part | Folder | Built with | Runs on |
|---|---|---|---|
| Server | `server/` | Go, one program with the website inside | Laptop, office PC, Raspberry Pi (64-bit), cloud machine |
| Admin website | `web/src/console/` | TypeScript, Vue 3 | Any current browser on a computer; usable on a phone |
| Web collection app | `web/src/collect/` | TypeScript, Vue 3, ODK's `@getodk/xforms-engine` | Browsers; installable on iPhone and iPad from Safari |
| Public form page | `web/src/publicform/`, `server/internal/links/` | Same engine as above, Go | Any current browser, no account |
| Live sessions | `web/src/live/`, `server/internal/live/` | TypeScript, Go | Any current browser, no app needed |
| Form converter | `converter/`, `web/src/converter/` | ODK's pyxform in Pyodide (Python inside the browser) | The form designer's browser |
| Android app *(no release to install yet)* | `android/` | Kotlin, Compose, unmodified JavaRosa | Android 10 and newer |

One server holds one organisation. Later an organisation can run several that work together: field offices send to a parent server *(not built yet; see "Office and cloud servers")*.

## The rule that shapes everything: forms

1. A form designer writes an XLSForm spreadsheet, or uses the form builder on the website. Both edit the same lossless *workbook model*.
2. The designer's browser converts the workbook into an **XForm** (the open XML form format ODK defines) with pyxform. The server stores the original file, the workbook model and the XForm, and never converts anything itself.
3. A published XForm never changes. A change makes a new version. Every record names the version it was filled with.
4. Phones and browsers run the XForm with an ODK engine: JavaRosa on Android, `@getodk/xforms-engine` in browsers. Both have to give the right answers to the same test forms in [`../conformance/`](../conformance/README.md), and a wrong one fails the build: the web app in three browser engines, the Android app on an ordinary computer and on virtual phones with Android 10 and 17.
5. **The server never evaluates form logic.** It checks who sent a record, that it is intact, that it matches a published version and that its fields exist. It flags problems; it does not silently change answers.

## Data flow

```
 designer's browser ──XLSForm→XForm──▶ server ──pull──▶ phone / web app ──fill offline──▶ outbox
                                          ▲                                                  │
                                          └──────────── push when the internet is stable ◀───┘
                                          │
 reviewer's browser ◀── table, map, charts, review, corrections, export
                                          │
                                          ▼
                                    parent server (office → cloud; not built yet)
```

Data moves both ways. Down: forms, look-up tables, shared lists (entities), cases, assignments, review results, messages, settings and commands. Up: submissions, media, edits, list changes and receipts of commands.

### Offline first

- The phone or browser keeps everything needed to work in an encrypted store: forms, attachments, lists, drafts, finalised records.
- Answers are saved on every change. A crash or a dead battery loses at most the answer being typed.
- Finalising a record encrypts and signs it at once and puts it in the outbox.
- Sending starts only when the connection is judged **stable** (rules in `contracts/stability-v1.md`), or when the person presses "Send now". Uploads resume where they stopped.
- A record leaves the device only after the server returns a **signed receipt** saying that the record and all its files are safely stored. There are two exceptions, both after a signed order to wipe a device: when the order says that a stolen device's records go too, and when the server has refused a record for good.

## Trust model ("zero trust")

No network, device or server is trusted because of where it is. In practice:

| Question | Answer |
|---|---|
| Who is this device? | It holds a private key that cannot be exported. Every sync request is signed with it, so there is no password or token to steal. |
| Did this person really send this record? | The record's manifest is signed by the device. The server checks the signature, the account, the form grant and the hashes before accepting it. An office server in between *(not built yet)* will pass it on unchanged. |
| Can someone on the network read or change it? | Traffic uses TLS. Inside that, the contents of records and their files are also encrypted to the server's key before they leave the device, so a proxy or relay sees only their sizes and times, and the IDs of the device, person, form and record they belong to. What the server sends down (forms, shared lists, review notes, messages) is signed, so nobody can change it, but **not encrypted a second time**: a proxy that opens TLS can read it. |
| Is this the right server? | The enrolment code carries the fingerprint of the server's signing key. The device checks it before it sends the code, and sends the code encrypted to that server. Everything the server sends down is signed and checked. |
| Who may do this? | Every request passes one permission check (`server/internal/authz`). The default answer is no. Rights come from roles the administrator grants, limited to a project and, if wanted, to certain rows. Database functions need the resulting scope, so a missing check does not compile or returns nothing. The same check runs again inside every transaction that saves something, so a right that has ended a moment ago no longer changes anything ([0008](decisions/0008-roles.md)). |
| What if the server's disk is stolen? | Obhijatra encrypts the built-in SQLite database and the stored files, so a copy of the data folder is encrypted too. The key is kept apart from the data. **A PostgreSQL database is not encrypted by Obhijatra**: whoever sets it up must put it on an encrypted disk. Backups that Obhijatra makes are encrypted in both cases. |
| What if even the server must not read the answers? | Per form, *end-to-end encryption* encrypts to the organisation's own key. The server stores what it cannot read. Table, map, review by content and export then happen in the key holder's browser. |
| What happened, and who did it? | Every sensitive action is written to an audit log whose entries are chained by hash, so a deleted or changed entry shows. |

Other survey apps are the exception, where an administrator lets them in ([0017](decisions/0017-other-survey-apps.md)). They prove a password instead of a key, and their records are neither signed nor sealed on the phone. The permission check and the audit log are the same for them, and each reaches one project only.

What this does not protect against is listed in [`security/limits.md`](security/limits.md).

## Server

One static program. `obhijatra serve` runs it. Its other commands make a backup and put it back, give a new code for the first set-up, make a link for someone who is locked out, change the server's signing key, and show the licences of the libraries in it. [`../server/README.md`](../server/README.md) says how to use them.

```
cmd/obhijatra        command line
internal/store       database access; every query lives here, except those of audit; SQLite and PostgreSQL behind one interface
internal/blob        encrypted files, named by SHA-256 of their content
internal/disk        folders and files that survive a power cut
internal/wire        when a connection counts as dead
internal/crypto      keys, signatures (ES256), sealing (age), password hashing
internal/authz       capabilities, roles, the one Decide function, row filters
internal/audit       hash-chained audit log, with its own queries (the one exception)
internal/spelling    the one form in which text is kept, however it was typed
internal/xmlname     which names XML allows, for forms, lists and columns
internal/xform       reads XForms and records: fields, labels, choices, values. No logic.
internal/forms       drafts, publishing, versions, attachments
internal/data        submissions, revisions, review, comments, table queries
internal/entities    shared lists, cases, conflict rules
internal/people      accounts, signing in, invitations, roles, keys for programs
internal/mail        the few messages that the server sends by e-mail, if that is set up
internal/live        polls, quizzes, word clouds, ideas and audience questions, kept in memory while a session runs
internal/messages    notes from the office to the people of a project
internal/export      CSV, XLSX, GeoJSON, KML, SPSS and Stata syntax, media ZIP
internal/osp         the sync protocol with devices
internal/openrosa    what other survey apps, such as ODK Collect, use: forms and records over OpenRosa; off until an administrator lets them in
internal/links       forms by public link: what somebody without an account may fetch and send; who gets which link
internal/hooks       webhooks: tells other programs about records, and checks where a message may go
internal/ops         small jobs that clear up now and then
internal/backup      makes backups, reads them back, and puts them back
internal/licences    the licence texts of the libraries in the program
internal/site        opens what one server needs: database, files, keys and settings
internal/httpapi     HTTP routes for the website and API; no business rules
internal/webui       the built website, embedded
```

Not built yet, so that none of it can be used today:

```
internal/relay       office server to parent server, with the same sync protocol
in internal/ops      a check of the data
```

Rules: `httpapi` and `osp` never touch SQL; only `store` and, for the audit log alone, `audit` do. Packages below `httpapi` do not import it. Nothing imports `cmd`.

**Backups.** One encrypted file with the rows, all files, the certificates and the key file, made while the server runs and read back each time ([0012](decisions/0012-backups.md), [`backup-v1.md`](../contracts/backup-v1.md)). Before a new version of the program changes the database, it is copied in the same way.

**Forms by link.** People without an account answer a form that they opened by a link or a QR code ([0019](decisions/0019-forms-by-link.md), [`public-v1.md`](../contracts/public-v1.md)). The browser seals the answers as a device does, and the record goes the same way into the data as every other, with the mark `public` and the link it came by. Nothing is signed, because nobody knows who answered. The page knows only its own form: it cannot reach `/api`, and the server looks at nothing but the link.

**Other programs.** A program asks with a key that somebody made for it. It can use only the routes that are marked for programs, with what its key names and its owner may still do at that moment ([0018](decisions/0018-other-programs.md), [`api.md`](api.md)). The server describes these routes itself, at `/api/v1/openapi.json`. The other way round, a webhook tells a program what happens to records ([`webhooks-v1.md`](../contracts/webhooks-v1.md)): the message is put into a queue in the transaction that changes the record, so none is lost and none is about something that was not saved, and it is made at the moment it is sent.

**Database.** SQLite (encrypted file) for one office or a small organisation; PostgreSQL, on an encrypted disk, for larger ones. The same tests run on both. On both, changes are written one after another, so a rule that reads before it writes cannot be beaten by two requests at the same moment.

**Sizes** (targets until measured; measured results go in `progress.md`):

| Tier | Machine | Meant for |
|---|---|---|
| Pocket | Raspberry Pi 4 with 2 GB, or an old laptop | Up to 25 collectors, 50,000 records |
| Office | 2 cores, 4 GB | Up to 300 collectors, 1 million records |
| Organisation | 4 cores, 8 GB, PostgreSQL | Up to 5,000 collectors, 20 million records |

## Clients

**Web.** One Vite project builds four separate entries (console, collect, public form, live), so a phone filling in a form never downloads the admin website. The collection app works offline through a service worker and keeps its data in IndexedDB, encrypted with a key that needs both the person's PIN and a key held by the browser.

**Android.** Native Kotlin and Compose. The app speaks the same sync protocol as the web app and follows the same rules, part by part. Its data lies in a database encrypted with SQLCipher, and the answers in it are encrypted once more with a key that needs both the person's PIN and a key held by the Android Keystore, the part of Android that keeps keys no app can copy out. Finished records are sent in the background, also while the app is locked. No Google Play services. Its parts are listed in [`../android/README.md`](../android/README.md), the reasons in [`../android/docs/decisions/`](../android/docs/decisions). What it cannot do yet is in [`progress.md`](progress.md).

**iPhone and iPad.** The web collection app, installed to the Home Screen. A native app needs a paid Apple account and comes later.

**One look.** Colours, type, spacing, shapes and motion come from `design-tokens/` for every platform; wording comes from `strings/`, in English and Bangla.

## Office and cloud servers

*Not built yet: today every server stands alone, and phones and browsers send to one server only.* The plan: a field-office server can have one parent. It works alone when the internet is down. When the connection is stable it sends its devices' packages up unchanged, still signed by the device that made them, and pulls forms, lists, people and settings down. Every hop removes duplicates by record ID and content hash.

## Quality gates

A feature is done when its automated tests pass on GitHub Actions, it has been used end to end on the platform it targets, and a separate review has compared it with the specification. `tracker/features.json` lists every feature per platform. All start as failing; a check in CI refuses a "passing" entry unless it names an automated test that exists and is of the right kind for the platform.
