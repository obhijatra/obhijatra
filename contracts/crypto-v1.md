<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Cryptography, version 1

Only what is listed here is accepted. There is no negotiation inside a version.

## 1. Keys

| Name | Type | Held by | Used for |
|---|---|---|---|
| Site signing key | P-256 | server | Signs the site descriptor, pull pages, receipts |
| Site sealing key | age hybrid identity (`AGE-SECRET-KEY-PQ-1…`) | server | Opens sealed records |
| Device request key | P-256, not exportable | device | Signs requests |
| Device record key | P-256, not exportable | device | Signs package manifests. May be the same key as the request key only where the platform cannot hold two |
| Form key | age hybrid identity | the organisation's key holder, never the server | Opens end-to-end encrypted records |
| Master key | 32 random bytes | server, in the key file, outside the data folder | Encrypts the built-in database and secrets |
| Storage key | age X25519 identity, made at random | server, in the same key file | Encrypts stored files |

The key file holds two independent secrets. Neither can be made from the other, so a copy of the whole file is needed to restore a server. A backup can hold that copy, encrypted ([`backup-v1.md`](backup-v1.md)).

Public signing keys travel as JWK `{"kty":"EC","crv":"P-256","x":…,"y":…}`. A key's ID (`kid`) is its RFC 7638 SHA-256 thumbprint in base64url. The *site fingerprint* is the site signing key's `kid`.

## 2. Signed messages

Compact JWS (RFC 7515), ES256, 64-byte `r‖s` signature. The protected header holds exactly `alg`, `kid` and `typ`, in any order:

```json
{"alg":"ES256","kid":"<thumbprint>","typ":"obhijatra-<kind>+jws"}
```

Checks, in this order; stop at the first failure:

1. three parts, each strict base64url without padding; whole message at most 1 MiB;
2. header has exactly the three fields, `alg` is `ES256`, `typ` is the kind expected here;
3. `kid` names a key already trusted for this purpose. A key found inside the message is never trusted (enrolment is the one exception, see OSP);
4. signature over the received bytes;
5. payload is one JSON object in valid UTF-8, nested at most 64 deep, with no repeated names. Names count exactly as written: `Account` is not `account`. An escape for half a surrogate pair is not valid text. `x` and `y` of a key are exactly 43 characters;
6. the fields, times and rights the message needs.

| Kind | Signed by | Where defined |
|---|---|---|
| `site` | site | OSP 3 |
| `enrol` | device record key | OSP 3 |
| `enrolled` | site | OSP 3 |
| `request` | device request key | OSP 2 |
| `page` | site | OSP 4 |
| `package` | device record key | OSP 5 |
| `receipt` | site | OSP 5 |
| `node` | parent site | reserved for office servers |

The *hash of a signed message* (`prev` in a manifest, `manifest` in a receipt) is the SHA-256 in lower-case hex of `header.payload`, without the signature. For every ECDSA signature there is a second valid one, so a hash over the whole message could be changed by whoever passes it on.

## 3. Sealing

Content that leaves a device, the request that connects a device, and backups use the age v1 file format (<https://age-encryption.org/v1>). Recipients are hybrid post-quantum (`age1pq1…`). Senders seal to the keys that OSP section 4 gives: the site's `seal` keys for a `sealed` form, the recipients the person has accepted for an `e2ee` form; a server refuses a file it cannot open when the manifest's `mode` is `sealed`. With `mode` `e2ee` it stores the file as received, also when the form is no longer end-to-end encrypted (OSP section 5).

Each file is sealed separately. Hashes and sizes in a manifest are those of the **sealed** bytes.

### Sealed content of a record

The plaintext of a package's `content` file is JSON:

```json
{
  "format": "obhijatra-content/1",
  "instance": "<data id=\"visit\" …>…</data>",
  "files": [
    {"name":"1735193.jpg","type":"image/jpeg","size":482113,"sha256":"<of the plain file>","blob":"<sha256 of the sealed file>"}
  ],
  "client": {"app":"web","version":"0.1.0","os":"iOS 26","timezone":"Asia/Dhaka","language":"bn"}
}
```

`files` lists every attachment the record refers to; it is empty when there is none, never absent. `client` may be absent. `type` is a media type without parameters; an empty one stands for `application/octet-stream`. `size` and `sha256` are those of the plain file.

In an edit of a record that was sent before, an entry may have `"from":"<instance of an earlier revision>"` instead of `blob`, so that photos and videos are not sent again. The server takes the file with this name and plain hash from that revision of the same record. If it does not have it, the edit is quarantined with `file_missing`. This is not possible for end-to-end encrypted records, which send their files again. In a record that is no edit, `from` breaks this section.

A receiver checks that each `blob` is in the manifest, that each opened file has the plain hash and size given, and that no two names are equal after lower-casing. Several names may share one `blob`; their `sha256` and `size` are then the same. Names have 1 to 200 characters (Unicode code points) and contain no `/`, `\`, control characters or leading dot.

The document is UTF-8 and strict JSON: `format`, `instance` and the other names count exactly as written, none is used twice in an object, unknown ones are ignored. Half of a surrogate pair (`\ud83d` alone), which browsers let people produce, is not text: the sender replaces it by U+FFFD before it builds the document, or the record would be refused.

## 4. Local stores

Platform code may differ; the properties may not.

- One random 256-bit data key per person and device.
- The data key is stored only wrapped. Unwrapping needs both the PIN (Argon2id, at least 19 MiB, 2 passes, 1 lane, 16-byte salt) and a key the platform will not export (Android Keystore; a non-extractable WebCrypto key in browsers).
- Records and file chunks: AES-256-GCM, a fresh random 96-bit nonce, and additional data naming the store, table, row and format version, so a value cannot be moved to another place. An app may keep records in a SQLCipher database opened with the data key instead: the whole file is encrypted with AES-256, and each page carries an HMAC that covers its number. File chunks are kept as described here in every case.
- Files are encrypted in chunks of 1 MiB. The additional data holds the file ID, the chunk number and whether it is the last.
- After 10 wrong PINs in a row the store locks and only a new enrolment code opens the account again. Drafts can then no longer be opened; the app says so before the last three tries. A try is counted before the PIN is checked, and taken back only if the device could not work out the PIN at all, for example for want of memory. The right PIN begins a new count; a try from before it is not taken back from that one.
- The outbox (signed manifests, sealed files, upload progress) is not encrypted a second time with the data key. Sending, check-in and a `wipe` therefore work while the app is locked, and finished records survive a forgotten PIN. A pull waits until the app is unlocked, except to look for commands: it then carries out the commands only, and stores neither items nor cursor.
- What can be read without the PIN is limited to random IDs, states, counts, sizes and times. The app itself can also read, without the PIN, the project, `xml_form_id` and `version` of each record in the outbox, which it needs to find the form again on a restored server (`osp-v1.md`, section 2). They are encrypted with a key that the platform does not export.

## 5. Server at rest

- SQLite: whole file, AES-XTS, key derived from the master key with HKDF-SHA-256, info `obhijatra/db/v1`.
- PostgreSQL is not encrypted by Obhijatra. The operator must use an encrypted disk.
- Stored files: age v1 to the storage key; named by the SHA-256 of their plain content (for sealed end-to-end files, of the sealed content).
- Secrets inside the database (site keys, TOTP seeds, webhook secrets, mail password): AES-256-GCM, key from HKDF info `obhijatra/secrets/v1`, additional data `table|column|row id`.
- Codes are stored only as HMAC-SHA-256, key from HKDF info `obhijatra/mac/v1/<purpose>`. Session keys are 256 random bits and are stored only as SHA-256.
- The private keys of the certificate that `--domain` fetches: AES-256-GCM like the secrets, additional data `certificates|<entry>`.
- Passwords: Argon2id, 19 MiB, 2 passes, 1 lane or stronger; parameters are stored with the hash and raised at the next sign-in.

## 6. Test vectors

All keys in vectors are test keys and appear nowhere else. A vector may carry its own `jwk`, which is then used instead of the common one. Every platform's tests run through all of them.

| File | Holds |
|---|---|
| `vectors/jws.json` | Signed messages: valid ones with their payload, and at least 20 that must be refused |
| `vectors/content.json` | Content documents of section 3 with the `sealed` files of their manifest: good ones with the `instance` and `files` a reader must find, and at least 15 that must be refused. `content` is the document as text; `content_base64` is used where it is not text |
| `vectors/age.json` | Sealed files in base64url with the test identity that opens them. The plain content of a good one is `text`, written `times` times. The others must give an error, some of them only at their end |

| `vectors/osp.json` | One conversation of a device with a server. `keys` holds the private keys as JWK, and the key pair for sealing. `descriptor` is the site descriptor; `hashes` are hashes of signed messages; `requests` are signed requests. `enrolment` holds the plain body, the request with that body sealed, the server's answer, and `bad_answers` that must not connect the device. `page` is a pull page with its header, `bad_pages` must be refused. `packages` is a chain of three manifests with their content and files, sealed and plain, both base64url and text; the last is an edit that uses `from`. `receipts` belong to the second package; `bad_receipts` must be ignored |
| `vectors/web.json` | What the web app sends, written by its own tests |

All but the last are written by the server's tests: `go test ./internal/crypto ./internal/osp -run Vectors -update`.
