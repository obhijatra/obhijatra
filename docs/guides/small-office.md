<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# A server in your office, step by step

For an office that wants to keep its data in its own room. You need no internet for it, and you need not have done anything like it before. Plan an hour for the server, and five minutes for each phone.

> **There is no release yet**, so step 3 has nothing to fetch. And nobody from outside has checked yet how safe Obhijatra is: do not use it for real answers of real people before that is done. [What it does not protect against](../security/limits.md)

![The server is a small computer in the office. It is connected to the router with a cable, and a memory stick for backups is plugged into it. Phones and laptops reach it over the Wi-Fi of the same router. No internet is needed.](pictures/office.svg)

## What you need

| | |
|---|---|
| **A computer that stays switched on** | An old laptop or office computer with Windows 10 or 11, Linux or macOS, with 4 GB of memory or more. Or a small one such as a Raspberry Pi 4 or 5 with at least 2 GB. |
| **A router with Wi-Fi** | The one you have. Best is a cable from the computer to it. |
| **A memory stick or a second disk** | For the backups. Twice as large as all your photos will be. |
| **Phones, and a computer to work on** | With a browser that is not too old: [which ones](browsers.md). |
| **Paper and a pen** | For one code that you must not lose. |

The memory card of a Raspberry Pi wears out when much is written to it. Use a good one, and never leave out the backups (step 6).

## 1. Prepare the computer

**A laptop or office computer.** In its settings for energy, see to it that it never sleeps while it is plugged in, also with the lid closed. Install the updates that it offers.

**A Raspberry Pi.** On another computer, get the program Raspberry Pi Imager from [raspberrypi.com/software](https://www.raspberrypi.com/software/). In it:

1. Choose your model, then **Raspberry Pi OS Lite (64-bit)**. "Lite" has no windows and no mouse, which a server does not need.
2. Choose the memory card. Everything on it is deleted.
3. Where it asks for your settings: give the computer the name `survey`, choose your time zone, make up a user name and a good password, and under remote access switch on **SSH**. That lets you type commands from another computer.
4. Write the card, put it into the Raspberry Pi, and connect the cable to the router and then the power.
5. After three minutes, open a window for commands on your own computer (on Windows: **Terminal**; on a Mac: **Terminal** as well) and type `ssh your-user-name@survey.local`. Type `yes` when it asks whether you trust it, then your password. If the name is not found, use the address from step 2 instead of `survey.local`.

## 2. Give it an address that stays

People will type the address of this computer, so it must never change. Your router gives out these addresses.

1. Open the page of your router. Its address and password usually stand on a label underneath.
2. Find the list of connected devices, and in it your computer. Its address looks like `192.168.1.10`. Write it down.
3. Tell the router to give this computer the same address always. The setting is often called "DHCP reservation", "address reservation" or "static lease".

This guide uses `192.168.1.10`. Type your own instead.

## 3. Get the program

Open the [page of the newest release](https://github.com/obhijatra/obhijatra/releases/latest). A table there says which file is for your computer. Without internet in the office, fetch it somewhere else and bring it on a memory stick.

On a Raspberry Pi, type this, with the number of the newest version in both places:

```bash
curl -fLO https://github.com/obhijatra/obhijatra/releases/download/server-v0.1.0/obhijatra-0.1.0-linux-arm64
```

## 4. Install it

Plug in the memory stick for the backups first.

**Windows.** Click twice on the file. Windows warns, because it does not know the maker: choose **More info**, then **Run anyway**. Then it asks whether the program may make changes: choose **Yes**.

**Linux and Raspberry Pi.** In the folder with the file:

```bash
chmod +x obhijatra-0.1.0-linux-arm64
sudo ./obhijatra-0.1.0-linux-arm64 install
```

**macOS.** The same two lines with the name of your file. If macOS refuses to open it, type `xattr -d com.apple.quarantine` and the name of the file first.

It asks three questions:

```text
Who will use it?

  1  Only this computer, to try it out.
  2  People in this office or at home, on the same network. It needs no internet.
  3  People everywhere, over the internet. That needs a name for the server, such as survey.example.org.

Type 1, 2 or 3: 2

Address for people to type: [192.168.1.10]

Folder for these backups: [/var/lib/obhijatra/backups] /media/backups
```

1. Type `2`.
2. If the address in brackets is the one from step 2, press the Enter key. Otherwise type the right one.
3. Type where the memory stick is. On Windows that is a letter and a folder, such as `E:\Backups`. On a Raspberry Pi without windows a stick has to be connected by hand first; [how to do that](#a-memory-stick-on-a-raspberry-pi) stands at the end.

Then it says that the server is running:

```text
Obhijatra 0.1.0 is running, and starts by itself with this computer.

  Address:      https://192.168.1.10
  Set-up code:  JR8GF-73QTN

The certificate that they install has this fingerprint:

  79:6B:D9:58:72:9F:05:ED:…
  On Windows: b082a27c7bdcccf8…
```

Leave this window open: you need the code and the fingerprint in the next step.

## 5. Open it on your own computer

A computer does not know a server in an office by itself, so it first has to get to know it. You do this once on each phone and each computer.

1. On your own computer, open a browser and type `http://192.168.1.10`. A page says what to do on this kind of device: press **Download the certificate**, follow the steps, then press **I have installed it**. Where it asks you to compare the fingerprint with the notice, compare it with the one in the window from step 4: the notice comes later.
2. The website opens. Type the **Set-up code** from step 4, the name of your organisation, your own name and e-mail address, and a long password. Press **Set up the server**.

![The page "Set up this server" with fields for the set-up code, the name of the organisation, your name, your e-mail address and a password](pictures/set-up.png)

You are now the owner of this server. Nobody else can do this step again.

## 6. Set up the backups now

If this computer breaks or is stolen, everything on it is lost, unless there is a backup and the code that opens it.

1. Press **Server** in the menu, then **Set up backups**, then **Make the code**.
2. **Write the code on paper.** It is shown only this once. Without it nobody can open your backups, not even we.
3. Type its last four characters as a proof, and press **Use this code**.
4. Keep the paper in a safe place, not beside the computer.

![The page with the code for the backups: six groups of four letters and numbers, a button to save them, and a field for the last four](pictures/backup-code.png)

The first backup is made at once, and from now on one each night at 2 o'clock. If the computer is off then, it is made soon after it starts.

![The page "Backups": the last good backup, when the next one follows, and the list of those that are kept](pictures/backups.png)

Once a month, take the stick home and put in a second one. Then a fire or a thief cannot take everything. (On a Raspberry Pi the second one [has to be prepared too](#a-second-stick).)

## 7. Put up the notice, and prepare the phones

1. Press **Server**, then **Notice to print**. Print it and put it on the wall.
2. On each phone, join the Wi-Fi of the office and open the address on the notice. The page there explains the steps for Android and for iPhone.
3. Always compare the fingerprint, as the notice explains, also if the page does not ask for it. It proves that nobody in your network has given the phone a false certificate.

| On the wall | On an Android phone |
|---|---|
| ![The notice: the address for phones and computers, a square code to point the camera at, and the fingerprint](pictures/notice.png) | ![The page on a phone: what the certificate is for, a button to download it, and the steps for Android](pictures/certificate-phone.png) |

A phone needs this only to reach the server. Filling in forms works everywhere, also without any network; the records go to the server when the phone is back in the office.

## 8. Connect the first phone

1. On the website, make a project, add a form, and add the people who will collect. The pages explain themselves, and **How to begin** on the overview shows the order.
2. Open the project, then **Devices**, then **Connect devices**. Choose a person and press **Make 1 code**.
3. On the phone, point the camera at the square code, or type the address and the code.

Phones collect in their browser here. The Android app needs no certificate on the phone: it knows the server from the square code or from the 12 characters that you compare. There is no finished version of it to install yet.

![A card for one person, with a square code for the camera, the address, and a code to type](pictures/phone-code.png)

## Live sessions in this office

Polls and quizzes (**Live sessions** in a project) work without internet too, but every phone that takes part must know the server.

- **Your staff** did step 7 already. Their phones scan the code on the screen, and that is all.
- **A visitor's phone** shows a warning instead of the session. It needs step 7 too, with the address on the notice. That takes a few minutes for each phone, so prepare them before the event. While a session is open, its page names the address as well.
- **For an audience of many visitors** this server is the wrong one. Use one with a name on the internet ([a rented server](rented-server.md)), or let somebody with experience give this one a certificate for a domain name; [how](../../server/README.md#who-can-connect) stands with the server.

## E-mail, if you want it

Without e-mail nothing is missing: you copy the link with which somebody chooses a password, and send or show it yourself. If this office has internet, the server can send it, and people can ask for a new password by themselves.

1. You need an e-mail address for the server, such as `survey@` and the name of your organisation, and from whoever looks after your e-mail: the name of the mail server for sending (SMTP), its port, the kind of encryption, and a user name with a password. Many providers give out a password of its own for programs.
2. Sign in to the website as the owner or as somebody else with every right on the server. Open **Settings**, press **Set up e-mail**, enter them, and press **Save**.
3. Press **Send a trial message**. It goes to your own address. If it does not work, the page says why.

The links in the messages lead to the address of this server. So they open only where the server can be reached: in an office, on its Wi-Fi. The password of the mail server is kept encrypted. It is in the backups too, and is of no use there without the code on your paper.

## From now on

The commands below are for Linux, Raspberry Pi and macOS. **On Windows**, open **Terminal** as administrator and type them without the word `sudo`.

**Once a week** look at the overview on the website. It says when something needs you: a backup that failed, a disk that is getting full, a certificate that ends soon.

**When there is a new version**, type `sudo obhijatra update` on the server. It tells you what is new and asks first, makes a copy, and goes back by itself if the new version does not start. The server never looks for new versions by itself, so look at the page of releases now and then.

**Once, before you rely on it**, try whether a backup can be put back. Nothing is changed by this:

```bash
sudo obhijatra restore --try obhijatra-2027-03-05-0200.zip
```

The page **Backups** on the website shows the names of your files.

**To switch the computer off**, just switch it off as usual (Raspberry Pi: `sudo poweroff`). The server starts again with the computer.

## When something is wrong

On Windows leave out the word `sudo` here too.

| What you see | What to do |
|---|---|
| The website does not open on any device | Is the computer switched on and connected to the router? Type `sudo obhijatra status` on it: it says what is wrong. |
| It opens on some devices only | They are in another Wi-Fi, such as one for guests, or they do not have the certificate: open `http://192.168.1.10` on them. |
| The address has changed | Do step 2 again, so that the computer gets the old address back. The phones know only that one, and what they have not sent yet can go only there. |
| The computer is broken or gone | Take another one and do steps 1 to 4 with the same stick. **On a Raspberry Pi do not format the stick again**, or the backups are gone: leave out the step with `mkfs` at the end of this guide. Then stop the new server with `sudo obhijatra stop`, and put the newest backup back with `sudo obhijatra restore --replace` and the name of the file, such as `obhijatra-2027-03-05-0200.zip`. It asks for the code on your paper. |
| You have forgotten your password | Type `sudo obhijatra reset-link` and your e-mail address on the server. If the server sends [e-mail](#e-mail-if-you-want-it), press **Forgotten password** where you sign in. |

## A memory stick on a Raspberry Pi

Without windows, a stick does not appear by itself. This connects it for good.

1. Plug it in and type `lsblk`. The stick is the line with the right size, usually `sda1`.
2. **Only with a new stick**, format it. This deletes everything on it. If your backups are on it already, leave this step out:

   ```bash
   sudo mkfs.ext4 -L backups /dev/sda1
   ```

3. Tell the computer to connect it at each start, also when it is missing one day:

   ```bash
   sudo mkdir -p /media/backups
   echo 'LABEL=backups /media/backups ext4 defaults,nofail 0 2' | sudo tee -a /etc/fstab
   sudo systemctl daemon-reload
   sudo mount -a
   ```

4. `df -h /media/backups` now shows the size of the stick.

If the installation says then that the user `obhijatra` cannot write in this folder, type the command that it names, and start the installation again. That happens with a stick that has served another computer.

### A second stick

Never have both sticks in the computer at the same time: they have the same name, and step 2 could delete the wrong one.

1. Switch the computer off with `sudo poweroff`. Take the first stick out, put the second one in, and switch it on.
2. Do steps 1 and 2 above with the second stick.
3. Type this, so that the server may write on it:

   ```bash
   sudo mount -a
   sudo chown obhijatra /media/backups
   ```

After that, exchanging them is only this: switch the computer off, change the stick, switch it on.

---

What was tried and what was not: the website, its pages and the names of the buttons in this guide are checked by a test for every change. Installing is tried on GitHub's computers with Linux, Windows and macOS, not on a real Raspberry Pi or an old laptop. The steps in Raspberry Pi Imager and in Windows and macOS come from their makers' documentation, read on 31 December 2026; a button may be named a little differently.
