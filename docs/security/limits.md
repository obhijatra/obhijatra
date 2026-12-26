<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# What Obhijatra does not protect against

Obhijatra has **not been independently audited**. This page lists the known limits of its design, so that an organisation can decide with open eyes. Each limit names what helps.

| Limit | What helps |
|---|---|
| **The server can read normal records.** It needs to, for tables, charts, exports and reviews. Whoever controls the running server and its key file controls the data. | Keep the key file apart from the data and its backups. For the most sensitive forms use end-to-end encryption: only the organisation's key holders can then read answers. |
| **End-to-end encryption does not hide everything.** The server still sees who sent a record, when, for which form, and how large it is. | Nothing inside Obhijatra. Do not put secrets in form names. |
| **A lost form key means lost answers.** Nobody can recover end-to-end encrypted records without it. | Give several people a key, and print the recovery key. |
| **The website is delivered by the server.** A server taken over by an attacker could send changed code to a browser and read what is typed there. | Use the Android app for high-risk work: it is installed once and checked by its signature. |
| **A phone in the wrong hands.** Data on the device is encrypted with the PIN and a key held by the phone. A short PIN, a rooted phone, spyware or someone watching the screen defeats that. | Longer PIN, phone lock, short lock time, revoking the device on the website. |
| **A wipe needs contact.** A stolen phone that never goes online again cannot be wiped. | The data stays encrypted. Set a limit for days offline. |
| **Browsers may delete stored data.** Safari in particular can remove the data of a website that is not on the Home Screen and is not used for a while. | Install the web app to the Home Screen; it warns while records are unsent. |
| **A collector can lie.** Signatures prove which device and account sent a record, not that the answers are true. Location can be faked. | Supervision, spot checks, the quality checks on the data page. |
| **An administrator can misuse their rights.** Everything they do is in the audit log, whose entries are chained so that a changed or removed entry shows. An attacker with full control of the server could rewrite the whole chain. | Export the audit log regularly and keep it elsewhere. |
| **Availability.** One server is one point of failure, and nothing here stops a large flood of traffic. | Backups; a second server; a provider with protection against floods. Phones keep working offline. |
| **Traffic patterns.** Someone watching the network can see that a phone talks to a survey server. | Nothing inside Obhijatra. |
