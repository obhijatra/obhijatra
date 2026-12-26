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

At most 4,096 connections are open at the same time (`--max-connections`), and at most a quarter of them from one address, so that one computer cannot use them all up. Each carries at most 50 requests at once, and an answer that nobody reads is dropped after a minute. Raise the number for a large audience behind one address. Lower it on a small computer: a connection that someone uses to do harm can take about 0.7 MB of memory, so 1,024 are enough for a Raspberry Pi with 2 GB.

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
