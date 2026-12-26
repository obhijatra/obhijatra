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
{"osp":[1],"site":"<site id>","name":"Test Organisation","fingerprint":"<kid>","time":1798262400000,"nonce":"<opaque>"}
```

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
- `j` is new for every request, also when one is tried again: 22 to 64 characters from `A-Z a-z 0-9 - _`. It may be used once within the life of the nonce; a second use is answered with `nonce_expired`.
- `t` is the device clock. It is recorded, never used to refuse; field devices have wrong clocks. If it is more than 2 days from the server's time the response carries `Obhijatra-Clock-Skew: <milliseconds>` (the device's clock minus the server's) and the app tells the person.

Failures are `401` with a problem document whose `code` is `nonce_expired` (retry once with the new nonce in the response), `bad_signature`, `unknown_device`, `device_revoked` or `account_disabled`. An unsigned `401` never makes a device delete anything.

**A revoked device, or a device of a disabled account, may still hand in finished work.** `POST /packages`, `PATCH …/blobs/…` and `POST /checkin` go on working for it; its records are stored as `quarantined` with the reason `device_revoked` or `account_disabled`, for a person to decide. Everything else is answered with the `401` codes above, with one exception: while a `wipe` for the device is open, `GET /pull` answers with a page that holds only that command. When revoking a device, the administrator can choose that its records are refused too (a stolen phone); then only the pull of an open `wipe` and the check-in that reports it are answered. The app keeps the old keys of a revoked device as long as records are waiting, also after the person has connected the device again under a new ID.

`429` `too_fast` and `503` `busy` carry `Retry-After` and say nothing about the request itself.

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
- `delete` for a list also removes its entities, which are not named one by one. A list or entity can be deleted that the device does not have.
- Only what belongs to open projects is sent. Closing a project gives a reset without it.

### Kinds

| Kind | Data |
|---|---|
| `site` | `{name, languages, policy, descriptor}`; `descriptor` is a new site JWS |
| `account` | `{id, name, capabilities, properties}` of the person using the device; `capabilities` are those on the whole site, `properties` are texts by name |
| `project` | `{name, description, colour, capabilities}`; `capabilities` are the person's in this project |
| `form` | see below |
| `list` | `{project, name, title, properties:[…]}` |
| `entity` | `{list, uuid, label, version, owner, data:{…}}`: a row of a shared list, see "Shared lists" below |
| `submission` | `{instance, form, state, note, revision, may_edit}`: review results for this account's own records |
| `message` | `{title, body, from, at}`; a complete state holds those of the last 90 days |
| `command` | `{type, …}`: an order to this device, see section 6 |

`form`:

```json
{
  "project":"…","xml_form_id":"household","name":"Household visit","titles":{"English (en)":"…"},
  "version_id":"…","version":"2026122601","state":"open",
  "xform":{"sha256":"…","size":18233},
  "attachments":[{"name":"villages.csv","sha256":"…","size":8112,"type":"text/csv"},
                 {"name":"people.csv","list":"<list id>"}],
  "encryption":{"mode":"sealed","recipients":["age1pq1…"]},
  "settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}
}
```

An attachment with `list` has no file: the device builds it from the rows it holds, see "Shared lists".

`state` is `open` or `closing`; closed forms are sent as `delete`. With `closing` and after `delete` the person cannot begin new records. Drafts of the form can still be finished and sent, with the version they were begun with.

**A new version replaces the old one on the device only when it is complete.** The form item says what the device should have. The device keeps using the newest version whose files are all present and checked. Files still missing are kept as a list on the device and asked for at every sync until they are there, whatever the cursor says. `404` for such a file means: pull first, it may have been replaced.

`encryption.mode` is `sealed` (the server can open the record) or `e2ee` (only the keys in `recipients` can). **The device remembers both for every form.** If `e2ee` becomes `sealed`, or a recipient is added or replaced, the app says so and goes on sealing to the old recipients until the person has accepted the change after comparing the new key's fingerprint (the first 12 hex characters of the SHA-256 of the recipient text) with the key holder. A server that somebody has taken over could otherwise name a key of its own.

`policy`:

| Field | Meaning |
|---|---|
| `pin_min` | Least number of digits of the PIN |
| `lock_after_s` | Seconds without use until the app locks |
| `max_offline_days` | After so many days without a successful pull the store opens only once a pull has succeeded. Finished records can still be sent |
| `media_network` | `any`, or `wifi`: files over 1 MiB wait for a network that is not metered |
| `max_file_bytes` | Largest file a record may hold, measured on the plain file; at most 500 MiB. The app refuses a larger one when it is added |
| `min_app` | Oldest app version that may begin new records. An older one says that an update is needed and still sends what it has |

### The site item, and changing keys or address

`descriptor` is signed by the pinned key; one whose `iat` is older than the stored one is ignored. Records are sealed to the newest `seal` keys of the forms they belong to; the server keeps opening records sealed to earlier keys.

To change the server's signing key, the server first sends a descriptor signed by the old key that also holds `next_jwk`. The device then trusts both. After the first page signed by the new key it forgets the old one. A new `url` is used once `/hello` there returns a trusted fingerprint. If a signing key was stolen or lost, devices must be connected again with new codes.

### Shared lists

The `id` of an `entity` item names the row in this protocol only. `uuid` is the row's ID in forms and records (the entity ID of the ODK specification). `version` grows by one with each change on the server. `owner` is the account that made the row, or empty.

**The file for a form.** For an attachment with `list`, the device builds a table with the columns `name` (= `uuid`), `label`, `__version`, `__trunkVersion`, `__branchId`, and then the list's `properties` in their order. A property a row does not have is empty. Rows are ordered by label, then `uuid`, both compared by code point.

**Changes made offline.** A form that makes or changes rows carries them in the record's XML, as the ODK entities specification says: `baseVersion` is the version the form was filled in with, `trunkVersion` the newest version from the server that the device had seen, and `branchId` a UUID for this device's own run of changes since then. The device shows its own unsent and unanswered changes on top of the pulled rows, and drops each one when the row arrives with a version made after the receipt for its record.

**Two people changed the same row.** The server compares property by property. A property counts as changed only if its value differs from what the device showed. Different properties: both changes are kept. The same property: the change that arrives later counts, unless the list says that the stored value stays; either way both values are kept and the row is marked for a person to look at. Nothing is lost, and no record is refused because of it.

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

A manifest contains nothing a relay should not see: no answers, names or file names. `form` and `version` are the `id` and the `version_id` of the form item; `instance` is the record's `instanceID`; `iat` is the device's clock. `replaces` is present only for an edit of an earlier record. `files` may be empty but not absent, and names no file twice; `content` is not in it.

`seq` starts at 1 and grows by 1; with `prev` it forms a chain per device. A missing number, one used twice and one that does not follow the one before are counted and shown to the administrator, and never block. Packages may arrive in any order.

`mode` is `sealed`, or `e2ee` for content only the organisation's key opens. For `e2ee` the server knows an attachment only by the hash of its sealed file; its name and type are in the sealed content.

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

`failed` means that the server could not deal with this package now. Nothing is wrong with it, the others are not affected, and it is sent again later. Inline content that does not have the hash in the manifest is passed over and stays `missing`.

Sending the same package again is always safe and returns its present state. That is also how a device asks "did it arrive?".

`PATCH /osp/v1/packages/{package}/blobs/{sha256}` with `Upload-Offset: <bytes already there>` and up to 4 MiB of raw bytes. Answer `{"have":524288,"state":"incomplete"}`, or `state` `complete` with the `receipt` when this was the last missing byte. A wrong offset gives `409` `wrong_offset` with the true `have`, from where the device goes on. `have` can become smaller, even 0: a file whose hash is wrong when complete is thrown away, and so is one the server's disk has damaged. Other errors: `offset_invalid` and `too_long` (`400`, more bytes than the manifest says), `too_large` (`413`), `not_found` (`404`: the package was never announced by this device, so it sends the manifest first).

### Receipt

JWS kind `receipt`:

```json
{"v":1,"site":"…","package":"…","manifest":"<hash of the manifest>","status":"accepted","reason":"","instance":"uuid:…","at":1798262400000}
```

The device acts on a receipt only when it is signed by a trusted key of the pinned site, `v` is 1, `site` is that site, `package` is the package it asked about, and `manifest` is the hash of the manifest it sent. Anything else is ignored, and the package stays in the outbox.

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
| `original_missing` | An edit of a record this server does not have (yet). It is joined to it when the original arrives |
| `edit_not_allowed` | An edit of a record this account may not, or no longer, edit |
| `file_missing` | An edit names a file of an earlier revision that the server does not have |
| `same_instance` | End-to-end encrypted, and another record with this `instance` is here. The server cannot compare them |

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

More reasons can be added; an app shows one it does not know as "Needs attention". A receipt is handed out only after the database commit and file sync have finished, and asking again gives the very same receipt. (Only `bad_signature`, `bad_manifest`, `too_large` and a package ID used before are answered anew each time, since nothing is stored under a name that is not certain.) Only a signed `rejected` receipt is final; any other failure is tried again.

### Rules on the server

1. The signature key belongs to this device; the account and device match; the site is this site.
2. The account holds `submission.create` for the form. If it no longer does but has, or ever had, a role that opens the project, quarantine: the device's clock proves nothing, so a person decides. Otherwise reject.
3. The same `instance` with the same plain content is a `duplicate`. *The same plain content* means: `instance` in the content document is equal byte for byte, and so is the set of (`name`, `sha256`) of its files. `blob`, `type` and `client` are not compared, because sealing again changes them. The same `instance` with different content is `rejected` with `hash_conflict`. For end-to-end encrypted records the hash of the sealed content is compared; if it differs, the record is quarantined with `same_instance`.
4. `replaces` names the newest revision of the record that the device knows. If it is no longer the newest, the edit is stored as a revision marked *conflict* for a person to settle; it is not lost. `instance` and `replaces` must be the `instanceID` and `deprecatedID` in the record; otherwise it is a `bad_record`.
5. A record of any version this server published is accepted, whatever has become of the form since: open, closing or closed.
6. Sealed content is opened, checked against `crypto-v1.md` and `xform-profile.md`, and stored re-encrypted for storage. A record that opens but breaks the profile is quarantined, not thrown away. Content that is not even the document described in `crypto-v1.md` is rejected, and the device keeps it.
7. End-to-end content is stored as received, after its hashes were checked.
8. What has not been opened yet lies on the server only in the sealed form it came in. Plain files are never written to its disk.

## 6. Check-in

`POST /osp/v1/checkin` after a sync: `{"app":"0.1.0","os":"…","unsent":3,"oldest_unsent":1798000000000,"drafts":2,"free_bytes":…,"commands":[{"id":"…","result":"done"}]}`. Answer `204`. Every field may be left out. Shown to administrators, so an office can see who still holds unsent records.

### Commands

A command is on every page of a pull, on top of `limit`, until the device has reported on it. The device carries it out once, by its ID, and reports the `result` in `commands` at a check-in: `done`, `failed`, or another short word (`a-z 0-9 _`, at most 40 characters). Reporting twice does no harm.

| Type | The device |
|---|---|
| `lock` | Locks the app at once. The PIN opens it again |
| `wipe` | First sends the finished records it still holds; they are sealed and need no PIN. Then deletes everything of this account, and last reports `done`. The server then revokes the device. If records cannot be sent, it keeps those and tries again |
| `resend` | Sends every record it still holds that was finished after `since` (milliseconds, 0 for all) once more: the very same package where it still has it, otherwise a new one. What the server already has comes back with its old receipt or as `duplicate`. An end-to-end encrypted record is sent only as the same package, since sealing it again gives other bytes |

A new command takes the place of one of the same type that was not reported on.

## 7. Values and answers

| Field | Values |
|---|---|
| `kind` of a package | `submission` |
| `mode` | `sealed`, `e2ee` |
| `state` of a `submission` item | `received`, `has_issues` (the person should correct it), `approved`, `rejected` |
| `capabilities` | the names in `server/internal/authz/catalogue.go`; an app needs only `submission.create` and `submission.edit` |
| `media_network` | `any`, `wifi` |

An app shows a value it does not know as unknown. It never crashes and never deletes anything because of one.

An error looks like this: `{"status":409,"code":"wrong_offset","title":"…","have":262144}`.

| Route | Answers other than success, apart from `401`, `429` and `503` |
|---|---|
| `GET /hello`, `GET /site` | none |
| `POST /enrol` | `400` `json_invalid`; `400` `cannot_open` (not sealed to this server; the device gets the descriptor again); `409` `key_in_use`; `410` `code_invalid` |
| `GET /pull` | `400` `limit_invalid` |
| `GET /blobs/…` | `404` `not_found`; `416` with `Content-Range: bytes */<size>` |
| `POST /packages` | `400` `json_invalid`; `413` `too_large` for the whole request. Everything about one package is in its own entry of the answer |
| `PATCH …/blobs/…` | `400` `offset_invalid`, `too_long`; `404` `not_found`; `409` `wrong_offset`; `413` `too_large` |
| `POST /checkin` | `400` `json_invalid`; `413` `too_large` |

## 8. Limits

| Thing | Limit |
|---|---|
| Sealed content | 20 MiB |
| One file | 500 MiB, sealed |
| Files in a record | 500 |
| Manifest | 256 KiB |
| Body of `packages`, `enrol`, `checkin` | 2 MiB, 32 KiB, 64 KiB |
| Reports on commands in one check-in | 100 |
| Requests per device | 20 a second, bursts of 60 |
| New packages per device | 2 a second, bursts of 5000 |
| Incomplete packages | at most 5000 per device (`too_many_open`); kept 30 days without progress, then their partial files are removed. The device can still send them |
| Wrong enrolment codes from one address | bursts of 20, then one every 30 seconds |

`429` and `503` carry `Retry-After`. Retry waits double from 30 seconds to 6 hours with 20% random spread, and start again when the connection becomes good or the person presses "Send now".
