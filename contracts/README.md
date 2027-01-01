<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# contracts/

The agreed formats between the parts of Obhijatra. Code follows these files, not the other way round: change the contract first, then every side.

| File | What it fixes |
|---|---|
| [`backup-v1.md`](backup-v1.md) | The file that a backup is, and what opens it |
| [`crypto-v1.md`](crypto-v1.md) | Keys, signatures, sealing, local stores |
| [`osp-v1.md`](osp-v1.md) | The sync protocol between devices and a server |
| [`live-v1.md`](live-v1.md) | Live sessions: joining, answering, updates, hosting |
| [`public-v1.md`](public-v1.md) | Forms by link: opening, sealing and sending without an account |
| [`openrosa-v1.md`](openrosa-v1.md) | What other survey apps can do here over OpenRosa |
| [`api-v1.json`](api-v1.json) | What a program with a key can ask and change (OpenAPI 3.1). [`docs/api.md`](../docs/api.md) is the guide |
| [`webhooks-v1.md`](webhooks-v1.md) | What other programs are told, and how they check that it is real |
| [`stability-v1.md`](stability-v1.md) | When a connection counts as stable |
| [`xform-profile.md`](xform-profile.md) | Which XForms and records the server accepts, and how a record becomes a table row |
| `vectors/` | Test vectors. Every platform must pass every vector |

The website's own API (`/api/v1`) is defined by the Go types in `server/internal/httpapi`; the TypeScript types in `web/src/lib/api/types.gen.ts` are generated from them and CI fails if they differ. The part of it that is for other programs is described in `api-v1.json`, which is made from the same Go types: after a change, run `go test ./internal/httpapi -run TestOpenAPI -update` in `server/`. Nothing in it is ever renamed or taken away within version 1.

Rules for all formats: JSON is UTF-8; times are whole numbers of milliseconds since 1970 UTC unless the name ends in `_s`; IDs made by a server are UUIDv7 in lower case; hashes are SHA-256 in lower-case hex; binary inside JSON is base64url without padding; a receiver ignores fields it does not know; a sender never relies on that for anything that matters.
