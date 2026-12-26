<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# What Obhijatra does not protect against

Obhijatra has **not been independently audited**. This page lists the known limits of its design, so that an organisation can decide with open eyes. Each limit names what helps.

| Limit | What helps |
|---|---|
| **The server can read normal records.** It needs to, for tables, charts, exports and reviews. Whoever controls the running server and its key file controls the data. | Keep the key file apart from the data and its backups. For the most sensitive forms use end-to-end encryption: only the organisation's key holders can then read answers. |
| **PostgreSQL is not encrypted by Obhijatra.** With that database, names, e-mail addresses and answers lie readable on the server's disk; only secrets such as sign-in keys are encrypted. The built-in database (SQLite) is encrypted as a whole. | Put PostgreSQL and its backups on an encrypted disk, or use the built-in database. |
| **Encryption of the built-in database hides, but does not detect changes.** Someone who can write to the disk could damage or put back parts of the file without the key. | The audit log's chain, the signatures on records and the fingerprints of files show many such changes. Protect the disk like the server itself. |
| **File names on the server's disk say something.** A stored file is named by the SHA-256 of its content. Whoever has the disk cannot read it, but can check whether a photo or document they already have is stored there, and can guess very small files. | An encrypted disk. |
| **End-to-end encryption does not hide everything.** The server still sees who sent a record, when, for which form, and how large it is. | Nothing inside Obhijatra. Do not put secrets in form names. |
| **A lost form key means lost answers.** Nobody can recover end-to-end encrypted records without it. | Give several people a key, and print the recovery key. |
| **A server taken over by an attacker can name its own key.** For new records of an end-to-end encrypted form it could tell phones and browsers to encrypt to a key of the attacker. Records already made stay safe. | The app warns when the key of a form changes and keeps to the old one until the person accepts. Compare the key's fingerprint on the device with the one the key holder has, before collecting and after every change of key. |
| **The website is delivered by the server.** A server taken over by an attacker could send changed code to a browser and read what is typed there. | Use the Android app for high-risk work: it is installed once and checked by its signature. |
| **A phone in the wrong hands.** Data on the device is encrypted with the PIN and a key held by the phone. A short PIN, a rooted phone, spyware or someone watching the screen defeats that. | Longer PIN, phone lock, short lock time, revoking the device on the website. |
| **Ten wrong PINs in a row cost the drafts.** Unfinished records on that device can then never be opened again. Finished ones are safe: they are already locked for the server and can still be sent. | Finish records soon. Do not leave the device where others can try PINs. |
| **A wipe needs contact.** A stolen phone that never goes online again cannot be wiped. | The data stays encrypted. Set a limit for days offline. |
| **Browsers may delete stored data.** Safari in particular can remove the data of a website that is not on the Home Screen and is not used for a while. | Install the web app to the Home Screen; it warns while records are unsent. |
| **A collector can lie.** Signatures prove which device and account sent a record, not that the answers are true. Location can be faked. | Supervision, spot checks, the quality checks on the data page. |
| **An administrator can misuse their rights.** Everything they do is in the audit log, whose entries are chained so that a changed or removed entry shows. An attacker with full control of the server could rewrite the whole chain. | Export the audit log regularly and keep it elsewhere. |
| **Old links and devices keep working.** A password link or device code is checked against the person's rights when it is made and again when it is used. If it was used before the person gained more rights, whoever used it keeps that access, now with the new rights. | Before giving someone more rights, let them set a new password and remove every device they do not know. |
| **People managers can connect a device as someone who only fills in forms.** They then see the names of that person's projects and forms, and can send records in their name. | The audit log shows who made the code. Give the right to manage people to few. |
| **An account can be locked from outside.** A stranger who knows a staff member's e-mail address and has many network addresses can keep the account locked, 15 minutes at a time. | Sessions already open go on working. `obhijatra reset-link` on the server's own computer makes a new password link. |
| **Without HTTPS nothing on the way is protected.** With the option `--insecure-http` the server accepts passwords and sessions over a connection that is not encrypted, so anyone on the same network can read them. | Use it only for a trial on one computer. |
| **Availability.** One server is one point of failure, and nothing here stops a large flood of traffic. | Backups; a second server; a provider with protection against floods. Phones keep working offline. |
| **Traffic patterns.** Someone watching the network can see that a phone talks to a survey server. | Nothing inside Obhijatra. |
