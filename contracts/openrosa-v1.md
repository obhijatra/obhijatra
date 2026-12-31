<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# OpenRosa, as this server speaks it

Other survey apps, such as ODK Collect, can fetch forms and send records over the public [OpenRosa](https://docs.getodk.org/openrosa/) protocol. This page says which parts the server offers and what it does where the specification leaves a choice. [Decision 0017](../docs/decisions/0017-other-survey-apps.md) says why.

The server's address for such an app is `https://<server>/openrosa`. As long as an administrator has not switched this on, every address below it answers `404`.

## 1. Who asks

Each phone has a user name and a password that the server made, for one person and one project. What the phone may fetch and send is what that person may fill in there at that moment. The password is 24 characters. It can have an end date and can be ended at once.

- **Digest** (RFC 7616 with MD5 and `qop="auth"`, the one that these apps know). The realm is `Obhijatra`. A nonce is good for five minutes; after that the answer says `stale=true`, and the app tries again by itself.
- **Basic**, only over HTTPS.
- Without either, or with a wrong one: `401` with both offers. After many wrong tries from one network address: `429`.

Every answer has `X-OpenRosa-Version: 1.0` and `Date`. Answers in words are an `OpenRosaResponse` document.

## 2. Forms

`GET /openrosa/formList` (also with `formID` and `verbose`) lists the current version of each open form that this person may fill in, except end-to-end encrypted ones: `formID`, `name`, `version`, `hash` (`md5:` of the form), `descriptionText` when it is set, `downloadUrl`, and `manifestUrl` when the form has files.

`GET /openrosa/forms/<version id>/form.xml` is the form, `GET /openrosa/forms/<version id>/manifest` the list of its files, `GET /openrosa/forms/<version id>/files/<name>` one of them. A shared list is a CSV file with `name`, `label`, `__version` and the properties, with the rows that the list gives to phones of this person. If the form changes that list, its entry has `type="entityList"` and an `integrityUrl`, which says for given rows whether they were deleted.

A form that was replaced or closed can still be fetched by its version for as long as the person may fill in forms of the project, so that a download that has begun ends well.

## 3. Records

`HEAD /openrosa/submission` answers `204` with `X-OpenRosa-Accept-Content-Length`. `POST /openrosa/submission` takes `multipart/form-data` with the part `xml_submission_file` and one part per file, whose file name is the name in the record.

| Answer | When |
|---|---|
| `201` | The record is stored, was here already, or is held back for a person to look at |
| `400` | Not such a request |
| `401` | See section 1 |
| `403` | This person may not send records for this form, or it takes none any more |
| `404` | The server has no such form in this project, or no such version |
| `409` | A record with this ID is here, with other answers |
| `413` | Too large |
| `422` | The record cannot be read |
| `503` | Try again later |

- A record can come in several requests, each with the same XML and other files. As long as files are missing, the website says so. A request can say that more will follow (`*isIncomplete*`); the server does not need it.
- An edited record names the one it replaces (`deprecatedID`). It is treated like an edit from our own app: whether the person may change it, and whether somebody else was faster, is decided by the same rules.
- What a record asks of shared lists is carried out with the rights of the person whose phone it is.
- The record has the source `openrosa` and names the phone. It has no signature and no sealed content, and there is no receipt. Its end time is what the form says, not what the app's clock said.
