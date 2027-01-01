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

The program makes a key file on first start (`obhijatra/keys.json` in your configuration folder). **Without it the data cannot be read by anyone.** Keep a copy somewhere safe, apart from the data, or set up [backups](#backups): they hold a copy, locked with your code.

There has been no release yet. Until the first one, a newer version can need an empty database, and it does not say so. From the first release on, `serve` copies the database into the folder for backups before a new version changes it; see [below](#before-an-update).

## Installing it for good

`serve` runs in the window in which it was typed. To have a server that starts with the computer, let the program install itself. Two guides explain every step with pictures: [for a small office](../docs/guides/small-office.md), and [for a rented computer on the internet](../docs/guides/rented-server.md). In short:

1. Fetch the file for your computer from the [releases](https://github.com/obhijatra/obhijatra/releases).
2. On Linux and macOS, open a terminal in the folder with the file and type this, with the name of your file:

   ```bash
   chmod +x obhijatra-1.0.0-linux-amd64
   sudo ./obhijatra-1.0.0-linux-amd64 install
   ```

   macOS stops it the first time, because Apple does not know the program: open System Settings, Privacy & Security, press *Open Anyway* ([Apple explains it](https://support.apple.com/en-us/102445)), and type the last line again.
3. On Windows, click on the file twice. Windows warns, because Microsoft does not know the program: press *More info*, then *Run anyway*.

(How macOS and Windows word these warnings was not tried yet.) From then on the command is just `obhijatra`. On Linux and macOS put `sudo` in front of the commands below; on Windows type them in a window that was opened as administrator.

`install` asks who will use the server and where the backups go, and explains each choice. With options it asks nothing: `install --office 192.168.1.10 --backups /mnt/backup/obhijatra`. Every option of `serve` works here and is kept, so commands such as `obhijatra backup` and `obhijatra status` need none of them afterwards. To change one, run `obhijatra install` with the new value; an option without a value (`--office=`) is taken back. Whoever chooses another way to encrypt does not have to take the old one back.

`--data` with another folder does not move the data. Stop the server, copy the folder with everything in it so that its owner stays the same (`sudo cp -a`), and then run `install --data` with the new place. If nothing is there, `install` refuses, because the server would start empty. For another PostgreSQL database, [put a backup into it](#putting-a-backup-back) first.

| | Linux with systemd | Windows | macOS |
|---|---|---|---|
| Program | `/usr/local/bin/obhijatra` | `C:\Program Files\Obhijatra` | `/usr/local/bin/obhijatra` |
| Data, key file, backups | `/var/lib/obhijatra` | `C:\ProgramData\Obhijatra` | `/Library/Application Support/Obhijatra` |
| Options | `/etc/obhijatra/settings.env` | `settings.env` in the same folder | `settings.env` in the same folder |
| Log | `journalctl -u obhijatra` | `log\obhijatra.log` in the same folder | `log/obhijatra.log` in the same folder |
| Runs as | a user `obhijatra` of its own | the account of this service, `NT SERVICE\Obhijatra` | the person who installed it |

| Command | What it does |
|---|---|
| `obhijatra status` | says whether the server answers, how much room there is and when the last backup was made. It ends with an error if the server does not answer, takes in nothing more because the disk is too full, has a certificate for another address than its own, or has records or answers from live sessions and no good backup, so other programs can watch it. With `--answering` only the first counts |
| `obhijatra stop`, `start` | stop or start it. `start` waits until the server answers, and otherwise says why it does not |
| `obhijatra update` | fetches the newest version and installs it (see below) |
| `obhijatra go-back` | returns to the version before |
| `obhijatra uninstall` | takes the program away. The data, the key file, the backups and the options stay |

**Updating.** `obhijatra update` fetches the newest release from GitHub, compares its size and checksum with the list of that release, says what is new and asks. The server never looks for updates by itself. Without internet, bring the new program on a memory stick and run its `install`. Then the server stops, the database is copied (see [below](#before-an-update)), and the new version starts. If it does not start, the program, the options and the database go back to how they were, and the old version runs again. If the new version had changed the database already, everyone then has to sign in again. If the connection to the server breaks meanwhile, or somebody closes the window, it goes on to the end. If the power fails, type the same command again.

There is one exception. If the new version has changed the tables in **PostgreSQL** and then does not start, the old one cannot use them, and the server may not empty a database that it did not make. It then stays off and says so: make a new, empty database and run `obhijatra go-back --database` with its address.

**Going back.** `obhijatra go-back` also works days later, for one version. If the newer one has changed the tables, the database is put back as it was before the update; the command counts the records and the live sessions since then, makes one more backup and asks first. Phones send again the records that they still have; what was answered in a live session is then only in that backup. With PostgreSQL it needs a new, empty database for that (`--database`), and leaves the present one as it is. Both then share one folder with photos and other files. So if you return to the present one later, everything is there except the files that were deleted meanwhile: by people, or by the server because nothing in the new database had needed them for a day.

**If the program itself is gone or damaged**, for example because a virus scanner took it away, download it again and run its `install`. The data and the options stay. If only an older version works on this computer, run the `install` of that one: it looks first whether it can use the data, and otherwise says how the database goes back to how it was before the update.

`OBHIJATRA_RELEASES` names another place for releases, for an organisation that keeps copies of its own: a folder on a web server with https, with `release.json` and the programs.

## In a container

[`container/compose.yaml`](container/compose.yaml) runs the server with Docker or Podman. The image holds this program and nothing else. Before the first start, make the folder for backups and give it to the user of the container: `mkdir backups && sudo chown 10001:10001 backups`. On Red Hat, Rocky, Alma and Fedora, also change the one path that the file names for them. The set-up code is in the log (`docker compose logs`). Commands go like this: `docker compose exec obhijatra /obhijatra status`.

To update, write the new version into the file `.env` (`OBHIJATRA_VERSION=1.1.0`) and run `docker compose up -d`. The server copies the database first, as it does everywhere. `update` and `go-back` are not for containers. To go back, stop the server with the new version, write the old one into `.env`, and put the copy back:

```bash
docker compose down
docker compose run --rm obhijatra restore --replace /backups/obhijatra-…-before-update.zip
docker compose up -d
```

To make an image yourself: `tools/ci/image.sh folder amd64=./obhijatra`, then `docker build --build-arg TARGETARCH=amd64 folder`.

## Who can connect

Without options the server answers only on the computer it runs on. It refuses to serve other computers without encryption, because anyone on the same network could then read passwords and answers. There are four ways to encrypt, and one to go without.

| Situation | Start with |
|---|---|
| A server on the internet with its own domain name | `--domain survey.example.org`: gets a free certificate and renews it. The name has to lead to this computer, and its ports 80 and 443 have to be open from the internet |
| A web server such as nginx, Caddy or HAProxy in front | `--behind-proxy --url https://survey.example.org`: that server encrypts, and tells this one who the visitor is (see below) |
| An office without internet | `--office 192.168.1.10`: makes a certificate that people install once on their phones and computers. The Android app needs none on the phone |
| A certificate of your own | `--listen 0.0.0.0:443 --tls-cert server.crt --tls-key server.key --url https://survey.example.org`. Keep the two files in a folder such as `/etc/obhijatra-certificate`, where the server's user can read them |
| A closed test network | `--listen 0.0.0.0:8080 --insecure-http`: nothing is encrypted, and the Android app refuses to connect |

A *certificate* is a small file that proves to a browser that it talks to the right server.

**In an office without internet** nobody from outside can vouch for the server, so it does that itself. `--office` takes the address of this computer in the office's network, and names if it has any (`--office 192.168.1.10,survey.lan`). The server then makes an authority of its own and shows a page at `http://192.168.1.10` from which people install its certificate, once on each phone and computer. That page is the only thing that is not encrypted. It explains the steps for the device that opened it, and where the device shows the certificate's *fingerprint*, a short form of it. Compare that with the one that `obhijatra status` prints, or with the notice that can be printed on the website under *Server*: somebody in the same network could show a page of their own. From then on the website is at `https://192.168.1.10`.

- The address must stay the same. Give the computer a fixed one in the router. If it has another one, `obhijatra status`, the log and the page say so.
- Names have to end in `.lan`, `.local`, `.internal` or `.home.arpa`, which exist only inside networks. The authority is believed for these and for addresses of private networks, and cannot vouch for any website on the internet. The key that could do more is thrown away as soon as the certificate is made.
- It lasts 20 years. It is kept with the data and is in every backup, so a server that was put back on another computer is known to the phones, as long as it gets the same address.
- `--office-page :8080` shows the page on another port, and `--office-page off` turns it off when every device knows the server.

An office that has a domain name of its own can spare people the installing: on a computer with internet, get a certificate for a name such as `survey.example.org` with any program that can prove the name through a DNS record, copy the two files to the server (`--tls-cert`, `--tls-key`), and let the router answer the server's address for that name. The server notices within a minute when the files are replaced by newer ones. The overview of the website warns before the certificate ends.

**The Android app** reaches a server that has a domain name, with `--domain` or with a certificate for that name, and one with `--office`. For the second nobody installs anything on the phone: the server names its authority in what it says about itself, signed with the key that the square code or the 12 characters stand for. The app does not accept certificates that somebody has installed on the phone, so a certificate of your own (`--tls-cert`) must come from an authority that Android knows by itself.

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

**Live sessions.** At most 2,000 people can be in one session (`--live-people`). Each of them keeps one connection open while the page is on view, and a quarter of all connections may come from one address. If everybody in the room uses the same Wi-Fi, a server on the internet sees them all as one address (one in the same network does not: there each phone has an address of its own): for more than about 1,000 people behind one, raise `--max-connections` to four times their number, for example `--max-connections 8192` for 2,000. When that Wi-Fi fails for a moment, everybody comes back at once, while the server still counts the old connections; each phone that is back ends its own old one, so that there is room for the next (behind a proxy the proxy decides). Phones that do not come back count for up to 40 seconds more (on Linux; elsewhere the system decides). A phone that gets no connection tries again every few seconds by itself, and the log says when somebody was turned away.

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

## E-mail

The server sends links for a password, and word that a password was changed, if somebody has named a mail server under *Settings* on the website. Only somebody with every right on the server, such as an owner, can do that, and they alone can change the address of the server there, for whoever chooses one of the two could read the links. There is no option for it on the command line, and nothing needs it. [Why it is as it is](../docs/decisions/0020-e-mail.md).

- **Encryption** is TLS from the first byte, mostly on port 465, or STARTTLS, mostly on port 587. The certificate of the mail server has to be valid for its name; the server trusts the authorities that its computer trusts. If your organisation gives out its own certificates, add its authority to the list of that computer. Without encryption it talks only to a mail program on the same computer, at `127.0.0.1` or `::1`, and without a user name.
- **The server must know its own address** for links: `--domain`, `--url` or the settings. Until then it sends only trial messages.
- **The password** of the mail server is in the database, encrypted with the key file, and nobody can read it on the website. Backups hold it in the same way, so it is of use only to whoever has the key file as well, or the code that opens the one in the backup. With another name for the mail server it has to be typed again.
- **Messages that nobody waits for** (forgotten and changed passwords) are only in the memory of the program until they are sent, for ten minutes at most, and are lost when it stops. The log says `a message was not sent` and why, without naming the person, or `too many messages wait for the mail server`.
- **In a container** the program needs the list of authorities from the computer around it, also in an office. [`container/compose.yaml`](container/compose.yaml) hands it in; do not leave those five lines out. Without them the server trusts no mail server.

## Forms by link

Whoever looks after links in a project can give out a link or a QR code with which people without an account answer a form. Nothing has to be set up on the server for that. Two things to know:

- **Each network address may send only so many records in an hour**, which the link sets. Behind a proxy the server sees the address of the visitor only with the lines [above](#who-can-connect); without them everybody shares one limit.
- **Another website may show a form in a frame.** Pages below `/f/` and `/live/` allow that, all others refuse it. A proxy that adds `X-Frame-Options` or its own `frame-ancestors` takes that away.

What a page and the server say to each other is in [`contracts/public-v1.md`](../contracts/public-v1.md), and what such links cannot do in [the list of limits](../docs/security/limits.md).

## Other survey apps

ODK Collect and other apps that speak [OpenRosa](https://docs.getodk.org/openrosa/), a public protocol for survey apps, can fetch forms and send records too. What the server offers them is in [`contracts/openrosa-v1.md`](../contracts/openrosa-v1.md), and what is weaker than with our own app is in [the list of limits](../docs/security/limits.md). Read that first.

Nobody gets in that way until an administrator allows it on the website: Settings, "Other apps and programs". Every address below `/openrosa` answers `404` until then, and again when it is switched off.

After that, whoever looks after the devices of a project connects a phone for one person of its team, under Devices, "Other survey apps". The server makes a user name and a password and shows them once, with a code that ODK Collect can scan. In other apps, type:

| Setting | What to enter |
|---|---|
| Server address | `https://survey.example.org/openrosa`, without a slash at the end |
| User name, password | As the server showed them. A lost password cannot be shown again: end that access and make a new one |

The phone then gets the open forms of that project which the person may fill in, with the rows of shared lists that the person gets. It can neither read records nor open the website. End the access when a phone is lost; from that moment it gets nothing more, and a record that is on its way is refused.

- **A form whose records are end-to-end encrypted** is not in the list of these apps, because they could not seal the answers. What a phone still has from before is taken and put aside until somebody at the office has looked at it.
- **Files.** A request should be at most 10 MB, and the apps divide larger records by themselves. One file may be as large as the settings allow. These apps also send files that no answer names any more; the page of the record lists them.
- **A form that was made for another server** can name that server, or hold a key of its own. The apps get it without that part, so their records come here and are readable.
- **Too many wrong passwords** from one network: the server answers wrong ones with `429` for a while. Phones with the right password go on.
- **Behind a proxy**, the lines [above](#who-can-connect) are enough. The app sends its password only to the name that it was set up with, so the proxy has to pass on the `Host` that the visitor used. If it does not listen on port 443, name the whole address with `--url`. It must leave `Authorization` and `WWW-Authenticate` as they are, and the address of each request too: the password is proved together with it. A proxy that asks for a password of its own shuts these apps out.
- **`--insecure-http`:** the password does not cross the network then, because only Digest is offered, but every form and every answer does, for anyone to read and to change.

## Backups

A backup is one encrypted file with everything: records, photos and other files, forms, people, settings, certificates and the key file. The server makes it while people go on working, reads it back from start to end, and puts the rows into a new database once to see that this works. What the file looks like inside is in [`contracts/backup-v1.md`](../contracts/backup-v1.md).

**Set it up once**, on the website under *Server*, *Set up backups*. The server makes a code of 24 letters and digits and shows it once. Write it down, on paper and in two places, never together with the backups. From then on the server makes a backup every night at 02:00 and keeps the newest 7; the time, the days and the number can be changed there. The overview warns whoever looks after the backups when nobody has set them up, when the last one failed, and when the last good one is too old. It does not notice when somebody deletes the files.

Without the website, with the same `--data`, `--keys` and `--database` as `serve`, also while it runs:

```bash
obhijatra backup --new-code   # makes a code, shows it, and makes a first backup
obhijatra backup              # makes one more now
```

In place of a code an organisation can use a key of its own: `obhijatra backup --lock-to age1pq1…`, with the public half that `age-keygen -pq` prints ([age](https://age-encryption.org), a free program, version 1.3.0 or newer). The server never sees the secret half. Give the public half to nobody else: whoever has it could make a file that opens with your key and looks like a backup.

**Where they are.** In the folder `obhijatra-backups` next to the data folder, unless you name another one with `--backups` (or `OBHIJATRA_BACKUPS`). A disk of its own is best: a backup on the disk that breaks is lost with it. And keep one in another building; the website has a button to download it. The file can go on any stick or into any cloud store, because nobody can read it without the code.

If the backups are on another disk than the data, the server remembers which one that was. If that disk is not connected, none is made, and the website says so: the server does not write them onto the disk that shows in its place. A new disk that is connected in the same place is as good, also when it is empty. If you want the backups on the disk of the computer from now on, name another folder with `--backups`. A stick that is formatted as FAT32 takes no file larger than 4 GB; exFAT and newer formats do.

**What opens a backup:** the code (or your own key) that was chosen when it was made, or a copy of the server's key file. If all of them are gone, nobody can open it. Keep the copy of the key file apart from the backups, like the code.

Make a new code when somebody who knows the old one leaves. If they may have had a backup as well, the new code does not shut them out: both together hold the key file, which opens later backups too. Then see that they cannot reach any later file.

**Which ones are deleted.** Only those that the server made by itself, when there are more than you want to keep, and the oldest of those from before an update, of which 3 stay. Those that somebody asked for stay until somebody deletes them. While photos or other files are missing or damaged on the server nothing is deleted, because an older backup may still have them.

Two servers can use one folder, for example the old one and one that was put back on a second computer. Each has a mark of its own in its data folder (`backup-mark`), writes it into its backups, and deletes only those. A copy of the whole data folder has the same mark until you run `obhijatra after-restore`, as below; backups from before that stay until somebody deletes them.

A backup needs about as much room as all files together and a third of the database, or as much as the whole database if many forms are end-to-end encrypted. If there is too little, the server first deletes what is more than you want to keep; if that is not enough, none is made, and the website says so.

**What is not in it:** start options, and a certificate of your own (`--tls-cert`, `--tls-key`). Certificates that the server fetched itself are.

## Putting a backup back

On the server itself, not on the website. Try it once before you need it; this changes nothing:

```bash
obhijatra restore --try /path/to/obhijatra-2026-12-27-0200.zip
```

For a file in the folder for backups the name alone is enough.

To put it back on a new computer, [install](#installing-it-for-good) the same or a newer version of Obhijatra there first, and then:

```bash
sudo obhijatra stop
sudo obhijatra restore --replace /path/to/obhijatra-2026-12-27-0200.zip
sudo obhijatra start
```

`--replace` is needed because installing has made a new, empty server; that one is moved aside. If you do without installing, run `obhijatra restore` before the first `serve`, with the same `--data` and `--keys` and without `--replace`.

It asks for the code, unless the key file of this very server is there and opens it. The question names the day and the time at which that code was made, by the clock of this computer. To see that the code on your paper is right, add `--with-code`. With your own key, add `--secret-key` and the file that holds it. The data and the key file go to the places that `--data` and `--keys` name, as with `serve`.

If a server's data is there already, stop `serve` and add `--replace`. What was there is moved into a folder `before-restore-…` inside the data folder, and nothing is deleted. The restored data takes its place only when all of it has been read and checked, and if something goes wrong then, everything is moved back. If the power goes at that moment, `serve` refuses to start and says what to do: run the same `restore` again, or bring back what was there before with `obhijatra restore --undo`. Until one of the two is done, `install`, `update` and `go-back` refuse too.

With PostgreSQL, make a new, empty database and name it with `--database`; the old one stays as it is. If there is a data folder already, `--replace` is needed too, because the files are in it. If the backup has the same key file as the server, they stay there, and those of the backup join them. With another key file they are moved into `before-restore-…`, and the key file that opens them is kept beside the new one. A backup from the built-in database can be put into PostgreSQL and the other way round.

```bash
createdb --host=host --username=user --encoding=UTF8 --locale=C.UTF-8 --template=template0 obhijatra2
obhijatra restore --replace --database postgres://user:password@host:5432/obhijatra2 obhijatra-2026-12-27-0200.zip
```

From then on start `serve` with this new `--database`, also where it is set as `OBHIJATRA_DATABASE`. If the server is installed, run `sudo obhijatra install --database` with the new address in place of `obhijatra start`, because `start` uses the options that are kept.

`backup` and `restore` may be typed as administrator (`sudo`): they read what only an administrator can read, and then go on as the user that the data belongs to, so that `serve` can use what they write. If you did not name the key file, it is the one of that user. `serve` does the same after it has opened its ports. Data that belongs to an administrator stays the administrator's. On a new computer there may be no data folder yet; then the owner of the folder that it comes into counts. If that is the administrator, and `serve` runs as another user, give the data folder and the key file to that user; the command says how. A key file that you did not name is then in the administrator's own folder, where no other user can open it: move it first, and start `serve` with its new place as `--keys`.

**What happens afterwards.** A server that was put back knows nothing of what happened after the backup was made. Phones and browsers do: they have fetched changes that are gone, and have receipts for records that are gone. So `restore` makes every phone and browser fetch everything again when it is next in contact, and send once more the records it still has. By default that is what was sent in the last 30 days; each form has its own number. What was answered in live sessions since then does not come again. The rows of shared lists get version numbers that no device has seen. Everyone has to sign in again, and unused links and device codes are cancelled. Links with which others read results of live sessions end, because a host may have ended one after the backup; hosts can make new ones. Webhooks are stopped, and what they have to say waits until a person has looked at each and lets it go on. The next backups open with the code that counted when the backup was made. A newer code does not count any more; if there was one, make a new one.

The rest is for you, and the command prints it as a list: people who were switched off, roles that were taken away, and devices that were disconnected after the backup was made are as they were before. So are live sessions: one that ended after the backup is open again, and without a planned end its names and answers stay for good if nobody ends it once more; texts that were put aside or deleted can be seen again, deleted names and sessions are back, and a changed passcode is the old one. A phone that was connected after the backup is not known any more and needs a new device code. So does every phone and browser if the server's signing key was changed after the backup was made. A backup from during such a change, made before every phone had heard of the new key, is no problem: each phone shows the server which key it knows. Only do not change the key again, and do not connect such a phone with a new device code, before it has been in contact; what waits on it would arrive without the phone learning of it.

Phones with other survey apps do not notice anything. An access that was ended after the backup was made is open again, and one that was made after it does not exist. These apps also do not send again what they have sent once: look for those records on the phones, if the apps still have them.

Links to forms are as they were too: one that was ended since is open again, and one with a limit, or for one answer per person, has forgotten the answers that came after the backup.

Never let two servers run on the same data at the same time.

### Before an update

When a new version of Obhijatra has to change the database, `serve` first copies it into the folder for backups, as `obhijatra-…-before-update.zip`. This works without a code too: the key file of the server opens it. It holds the database and not the photos and other files, because an update does not touch those. If the copy fails, nothing is changed and `serve` says why. If there is no room for it, name another folder with `--backups`. Only if you have a backup of your own, do it once without the copy: `obhijatra update --update-without-backup` for a server that is installed, otherwise `serve --update-without-backup`. There is then no way back.

The new version changes all of the database or nothing. If that fails, the version before still works with the data.

To go back to the version before, use `obhijatra go-back` if the program was [installed](#installing-it-for-good). Otherwise stop `serve`, take the program of that version, and put the copy back over the same data folder: `obhijatra restore --replace obhijatra-…-before-update.zip`. What came in after the update is then gone from the server; phones send again what they still have, as described above.

**Data that came back in another way**, for example with a copy of the whole disk or with `pg_restore`: run `obhijatra after-restore` once, with the same options, before you start `serve`. It does the same with the devices and the webhooks.

If you forget the command, the server does the same by itself when the first phone or browser comes with something that the server does not know. It then writes `put back from a backup` in its log and makes an entry in the audit log. Until then a phone can miss changes, so do not wait for that.

## The server's signing key

The server signs what it sends to phones and browsers, so that nobody can pass for it. The *fingerprint* is the short form of that key; people compare its first 12 characters when they type a device code by hand.

To change the key, run this on the server itself, also while `serve` is running, with the same `--data`, `--keys` and `--database`:

```bash
obhijatra change-signing-key
```

Phones and browsers learn of the new key by themselves, each when it is next in contact, and nobody has to do anything on them. The server keeps an old key for as long as some device has not heard of the new one. Device codes that were not used yet stop working, because the link holds the old fingerprint; the command names the people who need a new one. Make a new backup afterwards, since an older one has only the old key.

If someone else may have the key, for example after a break-in, use `change-signing-key --stolen`. The old key then counts for nothing from that moment, and every phone and browser has to be connected again with a new code. What people have finished stays on their devices and is sent after that. The Android app cannot tell your new key from that of somebody else who pretends to be your server. So on a phone that has joined before, it asks the first person who enters a new code whether the office really has a new key. Tell people in person or by telephone that it has; they are told not to trust a message that came with the code. A phone that was away during an ordinary change of the key asks the same.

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

## Other programs

**Keys.** Somebody with the right "Make keys for other programs" makes a key on their own account. A program sends it with each request (`Authorization: Bearer obk_…`). [`docs/api.md`](../docs/api.md) shows how to begin, with examples, and the server describes every request that a program can make at `/api/v1/openapi.json`, in the format OpenAPI 3.1 that many programs read.

**Webhooks.** A project can tell another program when a record comes in, changes, is reviewed or is deleted. What arrives there, and how that program checks that it is real, is in [`contracts/webhooks-v1.md`](../contracts/webhooks-v1.md). The server sends the messages itself while `serve` runs. It needs a way out to the internet for that, over port 443 or the one in the address, and it never uses a proxy. In a container it also needs the list of certificate authorities, which [`compose.yaml`](container/compose.yaml) hands in from the computer around it; without it, every message to an `https://` address fails, and the website says why. If the other side cannot be reached, messages wait and are sent later; after ten failures in a row the webhook stops until somebody lets it go on.

Messages go to `https://` addresses on the internet only. For a program on a computer inside your own network, an administrator names that computer in the settings, under "Other apps and programs": a name, an address, or a range such as `192.168.1.0/24`.

## Someone is locked out

Ten wrong passwords in a row lock an account for 15 minutes, and every five more do so again. From the network they came from, the wait grows to 30 minutes and then an hour, at most. That also meets the person who knows the password, if someone else in the same office or on the same mobile network types wrong ones. Signing in from another network helps then, and a new password ends every wait.

Someone who manages people or the project's team, and may see everything that this person may, can make a link for a new password on the website. If the server sends [e-mail](#e-mail), the person can also ask for one where they sign in. When nobody can help, for example because the only owner forgot the password, run this on the server itself, with the same `--data`, `--keys` and `--database` as `serve`:

```bash
obhijatra reset-link rina@example.org
```

It prints a link that works once and writes an entry in the audit log. If it says that there is no data, or that nobody has this address, it looked in another place than the server does: use the same options, and for a service also the same `OBHIJATRA_…` settings and folder.

Whoever uses an authenticator app is still asked for a code, or for one of their recovery codes. If the phone and the codes are both lost, a colleague who manages people and holds all the same rights can switch the app off on the website. For an only owner there is no such colleague. Then use `reset-link --without-second-step rina@example.org`, which also switches the app off and writes that in the audit log.

Give a second person the owner role, so that you rarely need this. You can do that here too:

```bash
obhijatra add-person --name "Karim Ali" --role owner karim@example.org
```

It adds the person, or gives the role to whoever has this address already, and prints a link with which they choose a password. `obhijatra add-person -h` names the other roles for the whole server. Roles in a project are given on the website. The audit log says that it was done on the server itself.

## Tests

```bash
go vet ./... && go test ./...
OBHIJATRA_TEST_POSTGRES='postgres://user:password@127.0.0.1:5432/postgres' go test ./...   # also on PostgreSQL
go test ./internal/httpapi -run TestTypeScript -update                                     # after changing API types
go test ./internal/httpapi -run TestOpenAPI -update                                        # after changing what other programs can use
go test ./internal/crypto -run Vectors -update                                             # new test vectors
go test ./internal/mail -run TestWords -update                                             # after changing strings/email.*.json
```

Some tests go through every route by themselves. A new route fails them until it has what it needs:

- in `internal/httpapi/access_test.go`, a place in a list if it is public, needs no capability, or asks for the password again;
- if it changes something, a request that works in `internal/httpapi/examples_test.go`. The tests hold that request back while its rights end, and see that nothing is saved;
- if it changes something, an entry in the audit log.

A code in an answer needs a text in `strings/errors.*.json`, and an action in the audit log needs one in `strings/people.*.json`, both as `web/scripts/check-strings.mjs` finds them in the code and as these tests meet them.
