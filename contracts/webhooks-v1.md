<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Webhooks, version 1

A webhook is a message that the server sends to another program when something happens to a record. This page fixes what that program receives and how it can tell that the message is real. [Decision 0018](../docs/decisions/0018-other-programs.md) says why it works this way.

## 1. When

| `type` | When |
|---|---|
| `record.received` | A record has come in and counts. One that is held back is told when a person has accepted it |
| `record.changed` | Somebody corrected it, or chose between two versions of it |
| `record.reviewed` | Its review has a new state |
| `record.deleted`, `record.restored` | It went to the bin, or came back |
| `test` | Somebody pressed "Send a test" on the website |

A webhook belongs to a project and is for all of its forms or for one. It chooses which of these it wants. Records that were there before it was made are not sent.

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

- `timestamp` is when it happened. The record is as it was when the message was sent, so `rev` can be higher than at the moment it is about.
- `answers` are written as [xform-profile.md](xform-profile.md), section 3 says. A webhook can leave them out, or send only chosen questions. They are missing as well for a record that is in the bin or gone, and for an end-to-end encrypted one, which has `"sealed": true` instead.
- Files are not sent. A program with a key fetches them over the API.

## 3. Is it real?

The headers follow the open [Standard Webhooks](https://www.standardwebhooks.com/) specification, version 1, so its libraries work:

- `webhook-id`: the ID of the message. It is the same each time the message is tried again. Keep the ones you have seen, and do nothing a second time.
- `webhook-timestamp`: when this try was made, in **seconds** since 1970. Refuse a message that is more than five minutes off.
- `webhook-signature`: one or more signatures with a space between them, each `v1,` and base64 of HMAC-SHA256 over `<webhook-id>.<webhook-timestamp>.<body>`.

The key is the secret of the webhook, `whsec_` and base64 of 32 random bytes; the HMAC uses those bytes. The website shows it once. After a new secret was made, messages carry a signature with each of the two for 24 hours.

A webhook can also send up to five headers of its own, for example one that the other program asks for as a password.

## 4. Answers

- Any answer from 200 to 299 within 15 seconds means that the message has arrived. Its text does not matter; the website shows the first 1,000 characters.
- Everything else counts as failed, also a redirect, which is not followed. The server tries again after 10 seconds, then 1, 5 and 30 minutes, 2, 6, 12, 24 and 24 hours, each a little longer or shorter by chance. After ten tries the message is `failed`. A person can send it again.
- While the other side cannot be reached (no connection, no answer in time, `408`, `429` or 500 to 599), the whole webhook rests in the same steps, so that thousands of waiting messages do not all knock at once. After ten in a row it is paused and the website says so. New messages go on waiting, up to 10,000; the website counts those beyond.
- `410` pauses the webhook at once.
- Messages can arrive in another order than they happened, and twice. `rev` and `updated_at` say which is newer.
- What was sent or has failed is kept for 30 days.

## 5. Where a webhook may go

Only to `https://` addresses on the internet. An administrator can name computers of the own network that may be reached as well (Settings, "Computers inside our network"): a name, an address, or a range such as `192.168.1.0/24`. For those `http://` is allowed too. The server looks at the address at the moment it connects. It never uses a proxy, and it never connects to addresses that only make sense on its own machine's link (`169.254.0.0/16`, `fe80::/10`), whatever the administrator has named.
