<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# server/

The Obhijatra server: one Go program that holds the data, talks to phones and carries the website. How it is put together is in [`docs/architecture.md`](../docs/architecture.md).

```bash
(cd web && npm ci --ignore-scripts && npm run build)   # the website, built into the program
cd server
go run ./cmd/obhijatra serve                           # http://localhost:8080; prints a set-up code
go run ./cmd/obhijatra help                            # every command and option
```

The program makes a key file on first start (`obhijatra/keys.json` in your configuration folder). **Without it the data cannot be read by anyone.** Keep a copy somewhere safe, apart from the data.

There has been no release yet. Until the first one, a newer version can need an empty database, and it does not say so.

## Who can connect

Without options the server answers only on the computer it runs on. It refuses to serve other computers without encryption, because anyone on the same network could then read passwords and answers. There are three ways to encrypt, and one to go without.

| Situation | Start with |
|---|---|
| A server on the internet with its own domain name | `--domain survey.example.org`: gets a free certificate and renews it |
| A web server such as nginx, Caddy or HAProxy in front | `--behind-proxy --url https://survey.example.org`: that server encrypts, and tells this one who the visitor is (see below) |
| An office without internet, or a certificate of your own | `--listen 0.0.0.0:8443 --tls-cert server.crt --tls-key server.key --url https://survey.office:8443` |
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

**Behind a proxy.** A *proxy* is a web server that takes the visitors' requests and passes them on. It must send two headers with every request: `X-Forwarded-For` with the visitor's address added at the end, and `X-Forwarded-Proto` with `https`. Caddy does so by itself; nginx needs these lines:

```nginx
proxy_pass http://127.0.0.1:8080;
proxy_set_header Host $host;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto $scheme;
client_max_body_size 0;
```

The last line is about size: nginx refuses whatever is larger than 1 MB by itself, such as the file of a shared list. With `0` it leaves that to this server, which has a limit of its own for everything it takes in.

These headers are believed only when they come from the server's own computer. If the proxy runs on another one, name it: `--listen 0.0.0.0:8080 --behind-proxy --proxy-address 192.0.2.7` (or a network, `10.0.0.0/8`; several with commas), and let the firewall admit nobody but the proxy to that port. Every request that does not come from the server's own computer and did not reach the proxy over https is refused with `https_needed`. That includes the proxy's own checks of `/healthz`, unless it sends `X-Forwarded-Proto: https` with them.

**The server's address.** With `--behind-proxy`, and with a certificate of your own, also name the address that people use, with `--url` or in the server's settings (`--domain` does it by itself). Links and QR codes then always show this address, and phones follow when it changes. Without it, links show the address that whoever makes them is using, and phones stay with the one they were connected to: the server never tells them an address that it only knows from a visitor's request, because a network that opens https could have put its own there.

**Live sessions.** At most 2,000 people can be in one session (`--live-people`). Each of them keeps one connection open while the page is on view, and a quarter of all connections may come from one address. If everybody in the room uses the same Wi-Fi, the server sees them all as one address: for more than about 1,000 people behind one, raise `--max-connections` to four times their number, for example `--max-connections 8192` for 2,000. When that Wi-Fi fails for a moment, everybody comes back at once, while the server still counts the old connections; each phone that is back ends its own old one, so that there is room for the next (behind a proxy the proxy decides). Phones that do not come back count for up to 40 seconds more (on Linux; elsewhere the system decides). A phone that gets no connection tries again every few seconds by itself, and the log says when somebody was turned away.

At most 4,096 connections are open at the same time (`--max-connections`), and at most a quarter of them from one address (a proxy is not counted), so that one computer cannot use them all up. Raise the number for a large audience behind one address. Lower it on a small computer: someone who asks for a lot, sends data that nobody asked for and reads nothing can make one connection take about 4 MB of memory, and there may be ways to take more. With the usual number, that is about 4 GB for one address (calculated). Smaller numbers were measured, but not on a small computer:

| Set | One address takes | All together take |
|---|---|---|
| `--max-connections 512` | 0.5 GB | 1.9 GB |
| `--max-connections 256` | 0.3 GB | 1 GB |
| `--max-connections 256` and `GOMEMLIMIT=512MiB` | 0.3 GB | 0.6 GB |

For a Raspberry Pi with 2 GB, use the last line, or a lower number of connections. `GOMEMLIMIT` is an environment variable: when the server holds more than this, it clears up unused memory sooner. It is no upper limit. What is in use stays, and if that alone is more, the server only gets slower.

Each connection carries at most 16 requests at once, with headers (the lines before the content, such as cookies) of at most 16 kB each. Of what a visitor sends over HTTP/2, at most 256 kB per connection wait to be read; on a line where an answer takes 0.3 seconds, an upload can therefore reach about 7 Mbit/s. An answer is dropped when nothing more of it can be sent for two minutes, or for 15 minutes when it comes through a proxy or has a connection of its own (HTTP/1.1). A download on a slow line goes on for as long as about 3 kB get through every second.

## Connecting phones

A collector needs no password: someone makes a *device code* for them, which works once and connects one phone to their account. Whoever has the code can connect a phone of their own instead. That phone shows the person's name and properties, the names of their projects, their forms with look-up files, the rows of the shared lists those forms use, reviewers' notes on their records and messages sent to them, and it can send records in their name.

A link for a new password gives the same: whoever opens it is signed in as that person, and can connect a phone. So both need the right to read the shared lists, with all their rows, of the projects where the person fills in forms, for at least as long as the person's role lasts. The ready-made *people manager* can make accounts, but neither links nor device codes for people who work in projects. Administrators and project managers make both, supervisors device codes. A project manager or supervisor who is limited to some rows can make neither for people who fill in forms. The server asks for their password again when they last entered it more than ten minutes ago. If the settings ask a person to use an authenticator app, that person must add it before anyone can make a code for them; people who only fill in forms are left out of this rule.

## Making a backup

There is no command for this yet, so make backups by hand, for example every evening and before every new version of the program. Phones and browsers go on working while the server is stopped, and send later.

1. **Stop the server** (Ctrl+C in its window, or stop the service) and wait until the program has ended. Do not copy while it runs: it keeps the newest changes in a second file beside the database for a while, and a copy of the database file alone can then even be empty.
2. **Copy the whole data folder.** It is `obhijatra-data` in the folder where the server was started, unless you chose another with `--data` (or `OBHIJATRA_DATA`). It holds the database, the photos and other files, and the certificates. For example:

   ```bash
   cp -a obhijatra-data /media/backup/obhijatra-2026-12-26
   ```

3. **With PostgreSQL, also copy the database**, while the server is still stopped. This copy is not encrypted, so put it on an encrypted disk:

   ```bash
   pg_dump --format=custom --file=/media/backup/obhijatra-2026-12-26.dump postgres://user:password@host:5432/obhijatra
   ```

4. **Start the server again.**
5. **Keep the key file somewhere else**, not with the backups. It is `obhijatra/keys.json` in your configuration folder, unless you chose another place with `--keys` (or `OBHIJATRA_KEYS`). One copy is enough, because the file never changes. Without it nobody can open a backup, and whoever has both can read everything.

Keep several backups of different days, at least one of them in another building.

**Try a backup out** now and then, on another computer or with another port. Use a copy of the backup, because the server writes into the folder it is given. If you use PostgreSQL, skip these commands and take those after them:

```bash
cp -a /media/backup/obhijatra-2026-12-26 /tmp/try-out
go run ./cmd/obhijatra serve --data /tmp/try-out --keys /path/to/the/copy/of/keys.json --listen 127.0.0.1:8090
```

**With PostgreSQL**, make a new, empty database for the trial as well, fill it with the copy of the database, and give the trial server its address with `--database`. Never leave `--database` out here: the trial server would then start as an empty new one or, where `OBHIJATRA_DATABASE` is set, open your live data. Look at the address once more before you press Enter: it must end in the name of the trial database.

```bash
cp -a /media/backup/obhijatra-2026-12-26 /tmp/try-out
createdb --host=host --username=user --encoding=UTF8 --locale=C.UTF-8 --template=template0 try_out
pg_restore --no-owner --dbname=postgres://user:password@host:5432/try_out /media/backup/obhijatra-2026-12-26.dump
go run ./cmd/obhijatra serve --data /tmp/try-out --keys /path/to/the/copy/of/keys.json --listen 127.0.0.1:8090 --database postgres://user:password@host:5432/try_out
```

Then open http://localhost:8090, sign in, and look for your newest records and a photo. Afterwards stop this server and delete `/tmp/try-out`, and with PostgreSQL also the trial database: `dropdb --host=host --username=user try_out`.

**To put a backup back**, stop the server, move the old data folder aside instead of deleting it, copy the backup to its place, and put the key file back if it is gone. With PostgreSQL, make a new, empty database with the `createdb` command above and another name, fill it with `pg_restore --no-owner --dbname=postgres://user:password@host:5432/new_name obhijatra-2026-12-26.dump`, and start the server with that address. Then go on with the next section.

## After a backup was put back

A server that was put back from a backup knows nothing of what happened after the backup was made. Phones and browsers do: they have fetched changes that are gone, and have receipts for records that are gone. So run this once on the server itself, before or after you start `serve` again, with the same `--data`, `--keys` and `--database`:

```bash
go run ./cmd/obhijatra after-restore
```

Every phone and browser then fetches everything again when it is next in contact, and sends once more the records it still has. By default that is what was sent in the last 30 days; each form has its own number. The rows of shared lists get version numbers that no device has seen. Everyone has to sign in again, and unused links and device codes are cancelled.

The rest is for you, and the command prints it as a list: people who were switched off, roles that were taken away, and devices that were disconnected after the backup was made are as they were before. A phone that was connected after the backup is not known any more and needs a new device code. So does every phone and browser if the server's signing key was changed after the backup was made. A backup from during such a change, made before every phone had heard of the new key, is no problem: each phone shows the server which key it knows. Only do not change the key again, and do not connect such a phone with a new device code, before it has been in contact; what waits on it would arrive without the phone learning of it.

If you forget the command, the server does the same by itself when the first phone or browser comes with something that the server does not know. It then writes `put back from a backup` in its log and makes an entry in the audit log. Until then a phone can miss changes, so do not wait for that.

Never let two servers run on the same data at the same time.

## The server's signing key

The server signs what it sends to phones and browsers, so that nobody can pass for it. The *fingerprint* is the short form of that key; people compare its first 12 characters when they type a device code by hand.

To change the key, run this on the server itself, also while `serve` is running, with the same `--data`, `--keys` and `--database`:

```bash
go run ./cmd/obhijatra change-signing-key
```

Phones and browsers learn of the new key by themselves, each when it is next in contact, and nobody has to do anything on them. The server keeps an old key for as long as some device has not heard of the new one. Device codes that were not used yet stop working, because the link holds the old fingerprint; the command names the people who need a new one. Make a backup afterwards, since an older one has only the old key.

If someone else may have the key, for example after a break-in, use `change-signing-key --stolen`. The old key then counts for nothing from that moment, and every phone and browser has to be connected again with a new code. What people have finished stays on their devices and is sent after that.

## Room on the disk

The server keeps 2 GB of the disk with its data free, so that the database can always save. When less is left, it takes in no more records and files from phones, no uploads and no imports of lists. Phones keep what they have and try again by themselves. Signing in, reviewing and everything else go on. The log then says `nearly full`. The overview of the website warns whoever may change the server's settings earlier, when 4 GB are left.

`--keep-free 5000` (or `OBHIJATRA_KEEP_FREE=5000`) keeps another amount free, in megabytes, and warns at twice that; 0 turns both off. While a record is taken in, each of its files is on the disk twice for a moment. With PostgreSQL the server looks only at the disk with `--data`; watch the disk of the database yourself.

## With PostgreSQL

`--database postgres://user:password@host:5432/obhijatra` keeps the data in PostgreSQL 16 or newer instead of the built-in database. The PostgreSQL database must have the encoding UTF8, as new ones usually do. The disk under it must be encrypted, because Obhijatra does not encrypt a PostgreSQL database.

- **Capital letters.** Searches ignore capitals. For letters other than A to Z that depends on the database: its encoding has to be UTF-8 and its locale one that knows them, such as `C.UTF-8` or `en_US.UTF-8`. With the locale `C`, a search for `élodie` does not find `Élodie`. `createdb --encoding=UTF8 --locale=C.UTF-8 --template=template0 obhijatra` makes a suitable one. The built-in database knows the letters of every language.
- **Number of connections.** The server opens at most 18, and fewer on a computer with one, two or three processors. If PostgreSQL allows fewer, the log shows `SQLSTATE 53300` (too many connections); then set a lower number, 3 or more, with `--database-connections`. Requests that do not get a connection at once wait for one, 30 seconds at most.
- **A lost connection.** Changes are made one at a time. If this program loses its power or its network in the middle of one, PostgreSQL ends that change after at most a minute, and only then can the next one start. Until then `serve` waits, also when it starts, and the log says `changes to the database wait for one that has not ended`, with the number (`pid`), program and address of the connection they wait for. A change that waits longer than 30 seconds is refused as busy and can be tried again; a start gives up after two minutes.
- **Dead connections.** When a firewall forgets the connections, or the database moves to another computer, they look open but nothing arrives any more. The server asks a connection that was not used for a second whether it still works, and replaces it when there is no answer within 5 seconds. Whoever gets a dead one that was in use a moment before is refused as busy after 30 seconds, and can try again. A new connection gets 10 seconds; `serve` also gives up after that when the database does not answer at all. A page or change that was in the middle at that moment fails after about a minute, and the visitor has to load it again. Until then it keeps its connection. The others go on with new ones, but if such pages have all the connections, which is likely when there are only a few (`--database-connections`), everyone else is refused as busy for that minute. The minute is for a server on Linux; on Windows and macOS the system decides, and it can take many minutes unless the visitor leaves. When changes wait for a dead connection, the log says `this program's own connection to the database seems not to answer`. If it says `this server could not find out for what` instead, no connection for reading was free and answered in time: either they are all in use, or they are dead too.
- **Your own limits.** The server sets `idle_in_transaction_session_timeout`, `lock_timeout` and the `tcp_keepalives` settings itself, after connecting, so that a pooler such as PgBouncer can stand in between. A value in the address wins, for example `?idle_in_transaction_session_timeout=20s`; a pooler may refuse such an address. `?connect_timeout=30` gives a new connection 30 seconds instead of 10. If the address names several computers, each gets that time. The minute after which the server gives up a dead connection that was in use is fixed.

## Someone is locked out

Ten wrong passwords in a row lock an account for 15 minutes, and every five more do so again. From the network they came from, the wait grows to 30 minutes and then an hour, at most. That also meets the person who knows the password, if someone else in the same office or on the same mobile network types wrong ones. Signing in from another network helps then, and a new password ends every wait.

Someone who manages people or the project's team, and may see everything that this person may, can make a link for a new password on the website. When nobody can, for example because the only owner forgot the password, run this on the server itself, with the same `--data`, `--keys` and `--database` as `serve`:

```bash
go run ./cmd/obhijatra reset-link rina@example.org
```

It prints a link that works once and writes an entry in the audit log. If it says that there is no data, or that nobody has this address, it looked in another place than the server does: use the same options, and for a service also the same `OBHIJATRA_…` settings and folder.

Whoever uses an authenticator app is still asked for a code, or for one of their recovery codes. If the phone and the codes are both lost, a colleague who manages people and holds all the same rights can switch the app off on the website. For an only owner there is no such colleague. Then use `reset-link --without-second-step rina@example.org`, which also switches the app off and writes that in the audit log.

Give a second person the owner role, so that you rarely need this.

## Tests

```bash
go vet ./... && go test ./...
OBHIJATRA_TEST_POSTGRES='postgres://user:password@127.0.0.1:5432/postgres' go test ./...   # also on PostgreSQL
go test ./internal/httpapi -run TestTypeScript -update                                     # after changing API types
go test ./internal/crypto -run Vectors -update                                             # new test vectors
```

Some tests go through every route by themselves. A new route fails them until it has what it needs:

- in `internal/httpapi/access_test.go`, a place in a list if it is public, needs no capability, or asks for the password again;
- if it changes something, a request that works in `internal/httpapi/examples_test.go`. The tests hold that request back while its rights end, and see that nothing is saved;
- if it changes something, an entry in the audit log.

A code in an answer needs a text in `strings/errors.*.json`, and an action in the audit log needs one in `strings/people.*.json`, both as `web/scripts/check-strings.mjs` finds them in the code and as these tests meet them.
