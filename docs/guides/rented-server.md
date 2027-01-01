<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# A server on the internet, step by step

For teams whose phones are far away from any office, or who have several offices. You rent a computer that somebody else keeps switched on. You type about ten commands, which you can copy from here; plan an hour and a half.

> **There is no release yet**, so step 5 has nothing to fetch. And nobody from outside has checked yet how safe Obhijatra is: do not use it for real answers of real people before that is done. [What it does not protect against](../security/limits.md)

![A rented server on the internet with a name of its own. Phones and laptops reach it from everywhere, and backups are copied to a computer in the office.](pictures/rented.svg)

Is this the right one for you? Whoever rents out the computer could, with effort, read what is on it. If your data must not leave your country or your building, take [a server in your office](small-office.md).

## What you need

| | |
|---|---|
| **A rented server** | Often called "VPS" or "virtual server". With **Ubuntu 24.04** or Debian 13, 1 processor and 2 GB of memory to begin with, and enough disk for your photos: 1,000 photos take 1 to 3 GB. Choose a place near your phones, and in a country whose laws suit you. |
| **A name** | Such as `survey.example.org`. If your organisation has a website already, whoever looks after it can make such a name for nothing. |
| **Phones, and a computer to work on** | With a browser that is not too old: [which ones](browsers.md). |
| **A second place for backups** | Your office computer is enough. |

## 1. Rent the server

When you order it, choose the system (Ubuntu 24.04) and a long password, or better a key if you know how to use one. Afterwards you are told its address, such as `203.0.113.7`. Write it down.

If the company offers to encrypt the disk, choose that.

## 2. Let the name lead to it

Where the name was bought, open its settings, often called "DNS". Add an entry:

| Type | Name | Value |
|---|---|---|
| A | `survey` | the address of the server, such as `203.0.113.7` |

It can take an hour until everybody knows the name. You can go on in the meantime.

## 3. Open a connection to the server

On your own computer, open a window for commands (**Terminal**, on Windows and on a Mac) and type this, with the address of your server:

```bash
ssh root@203.0.113.7
```

Type `yes` when it asks whether you trust it, then the password. Some companies give another name than `root`; it stands beside the address. Everything that you type from now on happens on the server.

## 4. Make it safe

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y unattended-upgrades ufw
sudo dpkg-reconfigure -f noninteractive unattended-upgrades
sudo ufw allow OpenSSH
sudo ufw allow 80,443/tcp
sudo ufw enable
```

The first lines install all updates, and see to it that later ones come by themselves. The others close every door of the server but three: the one that you came through, and two for the website. The last one asks whether it may break your connection. Type `y`; it does not, because the first door stays open.

Many companies have a second wall of their own, called "firewall" or "security group", on their website. Open the ports 22, 80 and 443 there too.

## 5. Get the program and install it

Look on the [page of the newest release](https://github.com/obhijatra/obhijatra/releases/latest) for the number of the version, and type it in place of `0.1.0`:

```bash
curl -fLO https://github.com/obhijatra/obhijatra/releases/download/server-v0.1.0/obhijatra-0.1.0-linux-amd64
curl -fLO https://github.com/obhijatra/obhijatra/releases/download/server-v0.1.0/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
```

The last line must say `OK`. If it does not, stop: the file is damaged or false. Then:

```bash
chmod +x obhijatra-0.1.0-linux-amd64
sudo ./obhijatra-0.1.0-linux-amd64 install
```

It asks who will use the server. Type `3`, then your name (`survey.example.org`), and press the Enter key for the folder of the backups. At the end it shows the address and a code:

```text
  Address:      https://survey.example.org
  Set-up code:  JR8GF-73QTN
```

## 6. Set it up

1. Open the address in your browser **at once**: until somebody has used the code, the server has no owner. The first time, it can take a minute, because the server gets its certificate then. It renews it by itself.
2. Type the set-up code, the name of your organisation, your own name and e-mail address, and a long password. Press **Set up the server**.
3. Press the three dots at the bottom left, then **My account**, and there **Add a second step**. From then on signing in also needs a code from your phone. Everybody in the world can reach this server, so a password alone is not enough for its owner. You can demand the same of everybody under **Settings**.

![The page "Set up this server" with fields for the set-up code, the name of the organisation, your name, your e-mail address and a password](pictures/set-up.png)

## 7. Set up the backups now

Do step 6 of the [guide for an office](small-office.md#6-set-up-the-backups-now): **Server**, **Set up backups**, **Make the code**, and write the code on paper.

These backups are on the rented computer itself. If the company closes, or somebody gets into your account there, they are gone together with the data. So once a week, open **Server**, then **See the backups**, and download the newest one to your office computer. It is encrypted; only your code opens it.

## 8. Connect the phones

Make a project, add a form and people, then open **Devices** and **Connect devices**, as in [step 8 of the other guide](small-office.md#8-connect-the-first-phone). Phones need no certificate here. They work without internet and send whenever they have some.

## E-mail, if you want it

The server can send invitations and links for forgotten passwords by e-mail. It works without, too. Follow [the three steps in the other guide](small-office.md#e-mail-if-you-want-it).

If the trial message fails because the mail server takes too long, the company that rents out the computer may have closed the ports for e-mail. Some do that with every new server ([one example](https://docs.digitalocean.com/support/why-is-smtp-blocked/), read on 1 January 2027). Ask it to open port 465 or 587, or whether it offers another way.

## From now on

- **Once a week** look at the overview on the website. It says when something needs you.
- **For a new version**, connect as in step 3 and type `sudo obhijatra update`. It makes a copy first, and goes back by itself if the new version does not start.
- **Once a month** type `sudo apt update && sudo apt upgrade -y`, and then `sudo reboot`. The server starts again by itself.
- **Try once** whether a backup can be put back: `sudo obhijatra restore --try obhijatra-2027-03-05-0200.zip`, with the name of one of your files. The page **Backups** on the website shows them. This changes nothing.

## When something is wrong

| What you see | What to do |
|---|---|
| The browser says that it cannot find the server | The name does not lead there yet. Wait an hour, then compare the entry from step 2 with the address of the server. |
| The browser waits and then gives up | A door is closed: ports 80 and 443, in step 4 and on the website of the company. |
| The browser warns that the connection is not safe | The server has no certificate yet. It needs port 80 or 443 open from everywhere, and the name has to lead to it. `sudo obhijatra status` says what went wrong last. |
| Anything else | Type `sudo obhijatra status`: it says what is wrong. |
| The server is lost | Rent another one and do steps 1 to 5. Copy a backup from your office to it with `scp` and its name, stop the server with `sudo obhijatra stop`, and put it back with `sudo obhijatra restore --replace` and the name. It asks for the code on your paper. |

## When it grows

The built-in database is enough for [far more records than most organisations ever collect](../measurements.md). For several hundred people at work at the same time, use [PostgreSQL](../../server/README.md#with-postgresql), a larger database program.

---

What was tried and what was not: installing with a domain is tested as far as that goes without a real domain; nobody has followed this guide on a rented server yet. The commands for Ubuntu come from its documentation.
