<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# OpenRosa, as this server speaks it

Other survey apps, such as ODK Collect, can fetch forms and send records over the public [OpenRosa](https://docs.getodk.org/openrosa/) protocol. This page says which parts the server offers and what it does where the specification leaves a choice. [Decision 0017](../docs/decisions/0017-other-survey-apps.md) says why.

The server's address for such an app is `https://<server>/openrosa`. As long as an administrator has not switched this on, every address below it answers `404`.

## 1. Who asks

Each phone has a user name and a password that the server made, for one person and one project. What the phone may fetch and send is what that person may fill in there at that moment. It never has the right to correct records of others, whatever role the person has. The password is 24 characters. It can have an end date and can be ended at once.

- **Digest** (RFC 7616 with MD5 and `qop="auth"`, the one that these apps know). The realm is `Obhijatra`. A nonce is good for five minutes; after that the answer says `stale=true`, and the app tries again by itself. For `POST` it is good for two hours: an app learns only after its whole request that the nonce was too old, and would have to send every large file twice. `uri` has to mean the address of the request.
- **Basic**, only over HTTPS. It is neither offered nor taken without.
- Without either, or with a wrong one: `401` with the offers, Digest first. A user name that does not exist gets the same answer as a wrong password. After many wrong tries from one network address, a wrong one gets `429` with `Retry-After`. The right password is always let in: a whole district can share one address.

Every answer has `X-OpenRosa-Version: 1.0` and `Date`. Answers in words are an `OpenRosaResponse` document, in English; where Bangla is the first language of the server, in Bangla and English.

The addresses in an answer begin with the one that the phone has just used, because an app sends its password to no other computer.

## 2. Forms

`GET /openrosa/formList` (also with `formID` and `verbose`) lists the current version of each open form that this person may fill in, except end-to-end encrypted ones: `formID`, `name`, `version`, `hash` (`md5:` of the form), `downloadUrl`, and `manifestUrl` when the form has files. Notes about a version are for the team and are not in the list. A form that is closing is not there either, so that nobody begins a new record, but its records are still taken.

`GET /openrosa/forms/<version id>/form.xml` is the form without its `submission` element, if it has one, and `hash` is that of this text. That element would have the app send its records to another server, encrypt them with a key that is not here and delete the readable answers, or delete them by itself after sending. `GET /openrosa/forms/<version id>/manifest` is the list of its files, `GET /openrosa/forms/<version id>/files/<name>` one of them. A shared list is a CSV file with `name`, `label`, `__version` and the properties, with the rows that the list gives to phones of this person. Its entry has `type="entityList"` and an `integrityUrl`, also when the form only reads the list: an app keeps one copy of a list for all forms of the server, and renews it only from such entries. It knows that copy only by the name of the file. So the file has the mark only when it is called like its list, `villages.csv` for the list `villages`, and when no question of the form looks into the file itself with `search()` or `query`. Otherwise it is a plain file, which each form has for itself and which does not show rows that the app has made and not sent yet.

`GET /openrosa/forms/<version id>/rows/<name>?id=<row>,<row>` is that `integrityUrl`. For each row it says whether it is gone for this phone, in a document without a namespace and without any space between its elements, because apps read it by position:

```xml
<data><entities><entity id="c5f1…"><deleted>false</deleted></entity></entities></data>
```

`true` means that the row was deleted, or that this person no longer gets it. A row that the server does not know is `false`: it may still be on its way in a record, or wait for a person.

A form that was replaced or closed can still be fetched by its version for as long as the person may fill in forms of the project, so that a download that has begun ends well.

## 3. Records

`HEAD /openrosa/submission` answers `204` with `X-OpenRosa-Accept-Content-Length: 10000000`. That is how large a request should be; a file that is larger comes in a request of its own, and is taken up to the size that the settings of the server allow. `POST /openrosa/submission` takes `multipart/form-data` with the part `xml_submission_file` and one part per file, whose file name is the name in the record. The parts may come in any order. A name that differs from the one in the record only in capitals, or in how a letter is put together, counts as the same. If it fits two of the names in the record, the request is refused.

An app sends everything that lies with a record, also a file that no answer names any more, because the question went out of use. The server keeps such a file with the record under the name it came with, and the website lists it as one that no answer names.

| Answer | When |
|---|---|
| `201` | The record is stored, was here already, or is held back for a person to look at |
| `400` | Not such a request, one that was cut off, or one with a file whose name fits two names in the record |
| `401` | See section 1 |
| `403` | This person may not send records for this form, or it takes none any more |
| `404` | The server has no such form in this project, or no such version |
| `409` | A record with this ID is here, with other answers or files, or from somebody else |
| `413` | Too large, or more than 500 files |
| `422` | The record cannot be read, or has no instance ID. The server does not make one up: without it, nobody could tell the same record sent twice from two visits with the same answers |
| `503` | Try again later; `Retry-After` says when |

Of a request that is not answered with `201` nothing is kept.

- A record can come in several requests, each with the same XML and other files. As long as files are missing, the website says so. What comes after somebody at the office has corrected the record is added to the corrected one as well, if that still names it. A request can say that more will follow (`*isIncomplete*`); the server does not need it.
- An edited record names the one it replaces (`deprecatedID`). It is treated like an edit from our own app: whether the person may change it, and whether somebody else was faster, is decided by the same rules. If the record that it replaces is not here yet, the edit is held back until that one comes.
- Nobody gets a form any more once its records are end-to-end encrypted. A record that a phone still has from before is stored and held back for a person (`not_encrypted`), like one from our own app.
- A closed form still takes what belongs to a record that this person has already sent: the same record again, or files that were missing.
- What a record asks of shared lists is carried out with the rights of the person whose phone it is.
- The record has the source `openrosa` and names the phone. It has no signature and no sealed content, and there is no receipt. Its end time is what the form says (the question `end`, `endtime` or `end_time` that the app fills in by itself), not what the app's clock said.
