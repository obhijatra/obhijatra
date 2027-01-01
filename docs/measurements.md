<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# How fast the server is

A server for 100,000 records needs about 100 MB of memory and one processor. The pages that people open all day come at once, also with a million records. Whatever has to look into every answer takes longer: some seconds with 100,000 records, and up to a minute with a million.

## What was measured

GitHub lends computers for a short time. On each, the server got only as much as a small computer has. It was filled with invented records of a form with 20 questions, some of them for each member of a household, and was then asked for what the website asks for. Where there are two times, the second is that of the first request of its kind after the start, when nothing was in memory yet. At the end many phones sent at once, with real encrypted packages.

<!-- table -->
| | Pocket | Office | Organisation |
|---|---|---|---|
| Records | 100,000 | 1,000,000 | 1,000,000 |
| Database | built-in | built-in | PostgreSQL |
| What the server may use | 1 processor, 1 GB | 2 processors, 4 GB | 2 processors, 4 GB; PostgreSQL has its own share of the computer, without limits |
| Room on the disk | 687 MB, 6.9 kB for each record | 6,865 MB, 6.9 kB for each record | 6,258 MB, 6.3 kB for each record |
| From start to the first answer | 136 ms | 95 ms | 308 ms |
| Memory after the start | 20 MB | 21 MB | 18 MB |
| Most memory that the program needed | 98 MB | 192 MB | 59 MB |
| What waits, on the overview | 2 ms<br>first time 3 ms | 1 ms<br>first time 2 ms | 4 ms<br>first time 14 ms |
| Table of records, the first 100 | 8 ms<br>first time 71 ms | 6 ms<br>first time 48 ms | 9 ms<br>first time 12 ms |
| Table, the next 100 | 3 ms | 3 ms | 5 ms |
| One record with its history | 1 ms | 1 ms | 2 ms |
| Table, only one district and a low income | 2.2 s<br>first time 7.5 s | 15.9 s<br>first time 52.0 s | 705 ms<br>first time 8.3 s |
| Table, sorted by an answer | 986 ms<br>first time 1.3 s | 7.3 s<br>first time 8.0 s | 2.6 s<br>first time 2.7 s |
| Table, a name searched for | 2.7 s<br>first time 3.0 s | 19.0 s<br>first time 20.0 s | 2.8 s<br>first time 5.9 s |
| Charts by day, person and state | 397 ms<br>first time 445 ms | 2.8 s<br>first time 4.7 s | 824 ms<br>first time 1.2 s |
| Charts of six questions | 4.4 s<br>first time 4.4 s | 30.1 s<br>first time 30.0 s | 38.9 s<br>first time 40.0 s |
| Map | 906 ms<br>first time 893 ms | 621 ms<br>first time 624 ms | 815 ms<br>first time 792 ms |
| Everything as a CSV file | 5.9 s, 17 MB | 41.8 s, 169 MB | 55.3 s, 169 MB |
| Backup while the server runs, made without these limits | 20.3 s, 88 MB | 3 min, 865 MB | 3 min, 905 MB |
| Many phones send at once | 144 records a second from 25 phones; a receipt after 177 ms, for 95 of 100 within 221 ms | 295 records a second from 100 phones; a receipt after 334 ms, for 95 of 100 within 347 ms | 262 records a second from 100 phones; a receipt after 364 ms, for 95 of 100 within 468 ms |
<!-- end -->

Measured on 31 December 2026 ([the run with all its messages](https://github.com/obhijatra/obhijatra/actions/runs/52980493599)). The program that measures is [`tools/ci/measure.py`](../tools/ci/measure.py), and anybody can run it: on GitHub under **Actions**, "Measure the server".

## What it means

- **Memory is not what limits this server.** It needs about 100 MB with 100,000 records and about 200 MB with a million. With PostgreSQL it needs even less itself, and PostgreSQL needs memory of its own. A test repeats a small part of this with every change: 30,000 records, and phones, a table and an export at the same moment. It fails when the server takes more than 150 MB.
- **Phones are served quickly at every size.** A hundred phones that come back from the field at the same time have sent their day's work within some seconds.
- **Up to some 100,000 records in one form, the built-in database is enough**, also on a small computer.
- **For several hundred thousand records in one form, take PostgreSQL** if people filter and search a lot. With a million records that is three to twenty times as fast there.
- **Charts of many questions read every record.** With a million records that takes 30 to 40 seconds with either database. A filter on the time received makes it faster, because then only those records are read.
- **A backup takes minutes with a million records.** The server goes on working meanwhile.

## What is only an estimate

Nobody has tried the server on these computers yet.

| Computer | Compared with Pocket | Why |
|---|---|---|
| Raspberry Pi 5 | about twice as long | assumed: one core of GitHub's computer is about twice as fast |
| Raspberry Pi 4 | about five times as long | its maker measured [340 for one core, and 764 for a Raspberry Pi 5](https://www.raspberrypi.com/news/benchmarking-raspberry-pi-5/) (Geekbench 6.2; read on 31 December 2026) |

A memory card is also much slower than the disks of GitHub. That counts for the first time that a page is opened after a start, and for how many records arrive in a second.
