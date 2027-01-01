<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Forms by link, version 1

A form can be filled in by people who have no account: they open a link or scan a QR code. This page fixes what the server, the page in the browser and any other program that opens such a link exchange. [Decision 0016](../docs/decisions/0016-forms-by-link.md) says why it works this way.

Whoever answers uses `/public/v1`. The office makes and looks after links over `/api/v1`; those types are the ones of the Go code. JSON in requests is read strictly: an unknown field is an error. In answers a receiver ignores fields it does not know. Times are milliseconds since 1970 by the server's clock, 0 for none. Errors are problem documents (RFC 9457) with a `code`; section 7 lists them.

## 1. The link

`https://<server>/f/#<token>` or `https://<server>/f/#<token>?<more>`

- `<token>` is 16 random bytes as base64url, 22 characters. It is the whole right to answer, so treat it like a key: whoever has it can use it.
- Everything after `#` stays in the browser. It reaches neither the server's log nor a proxy's.
- `<more>` is written like a query (`application/x-www-form-urlencoded`):
    - `lang=bn` chooses the language of the page and of the form, if the form has it.
    - `d[<question>]=<value>` gives a first answer. `<question>` is the path of the question in the form: `d[name]`, `d[household/village]` or `d[/data/household/village]`. The value is written as a record holds it. At most 100 of them. They act like a default value: a calculation in the form still wins. A question that the form does not have is passed over.

Each request names the token in a header, never in the address: `Authorization: Link <token>`.

## 2. What a link can be

| `mode`   | Meaning                                                                                                   |
| -------- | --------------------------------------------------------------------------------------------------------- |
| `open`   | Anyone, as often as they like                                                                             |
| `once`   | Anyone, once from one browser. This helps against mistakes, not against someone who wants to answer twice |
| `person` | One link per person, made from the rows of a shared list. The server takes one record for each            |

| Setting                     | Values                                                                                                                                                |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `opens_at`, `closes_at`     | From when until when. 0: no limit                                                                                                                     |
| `max_records`               | The link stops after this many records. 0: no limit                                                                                                   |
| `per_hour`                  | How many records one network address may send in an hour: 1 to 10,000; 60. A school or an office often shares one address                             |
| `question`                  | A small sum that has to be solved before answering, against programs that fill in forms by themselves                                                 |
| `keep_drafts`               | Whether the browser may keep unfinished answers                                                                                                       |
| `share_lists`               | Whether the rows of the shared lists that the form reads go to everyone with the link. Without it, a form that reads a shared list cannot have a link |
| `max_file_mb`               | The largest file for one answer: 1 MiB up to the server's own limit; 20                                                                               |
| `intro`, `thanks`, `follow` | A text before the first question, one after sending, and an `https` page to go on to                                                                  |
| `list`, `prefill`           | With `person`: the shared list, and which of its properties (`label`, `name` for the row's ID, or a property) fills which question                    |

A link is `active`, `paused` or `revoked`. Pausing can be undone, revoking cannot. A link also takes nothing while its form is not open or its project is archived.

## 3. Opening

`GET /public/v1/form`

```json
{
    "site": "Test Trust",
    "mode": "open",
    "title": "Household visit",
    "intro": "…",
    "thanks": "…",
    "follow": "",
    "closes_at": 0,
    "keep_drafts": true,
    "answered": false,
    "form": {
        "name": "Household visit",
        "xml_form_id": "household",
        "version_id": "…",
        "version": "3",
        "xform": { "sha256": "…", "size": 20480 },
        "files": [
            {
                "name": "logo.png",
                "type": "image/png",
                "sha256": "…",
                "size": 900
            },
            { "name": "villages.csv", "list": true }
        ]
    },
    "seal": { "mode": "sealed", "recipients": ["age1pq…"] },
    "limits": { "file": 20971520, "record": 104857600 },
    "prefill": { "name": "Rina Das" },
    "pass": "…",
    "sum": null
}
```

- `seal.mode` is `sealed` (to the server's keys) or `e2ee` (to the organisation's own; the server cannot read the answers).
- `answered` is true when a `person` link has been used. Then there is no `form` and no `pass`.
- A `person` link whose row was deleted from the list opens no more (`link_unknown`). Whoever had opened it before can still send.
- `pass` belongs to every record that is sent. If `question` is set there is none yet, but a `sum`: `{ "a": 7, "b": 4, "ticket": "…" }`. The browser sends `{ "ticket", "answer": 11 }` to `POST /public/v1/pass` and gets `{ "pass": "…" }`, or `sum_wrong` and a new `sum` with it. A ticket works once and for 30 minutes.
- A pass is good for 30 days. One that was given out while the link was open is good for another 24 hours after `closes_at`, so that nobody who has begun loses the answers. A pass that was earned with a sum is good for ten records.

`GET /public/v1/files/<sha256>` returns the form and its files. `GET /public/v1/lists/<name>` returns the rows of a shared list as CSV: `name`, `label`, `__version`, then the properties.

## 4. Sealing

The browser makes the content of [crypto-v1.md](crypto-v1.md), section 3 (`obhijatra-content/1`), and seals it and each file to every one of `seal.recipients`, exactly as a device does. There is no signature: nobody knows who answers. So a finished record that waits for a connection can be read by nobody who gets hold of the browser's storage.

## 5. Sending

Each file first, then the record.

`PUT /public/v1/files/<sha256 of the sealed file>` with the sealed bytes and the header `Obhijatra-Pass: <pass>` answers `{ "receipt": "…" }`. The server keeps such a file for a day. Sending it again does no harm.

`POST /public/v1/records`

```json
{
    "pass": "…",
    "instance": "uuid:…",
    "version_id": "…",
    "mode": "sealed",
    "content": "<sealed content, base64url>",
    "files": ["<receipt>"],
    "finished_ago": 1200
}
```

- `mode` is `seal.mode` from the time when the content was sealed. If the form has changed to the other one since, the record is held for a person to look at.
- `content` is at most 6 MiB before base64url. `files` are the receipts of all files that the content names. `finished_ago` says how many milliseconds ago the person finished; the server works out the time from it, because the clock of a visitor may be wrong.
- The answer is `{ "status": "accepted" }`, `duplicate` (the same record was here already) or `held` (it is kept, and a person looks at it first). After each of the three the browser deletes its copy. After any error it keeps it.
- The same `instance` with the same content can be sent again and again; it counts once.
- Files whose receipts are too old are named by `files_missing` and are sent again.

A record that came by a link has the source `public` and names the link; with `person` also the row. What it asks of a shared list waits for a person's word.

## 6. What is kept about whoever answers

The answers, when they came, by which link, and with `person` for which row. Nothing else: no network address, no name of a browser, no cookie. Limits for an address are kept in memory only. The browser keeps finished records until the server has them (sealed), and with `once` a note that it has answered. With `keep_drafts` it also keeps, for at most 30 days after the last use, unfinished answers (not encrypted) and a copy of the page, the form, its files and the first answers of the link, so that the form opens again without a connection. Without `keep_drafts` none of that stays.

What waits is sent while a page of a link is open, whichever link that is. A closed page sends nothing.

## 7. Problems

| `code`              | Status | Meaning                                                                          |
| ------------------- | ------ | -------------------------------------------------------------------------------- |
| `link_unknown`      | 404    | There is no such link, or it was revoked                                         |
| `link_paused`       | 403    | Not now; perhaps later                                                           |
| `link_early`        | 403    | It opens at `opens_at`, which the answer holds                                   |
| `link_closed`       | 410    | Its time is over, or its form is closed                                          |
| `link_full`         | 410    | It has as many records as it may                                                 |
| `already_answered`  | 409    | A `person` link was used for another record                                      |
| `pass_needed`       | 403    | The pass is missing, too old or used up; ask `GET /public/v1/form` for a new one |
| `sum_wrong`         | 422    | A new sum comes with it                                                          |
| `files_missing`     | 409    | `files` lists the places in the request whose receipts no longer hold            |
| `record_invalid`    | 422    | The content cannot be opened or breaks the contract                              |
| `version_unknown`   | 409    | The form has no such version                                                     |
| `too_large`         | 413    | A file or the record is over the limit                                           |
| `too_fast`          | 429    | This address has sent as much as it may; `Retry-After` says when to come back    |
| `busy`, `disk_full` | 503    | Try again later                                                                  |

A request that is not as this page says gets one of `json_invalid`, `json_needed`, `length_needed`, `not_found`, `too_slow`, `cross_site`, and a fault of the server `internal`. After `too_fast`, `busy`, `disk_full` and `link_early` the header `Retry-After` says in seconds when to try again.
