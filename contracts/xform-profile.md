<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# XForms and records on the server, version 1

The format is the ODK XForms specification (<https://getodk.github.io/xforms-spec/>) as produced by pyxform. This file says what the server checks and how a record becomes data. The server never evaluates expressions.

## 1. Accepting a form

Refused outright: a document type declaration or entity definition; more than 20 MiB; nesting deeper than 100; not well formed; no primary instance; an instance root without `id`; a `bind` that points outside the primary instance; two bodies for one node; an ID, version or shared-list name longer than 255 characters.

Read from the form:

- **Fields**: every node of the primary instance in order, with path (`/data/group/name`), kind (`group`, `repeat`, or a value), type from its `bind`, whether it is read-only, required (static `true()` only), calculated or metadata, and its control (`input`, `select`, `select1`, `rank`, `upload` with media type, `range`, `trigger`).
- **Labels and hints** per language, and choices: in-line items, or the secondary instance named by the `itemset` with its value and label references.
- **Languages**, default language, title, ID, version, submission settings, encryption key, entity declarations, and attachments the form expects (`jr://` addresses).

Field paths are written without the root name: `group/name`. A field called `meta/instanceID` is kept but not shown as a question.

## 2. Accepting a record

The record's root must have the form's `id` and the version named by its package, and `meta/instanceID` with at most 255 characters. Nodes the form does not have are kept in the original XML and listed as *unknown fields*; they do not cause refusal. Values that do not fit their type (a word in an integer field) are kept as text and flagged.

## 3. Record as JSON

The original XML is always kept. Tables, filters and exports use this JSON:

| XForm | JSON |
|---|---|
| group | object |
| repeat | array of objects, also for one instance |
| int | number |
| decimal | string with the exact digits typed |
| string, date, time, dateTime, barcode, select1, binary (file name) | string |
| select | array of strings |
| rank | array of strings, in order |
| geopoint | `{"lat":…,"lon":…,"alt":…,"acc":…}` |
| geotrace, geoshape | array of points |
| empty | field left out |

Dates and times stay exactly as written by the form, with their offset; the server adds nothing.

## 4. Schema changes between versions

Compared by path. *Safe*: fields added or removed, labels, choices added. *Warn*: choice removed, type widened (int to decimal or text), field moved to another group. *Danger*: any other type change; a group turned into a repeat or back. The designer must confirm warnings; dangers need the form to be copied as a new one or an explicit "I understand", which is recorded in the audit log.
