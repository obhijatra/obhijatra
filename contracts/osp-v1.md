<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Obhijatra Sync Protocol (OSP), version 1

Between a device (phone app or web collection app) and a server. All paths start with `/osp/v1`. HTTPS is required except on `localhost`. Bodies are JSON unless stated. Responses carry `Cache-Control: no-store`.

## 1. Hello

`GET /osp/v1/hello` needs no identity and stays under 1 KB. It is also the probe for the connection check.

```json
{"osp":[1],"site":"<site id>","name":"Test Organisation","fingerprint":"<kid>","time":1798262400000,"nonce":"<opaque>"}
```

A nonce is valid for 10 minutes. Any response may carry a fresh one in the header `Obhijatra-Nonce`; the device then uses the newest.

## 2. Signed requests

Every other request carries `Obhijatra-Request: <JWS>` of kind `request`, signed with the device request key:

```json
{"m":"POST","u":"/osp/v1/packages","n":"<nonce>","j":"<random, 128 bits>","t":1798262400000,"b":"<sha256 of the body, base64url; absent if no body>"}
```

- `u` is the path with its query exactly as sent.
- The server finds the device by `kid`, and refuses unknown, revoked or locked devices.
- `j` may be used once within the life of the nonce.
- `t` is the device clock. It is recorded, never used to refuse; field devices have wrong clocks. If it is more than 2 days from the server's time the response carries `Obhijatra-Clock-Skew: <milliseconds>` and the app tells the person.

Failures are `401` with a problem document whose `code` is `nonce_expired` (retry once with the new nonce in the response), `bad_signature`, `unknown_device`, `device_revoked` or `account_disabled`. An unsigned `401` never makes a device delete anything.

## 3. Enrolment

The administrator creates a single-use code: 10 characters from `0123456789ABCDEFGHJKMNPQRSTVWXYZ`, valid 24 hours by default. It is shown as text (`7KQ2M-X4T9B`) and as a link and QR code:

```
https://<server>/collect/#e=7KQ2MX4T9B.<site fingerprint>
```

The part after `#` never reaches the server's logs.

`POST /osp/v1/enrol`, signed as in section 2 with the new request key (its JWK is in the body, so this one request is checked against a key it carries; the code is what grants access):

```json
{
  "code":"7KQ2MX4T9B",
  "request_jwk":{…},
  "enrolment":"<JWS kind enrol, signed by the record key, payload {\"code\":…,\"request_kid\":…,\"record_jwk\":{…}}>",
  "device":{"platform":"web","os":"iOS 26","app":"0.1.0","model":"iPhone"}
}
```

Response:

```json
{"device_id":"…","account":{"id":"…","name":"Test Collector"},"site":"<JWS kind site>"}
```

Site descriptor payload:

```json
{"v":1,"id":"<site id>","name":"…","url":"https://…","jwk":{…},"seal":["age1pq1…"],"iat":1798262400000}
```

The device checks the descriptor with the `jwk` inside it **and** that this key's thumbprint equals the fingerprint from the link. When the code was typed by hand there is no fingerprint; the app then shows the first 12 characters for the person to compare with the administrator's screen. From then on the key is pinned.

Errors: `code_invalid` (wrong, used or expired; the same answer for all three), `too_many_attempts`.

## 4. Pull

`GET /osp/v1/pull?cursor=<opaque>&limit=<1..1000>` returns what the device may see and has not seen.

```json
{
  "v":1,"site":"…","device":"…","reset":false,"more":false,"cursor":"<opaque>","time":1798262400000,
  "items":[{"kind":"form","id":"…","op":"put","data":{…}}]
}
```

- The response header `Obhijatra-Page: <JWS kind page>` has the payload `{"sha256":"<hex of the body bytes>","j":"<j of the request>","device":"…","iat":…}`. A device applies a page only after checking it.
- Items of a page are applied, and the cursor stored, in one transaction.
- Within one page an object appears at most once, in its newest state. An item with `"op":"delete"` has no `data`; it also means "you may no longer see this".
- `reset: true` means the device's rights changed so much that the server starts again: this page and those that follow until `more` is false are the complete state, and anything not mentioned is removed at the end. Drafts, the outbox and sent records are never removed by a reset.
- No cursor means "from the beginning" and always gives `reset: true`.

### Kinds

| Kind | Data |
|---|---|
| `site` | `{name, languages, policy, descriptor}`; `descriptor` is a new site JWS |
| `account` | `{id, name, capabilities, properties}` of the person using the device |
| `project` | `{name, description, colour}` |
| `form` | see below |
| `list` | `{project, name, title, properties:[…]}` |
| `entity` | `{list, label, version, data:{…}}` |
| `submission` | `{instance, form, state, note, revision, may_edit}`: review results for this account's own records |
| `message` | `{title, body, from, at}` |
| `command` | `{type, …}`: `lock`, `wipe`, `resend` |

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

An attachment with `list` has no file: the device builds it from the entities it holds. `state` is `open` or `closing` (no new records; drafts may be finished and sent). Closed forms are sent as `delete`.

`policy`: `{"pin_min":6,"lock_after_s":900,"max_offline_days":30,"media_network":"any","min_app":"0.1.0"}`.

### Files

`GET /osp/v1/blobs/{sha256}` with `Range` support. Allowed only while an object the device may see refers to it. The device checks the hash before use.

## 5. Push

### Package manifest

JWS kind `package`, signed with the device record key:

```json
{
  "v":1,"site":"…","package":"<uuid>","kind":"submission","device":"…","account":"…",
  "seq":41,"prev":"<sha256 of the previous manifest JWS, empty for the first>","iat":1798262400000,
  "form":"…","version":"…","instance":"uuid:…","replaces":"uuid:…",
  "mode":"sealed",
  "content":{"sha256":"…","size":4312},
  "files":[{"sha256":"…","size":484211}]
}
```

A manifest contains nothing a relay should not see: no answers, names or file names. `replaces` is present only for an edit of an earlier record. `seq` and `prev` form a chain per device; a gap is reported to the administrator and never blocks.

### Sending

`POST /osp/v1/packages`

```json
{"packages":[{"manifest":"<JWS>","content":"<base64url of the sealed content, optional>"}]}
```

At most 50 packages and 2 MiB per request. Sealed content up to 512 KiB may be sent inline; larger content is uploaded like any other file. The answer has one entry per package, in the same order:

```json
{"results":[
  {"package":"…","state":"complete","receipt":"<JWS>"},
  {"package":"…","state":"incomplete","missing":[{"sha256":"…","size":484211,"have":262144}]}
]}
```

Sending the same package again is always safe and returns its present state. That is also how a device asks "did it arrive?".

`PATCH /osp/v1/packages/{package}/blobs/{sha256}` with `Upload-Offset: <bytes already there>` and up to 4 MiB of raw bytes. Answer `{"have":524288,"state":"incomplete"}`, or `state` `complete` with the `receipt` when this was the last missing byte. A wrong offset gives `409` with the true `have`. A file whose hash is wrong when complete is thrown away and `have` returns to 0.

### Receipt

JWS kind `receipt`:

```json
{"v":1,"site":"…","package":"…","manifest":"<sha256 of the manifest JWS>","status":"accepted","reason":"","instance":"uuid:…","at":1798262400000}
```

| Status | Meaning | Device then |
|---|---|---|
| `accepted` | Record and every file are durably stored | Marks as sent |
| `duplicate` | The same content was already here | Marks as sent |
| `quarantined` | Stored, but a person must look (for example the account lost access after filling it in) | Marks as sent, shows the reason |
| `rejected` | Not stored and never will be: `bad_signature`, `hash_conflict`, `too_large`, `cannot_open`, `unknown_form` | Keeps it, shows "Needs attention" |

A receipt is made only after the database commit and file sync have finished. Only a signed `rejected` receipt is final; any other failure is tried again.

### Rules on the server

1. The signature key belongs to this device; the account and device match; the site is this site.
2. The account holds `submission.create` for the form. If it did when the record was made but no longer does, quarantine.
3. The same `instance` with the same plain content is a `duplicate`. The same `instance` with different content is `rejected` with `hash_conflict`.
4. `replaces` must name the newest revision of a record this account may edit. If it is no longer the newest, the edit is stored as a revision marked *conflict* for a person to settle; it is not lost.
5. Sealed content is opened, checked against `crypto-v1.md` and `xform-profile.md`, and stored re-encrypted for storage. Content that opens but breaks the profile is quarantined, not thrown away.
6. End-to-end content is stored as received.

## 6. Check-in

`POST /osp/v1/checkin` after a sync: `{"app":"0.1.0","os":"…","unsent":3,"oldest_unsent":1798000000000,"drafts":2,"free_bytes":…,"commands":[{"id":"…","result":"done"}]}`. Answer `204`. Shown to administrators, so an office can see who still holds unsent records.

## 7. Limits

| Thing | Limit |
|---|---|
| Sealed content | 20 MiB |
| One file | 500 MiB, or lower if the administrator says so |
| Files in a record | 500 |
| Requests per device | 20 a second, bursts of 60 |
| Incomplete packages | kept 30 days, then their partial files are removed |

`429` and `503` carry `Retry-After`. Retry waits double from 30 seconds to 6 hours with 20% random spread, and start again when the connection becomes good or the person presses "Send now".
