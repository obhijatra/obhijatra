<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# The API for other programs

Another program, such as a dashboard or a script that runs every night, can read records from an Obhijatra server, review them, and keep shared lists up to date. It asks over `https` with a key, and gets JSON or files. This page shows how. Every address, question and answer is in [`contracts/api-v1.json`](../contracts/api-v1.json), an OpenAPI 3.1 document, which many tools can read. Each server hands it out at `/api/v1/openapi.json`.

To be told when something happens instead of asking again and again, use a webhook: [`contracts/webhooks-v1.md`](../contracts/webhooks-v1.md).

## A key

Whoever has the right "Make keys for other programs" makes a key in their own account on the website. They choose what the program may do, for which project, and until when, which is at most a year away. The website shows the key once. It begins with `obk_`.

A key is like a password. Keep it where only the program can read it, never in a shared file or in the address of a page, and give each program its own. A program can do only what the key names **and** what the person who made it may do at that moment. When that person leaves, or the key is taken back, the next request is refused.

The examples read the key from a variable, so that it does not stay in a script:

```sh
SERVER=https://survey.example.org
read -rs KEY        # paste the key, then press Enter
curl -s -H "Authorization: Bearer $KEY" "$SERVER/api/v1/projects"
```

The answer lists the projects that the key may see. Ask for the forms of one of them in the same way:

```sh
curl -s -H "Authorization: Bearer $KEY" "$SERVER/api/v1/projects/$PROJECT/forms"
curl -s -H "Authorization: Bearer $KEY" "$SERVER/api/v1/forms/$FORM/submissions/fields"
```

The second one lists the questions. A question is called by its path: `visit/age` is the question `age` in the group `visit`.

## Records, page by page

```sh
curl -s -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"records": {"where": {"field": "@review", "op": "eq", "value": "approved"}}, "fields": ["name", "visit/age"], "limit": 200}' \
  "$SERVER/api/v1/forms/$FORM/submissions/query"
```

```json
{
  "rows": [ { "id": "…", "title": "Rina Das", "revision": 1, "review": "approved", "values": { "name": "Rina Das", "visit/age": 41 } } ],
  "cursor": "eyJzIjoi…", "total": 0, "more": false
}
```

(A row has more fields than are shown here.) For the next page send the same again with `"cursor"` from the answer. An empty cursor means that this was the last page. Records come in the order in which they arrived. A program that wants only what is new since its last visit can ask for `{"field": "@updated", "op": "gt", "value": "1798696800000"}`.

One record with all its answers, and one of its files:

```sh
curl -s -H "Authorization: Bearer $KEY" "$SERVER/api/v1/submissions/$RECORD"
curl -s -H "Authorization: Bearer $KEY" -o photo.jpg "$SERVER/api/v1/submissions/$RECORD/files/photo.jpg"
```

The names of the files are in the record. How answers are written is in [`contracts/xform-profile.md`](../contracts/xform-profile.md), section 3.

## Everything as one file

An export takes two requests. The first says what is wanted and gives an ID; the second downloads it, within ten minutes:

```sh
curl -s -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"format": "xlsx", "records": {}, "headers": "labels", "values": "labels"}' \
  "$SERVER/api/v1/forms/$FORM/exports"
curl -f -H "Authorization: Bearer $KEY" -o records.xlsx "$SERVER/api/v1/forms/$FORM/exports/$EXPORT"
```

The file is made while it is sent. If the connection ends in the middle, `curl` reports an error, and the file must be thrown away.

## Shared lists

```sh
curl -s -H "Authorization: Bearer $KEY" "$SERVER/api/v1/projects/$PROJECT/lists"
curl -s -H "Authorization: Bearer $KEY" "$SERVER/api/v1/lists/$LIST/rows?limit=200&p.village=Hat"
```

`next` in the answer goes into `after=` for the following page. `p.` and the name of a property asks for rows with exactly this value.

Many rows at once come from a file. Try it with `dry_run=true` first: the answer says what would happen, and nothing is saved.

```sh
curl -s -H "Authorization: Bearer $KEY" -H "Content-Type: text/csv" --data-binary @schools.csv \
  "$SERVER/api/v1/lists/$LIST/import?format=csv&key=code&dry_run=true"
```

## When it does not work

Every refusal is a small JSON document (`application/problem+json`) whose `code` says why. Programs should look at the code, not at the text beside it.

| Status | `code` | What it means |
|---|---|---|
| 401 | `api_key_invalid` | There is no such key, it has ended or was taken back, or its owner may no longer have keys here |
| 403 | `not_allowed` | The key, or its owner, does not hold the right that this needs |
| 400 | `text_invalid` | The UUID in `X-Obhijatra-Attempt`, or a text, is not written as it must be |
| 403 | `not_for_programs` | This address is for the website only |
| 404 | `not_found` | It does not exist, or the key may not know that it does |
| 409 | `record_changed`, `conflict` | Somebody was faster. Read it again, then decide |
| 409 | `arrived_before` | The first request with this UUID is still at work, broke off in the middle, or asked for something else. Wait a little and send the same once more; if it stays, look at what is there now |
| 413 | `too_large` | The body is longer than is allowed |
| 422 | `invalid` | `fields` names what was wrong and why |
| 429, 503 | `too_fast`, `busy`, … | Nothing was done. Wait for as many seconds as the header `Retry-After` says |

A connection can break after the server has done something and before the program hears of it. So give each change a name of its own: a new UUID in the header `X-Obhijatra-Attempt`. If no answer comes, send the same request with the same UUID again. The server then does nothing twice and gives the answer that was lost.

## Limits

- A key can ask 100 times in a row, and 10 times a second after that. All keys and people behind one network address together have a limit too.
- A page has at most 200 records or rows. One request can review at most 1,000 records.
- One key can download two exports at a time, and the whole server makes four.
- A JSON body can have 1 MB, a file with rows 200 MB.
- A key without the right to see the team gets the IDs of people but not their names.
- Times are whole numbers: milliseconds since 1 January 1970, UTC. 0 means that it has not happened.

## What stays as it is

The addresses begin with `/api/v1`. Within version 1, addresses, fields, parameters, codes and values are added, but never renamed, never taken away, and never given another meaning. So a program must pass over fields and values that it does not know. If something has to change in another way, it gets a new version, and the old one stays for a while beside it.

Everything that the OpenAPI document does not name belongs to the website. It can change with every release, and it refuses keys.
