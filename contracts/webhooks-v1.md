<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Webhooks, version 1

A webhook is a message that the server sends to another program when something happens to a record. This page fixes what that program receives and how it can tell that the message is real. [Decision 0018](../docs/decisions/0018-other-programs.md) says why it works this way.

## 1. When

| `type` | When |
|---|---|
| `record.received` | A record has come in and counts. One that is held back is told when a person has accepted it |
| `record.changed` | Somebody corrected it, chose between two versions of it, or files that were missing have arrived |
| `record.reviewed` | Its review has a new state |
| `record.deleted`, `record.restored` | It went to the bin, or came back. A record that turns out to be a correction of another one, and becomes part of that one, is deleted too |
| `test` | Somebody pressed "Send a test" on the website. It has neither `form` nor `record` in its `data`, and is tried once |

A webhook belongs to a project and is for all of its forms or for one. It chooses which of these it wants. Records that were there before it was made are not sent. Nobody is told when a record is removed from the bin for good. When a form is deleted, the webhooks that are only for that form are deleted with it. A project that is archived goes on telling, because records can still arrive there from devices that were offline; its webhooks can be paused and deleted, but not changed.

## 2. The message

`POST` to the address, with `Content-Type: application/json`:

```json
{
  "type": "record.received",
  "timestamp": "2026-12-31T06:00:00.000Z",
  "data": {
    "project": { "id": "…", "name": "Clean water" },
    "form": { "id": "…", "xml_form_id": "household", "name": "Household visit", "version": "3" },
    "record": {
      "id": "…", "instance": "uuid:…", "rev": 1, "title": "Rina Das", "review": "received", "source": "device",
      "received_at": 1798696800000, "updated_at": 1798696800000, "completed_at": 1798696700000,
      "answers": { "name": "Rina Das", "visit": { "age": 41 } }
    }
  }
}
```

- `timestamp` is when it happened. The record is as it was when the message was sent, so `rev` can be higher than at the moment it is about. Times inside `record` are in milliseconds since 1970.
- `answers` are written as [xform-profile.md](xform-profile.md), section 3 says. A webhook can leave them out, or send only chosen questions. They are missing as well for a record in the bin, which has `deleted_at`, and for an end-to-end encrypted one, which has `"sealed": true` instead.
- `title` is made from answers, so it is there only when a webhook sends all of them.
- Of a record that is gone for good by the time the message is sent, or whose form was deleted, there are only the two IDs: `"form": { "id": "…" }, "record": { "id": "…" }`.
- Files are not sent. A program with a key fetches them over the API. A record from another survey app can come in several parts: as long as files that its answers name are not here, the record has `files_missing` with their number, and each part that arrives is told as `record.changed`.

## 3. Is it real?

The headers follow the open [Standard Webhooks](https://www.standardwebhooks.com/) specification, version 1, so its libraries work:

- `webhook-id`: the ID of the message. It is the same each time the message is tried again. Keep the ones you have seen, and do nothing a second time.
- `webhook-timestamp`: when this try was made, in **seconds** since 1970. Refuse a message that is more than five minutes off.
- `webhook-signature`: one or more signatures with a space between them, each `v1,` and base64 of HMAC-SHA256 over `<webhook-id>.<webhook-timestamp>.<body>`.

The key is the secret of the webhook, `whsec_` and base64 of 32 random bytes; the HMAC uses those bytes. The website shows it once. When a new secret is made, the one before goes on signing for 24 hours, so a message can have several signatures: it is real if one of them is right. Signatures to try a program with are in [`vectors/webhooks.json`](vectors/webhooks.json).

A webhook can also send up to five headers of its own, for example one that the other program asks for as a password. Nobody is shown what is in them again, and whoever changes the address has to type them again.

## 4. Answers

- Any answer from 200 to 299 within 15 seconds means that the message has arrived. Its text does not matter, and the server hangs up two seconds after the status is there; the website shows the first 1,000 characters, and the server forgets them when the record is removed for good.
- Everything else counts as failed, also a redirect, which is not followed. The server tries again after 10 seconds, then 1, 5 and 30 minutes, 2, 6, 12, 24 and 24 hours, each a little longer or shorter by chance. After ten tries the message is `failed`. A person can send it again, with the same `webhook-id`.
- While the other side cannot be reached (no connection, no answer in time, `408`, `429` or 500 to 599), the whole webhook rests in the same steps, so that thousands of waiting messages do not all knock at once. After ten in a row it is stopped and the website says so, until a person lets it go on. New messages go on waiting, up to 10,000; the website counts those beyond. The same holds while a person has paused the webhook, and after the server was put back from a backup: it then stops all webhooks, because one may have been deleted since or this may be a copy that somebody only tries. A message that waited on the day of the backup can come a second time after that, with the same `webhook-id`.
- `410` stops the webhook at once.
- Any other refusal is about the one message, so the webhook goes on with the next. The website says so while the other side refuses everything.
- When somebody changes the webhook, or a test arrives, all messages that wait for another try are sent at once.
- At most two messages of a webhook are on their way at a time, and four of a project.
- Messages can arrive in another order than they happened, and twice, for example when the server broke off before it had noted the answer, or was put back from a backup. `rev` and `updated_at` say which is newer.
- What was sent or has failed is kept for 30 days.

## 5. Where a webhook may go

Only to `https://` addresses on the internet, without a name or password in the address. An administrator can name computers of the own network that may be reached as well (Settings, "Computers inside our network"), and `http://` is allowed for those too:

- a name opens that computer when its address is a private one (such as `10.0.0.5` or `fd00::5`), or belongs to the server itself or to its own IPv6 network;
- an address, or a range such as `192.168.1.0/24`, opens exactly that, whatever the computer is called.

An address of the server itself is refused like a private one, also where it looks like any other on the internet, and so is every address in its own IPv6 network (the part that its network card names, but never more than a /48). Other computers of the same organisation with public addresses look like the rest of the internet and are not refused.

A name can have letters of any script; the server writes it as the internet does (`xn--…`). A name whose last part is a number is refused.

The server looks at the address at the moment it connects, so a name that points somewhere else by then is refused. It never uses a proxy. Addresses that lead to no computer on the internet are refused like private ones, also when they are written as IPv6: those for documents and measurements, shared ones of providers (`100.64.0.0/10`), and IPv6 addresses that carry an IPv4 address. It never connects to addresses that only make sense on its own machine's link (`169.254.0.0/16`, `fe80::/10`), whatever the administrator has named.
