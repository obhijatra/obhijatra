<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Forms by link, version 1

A form can be filled in by people who have no account: they open a link or scan a QR code. This page fixes what the server, the page in the browser and any other program that opens such a link exchange. [Decision 0019](../docs/decisions/0019-forms-by-link.md) says why it works this way.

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
| `per_hour`                  | How many records one network address may send in an hour: 1 to 10,000; 60. A school, an office or a mobile network often shares one address            |
| `question`                  | A small sum that has to be solved before answering, against programs that fill in forms by themselves                                                 |
| `keep_drafts`               | Whether the browser may keep unfinished answers                                                                                                       |
| `share_lists`               | Whether the rows of the shared lists that the form reads go to everyone with the link. Without it, a form that reads a shared list cannot have a link |
| `max_file_mb`               | The largest file for one answer: 1 MiB up to the server's own limit; 20                                                                               |
| `intro`, `thanks`, `follow` | A text before the first question, one after sending, and an `https` page to go on to                                                                  |
| `list`, `prefill`           | With `person`: the shared list, and which of its properties (`label`, `name` for the row's ID, or a property) fills which question                    |

A link is `active`, `paused` or `revoked`. Pausing can be undone, revoking cannot. A link also takes nothing while its form is not open or its project is archived. A shared list cannot be deleted while a link that was not revoked is for its people, unless the form of that link was deleted.

Every limit for an address and an hour is for one link, so what somebody does with one link uses up nothing of another. Two things count for an address across all links. One is what is on its way at one moment: at most 32 files at a time, and 64 MiB for records. Whoever comes later gets `busy` and tries again. The other is files that no record has used yet, see section 5. Besides its records, an address may in an hour open the form with all its files, try a sum and try to send four times as often as `per_hour` says, and 40 times in any case. It may send as many bytes as `per_hour` records of 10 MiB have, and never less than two of the largest records.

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
- A `person` link whose row was deleted from the list opens no more (`link_unknown`), and gives out neither files nor lists. Whoever had opened it before can still send.
- In `prefill`, numbers, dates and times have the digits 0 to 9, also when the list has Bangla ones.
- `pass` belongs to every record that is sent. If `question` is set there is none yet, but a `sum`: `{ "a": 7, "b": 4, "ticket": "…" }`. The browser sends `{ "ticket", "answer": 11 }` to `POST /public/v1/pass` and gets `{ "pass": "…" }`, or `sum_wrong` and a new `sum` with it. A ticket works once and for 30 minutes.
- A pass is good for 30 days. One that was given out while the link was open is good for another 24 hours after `closes_at`, so that nobody who has begun loses the answers. While that holds, `link_closed` says so with `"begun": true`, and with `until` when it ends. A browser then lets its person go on with unfinished answers, with the pass and the `seal` from before, and begins nothing new. A pass that was earned with a sum is good for ten records.

`GET /public/v1/files/<sha256>` returns the form and its files, also those of an earlier published version, for whoever began with that. Without `keep_drafts` they come with `Cache-Control: no-store`. `GET /public/v1/lists/<name>` returns the rows of a shared list as CSV: `name`, `label`, `__version`, then the properties.

## 4. Sealing

The browser makes the content of [crypto-v1.md](crypto-v1.md), section 3 (`obhijatra-content/1`), and seals it and each file to every one of `seal.recipients`, exactly as a device does. There is no signature: nobody knows who answers. So a finished record that waits for a connection can be read by nobody who gets hold of the browser's storage.

## 5. Sending

Each file first, then the record. Both need the header `Obhijatra-Pass: <pass>`.

`PUT /public/v1/files/<sha256 of the sealed file>` with the sealed bytes answers `{ "receipt": "…" }`. The server keeps such a file for a day, but where there is no room for all only until nothing of its record has come from the same network address for two hours. Sending it again does no harm, and the time begins anew. Two headers say to what a file belongs: `Obhijatra-Record: <mark of the record>`, a UUID that the browser makes up for each record, without which the file counts as the only one of its record, and `Obhijatra-Rest: <bytes>`, how many bytes of files without a receipt the same record brings after this one, 0 if it is missing. The server takes no files that no record can follow: a link that is full answers `link_full`, and one that its person has used `already_answered`. The record may have arrived all the same, and only the answer got lost. So the browser then sends the record with an empty text for each such receipt, and goes by the answer to that.

Files that no record has used yet may take up only a part of the disk: half of what links may fill at all, half of that by one link, and half of either from one network address. Where that is less than two records of the largest size, it is as much as those two. One address never gets more than half of the room that is there at the moment. There are also at most 100,000 such files, divided in the same way; each counts as 64 KiB or more. The server takes a file only where there is room for the bytes of the whole rest of its record. So of many who send at the same moment some get through completely, and the others get `disk_full` and try again. Where there is no room, the oldest files make way: those of whose record nothing has come for two hours, so a record may take as long as its line needs; and those that an address has beyond its share, because the disk has filled up since, when somebody else needs the room. A record never pushes out its own that came from the same address. Every file stays for at least ten minutes. A record that comes too late for one of its files gets `files_missing`, and the browser sends the file again, now or a little later.

`POST /public/v1/records`, with the same `Obhijatra-Record` as its files:

```json
{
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
- `instance` is the `instanceID` of the record. Most are `uuid:` and a random number, but a form may make its own from an answer, such as a name, and then two people can have the same.
- The same `instance` with the same content can be sent again and again; it counts once. A record that is here already is a `duplicate` whatever else has changed: also when the link takes nothing more, and when its files are missing in the request. Only a pass that still holds and a link that was not revoked are always needed.
- The same `instance` with other content is a record of its own, because nobody knows who answers. It is kept, and a person looks at both. The answer is `accepted` and says nothing of this, or a stranger could find out by guessing who has answered. Whoever guesses all the answers of a record still gets `duplicate`.
- Files whose receipts are too old are named by `files_missing` and are sent again.

A record that came by a link has the source `public` and names the link; with `person` also the row. What it asks of a shared list waits for a person's word.

## 6. What is kept about whoever answers

The answers, when they came, by which link, and with `person` for which row. Nothing else: no network address, no name of a browser, no cookie. Limits for an address are kept in memory only. The browser keeps finished records until the server has them (sealed), then the number of each for 30 days, so that another tab does not take it for a deleted one, and with `once` and `person` a note that it has answered. With `keep_drafts` it also keeps unfinished answers (not encrypted) and a copy of the page, the form, its files and the first answers of the link, so that the form opens again without a connection. Nothing runs in a browser whose page is closed: what nobody has used for 30 days goes when a link of this server is opened there again, and until then it stays. Without `keep_drafts` none of that stays.

A browser that has no room, or that keeps nothing at all, still opens the form and sends the answers. The page then holds the finished record itself until the server has it, and says that it has to stay open. If somebody closes it before, a `once` link is not used up, and where unfinished answers could be kept, they are still there.

Whoever answers can delete what waits. What is on its way then is stopped. When all of a record had left before an answer came, the page says that the office may have it.

What waits is sent while a page of a link is open, whichever link that is. A closed page sends nothing.

## 7. Problems

| `code`              | Status | Meaning                                                                          |
| ------------------- | ------ | -------------------------------------------------------------------------------- |
| `link_unknown`      | 404    | There is no such link, or it was revoked                                         |
| `link_paused`       | 403    | Not now; perhaps later                                                           |
| `link_early`        | 403    | It opens at `opens_at`, which the answer holds                                   |
| `link_closed`       | 410    | Its time is over, or its form is closed; `begun`: see section 3                  |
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
