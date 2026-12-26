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
| Master key | 32 random bytes | server, outside the data folder | Encrypts the database, stored files and secrets |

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
5. payload is one JSON object with no repeated names;
6. the fields, times and rights the message needs.

| Kind | Signed by | Where defined |
|---|---|---|
| `site` | site | OSP 3 |
| `enrol` | device record key | OSP 3 |
| `request` | device request key | OSP 2 |
| `page` | site | OSP 4 |
| `package` | device record key | OSP 5 |
| `receipt` | site | OSP 5 |
| `node` | parent site | reserved for office servers |

## 3. Sealing

Content that leaves a device, and backups, use the age v1 file format (<https://age-encryption.org/v1>). Recipients are hybrid post-quantum (`age1pq1…`). Senders use exactly the recipients the site names for the form; a server refuses a file it cannot open unless the form is end-to-end encrypted.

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

`files` lists every attachment the record refers to. A receiver checks that each `blob` is in the manifest, that each opened file has the plain hash and size given, and that no two names are equal without regard to case. Names have 1 to 200 characters and contain no `/`, `\`, control characters or leading dot.

## 4. Local stores

Platform code may differ; the properties may not.

- One random 256-bit data key per person and device.
- The data key is stored only wrapped. Unwrapping needs both the PIN (Argon2id, at least 19 MiB, 2 passes, 1 lane, 16-byte salt) and a key the platform will not export (Android Keystore; a non-extractable WebCrypto key in browsers).
- Records and file chunks: AES-256-GCM, a fresh random 96-bit nonce, and additional data naming the store, table, row and format version, so a value cannot be moved to another place.
- Files are encrypted in chunks of 1 MiB. The additional data holds the file ID, the chunk number and whether it is the last.
- After 10 wrong PINs in a row the store locks and only a new enrolment code opens the account again. Unsent finalised records are not lost: they are already sealed to the server and signed, and can be sent without the PIN.

## 5. Server at rest

- SQLite: whole file, AES-XTS, key derived from the master key with HKDF-SHA-256, info `obhijatra/db/v1`.
- Stored files: age v1 to an X25519 identity derived for storage; named by the SHA-256 of their plain content (for sealed end-to-end files, of the sealed content).
- Secrets inside the database (site keys, TOTP seeds, webhook secrets, mail password): AES-256-GCM, key from HKDF info `obhijatra/secrets/v1`, additional data `table|column|row id`.
- Passwords: Argon2id, 19 MiB, 2 passes, 1 lane or stronger; parameters are stored with the hash and raised at the next sign-in.

## 6. Test vectors

`vectors/jws.json` (valid messages and at least 20 that must be refused). `vectors/content.json` and `vectors/age.json` (sealed files with their test identity) are not written yet. All keys in vectors are test keys and appear nowhere else.
