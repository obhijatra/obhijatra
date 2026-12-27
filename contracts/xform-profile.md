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
| decimal | string with the exact digits typed; see below what a number is |
| string, date, time, dateTime, barcode, select1, binary (file name) | string |
| select | array of strings |
| rank | array of strings, in order |
| geopoint | `{"lat":…,"lon":…,"alt":…,"acc":…}` |
| geotrace, geoshape | array of points |
| empty | field left out |

Dates and times stay exactly as written by the form, with their offset; the server adds nothing.

Typed text (type string, and answers that do not fit their type) is stored in the one form in which text is kept (below): the letter য় can be typed as one character or as two that look the same, and a filter has to find both. Codes of choices, barcodes and names of files are written as they stand in the record.

**Everything that is compared is composed.** Text is brought into one form where it comes in, so that whatever compares it later may do so letter for letter. That form is Unicode's NFC, after which the letters of the Indic scripts with a dot below that NFC takes apart are written as one character again: U+0958 to U+095F, U+09DC, U+09DD, U+09DF, U+0A33, U+0A36, U+0A59 to U+0A5B, U+0A5E, U+0B5C and U+0B5D. Plain NFC would write ড়, ঢ় and য় as a letter and a dot, so that a pattern with a range of letters, such as `[ক-হড়-য়]`, would mean something else or nothing, and `string-length()` would count two. Every platform must give the results of `vectors/spelling.json`.

- *Answers.* The app composes what a person types or scans before it keeps it, compares it or writes it into the record; the Android app has to do this as the web app does. A village that is typed in a form then finds its rows in a shared list, both apps offer the same choices, and both take the same names for right (`types.json`, `search.json` and `patterns.json` in `conformance/cases/`). The finished record is written in this form as well.
- *Patterns that name a dot by itself.* Some forms list the dot below a letter (U+093C, U+09BC, U+0A3C, U+0B3C) as a sign of its own, as `[ক-হ়া-ৌ ]` does, have it within a range, as `[অ-ৎ ]` does, or take all signs that belong to letters (`\p{M}` or `\p{Mn}`, also as `\p{Mark}`, `\p{Nonspacing_Mark}` or with `gc=`), as `[ক-হ\p{M} ]` does. Their authors thought of ড় as ড with a dot, so `regex()` with such a pattern also tries the answer in NFC and is true when either form fits. No other pattern gets this second try: in those ড় is one letter. The dot can be written in the pattern as itself, `\u09BC` or `\x{09BC}`. JavaRosa's own `regex()` does not do this, so the Android app has to bring it along (the last case of `patterns.json`).
- *Forms.* When a draft is saved, the server composes the whole XForm, its CSV, XML and GeoJSON files and the names of all files. `sha256` and `size` are those of the composed file. A letter above U+007F that is written as a number, such as `&#2527;` in XML or `\u09df` in GeoJSON, becomes the letter itself first; in a comment and in CDATA such a number is only text. Accents stay numbers where they would melt into a sign of the markup before them: U+0338 in XML, and U+0300 to U+036F straight after another code in GeoJSON. XML that names another encoding, such as `us-ascii`, names UTF-8 from then on. A file that is not valid UTF-8 stays as it is. The converter in the browser composes the text of a spreadsheet as well, so a form that is tried out behaves like the one that phones get.
- *Shared lists.* Names of lists and of their properties, and the labels and values of rows that people type or import. So are the details of people, and the limits of roles and lists that are compared with them. Two rows of a file whose keys become the same are reported like any other key that is there twice.
- *Records* are never changed: they are signed, and may be end-to-end encrypted. What a record gives a row of a shared list is composed when the row is written, and is compared composed with what the row holds.

Filters and limits on the server compare both sides in NFC all the same, which gives the same answer. A search for a part of a word does so too, and therefore finds ড় by ড.

A number is what XForms takes for one: `41`, `-3.5`, `+5`, `.5`, `5.` and `1.0E7`, which is how JavaRosa writes ten million. It has at most 100 characters and an exponent of at most two digits; anything longer does not fit its type. Filters, sorting, totals and exports all use this one meaning. What a form calculates is text to XForms, but mostly a number: a filter for exactly `10000000` also finds `1.0E7`. Numbers written as nobody would write an amount, such as `007`, `1.50`, `+880`, `12E4` and very long ones, are taken for codes there: a filter finds them only as they are, and pages and exports show them so. A long result with a decimal point, such as `23.437499999999996`, is only shown like any other number: a page in Bangla writes it in Bangla digits. Totals and filters for more or less take the value of these too. Coordinates have at most 40 characters.

A choice is stored as its code. A list may use one code for several things, as area codes do that begin anew in every district; which is meant depends on another answer, which this JSON does not link to it. Pages, tables and exports then show the code with up to five of the things it stands for, such as `1 (Alpha / Beta)`, and `…` after the fifth when there are more; files for statistics programs show the code alone, and a chart has one bar for it.

## 4. Schema changes between versions

Compared by path with the version in use, and for a path that this version does not have, with the last published version that had it: answers given then are still there. *Safe*: fields added or removed, labels, choices added. *Warn*: choice removed, type widened (int to decimal or text), field moved to another group. *Danger*: any other type change; a question turned into a group or repeat, or a group into a repeat, or back. The designer must confirm warnings; dangers need the form to be copied as a new one or an explicit "I understand", which is recorded in the audit log.

A new version changes no record: each keeps the JSON of its own version. Tables, filters and exports show all versions side by side. A path that was a group in one version and a repeat in another counts as a repeat, with one instance for the group. A path that was a question in one version and a group or repeat in another has both: the group or repeat, and beside it a column of its own for the answers to the question. The website's interface marks the path of that column with `#`, such as `who#`; files of exports use the plain name.
