<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# When is a connection stable? Version 1

Obhijatra sends by itself only over a connection that has shown it works. "Connected to Wi-Fi" is not enough: many field networks are connected and carry nothing. This file defines one pure function, the same on every platform. Its vectors are in `vectors/stability.json`; every platform runs them.

## Input

- `now`
- `os_offline`: the operating system says there is no network
- `previous`: the last result
- `probes`: `{at, ok, rtt}`; one is a `GET /osp/v1/hello` that returned, within 8 seconds, the fingerprint of a key the device trusts for this site. A login page of a public Wi-Fi therefore fails.
- `requests`: `{at, ok}`; every other sync request. A signed refusal counts as ok, because the connection worked.
- `transfers`: `{at, bytes, ms}`; completed transfers of at least 64 KiB in either direction.

## Result

Evaluate in order; the first that matches wins.

1. `os_offline` → **offline**
2. Take probes from the last 60 seconds. Fewer than 3 → **checking**, unless `previous` is `fair` or `good` and the newest request in the last 60 seconds was ok, in which case continue at 4.
3. Fewer than 2 of the newest 3 probes ok → **offline**
4. *Success* = share of ok among the newest 20 of probes and requests together from the last 10 minutes. Below 0.5 → **offline**
5. Median `rtt` of ok probes in the last 60 seconds is 2500 ms or more, or success is below 0.7 → **weak**
6. *Speed* = over transfers of the last 15 minutes, oldest first, `s = first`, then `s = 0.5·s + 0.5·next`, in kbit/s (`bytes·8/ms`). It counts only with at least 2 transfers totalling at least 393,216 bytes.
   Good needs speed ≥ 256 and success ≥ 0.9. If `previous` is `good`, it stays good while speed ≥ 192 and success ≥ 0.8. → **good**
7. Otherwise → **fair**

## What may happen

| Result | By itself | With "Send now" |
|---|---|---|
| offline, checking | nothing | tries, and says plainly if it fails |
| weak | nothing | record contents, after a warning; files one chunk at a time |
| fair | pull; record contents; files up to 1 MiB; larger files one chunk of at most 256 KiB every 30 seconds, which also measures speed | everything |
| good | everything | everything |

Probes run when the app opens, when the system reports a network change and every 5 minutes while something waits, also during the wait after a failure, and once when the wait after a break of the connection is over: three, 1.5 seconds apart. One that became due during a transfer is made right after it. An upload chunk starts at 256 KiB, then aims at 10 seconds of the measured speed, between 64 KiB and 4 MiB.
