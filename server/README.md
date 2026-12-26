<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# server/

The Obhijatra server: one Go program that holds the data, talks to phones and carries the website. How it is put together is in [`docs/architecture.md`](../docs/architecture.md).

```bash
(cd web && npm ci --ignore-scripts && npm run build)   # the website, built into the program
cd server
go run ./cmd/obhijatra serve                           # http://127.0.0.1:8080; prints a set-up code
go run ./cmd/obhijatra help                            # every command and option
```

The program makes a key file on first start (`obhijatra/keys.json` in your configuration folder). **Without it the data cannot be read by anyone.** Keep a copy somewhere safe, apart from the data.

## Tests

```bash
go vet ./... && go test ./...
OBHIJATRA_TEST_POSTGRES='postgres://user:password@127.0.0.1:5432/postgres' go test ./...   # also on PostgreSQL
go test ./internal/httpapi -run TestTypeScript -update                                     # after changing API types
go test ./internal/crypto -run Vectors -update                                             # new test vectors
```
