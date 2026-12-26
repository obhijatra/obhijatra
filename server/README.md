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

## Who can connect

Without options the server answers only on the computer it runs on. It refuses to serve other computers without encryption, because anyone on the same network could then read passwords and answers. There are three ways to encrypt, and one to go without.

| Situation | Start with |
|---|---|
| A server on the internet with its own domain name | `--domain survey.example.org`: gets a free certificate and renews it |
| A web server such as nginx, Caddy or HAProxy in front | `--behind-proxy`: that server encrypts, and tells this one the visitor's address |
| An office without internet, or a certificate of your own | `--listen 0.0.0.0:8443 --tls-cert server.crt --tls-key server.key` |
| A closed test network | `--listen 0.0.0.0:8080 --insecure-http`: nothing is encrypted |

A *certificate* is a small file that proves to a browser that it talks to the right server. An office without internet can get one in two ways:

- **With a domain name (nothing to install on phones).** On a computer that does have internet, get a certificate for a name you own, for example `survey.example.org`, with any program that can prove the name through a DNS record. Copy the two files to the server and let the office router answer the server's local address for that name. Do this again before the certificate ends.
- **With your own certificate authority.** Make one once, then a certificate for the server (OpenSSL 3; put in the server's own name and address):

  ```bash
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 3650 -subj "/CN=Office certificates" -keyout ca.key -out ca.crt
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -subj "/CN=survey.office" -addext "subjectAltName=DNS:survey.office,IP:192.168.1.10" -addext "extendedKeyUsage=serverAuth" -keyout server.key -out server.csr
  openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -days 397 -copy_extensions copy -out server.crt
  ```

  Install `ca.crt` as a trusted certificate on every phone and computer. Keep `ca.key` offline: whoever has it can pretend to be any website to those devices. Make a new server certificate every year.

At most 4,096 connections are open at the same time (`--max-connections`), and at most a quarter of them from one address, so that one computer cannot use them all up. Raise it for a large audience behind one address.

## With PostgreSQL

`--database postgres://user:password@host:5432/obhijatra` keeps the data in PostgreSQL 16 or newer instead of the built-in database. The disk under it must be encrypted, because Obhijatra does not encrypt a PostgreSQL database.

- **Number of connections.** The server opens at most 18, and fewer on a computer with one, two or three processors. If PostgreSQL allows fewer, the log shows `SQLSTATE 53300` (too many connections); then set a lower number, 3 or more, with `--database-connections`. Requests that do not get a connection at once wait for one, 30 seconds at most.
- **A lost connection.** Changes are made one at a time. If this program loses its power or its network in the middle of one, PostgreSQL ends that change after at most a minute, and only then can the next one start. Until then `serve` waits, also when it starts, and the log says `changes to the database wait for one that has not ended`, with the number (`pid`), program and address of the connection they wait for. A change that waits longer than 30 seconds is refused as busy and can be tried again; a start gives up after two minutes.
- **Dead connections.** When a firewall forgets the connections, or the database moves to another computer, they look open but nothing arrives any more. The server asks a connection that was not used for a second whether it still works, and replaces it when there is no answer within 5 seconds. Whoever gets a dead one that was in use a moment before is refused as busy after 30 seconds, and can try again. A new connection gets 10 seconds; `serve` also gives up after that when the database does not answer at all. A page or change that was in the middle at that moment fails after about a minute, and the visitor has to load it again. Until then it keeps its connection. The others go on with new ones, but if such pages have all the connections, which is likely when there are only a few (`--database-connections`), everyone else is refused as busy for that minute. The minute is for a server on Linux; on Windows and macOS the system decides, and it can take many minutes unless the visitor leaves. When changes wait for a dead connection, the log says `this program's own connection to the database seems not to answer`. If it says `this server could not find out for what` instead, no connection for reading was free and answered in time: either they are all in use, or they are dead too.
- **Your own limits.** The server sets `idle_in_transaction_session_timeout`, `lock_timeout` and the `tcp_keepalives` settings itself, after connecting, so that a pooler such as PgBouncer can stand in between. A value in the address wins, for example `?idle_in_transaction_session_timeout=20s`; a pooler may refuse such an address. `?connect_timeout=30` gives a new connection 30 seconds instead of 10. If the address names several computers, each gets that time. The minute after which the server gives up a dead connection that was in use is fixed.

## Someone is locked out

Ten wrong passwords lock an account for 15 minutes. A person with the right to manage them can make a link for a new password on the website. When nobody can, for example because the only owner forgot the password, run this on the server itself, with the same `--data` and `--keys` as `serve`:

```bash
go run ./cmd/obhijatra reset-link rina@example.org
```

It prints a link that works once and writes an entry in the audit log. The link does not switch off the authenticator app.

## Tests

```bash
go vet ./... && go test ./...
OBHIJATRA_TEST_POSTGRES='postgres://user:password@127.0.0.1:5432/postgres' go test ./...   # also on PostgreSQL
go test ./internal/httpapi -run TestTypeScript -update                                     # after changing API types
go test ./internal/crypto -run Vectors -update                                             # new test vectors
```
