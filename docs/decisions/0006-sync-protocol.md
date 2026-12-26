<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0006 Our own small sync protocol, OSP v1

26 December 2026. Accepted.

**Decision.** Two operations over HTTPS. *Pull*: "give me everything I may see that changed after this point." *Push*: "here is a signed package; tell me which files you still need", then resumable file uploads, then a signed receipt. Definition: `contracts/osp-v1.md`. The ODK OpenRosa interface is offered as well, for other apps.

**Why.** Records are written once by one device and never edited in place, so no general merge engine is needed. The parts where two people can change the same thing (shared lists) have a small explicit conflict rule (section "Shared lists" of the contract). A protocol this small can be tested completely, on every platform, with the same vectors.

**Turned down.**
- *OpenRosa only:* no resumable uploads, no signed receipts, no way to send lists, reviews or messages down.
- *A database replication product (PowerSync, CouchDB and similar):* gives the client a copy of tables, not signed records; heavier; and permissions would have to be expressed twice.
- *CRDTs:* solve simultaneous editing of one document, which is not this problem.
