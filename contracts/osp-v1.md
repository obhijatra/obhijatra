<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Obhijatra Sync Protocol (OSP), version 1

Between a device (phone app or web collection app) and a server. All paths start with `/osp/v1`. HTTPS is required except on `localhost`. A server's address is a scheme, a host and a port, without a path. Bodies are JSON unless stated. A hash of a body is over its bytes before any `Content-Encoding`. Responses carry `Cache-Control: no-store`.

JSON is read strictly on both sides, also inside signed messages: field names count exactly as written, a name used twice in one object or text that is not Unicode is refused, and unknown fields are ignored. IDs of sites, devices, accounts, packages, projects, forms and versions are UUIDs in lower case. IDs that forms and records bring with them (`xml_form_id`, `version`, `instance`, the ID of a list row) have at most 255 characters.

The *hash of a signed message* is the SHA-256, in lower-case hex, of its first two parts with the dot between them, without the signature: an ECDSA signature can be written in two valid ways, and the hash must not depend on which.

An error is a problem document (RFC 9457) with a `code`; the app acts on the code and holds the wording. A code it does not know is treated by its HTTP status.

## 1. Hello

`GET /osp/v1/hello` needs no identity and stays under 1 KB. It is also the probe for the connection check.

```json
{"osp":[1],"site":"<site id>","name":"Test Organisation","fingerprints":["<kid>"],"time":1798262400000,"nonce":"<opaque>"}
```

`fingerprints` names every key the server still signs with for any device: normally one, more while its signing key is being changed. The device looks for a key it trusts among them.

A nonce is valid for 10 minutes, and no longer than the server program runs. Every response, also an error, carries a fresh one in the header `Obhijatra-Nonce`; the device then uses the newest.

## 2. Signed requests

Every other request carries `Obhijatra-Request: <JWS>` of kind `request`, signed with the device request key:

```json
{"s":"<site id>","m":"POST","u":"/osp/v1/packages","n":"<nonce>","j":"<random, 128 bits>","t":1798262400000,"b":"<sha256 of the body, base64url; absent if no body>"}
```

- `s` is the site this request is meant for. A server refuses a request for another site, so one server cannot pass a device's request on to a second one.
- `u` is the path with its query exactly as sent, compared byte for byte.
- `b` is the SHA-256 of the body bytes and is required whenever there is a body.
- The server finds the device by `kid` and refuses unknown devices. A device that was told to `lock` is not refused: it still has records to send.
- `j` is new for every request, also when one is tried again: 22 to 64 characters from `A-Z a-z 0-9 - _`. It may be used once within the life of the nonce; a second use is answered with `nonce_expired`. (Some browsers send a request again by themselves when the connection breaks, so an honest device can get this answer too.)
- `t` is the device clock. It is recorded, never used to refuse; field devices have wrong clocks. If it is more than 2 days from the server's time the response carries `Obhijatra-Clock-Skew: <milliseconds>` (the device's clock minus the server's) and the app tells the person.

Failures are `401` with a problem document whose `code` is `nonce_expired` (retry once with the new nonce in the response), `bad_signature`, `unknown_device`, `device_revoked` or `account_disabled`. An unsigned `401` never makes a device delete anything.

**A revoked device, or a device of a disabled account, may still hand in finished work.** `POST /packages`, `PATCH …/blobs/…` and `POST /checkin` go on working for it; its records are stored as `quarantined` with the reason `device_revoked` or `account_disabled`, for a person to decide. Everything else is answered with the `401` codes above, with one exception: while a `wipe` for the device is open, `GET /pull` answers with a page that holds only that command; `reset` and `more` are false, and the cursor is the one the device sent. When revoking a device, the administrator can choose that its records are refused too (a stolen phone). A `wipe` for it then says `"records":"drop"`, and only the pull of an open `wipe` and the check-in that reports it, also a second time, are answered. A device that is answered with `device_revoked` or `account_disabled` still asks `GET /pull` for commands at every sync. The app keeps the old keys of a revoked device as long as records are waiting, also after the person has connected the device again under a new ID.

**A device the server does not know**, for example because the server was restored from a backup older than the device, must be connected again with a new code. If the new enrolment is for the same site, the app then makes a new manifest for every record that is still waiting, in the old order, around the same sealed content and the same sealed files: new package ID, the same `iat` (it says when the record was finished), the device and account of the new enrolment, the next `seq` and `prev` of the new chain, signed with the new record key. At a `resend` it does the same for records it had already sent. Nothing is sealed again, so this needs no PIN and works for end-to-end encrypted records too.

If the new enrolment has another account ID, because the account was lost with the backup and had to be made again, the app first asks for the old PIN, shows the name of the old account and asks whether this is the same person. If the old store can no longer be opened (it was wiped, or the PIN is forgotten), the app shows instead how many records are waiting and when they were finished. Without a yes nothing moves, and everything of the old ID stays as it is.

Drafts, records already sent and list changes still shown move to the new device ID once the old PIN has been entered. A successful pull under the new ID counts for `max_offline_days` of the old store too. If the server does not know the old ID any more, the app sends the records already sent once more, as at a `resend`: the order to do so may have come before they were moved. Then the rest of the old ID is deleted, so that a later `wipe` reaches everything on the device. The same move is made whenever the same account is connected again on a device whose old store can still be opened, for example after a signing key was stolen. If the server still knows the old ID, waiting records keep their manifests, and the old keys stay until those are handed in.

The restored server may not know a form either. A record refused with `unknown_form` is kept. When the device has pulled a form with the same `xml_form_id` and the same `version` in the same project, it makes a new manifest for the record in the same way, with that form's `id` and `version_id`. If the project had to be made again too, the app shows the forms with that `xml_form_id` and `version`, each with its project, and the person chooses.

Nor may it know that the account had a role in the project. A record refused with `not_allowed` is kept too. When the project of its form is in what the device pulls again, because somebody gave the role once more, the app makes a new manifest for the record in the same way.

Nothing else allows a new manifest, except `resend` (section 6). The outbox of a revoked device is handed in under its old ID, as above.

`429` `too_fast` and `503` `busy` carry `Retry-After` and say nothing about the request itself. Neither does `408` `too_slow`: the body stopped arriving. The device tries all three again later. A server whose disk is nearly full answers `POST /packages` and the uploads with `503` `busy`, while everything else goes on; if a request also names packages that it can answer for, only the others are `failed` with `busy`. So after any such answer to a record, or a `5xx`, the device leaves its records for later but still pulls and checks in: orders and messages must not wait for room on the server.

`429` `too_many_open` (section 8) is about the one package it answers. The device tries that one again later and goes on with the others.

## 3. Enrolment

The administrator creates a single-use code: 10 characters from `0123456789ABCDEFGHJKMNPQRSTVWXYZ`, valid 24 hours by default. It is shown as text (`7KQ2M-X4T9B`) and as a link and QR code:

```
https://<server>/collect/#e=7KQ2MX4T9B.<site fingerprint>
```

The part after `#` never reaches the server's logs.

A person who types the code also types the server's address, unless the app was opened from that server.

Every enrolment makes its own request key, record key and data key, and gets its own device ID and chain of packages. Keys are never shared between sites or people.

**Step 1: who is this server?** `GET /osp/v1/site` needs no identity and answers `{"site":"<JWS kind site>"}`. The payload is the *site descriptor*:

```json
{"v":1,"id":"<site id>","name":"…","url":"https://…","jwk":{…},"seal":["age1pq1…"],"iat":1798262400000}
```

The device checks the descriptor with the `jwk` inside it **and** that this key's thumbprint equals the fingerprint from the link. When the code was typed by hand there is no fingerprint; the app shows the first 12 characters, and goes on only after the person has said that they are the same as on the administrator's screen. The code has not left the device yet. From then on the key is pinned.

**A site that the device knows, with a key that it does not.** The ID of a site is no secret, so anybody can write it into the descriptor of a server of his own. A code for that server would put his key in the place of the real one, also for the older enrolments at this site on the device. He could then sign receipts for records that never arrived, and they would be cleared away. So when the descriptor names a site at which the device has an enrolment, and its `jwk` is neither the key that counts there now (that of the newest enrolment, or the one that followed it) nor one that this key has announced by `next_jwk`, the app asks the person a question of its own. An enrolment counts for this for as long as anything of it is on the device, also when a `wipe` has left only its outbox. One that is not finished yet counts while there is no other at the site.

- It asks after the fingerprint was compared and before the code is sent. Until there is a yes nothing on the device changes, not even the stored `tls` and `iat`, and the server has been asked for this document only. An app that is closed at the question has changed nothing either.
- It says that the server has a key that is new to this device, and that the person should ask the office whether that is so: in person or by telephone, not by a message that came with the code. The code, its fingerprint and the 12 characters prove nothing here, because all of them come from whoever made the code.
- After a no everything stays as it was. After a yes the new enrolment counts for the older ones as described in this section and in section 4, but only once it is finished. If the person gives it up before that, for example while choosing a PIN, the older ones stay as they were. A key that was stolen or lost is replaced in this way, with one question more. The same question comes when the server has changed its key in the ordinary way and this device has not heard of it yet.
- Several enrolments at a site can be unfinished at once. Each replaces only what counted when its code was sent. If another one is finished in between and brings another key, that key stays, because nobody was asked about replacing it. What a later code has brought stays as well.

This is for apps that can be given the address of any server. A web collection app reaches only the server that it was opened from. Whoever answers there with another key has given it the app as well, so a question in it would protect nobody, and it asks none.

**A server with a certificate of its own.** In an office without internet nobody gives out certificates, so the server makes its own authority, and phones refuse it. Such a server puts `"tls":["<base64url of a certificate, DER>"]` into the descriptor, at most 4: the authorities that it made itself, and only while it shows a certificate below one of them. An app that can check certificates itself then needs no certificate installed on the phone (a browser cannot, and ignores the field).

This is only for an **address inside an office**: an IP address in `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16`, `100.64.0.0/10`, `127.0.0.0/8`, `fc00::/7`, `fe80::/10` or `::1`, or a name that is or ends in `local`, `lan`, `internal`, `home.arpa` or `localhost`. The server makes certificates for nothing else. For every other address the app ignores `tls`, asks for nothing over a connection that the system refuses, and the system's check alone counts. Otherwise a typed code for a server on the internet would be protected by nothing but the comparison of the 12 characters.

- When the system refuses the server's certificate, and the stored list does not help either, the app may ask for this one document over a connection whose certificate it has not checked, and for nothing else there. It sends no code, no ID and no signature with it, follows no redirect and reads at most 64 KiB. Nothing of that connection is used again: it is closed, and its TLS session is never resumed. A resumed session shows no certificate, so nothing would be checked. In Java and on Android this takes an `SSLContext` of its own, made for this one request.
- It checks the descriptor as above, or against a key that it trusts once there is one, and then ignores it if its `iat` is older than the stored one. Otherwise somebody in between could bring back a list from the past. With a new code it does not look at the stored `iat`. There the fingerprint decides, and if the key is new to the device the person as well (step 1). Once the enrolment is finished, this descriptor takes the place of the stored one. After that, only the key of this enrolment and those that follow it by `next_jwk` count here, also for older device IDs at the same site: the code may have been given because the key before was stolen.
- From then on it accepts a chain that ends in one of these certificates, beside those that the system accepts. Everything else is checked as always: the name or address, the dates, and the limits in every certificate of the chain. The server sends a second certificate below the first that may speak only for the addresses above; the key of the first is thrown away when it is made.
- The list belongs to the site whose pinned key signed it. It counts for connections to that site only: at the address that the device uses, and at the `url` in the same descriptor, so also for the `/hello` that comes before a move. If nothing gets through at the old address any more, the app may ask for the document at that `url` too, in the same way. It is never looked up by the address alone, because many offices have the same one, and the server of one could then stand in for that of another.
- A newer descriptor without `tls` ends this. The system's own check alone then counts again.

Somebody in between can pass the descriptor on, but has no certificate that fits it. This document is always signed with the newest key. A phone that was away while both the signing key and the certificate were changed can therefore not check it, and needs a new code; its records stay on it.

**Step 2: connect.** `POST /osp/v1/enrol` with `{"sealed":"<base64url of an age file to the keys in \"seal\">"}`, signed as in section 2 with the new request key. Its JWK is in the sealed body, so this one request is checked against a key it carries; the code is what grants access. The plain body:

```json
{
  "code":"7KQ2MX4T9B",
  "request_jwk":{…},
  "enrolment":"<JWS kind enrol, signed by the record key>",
  "device":{"platform":"web","os":"iOS 26","app":"0.1.0","model":"iPhone"}
}
```

The payload of `enrolment` is `{"v":1,"site":"…","code":"…","request_kid":"…","record_jwk":{…}}`.

**Step 3: did the server get my keys?** The answer is `{"enrolled":"<JWS kind enrolled>"}`, signed by the site:

```json
{"v":1,"site":"…","j":"<j of the request>","device":"…","account":{"id":"…","name":"Test Collector"},
 "request_kid":"…","record_kid":"…","iat":1798262400000}
```

The device stores the account only if the signature is that of the pinned key and `site`, `j` and both key IDs are its own. So a network that opens TLS (some offices do) never sees the code, and cannot put its own keys in place of the device's without being noticed.

Errors: `code_invalid` (`410`: wrong, used or expired; the same answer for all three), `too_many_attempts` (`429`), `key_in_use` (`409`: these keys belong to a device already; the app makes new ones and the code is still good).

When the answer is lost, the device sends the same code with the same two keys again and gets the same `device`. It therefore keeps both keys until it has an answer. With any other key the code counts as used.

## 4. Pull

`GET /osp/v1/pull?cursor=<opaque>&limit=<1..1000>` returns what the device may see and has not seen. Without `limit` the server chooses. A page can hold fewer items than asked for, or none, while `more` is still true; it ends at about 256 KiB.

```json
{
  "v":1,"site":"…","device":"…","reset":false,"more":false,"cursor":"<opaque>","time":1798262400000,
  "items":[{"kind":"form","id":"…","op":"put","data":{…}}]
}
```

- The response header `Obhijatra-Page: <JWS kind page>` has the payload `{"sha256":"<hex of the body bytes>","j":"<j of the request>","device":"…","iat":…}`. The hash is over the JSON itself, before any `Content-Encoding`. A device applies a page only after checking it, including that `j` and `device` are its own.
- Items of a page are applied, and the cursor stored, in one transaction. During a complete state the device also stores, in that transaction, that one is running and which objects it has seen, so that an app closed in the middle goes on where it was.
- Within one page an object appears at most once, in its newest state. An item with `"op":"delete"` has no `data`; it also means "you may no longer see this".
- `reset: true` means that the server starts again, because the person's rights changed, the device was away for more than 90 days, or the server was restored from a backup: this page and those that follow until `more` is false are the complete state, and anything not mentioned is removed at the end. `reset` is true only on the first of these pages. If it comes again before `more` was false, what was mentioned so far no longer counts. Drafts, finished records, sent records and the form versions they use are never removed by a reset or a `delete`.
- No cursor means "from the beginning" and always gives `reset: true`. So does a cursor the server cannot use; that is never an error.
- In a complete state, lists and their entities come before the forms that use them. A form that begins to use another list later also comes after it.
- `delete` for a list also removes its entities, which are not named one by one. A list or entity can be deleted that the device does not have. A row that this person can never have had is not named at all, not even when it changes or is deleted.
- Only what belongs to open projects is sent. Closing a project gives a reset without it.

### Kinds

| Kind | Data |
|---|---|
| `site` | `{name, languages, policy, descriptor}`; `descriptor` is a new site JWS |
| `account` | `{id, name, capabilities, properties}` of the person using the device; `capabilities` are those on the whole site, `properties` are texts by name |
| `project` | `{name, description, colour, capabilities}`; `capabilities` are the person's in this project |
| `form` | see below |
| `list` | `{project, name, title, properties:[…]}`; `properties` are the names of the columns, as texts, in their order |
| `entity` | `{list, uuid, label, version, owner, at, data:{…}}`: a row of a shared list, see "Shared lists" below |
| `submission` | `{instance, form, state, note, revision, may_edit, lists}`: review results for this account's own records, see below |
| `message` | `{title, body, from, at}`; a complete state holds those of the last 90 days |
| `command` | `{type, …}`: an order to this device, see section 6 |

A message counts as received once a device of its reader pulls with a cursor from after it: by then the device has saved the page that brought it. The office sees this for each person; nothing tells it whether somebody has read the message.

The server sends a `submission` item for every record of this account from its receipt on, also a quarantined one, and in every complete state. So the person's other devices know a new record too. Deleting a form does not take the state of its records away. The device finds its record by any instance ID it has sent for it.

- `instance` is the revision that counts if this person sent it, and otherwise the newest one that they sent for the record. `revision` counts the record's revisions on the server, from 1.
- `note` says what to correct while `state` is `has_issues`.
- `may_edit` is false when somebody else has changed the record since: the device does not have what it would be editing. A device that has made a correction which the server put aside (`quarantined`) can be asked to correct the earlier record again: `may_edit` then counts, not that a correction exists.
- `lists` is `waiting` while a change to a shared list in this record has not been dealt with, otherwise `done`: carried out, dropped by a person, or there was none.

`form`:

```json
{
  "project":"…","xml_form_id":"household","name":"Household visit","titles":{"English (en)":"…"},
  "version_id":"…","version":"2026122601","state":"open",
  "xform":{"sha256":"…","size":18233},
  "attachments":[{"name":"villages.csv","sha256":"…","size":8112,"type":"text/csv"},
                 {"name":"people.csv","list":"<list id>"}],
  "encryption":{"mode":"e2ee","recipients":["age1pq1…"]},
  "settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}
}
```

`titles` holds the title under the names of the languages as the form writes them; in a form without translations the name is `""`. A device shows `name` when it finds no title that fits.

An attachment with `list` has no file: the device builds it from the rows it holds, see "Shared lists".

`settings` are those of the form as it is now, whichever version a record was begun with. The device goes by the newest `form` item it has at the moment when a record is finished; if the form was deleted, by the last one. A later change of `auto_send` or `keep_sent_days` does not touch records that are already finished.

- `auto_send`: with `false`, a finished record waits until the person sends it. One that the server asks for again goes by itself.
- `keep_sent_days`: for so many days after its receipt the device keeps a sent record for the person to look at. With `0` it deletes the record when the receipt arrives.
- `allow_edit_sent`: whether the person may correct a sent record. Here the newest item counts at every moment.

`state` is `open` or `closing`; closed forms are sent as `delete`. With `closing` and after `delete` the person cannot begin new records. Drafts of the form can still be finished and sent, with the version they were begun with.

**A new version replaces the old one on the device only when it is complete.** The form item says what the device should have. The device keeps using the newest version whose files are all present and checked. Files still missing are kept as a list on the device and asked for at every sync until they are there, whatever the cursor says. `404` for such a file means: pull first, it may have been replaced.

`encryption.mode` is `sealed` (the server can open the record) or `e2ee` (only the keys in `recipients` can). For a `sealed` form the device seals to all `seal` keys of the newest descriptor it holds at that moment, and asks nobody. The server sends `recipients` only for `e2ee` forms; for a `sealed` form the device ignores the field. So no form is held back because of these keys, in whatever order `site` and `form` items arrive.

**For an `e2ee` form the person decides which keys to trust, not the server.** A server that somebody has taken over could otherwise name a key of its own.

- Before the first record of such a form, the app shows the fingerprint of every recipient and goes on only after the person has said that they are those of the organisation's key holder. It remembers the accepted recipients.
- If a recipient is added or replaced, or `e2ee` becomes `sealed`, the app says so and goes on sealing to the accepted recipients until the person has accepted the change in the same way. For a change to `sealed` the person asks the key holder whether it is intended. A recipient that is only taken away is no longer used, without asking; if none is left, the app keeps to the accepted ones and reports it.
- What was accepted is remembered for each account on the device, per site, project and `xml_form_id`. It outlasts a `delete`, a `reset` and a new `id` of the form.
- The app shows on the form and at the start of every record whether the form is end-to-end encrypted. A server that somebody has taken over could offer the same questions as another form without it.

The *fingerprint of a recipient* is made from the SHA-256 of the recipient text (`age1pq1…`, in ASCII): its base32 form (RFC 4648, lower case), of which the first 20 characters are shown in groups of four, for example `k7qd 2m4x p3ab 6wzt n5hc`. The key holder's page shows the same text.

`policy`:

| Field | Meaning |
|---|---|
| `pin_min` | Least number of digits of the PIN |
| `lock_after_s` | Seconds without use until the app locks |
| `max_offline_days` | After so many days without a successful pull the store opens only once a pull has succeeded. Finished records can still be sent |
| `media_network` | `any`, or `wifi`: files over 1 MiB wait for a network that is not metered |
| `max_file_bytes` | Largest file a record may hold, measured on the plain file; at most 499 MiB, so that it stays within the 500 MiB of section 8 once it is sealed. The app refuses a larger one when it is added |
| `min_app` | Oldest app version that may begin new records. An older one says that an update is needed and still sends what it has |

A number that is missing or 0 means that the administrator set no limit; the fixed limits of section 8 always count. Three fields differ: `pin_min` is then 6, `lock_after_s` is 900, and for `max_file_bytes` the app uses 499 MiB. The server sees only the sealed size, and refuses a file only when that is more than `max_file_bytes` plus 1 MiB.

### The site item, and changing keys or address

`descriptor` is signed by the pinned key; one whose `iat` is older than the stored one is ignored. `iat` is the time of the last change to what the descriptor says, and each change has a later one than the change before, whatever the server's clock says. Records of `sealed` forms are sealed to its `seal` keys; the server keeps opening records sealed to earlier ones.

To change the server's signing key, the server first sends a descriptor signed by the old key that also holds `next_jwk`. The device then trusts both. After the first page signed by the new key it forgets the old one. For each device the server goes on signing with the old key until that device has asked for the page after the one that brought `next_jwk`, however long that takes. The cursor also tells the server which of its keys the device trusts, so a server that was put back from a backup made during the change signs with the right one. Receipts are always signed with the key that counts for the device at that moment. `GET /site` and new codes use the new key from the start of the change; unused codes made before are cancelled and made again. If a signing key was stolen or lost, devices must be connected again with new codes. An app that can be given the address of any server first asks the person whether the office really has a new key (section 3, step 1). The app then trusts the key of the new enrolment for the outboxes of its older device IDs at this site too, and the server signs their receipts with it.

`url` is in the descriptor only when the administrator has set an address. It is never taken from a request: a network that opens TLS could otherwise have its own address signed. Without `url` the device keeps the address it has. A new `url` is used once `/hello` there returns the fingerprint of a key the device trusts. A web collection app cannot move, because browsers tie its keys and records to the address it was opened from. The old address therefore stays reachable until the latest check-in of every connected browser shows no unsent records and no drafts, and people whose browser has not been seen for a long time have been asked. They then open the app at the new address and connect again.

### Shared lists

The `id` of an `entity` item names the row in this protocol only. `uuid` is the row's ID in forms and records (the entity ID of the ODK specification). The two are not the same, and rows of two lists can have the same `uuid`, for example when a list was made again from its export: a record finds a row by the list that the form names and by `uuid`. `version` grows by one with each change on the server. `owner` is the account that the row is assigned to, or empty. `at` is when the row was last changed on the server, in milliseconds; a device must not mind when it is missing.

**The file for a form.** For an attachment with `list`, the device builds a table with the columns `name` (= `uuid`), `label`, `__version`, `__trunkVersion`, `__branchId`, and then the list's `properties` in their order. A property a row does not have is empty. Rows are ordered by label, then `uuid`, both compared by code point; for this a label is taken in NFC, in which ড় comes right after ড. The row of the server has its version in both `__version` and `__trunkVersion`; each change of this device's own adds one to `__version` alone. A row made on this device begins with `__version` 1 and has an empty `__trunkVersion`. `__branchId` is never empty: the form needs it for the first change already.

**Changes made offline.** A form that makes or changes rows carries them in the record's XML, as the ODK entities specification says: `baseVersion` is the `__version` the device showed when the form was filled in, `trunkVersion` the server's version that this was made from (not a newer one that is stored but not shown yet), and `branchId` a UUID for this device's own run of changes on that version. A form that makes or changes rows cannot be `e2ee`, because the server could not read the changes; it is refused when it is published.

**What a record may change** is for its form to say. A record makes a row only if the `entity` element in the form's own `<instance>` has the attribute `create`, and changes one only if it has the attribute `update`, whatever value they have there. Whether it does so this time is for the record to say, because a form can calculate both from answers. What the form does not have is left out, by the server and by the device that shows its own changes; the rest of the record counts. One record can make 5,000 changes, 100 of them to the same row, and have the server write 64 MB of rows and read as much to judge its changes. Everything that is written or looked at counts for that, small things as some hundred bytes to 6 kB more than they hold, because nobody else can save meanwhile; a record with 5,000 rows of ordinary size goes through whole. Of all revisions of a record together, 20,000 changes can wait for a person to accept the record or choose between the revisions. What goes beyond that is left out too. The office sees both in the history of the record. Changes of other records that waited for these rows are carried out with what the record leaves of this. If that is not enough, they go on waiting until the next change to their row.

The device shows its own changes on top of the version of the row they were made on. A newer version that arrives meanwhile is stored but not shown yet. The own changes to one row are dropped together, and the newest pulled version is shown (or the row disappears, if there is none). This happens at the end of a pull (`more` is false) when every record or edit that holds one of them is dealt with, which means one of these:

- it had its receipt before that pull began, and the `submission` item of its record says `lists` `done`;
- it had a receipt other than `rejected` before that pull began, and the server no longer has the record: its item was deleted, or a complete state has ended without it;
- it was `rejected` for a reason other than `unknown_form` or `not_allowed`.

A complete state that holds the item with `waiting` drops nothing.

**An edit of a record** changes no row that an earlier revision of the record has made or changed, as in ODK Central: the row may have moved on since. Whoever wants to correct that row does so in the list, or with a form that updates it. If the edit gives the row other values than the revision it replaces, the record shows this to whoever reviews it. A change to any other row, for example in an entry added to a repeat, counts as in a first record.

Where a person has let an edit count before its record arrived, it is the other way round: the record then changes no row that the edit has changed, or will change once the record is approved or a person has decided about that change. The same holds if the record arrives but is quarantined, until a person accepts that too. Where the change of the edit still waits for its row or for an earlier change, the two are carried out in the order in which they were made; if a person drops that of the edit before, the record's is carried out alone. The device goes on showing what the record says of that row, not what the edit says, so its next changes count from there.

Where a person chooses between the revisions of a record, the changes of the chosen one are carried out, and what the others still wait for is dropped. A row that another revision has changed already stays as it is. If the chosen one does not go back to that revision, the record shows what the list has from it and what the chosen one says, also for a row that the chosen one does not name.

**Changes that arrive in the wrong order.** Records can overtake each other: the one that makes a row may wait for a large video while a later one that updates the row is here already. So a change can have to wait:

- It waits while the row it updates is not here yet, or while the change before it has not been dealt with: carried out, dropped, or passed over because an edit of its record has changed the row already. Each own change raises `__version` on the device by one, so the change before it is the one of the same `branchId` whose `baseVersion` is one lower. The first of a branch has a `baseVersion` equal to `trunkVersion`, or 1 if the device made the row itself and `trunkVersion` is empty. An edit does not raise `__version` for a row that a revision has named to which the edit goes back through `deprecatedID`. No other revision makes a difference to that: not one that somebody has made on the website meanwhile, and not an edit of the same device that was put aside before it made this one from the record again.
- Changes in a quarantined record wait until it leaves quarantine: a person accepts it, or, with `original_missing`, the original arrives. If a person refuses the record, its changes are dropped.
- After 5 days a waiting change is shown to a person, who carries it out or drops it. Carrying out an update of a row that does not exist makes the row; the person gives a label if the change has none.
- A change that arrives after a later one of its branch was carried out sets only the properties that the later one did not change. As long as a change before the later one is missing, nobody knows what that one changed; then every property counts that it names, also one that it empties or puts back to its earlier value. The same holds for a record that makes a row which a person has made meanwhile by carrying out a later change.
- A change to a row that was deleted on the server is shown to a person at once.
- So is a change to a row that the list does not give to this person's devices, as the row is when the change arrives. It is not dropped, because the device may have had the row before it was given to somebody else. If only the person's own records have moved the row out of their sight, for example into another area, their changes go on being carried out. The rules are those of the list and of the person's role; whether a form that uses the list is still open does not matter.

The record itself is never held back.

A correction that somebody makes on the website is measured by their own right to change rows of the list, for the row as it is and as it would become. Beyond that, the change waits for a person who has the right. If the list takes new rows only from approved records, a new row that somebody corrected waits for the approval like any other; whoever approves the record must then have the right, or it goes on waiting for somebody who has. A new row that the correction names as the device had sent it is not measured, and a new row belongs to the person whose record asked for it first, whoever corrects it.

**Two people changed the same row.** The server compares property by property. A property counts as changed only if its value differs from what the device showed: the server's version `trunkVersion` with the earlier changes of the same `branchId` on top, also those that a person has dropped or that were passed over for an edit. Where a person has chosen a revision that goes back to one that does not count, what it only repeats of that one is as old as that one: it is compared with what the device had shown then, and what the device changed in the row after that stays. This holds for changes with the same `branchId`. What the revision says anew is compared with what the device showed when it was made; but a value that the device showed only because of a revision that does not count has to be brought all the same. A revision that goes back to one that has named the row does not raise `__version` on the device, so a change of another record with the same `baseVersion` was made after it. For a row the device made itself, `trunkVersion` is empty and the values it was made with take its place. If the server does not have that version, because it was restored from a backup, every property in the change counts as changed and the row is marked for a person. After a restore the server therefore goes on counting rows from a number no device can have seen, for example the old one plus 1,000,000. Different properties: both changes are kept. The same property: the change that arrives later counts, unless the list says that the stored value stays; either way both values are kept and the row is marked for a person to look at. It is not marked if the row has the very value that the device showed, whoever set it. It is marked also when the change brings another value than an edit that a person has let count and whose record has not arrived: only the record says what the device showed. If the person has refused the edit, its values are not in the row, and the change is not marked on its account; until the record arrives, every property that the edit named counts as changed. Nothing is lost, and no record is refused because of it.

### Files

`GET /osp/v1/blobs/{sha256}` with `Range` support. Allowed only while an object the device may see refers to it. The device checks the hash before use.

## 5. Push

### Package manifest

JWS kind `package`, signed with the device record key:

```json
{
  "v":1,"site":"…","package":"<uuid>","kind":"submission","device":"…","account":"…",
  "seq":41,"prev":"<hash of the previous manifest, empty for the first>","iat":1798262400000,
  "form":"…","version":"…","instance":"uuid:…","replaces":"uuid:…",
  "mode":"sealed",
  "content":{"sha256":"…","size":4312},
  "files":[{"sha256":"…","size":484211}]
}
```

A manifest contains nothing a relay should not see: no answers, names or file names. `form` and `version` are the `id` and the `version_id` of the form item; `instance` is the record's `instanceID`, in which a form that makes it from an answer puts that answer; `iat` is the device's clock. `replaces` is present only for an edit of an earlier record. `files` may be empty but not absent, and names no file twice; `content` is not in it.

The server notes `iat` as the time the record was completed. When the device's clock is far off at the time of sending (section 2), it takes the same difference off. A time that still cannot be right counts as unknown.

`seq` starts at 1 and grows by 1; with `prev` it forms a chain per device. A missing number, one used twice and one that does not follow the one before are counted and shown to the administrator, and never block. Packages may arrive in any order.

`mode` is `sealed`, or `e2ee` for content only the organisation's key opens. It says so of this package alone: a form can change to `e2ee` after a record was sent, and then the record's edit is `e2ee` and the record is not. For `e2ee` the server knows an attachment only by the hash of its sealed file; its name and type are in the sealed content.

### Sending

`POST /osp/v1/packages`

```json
{"packages":[{"manifest":"<JWS>","content":"<base64url of the sealed content, optional>"}]}
```

At most 50 packages and 2 MiB per request. Sealed content up to 512 KiB may be sent inline; larger content is uploaded like any other file. The answer has one entry per package, in the same order:

```json
{"results":[
  {"package":"…","state":"complete","receipt":"<JWS>"},
  {"package":"…","state":"incomplete","missing":[{"sha256":"…","size":484211,"have":262144}]},
  {"package":"…","state":"failed","code":"busy"}
]}
```

There are no other states. `complete` means only that there is a receipt, whatever its `status`, also `rejected`; the device decides by the receipt alone. `failed` means that the server could not deal with this package now. Nothing is wrong with it, the others are not affected, and it is sent again later. Inline content that does not have the hash in the manifest is passed over and stays `missing`.

Sending the same package again is always safe and returns its present state. That is also how a device asks "did it arrive?".

`PATCH /osp/v1/packages/{package}/blobs/{sha256}` with `Upload-Offset: <bytes already there>` and up to 4 MiB of raw bytes. Answer `{"have":524288,"state":"incomplete"}`, or `state` `complete` with the `receipt` when this was the last missing byte. A wrong offset gives `409` `wrong_offset` with the true `have`, from where the device goes on. `have` can become smaller, even 0: a file whose hash is wrong when complete is thrown away, and so is one the server's disk has damaged. Other errors: `offset_invalid` and `too_long` (`400`, more bytes than the manifest says), `too_large` (`413`), `not_found` (`404`: the package was never announced by this device, so it sends the manifest first).

### Receipt

JWS kind `receipt`:

```json
{"v":1,"site":"…","device":"…","package":"…","manifest":"<hash of the manifest>","status":"accepted","reason":"","instance":"uuid:…","at":1798262400000}
```

About something that is no signed message, `package` and `manifest` are empty.

The device acts on a receipt only when it is signed by a trusted key of the pinned site, `v` is 1, `site` is that site, `device` is the ID under which it sent the package (for the outbox of an earlier enrolment, the old ID), `package` is the package it asked about, and `manifest` is the hash of the manifest it sent. Anything else is ignored, and the package stays in the outbox. `device` names the device whose signed request is answered, so a refusal given to one device means nothing to another.

| Status | Meaning | Device then |
|---|---|---|
| `accepted` | Record and every file are durably stored | Marks as sent |
| `duplicate` | The same content was already here | Marks as sent |
| `quarantined` | Stored, but a person must look | Marks as sent, shows the reason |
| `rejected` | Not stored and never will be under this package ID | Keeps it, shows "Needs attention" |

Reasons with `quarantined`:

| Reason | Meaning |
|---|---|
| `access_lost` | The account may no longer fill in this form, but once had a role in the project |
| `bad_record` | The content opens, but the record breaks `xform-profile.md` or is not the one the manifest names. Its text is kept |
| `unexpected_encryption` | End-to-end encrypted, but the form is not |
| `not_encrypted` | The server could open it, although the form is end-to-end encrypted |
| `device_revoked`, `account_disabled` | See section 2 |
| `form_deleted` | The form was deleted after this record was begun |
| `original_missing` | An edit of a record this server does not have (yet). It is joined to it when the original arrives, unless too much waits for it (section 8). It is joined too if a person has accepted it meanwhile, but not after one has refused it. If a person has chosen between several waiting edits, that choice stays. An edit brought back from the bin after the original has arrived counts only once a person chooses it |
| `too_many_edits` | An edit of an edit that was set aside because too many had waited for the same record (section 8). It is not joined by itself |
| `record_deleted` | An edit of a record that lies in the bin of this server |
| `edit_not_allowed` | An edit of a record this account may not, or no longer, edit |
| `file_missing` | An edit names a file of an earlier revision that the server does not have |
| `same_instance` | Another record with this `instance` is here. It came from another account, or at least one of the two is end-to-end encrypted and the server cannot compare them |

If more than one is true, the receipt names one, in this order: about the record itself (`bad_record`, `unexpected_encryption`, `not_encrypted`), about the sender (`device_revoked`, `account_disabled`, `form_deleted`, `access_lost`), and then the rest.

Two other statuses can have a reason too, which the app may show and need not: `accepted` with `conflict` (rule 4: somebody else changed the record first, and a person settles it), and `duplicate` with `deleted` (this record was deleted here for good, and is not stored again).

Reasons with `rejected`:

| Reason | Meaning |
|---|---|
| `bad_signature` | Not signed by this device's record key |
| `bad_manifest` | The manifest breaks this section, or names another site, device or account |
| `too_large` | Over a fixed limit in section 8. (A file over the administrator's own, lower limit is answered with `413` `too_large` for that file; the package stays incomplete and can be finished when the limit is raised) |
| `unknown_form` | This server never published such a form or version |
| `not_allowed` | The account may not fill in this form and never had a role in the project |
| `cannot_open` | The content or a file is not sealed to this server, or is damaged |
| `bad_content` | The sealed content breaks `crypto-v1.md`, section 3, or a file is not the one it names |
| `hash_conflict` | The `instance`, or the package ID, was already used for something else |

More reasons can be added; an app shows one it does not know as "Needs attention". A receipt is handed out only after the database commit and file sync have finished, and asking again gives a receipt with the same content, signed anew if the server's key has changed. (Only `bad_signature`, `bad_manifest`, `too_large` and a package ID used before are answered anew each time, since nothing is stored under a name that is not certain.) Only a signed `rejected` receipt is final; any other failure is tried again.

### Rules on the server

1. The signature key belongs to this device; the account and device match; the site is this site. A package ID counts only together with the device that signed the manifest: the same ID from another device is another package.
2. The account holds `submission.create` for the form. If it no longer does but has, or ever had, a role that opens the project, quarantine: the device's clock proves nothing, so a person decides. Otherwise reject.
3. The same `instance` with the same plain content is a `duplicate`. *The same plain content* means: `instance` in the content document is equal byte for byte, and so is the set of (`name`, `sha256`) of its files. `blob`, `type` and `client` are not compared, because sealing again changes them. The same `instance` with different content is `rejected` with `hash_conflict` if it comes from the same account; from another account it is quarantined with `same_instance`. For end-to-end encrypted records the hash of the sealed content is compared; if it differs, the record is quarantined with `same_instance`.
4. `replaces` names the revision the edit was made from, that is the one whose answers were on the device. If it is not the one that counts now, the edit is stored as a revision marked *conflict* for a person to settle; it is not lost. Its changes to shared lists wait until then. `instance` and `replaces` must be the `instanceID` and `deprecatedID` in the record; otherwise it is a `bad_record`.
5. A record of any version this server published is accepted, whatever has become of the form since: open, closing or closed.
6. Sealed content is opened, checked against `crypto-v1.md` and `xform-profile.md`, and stored re-encrypted for storage. A record that opens but breaks the profile is quarantined, not thrown away. Content that is not even the document described in `crypto-v1.md` is rejected, and the device keeps it.
7. End-to-end content is stored as received, after its hashes were checked.
8. What has not been opened yet lies on the server only in the sealed form it came in. Plain files are never written to its disk.

## 6. Check-in

`POST /osp/v1/checkin` after a sync: `{"app":"0.1.0","os":"…","unsent":3,"oldest_unsent":1798000000000,"drafts":2,"free_bytes":…,"commands":[{"id":"…","result":"done"}]}`. Answer `204`. Every field may be left out; the server then keeps what it was told before. Shown to administrators, so an office can see who still holds unsent records.

### Commands

A command is on every page of a pull, on top of `limit`, until the device has reported on it. The device carries it out once, by its ID, and reports the `result` in `commands` at a check-in: `done`, `failed`, or another short word (`a-z 0-9 _`, at most 40 characters; anything else counts as `failed`). Reporting twice does no harm.

| Type | The device |
|---|---|
| `lock` | Locks the app at once. The PIN opens it again. An app that is locked already reports `done` |
| `wipe` | `{"type":"wipe","records":"send"}` or `{"type":"wipe","records":"drop"}`. At once deletes what belongs to this device ID: the data key, forms, lists, drafts and records already sent. With `send` it keeps the outbox and what is needed to hand it in: the request key, the server's address, the trusted signing key, `tls` and `iat` of the newest descriptor (section 3), and the key for the project, `xml_form_id` and `version` of each record (`crypto-v1.md`, section 4). With `drop` it deletes the outbox too, and keeps the request key only until its report was answered with `204`. Then it reports `done`, and the server revokes the device. Notes about the order itself are not worth waiting for: a device without room for them deletes first, and the order comes again if it could not note its result. What is left are finished records, sealed so that the device itself cannot read them. It goes on sending them as a revoked device (section 2), and deletes each one when it has a trusted receipt for it, also a `rejected` one, except with the reasons `unknown_form` and `not_allowed` ("Keeps it" in section 5 does not count for the others after a wipe). A `401` deletes nothing here either. While records are left it asks for commands at every sync, so a later `wipe` with `drop` still reaches it. When the outbox is empty, the keys go too |
| `resend` | Sends every record it still holds that was finished after `since` (milliseconds, 0 for all) once more: the very same package where it still has it and it was made under the present device ID, otherwise a new one (section 2). `since` is a time of the server. A device whose clock differs from the `time` of the page allows for that, and also sends a record whose own time cannot be right, because it lies in the future or before the device was enrolled: too much rather than too little. What the server already has comes back with its old receipt or as `duplicate`. An end-to-end encrypted record is never sealed again, since that gives other bytes: it is sent as the same package, or after a new enrolment with a new manifest around the same sealed files (section 2) |

A new command takes the place of one of the same type that was not reported on.

## 7. Values and answers

| Field | Values |
|---|---|
| `kind` of a package | `submission` |
| `mode` | `sealed`, `e2ee` |
| `state` in the answer about a package | `complete`, `incomplete`, `failed` |
| `state` of a `submission` item | `received`, `has_issues` (the person should correct it), `approved`, `rejected` |
| `capabilities` | the names in `server/internal/authz/catalogue.go`; an app needs only `submission.create` and `submission.edit` |
| `media_network` | `any`, `wifi` |

An app shows a value it does not know as unknown. It never crashes and never deletes anything because of one.

An error looks like this: `{"status":409,"code":"wrong_offset","title":"…","have":262144}`.

| Route | Answers other than success, apart from `401`, `408`, `429` and `503` |
|---|---|
| `GET /hello`, `GET /site` | none |
| `POST /enrol` | `400` `json_invalid`; `400` `cannot_open` (not sealed to this server; the device gets the descriptor again); `409` `key_in_use`; `410` `code_invalid` |
| `GET /pull` | `400` `limit_invalid` |
| `GET /blobs/…` | `404` `not_found`; `416` `range_invalid` with `Content-Range: bytes */<size>` |
| `POST /packages` | `400` `json_invalid`; `413` `too_large` for the whole request. Everything about one package is in its own entry of the answer |
| `PATCH …/blobs/…` | `400` `offset_invalid`, `too_long`; `404` `not_found`; `409` `wrong_offset`; `413` `too_large` |
| `POST /checkin` | `400` `json_invalid`; `413` `too_large` |

## 8. Limits

| Thing | Limit |
|---|---|
| Sealed content | 20 MiB |
| One file | 500 MiB, sealed |
| Files in a record | 500 |
| All files of a record and its content together | 10 GiB, sealed |
| Manifest | 256 KiB |
| Body of `packages`, `enrol`, `checkin` | 2 MiB, 32 KiB, 64 KiB |
| Reports on commands in one check-in | 100 |
| Requests per device | 20 a second, bursts of 60 |
| New packages per device | 2 a second, bursts of 5000 |
| Packages being opened | one at a time per device; the others wait their turn. One that takes longer than 15 minutes to open is answered `busy` for the next 30 minutes, and for twice as long after each further attempt, up to a day |
| Edits that wait for one record that is missing | 50 revisions or 32 MiB of answers. What is beyond that is not joined to the record: a person decides about it |
| Incomplete packages | at most 5000 per device, and at most 10 GiB of what has arrived of them, or 1 GiB once the device or its account was cut off (`429` `too_many_open`). The one of which most has arrived does not count for those bytes and is never refused for them, so it can always be finished. Kept 30 days without progress, then their partial files are removed. The device can still send them |
| Wrong enrolment codes from one address | bursts of 20, then one every 30 seconds |

**Waiting after a failure.** The first failure is followed by a wait of 30 seconds, and every further one in a row by a wait twice as long, up to 6 hours, with 20% random spread and never shorter than `Retry-After`, which `429` and `503` carry. Progress ends the row, so that the next failure counts as the first: a receipt, or a piece of a file or a page with news that had not arrived before. A wait also ends, and the row with it, when the person presses "Send now", when the connection becomes good, and when it is at least fair for the first time since the app was opened, since the system reported another network, or since a check in which fewer than 2 of the 3 probes came back.

In detail:

- What waits is what failed. When the connection breaks, everything waits. When the server takes no records (`408`, `429` `too_fast`, `503` or another `5xx`), only sending them waits, and news and orders go on; news are then no progress for sending. When the server cannot give news (a `5xx` other than `503`), only they wait, and finished records go on. When the failure is about one record or one file, that one waits.
- What did not get through goes in smaller requests next time: after a broken connection, `408` and `504` in about half the size, down to 64 KiB. The size doubles again when a request shows that twice as much would go within ten seconds; but for 15 minutes nothing goes that is as large as what did not get through, or a line that cuts every long request would lose one of two for ever. The app remembers the size and what did not get through when it is closed, or somebody who opens it for a few minutes at a time would spend them on requests that are too large. When the system reports another network, larger ones may go again at once, but step by step as before. A package goes with its content in one request only if that is no larger than this size; otherwise the content follows in pieces. This is so for a request with several records as well as for pieces of files, small and large, and in both directions. After a `413` that is not in the server's own words, which a proxy in front of the server may answer, the same goes again at once in half the size, and nothing larger is sent until the app is opened anew. The server's own `413` `too_large` is about that file, however small its pieces are: only its record waits.
- Failed uploads make the connection look worse, and some minutes later better again (`stability-v1.md`). That does not make it fair for the first time, which is why the rule speaks of probes there. Nor is a new guess of the system at the speed of the same network another network. Where the system starts the app by itself to work in the background, that does not count as opening it.
- A file that the server threw away when it was complete is no progress for its record, however often all of it arrives: each time doubles the wait of that record.
- When a request with several packages fails as a whole although the connection works, each of them goes in a request of its own until the server has answered for it, whatever the answer, and then together with others again. Otherwise a line that breaks now and then would never get past the manifests to the files.
- Checks of the connection go on during a wait.
